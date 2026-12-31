package bicepparse

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"sort"
	"strings"
)

const (
	armSchemaTemplateMarker = "deploymenttemplate"
	armSchemaParamsMarker   = "deploymentparameters"
	armTypePrefix           = "microsoft."
	armParamsFileSuffix     = ".parameters.json"
)

// errUnrelatedJSON marks malformed JSON that shows no sign of being an ARM
// template, such as a tsconfig.json with trailing commas.
var errUnrelatedJSON = errors.New("not an ARM template")

// loadARMDocument parses an ARM JSON deployment template or parameter file into
// the shared templateDocument IR. It returns nil for other JSON files.
func loadARMDocument(filePath string, raw []byte) (*templateDocument, error) {
	root, err := decodeARMJSON(filePath, raw)
	if err != nil {
		if !mentionsARM(filePath, raw) {
			return nil, fmt.Errorf("%w: %w", errUnrelatedJSON, err)
		}
		return nil, err
	}
	obj, ok := root.(map[string]any)
	switch {
	case !ok:
		return nil, nil //nolint:nilnil // No document for an unrelated file.
	case isARMParamsDoc(filePath, obj) && !hasSchema(obj, armSchemaTemplateMarker):
		return buildARMParamsDoc(filePath, obj), nil
	case isARMTemplateDoc(obj):
		doc, buildErr := buildARMTemplateDoc(filePath, obj, 0)
		return doc, locateExprError(buildErr, filePath, raw)
	default:
		return nil, nil //nolint:nilnil // No document for an unrelated file.
	}
}

func hasSchema(obj map[string]any, marker string) bool {
	schema, _ := obj["$schema"].(string)
	return strings.Contains(strings.ToLower(schema), marker)
}

// exprError is a syntax error in the ARM expression text. Decoded JSON has no
// positions, so locateExprError finds the line afterward.
type exprError struct {
	text string
	err  error
}

func (e *exprError) Error() string { return e.err.Error() }
func (e *exprError) Unwrap() error { return e.err }

// locateExprError adds the source line of an expression syntax error. An
// expression whose JSON text has escapes keeps the error as it is.
func locateExprError(err error, filePath string, raw []byte) error {
	var syntax *exprError
	if !errors.As(err, &syntax) {
		return err
	}
	offset := bytes.Index(raw, []byte(`"`+syntax.text+`"`))
	if offset < 0 {
		return err
	}
	detail := strings.TrimPrefix(syntax.Error(), filePath+":1: ")
	return errInvalid("%s:%d: %s", filePath, byteOffsetToLine(raw, int64(offset)), detail)
}

// mentionsARM reports whether text that failed to decode looks like a template.
func mentionsARM(filePath string, raw []byte) bool {
	text := strings.ToLower(string(raw))
	return strings.HasSuffix(strings.ToLower(filePath), armParamsFileSuffix) ||
		strings.Contains(text, armSchemaTemplateMarker) ||
		strings.Contains(text, armSchemaParamsMarker) ||
		strings.Contains(text, `"`+armTypePrefix)
}

func decodeARMJSON(filePath string, raw []byte) (any, error) {
	cleaned, err := stripJSONComments(raw)
	if err != nil {
		return nil, errInvalid("%s: %w", filePath, err)
	}
	root, err := decodeJSON(cleaned)
	if err != nil {
		return nil, errInvalid(
			"%s:%d: invalid JSON: %w",
			filePath,
			byteOffsetToLine(cleaned, syntaxErrOffset(err)),
			err,
		)
	}
	return root, nil
}

// decodeJSON decodes one JSON document, keeping numbers as json.Number.
func decodeJSON(raw []byte) (any, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var root any
	if err := dec.Decode(&root); err != nil {
		return nil, err
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, errors.New("unexpected content after the document")
	}
	return root, nil
}

func syntaxErrOffset(err error) int64 {
	var se *json.SyntaxError
	if errors.As(err, &se) {
		return se.Offset
	}
	return 0
}

func byteOffsetToLine(data []byte, offset int64) int {
	if offset <= 0 {
		return 1
	}
	if offset > int64(len(data)) {
		offset = int64(len(data))
	}
	return 1 + bytes.Count(data[:offset], []byte{'\n'})
}

