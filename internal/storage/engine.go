package storage

import (
	"container/heap"
	"errors"
	"math/rand"
	"strconv"
	"strings"
	"sync"
	"time"
)

// DataType identifies the kind of value stored under a key.
type DataType int

const (
	// STRING is a plain string value (integers are stored as strings,
	// matching Redis semantics).
	STRING DataType = iota
	// HASH is a map of field->value.
	HASH
	// JSON is a string-encoded JSON document.
	JSON
)

// String returns the human-readable name of the data type.
func (d DataType) String() string {
	switch d {
	case STRING:
		return "string"
	case HASH:
		return "hash"
	case JSON:
		return "json"
	default:
		return "none"
	}
}

// Item is a single entry in the in-memory store.
type Item struct {
	Key      string
	Value    any // string or map[string]string
	DataType DataType
	ExpireAt time.Time // zero value means no expiry
}

// Engine is the thread-safe in-memory datastore.
type Engine struct {
	mu      sync.RWMutex
	items   map[string]Item
	ttlHeap *TTLHeap

	// Callbacks for observability (set by the server).
	onKeyExpired func()
	onKeyEvicted func()
}

// OnKeyExpired sets a callback invoked when a key expires via the TTL checker.
func (e *Engine) OnKeyExpired(cb func()) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.onKeyExpired = cb
}

// OnKeyEvicted sets a callback invoked when a key is evicted.
func (e *Engine) OnKeyEvicted(cb func()) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.onKeyEvicted = cb
}

// NewEngine creates an empty storage engine.
func NewEngine() *Engine {
	return &Engine{
		items:   make(map[string]Item),
		ttlHeap: &TTLHeap{},
	}
}

// liveItem returns the item for key if it exists and has not expired.
// The caller must hold either the read or write lock.
func (e *Engine) liveItem(key string) (Item, bool) {
	item, exists := e.items[key]
	if !exists {
		return Item{}, false
	}
	if !item.ExpireAt.IsZero() && time.Now().After(item.ExpireAt) {
		return Item{}, false
	}
	return item, true
}

// Set stores a string value with no expiry, overwriting any existing value.
func (e *Engine) Set(key, value string) []byte {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.items[key] = Item{
		Key:      key,
		Value:    value,
		DataType: STRING,
		ExpireAt: time.Time{},
	}
	return []byte("+OK\r\n")
}

// SetEx stores a string value with a TTL and records the expiry in the TTL
// heap so the background checker can evict it.
func (e *Engine) SetEx(key, value string, d time.Duration) []byte {
	e.mu.Lock()
	defer e.mu.Unlock()
	expireAt := time.Now().Add(d)
	e.items[key] = Item{
		Key:      key,
		Value:    value,
		DataType: STRING,
		ExpireAt: expireAt,
	}
	heap.Push(e.ttlHeap, &Item{Key: key, ExpireAt: expireAt})
	return []byte("+OK\r\n")
}

// SetRaw stores a raw value with the given data type and no expiry.
func (e *Engine) SetRaw(key, value string, dt DataType) []byte {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.items[key] = Item{
		Key:      key,
		Value:    value,
		DataType: dt,
		ExpireAt: time.Time{},
	}
	return []byte("+OK\r\n")
}

// Get returns the value, its data type, and whether the key exists.
// Expired keys are treated as non-existent.
func (e *Engine) Get(key string) (any, DataType, bool, error) {
	e.mu.RLock()
	defer e.mu.RUnlock()
	item, exists := e.liveItem(key)
	if !exists {
		return nil, 0, false, nil
	}
	return item.Value, item.DataType, true, nil
}

// Del removes the given keys and returns the number of keys deleted.
// Expired keys count as already deleted.
func (e *Engine) Del(keys ...string) int {
	e.mu.Lock()
	defer e.mu.Unlock()
	deleted := 0
	for _, key := range keys {
		if _, exists := e.liveItem(key); !exists {
			continue
		}
		delete(e.items, key)
		deleted++
	}
	return deleted
}

