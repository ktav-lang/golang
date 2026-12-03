package ktav_test

// Reference: rust@1f7c717. The case from the consumer's language: insert
// and replace a nested object whose multiline String value carries
// significant leading spaces ("    four", "      six", LF separator).
// Reindenting the inserted/replaced compound must move the structural
// markers only — the verbatim data bytes stay intact — for LF and CRLF
// documents alike. Exercised through the PUBLIC native API (and the
// public pure API for parity); every result is compared byte-for-byte
// against the pinned expectation and re-parsed against an independent
// semantic oracle.

import (
	"testing"

	ktav "github.com/ktav-lang/golang"
	"github.com/ktav-lang/golang/pure"
)

func TestNativePublicNestedMultilineLeadingSpacesInsert(t *testing.T) {
	requireCabi(t)
	native, err := ktav.New(ktav.BackendNative)
	if err != nil {
		t.Fatalf("native Operations: %v", err)
	}
	value := map[string]any{"text": "    four\n      six"}
	semantic := map[string]any{
		"a": map[string]any{
			"x":     int64(1),
			"value": map[string]any{"text": "    four\n      six"},
		},
	}
	cases := []struct {
		name         string
		source, want string
	}{
		{"lf", "a: {\n    x: 1\n}\n",
			"a: {\n    x: 1\n    value: {\n        text: ((\n    four\n      six\n        ))\n    }\n}\n"},
		{"crlf", "a: {\r\n    x: 1\r\n}\r\n",
			"a: {\r\n    x: 1\r\n    value: {\r\n        text: ((\r\n    four\r\n      six\r\n        ))\r\n    }\r\n}\r\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			checkMutationOutput(t, func() (string, error) {
				return native.InsertValueSegments(tc.source, []string{"a", "value"}, value)
			}, tc.want, semantic)
			checkMutationOutput(t, func() (string, error) {
				return native.InsertValue(tc.source, "a.value", value)
			}, tc.want, semantic)
		})
	}
}

func TestNativePublicNestedMultilineLeadingSpacesReplace(t *testing.T) {
	requireCabi(t)
	native, err := ktav.New(ktav.BackendNative)
	if err != nil {
		t.Fatalf("native Operations: %v", err)
	}
	value := map[string]any{"text": "    four\n      six"}
	semantic := map[string]any{
		"a": map[string]any{
			"value": map[string]any{"text": "    four\n      six"},
		},
	}
	cases := []struct {
		name         string
		source, want string
	}{
		{"lf", "a: {\n    value: old\n}\n",
			"a: {\n    value: {\n        text: ((\n    four\n      six\n        ))\n    }\n}\n"},
		{"crlf", "a: {\r\n    value: old\r\n}\r\n",
			"a: {\r\n    value: {\r\n        text: ((\r\n    four\r\n      six\r\n        ))\r\n    }\r\n}\r\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			checkMutationOutput(t, func() (string, error) {
				return native.EditValueSegments(tc.source, []string{"a", "value"}, value)
			}, tc.want, semantic)
			checkMutationOutput(t, func() (string, error) {
				return native.EditValue(tc.source, "a.value", value)
			}, tc.want, semantic)
		})
	}
}

// The same two scenarios through the public pure API must produce the
// identical bytes (pure path carries the reindent fix in this repo;
// native follows the pinned core).
func TestPurePublicNestedMultilineLeadingSpacesInsertReplace(t *testing.T) {
	pureOps := pure.New()
	value := map[string]any{"text": "    four\n      six"}
	insertSemantic := map[string]any{
		"a": map[string]any{
			"x":     int64(1),
			"value": map[string]any{"text": "    four\n      six"},
		},
	}
	replaceSemantic := map[string]any{
		"a": map[string]any{
			"value": map[string]any{"text": "    four\n      six"},
		},
	}
	cases := []struct {
		name               string
		insertSrc, insWant string
		editSrc, editWant  string
	}{
		{"lf", "a: {\n    x: 1\n}\n",
			"a: {\n    x: 1\n    value: {\n        text: ((\n    four\n      six\n        ))\n    }\n}\n",
			"a: {\n    value: old\n}\n",
			"a: {\n    value: {\n        text: ((\n    four\n      six\n        ))\n    }\n}\n"},
		{"crlf", "a: {\r\n    x: 1\r\n}\r\n",
			"a: {\r\n    x: 1\r\n    value: {\r\n        text: ((\r\n    four\r\n      six\r\n        ))\r\n    }\r\n}\r\n",
			"a: {\r\n    value: old\r\n}\r\n",
			"a: {\r\n    value: {\r\n        text: ((\r\n    four\r\n      six\r\n        ))\r\n    }\r\n}\r\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			checkMutationOutput(t, func() (string, error) {
				return pureOps.InsertValueSegments(tc.insertSrc, []string{"a", "value"}, value)
			}, tc.insWant, insertSemantic)
			checkMutationOutput(t, func() (string, error) {
				return pureOps.EditValueSegments(tc.editSrc, []string{"a", "value"}, value)
			}, tc.editWant, replaceSemantic)
		})
	}
}
