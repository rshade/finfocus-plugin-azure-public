package bicepparse

import (
	"fmt"
	"strconv"
)

func (p *bicepParser) parseExpr(depth int) (exprNode, error) {
	if depth > MaxNestingDepth {
		return nil, fmt.Errorf("%s:%d: expression nesting depth exceeds %d", p.file, p.peek().line, MaxNestingDepth)
	}
	return p.parseTernary(depth)
}

func (p *bicepParser) parseTernary(depth int) (exprNode, error) {
	cond, err := p.parseBinary(depth, 0)
	if err != nil {
		return nil, err
	}
	if p.peekPastNewlines().kind == tokQuestion {
		p.skipNewlines()
		qTok := p.next()
		p.skipNewlines()
		var trueExpr exprNode
		trueExpr, err = p.parseExpr(depth + 1)
		if err != nil {
			return nil, err
		}
		p.skipNewlines()
		if _, err = p.expect(tokColon); err != nil {
			return nil, err
		}
		p.skipNewlines()
		var falseExpr exprNode
		falseExpr, err = p.parseExpr(depth + 1)
		if err != nil {
			return nil, err
		}
		return &ternaryExpr{Cond: cond, TrueExpr: trueExpr, FalseExpr: falseExpr, Line: qTok.line}, nil
	}
	return cond, nil
}

const (
	precNullCoal = 1
	precOr       = 2
	precAnd      = 3
	precEquality = 4
	precCompare  = 5
	precAddSub   = 6
	precMulDiv   = 7
)

func binaryPrec(kind tokKind) int {
	switch kind { //nolint:exhaustive // Non-operator tokens return 0.
	case tokNullCoal:
		return precNullCoal
	case tokOr:
		return precOr
	case tokAnd:
		return precAnd
	case tokEq, tokNeq, tokEqCI, tokNeqCI:
		return precEquality
	case tokLt, tokLte, tokGt, tokGte:
		return precCompare
	case tokPlus, tokMinus:
		return precAddSub
	case tokStar, tokSlash, tokPercent:
		return precMulDiv
	default:
		return 0
	}
}

func (p *bicepParser) parseBinary(depth, minPrec int) (exprNode, error) {
	left, err := p.parseUnary(depth)
	if err != nil {
		return nil, err
	}
	for {
		op := p.peek()
		if op.kind == tokNewline && continuesLine(p.peekPastNewlines().kind) {
			op = p.peekPastNewlines()
		}
		prec := binaryPrec(op.kind)
		if prec == 0 || prec < minPrec {
			return left, nil
		}
		p.skipNewlines()
		p.next()
		p.skipNewlines()
		var right exprNode
		right, err = p.parseBinary(depth+1, prec+1)
		if err != nil {
			return nil, err
		}
		left = &binaryExpr{Op: op.text, Left: left, Right: right, Line: op.line}
	}
}

func (p *bicepParser) parseUnary(depth int) (exprNode, error) {
	tok := p.peek()
	if depth > MaxNestingDepth {
		return nil, fmt.Errorf("%s:%d: expression nesting depth exceeds %d", p.file, tok.line, MaxNestingDepth)
	}
	if tok.kind == tokNot || tok.kind == tokMinus {
		p.next()
		operand, err := p.parseUnary(depth + 1)
		if err != nil {
			return nil, err
		}
		return &unaryExpr{Op: tok.text, Operand: operand, Line: tok.line}, nil
	}
	primary, err := p.parsePrimary(depth)
	if err != nil {
		return nil, err
	}
	return p.parsePostfix(primary, depth)
}

