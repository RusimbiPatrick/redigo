package protocol

import (
	"strconv"
)

// SimpleString formats a RESP simple string (+OK\r\n).
func SimpleString(s string) []byte {
	return []byte("+" + s + "\r\n")
}

// Error formats a RESP error (-ERR message\r\n).
func Error(s string) []byte {
	return []byte("-" + s + "\r\n")
}

// BulkString formats a RESP bulk string ($len\r\npayload\r\n). An empty
// string is encoded as a zero-length bulk string ($0\r\n\r\n), not as null;
// use NullBulkString for the null response.
func BulkString(s string) []byte {
	return []byte("$" + strconv.Itoa(len(s)) + "\r\n" + s + "\r\n")
}

// NullBulkString returns a RESP null bulk string ($-1\r\n).
func NullBulkString() []byte {
	return []byte("$-1\r\n")
}

// Integer formats a RESP integer (:\d+\r\n).
func Integer(n int64) []byte {
	return []byte(":" + strconv.FormatInt(n, 10) + "\r\n")
}

// Array formats a RESP array of bulk strings (*n\r\n...).
func Array(items []string) []byte {
	b := []byte("*" + strconv.Itoa(len(items)) + "\r\n")
	for _, item := range items {
		b = append(b, BulkString(item)...)
	}
	return b
}
