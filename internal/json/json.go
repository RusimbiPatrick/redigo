package json

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// PartType identifies the kind of step in a JSONPath.
type PartType int

const (
	PartRoot PartType = iota
	PartObject
	PartArray
)

// Part is a single step in a JSONPath expression.
type Part struct {
	Type  PartType
	Key   string // used for object access
	Index int    // used for array access
}

// Path is a parsed JSONPath expression (e.g. $.foo.bar[0].baz).
type Path []Part

// ErrInvalidPath is returned when a JSONPath expression cannot be parsed.
var ErrInvalidPath = errors.New("invalid JSONPath")

// ErrPathNotFound is returned when a path does not exist in the document.
var ErrPathNotFound = errors.New("path not found")

// ErrWrongType is returned when a path segment cannot be traversed.
var ErrWrongType = errors.New("wrong type at path segment")

// ParsePath parses a JSONPath expression into a Path.
// Supported syntax:
//
//	$          - root document
//	$.foo      - object member
//	$.foo.bar  - nested object member
//	$[0]       - array element by index
//	$.foo[0].bar - mixed access
//	.          - root document (shorthand)
//	(empty)    - root document
func ParsePath(s string) (Path, error) {
	s = strings.TrimSpace(s)
	if s == "" || s == "$" || s == "." {
		return Path{{Type: PartRoot}}, nil
	}

	// Strip optional leading '$'.
	if strings.HasPrefix(s, "$") {
		s = s[1:]
	}

	var path Path
	for len(s) > 0 {
		if s[0] == '.' {
			s = s[1:]
			key, rest, err := readKey(s)
			if err != nil {
				return nil, ErrInvalidPath
			}
			path = append(path, Part{Type: PartObject, Key: key})
			s = rest
			continue
		}
		if s[0] == '[' {
			s = s[1:]
			index, rest, err := readIndex(s)
			if err != nil {
				return nil, ErrInvalidPath
			}
			path = append(path, Part{Type: PartArray, Index: index})
			s = rest
			continue
		}
		return nil, ErrInvalidPath
	}

	if len(path) == 0 {
		// Input was just "$" with nothing after it.
		return Path{{Type: PartRoot}}, nil
	}
	return path, nil
}

// readKey reads an object key (unquoted or double-quoted).
func readKey(s string) (string, string, error) {
	if len(s) == 0 {
		return "", "", ErrInvalidPath
	}
	if s[0] == '"' {
		end := strings.IndexByte(s[1:], '"')
		if end < 0 {
			return "", "", ErrInvalidPath
		}
		return s[1 : end+1], s[end+2:], nil
	}
	i := 0
	for i < len(s) && s[i] != '.' && s[i] != '[' {
		i++
	}
	return s[:i], s[i:], nil
}

// readIndex reads an array index ([n]).
func readIndex(s string) (int, string, error) {
	if len(s) == 0 {
		return 0, "", ErrInvalidPath
	}
	end := strings.IndexByte(s, ']')
	if end < 0 {
		return 0, "", ErrInvalidPath
	}
	idx, err := strconv.Atoi(s[:end])
	if err != nil {
		return 0, "", ErrInvalidPath
	}
	return idx, s[end+1:], nil
}

// step records a mutation point: a container and the key/index within it.
type step struct {
	container any
	key       string // for maps
	idx       int    // for slices
	isMap     bool
}

