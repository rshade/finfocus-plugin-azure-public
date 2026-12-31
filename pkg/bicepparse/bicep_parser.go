package bicepparse

import (
	"fmt"
	"strings"
)

// loadBicepDocument parses a .bicep or .bicepparam file into templateDocument.
func loadBicepDocument(filePath string, raw []byte, isParams bool) (*templateDocument, error) {
	lex := newBicepLexer(filePath, string(raw))
	tokens, err := lex.tokenize()
	if err != nil {
		return nil, errInvalid("%w", err)
	}
	p := &bicepParser{
		file:   filePath,
		tokens: tokens,
		doc: &templateDocument{
			Path:     filePath,
			IsParams: isParams,
			Params:   make(map[string]*paramDecl),
			Vars:     make(map[string]exprNode),
		},
	}
	if err = p.parseFile(); err != nil {
		return nil, errInvalid("%w", err)
	}
	return p.doc, nil
}

type bicepParser struct {
	file   string
	tokens []bicepToken
	pos    int
	doc    *templateDocument
}

func (p *bicepParser) peek() bicepToken {
	if p.pos >= len(p.tokens) {
		return bicepToken{kind: tokEOF}
	}
	return p.tokens[p.pos]
}

func (p *bicepParser) next() bicepToken {
	tok := p.peek()
	if p.pos < len(p.tokens) {
		p.pos++
	}
	return tok
}

func (p *bicepParser) skipNewlines() {
	for p.peek().kind == tokNewline {
		p.pos++
	}
}

func (p *bicepParser) expect(kind tokKind) (bicepToken, error) {
	tok := p.peek()
	if tok.kind != kind {
		return bicepToken{}, fmt.Errorf("%s:%d: unexpected token %q", p.file, tok.line, tok.text)
	}
	return p.next(), nil
}

func (p *bicepParser) parseFile() error {
	for {
		p.skipNewlines()
		if p.peek().kind == tokEOF {
			return nil
		}
		decorators, err := p.parseDecorators()
		if err != nil {
			return err
		}
		p.skipNewlines()
		tok := p.peek()
		if tok.kind != tokIdent {
			return fmt.Errorf("%s:%d: expected declaration, got %q", p.file, tok.line, tok.text)
		}
		if err = p.parseTopDecl(tok.text, decorators); err != nil {
			return err
		}
	}
}

func (p *bicepParser) parseDecorators() ([]string, error) {
	var names []string
	for p.peek().kind == tokAt {
		p.next()
		nameTok, err := p.expect(tokIdent)
		if err != nil {
			return nil, err
		}
		name := nameTok.text
		// Handle dotted decorator names such as @sys.secure().
		for p.peek().kind == tokDot {
			p.next()
			var part bicepToken
			part, err = p.expect(tokIdent)
			if err != nil {
				return nil, err
			}
			name = part.text
		}
		if p.peek().kind == tokLParen {
			if err = p.skipBalanced(tokLParen, tokRParen); err != nil {
				return nil, err
			}
		}
		names = append(names, name)
		p.skipNewlines()
	}
	return names, nil
}

func (p *bicepParser) skipBalanced(openKind, closeKind tokKind) error {
	tok, err := p.expect(openKind)
	if err != nil {
		return err
	}
	depth := 1
	for depth > 0 {
		cur := p.next()
		if cur.kind == tokEOF {
			return fmt.Errorf("%s:%d: unclosed delimiter %q", p.file, tok.line, tok.text)
		}
		switch cur.kind { //nolint:exhaustive // Only matching open/close tokens change depth.
		case openKind:
			depth++
		case closeKind:
			depth--
		default:
		}
	}
	return nil
}

func (p *bicepParser) parseTopDecl(keyword string, decorators []string) error {
	switch keyword {
	case "using":
		return p.parseUsingDecl()
	case "param":
		return p.parseParamDecl(decorators)
	case "var":
		return p.parseVarDecl()
	case "extends":
		p.doc.Extends = true
		p.skipStatement()
		return nil
	case keywordResource:
		decl, err := p.parseResourceDecl(0)
		if err != nil {
			return err
		}
		p.doc.Resources = append(p.doc.Resources, decl)
		return nil
	case "module":
		decl, err := p.parseModuleDecl()
		if err != nil {
			return err
		}
		p.doc.Modules = append(p.doc.Modules, decl)
		return nil
	default:
		// Skip unsupported top-level declarations (targetScope, output, type, func, metadata, import, extension).
		p.skipStatement()
		return nil
	}
}

