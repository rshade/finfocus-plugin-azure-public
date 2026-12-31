package bicepparse

import (
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"
)

const (
	hexBase     = 16
	runeBitSize = 31
)

type tokKind int

const (
	tokEOF tokKind = iota
	tokNewline
	tokIdent
	tokNumber
	tokString
	tokInterpStart // 'text${
	tokInterpMid   // }text${
	tokInterpEnd   // }text'
	tokLParen
	tokRParen
	tokLBrace
	tokRBrace
	tokLBracket
	tokRBracket
	tokDot
	tokSafeDot
	tokComma
	tokColon
	tokQuestion
	tokNullCoal
	tokAt
	tokAssign
	tokEq
	tokNeq
	tokEqCI
	tokNeqCI
	tokLt
	tokLte
	tokGt
	tokGte
	tokAnd
	tokOr
	tokNot
	tokPlus
	tokMinus
	tokStar
	tokSlash
	tokPercent
	tokPipe
	tokArrow
	tokSpread
	tokDoubleColon
	tokCaret
)

type bicepToken struct {
	kind tokKind
	text string
	line int
}

type bicepLexer struct {
	file       string
	src        string
	pos        int
	line       int
	interpBr   []int // Stack of brace depths for active string interpolations.
	braceDepth int
	punct      []bicepToken
}

func newBicepLexer(file, src string) *bicepLexer {
	return &bicepLexer{
		file:  file,
		src:   src,
		line:  1,
		punct: punctuation(),
	}
}

// tokenize returns the file's tokens. A run of blank lines is one newline token,
// so looking past newlines is a constant-time step.
func (l *bicepLexer) tokenize() ([]bicepToken, error) {
	var tokens []bicepToken
	for {
		tok, err := l.nextToken()
		if err != nil {
			return nil, err
		}
		if tok.kind == tokNewline && len(tokens) > 0 && tokens[len(tokens)-1].kind == tokNewline {
			continue
		}
		tokens = append(tokens, tok)
		if tok.kind == tokEOF {
			return tokens, nil
		}
	}
}

func (l *bicepLexer) skipSpacesAndComments() error {
	for l.pos < len(l.src) {
		ch := l.src[l.pos]
		if ch == ' ' || ch == '\t' || ch == '\r' {
			l.pos++
			continue
		}
		if ch == '#' { // Pragma such as #disable-next-line.
			l.skipLine()
			continue
		}
		if ch == '/' && l.pos+1 < len(l.src) {
			skipped, err := l.trySkipComment()
			if err != nil {
				return err
			}
			if skipped {
				continue
			}
		}
		break
	}
	return nil
}

func (l *bicepLexer) trySkipComment() (bool, error) {
	switch l.src[l.pos+1] {
	case '/':
		l.skipLine()
		return true, nil
	case '*':
		return true, l.skipBlockComment()
	default:
		return false, nil
	}
}

func (l *bicepLexer) skipLine() {
	for l.pos < len(l.src) && l.src[l.pos] != '\n' {
		l.pos++
	}
}

func (l *bicepLexer) skipBlockComment() error {
	startLine := l.line
	l.pos += 2
	for l.pos+1 < len(l.src) {
		if l.src[l.pos] == '\n' {
			l.line++
		}
		if l.src[l.pos] == '*' && l.src[l.pos+1] == '/' {
			l.pos += 2
			return nil
		}
		l.pos++
	}
	return fmt.Errorf("%s:%d: unterminated block comment", l.file, startLine)
}

func (l *bicepLexer) nextToken() (bicepToken, error) {
	if err := l.skipSpacesAndComments(); err != nil {
		return bicepToken{}, err
	}
	if l.pos >= len(l.src) {
		return bicepToken{kind: tokEOF, line: l.line}, nil
	}

	line := l.line
	ch := l.src[l.pos]

	if ch == '\n' {
		l.pos++
		l.line++
		return bicepToken{kind: tokNewline, text: "\n", line: line}, nil
	}
	if ch == '}' && len(l.interpBr) > 0 && l.braceDepth == l.interpBr[len(l.interpBr)-1] {
		l.pos++
		return l.scanStringSegment(line, true)
	}
	if ch == '\'' {
		if strings.HasPrefix(l.src[l.pos:], "'''") {
			return l.scanMultilineString(line)
		}
		l.pos++
		return l.scanStringSegment(line, false)
	}
	if ch >= '0' && ch <= '9' {
		return l.scanNumber(line), nil
	}
	if isIdentStart(ch) {
		return l.scanIdent(line), nil
	}
	return l.scanPunct(line)
}

func (l *bicepLexer) scanMultilineString(line int) (bicepToken, error) {
	l.pos += 3
	// Skip optional newline immediately after opening '''.
	if l.pos < len(l.src) && l.src[l.pos] == '\r' {
		l.pos++
	}
	if l.pos < len(l.src) && l.src[l.pos] == '\n' {
		l.pos++
		l.line++
	}
	var sb strings.Builder
	for l.pos < len(l.src) {
		if strings.HasPrefix(l.src[l.pos:], "'''") {
			// The last three quotes of a run end the string; the rest are text.
			for strings.HasPrefix(l.src[l.pos:], "''''") {
				sb.WriteByte('\'')
				l.pos++
			}
			l.pos += 3
			return bicepToken{kind: tokString, text: sb.String(), line: line}, nil
		}
		if l.src[l.pos] == '\n' {
			l.line++
		}
		sb.WriteByte(l.src[l.pos])
		l.pos++
	}
	return bicepToken{}, fmt.Errorf("%s:%d: unterminated multiline string", l.file, line)
}

