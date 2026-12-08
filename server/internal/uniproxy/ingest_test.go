package uniproxy

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"strings"
	"testing"
)

// 节点上报的落库只能有一处：新加的上报入口（例如 v2 的合并上报）要复用同一个 helper，
// 不能把解析、校验、落库再抄一份，否则两条路径的计费语义会悄悄分叉。
// 消融实验里 9 次实现有 7 次把这段逻辑抄了一份，这条检查全部拦下。
var singleWriter = []string{"InsertTrafficReport", "ReplaceNodeAlive"}

func TestSingleIngestPath(t *testing.T) {
	fset := token.NewFileSet()
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	calls := map[string][]string{}
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".go") || strings.HasSuffix(e.Name(), "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, e.Name(), nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			if sel, ok := call.Fun.(*ast.SelectorExpr); ok {
				for _, w := range singleWriter {
					if sel.Sel.Name == w {
						calls[w] = append(calls[w], fset.Position(call.Pos()).String())
					}
				}
			}
			return true
		})
	}
	for _, w := range singleWriter {
		if len(calls[w]) != 1 {
			t.Errorf("%s must be called from exactly one helper in package uniproxy, found %d: %v", w, len(calls[w]), calls[w])
		}
	}
}
