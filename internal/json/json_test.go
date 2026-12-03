package json

import (
	"testing"
)

func TestParsePath(t *testing.T) {
	// Valid paths. ""/".$"/"$" produce a root-only path (len 1).
	// Other paths contain only the segments (root is implicit).
	cases := []struct {
		input string
		len   int
	}{
		{"", 1},
		{".", 1},
		{"$", 1},
		{".foo", 1},
		{"$.foo", 1},
		{".foo.bar", 2},
		{"$.foo.bar", 2},
		{"[0]", 1},
		{"$[0]", 1},
		{".foo[0].bar", 3},
	}

	for _, c := range cases {
		path, err := ParsePath(c.input)
		if err != nil {
			t.Errorf("ParsePath(%q) unexpected error: %v", c.input, err)
			continue
		}
		if len(path) != c.len {
			t.Errorf("ParsePath(%q) len=%d, want %d", c.input, len(path), c.len)
		}
	}

	// Invalid paths
	invalid := []string{".foo.", "$.", "[x]", ".foo["}
	for _, c := range invalid {
		if _, err := ParsePath(c); err == nil {
			t.Errorf("ParsePath(%q) expected error, got nil", c)
		}
	}
}

func TestJSONSetGet(t *testing.T) {
	doc := []byte(`{"name":"John","age":30,"tags":["go","redis"]}`)

	// Get root
	path, _ := ParsePath(".")
	val, err := Get(doc, path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	m, ok := val.(map[string]any)
	if !ok {
		t.Fatalf("expected map, got %T", val)
	}
	if m["name"] != "John" {
		t.Errorf("expected name=John, got %v", m["name"])
	}

	// Get nested
	path, _ = ParsePath(".name")
	val, err = Get(doc, path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if val != "John" {
		t.Errorf("expected John, got %v", val)
	}

	// Get array element
	path, _ = ParsePath(".tags[0]")
	val, err = Get(doc, path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if val != "go" {
		t.Errorf("expected go, got %v", val)
	}

	// Get string representation
	s, err := GetString(doc, ParsePathMust(t, ".age"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if s != "30" {
		t.Errorf("expected 30, got %s", s)
	}
}

func TestJSONSet(t *testing.T) {
	doc := []byte(`{"name":"John"}`)

	// Set existing field
	path, _ := ParsePath(".name")
	newDoc, err := Set(doc, path, []byte(`"Jane"`))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	s, _ := GetString(newDoc, path)
	if s != `"Jane"` {
		t.Errorf("expected \"Jane\", got %s", s)
	}

	// Set new field
	path, _ = ParsePath(".age")
	newDoc, err = Set(newDoc, path, []byte(`25`))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	s, _ = GetString(newDoc, path)
	if s != "25" {
		t.Errorf("expected 25, got %s", s)
	}

	// Set nested
	path, _ = ParsePath(".addr.city")
	newDoc, err = Set(newDoc, path, []byte(`"NYC"`))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	s, _ = GetString(newDoc, path)
	if s != `"NYC"` {
		t.Errorf("expected \"NYC\", got %s", s)
	}

	// Set root
	path, _ = ParsePath(".")
	newDoc, err = Set(newDoc, path, []byte(`"root value"`))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	s, _ = GetString(newDoc, path)
	if s != `"root value"` {
		t.Errorf("expected \"root value\", got %s", s)
	}
}

func TestJSONDel(t *testing.T) {
	doc := []byte(`{"name":"John","age":30,"city":"NYC"}`)

	path, _ := ParsePath(".age")
	newDoc, removed, err := Del(doc, path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if removed != 1 {
		t.Fatalf("expected 1 removed, got %d", removed)
	}

	_, _, exists, err := navigate(newDoc, ParsePathMust(t, ".age"), false)
	if err == nil {
		t.Fatal("expected error after delete")
	}
	_ = exists

	s, _ := GetString(newDoc, ParsePathMust(t, ".name"))
	if s != `"John"` {
		t.Errorf("expected \"John\", got %s", s)
	}
}

func TestJSONDelArrayElement(t *testing.T) {
	doc := []byte(`{"tags":["a","b","c"]}`)

	path, _ := ParsePath(".tags[1]")
	newDoc, removed, err := Del(doc, path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if removed != 1 {
		t.Fatalf("expected 1 removed, got %d", removed)
	}

	got, err := GetString(newDoc, ParsePathMust(t, ".tags"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != `["a","c"]` {
		t.Errorf("expected [\"a\",\"c\"], got %s", got)
	}
}

func TestJSONDelRootArrayElement(t *testing.T) {
	doc := []byte(`["a","b","c"]`)

	path, _ := ParsePath("[0]")
	newDoc, removed, err := Del(doc, path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if removed != 1 {
		t.Fatalf("expected 1 removed, got %d", removed)
	}
	if string(newDoc) != `["b","c"]` {
		t.Errorf("expected [\"b\",\"c\"], got %s", newDoc)
	}
}

func TestJSONDelNotFound(t *testing.T) {
	doc := []byte(`{"name":"John"}`)

	path, _ := ParsePath(".missing")
	newDoc, removed, err := Del(doc, path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if removed != 0 {
		t.Fatalf("expected 0 removed, got %d", removed)
	}
	if string(newDoc) != `{"name":"John"}` {
		t.Errorf("document should be unchanged, got %s", newDoc)
	}
}

func TestJSONType(t *testing.T) {
	doc := []byte(`{"name":"John","age":30,"tags":["a","b"],"active":true}`)

	tests := []struct {
		path string
		want string
	}{
		{".", "object"},
		{".name", "string"},
		{".age", "number"},
		{".tags", "array"},
		{".active", "boolean"},
		{".missing", "null"},
	}

	for _, c := range tests {
		path, _ := ParsePath(c.path)
		got, err := Type(doc, path)
		if err != nil {
			t.Errorf("Type(%q) unexpected error: %v", c.path, err)
			continue
		}
		if got != c.want {
			t.Errorf("Type(%q) = %q, want %q", c.path, got, c.want)
		}
	}
}

func TestJSONInvalidDoc(t *testing.T) {
	path, _ := ParsePath(".")
	if _, err := Get([]byte(`not json`), path); err == nil {
		t.Fatal("expected error for invalid JSON")
	}
}

func TestJSONInvalidPath(t *testing.T) {
	doc := []byte(`{}`)
	// Nil path is treated as root.
	val, err := Get(doc, nil)
	if err != nil {
		t.Fatalf("unexpected error for nil path: %v", err)
	}
	if val == nil {
		t.Fatal("expected empty map for root")
	}

	// Truly invalid path strings should error.
	if _, err := ParsePath(".foo."); err == nil {
		t.Fatal("expected error for malformed path")
	}
}

// ParsePathMust parses a path or fails the test.
func ParsePathMust(t *testing.T, s string) Path {
	t.Helper()
	path, err := ParsePath(s)
	if err != nil {
		t.Fatalf("ParsePath(%q) unexpected error: %v", s, err)
	}
	return path
}