func adjustDelimiters(kind tokKind, brace, paren, bracket *int) {
	switch kind { //nolint:exhaustive // Only delimiter tokens affect balance counters.
	case tokLBrace:
		*brace++
	case tokRBrace:
		if *brace > 0 {
			*brace--
		}
	case tokLParen:
		*paren++
	case tokRParen:
		if *paren > 0 {
			*paren--
		}
	case tokLBracket:
		*bracket++
	case tokRBracket:
		if *bracket > 0 {
			*bracket--
		}
	}
}

func (p *bicepParser) skipStatement() {
	p.readBalanced(func(bicepToken) bool { return false })
}

// readBalanced consumes tokens up to the end of the statement, or to a token
// stop accepts, and returns their joined text. Newlines inside delimiters, or
// next to an operator that needs another operand, do not end the statement.
func (p *bicepParser) readBalanced(stop func(bicepToken) bool) string {
	var parts []string
	brace, paren, bracket := 0, 0, 0
	previous := tokEOF
	for {
		tok := p.peek()
		nested := brace > 0 || paren > 0 || bracket > 0
		if tok.kind == tokEOF || !nested && stop(tok) {
			break
		}
		if tok.kind == tokNewline {
			if !nested && !expectsOperand(previous) && !continuesLine(p.peekPastNewlines().kind) {
				break
			}
			p.next()
			continue
		}
		adjustDelimiters(tok.kind, &brace, &paren, &bracket)
		parts = append(parts, tok.text)
		previous = tok.kind
		p.next()
	}
	return strings.Join(parts, "")
}

// continuesLine reports a token that cannot start or end a statement, so a
// newline beside it continues the expression. A minus can start a list element.
func continuesLine(kind tokKind) bool {
	switch kind { //nolint:exhaustive // Only operators continue a line.
	case tokQuestion, tokColon, tokPipe, tokArrow, tokAssign:
		return true
	default:
		return kind != tokMinus && binaryPrec(kind) > 0
	}
}

// expectsOperand reports a token that cannot end a statement. A type can end in
// `?` or `>`, as in `string?`.
func expectsOperand(kind tokKind) bool {
	return kind != tokQuestion && kind != tokGt && continuesLine(kind)
}

func (p *bicepParser) peekPastNewlines() bicepToken {
	i := p.pos
	for i < len(p.tokens) && p.tokens[i].kind == tokNewline {
		i++
	}
	if i >= len(p.tokens) {
		return bicepToken{kind: tokEOF}
	}
	return p.tokens[i]
}

func (p *bicepParser) parseUsingDecl() error {
	p.next() // 'using'
	if tok := p.peek(); tok.kind == tokIdent && tok.text == "none" {
		p.next()
		return nil
	}
	tok, err := p.expect(tokString)
	if err != nil {
		return err
	}
	p.doc.UsingPath = tok.text
	p.skipStatement()
	return nil
}

func (p *bicepParser) parseParamDecl(decorators []string) error {
	p.next() // 'param'
	nameTok, err := p.expect(tokIdent)
	if err != nil {
		return err
	}
	decl := &paramDecl{
		Name:   nameTok.text,
		Type:   p.readDeclaredType(),
		Secure: hasDecorator(decorators, "secure"),
	}
	if p.peek().kind == tokAssign {
		p.next()
		p.skipNewlines()
		if decl.Default, err = p.parseExpr(0); err != nil {
			return err
		}
	} else if p.doc.IsParams {
		_, err = p.expect(tokAssign)
		return err
	}
	p.doc.Params[decl.Name] = decl
	return nil
}

func (p *bicepParser) readDeclaredType() string {
	return p.readBalanced(func(tok bicepToken) bool { return tok.kind == tokAssign })
}

