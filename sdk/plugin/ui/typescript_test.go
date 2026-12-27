package ui

import (
	"bytes"
	"flag"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
)

var update = flag.Bool("update", false, "重新生成 TypeScript 的类型")

const generated = "// 由 sdk/plugin/ui 的 `go test ./sdk/plugin/ui -update` 生成，不要手改。\n\n"

// TypeScript 的类型由 Go 的类型生成，改了这边忘了那边时测试会失败。
func TestTypeScript(t *testing.T) {
	var types bytes.Buffer
	types.WriteString("/** 插件界面的类型，用法见 `sdk/plugin/README.md`。 */\n\n" + generated)
	for _, dir := range []struct {
		path  string
		names []string
	}{{path: "."}, {path: "..", names: []string{"UIInfo", "Viewer", "Route", "Upload", "UIRequest", "UICloseParams", "UIPushParams", "UIPushResult", "AppRequest", "HostLinkParams", "HostLinkResult"}}} {
		if err := declare(&types, dir.path, dir.names); err != nil {
			t.Fatal(err)
		}
	}
	names := make([]string, 0, len(kinds))
	for _, n := range kinds {
		names = append(names, reflect.TypeOf(n).Name())
	}
	slices.Sort(names)
	types.WriteString("/** 组件树的一个节点，用 `type` 区分。 */\nexport type Node =\n\t| " + strings.Join(names, "\n\t| ") + ";\n")

	var samples bytes.Buffer
	samples.WriteString(generated + "import type { View } from \"../src/ui.ts\";\n")
	files, err := filepath.Glob("testdata/*.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range files {
		raw, err := os.ReadFile(name) // #nosec G304
		if err != nil {
			t.Fatal(err)
		}
		fmt.Fprintf(&samples, "\nexport const %s: View = %s;\n", strings.TrimSuffix(filepath.Base(name), ".json"), bytes.TrimSpace(raw))
	}

	for name, want := range map[string][]byte{"../../typescript/src/ui.ts": types.Bytes(), "../../typescript/test/ui-samples.ts": samples.Bytes()} {
		if *update {
			if err := os.WriteFile(name, want, 0o644); err != nil { // #nosec G306
				t.Fatal(err)
			}
			continue
		}
		got, err := os.ReadFile(name) // #nosec G304
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, want) {
			t.Errorf("%s 与 Go 的类型不一致，运行 go test ./sdk/plugin/ui -update", name)
		}
	}
}

// declare 写出一个目录里公开的结构体，names 为空时写全部。
func declare(out *bytes.Buffer, dir string, names []string) error {
	files, err := filepath.Glob(filepath.Join(dir, "*.go"))
	if err != nil {
		return err
	}
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), name, nil, parser.ParseComments)
		if err != nil {
			return err
		}
		for _, d := range file.Decls {
			g, ok := d.(*ast.GenDecl)
			if !ok || g.Tok != token.TYPE {
				continue
			}
			spec := g.Specs[0].(*ast.TypeSpec)
			title := spec.Name.Name
			s, ok := spec.Type.(*ast.StructType)
			if !ok || !spec.Name.IsExported() || title == "Unknown" || len(names) > 0 && !slices.Contains(names, title) {
				continue
			}
			comment(out, "", g.Doc)
			fmt.Fprintf(out, "export interface %s {\n", title)
			if _, ok := kinds[strings.ToLower(title)]; ok {
				fmt.Fprintf(out, "\ttype: %q;\n", strings.ToLower(title))
			}
			for _, f := range s.Fields.List {
				raw, err := strconv.Unquote(f.Tag.Value)
				if err != nil {
					return err
				}
				tag := reflect.StructTag(raw)
				key, options, _ := strings.Cut(tag.Get("json"), ",")
				kind := script(f.Type)
				if allowed := tag.Get("enum"); allowed != "" {
					kind = `"` + strings.ReplaceAll(allowed, ",", `" | "`) + `"`
				}
				optional := ""
				if strings.Contains(options, "omit") {
					optional = "?"
				}
				comment(out, "\t", f.Doc)
				fmt.Fprintf(out, "\t%s%s: %s;\n", key, optional, kind)
			}
			out.WriteString("}\n\n")
		}
	}
	return nil
}

func comment(out *bytes.Buffer, indent string, doc *ast.CommentGroup) {
	lines := strings.Split(strings.TrimSpace(doc.Text()), "\n")
	switch {
	case lines[0] == "":
	case len(lines) == 1:
		fmt.Fprintf(out, "%s/** %s */\n", indent, lines[0])
	default:
		fmt.Fprintf(out, "%s/**\n", indent)
		for _, line := range lines {
			fmt.Fprintf(out, "%s\n", strings.TrimRight(indent+" * "+line, " "))
		}
		fmt.Fprintf(out, "%s */\n", indent)
	}
}

func script(e ast.Expr) string {
	switch e := e.(type) {
	case *ast.StarExpr:
		return script(e.X)
	case *ast.ArrayType:
		return script(e.Elt) + "[]"
	case *ast.MapType:
		return "Record<string, " + script(e.Value) + ">"
	case *ast.SelectorExpr:
		return script(e.Sel)
	case *ast.Ident:
		switch e.Name {
		case "string", "Source":
			return "string"
		case "bool":
			return "boolean"
		case "int", "int64", "float64":
			return "number"
		case "any", "RawMessage":
			return "unknown"
		case "Nodes":
			return "Node[]"
		}
		return e.Name
	}
	panic(fmt.Sprintf("还不能写成 TypeScript：%T", e))
}