// stripJSONComments removes // line comments and /* */ block comments while
// preserving newlines (so line numbers stay intact) and string literals.
func stripJSONComments(src []byte) ([]byte, error) {
	out := make([]byte, 0, len(src))
	inString := false
	escaped := false
	for i := 0; i < len(src); i++ {
		ch := src[i]
		if inString {
			out = append(out, ch)
			inString, escaped = advanceJSONString(ch, escaped)
			continue
		}
		if ch == '"' {
			inString = true
			out = append(out, ch)
			continue
		}
		if ch == '/' && i+1 < len(src) {
			nextIdx, skipped := skipJSONComment(src, i, &out)
			if nextIdx > len(src) {
				return nil, errors.New("unterminated block comment")
			}
			if skipped {
				i = nextIdx
				continue
			}
		}
		out = append(out, ch)
	}
	return out, nil
}

func advanceJSONString(ch byte, escaped bool) (bool, bool) {
	switch {
	case escaped:
		return true, false
	case ch == '\\':
		return true, true
	case ch == '"':
		return false, false
	default:
		return true, false
	}
}

// skipJSONComment returns the index of the comment's last byte, which is past
// the end of src for an unterminated block comment.
func skipJSONComment(src []byte, i int, out *[]byte) (int, bool) {
	switch src[i+1] {
	case '/':
		i += 2
		for i < len(src) && src[i] != '\n' {
			i++
		}
		if i < len(src) {
			*out = append(*out, '\n')
		}
		return i, true
	case '*':
		i += 2
		for i+1 < len(src) && (src[i] != '*' || src[i+1] != '/') {
			if src[i] == '\n' {
				*out = append(*out, '\n')
			}
			i++
		}
		if i+1 >= len(src) {
			return len(src) + 1, true
		}
		*out = append(*out, ' ') // Keeps the tokens on each side apart.
		return i + 1, true
	default:
		return i, false
	}
}

func isARMParamsDoc(filePath string, obj map[string]any) bool {
	if hasSchema(obj, armSchemaParamsMarker) {
		return true
	}
	if !strings.HasSuffix(strings.ToLower(filePath), armParamsFileSuffix) {
		return false
	}
	_, hasParams := obj["parameters"].(map[string]any)
	return hasParams
}

func isARMTemplateDoc(obj map[string]any) bool {
	if hasSchema(obj, armSchemaTemplateMarker) {
		return true
	}
	if rawRes, ok := obj["resources"].([]any); ok {
		return sliceHasMicrosoftResource(rawRes)
	}
	if rawRes, ok := obj["resources"].(map[string]any); ok {
		return mapHasMicrosoftResource(rawRes)
	}
	return false
}

func isMicrosoftResourceMap(m map[string]any) bool {
	typ, ok := m["type"].(string)
	return ok && strings.HasPrefix(strings.ToLower(typ), armTypePrefix)
}

func sliceHasMicrosoftResource(resources []any) bool {
	for _, entry := range resources {
		if m, ok := entry.(map[string]any); ok && isMicrosoftResourceMap(m) {
			return true
		}
	}
	return false
}

func mapHasMicrosoftResource(resources map[string]any) bool {
	for _, entry := range resources {
		if m, ok := entry.(map[string]any); ok && isMicrosoftResourceMap(m) {
			return true
		}
	}
	return false
}

// buildARMParamsDoc reads parameter values. They are literals: ARM does not
// evaluate expressions in a parameter file. A Key Vault reference has no value,
// so it is unresolved.
func buildARMParamsDoc(filePath string, obj map[string]any) *templateDocument {
	doc := &templateDocument{Path: filePath, IsParams: true, Params: make(map[string]*paramDecl)}
	paramsObj, _ := obj["parameters"].(map[string]any)
	for name, raw := range paramsObj {
		decl := &paramDecl{Name: name, Default: &unknownExpr{Line: 1}}
		if entry, ok := raw.(map[string]any); ok {
			if val, exists := entry["value"]; exists {
				decl.Default = &literalExpr{Val: normalizeJSON(val), Line: 1}
			}
		}
		doc.Params[name] = decl
	}
	return doc
}

func buildARMTemplateDoc(filePath string, obj map[string]any, depth int) (*templateDocument, error) {
	if depth > MaxNestingDepth {
		return nil, errInvalid("%s: template nesting depth exceeds %d", filePath, MaxNestingDepth)
	}
	version, _ := obj["languageVersion"].(string)
	doc := &templateDocument{
		Path:              filePath,
		InnerScopeDefault: strings.HasPrefix(version, "2."),
		Params:            make(map[string]*paramDecl),
		Vars:              make(map[string]exprNode),
	}
	if err := loadARMParams(filePath, obj, doc); err != nil {
		return nil, err
	}
	if err := loadARMVars(filePath, obj, doc); err != nil {
		return nil, err
	}
	if err := loadARMResources(filePath, obj, doc, depth); err != nil {
		return nil, err
	}
	return doc, nil
}

