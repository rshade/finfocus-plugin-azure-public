package bicepparse

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"
)

// parseARMExprString converts an ARM template string value into an exprNode.
// Values wrapped in "[...]" are parsed as ARM expressions; values starting
// with "[[" unescape to a literal string starting with "[".
func parseARMExprString(s string, line int, filePath string) (exprNode, error) {
	if strings.HasPrefix(s, "[[") {
		return &literalExpr{Val: s[1:], Line: line}, nil
	}
	if strings.HasPrefix(s, "[") && strings.HasSuffix(s, "]") && strings.TrimSpace(s[1:len(s)-1]) != "" {
		inner := s[1 : len(s)-1]
		p := &armExprParser{
			src:  inner,
			line: line,
			file: filePath,
		}
		expr, err := p.parseExpr(0)
		if err != nil {
			return nil, err
		}
		p.skipWS()
		if p.pos < len(p.src) {
			return nil, fmt.Errorf(
				"%s:%d: unexpected trailing token %q in ARM expression",
				filePath,
				line,
				p.src[p.pos:],
			)
		}
		return expr, nil
	}
	return &literalExpr{Val: s, Line: line}, nil
}

type armExprParser struct {
	src  string
	pos  int
	line int
	file string
}

func (p *armExprParser) skipWS() {
	for p.pos < len(p.src) && unicode.IsSpace(rune(p.src[p.pos])) {
		p.pos++
	}
}

func (p *armExprParser) parseExpr(depth int) (exprNode, error) {
	if depth > MaxNestingDepth {
		return nil, fmt.Errorf("%s:%d: ARM expression nesting depth exceeds %d", p.file, p.line, MaxNestingDepth)
	}
	p.skipWS()
	if p.pos >= len(p.src) {
		return nil, fmt.Errorf("%s:%d: unexpected end of ARM expression", p.file, p.line)
	}

	var expr exprNode
	var err error
	ch := p.src[p.pos]
	switch {
	case ch == '\'':
		expr, err = p.parseString()
	case ch == '(':
		p.pos++
		expr, err = p.parseExpr(depth + 1)
		if err != nil {
			return nil, err
		}
		p.skipWS()
		if p.pos >= len(p.src) || p.src[p.pos] != ')' {
			return nil, fmt.Errorf("%s:%d: expected ')' in ARM expression", p.file, p.line)
		}
		p.pos++
	case ch == '-' || (ch >= '0' && ch <= '9'):
		expr, err = p.parseNumber()
	case isIdentStart(ch):
		expr, err = p.parseIdentOrCall(depth)
	default:
		return nil, fmt.Errorf("%s:%d: unexpected character %q in ARM expression", p.file, p.line, ch)
	}
	if err != nil {
		return nil, err
	}
	return p.parsePostfix(expr, depth)
}

func (p *armExprParser) parseString() (exprNode, error) {
	p.pos++ // Opening single quote.
	var sb strings.Builder
	for p.pos < len(p.src) {
		ch := p.src[p.pos]
		p.pos++
		if ch == '\'' {
			if p.pos < len(p.src) && p.src[p.pos] == '\'' {
				sb.WriteByte('\'')
				p.pos++
				continue
			}
			return &literalExpr{Val: sb.String(), Line: p.line}, nil
		}
		sb.WriteByte(ch)
	}
	return nil, fmt.Errorf("%s:%d: unterminated string in ARM expression", p.file, p.line)
}

func (p *armExprParser) parseNumber() (exprNode, error) {
	start := p.pos
	if p.src[p.pos] == '-' {
		p.pos++
	}
	if p.pos >= len(p.src) || p.src[p.pos] < '0' || p.src[p.pos] > '9' {
		return nil, fmt.Errorf("%s:%d: invalid number in ARM expression", p.file, p.line)
	}
	isFloat := false
	for p.pos < len(p.src) && p.src[p.pos] >= '0' && p.src[p.pos] <= '9' {
		p.pos++
	}
	if p.pos < len(p.src) && p.src[p.pos] == '.' {
		isFloat = true
		p.pos++
		for p.pos < len(p.src) && p.src[p.pos] >= '0' && p.src[p.pos] <= '9' {
			p.pos++
		}
	}
	raw := p.src[start:p.pos]
	if isFloat {
		f, err := strconv.ParseFloat(raw, floatBitSize)
		if err != nil {
			return nil, fmt.Errorf("%s:%d: invalid float %q: %w", p.file, p.line, raw, err)
		}
		return &literalExpr{Val: f, Line: p.line}, nil
	}
	n, err := strconv.ParseInt(raw, decimalBase, floatBitSize)
	if err != nil {
		return nil, fmt.Errorf("%s:%d: invalid integer %q: %w", p.file, p.line, raw, err)
	}
	return &literalExpr{Val: n, Line: p.line}, nil
}

