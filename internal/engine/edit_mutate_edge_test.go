package engine

import (
	"encoding/json"
	"os"
	"testing"
)

func TestRemoveRootArrayLeadingTriviaExactAndSemantic(t *testing.T) {
	source := "\xef\xbb\xbf## [leading]\n\n\u00a0[1, 2]\n## ] trailing\n"
	want := "\xef\xbb\xbf## [leading]\n\n\u00a0[2]\n## ] trailing\n"
	wantTree := &pvalue{kind: kArr, arr: []*pvalue{pvInt("2")}}
	for _, tc := range []struct {
		name string
		call func() (string, error)
	}{
		{"textual", func() (string, error) { return op().RemoveValue(source, "0") }},
		{"segments", func() (string, error) { return op().RemoveValueSegments(source, []string{"0"}) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := tc.call()
			if err != nil || got != want {
				t.Fatalf("Remove = %q, %v; want %q", got, err, want)
			}
			doc, _, parseErr := parseDoc(got, false, false)
			if parseErr != nil || !pvEqual(doc.(*pvalue), wantTree) {
				t.Fatalf("semantic tree mismatch: %v", parseErr)
			}
		})
	}
}

func TestInlineDottedLeafWithoutParentSlot(t *testing.T) {
	raw, err := os.ReadFile("../../spec/versions/0.9/regressions/remove.json")
	if err != nil {
		t.Fatal(err)
	}
	var rows [][]json.RawMessage
	if err := json.Unmarshal(raw, &rows); err != nil || len(rows) != 24 {
		t.Fatalf("remove: %v (%d)", err, len(rows))
	}
	var source, path, want string
	var segments []string
	for i, target := range []any{&source, &path, &segments, &want} {
		if err := json.Unmarshal(rows[8][i], target); err != nil {
			t.Fatal(err)
		}
	}
	source += "\n"
	want += "\n"
	for _, call := range []func() (string, error){
		func() (string, error) { return op().RemoveValue(source, path) },
		func() (string, error) { return op().RemoveValueSegments(source, segments) },
	} {
		if got, err := call(); err != nil || got != want {
			t.Fatalf("remove: %q, %v", got, err)
		}
	}
	for _, tc := range []struct {
		name string
		call func() (string, error)
	}{
		{"insert/textual", func() (string, error) { return op().InsertValue(source, "cfg.a.d", int64(3)) }},
		{"insert/segments", func() (string, error) { return op().InsertValueSegments(source, []string{"cfg", "a", "d"}, int64(3)) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := tc.call(); err == nil {
				t.Fatal("expected EditUnsupported")
			} else if e, ok := err.(*Error); !ok || e.Class != "EditUnsupported" {
				t.Fatalf("error = %#v; want EditUnsupported", err)
			}
		})
	}
}
