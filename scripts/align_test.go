package main

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestAlignmentPreservesSource(t *testing.T) {
	// Replace | with a backtick so the complete Go fixture stays legible.
	src := strings.ReplaceAll(`package p

//line generated.go:400
type Model[T any] struct {
	A T | json:"id"  env-delim:","  note:"a \"quote\"" |
	B T | json:"名字" env-delim:"" note:"" |
	C T | json:"long" env-delim:";" note:"b" |

	Nested struct {
		X int |x:"a" z:"1"|
		Y int |x:"abc" z:"2"|
	} |json:"nested"|
	// preserve the surrounding Go layout and keep groups separate
	V T |json:"short"   db:"isolated"|
	W T |malformed|
	Z T "json:\"z\" db:\"z\""
}
var text = |json:"id" db:"id"|
`, "|", "\x60")
	want := strings.NewReplacer(
		`json:"id"  env-delim:","  note:`, `json:"id"   env-delim:"," note:`,
		`env-delim:"" note:`, `env-delim:""  note:`,
		`x:"a" z:`, `x:"a"   z:`,
	).Replace(src)
	for _, eol := range []string{"\n", "\r\n"} {
		before := []byte(strings.ReplaceAll(strings.TrimSuffix(src, "\n"), "\n", eol))
		expected := []byte(strings.ReplaceAll(strings.TrimSuffix(want, "\n"), "\n", eol))
		checkAlignment(t, before, expected)
	}
}

// Compare the whole file, including bytes outside tag literals, on both passes.
func checkAlignment(t *testing.T, src, want []byte) {
	t.Helper()
	for pass := 1; pass <= 2; pass++ {
		got, err := align("sample.go", src)
		if err != nil || !bytes.Equal(got, want) {
			t.Fatalf("alignment pass %d: %v\ngot:\n%s\nwant:\n%s", pass, err, got, want)
		}
		src = got
	}
}

func TestRaggedColumnsAndOffsets(t *testing.T) {
	src := "package p\ntype S struct {\n\tA int `j:\"a\" xx:\"1\" a:\"\"`\n\tLong int `j:\"b\" x:\"2\" b:\"\"`\n\tC int `j:\"this_long_single_tag_does_not_widen_the_next_column\"`\n}"
	want := strings.NewReplacer(`j:"a" xx:`, `j:"a"    xx:`, `x:"2" b:`, `x:"2"  b:`).Replace(src)
	checkAlignment(t, []byte(src), []byte(want))
}

func TestTagValues(t *testing.T) {
	const raw = `a:"x  y"  a:"second" env-delim:"," json:",omitempty" nl:"\n" quote:"\"foo\"" slash:"\\" empty:""`
	var entries []string
	for _, part := range tagParts(raw, 0) {
		entries = append(entries, raw[part.start:part.end])
	}
	want := []string{`a:"x  y"`, `a:"second"`, `env-delim:","`, `json:",omitempty"`, `nl:"\n"`, `quote:"\"foo\""`, `slash:"\\"`, `empty:""`}
	if !reflect.DeepEqual(entries, want) {
		t.Errorf("entries = %q; want %q", entries, want)
	}
	for _, invalid := range []string{`a:"ok" broken`, `v:"\q"`, `:"x"`, `ok:"unfinished`} {
		if got := tagParts(invalid, 0); got != nil {
			t.Errorf("invalid tag %q yielded %v", invalid, got)
		}
	}
}

func TestInvalidGoNeverWritten(t *testing.T) {
	path := filepath.Join(t.TempDir(), "broken.go")
	src := []byte("package p\ntype (")
	if err := os.WriteFile(path, src, 0640); err != nil {
		t.Fatal(err)
	}
	if _, err := processFile(path, "write"); err == nil {
		t.Fatal("invalid Go source accepted")
	}
	got, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(got, src) {
		t.Fatalf("source after parse error = %q, %v", got, err)
	}
}