// Unlink is an alias for Del (async deletion in Redis, synchronous here).
func (e *Engine) Unlink(keys ...string) int {
	return e.Del(keys...)
}

// Exists returns the number of keys that exist among the given keys.
func (e *Engine) Exists(keys ...string) int {
	e.mu.RLock()
	defer e.mu.RUnlock()
	count := 0
	for _, key := range keys {
		if _, exists := e.liveItem(key); exists {
			count++
		}
	}
	return count
}

// Expire sets a TTL on an existing key. Returns false if the key does not
// exist. A non-positive TTL deletes the key immediately, matching Redis.
func (e *Engine) Expire(key string, seconds int) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	item, exists := e.liveItem(key)
	if !exists {
		return false
	}
	if seconds <= 0 {
		delete(e.items, key)
		return true
	}
	item.ExpireAt = time.Now().Add(time.Duration(seconds) * time.Second)
	e.items[key] = item
	heap.Push(e.ttlHeap, &Item{Key: key, ExpireAt: item.ExpireAt})
	return true
}

// TTL returns the remaining time-to-live in seconds:
//   - -2 if the key does not exist
//   - -1 if the key exists but has no expiry
//   - >= 0 otherwise
func (e *Engine) TTL(key string) int {
	e.mu.RLock()
	defer e.mu.RUnlock()
	item, exists := e.liveItem(key)
	if !exists {
		return -2
	}
	if item.ExpireAt.IsZero() {
		return -1
	}
	return int(time.Until(item.ExpireAt).Seconds())
}

// DBSize returns the number of live (non-expired) keys in the store.
func (e *Engine) DBSize() int {
	e.mu.RLock()
	defer e.mu.RUnlock()
	count := 0
	for key := range e.items {
		if _, exists := e.liveItem(key); exists {
			count++
		}
	}
	return count
}

// Persist removes the TTL from a key. Returns true if the key existed and
// had an expiry removed.
func (e *Engine) Persist(key string) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	item, exists := e.liveItem(key)
	if !exists || item.ExpireAt.IsZero() {
		return false
	}
	item.ExpireAt = time.Time{}
	e.items[key] = item
	return true
}

// Incr increments the integer value at key by 1.
func (e *Engine) Incr(key string) (int64, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.incrBy(key, 1)
}

// Decr decrements the integer value at key by 1.
func (e *Engine) Decr(key string) (int64, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.incrBy(key, -1)
}

// IncrBy increments the integer value at key by delta.
func (e *Engine) IncrBy(key string, delta int64) (int64, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.incrBy(key, delta)
}

// DecrBy decrements the integer value at key by delta.
func (e *Engine) DecrBy(key string, delta int64) (int64, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.incrBy(key, -delta)
}

// incrBy adds delta to the integer value at key (must hold the write lock).
// The result is stored as a string, matching Redis semantics: GET and TYPE
// continue to see a string after INCR.
func (e *Engine) incrBy(key string, delta int64) (int64, error) {
	item, exists := e.liveItem(key)
	var val int64
	if exists {
		s, ok := item.Value.(string)
		if !ok {
			return 0, &ErrWrongType{Key: key}
		}
		parsed, err := strconv.ParseInt(s, 10, 64)
		if err != nil {
			return 0, errors.New("value is not an integer or out of range")
		}
		val = parsed
	}
	val += delta
	item.Key = key
	item.Value = strconv.FormatInt(val, 10)
	item.DataType = STRING
	if !exists {
		item.ExpireAt = time.Time{}
	}
	e.items[key] = item
	return val, nil
}