func loadARMParams(filePath string, obj map[string]any, doc *templateDocument) error {
	paramsObj, _ := obj["parameters"].(map[string]any)
	for _, name := range sortedMapKeys(paramsObj) {
		spec, ok := paramsObj[name].(map[string]any)
		if !ok {
			continue
		}
		typStr, _ := spec["type"].(string)
		decl := &paramDecl{
			Name:   name,
			Type:   typStr,
			Secure: strings.EqualFold(typStr, "securestring") || strings.EqualFold(typStr, "secureobject"),
		}
		if nullable, _ := spec["nullable"].(bool); nullable {
			decl.Type += "?"
		}
		if rawDef, exists := spec["defaultValue"]; exists {
			expr, err := armValueToExpr(rawDef, 1, filePath, 0)
			if err != nil {
				return errInvalid("%w", err)
			}
			decl.Default = expr
		}
		doc.Params[name] = decl
	}
	return nil
}

func loadARMVars(filePath string, obj map[string]any, doc *templateDocument) error {
	varsObj, _ := obj["variables"].(map[string]any)
	for _, name := range sortedMapKeys(varsObj) {
		loops, ok, err := armCopyEntries(name, varsObj[name], 1, filePath, 0)
		if err != nil {
			return errInvalid("%w", err)
		}
		if ok {
			for _, loop := range loops {
				doc.Vars[loop.Key] = loop.Value
			}
			continue
		}
		expr, err := armValueToExpr(varsObj[name], 1, filePath, 0)
		if err != nil {
			return errInvalid("%w", err)
		}
		doc.Vars[name] = expr
	}
	return nil
}

func loadARMResources(filePath string, obj map[string]any, doc *templateDocument, depth int) error {
	switch raw := obj["resources"].(type) {
	case []any:
		for i, item := range raw {
			m, ok := item.(map[string]any)
			if !ok {
				continue
			}
			symbol := armResourceSymbol(m, i)
			decl, err := buildARMResourceDecl(filePath, symbol, m, depth+1)
			if err != nil {
				return err
			}
			doc.Resources = append(doc.Resources, decl)
		}
	case map[string]any:
		for _, symbol := range sortedMapKeys(raw) {
			m, ok := raw[symbol].(map[string]any)
			if !ok {
				continue
			}
			decl, err := buildARMResourceDecl(filePath, symbol, m, depth+1)
			if err != nil {
				return err
			}
			doc.Resources = append(doc.Resources, decl)
		}
	}
	return nil
}

func armResourceSymbol(m map[string]any, idx int) string {
	if name, ok := m[keyName].(string); ok && name != "" && !strings.HasPrefix(name, "[") {
		return name
	}
	return fmt.Sprintf("resource_%d", idx)
}

func buildARMResourceDecl(filePath, symbol string, m map[string]any, depth int) (*resourceDecl, error) {
	if depth > MaxNestingDepth {
		return nil, errInvalid("%s: resource nesting depth exceeds %d", filePath, MaxNestingDepth)
	}
	typStr, _ := m["type"].(string)
	decl := &resourceDecl{
		Symbol: symbol,
		Type:   typStr,
		Line:   1,
	}
	if existing, ok := m["existing"].(bool); ok {
		decl.Existing = existing
	}
	if condRaw, exists := m["condition"]; exists {
		expr, err := armValueToExpr(condRaw, 1, filePath, depth)
		if err != nil {
			return nil, errInvalid("%w", err)
		}
		decl.Condition = expr
	}
	if copyObj, ok := m["copy"].(map[string]any); ok {
		if countRaw, exists := copyObj["count"]; exists {
			countExpr, err := armValueToExpr(countRaw, 1, filePath, depth)
			if err != nil {
				return nil, errInvalid("%w", err)
			}
			copyName, _ := copyObj[keyName].(string)
			decl.Loop = &loopSpec{Count: countExpr, CopyName: copyName}
		}
	}
	if strings.EqualFold(typStr, armDeploymentType) {
		var err error
		if m, err = extractNestedTemplate(filePath, decl, m, depth); err != nil {
			return nil, err
		}
	}
	bodyExpr, err := armValueToExpr(m, 1, filePath, depth)
	if err != nil {
		return nil, errInvalid("%w", err)
	}
	decl.Body = bodyExpr

	children, childErr := parseARMChildResources(filePath, m, depth)
	if childErr != nil {
		return nil, childErr
	}
	decl.Children = children
	return decl, nil
}