func (p *bicepParser) parsePrimary(depth int) (exprNode, error) {
	tok := p.peek()
	if p.atLambda() {
		return p.parseLambda(depth)
	}
	switch tok.kind { //nolint:exhaustive // Only primary-starting tokens are valid here.
	case tokString:
		p.next()
		return &literalExpr{Val: tok.text, Line: tok.line}, nil
	case tokInterpStart:
		return p.parseInterpString(depth)
	case tokNumber:
		p.next()
		n, err := strconv.ParseInt(tok.text, decimalBase, floatBitSize)
		if err != nil {
			return nil, fmt.Errorf("%s:%d: invalid number %q", p.file, tok.line, tok.text)
		}
		return &literalExpr{Val: n, Line: tok.line}, nil
	case tokIdent:
		return p.parseIdentOrCall(depth)
	case tokLParen:
		p.next()
		p.skipNewlines()
		inner, err := p.parseExpr(depth + 1)
		if err != nil {
			return nil, err
		}
		p.skipNewlines()
		if _, err = p.expect(tokRParen); err != nil {
			return nil, err
		}
		return inner, nil
	case tokLBrace:
		return p.parseObject(depth+1, nil)
	case tokLBracket:
		return p.parseArrayOrFor(depth + 1)
	default:
		return nil, fmt.Errorf("%s:%d: unexpected token %q", p.file, tok.line, tok.text)
	}
}

// atLambda reports `x =>` or `(x, y) =>` at the current token.
func (p *bicepParser) atLambda() bool {
	i := p.pos
	switch p.peek().kind { //nolint:exhaustive // Only these tokens start a lambda.
	case tokIdent:
		i++
	case tokLParen:
		i++
		for i < len(p.tokens) && (p.tokens[i].kind == tokIdent || p.tokens[i].kind == tokComma) {
			i++
		}
		if i >= len(p.tokens) || p.tokens[i].kind != tokRParen {
			return false
		}
		i++
	default:
		return false
	}
	return i < len(p.tokens) && p.tokens[i].kind == tokArrow
}

// parseLambda consumes a lambda. Functions that take one are not evaluated.
func (p *bicepParser) parseLambda(depth int) (exprNode, error) {
	line := p.peek().line
	for p.peek().kind != tokArrow {
		p.next()
	}
	p.next()
	p.skipNewlines()
	if _, err := p.parseExpr(depth + 1); err != nil {
		return nil, err
	}
	return &unknownExpr{Line: line}, nil
}

func (p *bicepParser) parseInterpString(depth int) (exprNode, error) {
	start := p.next()
	res := &interpExpr{Line: start.line}
	if start.text != "" {
		res.Parts = append(res.Parts, &literalExpr{Val: start.text, Line: start.line})
	}
	for {
		expr, err := p.parseExpr(depth + 1)
		if err != nil {
			return nil, err
		}
		res.Parts = append(res.Parts, expr)
		cont := p.peek()
		if cont.kind == tokInterpMid {
			p.next()
			if cont.text != "" {
				res.Parts = append(res.Parts, &literalExpr{Val: cont.text, Line: cont.line})
			}
			continue
		}
		if cont.kind == tokInterpEnd {
			p.next()
			if cont.text != "" {
				res.Parts = append(res.Parts, &literalExpr{Val: cont.text, Line: cont.line})
			}
			return res, nil
		}
		return nil, fmt.Errorf("%s:%d: expected end of interpolated string, got %q", p.file, cont.line, cont.text)
	}
}

func (p *bicepParser) parseIdentOrCall(depth int) (exprNode, error) {
	tok := p.next()
	switch tok.text {
	case literalTrue:
		return &literalExpr{Val: true, Line: tok.line}, nil
	case literalFalse:
		return &literalExpr{Val: false, Line: tok.line}, nil
	case "null":
		return &literalExpr{Val: nil, Line: tok.line}, nil
	}
	if p.peek().kind == tokLParen {
		args, err := p.parseCallArgs(depth)
		if err != nil {
			return nil, err
		}
		return &callExpr{Name: tok.text, Args: args, Line: tok.line}, nil
	}
	return &identExpr{Name: tok.text, Line: tok.line}, nil
}

func (p *bicepParser) parseCallArgs(depth int) ([]exprNode, error) {
	if _, err := p.expect(tokLParen); err != nil {
		return nil, err
	}
	var args []exprNode
	p.skipNewlines()
	if p.peek().kind == tokRParen {
		p.next()
		return args, nil
	}
	for {
		p.skipNewlines()
		arg, err := p.parseExpr(depth + 1)
		if err != nil {
			return nil, err
		}
		args = append(args, arg)
		p.skipNewlines()
		if p.peek().kind == tokRParen {
			p.next()
			return args, nil
		}
		if _, err = p.expect(tokComma); err != nil {
			return nil, err
		}
	}
}