func hasDecorator(decorators []string, target string) bool {
	for _, d := range decorators {
		if strings.EqualFold(d, target) {
			return true
		}
	}
	return false
}

func (p *bicepParser) parseVarDecl() error {
	p.next() // 'var'
	nameTok, err := p.expect(tokIdent)
	if err != nil {
		return err
	}
	p.readDeclaredType()
	if _, err = p.expect(tokAssign); err != nil {
		return err
	}
	p.skipNewlines()
	val, err := p.parseExpr(0)
	if err != nil {
		return err
	}
	p.doc.Vars[nameTok.text] = val
	return nil
}

func (p *bicepParser) parseResourceDecl(depth int) (*resourceDecl, error) {
	if depth > MaxNestingDepth {
		return nil, fmt.Errorf("%s:%d: resource nesting depth exceeds %d", p.file, p.peek().line, MaxNestingDepth)
	}
	kw := p.next() // 'resource'
	symTok, err := p.expect(tokIdent)
	if err != nil {
		return nil, err
	}
	typeTok, err := p.expect(tokString)
	if err != nil {
		return nil, err
	}
	decl := &resourceDecl{Symbol: symTok.text, Type: typeTok.text, Line: kw.line}
	if p.peek().kind == tokIdent && p.peek().text == "existing" {
		decl.Existing = true
		p.next()
	}
	body, err := p.parseDeclBody(depth+1, &decl.Children)
	if err != nil {
		return nil, err
	}
	decl.Condition = body.condition
	decl.Loop = body.loop
	decl.Body = body.value
	decl.Parent, _ = bodyProperty(body.value, "parent")
	for _, child := range decl.Children {
		child.Enclosing = decl
	}
	return decl, nil
}

// declBody is the right-hand side of a resource or module declaration.
type declBody struct {
	condition exprNode
	loop      *loopSpec
	value     exprNode
}

// parseDeclBody parses `= {...}`, `= if (...) {...}`, or
// `= [for ...: if (...) {...}]`. Nested resources are added to children, or are
// a syntax error when children is nil.
func (p *bicepParser) parseDeclBody(depth int, children *[]*resourceDecl) (declBody, error) {
	var body declBody
	_, err := p.expect(tokAssign)
	if err != nil {
		return body, err
	}
	p.skipNewlines()
	looped := p.peek().kind == tokLBracket
	switch {
	case looped:
		p.next()
		p.skipNewlines()
		body.loop, body.condition, err = p.parseForHeader(depth)
	case p.peek().kind == tokIdent && p.peek().text == "if":
		body.condition, err = p.parseIfCondition(depth)
	}
	if err != nil {
		return body, err
	}
	p.skipNewlines()
	if p.peek().kind == tokLBrace {
		body.value, err = p.parseObject(depth, children)
	} else {
		body.value, err = p.parseExpr(depth)
	}
	if err != nil {
		return body, err
	}
	if looped {
		p.skipNewlines()
		_, err = p.expect(tokRBracket)
	}
	return body, err
}

func (p *bicepParser) parseIfCondition(depth int) (exprNode, error) {
	p.next() // 'if'
	if _, err := p.expect(tokLParen); err != nil {
		return nil, err
	}
	p.skipNewlines()
	cond, err := p.parseExpr(depth)
	if err != nil {
		return nil, err
	}
	p.skipNewlines()
	if _, err = p.expect(tokRParen); err != nil {
		return nil, err
	}
	return cond, nil
}

func (p *bicepParser) parseModuleDecl() (*moduleDecl, error) {
	kw := p.next() // 'module'
	symTok, err := p.expect(tokIdent)
	if err != nil {
		return nil, err
	}
	srcTok, err := p.expect(tokString)
	if err != nil {
		return nil, err
	}
	body, err := p.parseDeclBody(1, nil)
	if err != nil {
		return nil, err
	}
	decl := &moduleDecl{
		Symbol:    symTok.text,
		Source:    srcTok.text,
		Condition: body.condition,
		Loop:      body.loop,
		Line:      kw.line,
	}
	decl.Scope, _ = bodyProperty(body.value, "scope")
	decl.Params, _ = bodyProperty(body.value, "params")
	return decl, nil
}