// extractNestedTemplate parses a deployment's inline template into decl.Nested
// and returns the resource without it. The template's expressions belong to its
// own scope, so they are not part of the deployment's attributes.
func extractNestedTemplate(
	filePath string, decl *resourceDecl, m map[string]any, depth int,
) (map[string]any, error) {
	properties, _ := m[keyProperties].(map[string]any)
	tmpl, ok := properties["template"].(map[string]any)
	if !ok {
		return m, nil
	}
	doc, err := buildARMTemplateDoc(filePath, tmpl, depth+1)
	if err != nil {
		return nil, err
	}
	evaluation, _ := properties["expressionEvaluationOptions"].(map[string]any)
	evalScope, _ := evaluation["scope"].(string)
	decl.Nested = &nestedTemplate{Doc: doc, Scope: evalScope}

	properties = maps.Clone(properties)
	delete(properties, "template")
	m = maps.Clone(m)
	m[keyProperties] = properties
	return m, nil
}

func parseARMChildResources(filePath string, m map[string]any, depth int) ([]*resourceDecl, error) {
	rawChildren, ok := m["resources"].([]any)
	if !ok {
		return nil, nil
	}
	var children []*resourceDecl
	for i, item := range rawChildren {
		cm, isMap := item.(map[string]any)
		if !isMap {
			continue
		}
		childSym := armResourceSymbol(cm, i)
		child, err := buildARMResourceDecl(filePath, childSym, cm, depth+1)
		if err != nil {
			return nil, err
		}
		children = append(children, child)
	}
	return children, nil
}

func armValueToExpr(v any, line int, filePath string, depth int) (exprNode, error) {
	if depth > MaxNestingDepth {
		return nil, fmt.Errorf("%s:%d: JSON nesting depth exceeds %d", filePath, line, MaxNestingDepth)
	}
	switch val := v.(type) {
	case nil, bool:
		return &literalExpr{Val: val, Line: line}, nil
	case json.Number:
		return armNumberToExpr(val, line, filePath)
	case float64:
		return &literalExpr{Val: val, Line: line}, nil
	case string:
		expr, err := parseARMExprString(val, line, filePath)
		if err != nil {
			return nil, &exprError{text: val, err: err}
		}
		return expr, nil
	case []any:
		elems := make([]exprNode, 0, len(val))
		for _, item := range val {
			expr, err := armValueToExpr(item, line, filePath, depth+1)
			if err != nil {
				return nil, err
			}
			elems = append(elems, expr)
		}
		return &arrayExpr{Elems: elems, Line: line}, nil
	case map[string]any:
		return armObjectToExpr(val, line, filePath, depth)
	default:
		return &unknownExpr{Line: line}, nil
	}
}

func armNumberToExpr(num json.Number, line int, filePath string) (exprNode, error) {
	if i, err := num.Int64(); err == nil {
		return &literalExpr{Val: i, Line: line}, nil
	}
	f, err := num.Float64()
	if err != nil {
		return nil, fmt.Errorf("%s:%d: invalid number: %w", filePath, line, err)
	}
	return &literalExpr{Val: f, Line: line}, nil
}

func armObjectToExpr(obj map[string]any, line int, filePath string, depth int) (exprNode, error) {
	entries := make([]objectEntry, 0, len(obj))
	for _, k := range sortedMapKeys(obj) {
		loops, ok, err := armCopyEntries(k, obj[k], line, filePath, depth+1)
		if err != nil {
			return nil, err
		}
		if ok {
			entries = append(entries, loops...)
			continue
		}
		expr, err := armValueToExpr(obj[k], line, filePath, depth+1)
		if err != nil {
			return nil, err
		}
		entries = append(entries, objectEntry{Key: k, Value: expr})
	}
	return &objectExpr{Entries: entries, Line: line}, nil
}

// armCopyEntries converts a property or variable copy block, a "copy" list of
// {name, count, input}, into one entry per loop. It reports false for any other
// value.
func armCopyEntries(key string, v any, line int, filePath string, depth int) ([]objectEntry, bool, error) {
	blocks, ok := v.([]any)
	if key != "copy" || !ok {
		return nil, false, nil
	}
	entries := make([]objectEntry, 0, len(blocks))
	for _, item := range blocks {
		block, _ := item.(map[string]any)
		name, _ := block[keyName].(string)
		if name == "" || block["count"] == nil {
			return nil, false, nil
		}
		count, err := armValueToExpr(block["count"], line, filePath, depth)
		if err != nil {
			return nil, false, err
		}
		input, err := armValueToExpr(block["input"], line, filePath, depth)
		if err != nil {
			return nil, false, err
		}
		entries = append(entries, objectEntry{
			Key:   name,
			Value: &copyExpr{Name: name, Count: count, Input: input, Line: line},
		})
	}
	return entries, true, nil
}

func sortedMapKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