// parseObject parses `{...}`. With children set, it is a resource body, whose
// nested resource declarations go there.
func (p *bicepParser) parseObject(depth int, children *[]*resourceDecl) (*objectExpr, error) {
	openTok, err := p.expect(tokLBrace)
	if err != nil {
		return nil, err
	}
	obj := &objectExpr{Line: openTok.line}
	for {
		p.skipSeparators()
		switch tok := p.peek(); {
		case tok.kind == tokRBrace:
			p.next()
			return obj, nil
		case tok.kind == tokEOF:
			return nil, fmt.Errorf("%s:%d: unclosed object", p.file, openTok.line)
		case children != nil && p.atNestedResource():
			var child *resourceDecl
			if child, err = p.parseNestedResource(depth + 1); err != nil {
				return nil, err
			}
			*children = append(*children, child)
		default:
			var entry objectEntry
			if entry, err = p.parseObjectEntry(depth + 1); err != nil {
				return nil, err
			}
			obj.Entries = append(obj.Entries, entry)
		}
	}
}

func (p *bicepParser) skipSeparators() {
	for p.peek().kind == tokNewline || p.peek().kind == tokComma {
		p.next()
	}
}

func (p *bicepParser) atNestedResource() bool {
	tok := p.peek()
	if tok.kind == tokAt {
		return true
	}
	return tok.kind == tokIdent && tok.text == keywordResource &&
		p.pos+1 < len(p.tokens) && p.tokens[p.pos+1].kind == tokIdent
}

func (p *bicepParser) parseNestedResource(depth int) (*resourceDecl, error) {
	if _, err := p.parseDecorators(); err != nil {
		return nil, err
	}
	if tok := p.peek(); tok.kind != tokIdent || tok.text != keywordResource {
		return nil, fmt.Errorf("%s:%d: expected nested resource, got %q", p.file, tok.line, tok.text)
	}
	return p.parseResourceDecl(depth)
}

func (p *bicepParser) parseObjectEntry(depth int) (objectEntry, error) {
	var entry objectEntry
	var err error
	keyTok := p.peek()
	switch keyTok.kind { //nolint:exhaustive // Other tokens cannot start an entry.
	case tokIdent, tokString:
		entry.Key = p.next().text
	case tokInterpStart:
		if entry.KeyExpr, err = p.parseInterpString(depth); err != nil {
			return entry, err
		}
	case tokSpread:
		p.next()
		entry.Spread = true
		entry.Value, err = p.parseExpr(depth)
		return entry, err
	default:
		return entry, fmt.Errorf("%s:%d: expected object key, got %q", p.file, keyTok.line, keyTok.text)
	}
	if _, err = p.expect(tokColon); err != nil {
		return entry, err
	}
	p.skipNewlines()
	entry.Value, err = p.parseExpr(depth)
	return entry, err
}

func (p *bicepParser) parseArrayOrFor(depth int) (exprNode, error) {
	openTok, err := p.expect(tokLBracket)
	if err != nil {
		return nil, err
	}
	p.skipNewlines()
	if p.peek().kind == tokIdent && p.peek().text == "for" {
		return p.parseForExpr(depth)
	}
	arr := &arrayExpr{Line: openTok.line}
	for {
		p.skipSeparators()
		tok := p.peek()
		if tok.kind == tokRBracket {
			p.next()
			return arr, nil
		}
		if tok.kind == tokSpread {
			p.next()
		}
		var elem exprNode
		elem, err = p.parseExpr(depth + 1)
		if err != nil {
			return nil, err
		}
		if tok.kind == tokSpread {
			elem = &spreadExpr{Value: elem, Line: tok.line}
		}
		arr.Elems = append(arr.Elems, elem)
	}
}

func (p *bicepParser) parseForExpr(depth int) (exprNode, error) {
	expr := &forExpr{Line: p.peek().line}
	var err error
	if expr.Loop, expr.Filter, err = p.parseForHeader(depth); err != nil {
		return nil, err
	}
	if expr.Body, err = p.parseExpr(depth + 1); err != nil {
		return nil, err
	}
	p.skipNewlines()
	if _, err = p.expect(tokRBracket); err != nil {
		return nil, err
	}
	return expr, nil
}

