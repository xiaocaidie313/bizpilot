package service

import (
	"encoding/json"
	"testing"
)

func TestEvidencePointerPreservesNullNumbersAndEscapes(t *testing.T) {
	value := map[string]any{"a/b": map[string]any{"~key": []any{nil, json.Number("9007199254740993")}}}
	v, e := evidencePointer(value, "/a~1b/~0key/0")
	if e != nil || v != nil {
		t.Fatal("null changed", v, e)
	}
	v, e = evidencePointer(value, "/a~1b/~0key/1")
	if e != nil || v != json.Number("9007199254740993") {
		t.Fatal("number changed", v, e)
	}
	for _, path := range []string{"/a~2b", "/a~1b/~0key/-1", "/a~1b/~0key/8", "/missing"} {
		if _, e = evidencePointer(value, path); e == nil {
			t.Fatal("invalid pointer accepted", path)
		}
	}
}
