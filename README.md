# format-go-struct-tags

English · [简体中文](README.zh-CN.md)

An agent skill for Codex and Claude Code that aligns Go struct tags in columns. It keeps entries in their original order and adjusts only the spaces between them.

```diff
 type User struct {
-    ID   int    `json:"id" db:"user_id"`
+    ID   int    `json:"id"        db:"user_id"`
     Name string `json:"full_name" db:"name"`
 }
```

## Installation

The bundled formatter requires Go 1.20 or later and uses only the Go standard library. To install the skill for a project, run this command in the project directory:

```sh
npx skills add miclle/format-go-struct-tags
```

For a personal installation, clone the repository into your agent’s skills directory.

**Codex**

```sh
git clone https://github.com/miclle/format-go-struct-tags.git "${CODEX_HOME:-$HOME/.codex}/skills/format-go-struct-tags"
```

**Claude Code**

```sh
git clone https://github.com/miclle/format-go-struct-tags.git "$HOME/.claude/skills/format-go-struct-tags"
```

You can also download the repository as a ZIP, rename the extracted directory containing `SKILL.md` to `format-go-struct-tags`, and place it in your agent’s skills directory. Start a new session after installing.

## Usage

Ask your agent to check, preview, or apply alignment:

- “Check the Go struct tags in my changed files.”
- “Show me how the struct tags in models.go would change.”
- “Align the struct tags in models.go and api.go.”

To preview changes directly from your project directory, set `skill_dir` to the installed skill. This example uses the personal Codex installation above:

```sh
skill_dir="${CODEX_HOME:-$HOME/.codex}/skills/format-go-struct-tags"
GOWORK=off GOFLAGS='' go -C "$skill_dir" run ./scripts --diff -- "$PWD/models.go"
```

Use `--check` to list files that need alignment. It exits silently with status zero when all files are aligned and returns a nonzero status if a file needs changes or an error occurs. Use `--write` to apply changes in place, preserving hard links and extended attributes.

Go includes the entire tag string in struct type identity. If two struct types must match exactly, formatting just one of them can cause a compile error. After writing changes, the skill instructs the agent to compile the affected packages and their tests with the project’s build settings. Run the same checks if you invoke the formatter directly.

## Alignment rules

Adjacent fields in the same struct form a group. A multiline declaration joins its siblings when their boundary lines are adjacent. The formatter measures columns on the line containing the tag. In this example, all three `db` entries align:

```go
type Config struct {
	Name string `json:"display_name" db:"name"`
	Load func(
		int,
	) string `json:"load"            db:"loader"`
	ID   string `json:"id"           db:"id"`
}
```

- Nested struct members form their own groups. A tag after the closing brace belongs to the outer field and can align with its siblings. Blank lines, standalone comments between fields, and untagged fields break a group.
- The first entry stays in place. Later entries align by position. A field with a single entry does not widen the second column, and a field in a group of its own keeps its original spacing.
- The formatter handles single-line tags enclosed in backticks. It skips double-quoted, multiline, or malformed tag literals, as well as fields that share a declaration boundary line.
- Values such as `env-delim:","`, `json:",omitempty"`, and strings with escaped quotes retain their exact spelling. Go syntax errors are reported with their source location.

Display width is estimated using eight-column tab stops, Unicode 17.0 East Asian wide and fullwidth characters, and zero-width combining marks. Editors with different tab settings or rendering for compound emoji may display columns differently.

## Running the tests

```sh
go test ./...
```