// Append appends value to the string at key and returns the new length.
// If the key does not exist, it is created as an empty string before
// appending. Returns an error if the value is not a string.
func (e *Engine) Append(key, value string) (int, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	item, exists := e.liveItem(key)
	if !exists {
		e.items[key] = Item{
			Key:      key,
			Value:    value,
			DataType: STRING,
			ExpireAt: time.Time{},
		}
		return len(value), nil
	}
	str, ok := item.Value.(string)
	if !ok {
		return 0, &ErrWrongType{Key: key}
	}
	newVal := str + value
	item.Value = newVal
	item.DataType = STRING
	e.items[key] = item
	return len(newVal), nil
}

// StrLen returns the byte length of the string value at key. A missing key
// has length 0; a non-string value returns ErrWrongType.
func (e *Engine) StrLen(key string) (int, error) {
	e.mu.RLock()
	defer e.mu.RUnlock()
	item, exists := e.liveItem(key)
	if !exists {
		return 0, nil
	}
	str, ok := item.Value.(string)
	if !ok {
		return 0, &ErrWrongType{Key: key}
	}
	return len(str), nil
}

// Type returns the data type of the value at key.
func (e *Engine) Type(key string) DataType {
	e.mu.RLock()
	defer e.mu.RUnlock()
	item, exists := e.liveItem(key)
	if !exists {
		return 0 // none
	}
	return item.DataType
}

// Keys returns all keys matching the given glob-style pattern.
// Supported wildcards: * (any sequence), ? (single char), [abc] (set).
// Use "*" to match all keys; an empty pattern only matches the empty key.
func (e *Engine) Keys(pattern string) []string {
	e.mu.RLock()
	defer e.mu.RUnlock()
	var result []string
	for key := range e.items {
		if _, exists := e.liveItem(key); !exists {
			continue
		}
		if matchPattern(key, pattern) {
			result = append(result, key)
		}
	}
	return result
}

// FlushDB removes all keys and returns the number of keys deleted.
func (e *Engine) FlushDB() int {
	e.mu.Lock()
	defer e.mu.Unlock()
	count := len(e.items)
	e.items = make(map[string]Item)
	e.ttlHeap = &TTLHeap{}
	return count
}

// RandomKey returns a random key from the store, or "" if empty.
// Expired keys are not returned.
func (e *Engine) RandomKey() string {
	e.mu.RLock()
	defer e.mu.RUnlock()
	var keys []string
	for key := range e.items {
		if _, exists := e.liveItem(key); !exists {
			continue
		}
		keys = append(keys, key)
	}
	if len(keys) == 0 {
		return ""
	}
	return keys[rand.Intn(len(keys))]
}

// HSet sets the specified fields in the hash stored at key and returns the
// number of new fields added. A non-hash value returns ErrWrongType.
func (e *Engine) HSet(key string, fields map[string]string) (int, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	item, exists := e.liveItem(key)
	if !exists {
		item = Item{Key: key, DataType: HASH, Value: make(map[string]string), ExpireAt: time.Time{}}
	}
	hash, ok := item.Value.(map[string]string)
	if !ok {
		return 0, &ErrWrongType{Key: key}
	}
	added := 0
	for field, value := range fields {
		if _, existed := hash[field]; !existed {
			added++
		}
		hash[field] = value
	}
	item.Value = hash
	e.items[key] = item
	return added, nil
}

// HGet returns the value of a field in the hash stored at key.
// A non-hash value returns ErrWrongType.
func (e *Engine) HGet(key, field string) (string, bool, error) {
	e.mu.RLock()
	defer e.mu.RUnlock()
	item, exists := e.liveItem(key)
	if !exists {
		return "", false, nil
	}
	hash, ok := item.Value.(map[string]string)
	if !ok {
		return "", false, &ErrWrongType{Key: key}
	}
	val, found := hash[field]
	return val, found, nil
}

// HGetAll returns all fields and values in the hash stored at key.
// A non-hash value returns ErrWrongType.
func (e *Engine) HGetAll(key string) (map[string]string, error) {
	e.mu.RLock()
	defer e.mu.RUnlock()
	item, exists := e.liveItem(key)
	if !exists {
		return nil, nil
	}
	hash, ok := item.Value.(map[string]string)
	if !ok {
		return nil, &ErrWrongType{Key: key}
	}
	return hash, nil
}

