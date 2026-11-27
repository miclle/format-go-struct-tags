// Command align aligns tag columns in Go source by editing inter-tag spaces.
package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"unicode"
)

func main() {
	check := flag.Bool("check", false, "list files needing alignment and exit nonzero")
	diff := flag.Bool("diff", false, "print a unified diff")
	write := flag.Bool("write", false, "apply alignment to the named files")
	flag.Parse()
	mode := ""
	for name, selected := range map[string]bool{"check": *check, "diff": *diff, "write": *write} {
		if selected {
			if mode != "" {
				fmt.Fprintln(os.Stderr, "select only one mode")
				os.Exit(2)
			}
			mode = name
		}
	}
	if mode == "" || flag.NArg() == 0 {
		fmt.Fprintln(os.Stderr, "usage: align (--check | --diff | --write) -- FILE.go ...")
		os.Exit(2)
	}
	status := 0
	for _, path := range flag.Args() {
		changed, err := processFile(path, mode)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			status = 2
		} else if changed && *check && status == 0 {
			status = 1
		}
	}
	os.Exit(status)
}

func processFile(path, mode string) (bool, error) {
	if filepath.Ext(path) != ".go" {
		return false, fmt.Errorf("expected a .go file: %s", path)
	}
	target, err := filepath.EvalSymlinks(path)
	if err != nil {
		return false, err
	}
	info, err := os.Stat(target)
	if err != nil {
		return false, err
	}
	if !info.Mode().IsRegular() {
		return false, fmt.Errorf("expected a regular file: %s", path)
	}
	src, err := os.ReadFile(target)
	if err != nil {
		return false, err
	}
	result, err := align(path, src)
	if err != nil || bytes.Equal(src, result) {
		return false, err
	}
	switch mode {
	case "check":
		_, err = fmt.Fprintln(os.Stdout, path)
	case "diff":
		_, err = os.Stdout.Write(lineDiff(path, src, result))
	case "write":
		err = replaceFile(target, src, result, info.Mode())
	}
	return true, err
}

type span struct{ start, end int }

type row struct {
	parts []span
	col   int // display column of the current tag key
}

type fieldLayout struct {
	startLine, endLine int
	tag                row
}

type edit struct {
	span
	spaces int
}

func align(path string, src []byte) ([]byte, error) {
	fset := token.NewFileSet()
	root, err := parser.ParseFile(fset, path, src, parser.SkipObjectResolution)
	if err != nil {
		return nil, err
	}
	file := fset.File(root.Pos())
	// Count field boundaries across nesting levels. Two fields on the same line
	// cannot be aligned independently without moving the other field's columns.
	var structs [][]fieldLayout
	fieldsOnLine := make(map[int]int)
	ast.Inspect(root, func(node ast.Node) bool {
		st, ok := node.(*ast.StructType)
		if !ok {
			return true
		}
		fields := make([]fieldLayout, 0, len(st.Fields.List))
		for _, field := range st.Fields.List {
			layout := inspectField(src, file, field)
			fields = append(fields, layout)
			fieldsOnLine[layout.startLine]++
			if layout.endLine != layout.startLine {
				fieldsOnLine[layout.endLine]++
			}
		}
		structs = append(structs, fields)
		return true
	})

	var edits []edit
	for _, fields := range structs {
		var group []row
		var prevEnd int
		for _, f := range fields {
			eligible := len(f.tag.parts) > 0 && fieldsOnLine[f.startLine] == 1 && fieldsOnLine[f.endLine] == 1
			if !eligible || f.startLine != prevEnd+1 {
				edits = appendGroup(edits, group, src)
				group = nil
			}
			if eligible {
				group = append(group, f.tag)
			}
			prevEnd = f.endLine
		}
		edits = appendGroup(edits, group, src)
	}
	if len(edits) == 0 {
		return src, nil
	}
	sort.Slice(edits, func(i, j int) bool { return edits[i].start < edits[j].start })
	var out bytes.Buffer
	last := 0
	for _, e := range edits {
		out.Write(src[last:e.start])
		out.WriteString(strings.Repeat(" ", e.spaces))
		last = e.end
	}
	out.Write(src[last:])
	return out.Bytes(), nil
}