// navigate walks the document following path. It returns the (possibly
// replaced) root, the target value at path, and a setter function that
// replaces the target with a new value. If create is true, missing
// intermediate objects/arrays are created.
func navigate(root any, path Path, create bool) (newRoot any, target any, set func(any) error, err error) {
	if len(path) == 0 || (len(path) == 1 && path[0].Type == PartRoot) {
		return root, root, nil, nil
	}

	var stack []step
	current := root
	newRoot = root

	for i, part := range path {
		if part.Type == PartRoot {
			continue
		}

		switch part.Type {
		case PartObject:
			m, ok := current.(map[string]any)
			if !ok {
				if create {
					m = make(map[string]any)
					if i > 0 {
						if err := setIn(stack[i-1], m); err != nil {
							return nil, nil, nil, err
						}
					} else {
						newRoot = m
					}
				} else {
					return nil, nil, nil, ErrWrongType
				}
			}
			val, exists := m[part.Key]
			if !exists {
				if create {
					val = make(map[string]any)
					m[part.Key] = val
				} else {
					return nil, nil, nil, ErrPathNotFound
				}
			}
			stack = append(stack, step{container: m, key: part.Key, isMap: true})
			current = val
		case PartArray:
			arr, ok := current.([]any)
			if !ok {
				if create {
					arr = []any{}
					if i > 0 {
						if err := setIn(stack[i-1], arr); err != nil {
							return nil, nil, nil, err
						}
					} else {
						newRoot = arr
					}
				} else {
					return nil, nil, nil, ErrWrongType
				}
			}
			if part.Index < 0 || part.Index >= len(arr) {
				if create {
					for len(arr) <= part.Index {
						arr = append(arr, nil)
					}
					if i > 0 {
						if err := setIn(stack[i-1], arr); err != nil {
							return nil, nil, nil, err
						}
					} else {
						newRoot = arr
					}
				} else {
					return nil, nil, nil, ErrPathNotFound
				}
			}
			stack = append(stack, step{container: arr, idx: part.Index, isMap: false})
			current = arr[part.Index]
		}
	}

	setter := func(v any) error {
		if len(stack) == 0 {
			return errors.New("cannot set root")
		}
		last := stack[len(stack)-1]
		if last.isMap {
			m := last.container.(map[string]any)
			m[last.key] = v
		} else {
			arr := last.container.([]any)
			arr[last.idx] = v
		}
		return nil
	}
	return newRoot, current, setter, nil
}

// setIn updates a parent container's child at the given step.
func setIn(s step, child any) error {
	if s.isMap {
		m := s.container.(map[string]any)
		m[s.key] = child
	} else {
		arr := s.container.([]any)
		arr[s.idx] = child
	}
	return nil
}

// Get extracts the value at path from a JSON document.
func Get(doc []byte, path Path) (any, error) {
	var root any
	if err := json.Unmarshal(doc, &root); err != nil {
		return nil, fmt.Errorf("invalid JSON document: %w", err)
	}
	_, target, _, err := navigate(root, path, false)
	if err != nil {
		return nil, err
	}
	return target, nil
}

// GetString extracts the value at path as a JSON-encoded string.
func GetString(doc []byte, path Path) (string, error) {
	val, err := Get(doc, path)
	if err != nil {
		return "", err
	}
	if val == nil {
		return "null", nil
	}
	b, err := json.Marshal(val)
	if err != nil {
		return "", fmt.Errorf("marshal value: %w", err)
	}
	return string(b), nil
}

// Set sets the value at path in a JSON document and returns the new document.
// If path is root, the entire document is replaced.
func Set(doc []byte, path Path, value []byte) ([]byte, error) {
	var root any
	if err := json.Unmarshal(doc, &root); err != nil {
		return nil, fmt.Errorf("invalid JSON document: %w", err)
	}

	var target any
	if err := json.Unmarshal(value, &target); err != nil {
		return nil, fmt.Errorf("invalid JSON value: %w", err)
	}

	if len(path) == 1 && path[0].Type == PartRoot {
		return json.Marshal(target)
	}

	newRoot, _, setter, err := navigate(root, path, true)
	if err != nil {
		return nil, err
	}
	if err := setter(target); err != nil {
		return nil, err
	}

	return json.Marshal(newRoot)
}

// Del removes the value at path and returns the new document and the number
// of elements removed (0 or 1).
func Del(doc []byte, path Path) ([]byte, int, error) {
	var root any
	if err := json.Unmarshal(doc, &root); err != nil {
		return nil, 0, fmt.Errorf("invalid JSON document: %w", err)
	}

	if len(path) == 1 && path[0].Type == PartRoot {
		return []byte("null"), 1, nil
	}

	// Navigate to the parent of the target. We also need the grandparent
	// when the target is an array element (slice headers are copied by value).
	parentPath := path[:len(path)-1]
	last := path[len(path)-1]

	grandParent, parent, _, err := navigate2(root, parentPath, false)
	if err != nil {
		if errors.Is(err, ErrPathNotFound) {
			b, _ := json.Marshal(root)
			return b, 0, nil
		}
		return nil, 0, err
	}

	switch last.Type {
	case PartObject:
		m, ok := parent.(map[string]any)
		if !ok {
			return nil, 0, ErrWrongType
		}
		if _, exists := m[last.Key]; !exists {
			b, _ := json.Marshal(root)
			return b, 0, nil
		}
		delete(m, last.Key)
	case PartArray:
		arr, ok := parent.([]any)
		if !ok {
			return nil, 0, ErrWrongType
		}
		if last.Index < 0 || last.Index >= len(arr) {
			b, _ := json.Marshal(root)
			return b, 0, nil
		}
		arr = append(arr[:last.Index], arr[last.Index+1:]...)
		if grandParent != nil {
			if err := setInContainer(grandParent, parentPath[len(parentPath)-1], arr); err != nil {
				return nil, 0, err
			}
		} else {
			// The parent IS the root (path has length 2: $[0]).
			root = arr
		}
	default:
		return nil, 0, errors.New("cannot delete at root")
	}

	b, err := json.Marshal(root)
	if err != nil {
		return nil, 0, fmt.Errorf("marshal result: %w", err)
	}
	return b, 1, nil
}

