package complexity

import (
	"go/ast"
	"go/token"
	"sort"
	"strconv"
)

// repeatedMin is how many occurrences of one value in one file make it a finding.
const repeatedMin = 3

// goRepeatedStrings reports, per value that appears at least repeatedMin times in file on a
// counted position, one RepeatedStrings Score: Func is the quoted value, Score the number of
// occurrences and Line the first one. The counted positions are an operand of == or !=, a
// map-literal key, an index and a case expression of an expression switch. The empty string
// and every other position (arguments, assignments, returns, struct tags, imports, a type
// switch) do not count. Raw and interpreted literals with the same value are one value.
func goRepeatedStrings(rel string, fset *token.FileSet, file *ast.File) []Score {
	c := &stringCounter{seen: map[string]*stringUse{}}
	ast.Inspect(file, c.visit)
	uses := make([]*stringUse, 0, len(c.seen))
	for _, u := range c.seen {
		if u.n >= repeatedMin {
			uses = append(uses, u)
		}
	}
	sort.Slice(uses, func(i, j int) bool { return uses[i].pos < uses[j].pos })
	out := make([]Score, 0, len(uses))
	for _, u := range uses {
		out = append(out, Score{LangGo, rel, fset.Position(u.pos).Line, strconv.Quote(u.value), RepeatedStrings, u.n})
	}
	return out
}

type stringUse struct {
	value string
	pos   token.Pos // of the first occurrence
	n     int
}

type stringCounter struct {
	seen map[string]*stringUse
}

// visit picks the counted expressions of a node. Only the node kinds that hold a counted
// position are handled, so a TypeSwitchStmt, whose cases are types, never counts.
func (c *stringCounter) visit(n ast.Node) bool {
	switch n := n.(type) {
	case *ast.BinaryExpr:
		if n.Op == token.EQL || n.Op == token.NEQ {
			c.add(n.X)
			c.add(n.Y)
		}
	case *ast.CompositeLit:
		for _, e := range n.Elts {
			if kv, ok := e.(*ast.KeyValueExpr); ok {
				c.add(kv.Key)
			}
		}
	case *ast.IndexExpr:
		c.add(n.Index)
	case *ast.SwitchStmt:
		c.addCases(n.Body)
	}
	return true
}

func (c *stringCounter) addCases(body *ast.BlockStmt) {
	if body == nil {
		return
	}
	for _, st := range body.List {
		if cc, ok := st.(*ast.CaseClause); ok {
			for _, e := range cc.List {
				c.add(e)
			}
		}
	}
}

// add counts e when, without parentheses, it is a non-empty string literal.
func (c *stringCounter) add(e ast.Expr) {
	lit, ok := ast.Unparen(e).(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return
	}
	value, err := strconv.Unquote(lit.Value)
	if err != nil || value == "" {
		return
	}
	u := c.seen[value]
	if u == nil {
		u = &stringUse{value: value, pos: lit.Pos()}
		c.seen[value] = u
	}
	u.n++
}