func inspectField(src []byte, file *token.File, f *ast.Field) fieldLayout {
	start := file.PositionFor(f.Pos(), false)
	layout := fieldLayout{startLine: start.Line, endLine: file.PositionFor(f.End()-1, false).Line}
	if f.Tag == nil || f.Tag.Value[0] != '`' {
		return layout
	}
	tag := file.PositionFor(f.Tag.Pos(), false)
	contentStart := tag.Offset + 1
	// Older Go parsers omit CR bytes when calculating a raw literal's End().
	// Even a skipped multiline tag needs its physical end for grouping siblings.
	length := bytes.IndexByte(src[contentStart:], '`')
	if length < 0 {
		return layout
	}
	closeOffset := contentStart + length
	layout.endLine = file.PositionFor(file.Pos(closeOffset), false).Line
	content := src[contentStart:closeOffset]
	if bytes.IndexAny(content, "\r\n") >= 0 {
		return layout
	}
	lineStart := start.Offset - start.Column + 1
	if len(bytes.TrimSpace(src[lineStart:start.Offset])) != 0 {
		return layout
	}
	parts := tagParts(string(content), contentStart)
	if len(parts) > 0 {
		layout.tag = row{parts: parts, col: advance(0, src[tag.Offset-tag.Column+1:parts[0].start])}
	}
	return layout
}

// Keep each key and its quoted value as one source span, including all escapes.
func tagParts(s string, base int) []span {
	var parts []span
	for pos := 0; pos < len(s); {
		if s[pos] == ' ' {
			pos++
			continue
		}
		start := pos
		for pos < len(s) && s[pos] > ' ' && s[pos] != ':' && s[pos] != '"' && s[pos] != 0x7f {
			pos++
		}
		if pos == start || !strings.HasPrefix(s[pos:], ":\"") {
			return nil
		}
		value, err := strconv.QuotedPrefix(s[pos+1:])
		if err != nil {
			return nil
		}
		pos += 1 + len(value)
		parts = append(parts, span{base + start, base + pos})
	}
	return parts
}

func appendGroup(edits []edit, group []row, src []byte) []edit {
	if len(group) < 2 {
		return edits
	}
	for i := 0; ; i++ {
		next := 0
		for j := range group {
			r := &group[j]
			if i+1 >= len(r.parts) {
				continue
			}
			word := r.parts[i]
			r.col = advance(r.col, src[word.start:word.end])
			if r.col+1 > next {
				next = r.col + 1
			}
		}
		if next == 0 {
			return edits
		}
		for j := range group {
			r := &group[j]
			if i+1 >= len(r.parts) {
				continue
			}
			gap := span{r.parts[i].end, r.parts[i+1].start}
			if gap.end-gap.start != next-r.col {
				edits = append(edits, edit{gap, next - r.col})
			}
			r.col = next
		}
	}
}

// Model common monospace displays with eight-column tabs and wide CJK glyphs.
func advance(col int, text []byte) int {
	for _, r := range string(text) {
		switch {
		case r == '\t':
			col += 8 - col%8
		case unicode.Is(unicode.Mn, r), unicode.Is(unicode.Me, r), unicode.Is(unicode.Cf, r):
		case isWide(r):
			col += 2
		default:
			col++
		}
	}
	return col
}