// navigate2 is like navigate but also returns the grandparent container and
// the final step of the parent path, so callers can splice slices.
func navigate2(root any, path Path, create bool) (grandParent any, parent any, set func(any) error, err error) {
	if len(path) == 0 {
		return nil, root, nil, nil
	}
	if len(path) == 1 && path[0].Type == PartRoot {
		return nil, root, nil, nil
	}

	var stack []step
	current := root
	var gp any // grandparent: container before parent

	for i, part := range path {
		if part.Type == PartRoot {
			continue
		}
		if i == len(path)-1 {
			// This is the parent step; gp is its container.
			gp = current
		}

		switch part.Type {
		case PartObject:
			m, ok := current.(map[string]any)
			if !ok {
				if create {
					m = make(map[string]any)
					if i > 0 {
						if err := setIn(stack[i-1], m); err != nil {
							return nil, nil, nil, err
						}
					}
				} else {
					return nil, nil, nil, ErrWrongType
				}
			}
			val, exists := m[part.Key]
			if !exists {
				if create {
					val = make(map[string]any)
					m[part.Key] = val
				} else {
					return nil, nil, nil, ErrPathNotFound
				}
			}
			stack = append(stack, step{container: m, key: part.Key, isMap: true})
			current = val
		case PartArray:
			arr, ok := current.([]any)
			if !ok {
				if create {
					arr = []any{}
					if i > 0 {
						if err := setIn(stack[i-1], arr); err != nil {
							return nil, nil, nil, err
						}
					}
				} else {
					return nil, nil, nil, ErrWrongType
				}
			}
			if part.Index < 0 || part.Index >= len(arr) {
				if create {
					for len(arr) <= part.Index {
						arr = append(arr, nil)
					}
					if i > 0 {
						if err := setIn(stack[i-1], arr); err != nil {
							return nil, nil, nil, err
						}
					}
				} else {
					return nil, nil, nil, ErrPathNotFound
				}
			}
			stack = append(stack, step{container: arr, idx: part.Index, isMap: false})
			current = arr[part.Index]
		}
	}

	setter := func(v any) error {
		if len(stack) == 0 {
			return errors.New("cannot set root")
		}
		last := stack[len(stack)-1]
		if last.isMap {
			m := last.container.(map[string]any)
			m[last.key] = v
		} else {
			arr := last.container.([]any)
			arr[last.idx] = v
		}
		return nil
	}
	return gp, current, setter, nil
}

// setInContainer sets a child value in a container (map or slice) identified
// by the last step of a path.
func setInContainer(container any, last Part, value any) error {
	switch last.Type {
	case PartObject:
		m, ok := container.(map[string]any)
		if !ok {
			return ErrWrongType
		}
		m[last.Key] = value
	case PartArray:
		arr, ok := container.([]any)
		if !ok {
			return ErrWrongType
		}
		if last.Index < 0 || last.Index >= len(arr) {
			return ErrPathNotFound
		}
		arr[last.Index] = value
	default:
		return errors.New("cannot set container at root")
	}
	return nil
}

// Type returns the type of the value at path.
func Type(doc []byte, path Path) (string, error) {
	val, err := Get(doc, path)
	if errors.Is(err, ErrPathNotFound) {
		return "null", nil
	}
	if err != nil {
		return "", err
	}
	if val == nil {
		return "null", nil
	}
	switch val.(type) {
	case map[string]any:
		return "object", nil
	case []any:
		return "array", nil
	case string:
		return "string", nil
	case float64:
		return "number", nil
	case bool:
		return "boolean", nil
	default:
		return "unknown", nil
	}
}
