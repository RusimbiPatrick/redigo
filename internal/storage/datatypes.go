package storage

import "time"

type DataType int

const (
	STRING DataType = iota
	LIST
	HASH
	SET
	ZSET
)

type RedisObject struct {
	Type     DataType
	Encoding any
	TTL      time.Time
}