// Edits never add or remove lines, so matching line numbers give exact diff hunks.
func lineDiff(path string, before, after []byte) []byte {
	a, b := bytes.SplitAfter(before, []byte("\n")), bytes.SplitAfter(after, []byte("\n"))
	var out bytes.Buffer
	fmt.Fprintf(&out, "--- %s\n+++ %s\n", path, path)
	emit := func(prefix byte, lines [][]byte) {
		for _, line := range lines {
			out.WriteByte(prefix)
			out.Write(line)
			if line[len(line)-1] != '\n' {
				out.WriteString("\n\\ No newline at end of file\n")
			}
		}
	}
	for i := 0; i < len(a); {
		if bytes.Equal(a[i], b[i]) {
			i++
			continue
		}
		start := i
		for i < len(a) && !bytes.Equal(a[i], b[i]) {
			i++
		}
		fmt.Fprintf(&out, "@@ -%d,%d +%d,%d @@\n", start+1, i-start, start+1, i-start)
		emit('-', a[start:i])
		emit('+', b[start:i])
	}
	return out.Bytes()
}

func replaceFile(path string, before, after []byte, mode os.FileMode) error {
	if mode.Perm()&0222 == 0 {
		return &os.PathError{Op: "write", Path: path, Err: os.ErrPermission}
	}
	// Update the existing inode so hard links, ownership, ACLs and xattrs survive.
	f, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		return err
	}
	defer f.Close()

	backup, err := os.CreateTemp(filepath.Dir(path), ".format-go-struct-tags-backup-*")
	if err != nil {
		return err
	}
	keepBackup := false
	defer func() {
		if !keepBackup {
			os.Remove(backup.Name())
		}
	}()
	_, err = backup.Write(before)
	if err == nil {
		err = backup.Sync()
	}
	if closeErr := backup.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}

	current, err := io.ReadAll(f)
	if err != nil {
		return err
	}
	if !bytes.Equal(current, before) {
		return &os.PathError{Op: "write", Path: path, Err: errors.New("file changed during alignment")}
	}
	if err := rewrite(f, after); err != nil {
		if restoreErr := rewrite(f, before); restoreErr != nil {
			keepBackup = true
			return fmt.Errorf("%w; restore failed: %v; original saved in %s", err, restoreErr, backup.Name())
		}
		return err
	}
	if err := f.Close(); err != nil {
		keepBackup = true
		return fmt.Errorf("%w; original saved in %s", err, backup.Name())
	}
	return nil
}

func rewrite(f *os.File, content []byte) error {
	if _, err := f.WriteAt(content, 0); err != nil {
		return err
	}
	if err := f.Truncate(int64(len(content))); err != nil {
		return err
	}
	return f.Sync()
}

func isWide(r rune) bool {
	if r < 0x1100 {
		return false
	}
	i := sort.Search(len(wideRanges), func(i int) bool { return wideRanges[i][1] >= r })
	return i < len(wideRanges) && wideRanges[i][0] <= r
}

