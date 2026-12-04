package storage

import (
	"fmt"
	"sync"
	"testing"
	"time"
)

func TestSetAndGet(t *testing.T) {
	e := NewEngine()

	if resp := e.Set("foo", "bar"); string(resp) != "+OK\r\n" {
		t.Fatalf("expected +OK, got %s", resp)
	}

	val, dt, exists, err := e.Get("foo")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !exists {
		t.Fatal("expected key to exist")
	}
	if dt != STRING {
		t.Fatalf("expected STRING, got %v", dt)
	}
	if val != "bar" {
		t.Fatalf("expected 'bar', got %v", val)
	}
}

func TestGetMissingKey(t *testing.T) {
	e := NewEngine()
	val, _, exists, err := e.Get("missing")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if exists {
		t.Fatal("expected key not to exist")
	}
	if val != nil {
		t.Fatalf("expected nil, got %v", val)
	}
}

func TestDel(t *testing.T) {
	e := NewEngine()
	e.Set("a", "1")
	e.Set("b", "2")
	e.Set("c", "3")

	if n := e.Del("a", "b"); n != 2 {
		t.Fatalf("expected 2 deleted, got %d", n)
	}
	if _, _, exists, _ := e.Get("a"); exists {
		t.Fatal("expected 'a' to be deleted")
	}
	if _, _, exists, _ := e.Get("c"); !exists {
		t.Fatal("expected 'c' to still exist")
	}
	if n := e.Del("nonexistent"); n != 0 {
		t.Fatalf("expected 0 deleted, got %d", n)
	}
}

func TestExists(t *testing.T) {
	e := NewEngine()
	e.Set("a", "1")
	e.Set("b", "2")

	if n := e.Exists("a", "b", "c"); n != 2 {
		t.Fatalf("expected 2 existing, got %d", n)
	}
}

func TestExpireAndTTL(t *testing.T) {
	e := NewEngine()
	e.Set("foo", "bar")

	// No expiry initially
	if ttl := e.TTL("foo"); ttl != -1 {
		t.Fatalf("expected -1 (no expiry), got %d", ttl)
	}

	// Set expiry
	if !e.Expire("foo", 1) {
		t.Fatal("expected Expire to return true")
	}

	ttl := e.TTL("foo")
	if ttl < 0 || ttl > 1 {
		t.Fatalf("expected TTL between 0 and 1, got %d", ttl)
	}

	// Non-existent key
	if ttl := e.TTL("missing"); ttl != -2 {
		t.Fatalf("expected -2 for missing key, got %d", ttl)
	}

	// Expiry on missing key
	if e.Expire("missing", 1) {
		t.Fatal("expected Expire to return false for missing key")
	}
}

func TestPersist(t *testing.T) {
	e := NewEngine()
	e.SetEx("foo", "bar", time.Hour)

	if !e.Persist("foo") {
		t.Fatal("expected Persist to return true")
	}
	if ttl := e.TTL("foo"); ttl != -1 {
		t.Fatalf("expected -1 after persist, got %d", ttl)
	}

	if e.Persist("missing") {
		t.Fatal("expected Persist to return false for missing key")
	}
}

func TestIncrDecr(t *testing.T) {
	e := NewEngine()

	// INCR on missing key
	val, err := e.Incr("counter")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if val != 1 {
		t.Fatalf("expected 1, got %d", val)
	}

	// INCR again
	val, err = e.Incr("counter")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if val != 2 {
		t.Fatalf("expected 2, got %d", val)
	}

	// DECR
	val, err = e.Decr("counter")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if val != 1 {
		t.Fatalf("expected 1, got %d", val)
	}

	// Wrong type
	e.Set("notanint", "hello")
	if _, err := e.Incr("notanint"); err == nil {
		t.Fatal("expected error for non-integer value")
	}
}

func TestIncrThenGet(t *testing.T) {
	e := NewEngine()
	e.Set("n", "5")

	val, err := e.Incr("n")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if val != 6 {
		t.Fatalf("expected 6, got %d", val)
	}

	// GET must still see a string, matching Redis.
	got, dt, exists, err := e.Get("n")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !exists || got != "6" {
		t.Fatalf("expected \"6\", got %v (%v)", got, exists)
	}
	if dt != STRING {
		t.Fatalf("expected STRING, got %v", dt)
	}
}

func TestExpireNonPositiveDeletes(t *testing.T) {
	e := NewEngine()
	e.Set("k", "v")

	if !e.Expire("k", 0) {
		t.Fatal("expected Expire to return true")
	}
	if _, _, exists, _ := e.Get("k"); exists {
		t.Fatal("expected key to be deleted by EXPIRE 0")
	}
}

