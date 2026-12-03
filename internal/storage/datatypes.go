package storage

import "time"

// RedisObject represents a value with its associated data type and TTL.
type RedisObject struct {
	Type     DataType
	Encoding any
	TTL      time.Time
}
