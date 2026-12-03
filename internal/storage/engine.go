package storage

import (
	"container/heap"
	"strconv"
	"sync"
	"time"
)

type Engine struct {
	mu      sync.RWMutex
	items   map[string]Item
	ttlHeap *TTLHeap
}

type Item struct {
	Key      string
	ExpireAt time.Time
	Value    any
}

func NewEngine() *Engine {
	return &Engine{
		items:   make(map[string]Item),
		ttlHeap: &TTLHeap{},
	}
}

func (e *Engine) Set(key, value string) []byte {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.items[key] = Item{
		Key:      key,
		Value:    value,
		ExpireAt: time.Time{}, // no expiry by default
	}
	return []byte("+OK\r\n")
}

// SetEx stores key/value with a TTL and records the expiry in the TTL heap so
// the background checker can evict it.
func (e *Engine) SetEx(key, value string, d time.Duration) []byte {
	e.mu.Lock()
	defer e.mu.Unlock()
	expireAt := time.Now().Add(d)
	e.items[key] = Item{
		Key:      key,
		Value:    value,
		ExpireAt: expireAt,
	}
	heap.Push(e.ttlHeap, &Item{Key: key, ExpireAt: expireAt})
	return []byte("+OK\r\n")
}

func (e *Engine) Get(key string) []byte {
	e.mu.RLock()
	defer e.mu.RUnlock()

	item, exists := e.items[key]
	if !exists {
		return []byte("$-1\r\n")
	}
	if !item.ExpireAt.IsZero() && time.Now().After(item.ExpireAt) {
		return []byte("$-1\r\n")
	}

	value, ok := item.Value.(string)
	if !ok {
		return []byte("-ERR value is not a string\r\n")
	}

	return []byte("$" + strconv.Itoa(len(value)) + "\r\n" + value + "\r\n")
}