func TestIncrByDecrBy(t *testing.T) {
	e := NewEngine()

	val, err := e.IncrBy("counter", 10)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if val != 10 {
		t.Fatalf("expected 10, got %d", val)
	}

	val, err = e.DecrBy("counter", 3)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if val != 7 {
		t.Fatalf("expected 7, got %d", val)
	}
}

func TestAppendAndStrLen(t *testing.T) {
	e := NewEngine()

	n, err := e.Append("greeting", "hello")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if n != 5 {
		t.Fatalf("expected 5, got %d", n)
	}

	n, err = e.Append("greeting", " world")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if n != 11 {
		t.Fatalf("expected 11, got %d", n)
	}

	if n, err := e.StrLen("greeting"); err != nil || n != 11 {
		t.Fatalf("expected 11, got %d (%v)", n, err)
	}

	// Redis semantics: a missing key has length 0.
	if n, err := e.StrLen("missing"); err != nil || n != 0 {
		t.Fatalf("expected 0 for missing key, got %d (%v)", n, err)
	}

	// Wrong type returns an error.
	e.HSet("hash", map[string]string{"f": "v"})
	if _, err := e.StrLen("hash"); err == nil {
		t.Fatal("expected error for non-string value")
	}
}

func TestType(t *testing.T) {
	e := NewEngine()
	e.Set("s", "hello")
	e.HSet("h", map[string]string{"f": "v"})
	e.Incr("i")

	if e.Type("s") != STRING {
		t.Fatal("expected STRING")
	}
	if e.Type("h") != HASH {
		t.Fatal("expected HASH")
	}
	// Redis stores integers as strings, so TYPE returns string after INCR.
	if e.Type("i") != STRING {
		t.Fatal("expected STRING after INCR")
	}
	if e.Type("missing") != 0 {
		t.Fatal("expected none (0)")
	}
}

func TestKeys(t *testing.T) {
	e := NewEngine()
	e.Set("user:1", "a")
	e.Set("user:2", "b")
	e.Set("session:1", "c")

	keys := e.Keys("user:*")
	if len(keys) != 2 {
		t.Fatalf("expected 2 keys, got %d: %v", len(keys), keys)
	}

	allKeys := e.Keys("*")
	if len(allKeys) != 3 {
		t.Fatalf("expected 3 keys, got %d: %v", len(allKeys), allKeys)
	}
}

func TestFlushDB(t *testing.T) {
	e := NewEngine()
	e.Set("a", "1")
	e.Set("b", "2")

	if n := e.FlushDB(); n != 2 {
		t.Fatalf("expected 2 deleted, got %d", n)
	}
	if e.DBSize() != 0 {
		t.Fatal("expected DB size 0")
	}
}

func TestRandomKey(t *testing.T) {
	e := NewEngine()
	if key := e.RandomKey(); key != "" {
		t.Fatalf("expected empty, got %s", key)
	}

	e.Set("a", "1")
	e.Set("b", "2")
	e.Set("c", "3")

	key := e.RandomKey()
	if key != "a" && key != "b" && key != "c" {
		t.Fatalf("unexpected key: %s", key)
	}
}

func TestHashOps(t *testing.T) {
	e := NewEngine()

	n, err := e.HSet("user", map[string]string{"name": "Alice", "age": "30"})
	if err != nil || n != 2 {
		t.Fatalf("expected 2 new fields, got %d (%v)", n, err)
	}
	n, err = e.HSet("user", map[string]string{"name": "Bob"})
	if err != nil || n != 0 {
		t.Fatalf("expected 0 new fields (name existed), got %d (%v)", n, err)
	}

	val, ok, err := e.HGet("user", "name")
	if err != nil || !ok || val != "Bob" {
		t.Fatalf("expected 'Bob', got %q (%v, %v)", val, ok, err)
	}

	if _, ok, err := e.HGet("user", "missing"); ok || err != nil {
		t.Fatalf("expected missing field to not exist, got ok=%v err=%v", ok, err)
	}

	all, err := e.HGetAll("user")
	if err != nil || len(all) != 2 {
		t.Fatalf("expected 2 fields, got %d (%v)", len(all), err)
	}

	n, err = e.HDel("user", "age")
	if err != nil || n != 1 {
		t.Fatalf("expected 1 deleted, got %d (%v)", n, err)
	}
	if ok, err := e.HExists("user", "age"); ok || err != nil {
		t.Fatalf("expected age to be deleted, got ok=%v err=%v", ok, err)
	}
	if ok, err := e.HExists("user", "name"); !ok || err != nil {
		t.Fatalf("expected name to still exist, got ok=%v err=%v", ok, err)
	}
}