func TestJapaneseTagWidths(t *testing.T) {
	src := []byte("package p\ntype S struct {\n A int `t:\"キー\" db:\"a\"`\n B int `t:\"キイ\" db:\"b\"`\n C int `t:\"ｷｰ\" db:\"c\"`\n}\n")
	want := bytes.Replace(src, []byte(`t:"ｷｰ" db:`), []byte(`t:"ｷｰ"   db:`), 1)
	checkAlignment(t, src, want)
}

func TestWritePreservesHardLinks(t *testing.T) {
	dir := t.TempDir()
	path, link := filepath.Join(dir, "source.go"), filepath.Join(dir, "alias.go")
	before, after := []byte("longer input"), []byte("short")
	if err := os.WriteFile(path, before, 0640); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(path, link); err != nil {
		t.Skipf("hard links unavailable: %v", err)
	}
	if err := replaceFile(path, before, after, 0640); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(link)
	if err != nil || !bytes.Equal(got, after) {
		t.Fatalf("hard link content = %q, %v; want %q", got, err, after)
	}
	if err := replaceFile(path, before, []byte("stale edit"), 0640); err == nil {
		t.Fatal("stale write accepted")
	}
	got, err = os.ReadFile(path)
	if err != nil || !bytes.Equal(got, after) {
		t.Fatalf("content after stale write = %q, %v; want %q", got, err, after)
	}
}

// Source of the before/after fixture: github.com/momaek/formattag, v0.0.10 README.
func TestFormattagReadme(t *testing.T) {
	input, err := os.ReadFile("testdata/formattag/before.go")
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile("testdata/formattag/after.go")
	if err != nil {
		t.Fatal(err)
	}
	checkAlignment(t, input, want)
}

func TestMultilineFieldTags(t *testing.T) {
	src := strings.ReplaceAll(`package p
type S struct {
 A string |k:"before" db:"a"|
 F func(
     int,
 ) string |k:"f" db:"f"| // keep the function signature as written
 B string |k:"b" db:"b"|

 Nested struct {
  X int |i:"one" db:"x"|
  Y int |i:"y" db:"y"|
 } |o:"container" db:"nested"|
 N int |o:"n" db:"n"|
 // A comment between fields starts another group.
 End string |o:"isolated"   db:"e"|
}
`, "|", "\x60")
	want := strings.NewReplacer(
		`k:"f" db`, `k:"f"      db`,
		`k:"b" db`, `k:"b"      db`,
		`i:"y" db`, `i:"y"   db`,
		`o:"n" db`, `o:"n"     db`,
	).Replace(src)
	for _, eol := range []string{"\n", "\r\n"} {
		checkAlignment(t, []byte(strings.ReplaceAll(src, "\n", eol)), []byte(strings.ReplaceAll(want, "\n", eol)))
	}
}

func TestUnsupportedAndIsolatedFields(t *testing.T) {
	src := strings.ReplaceAll(`package p
type S struct {
 Solo int |  k:"a"   db:"b"  |
 Quoted int "k:\"quoted\"   db:\"q\""
 A int |k:"aaa"    db:"a"|; B int |k:"b"   db:"b"|
 Raw int |k:"a"
 db:"c"|
 One int |k:"short"    db:"short"|
 Nested struct {
  Inner int |k:"last"   db:"last"| } |k:"outer"    db:"outer"|
 Tail int |k:"tail"  db:"tail"|
}
`, "|", "\x60")
	checkAlignment(t, []byte(src), []byte(src))
}

func TestCRLFRawTagSharesClosingLine(t *testing.T) {
	// The closing backtick is the first byte after CRLF and shares its line
	// with the outer tag. Neither that tag nor its isolated sibling may move.
	src := []byte("package p\r\ntype S struct {\r\n Outer struct {\r\n  A int `k:\"a\"\r\n` } `k:\"outer\"   db:\"o\"`\r\n B int `k:\"b\"   db:\"b\"`\r\n}\r\n")
	checkAlignment(t, src, src)
}
