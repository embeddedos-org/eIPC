package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"strconv"
	"strings"
	"testing"
)

// stringConsts collects every top-level `const name = "value"` in the file so
// that case labels written as named constants can be resolved to their value.
func stringConsts(f *ast.File) map[string]string {
	consts := map[string]string{}
	ast.Inspect(f, func(n ast.Node) bool {
		vs, ok := n.(*ast.ValueSpec)
		if !ok {
			return true
		}
		for i, name := range vs.Names {
			if i >= len(vs.Values) {
				continue
			}
			if bl, ok := vs.Values[i].(*ast.BasicLit); ok && bl.Kind == token.STRING {
				if v, err := strconv.Unquote(bl.Value); err == nil {
					consts[name.Name] = v
				}
			}
		}
		return true
	})
	return consts
}

// commandSwitch returns the `switch os.Args[1]` statement inside main().
// It deliberately refuses to fall back to any other switch: a case label from
// an unrelated switch would let a command that main() never dispatches look
// like it is implemented.
func commandSwitch(f *ast.File) *ast.SwitchStmt {
	var found *ast.SwitchStmt
	for _, decl := range f.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Name.Name != "main" || fn.Recv != nil || fn.Body == nil {
			continue
		}
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			sw, ok := n.(*ast.SwitchStmt)
			if !ok || found != nil {
				return true
			}
			// Tag must be os.Args[1] -- the command dispatch switch.
			idx, ok := sw.Tag.(*ast.IndexExpr)
			if !ok {
				return true
			}
			sel, ok := idx.X.(*ast.SelectorExpr)
			if !ok || sel.Sel.Name != "Args" {
				return true
			}
			pkg, ok := sel.X.(*ast.Ident)
			if !ok || pkg.Name != "os" {
				return true
			}
			found = sw
			return true
		})
	}
	return found
}

// TestDocCommentListsRealCommands verifies that every command name in the
// package doc comment corresponds to a case in main()'s command switch.
func TestDocCommentListsRealCommands(t *testing.T) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "main.go", nil, parser.ParseComments)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}

	// Extract command names from the doc comment ("eipc-cli <cmd> ...").
	var docCmds []string
	if f.Doc != nil {
		for _, c := range f.Doc.List {
			// Only the indented usage block ("//\teipc-cli <cmd> ..."); prose lines
			// such as "eipc-cli is a debugging ..." are not commands.
			if !strings.HasPrefix(c.Text, "//\t") {
				continue
			}
			line := strings.TrimSpace(strings.TrimPrefix(c.Text, "//"))
			if strings.HasPrefix(line, "eipc-cli ") {
				parts := strings.Fields(line)
				if len(parts) >= 2 {
					docCmds = append(docCmds, parts[1])
				}
			}
		}
	}
	if len(docCmds) == 0 {
		t.Fatal("no eipc-cli commands found in doc comment")
	}

	sw := commandSwitch(f)
	if sw == nil {
		t.Fatal("main() has no `switch os.Args[1]` command dispatch")
	}

	// Collect the case labels, resolving string constants such as `case cmdPing:`.
	consts := stringConsts(f)
	switchCmds := map[string]bool{}
	for _, stmt := range sw.Body.List {
		cc, ok := stmt.(*ast.CaseClause)
		if !ok || cc.List == nil {
			continue
		}
		for _, expr := range cc.List {
			switch e := expr.(type) {
			case *ast.BasicLit:
				if e.Kind == token.STRING {
					if v, err := strconv.Unquote(e.Value); err == nil {
						switchCmds[v] = true
					}
				}
			case *ast.Ident:
				if v, ok := consts[e.Name]; ok {
					switchCmds[v] = true
				} else {
					t.Errorf("case label %q in main() is not a resolvable string constant", e.Name)
				}
			}
		}
	}

	for _, cmd := range docCmds {
		if !switchCmds[cmd] {
			t.Errorf("doc comment lists %q but main() has no case for it", cmd)
		}
	}
}