func TestHashWrongType(t *testing.T) {
	e := NewEngine()
	e.Set("str", "value")

	if _, err := e.HSet("str", map[string]string{"f": "v"}); err == nil {
		t.Fatal("expected HSet on string key to error")
	}
	if _, _, err := e.HGet("str", "f"); err == nil {
		t.Fatal("expected HGet on string key to error")
	}
	if _, err := e.HGetAll("str"); err == nil {
		t.Fatal("expected HGetAll on string key to error")
	}
	if _, err := e.HDel("str", "f"); err == nil {
		t.Fatal("expected HDel on string key to error")
	}
	if _, err := e.HExists("str", "f"); err == nil {
		t.Fatal("expected HExists on string key to error")
	}
}

func TestSetEx(t *testing.T) {
	e := NewEngine()
	resp := e.SetEx("foo", "bar", time.Second)
	if string(resp) != "+OK\r\n" {
		t.Fatalf("expected +OK, got %s", resp)
	}

	val, _, exists, _ := e.Get("foo")
	if !exists || val != "bar" {
		t.Fatal("expected key to exist with value 'bar'")
	}

	// Wait for expiry
	time.Sleep(1500 * time.Millisecond)
	if _, _, exists, _ := e.Get("foo"); exists {
		t.Fatal("expected key to be expired")
	}
}

func TestSetExOverwritesWithoutTTL(t *testing.T) {
	e := NewEngine()
	e.SetEx("foo", "bar", time.Second)
	e.Set("foo", "baz") // overwrite without TTL

	// Should not expire since Set removed the TTL
	time.Sleep(1500 * time.Millisecond)
	val, _, exists, _ := e.Get("foo")
	if !exists || val != "baz" {
		t.Fatalf("expected key to persist after overwrite, got %v (%v)", val, exists)
	}
}

// =========================================================================
// Storage concurrency tests
// =========================================================================

func TestConcurrentSetGet(t *testing.T) {
	e := NewEngine()
	const workers = 32
	const ops = 1000

	var wg sync.WaitGroup
	errs := make(chan error, workers)

	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func(w int) {
			defer wg.Done()
			for i := 0; i < ops; i++ {
				key := fmt.Sprintf("key:%d:%d", w, i)
				e.Set(key, fmt.Sprintf("value:%d", i))
				val, _, exists, err := e.Get(key)
				if err != nil {
					errs <- fmt.Errorf("worker %d op %d: get error %v", w, i, err)
					return
				}
				if !exists || val != fmt.Sprintf("value:%d", i) {
					errs <- fmt.Errorf("worker %d op %d: expected value:%d, got %v (exists=%v)", w, i, i, val, exists)
					return
				}
				e.Del(key)
			}
		}(w)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	if e.DBSize() != 0 {
		t.Fatalf("expected DBSize 0 after all deletes, got %d", e.DBSize())
	}
}

func TestConcurrentIncr(t *testing.T) {
	e := NewEngine()
	const workers = 32
	const ops = 1000
	total := workers * ops

	var wg sync.WaitGroup
	errs := make(chan error, workers)

	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < ops; i++ {
				_, err := e.Incr("counter")
				if err != nil {
					errs <- fmt.Errorf("incr error: %v", err)
					return
				}
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}

	val, _, exists, err := e.Get("counter")
	if err != nil {
		t.Fatalf("get error: %v", err)
	}
	if !exists {
		t.Fatal("expected counter to exist")
	}
	if val != fmt.Sprintf("%d", total) {
		t.Fatalf("expected counter=%d, got %s", total, val)
	}
}

func TestConcurrentHSet(t *testing.T) {
	e := NewEngine()
	const workers = 16
	const ops = 500

	var wg sync.WaitGroup
	errs := make(chan error, workers)

	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func(w int) {
			defer wg.Done()
			for i := 0; i < ops; i++ {
				fields := map[string]string{
					fmt.Sprintf("field:%d", w): fmt.Sprintf("value:%d", i),
				}
				_, err := e.HSet(fmt.Sprintf("hash:%d", w), fields)
				if err != nil {
					errs <- fmt.Errorf("hset error: %v", err)
					return
				}
			}
		}(w)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}

	// Each hash should have workers fields written (last write wins per field).
	for w := 0; w < workers; w++ {
		hash, err := e.HGetAll(fmt.Sprintf("hash:%d", w))
		if err != nil {
			t.Fatalf("hgetall error: %v", err)
		}
		if len(hash) != 1 {
			t.Fatalf("expected 1 field in hash:%d, got %d", w, len(hash))
		}
	}
}

// Need to add sync and fmt imports
