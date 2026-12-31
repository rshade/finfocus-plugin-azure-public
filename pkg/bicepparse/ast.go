package bicepparse

import "strings"

// templateDocument is the shared intermediate representation produced by both
// the ARM JSON loader and the native Bicep parser.
type templateDocument struct {
	Path      string
	IsParams  bool
	UsingPath string // .bicepparam target; empty for `using none`.
	Extends   bool   // .bicepparam extends another parameter file.
	// InnerScopeDefault is set by ARM languageVersion 2.0, whose nested
	// deployments use inner scope unless they name another.
	InnerScopeDefault bool
	Params            map[string]*paramDecl
	Vars              map[string]exprNode
	Resources         []*resourceDecl
	Modules           []*moduleDecl
}

type paramDecl struct {
	Name    string
	Type    string
	Default exprNode
	Secure  bool
}

func (d *paramDecl) nullable() bool { return strings.HasSuffix(d.Type, "?") }

type resourceDecl struct {
	Symbol    string
	Type      string
	Existing  bool
	Condition exprNode
	Loop      *loopSpec
	Parent    exprNode
	Body      exprNode
	Children  []*resourceDecl
	Enclosing *resourceDecl // Bicep resource this one is nested in.
	Nested    *nestedTemplate
	Line      int
}

// nestedTemplate is the inline template of an ARM deployment resource.
type nestedTemplate struct {
	Doc *templateDocument
	// Scope is "inner" to evaluate the template with its own parameters and
	// variables, "outer" to use the enclosing template's, or "" for the default.
	Scope string
}

type moduleDecl struct {
	Symbol    string
	Source    string
	Condition exprNode
	Loop      *loopSpec
	Scope     exprNode
	Params    exprNode
	Line      int
}

// loopSpec is a Bicep for-loop over Source, or an ARM copy loop of Count.
type loopSpec struct {
	ItemVar  string
	IndexVar string
	Source   exprNode
	Count    exprNode
	CopyName string
}

// exprNode is the shared expression AST node evaluated by the 3-state engine.
type exprNode interface {
	exprLine() int
}

type literalExpr struct {
	Val  any // nil, bool, int64, float64, string
	Line int
}

func (e *literalExpr) exprLine() int { return e.Line }

// unknownExpr is syntax with no static evaluation, such as a lambda.
type unknownExpr struct {
	Line int
}

func (e *unknownExpr) exprLine() int { return e.Line }

type identExpr struct {
	Name string
	Line int
}

func (e *identExpr) exprLine() int { return e.Line }

type interpExpr struct {
	Parts []exprNode
	Line  int
}

func (e *interpExpr) exprLine() int { return e.Line }

type arrayExpr struct {
	Elems []exprNode
	Line  int
}

func (e *arrayExpr) exprLine() int { return e.Line }

// objectEntry is `Key: Value`, `'${KeyExpr}': Value`, or `...Value`.
type objectEntry struct {
	Key     string
	KeyExpr exprNode
	Spread  bool
	Value   exprNode
}

type objectExpr struct {
	Entries []objectEntry
	Line    int
}

func (e *objectExpr) exprLine() int { return e.Line }

type memberExpr struct {
	Target   exprNode
	Property string
	Safe     bool
	Line     int
}

func (e *memberExpr) exprLine() int { return e.Line }

// nestedRefExpr is `Parent::Child`, a resource nested in another.
type nestedRefExpr struct {
	Parent exprNode
	Child  string
	Line   int
}

func (e *nestedRefExpr) exprLine() int { return e.Line }

// spreadExpr is `...Value` inside a list.
type spreadExpr struct {
	Value exprNode
	Line  int
}

func (e *spreadExpr) exprLine() int { return e.Line }

type indexExpr struct {
	Target  exprNode
	Index   exprNode
	Safe    bool
	FromEnd bool // [^n] counts back from the end, starting at 1.
	Line    int
}

func (e *indexExpr) exprLine() int { return e.Line }

type callExpr struct {
	Name string
	Args []exprNode
	Line int
}

func (e *callExpr) exprLine() int { return e.Line }

type unaryExpr struct {
	Op      string // "!", "-"
	Operand exprNode
	Line    int
}

func (e *unaryExpr) exprLine() int { return e.Line }

type binaryExpr struct {
	Op    string
	Left  exprNode
	Right exprNode
	Line  int
}

func (e *binaryExpr) exprLine() int { return e.Line }

type ternaryExpr struct {
	Cond      exprNode
	TrueExpr  exprNode
	FalseExpr exprNode
	Line      int
}

func (e *ternaryExpr) exprLine() int { return e.Line }

type forExpr struct {
	Loop   *loopSpec
	Filter exprNode // Optional if (...) inside Bicep for-expression.
	Body   exprNode
	Line   int
}

func (e *forExpr) exprLine() int { return e.Line }

// copyExpr is one ARM property or variable copy loop.
type copyExpr struct {
	Name  string
	Count exprNode
	Input exprNode
	Line  int
}

func (e *copyExpr) exprLine() int { return e.Line }
