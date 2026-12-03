package command

import (
	"strconv"
	"strings"
	"time"

	"github.com/RusimbiPatrick/redigo/internal/json"
	"github.com/RusimbiPatrick/redigo/internal/protocol"
	"github.com/RusimbiPatrick/redigo/internal/storage"
)

// Builtin registers all standard commands with the given registry.
//
// Arity follows the Redis convention: it counts the command name itself.
// For example, GET has arity 2 (command + key), and SET has arity -3
// (command + key + value, with optional trailing options).
func Builtin(reg *Registry, eng Engine) {
	reg.Register(&baseCommand{
		name:        "PING",
		arity:       -1,
		description: "Return PONG or the given message.",
		handler: func(args []string) []byte {
			if len(args) > 1 {
				return protocol.Error("wrong number of arguments for 'ping' command")
			}
			if len(args) == 0 {
				return protocol.SimpleString("PONG")
			}
			return protocol.BulkString(args[0])
		},
	})

	reg.Register(&baseCommand{
		name:        "ECHO",
		arity:       2,
		description: "Echo the given message.",
		handler: func(args []string) []byte {
			return protocol.BulkString(args[0])
		},
	})

	reg.Register(&baseCommand{
		name:        "SET",
		arity:       -3,
		description: "Set key to hold the string value. Optional: EX seconds.",
		handler: func(args []string) []byte {
			key, value := args[0], args[1]
			if len(args) == 2 {
				return eng.Set(key, value)
			}
			if len(args) == 4 && strings.ToUpper(args[2]) == "EX" {
				secs, err := strconv.Atoi(args[3])
				if err != nil || secs <= 0 {
					return protocol.Error("invalid expire time")
				}
				return eng.SetEx(key, value, time.Duration(secs)*time.Second)
			}
			return protocol.Error("syntax error")
		},
	})

	reg.Register(&baseCommand{
		name:        "GET",
		arity:       2,
		description: "Get the string value of key.",
		handler: func(args []string) []byte {
			val, _, exists, err := eng.Get(args[0])
			if err != nil {
				return protocol.Error(err.Error())
			}
			if !exists {
				return protocol.NullBulkString()
			}
			s, ok := val.(string)
			if !ok {
				return protocol.Error("WRONGTYPE Operation against a key holding the wrong kind of value")
			}
			return protocol.BulkString(s)
		},
	})

	reg.Register(&baseCommand{
		name:        "DEL",
		arity:       -2,
		description: "Delete one or more keys. Returns the number of keys deleted.",
		handler: func(args []string) []byte {
			return protocol.Integer(int64(eng.Del(args...)))
		},
	})

	reg.Register(&baseCommand{
		name:        "UNLINK",
		arity:       -2,
		description: "Alias for DEL. Removes the specified keys.",
		handler: func(args []string) []byte {
			return protocol.Integer(int64(eng.Del(args...)))
		},
	})

	reg.Register(&baseCommand{
		name:        "EXISTS",
		arity:       -2,
		description: "Return the number of keys that exist among the given keys.",
		handler: func(args []string) []byte {
			return protocol.Integer(int64(eng.Exists(args...)))
		},
	})

	reg.Register(&baseCommand{
		name:        "EXPIRE",
		arity:       3,
		description: "Set a TTL on key in seconds. Returns 1 if set, 0 if key does not exist.",
		handler: func(args []string) []byte {
			secs, err := strconv.Atoi(args[1])
			if err != nil {
				return protocol.Error("value is not an integer or out of range")
			}
			if eng.Expire(args[0], secs) {
				return protocol.Integer(1)
			}
			return protocol.Integer(0)
		},
	})

	reg.Register(&baseCommand{
		name:        "TTL",
		arity:       2,
		description: "Return the time to live for key in seconds. -2 if key does not exist, -1 if no expiry.",
		handler: func(args []string) []byte {
			return protocol.Integer(int64(eng.TTL(args[0])))
		},
	})

	reg.Register(&baseCommand{
		name:        "PERSIST",
		arity:       2,
		description: "Remove the TTL from key. Returns 1 if the TTL was removed, 0 otherwise.",
		handler: func(args []string) []byte {
			if eng.Persist(args[0]) {
				return protocol.Integer(1)
			}
			return protocol.Integer(0)
		},
	})

	reg.Register(&baseCommand{
		name:        "INCR",
		arity:       2,
		description: "Increment the integer value of key by 1.",
		handler: func(args []string) []byte {
			val, err := eng.Incr(args[0])
			if err != nil {
				return protocol.Error(err.Error())
			}
			return protocol.Integer(val)
		},
	})

	reg.Register(&baseCommand{
		name:        "DECR",
		arity:       2,
		description: "Decrement the integer value of key by 1.",
		handler: func(args []string) []byte {
			val, err := eng.Decr(args[0])
			if err != nil {
				return protocol.Error(err.Error())
			}
			return protocol.Integer(val)
		},
	})

	reg.Register(&baseCommand{
		name:        "INCRBY",
		arity:       3,
		description: "Increment the integer value of key by the given amount.",
		handler: func(args []string) []byte {
			delta, err := strconv.ParseInt(args[1], 10, 64)
			if err != nil {
				return protocol.Error("value is not an integer or out of range")
			}
			val, err := eng.IncrBy(args[0], delta)
			if err != nil {
				return protocol.Error(err.Error())
			}
			return protocol.Integer(val)
		},
	})

	reg.Register(&baseCommand{
		name:        "DECRBY",
		arity:       3,
		description: "Decrement the integer value of key by the given amount.",
		handler: func(args []string) []byte {
			delta, err := strconv.ParseInt(args[1], 10, 64)
			if err != nil {
				return protocol.Error("value is not an integer or out of range")
			}
			val, err := eng.DecrBy(args[0], delta)
			if err != nil {
				return protocol.Error(err.Error())
			}
			return protocol.Integer(val)
		},
	})

	reg.Register(&baseCommand{
		name:        "APPEND",
		arity:       3,
		description: "Append value to the string at key and return the new length.",
		handler: func(args []string) []byte {
			n, err := eng.Append(args[0], args[1])
			if err != nil {
				return protocol.Error(err.Error())
			}
			return protocol.Integer(int64(n))
		},
	})

	reg.Register(&baseCommand{
		name:        "STRLEN",
		arity:       2,
		description: "Return the byte length of the string value at key.",
		handler: func(args []string) []byte {
			n, err := eng.StrLen(args[0])
			if err != nil {
				return protocol.Error(err.Error())
			}
			return protocol.Integer(int64(n))
		},
	})

	reg.Register(&baseCommand{
		name:        "TYPE",
		arity:       2,
		description: "Return the type of the value at key (string, hash, json, none).",
		handler: func(args []string) []byte {
			return protocol.SimpleString(eng.Type(args[0]).String())
		},
	})

	reg.Register(&baseCommand{
		name:        "KEYS",
		arity:       2,
		description: "Return all keys matching the given glob-style pattern.",
		handler: func(args []string) []byte {
			keys := eng.Keys(args[0])
			return protocol.Array(keys)
		},
	})

	reg.Register(&baseCommand{
		name:        "FLUSHDB",
		arity:       -1,
		description: "Remove all keys from the store. Returns the number of keys deleted.",
		handler: func(args []string) []byte {
			return protocol.Integer(int64(eng.FlushDB()))
		},
	})

	reg.Register(&baseCommand{
		name:        "FLUSHALL",
		arity:       -1,
		description: "Alias for FLUSHDB. Remove all keys from the store.",
		handler: func(args []string) []byte {
			return protocol.Integer(int64(eng.FlushDB()))
		},
	})

	reg.Register(&baseCommand{
		name:        "DBSIZE",
		arity:       1,
		description: "Return the number of keys in the store.",
		handler: func(args []string) []byte {
			return protocol.Integer(int64(eng.DBSize()))
		},
	})

	reg.Register(&baseCommand{
		name:        "RANDOMKEY",
		arity:       1,
		description: "Return a random key from the store.",
		handler: func(args []string) []byte {
			key := eng.RandomKey()
			if key == "" {
				return protocol.NullBulkString()
			}
			return protocol.BulkString(key)
		},
	})

	// ---- Hash commands ----

	reg.Register(&baseCommand{
		name:        "HSET",
		arity:       -4,
		description: "Set the specified fields in the hash stored at key. Returns the number of new fields added.",
		handler: func(args []string) []byte {
			if (len(args)-1)%2 != 0 {
				return protocol.Error("wrong number of arguments for 'hset' command")
			}
			key := args[0]
			fields := make(map[string]string)
			for i := 1; i+1 < len(args); i += 2 {
				fields[args[i]] = args[i+1]
			}
			n, err := eng.HSet(key, fields)
			if err != nil {
				return protocol.Error(err.Error())
			}
			return protocol.Integer(int64(n))
		},
	})

	reg.Register(&baseCommand{
		name:        "HGET",
		arity:       3,
		description: "Get the value of a hash field.",
		handler: func(args []string) []byte {
			val, ok, err := eng.HGet(args[0], args[1])
			if err != nil {
				return protocol.Error(err.Error())
			}
			if !ok {
				return protocol.NullBulkString()
			}
			return protocol.BulkString(val)
		},
	})

	reg.Register(&baseCommand{
		name:        "HGETALL",
		arity:       2,
		description: "Return all fields and values of the hash stored at key.",
		handler: func(args []string) []byte {
			hash, err := eng.HGetAll(args[0])
			if err != nil {
				return protocol.Error(err.Error())
			}
			if hash == nil {
				return protocol.Array(nil)
			}
			items := make([]string, 0, len(hash)*2)
			for k, v := range hash {
				items = append(items, k, v)
			}
			return protocol.Array(items)
		},
	})

	reg.Register(&baseCommand{
		name:        "HDEL",
		arity:       -3,
		description: "Delete one or more hash fields. Returns the number of fields removed.",
		handler: func(args []string) []byte {
			n, err := eng.HDel(args[0], args[1:]...)
			if err != nil {
				return protocol.Error(err.Error())
			}
			return protocol.Integer(int64(n))
		},
	})

	reg.Register(&baseCommand{
		name:        "HEXISTS",
		arity:       3,
		description: "Return 1 if the hash field exists, 0 otherwise.",
		handler: func(args []string) []byte {
			ok, err := eng.HExists(args[0], args[1])
			if err != nil {
				return protocol.Error(err.Error())
			}
			if ok {
				return protocol.Integer(1)
			}
			return protocol.Integer(0)
		},
	})

	// ---- JSON commands ----

	reg.Register(&baseCommand{
		name:        "JSON.SET",
		arity:       4,
		description: "Set JSON value at path in the document stored at key.",
		handler: func(args []string) []byte {
			key := args[0]
			pathStr := args[1]
			valueStr := args[2]

			path, err := json.ParsePath(pathStr)
			if err != nil {
				return protocol.Error("invalid JSON path: " + pathStr)
			}

			val, _, exists, err := eng.Get(key)
			if err != nil {
				return protocol.Error(err.Error())
			}

			var doc []byte
			if !exists {
				// Key doesn't exist: only allowed if path is root.
				if len(path) == 1 && path[0].Type == json.PartRoot {
					doc = []byte(valueStr)
				} else {
					return protocol.Error("key does not exist")
				}
			} else {
				s, ok := val.(string)
				if !ok {
					return protocol.Error("WRONGTYPE key does not hold a JSON document")
				}
				doc = []byte(s)
			}

			newDoc, err := json.Set(doc, path, []byte(valueStr))
			if err != nil {
				return protocol.Error(err.Error())
			}

			return eng.SetRaw(key, string(newDoc), storage.JSON)
		},
	})

	reg.Register(&baseCommand{
		name:        "JSON.GET",
		arity:       3,
		description: "Get JSON value at path from the document stored at key.",
		handler: func(args []string) []byte {
			key := args[0]
			pathStr := args[1]

			path, err := json.ParsePath(pathStr)
			if err != nil {
				return protocol.Error("invalid JSON path: " + pathStr)
			}

			val, _, exists, err := eng.Get(key)
			if err != nil {
				return protocol.Error(err.Error())
			}
			if !exists {
				return protocol.NullBulkString()
			}
			s, ok := val.(string)
			if !ok {
				return protocol.Error("WRONGTYPE key does not hold a JSON document")
			}

			result, err := json.GetString([]byte(s), path)
			if err != nil {
				return protocol.Error(err.Error())
			}
			return protocol.BulkString(result)
		},
	})

	reg.Register(&baseCommand{
		name:        "JSON.DEL",
		arity:       3,
		description: "Delete the value at path in the JSON document stored at key.",
		handler: func(args []string) []byte {
			key := args[0]
			pathStr := args[1]

			path, err := json.ParsePath(pathStr)
			if err != nil {
				return protocol.Error("invalid JSON path: " + pathStr)
			}

			// Deleting the root deletes the whole key (RedisJSON semantics).
			if len(path) == 1 && path[0].Type == json.PartRoot {
				return protocol.Integer(int64(eng.Del(key)))
			}

			val, _, exists, err := eng.Get(key)
			if err != nil {
				return protocol.Error(err.Error())
			}
			if !exists {
				return protocol.Integer(0)
			}
			s, ok := val.(string)
			if !ok {
				return protocol.Error("WRONGTYPE key does not hold a JSON document")
			}

			newDoc, removed, err := json.Del([]byte(s), path)
			if err != nil {
				return protocol.Error(err.Error())
			}

			eng.SetRaw(key, string(newDoc), storage.JSON)
			return protocol.Integer(int64(removed))
		},
	})

	reg.Register(&baseCommand{
		name:        "JSON.TYPE",
		arity:       3,
		description: "Return the type of the JSON value at path.",
		handler: func(args []string) []byte {
			key := args[0]
			pathStr := args[1]

			path, err := json.ParsePath(pathStr)
			if err != nil {
				return protocol.Error("invalid JSON path: " + pathStr)
			}

			val, _, exists, err := eng.Get(key)
			if err != nil {
				return protocol.Error(err.Error())
			}
			if !exists {
				return protocol.NullBulkString()
			}
			s, ok := val.(string)
			if !ok {
				return protocol.Error("WRONGTYPE key does not hold a JSON document")
			}

			t, err := json.Type([]byte(s), path)
			if err != nil {
				return protocol.Error(err.Error())
			}
			return protocol.BulkString(t)
		},
	})

	// ---- Server commands ----

	reg.Register(&baseCommand{
		name:        "INFO",
		arity:       -1,
		description: "Return server information and statistics.",
		handler: func(args []string) []byte {
			if len(args) > 1 {
				return protocol.Error("wrong number of arguments for 'info' command")
			}
			var section string
			if len(args) == 1 {
				section = strings.ToLower(args[0])
			}
			var sb strings.Builder
			if section == "" || section == "server" {
				sb.WriteString("# Server\r\n")
				sb.WriteString("redis_version:1.0.0\r\n")
				sb.WriteString("redis_mode:standalone\r\n")
				sb.WriteString("os:Go\r\n")
				sb.WriteString("tcp_port:6389\r\n")
			}
			if section == "" || section == "keyspace" {
				sb.WriteString("# Keyspace\r\n")
				sb.WriteString("db0:keys=" + strconv.Itoa(eng.DBSize()) + ",expires=0\r\n")
			}
			return protocol.BulkString(sb.String())
		},
	})
}

// Compile-time check that *storage.Engine satisfies command.Engine.
var _ Engine = (*storage.Engine)(nil)
