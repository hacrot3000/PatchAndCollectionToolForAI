package uce

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"sort"
	"strings"
)

// GoSymbolIndex is a verified, immutable symbol projection for one Go source
// snapshot. It never uses fuzzy text search to decide a symbol range.
type GoSymbolIndex struct {
	Path string
	Data []byte
}

type GoSymbol struct {
	Name      string `json:"name"`
	Kind      string `json:"kind"`
	DeclStart int    `json:"decl_start"`
	DeclEnd   int    `json:"decl_end"`
	BodyStart int    `json:"body_start"`
	BodyEnd   int    `json:"body_end"`
	Usage     []Span `json:"usage"`
}

func (g GoSymbolIndex) Symbols() ([]GoSymbol, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, g.Path, g.Data, parser.ParseComments)
	if err != nil {
		return nil, newError(CodeUnsupported, 0, "H", "Go symbol parse failed: range fallback is required")
	}
	lines := strings.Split(string(g.Data), "\n")
	lineOf := func(p token.Pos) int {
		return fset.PositionFor(p, false).Line
	}
	valid := func(n int) bool { return n >= 1 && n <= len(lines) }
	out := []GoSymbol{}
	usages := map[string][]Span{}
	ast.Inspect(file, func(n ast.Node) bool {
		switch node := n.(type) {
		case *ast.Ident:
			if node.Obj == nil || node.Name == "" || !valid(lineOf(node.Pos())) {
				return true
			}
			line := lineOf(node.Pos())
			usages[node.Name] = append(usages[node.Name], Span{Start: line, End: line})
		case *ast.FuncDecl:
			if node.Name == nil || !valid(lineOf(node.Pos())) {
				return true
			}
			sym := GoSymbol{Name: node.Name.Name, Kind: "func", DeclStart: lineOf(node.Pos())}
			if node.Body != nil {
				sym.BodyStart, sym.BodyEnd = lineOf(node.Body.Lbrace), lineOf(node.Body.Rbrace)
				sym.DeclEnd = sym.BodyEnd
			} else {
				sym.DeclEnd = lineOf(node.End())
			}
			out = append(out, sym)
		case *ast.TypeSpec:
			if node.Name == nil || !valid(lineOf(node.Pos())) {
				return true
			}
			out = append(out, GoSymbol{Name: node.Name.Name, Kind: "type", DeclStart: lineOf(node.Pos()), DeclEnd: lineOf(node.End())})
		}
		return true
	})
	for i := range out {
		seen := map[Span]bool{}
		for _, span := range usages[out[i].Name] {
			if !seen[span] {
				seen[span] = true
				out[i].Usage = append(out[i].Usage, span)
			}
		}
		sort.Slice(out[i].Usage, func(x, y int) bool { return out[i].Usage[x].Start < out[i].Usage[y].Start })
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].DeclStart == out[j].DeclStart {
			return out[i].Name < out[j].Name
		}
		return out[i].DeclStart < out[j].DeclStart
	})
	return out, nil
}

// SymbolHandleCatalog is compact and only emits handles for verified symbols.
func (g GoSymbolIndex) HandleCatalog(file Ref, prefix string, limit int) (string, map[Ref]Target, error) {
	symbols, err := g.Symbols()
	if err != nil {
		return "", nil, err
	}
	if limit <= 0 || limit > 128 {
		limit = 128
	}
	handles := map[Ref]Target{}
	var b strings.Builder
	for i, sym := range symbols {
		if i >= limit {
			break
		}
		id := fmt.Sprintf("%s%d", prefix, i+1)
		ref := Ref{Kind: RefHandle, ID: id}
		span := Span{Start: sym.DeclStart, End: sym.DeclEnd}
		if sym.BodyStart > 0 {
			span = Span{Start: sym.BodyStart, End: sym.BodyEnd}
		}
		handles[ref] = Target{Ref: file, Span: span}
		fmt.Fprintf(&b, "%s %s %s %d:%d\n", ref.String(), sym.Kind, sym.Name, span.Start, span.End)
	}
	return strings.TrimSpace(b.String()), handles, nil
}
