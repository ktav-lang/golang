package engine

import (
	"encoding/json"
	"os"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

func TestPortable09(t *testing.T) {
	file := os.Getenv("KTAV_PORTABLE")
	if file == "" {
		t.Skip("run ci/portable09.py and set KTAV_PORTABLE")
	}
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var rows [][]json.RawMessage
	if err := json.Unmarshal(raw, &rows); err != nil || len(rows) != 1590 {
		t.Fatalf("inventory: %d, %v", len(rows), err)
	}
	for i, row := range rows {
		var op, src, path, arg, want string
		var keys []string
		for j, dst := range []any{&op, &src, &path, &arg, &want, &keys} {
			if err := json.Unmarshal(row[j], dst); err != nil {
				t.Fatal(err)
			}
		}
		t.Run(op+strconv.Itoa(i), func(t *testing.T) {
			check := func(got []byte, err error) string {
				t.Helper()
				if err != nil {
					t.Fatalf("%q %q %s: %v", src, path, arg, err)
				}
				return string(got)
			}
			equal := func(got, expected string) {
				t.Helper()
				if got != expected {
					t.Fatalf("%q %q %s: got %q, want %q", src, path, arg, got, expected)
				}
			}
			load := func(s string) string { return check(pureLoadsTagged([]byte(s))) }
			s, p, a := []byte(src), []byte(path), []byte(arg)
			switch op {
			case "transition", "expand":
				got := check(pureEditValueBytes(s, p, a))
				equal(load(got), load(want))
				if op == "expand" {
					if !strings.Contains(got, "cfg: {\n") {
						t.Fatal(got)
					}
				} else {
					if !strings.HasPrefix(got, keys[0]) || !strings.HasSuffix(got, keys[1]) {
						t.Fatal(got)
					}
					if src == want {
						equal(got, src)
					}
				}
			case "edit":
				equal(check(pureEditValueBytes(s, p, a)), want)
				equal(check(pureEditValueSegmentsBytes(s, row[5], a)), want)
			case "insert":
				equal(check(pureInsertValueBytes(s, p, a)), want)
				equal(check(pureInsertValueSegmentsBytes(s, row[5], a)), want)
			case "rename":
				var key string
				if err := json.Unmarshal(a, &key); err != nil {
					t.Fatal(err)
				}
				equal(check(pureRenameKeyBytes(s, p, []byte(key))), want)
				equal(check(pureRenameKeySegmentsBytes(s, row[5], []byte(key))), want)
			case "remove":
				equal(check(pureRemoveValueBytes(s, p)), want)
				equal(check(pureRemoveValueSegmentsBytes(s, row[5])), want)
			case "unsupported":
				_, err := pureEditValueBytes(s, p, a)
				if e, ok := err.(*Error); !ok || e.Class != "EditUnsupported" {
					t.Fatalf("%q: %v", arg, err)
				}
			case "escape":
				_, err := pureLoadsTagged(s)
				e, ok := err.(*Error)
				if !ok || e.Class != "BadEscapeSequence" || e.Span == nil {
					t.Fatalf("%q: %v", src, err)
				}
				equal(strconv.Itoa(e.Span.Start), path)
				equal(strconv.Itoa(e.Span.End), want)
			case "writer":
				_, err := pureDumpsTagged(a)
				if e, ok := err.(*Error); !ok || e.Reason != path || !reflect.DeepEqual(e.Path, keys) {
					t.Fatalf("%s: %#v", arg, err)
				}
			case "format":
				equal(check(pureFormatSource(s)), want)
			case "trivia":
				equal(strconv.FormatBool(check(pureFormatSource(s)) != check(pureCanonicalFromSource(s))), want)
			case "wire-error":
				if _, err := pureDumpsTagged(s); err == nil {
					t.Fatal(src)
				}
			case "batch":
				var batch struct {
					Points [][2]int
					Empty  []int
					Tail   bool
				}
				if err := New().LoadsInto(src, &batch); err != nil || !batch.Tail || batch.Empty == nil || len(batch.Empty) != 0 || !reflect.DeepEqual(batch.Points, [][2]int{{1, 2}, {3, 4}}) {
					t.Fatalf("%+v: %v", batch, err)
				}
			case "utf8":
				var raw []int
				if err := json.Unmarshal(a, &raw); err != nil {
					t.Fatal(err)
				}
				input := make([]byte, len(raw))
				for i, n := range raw {
					input[i] = byte(n)
				}
				_, err := New().Loads(string(input))
				if e, ok := err.(*Error); !ok || e.Class != "InvalidUtf8" {
					t.Fatalf("%x: %v", input, err)
				}
			case "invalid":
				if _, err := pureLoadsTagged(s); err == nil {
					t.Fatal(src)
				}
			case "document":
				equal(load(check(pureDumpsTagged([]byte(load(src))))), load(src))
			case "value":
				equal(load(src), arg)
			case "roundtrip":
				equal(load(check(pureDumpsTagged(a))), arg)
			default:
				t.Fatal(op)
			}
		})
	}
}