// parseForHeader parses `for x in source:` and an optional `if (...)` filter.
func (p *bicepParser) parseForHeader(depth int) (*loopSpec, exprNode, error) {
	if err := p.expectKeyword("for"); err != nil {
		return nil, nil, err
	}
	loop, err := p.parseForVars()
	if err != nil {
		return nil, nil, err
	}
	if err = p.expectKeyword("in"); err != nil {
		return nil, nil, err
	}
	if loop.Source, err = p.parseExpr(depth + 1); err != nil {
		return nil, nil, err
	}
	if _, err = p.expect(tokColon); err != nil {
		return nil, nil, err
	}
	p.skipNewlines()
	var filter exprNode
	if p.peek().kind == tokIdent && p.peek().text == "if" {
		if filter, err = p.parseIfCondition(depth + 1); err != nil {
			return nil, nil, err
		}
		p.skipNewlines()
	}
	return loop, filter, nil
}

func (p *bicepParser) expectKeyword(word string) error {
	tok := p.next()
	if tok.kind != tokIdent || tok.text != word {
		return fmt.Errorf("%s:%d: expected %q, got %q", p.file, tok.line, word, tok.text)
	}
	return nil
}

func (p *bicepParser) parseForVars() (*loopSpec, error) {
	loop := &loopSpec{}
	if p.peek().kind != tokLParen {
		itemTok, err := p.expect(tokIdent)
		if err != nil {
			return nil, err
		}
		loop.ItemVar = itemTok.text
		return loop, nil
	}
	p.next()
	itemTok, err := p.expect(tokIdent)
	if err != nil {
		return nil, err
	}
	if _, err = p.expect(tokComma); err != nil {
		return nil, err
	}
	idxTok, err := p.expect(tokIdent)
	if err != nil {
		return nil, err
	}
	if _, err = p.expect(tokRParen); err != nil {
		return nil, err
	}
	loop.ItemVar = itemTok.text
	loop.IndexVar = idxTok.text
	return loop, nil
}

func (p *bicepParser) parsePostfix(expr exprNode, depth int) (exprNode, error) {
	for {
		var err error
		switch p.peek().kind { //nolint:exhaustive // Only postfix operator tokens continue the chain.
		case tokDot, tokSafeDot:
			expr, err = p.parseDotPostfix(expr, depth)
		case tokDoubleColon:
			p.next()
			var child bicepToken
			child, err = p.expect(tokIdent)
			expr = &nestedRefExpr{Parent: expr, Child: child.text, Line: child.line}
		case tokLBracket:
			expr, err = p.parseIndexPostfix(expr, depth)
		case tokNot:
			if p.peek().line == expr.exprLine() {
				p.next()
				continue
			}
			return expr, nil
		default:
			return expr, nil
		}
		if err != nil {
			return nil, err
		}
	}
}

func (p *bicepParser) parseDotPostfix(expr exprNode, depth int) (exprNode, error) {
	tok := p.next()
	propTok, err := p.expect(tokIdent)
	if err != nil {
		return nil, err
	}
	if p.peek().kind == tokLParen {
		args, argsErr := p.parseCallArgs(depth)
		if argsErr != nil {
			return nil, argsErr
		}
		if id, ok := expr.(*identExpr); ok && (id.Name == "az" || id.Name == "sys") {
			return &callExpr{Name: propTok.text, Args: args, Line: tok.line}, nil
		}
		// A method on a resource, such as listKeys(), or an imported function.
		return &unknownExpr{Line: tok.line}, nil
	}
	return &memberExpr{Target: expr, Property: propTok.text, Safe: tok.kind == tokSafeDot, Line: tok.line}, nil
}

func (p *bicepParser) parseIndexPostfix(expr exprNode, depth int) (exprNode, error) {
	tok := p.next()
	safe := p.peek().kind == tokQuestion
	if safe {
		p.next()
	}
	fromEnd := p.peek().kind == tokCaret
	if fromEnd {
		p.next()
	}
	idx, err := p.parseExpr(depth + 1)
	if err != nil {
		return nil, err
	}
	if _, err = p.expect(tokRBracket); err != nil {
		return nil, err
	}
	return &indexExpr{Target: expr, Index: idx, Safe: safe, FromEnd: fromEnd, Line: tok.line}, nil
}
