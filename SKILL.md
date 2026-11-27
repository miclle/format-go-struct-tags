---
name: format-go-struct-tags
description: Align Go struct tag columns in selected .go files. Use when the user asks to check, preview, or apply struct tag alignment.
---

Resolve `skill_dir` to the installed directory containing this SKILL.md. Resolve each requested Go file to an absolute path in the user's project before starting the [formatter](scripts/align.go). For requests about changed files, include staged, unstaged, and untracked working-tree files as applicable.

Run the formatter in its own module, with the caller's workspace and Go build flags disabled for this command:

```sh
GOWORK=off GOFLAGS='' go -C "$skill_dir" run ./scripts --diff -- "$file"
```

Pass multiple paths as separate quoted arguments. Select the mode from the request:

- `--check` prints files needing alignment and returns nonzero if any do. File and parse errors are reported on stderr.
- `--diff` previews a unified diff without writing.
- `--write` updates each changed file in place. Multiple files are processed individually. Inspect the resulting changes even if a later file fails.

After applying edits, compile the affected packages, including their tests, using the **target project's** normal workspace, build tags and toolchain. For example, from each affected package directory run `go test -c -o "$tmp_dir/package.test" .` with a temporary output directory. Include known consumers that rely on the exact struct type. Go includes the full tag string in struct type identity. If alignment causes a new type mismatch, undo only the formatter's edits responsible for it and report the location. Preserve concurrent and pre-existing edits. If verification is blocked by an unrelated build error or unavailable dependencies, report the limitation.

Group adjacent field declarations within each struct. A multiline field's single-line backtick tag aligns with sibling tags using its column on the final line. Nested struct members form their own groups. Blank lines and standalone comments between fields, untagged fields, and unsupported layouts break groups.

Only spaces between tag entries change. Isolated fields, fields sharing a declaration boundary line, double-quoted Go tag literals, multiline tag literals, and malformed tags retain their original spelling and spacing. A row contributes to a column's padding only when it has another tag entry after that column.