// HDel removes the specified fields from the hash stored at key and returns
// the number of fields removed. A non-hash value returns ErrWrongType.
func (e *Engine) HDel(key string, fields ...string) (int, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	item, exists := e.liveItem(key)
	if !exists {
		return 0, nil
	}
	hash, ok := item.Value.(map[string]string)
	if !ok {
		return 0, &ErrWrongType{Key: key}
	}
	removed := 0
	for _, field := range fields {
		if _, existed := hash[field]; existed {
			delete(hash, field)
			removed++
		}
	}
	item.Value = hash
	e.items[key] = item
	return removed, nil
}

// HExists returns true if the field exists in the hash stored at key.
// A non-hash value returns ErrWrongType.
func (e *Engine) HExists(key, field string) (bool, error) {
	e.mu.RLock()
	defer e.mu.RUnlock()
	item, exists := e.liveItem(key)
	if !exists {
		return false, nil
	}
	hash, ok := item.Value.(map[string]string)
	if !ok {
		return false, &ErrWrongType{Key: key}
	}
	_, found := hash[field]
	return found, nil
}

// StartTTLChecker evicts expired keys every second. An entry is only removed
// if the key still holds the same expiry time, so a key overwritten without a
// TTL is not spuriously deleted by a stale heap entry.
func (e *Engine) StartTTLChecker() {
	go func() {
		for {
			time.Sleep(1 * time.Second)
			e.mu.Lock()
			for e.ttlHeap.Len() > 0 {
				item := (*e.ttlHeap)[0]
				if time.Now().Before(item.ExpireAt) {
					break
				}
				heap.Pop(e.ttlHeap)
				if current, ok := e.items[item.Key]; ok && current.ExpireAt.Equal(item.ExpireAt) {
					delete(e.items, item.Key)
					if e.onKeyExpired != nil {
						e.onKeyExpired()
					}
				}
			}
			e.mu.Unlock()
		}
	}()
}

// ErrWrongType is returned when a command operates on a key of the wrong type.
type ErrWrongType struct {
	Key string
}

func (e *ErrWrongType) Error() string {
	return "WRONGTYPE Operation against a key holding the wrong kind of value"
}

// matchPattern reports whether s matches the glob-style pattern.
// Supports *, ?, and [...] character classes.
func matchPattern(s, pattern string) bool {
	if len(pattern) == 0 {
		return s == ""
	}
	switch pattern[0] {
	case '*':
		// Match zero or more characters.
		for i := 0; i <= len(s); i++ {
			if matchPattern(s[i:], pattern[1:]) {
				return true
			}
		}
		return false
	case '?':
		if len(s) == 0 {
			return false
		}
		return matchPattern(s[1:], pattern[1:])
	case '[':
		// Character class.
		end := strings.IndexByte(pattern[1:], ']')
		if end < 0 {
			// Malformed pattern; treat literally.
			return s == pattern
		}
		class := pattern[1 : end+1]
		rest := pattern[end+1:]
		if len(s) == 0 {
			return matchPattern(s, rest)
		}
		negate := len(class) > 0 && class[0] == '!'
		if negate {
			class = class[1:]
		}
		match := false
		i := 0
		for i < len(class) {
			if i+2 < len(class) && class[i+1] == '-' {
				if s[0] >= class[i] && s[0] <= class[i+2] {
					match = true
				}
				i += 3
			} else {
				if s[0] == class[i] {
					match = true
				}
				i++
			}
		}
		if negate {
			match = !match
		}
		if !match {
			return false
		}
		return matchPattern(s[1:], rest)
	default:
		if len(s) == 0 || s[0] != pattern[0] {
			return false
		}
		return matchPattern(s[1:], pattern[1:])
	}
}
