# format-go-struct-tags

简体中文 · [English](README.md)

给 Codex 和 Claude Code 使用的 Go 结构体标签对齐 skill。它按字段中标签出现的顺序对齐各列，只修改标签项之间的空格。字段类型、注释、标签值和文件其他排版都保留原样。

```diff
 type User struct {
-    ID   int    `json:"id" db:"user_id"`
+    ID   int    `json:"id"        db:"user_id"`
     Name string `json:"full_name" db:"name"`
 }
```

## 安装

运行环境需要 Go 1.20 或更高版本。格式化器随 skill 分发，只使用 Go 标准库。在项目目录运行以下命令即可安装：

```sh
npx skills add miclle/format-go-struct-tags
```

也可以用 Git 直接安装到个人 skills 目录。

**Codex**

```sh
git clone https://github.com/miclle/format-go-struct-tags.git "${CODEX_HOME:-$HOME/.codex}/skills/format-go-struct-tags"
```

**Claude Code**

```sh
git clone https://github.com/miclle/format-go-struct-tags.git "$HOME/.claude/skills/format-go-struct-tags"
```

也可以下载仓库 ZIP，将解压后含有 `SKILL.md` 的目录命名为 `format-go-struct-tags`，放入相应的 skills 目录。安装后打开新会话。

## 使用

- “检查这次改动里的 Go 结构体标签是否对齐。”
- “预览 models.go 的标签对齐差异。”
- “把 models.go 和 api.go 的 struct tag 对齐。”

也可以从项目目录直接运行，例如使用 Codex 的安装位置：

```sh
skill_dir="${CODEX_HOME:-$HOME/.codex}/skills/format-go-struct-tags"
GOWORK=off GOFLAGS='' go -C "$skill_dir" run ./scripts --diff -- "$PWD/models.go"
```

把 `--diff` 换成 `--check` 可以列出需要对齐的文件，换成 `--write` 可以写回。检查模式在所有文件都已对齐时静默成功，有待对齐文件或执行错误时返回非零状态。

写回时原地更新文件，保留硬链接和扩展属性。标签里的空格参与 Go 结构体类型身份判定。若代码依赖两个结构体的标签完全相同，单独格式化其中一处可能导致编译失败。skill 写回后会用目标项目的构建配置检查相关包。手动运行时，也请编译相应包及其测试。

## 对齐范围

相邻字段在同一个结构体内分组。跨行字段按声明的起止行判断是否相邻，按末行上标签的实际位置计算列宽。下面三个字段属于同一组，格式化后第二项 `db` 在同一列：

```go
type Config struct {
	Name string `json:"display_name" db:"name"`
	Load func(
		int,
	) string `json:"load"            db:"loader"`
	ID   string `json:"id"           db:"id"`
}
```

- 嵌套结构体的内部字段独立对齐。右花括号后的标签属于外层字段，可与相邻的外层字段对齐。字段之间的空行、独占一行的注释和无标签字段都会分隔组。
- 第一项标签保持原位，从第二项起按列对齐。只有一项标签的字段不会撑宽其他字段的第二列。组内只有一个字段时，原有空格全部保留。
- 每个标签须写在同一行的一对反引号内。双引号形式的 Go 标签字面量、跨行的标签字面量、无法解析的标签，以及共用声明起止行的多个字段均保持原样。
- 仅调整标签项之间的空格。`env-delim:","`、`json:",omitempty"`、带转义引号的值及标签原有顺序均保留。源码语法错误会报告文件位置。

列宽按八列制表位、Unicode 17.0 东亚宽字符、全角字符和零宽组合标记估算。编辑器使用不同制表位或渲染复合 emoji 时，视觉位置可能有差异。

## 开发验证

```sh
go test ./...
```