func (p *armExprParser) readIdent() string {
	start := p.pos
	for p.pos < len(p.src) && isIdentPart(p.src[p.pos]) {
		p.pos++
	}
	return p.src[start:p.pos]
}

func (p *armExprParser) parseIdentOrCall(depth int) (exprNode, error) {
	name := p.readIdent()
	lower := strings.ToLower(name)
	p.skipWS()
	if p.pos >= len(p.src) || p.src[p.pos] != '(' {
		switch lower {
		case literalTrue:
			return &literalExpr{Val: true, Line: p.line}, nil
		case literalFalse:
			return &literalExpr{Val: false, Line: p.line}, nil
		case "null":
			return &literalExpr{Val: nil, Line: p.line}, nil
		default:
			return &identExpr{Name: name, Line: p.line}, nil
		}
	}
	args, err := p.parseCallArgs(depth)
	if err != nil {
		return nil, err
	}
	return &callExpr{Name: name, Args: args, Line: p.line}, nil
}

func (p *armExprParser) parseCallArgs(depth int) ([]exprNode, error) {
	p.pos++ // Consume '('.
	var args []exprNode
	p.skipWS()
	if p.pos < len(p.src) && p.src[p.pos] == ')' {
		p.pos++
		return args, nil
	}
	for {
		arg, err := p.parseExpr(depth + 1)
		if err != nil {
			return nil, err
		}
		args = append(args, arg)
		p.skipWS()
		if p.pos >= len(p.src) {
			return nil, fmt.Errorf("%s:%d: unterminated function call in ARM expression", p.file, p.line)
		}
		if p.src[p.pos] == ')' {
			p.pos++
			return args, nil
		}
		if p.src[p.pos] != ',' {
			return nil, fmt.Errorf("%s:%d: expected ',' or ')' in ARM expression", p.file, p.line)
		}
		p.pos++
	}
}

func (p *armExprParser) parsePostfix(expr exprNode, depth int) (exprNode, error) {
	for {
		p.skipWS()
		if p.pos >= len(p.src) {
			return expr, nil
		}
		switch p.src[p.pos] {
		case '.':
			next, err := p.parseMemberPostfix(expr, depth)
			if err != nil {
				return nil, err
			}
			expr = next
		case '[':
			p.pos++
			idx, err := p.parseExpr(depth + 1)
			if err != nil {
				return nil, err
			}
			p.skipWS()
			if p.pos >= len(p.src) || p.src[p.pos] != ']' {
				return nil, fmt.Errorf("%s:%d: expected ']' in ARM expression", p.file, p.line)
			}
			p.pos++
			expr = &indexExpr{Target: expr, Index: idx, Line: p.line}
		default:
			return expr, nil
		}
	}
}

func (p *armExprParser) parseMemberPostfix(expr exprNode, depth int) (exprNode, error) {
	p.pos++ // Consume '.'.
	p.skipWS()
	if p.pos >= len(p.src) || !isIdentStart(p.src[p.pos]) {
		return nil, fmt.Errorf("%s:%d: expected property name after '.' in ARM expression", p.file, p.line)
	}
	prop := p.readIdent()
	p.skipWS()
	if p.pos < len(p.src) && p.src[p.pos] == '(' {
		if _, err := p.parseCallArgs(depth); err != nil {
			return nil, err
		}
		// A call on a namespace or object is a user-defined or runtime function.
		return &unknownExpr{Line: p.line}, nil
	}
	return &memberExpr{Target: expr, Property: prop, Line: p.line}, nil
}

func isIdentStart(ch byte) bool {
	return (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || ch == '_'
}

func isIdentPart(ch byte) bool {
	return isIdentStart(ch) || (ch >= '0' && ch <= '9')
}
