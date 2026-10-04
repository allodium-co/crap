package source

import (
	"go/ast"
	"go/parser"
	"go/token"
	"strings"
)

// IgnoreDirective, on its own line in a function's doc comment, leaves that
// function out of the report. Placed above the package clause, it leaves out
// the whole file.
const IgnoreDirective = "//crap:ignore"

// Pos is a line:column position in a source file, 1-based like go/token.
type Pos struct {
	Line, Col int
}

// Before reports whether p comes strictly before q.
func (p Pos) Before(q Pos) bool {
	return p.Line < q.Line || (p.Line == q.Line && p.Col < q.Col)
}

// Function is one function or method declaration with a body.
type Function struct {
	Name       string // "Func", or "Type.Method" for methods
	Package    string // package name from the package clause
	Start, End Pos
	Complexity int
}

// Functions parses the file at path and returns its functions. Generated
// files (the "Code generated ... DO NOT EDIT." header) and files or functions
// carrying IgnoreDirective yield nothing.
func Functions(path string) ([]Function, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, path, nil, parser.ParseComments|parser.SkipObjectResolution)
	if err != nil {
		return nil, err
	}
	if ast.IsGenerated(file) || fileIgnored(file) {
		return nil, nil
	}
	var out []Function
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Body == nil || hasIgnore(fn.Doc) {
			continue
		}
		out = append(out, Function{
			Name:       FuncName(fn),
			Package:    file.Name.Name,
			Start:      position(fset, fn.Pos()),
			End:        position(fset, fn.End()),
			Complexity: Complexity(fn.Body),
		})
	}
	return out, nil
}

func position(fset *token.FileSet, p token.Pos) Pos {
	pos := fset.Position(p)
	return Pos{Line: pos.Line, Col: pos.Column}
}

func fileIgnored(file *ast.File) bool {
	for _, cg := range file.Comments {
		if cg.Pos() > file.Package {
			return false
		}
		if hasIgnore(cg) {
			return true
		}
	}
	return false
}

func hasIgnore(cg *ast.CommentGroup) bool {
	if cg == nil {
		return false
	}
	for _, c := range cg.List {
		if strings.TrimSpace(c.Text) == IgnoreDirective {
			return true
		}
	}
	return false
}

// Complexity is the cyclomatic complexity of a function body: 1, plus one
// for every if, for, range, non-default case or select clause, && and ||.
// Function literals count toward the function that contains them.
func Complexity(body *ast.BlockStmt) int {
	cc := 1
	ast.Inspect(body, func(n ast.Node) bool {
		if isDecision(n) {
			cc++
		}
		return true
	})
	return cc
}

func isDecision(n ast.Node) bool {
	switch n := n.(type) {
	case *ast.IfStmt, *ast.ForStmt, *ast.RangeStmt:
		return true
	case *ast.CaseClause:
		return n.List != nil // nil List is "default"
	case *ast.CommClause:
		return n.Comm != nil // nil Comm is "default"
	case *ast.BinaryExpr:
		return n.Op == token.LAND || n.Op == token.LOR
	}
	return false
}

// FuncName is "Name" for functions and "Recv.Name" for methods, with the
// receiver's pointer and type parameters stripped.
func FuncName(fn *ast.FuncDecl) string {
	if fn.Recv == nil || len(fn.Recv.List) == 0 {
		return fn.Name.Name
	}
	return receiverType(fn.Recv.List[0].Type) + "." + fn.Name.Name
}

func receiverType(expr ast.Expr) string {
	switch t := expr.(type) {
	case *ast.Ident:
		return t.Name
	case *ast.StarExpr:
		return receiverType(t.X)
	case *ast.ParenExpr:
		return receiverType(t.X)
	case *ast.IndexExpr:
		return receiverType(t.X)
	case *ast.IndexListExpr:
		return receiverType(t.X)
	}
	return "?"
}
