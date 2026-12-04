package storage

import (
	"testing"
)

func BenchmarkSetGet(b *testing.B) {
	e := NewEngine()
	e.Set("bench_key", "bench_value")

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		e.Set("bench_key", "bench_value")
		_, _, _, _ = e.Get("bench_key")
	}
}

func BenchmarkIncr(b *testing.B) {
	e := NewEngine()

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = e.Incr("bench_counter")
	}
}

func BenchmarkHSetHGetAll(b *testing.B) {
	e := NewEngine()
	fields := make(map[string]string)
	for i := 0; i < 10; i++ {
		fields[fieldKey(i)] = fieldValue(i)
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		e.HSet("bench_hash", fields)
		e.HGetAll("bench_hash")
	}
}

func fieldKey(i int) string   { return "field" + itoa(i) }
func fieldValue(i int) string { return "value" + itoa(i) }

func itoa(i int) string {
	if i == 0 {
		return "0"
	}
	var buf [20]byte
	pos := len(buf)
	neg := false
	if i < 0 {
		neg = true
		i = -i
	}
	for i > 0 {
		pos--
		buf[pos] = byte('0' + i%10)
		i /= 10
	}
	if neg {
		pos--
		buf[pos] = '-'
	}
	return string(buf[pos:])
}
