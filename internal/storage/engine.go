package storage

import (
	"container/heap"
	"math/rand"
	"strconv"
	"strings"
	"sync"
	"time"
)

// DataType identifies the kind of value stored under a key.
type DataType int

const (
	// STRING is a plain string value.
	STRING DataType = iota
	// HASH is a map of field->value.
	HASH
	// INT is a string-encoded 64-bit integer.
	INT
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
	case INT:
		return "int"
	case JSON:
		return "json"
	default:
		return "none"
	}
}

// Item is a single entry in the in-memory store.
type Item struct {
	Key      string
	Value    any // string, map[string]string, int64
	DataType DataType
	ExpireAt time.Time // zero value means no expiry
}

// Engine is the thread-safe in-memory datastore.
type Engine struct {
	mu      sync.RWMutex
	items   map[string]Item
	ttlHeap *TTLHeap
}

// NewEngine creates an empty storage engine.
func NewEngine() *Engine {
	return &Engine{
		items:   make(map[string]Item),
		ttlHeap: &TTLHeap{},
	}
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

// Get returns the value, its data type, and whether the key exists.
// Expired keys are treated as non-existent.
func (e *Engine) Get(key string) (any, DataType, bool, error) {
	e.mu.RLock()
	defer e.mu.RUnlock()

	item, exists := e.items[key]
	if !exists {
		return nil, 0, false, nil
	}
	if !item.ExpireAt.IsZero() && time.Now().After(item.ExpireAt) {
		return nil, 0, false, nil
	}
	return item.Value, item.DataType, true, nil
}

// Del removes the given keys and returns the number of keys deleted.
func (e *Engine) Del(keys ...string) int {
	e.mu.Lock()
	defer e.mu.Unlock()
	deleted := 0
	for _, key := range keys {
		if _, exists := e.items[key]; exists {
			delete(e.items, key)
			deleted++
		}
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
	now := time.Now()
	for _, key := range keys {
		item, exists := e.items[key]
		if !exists {
			continue
		}
		if !item.ExpireAt.IsZero() && now.After(item.ExpireAt) {
			continue
		}
		count++
	}
	return count
}

// Expire sets a TTL on an existing key. Returns false if the key does not
// exist. A non-positive TTL removes the expiry immediately.
func (e *Engine) Expire(key string, seconds int) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	item, exists := e.items[key]
	if !exists {
		return false
	}
	if seconds <= 0 {
		item.ExpireAt = time.Time{}
		e.items[key] = item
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

	item, exists := e.items[key]
	if !exists {
		return -2
	}
	if item.ExpireAt.IsZero() {
		return -1
	}
	remaining := time.Until(item.ExpireAt).Seconds()
	if remaining < 0 {
		return -2
	}
	return int(remaining)
}

// DBSize returns the number of keys in the store.
func (e *Engine) DBSize() int {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return len(e.items)
}

// Persist removes the TTL from a key. Returns true if the key existed and
// had an expiry removed.
func (e *Engine) Persist(key string) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	item, exists := e.items[key]
	if !exists || item.ExpireAt.IsZero() {
		return false
	}
	item.ExpireAt = time.Time{}
	e.items[key] = item
	return true
}

// Incr increments the integer value at key by 1. If the key does not exist,
// it is initialized to 0 before incrementing. Returns an error if the value
// is not an integer.
func (e *Engine) Incr(key string) (int64, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.incrBy(key, 1)
}

// Decr decrements the integer value at key by 1. If the key does not exist,
// it is initialized to 0 before decrementing. Returns an error if the value
// is not an integer.
func (e *Engine) Decr(key string) (int64, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.incrBy(key, -1)
}

// incrBy adds delta to the integer value at key (must hold the write lock).
func (e *Engine) incrBy(key string, delta int64) (int64, error) {
	item, exists := e.items[key]
	if !exists {
		item = Item{Key: key, DataType: INT, Value: int64(0), ExpireAt: time.Time{}}
	}
	val, ok := item.Value.(int64)
	if !ok {
		// Try parsing a stored string as an integer.
		if s, ok := item.Value.(string); ok {
			if parsed, err := strconv.ParseInt(s, 10, 64); err == nil {
				val = parsed
				ok = true
			}
		}
		if !ok {
			return 0, &ErrWrongType{Key: key}
		}
	}
	val += delta
	item.Value = val
	item.DataType = INT
	e.items[key] = item
	return val, nil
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

// Append appends value to the string at key and returns the new length.
// If the key does not exist, it is created as an empty string before
// appending. Returns an error if the value is not a string.
func (e *Engine) Append(key, value string) (int, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	item, exists := e.items[key]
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

// StrLen returns the byte length of the string value at key.
// Returns -2 if the key does not exist, -1 if the value is not a string.
func (e *Engine) StrLen(key string) int {
	e.mu.RLock()
	defer e.mu.RUnlock()
	item, exists := e.items[key]
	if !exists {
		return -2
	}
	str, ok := item.Value.(string)
	if !ok {
		return -1
	}
	return len(str)
}

// Type returns the data type of the value at key.
func (e *Engine) Type(key string) DataType {
	e.mu.RLock()
	defer e.mu.RUnlock()
	item, exists := e.items[key]
	if !exists {
		return 0 // none
	}
	return item.DataType
}

// Keys returns all keys matching the given glob-style pattern.
// Supported wildcards: * (any sequence), ? (single char), [abc] (set).
// An empty pattern matches all keys.
func (e *Engine) Keys(pattern string) []string {
	e.mu.RLock()
	defer e.mu.RUnlock()
	now := time.Now()
	var result []string
	for key, item := range e.items {
		if !item.ExpireAt.IsZero() && now.After(item.ExpireAt) {
			continue
		}
		if pattern == "" || matchPattern(key, pattern) {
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
	now := time.Now()
	var keys []string
	for key, item := range e.items {
		if !item.ExpireAt.IsZero() && now.After(item.ExpireAt) {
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
// number of new fields added.
func (e *Engine) HSet(key string, fields map[string]string) int {
	e.mu.Lock()
	defer e.mu.Unlock()
	item, exists := e.items[key]
	if !exists {
		item = Item{Key: key, DataType: HASH, Value: make(map[string]string), ExpireAt: time.Time{}}
	}
	hash, ok := item.Value.(map[string]string)
	if !ok {
		return -1 // wrong type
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
	return added
}

// HGet returns the value of a field in the hash stored at key.
func (e *Engine) HGet(key, field string) (string, bool) {
	e.mu.RLock()
	defer e.mu.RUnlock()
	item, exists := e.items[key]
	if !exists {
		return "", false
	}
	hash, ok := item.Value.(map[string]string)
	if !ok {
		return "", false
	}
	val, found := hash[field]
	return val, found
}

// HGetAll returns all fields and values in the hash stored at key.
func (e *Engine) HGetAll(key string) map[string]string {
	e.mu.RLock()
	defer e.mu.RUnlock()
	item, exists := e.items[key]
	if !exists {
		return nil
	}
	hash, ok := item.Value.(map[string]string)
	if !ok {
		return nil
	}
	return hash
}

// HDel removes the specified fields from the hash stored at key and returns
// the number of fields removed.
func (e *Engine) HDel(key string, fields ...string) int {
	e.mu.Lock()
	defer e.mu.Unlock()
	item, exists := e.items[key]
	if !exists {
		return 0
	}
	hash, ok := item.Value.(map[string]string)
	if !ok {
		return 0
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
	return removed
}

// HExists returns true if the field exists in the hash stored at key.
func (e *Engine) HExists(key, field string) bool {
	e.mu.RLock()
	defer e.mu.RUnlock()
	item, exists := e.items[key]
	if !exists {
		return false
	}
	hash, ok := item.Value.(map[string]string)
	if !ok {
		return false
	}
	_, found := hash[field]
	return found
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