// Merged W and F ranges from Unicode 17.0.0, covered by licenses/Unicode.txt.
// Source: https://www.unicode.org/Public/17.0.0/ucd/EastAsianWidth.txt
var wideRanges = [...][2]rune{
	{0x1100, 0x115f},
	{0x231a, 0x231b},
	{0x2329, 0x232a},
	{0x23e9, 0x23ec},
	{0x23f0, 0x23f0},
	{0x23f3, 0x23f3},
	{0x25fd, 0x25fe},
	{0x2614, 0x2615},
	{0x2630, 0x2637},
	{0x2648, 0x2653},
	{0x267f, 0x267f},
	{0x268a, 0x268f},
	{0x2693, 0x2693},
	{0x26a1, 0x26a1},
	{0x26aa, 0x26ab},
	{0x26bd, 0x26be},
	{0x26c4, 0x26c5},
	{0x26ce, 0x26ce},
	{0x26d4, 0x26d4},
	{0x26ea, 0x26ea},
	{0x26f2, 0x26f3},
	{0x26f5, 0x26f5},
	{0x26fa, 0x26fa},
	{0x26fd, 0x26fd},
	{0x2705, 0x2705},
	{0x270a, 0x270b},
	{0x2728, 0x2728},
	{0x274c, 0x274c},
	{0x274e, 0x274e},
	{0x2753, 0x2755},
	{0x2757, 0x2757},
	{0x2795, 0x2797},
	{0x27b0, 0x27b0},
	{0x27bf, 0x27bf},
	{0x2b1b, 0x2b1c},
	{0x2b50, 0x2b50},
	{0x2b55, 0x2b55},
	{0x2e80, 0x2e99},
	{0x2e9b, 0x2ef3},
	{0x2f00, 0x2fd5},
	{0x2ff0, 0x303e},
	{0x3041, 0x3096},
	{0x3099, 0x30ff},
	{0x3105, 0x312f},
	{0x3131, 0x318e},
	{0x3190, 0x31e5},
	{0x31ef, 0x321e},
	{0x3220, 0x3247},
	{0x3250, 0xa48c},
	{0xa490, 0xa4c6},
	{0xa960, 0xa97c},
	{0xac00, 0xd7a3},
	{0xf900, 0xfaff},
	{0xfe10, 0xfe19},
	{0xfe30, 0xfe52},
	{0xfe54, 0xfe66},
	{0xfe68, 0xfe6b},
	{0xff01, 0xff60},
	{0xffe0, 0xffe6},
	{0x16fe0, 0x16fe4},
	{0x16ff0, 0x16ff6},
	{0x17000, 0x18cd5},
	{0x18cff, 0x18d1e},
	{0x18d80, 0x18df2},
	{0x1aff0, 0x1aff3},
	{0x1aff5, 0x1affb},
	{0x1affd, 0x1affe},
	{0x1b000, 0x1b122},
	{0x1b132, 0x1b132},
	{0x1b150, 0x1b152},
	{0x1b155, 0x1b155},
	{0x1b164, 0x1b167},
	{0x1b170, 0x1b2fb},
	{0x1d300, 0x1d356},
	{0x1d360, 0x1d376},
	{0x1f004, 0x1f004},
	{0x1f0cf, 0x1f0cf},
	{0x1f18e, 0x1f18e},
	{0x1f191, 0x1f19a},
	{0x1f200, 0x1f202},
	{0x1f210, 0x1f23b},
	{0x1f240, 0x1f248},
	{0x1f250, 0x1f251},
	{0x1f260, 0x1f265},
	{0x1f300, 0x1f320},
	{0x1f32d, 0x1f335},
	{0x1f337, 0x1f37c},
	{0x1f37e, 0x1f393},
	{0x1f3a0, 0x1f3ca},
	{0x1f3cf, 0x1f3d3},
	{0x1f3e0, 0x1f3f0},
	{0x1f3f4, 0x1f3f4},
	{0x1f3f8, 0x1f43e},
	{0x1f440, 0x1f440},
	{0x1f442, 0x1f4fc},
	{0x1f4ff, 0x1f53d},
	{0x1f54b, 0x1f54e},
	{0x1f550, 0x1f567},
	{0x1f57a, 0x1f57a},
	{0x1f595, 0x1f596},
	{0x1f5a4, 0x1f5a4},
	{0x1f5fb, 0x1f64f},
	{0x1f680, 0x1f6c5},
	{0x1f6cc, 0x1f6cc},
	{0x1f6d0, 0x1f6d2},
	{0x1f6d5, 0x1f6d8},
	{0x1f6dc, 0x1f6df},
	{0x1f6eb, 0x1f6ec},
	{0x1f6f4, 0x1f6fc},
	{0x1f7e0, 0x1f7eb},
	{0x1f7f0, 0x1f7f0},
	{0x1f90c, 0x1f93a},
	{0x1f93c, 0x1f945},
	{0x1f947, 0x1f9ff},
	{0x1fa70, 0x1fa7c},
	{0x1fa80, 0x1fa8a},
	{0x1fa8e, 0x1fac6},
	{0x1fac8, 0x1fac8},
	{0x1facd, 0x1fadc},
	{0x1fadf, 0x1faea},
	{0x1faef, 0x1faf8},
	{0x20000, 0x2fffd},
	{0x30000, 0x3fffd},
}