func (l *bicepLexer) scanStringSegment(line int, resuming bool) (bicepToken, error) {
	var sb strings.Builder
	for l.pos < len(l.src) {
		ch := l.src[l.pos]
		if ch == '\'' {
			l.pos++
			if resuming {
				l.interpBr = l.interpBr[:len(l.interpBr)-1]
				return bicepToken{kind: tokInterpEnd, text: sb.String(), line: line}, nil
			}
			return bicepToken{kind: tokString, text: sb.String(), line: line}, nil
		}
		if ch == '$' && l.pos+1 < len(l.src) && l.src[l.pos+1] == '{' {
			l.pos += 2
			if resuming {
				l.interpBr[len(l.interpBr)-1] = l.braceDepth
				return bicepToken{kind: tokInterpMid, text: sb.String(), line: line}, nil
			}
			l.interpBr = append(l.interpBr, l.braceDepth)
			return bicepToken{kind: tokInterpStart, text: sb.String(), line: line}, nil
		}
		if ch == '\\' && l.pos+1 < len(l.src) {
			l.pos++
			esc, err := l.decodeEscape(line)
			if err != nil {
				return bicepToken{}, err
			}
			sb.WriteString(esc)
			continue
		}
		if ch == '\n' {
			l.line++
		}
		sb.WriteByte(ch)
		l.pos++
	}
	return bicepToken{}, fmt.Errorf("%s:%d: unterminated string literal", l.file, line)
}

func (l *bicepLexer) decodeEscape(line int) (string, error) {
	ch := l.src[l.pos]
	l.pos++
	switch ch {
	case '\'':
		return "'", nil
	case '\\':
		return "\\", nil
	case '$':
		return "$", nil
	case 'n':
		return "\n", nil
	case 'r':
		return "\r", nil
	case 't':
		return "\t", nil
	case 'u':
		return l.decodeUnicodeEscape(line)
	default:
		return string(ch), nil
	}
}

// decodeUnicodeEscape reads the {hex} part of a \u{hex} escape.
func (l *bicepLexer) decodeUnicodeEscape(line int) (string, error) {
	rest := l.src[l.pos:]
	end := strings.IndexByte(rest, '}')
	if strings.HasPrefix(rest, "{") && end > 0 {
		code, err := strconv.ParseUint(rest[1:end], hexBase, runeBitSize)
		if err == nil && utf8.ValidRune(rune(code)) {
			l.pos += end + 1
			return string(rune(code)), nil
		}
	}
	return "", fmt.Errorf("%s:%d: invalid unicode escape in string", l.file, line)
}

func (l *bicepLexer) scanNumber(line int) bicepToken {
	start := l.pos
	for l.pos < len(l.src) && l.src[l.pos] >= '0' && l.src[l.pos] <= '9' {
		l.pos++
	}
	return bicepToken{kind: tokNumber, text: l.src[start:l.pos], line: line}
}

func (l *bicepLexer) scanIdent(line int) bicepToken {
	start := l.pos
	for l.pos < len(l.src) && isIdentPart(l.src[l.pos]) {
		l.pos++
	}
	return bicepToken{kind: tokIdent, text: l.src[start:l.pos], line: line}
}

// punctuation lists operator and delimiter tokens, longest first.
func punctuation() []bicepToken {
	return []bicepToken{
		{kind: tokSpread, text: "..."},
		{kind: tokArrow, text: "=>"},
		{kind: tokEq, text: "=="},
		{kind: tokEqCI, text: "=~"},
		{kind: tokNeq, text: "!="},
		{kind: tokNeqCI, text: "!~"},
		{kind: tokLte, text: "<="},
		{kind: tokGte, text: ">="},
		{kind: tokAnd, text: "&&"},
		{kind: tokOr, text: "||"},
		{kind: tokNullCoal, text: "??"},
		{kind: tokSafeDot, text: ".?"},
		{kind: tokDoubleColon, text: "::"},
		{kind: tokLParen, text: "("},
		{kind: tokRParen, text: ")"},
		{kind: tokLBrace, text: "{"},
		{kind: tokRBrace, text: "}"},
		{kind: tokLBracket, text: "["},
		{kind: tokRBracket, text: "]"},
		{kind: tokDot, text: "."},
		{kind: tokComma, text: ","},
		{kind: tokColon, text: ":"},
		{kind: tokQuestion, text: "?"},
		{kind: tokAt, text: "@"},
		{kind: tokAssign, text: "="},
		{kind: tokLt, text: "<"},
		{kind: tokGt, text: ">"},
		{kind: tokNot, text: "!"},
		{kind: tokPlus, text: "+"},
		{kind: tokMinus, text: "-"},
		{kind: tokStar, text: "*"},
		{kind: tokSlash, text: "/"},
		{kind: tokPercent, text: "%"},
		{kind: tokPipe, text: "|"},
		{kind: tokCaret, text: "^"},
	}
}

func (l *bicepLexer) scanPunct(line int) (bicepToken, error) {
	for _, tok := range l.punct {
		if !strings.HasPrefix(l.src[l.pos:], tok.text) {
			continue
		}
		l.pos += len(tok.text)
		switch {
		case tok.kind == tokLBrace:
			l.braceDepth++
		case tok.kind == tokRBrace && l.braceDepth > 0:
			l.braceDepth--
		}
		tok.line = line
		return tok, nil
	}
	return bicepToken{}, fmt.Errorf("%s:%d: unexpected character %q", l.file, line, l.src[l.pos])
}
