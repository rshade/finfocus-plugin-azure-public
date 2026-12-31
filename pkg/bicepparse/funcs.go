package bicepparse

import (
	"strconv"
	"strings"
	"unicode/utf8"
)

const (
	fnNameFirst    = "first"
	fnNameLast     = "last"
	fnNameTake     = "take"
	fnNameSkip     = "skip"
	fnNameMin      = "min"
	fnNameMax      = "max"
	fnNameContains = "contains"

	fnNameUnion        = "union"
	fnNameIntersection = "intersection"

	fnTwoArgCount   = 2
	fnThreeArgCount = 3

	placeholderSubscription = "00000000-0000-0000-0000-000000000000"
)

func (e *evalEnv) evalCall(n *callExpr, depth int) evalResult {
	name := strings.ToLower(n.Name)
	if res, ok := e.evalCoreCall(name, n.Args, depth); ok {
		return res
	}
	if res, ok := e.evalStringCall(name, n.Args, depth); ok {
		return res
	}
	return e.evalCollectionCall(name, n.Args, depth)
}

func (e *evalEnv) evalCoreCall(name string, args []exprNode, depth int) (evalResult, bool) {
	switch name {
	case "parameters":
		return e.fnParameters(args, depth), true
	case "variables":
		return e.fnVariables(args, depth), true
	case "resourcegroup", "deployment":
		return e.fnScope(), true
	case "if":
		return e.fnIf(args, depth), true
	case "and":
		return e.fnAnd(args, depth), true
	case "or":
		return e.fnOr(args, depth), true
	case "not":
		return e.fnNot(args, depth), true
	case "equals":
		return e.fnEquals(args, depth), true
	case "coalesce":
		return e.fnCoalesce(args, depth), true
	case "empty":
		return e.fnEmpty(args, depth), true
	case "length":
		return e.fnLength(args, depth), true
	case "resourceid":
		return e.fnResourceID(args, depth), true
	case "copyindex":
		return e.fnCopyIndex(args, depth), true
	default:
		return unknownResult(), false
	}
}

func (e *evalEnv) evalStringCall(name string, args []exprNode, depth int) (evalResult, bool) {
	switch name {
	case "concat":
		return e.fnConcat(args, depth), true
	case "format":
		return e.fnFormat(args, depth), true
	case "tolower", "toupper", "trim":
		return e.fnSingleString(name, args, depth), true
	case "split":
		return e.fnSplit(args, depth), true
	case "join":
		return e.fnJoin(args, depth), true
	case "replace":
		return e.fnReplace(args, depth), true
	case "substring":
		return e.fnSubstring(args, depth), true
	case "startswith", "endswith", fnNameContains:
		return e.fnStringPred(name, args, depth), true
	case "string":
		return e.fnString(args, depth), true
	case "int":
		return e.fnInt(args, depth), true
	case "bool":
		return e.fnBool(args, depth), true
	case "json":
		return e.fnJSON(args, depth), true
	default:
		return unknownResult(), false
	}
}

func (e *evalEnv) evalCollectionCall(name string, args []exprNode, depth int) evalResult {
	switch name {
	case "range":
		return e.fnRange(args, depth)
	case fnNameFirst, fnNameLast:
		return e.fnFirstLast(name, args, depth)
	case fnNameTake, fnNameSkip:
		return e.fnTakeSkip(name, args, depth)
	case fnNameMin, fnNameMax:
		return e.fnMinMax(name, args, depth)
	case fnNameUnion, fnNameIntersection:
		return e.fnUnionIntersection(name, args, depth)
	case "items":
		return e.fnItems(args, depth)
	default:
		// reference, listKeys, list*, environment, tenant, providers, etc. are runtime-only.
		return unknownResult()
	}
}

// evalArgs evaluates call arguments. It charges for string arguments because
// most functions scan them.
func (e *evalEnv) evalArgs(args []exprNode, depth int) ([]any, bool) {
	vals := make([]any, 0, len(args))
	for _, arg := range args {
		res := e.eval(arg, depth+1)
		if res.kind != evalResolved {
			return nil, false
		}
		if s, ok := res.value.(string); ok && !e.budget.chargeBytes(len(s)) {
			return nil, false
		}
		vals = append(vals, res.value)
	}
	return vals, true
}

func (e *evalEnv) fnParameters(args []exprNode, depth int) evalResult {
	if len(args) != 1 {
		return unknownResult()
	}
	res := e.eval(args[0], depth+1)
	if res.kind != evalResolved {
		return unknownResult()
	}
	name, ok := res.value.(string)
	if !ok {
		return unknownResult()
	}
	declared, _ := findKey(e.budget, e.doc.Params, name)
	return e.evalParam(declared, depth+1)
}

func (e *evalEnv) fnVariables(args []exprNode, depth int) evalResult {
	if len(args) != 1 {
		return unknownResult()
	}
	res := e.eval(args[0], depth+1)
	if res.kind != evalResolved {
		return unknownResult()
	}
	name, ok := res.value.(string)
	if !ok {
		return unknownResult()
	}
	declared, _ := findKey(e.budget, e.doc.Vars, name)
	return e.evalVar(declared, depth+1)
}

// fnScope evaluates resourceGroup() and deployment(). The request supplies only
// their location, so their names and IDs are unresolved.
func (e *evalEnv) fnScope() evalResult {
	if e.scopeLocation == "" {
		return unknownResult()
	}
	scope := map[string]any{optionLocationKey: e.scopeLocation}
	for _, key := range []string{"id", keyName, "type", "tags", "managedBy", "properties"} {
		scope[key] = unknownValue{}
	}
	return resolvedResult(scope)
}

func (e *evalEnv) fnIf(args []exprNode, depth int) evalResult {
	if len(args) != fnThreeArgCount {
		return unknownResult()
	}
	switch e.evalCondition(args[0], depth+1) {
	case condTrue:
		return e.eval(args[1], depth+1)
	case condFalse:
		return e.eval(args[2], depth+1)
	case condUnknown:
		return unknownResult()
	default:
		return unknownResult()
	}
}

func (e *evalEnv) fnAnd(args []exprNode, depth int) evalResult {
	if len(args) == 0 {
		return unknownResult()
	}
	unknown := false
	for _, arg := range args {
		switch e.evalCondition(arg, depth+1) {
		case condFalse:
			return resolvedResult(false)
		case condUnknown:
			unknown = true
		case condTrue:
		}
	}
	if unknown {
		return unknownResult()
	}
	return resolvedResult(true)
}

func (e *evalEnv) fnOr(args []exprNode, depth int) evalResult {
	if len(args) == 0 {
		return unknownResult()
	}
	unknown := false
	for _, arg := range args {
		switch e.evalCondition(arg, depth+1) {
		case condTrue:
			return resolvedResult(true)
		case condUnknown:
			unknown = true
		case condFalse:
		}
	}
	if unknown {
		return unknownResult()
	}
	return resolvedResult(false)
}

func (e *evalEnv) fnNot(args []exprNode, depth int) evalResult {
	if len(args) != 1 {
		return unknownResult()
	}
	return negate(e.eval(args[0], depth+1))
}

func (e *evalEnv) fnEquals(args []exprNode, depth int) evalResult {
	if len(args) != fnTwoArgCount {
		return unknownResult()
	}
	return e.compareValues(e.eval(args[0], depth+1).embed(), e.eval(args[1], depth+1).embed(), false)
}

func (e *evalEnv) fnConcat(args []exprNode, depth int) evalResult {
	vals, ok := e.evalArgs(args, depth)
	if !ok || len(vals) == 0 {
		return unknownResult()
	}
	if _, isArr := vals[0].([]any); isArr {
		return e.concatLists(vals)
	}
	var sb strings.Builder
	for _, v := range vals {
		s, isScalar := formatScalar(v)
		if !isScalar || !e.budget.chargeBytes(len(s)) {
			return unknownResult()
		}
		sb.WriteString(s)
	}
	return resolvedResult(sb.String())
}

func (e *evalEnv) concatLists(vals []any) evalResult {
	out := []any{}
	for _, v := range vals {
		items, ok := v.([]any)
		if !ok || !e.budget.chargeBytes(len(items)*valueSlotBytes) {
			return unknownResult()
		}
		out = append(out, items...)
	}
	return resolvedResult(out)
}

func (e *evalEnv) fnFormat(args []exprNode, depth int) evalResult {
	vals, ok := e.evalArgs(args, depth)
	if !ok || len(vals) == 0 {
		return unknownResult()
	}
	tmpl, ok := vals[0].(string)
	if !ok {
		return unknownResult()
	}
	parts, ok := formatScalars(vals[1:])
	if !ok {
		return unknownResult()
	}
	return e.formatTemplate(tmpl, parts)
}

// formatTemplate fills {N} placeholders in one pass, so text that looks like a
// placeholder inside an argument stays as is. Alignment and format specifiers
// such as {0:N2} are unresolved.
func (e *evalEnv) formatTemplate(tmpl string, parts []string) evalResult {
	var sb strings.Builder
	for i := 0; i < len(tmpl); i++ {
		piece := tmpl[i : i+1]
		switch {
		case strings.HasPrefix(tmpl[i:], "{{"), strings.HasPrefix(tmpl[i:], "}}"):
			i++
		case piece == "{":
			end := strings.IndexByte(tmpl[i:], '}')
			if end < 0 {
				return unknownResult()
			}
			n, err := strconv.Atoi(tmpl[i+1 : i+end])
			if err != nil || n < 0 || n >= len(parts) {
				return unknownResult()
			}
			piece = parts[n]
			i += end
		}
		if !e.budget.chargeBytes(len(piece)) {
			return unknownResult()
		}
		sb.WriteString(piece)
	}
	return resolvedResult(sb.String())
}

func (e *evalEnv) fnSingleString(name string, args []exprNode, depth int) evalResult {
	vals, ok := e.evalArgs(args, depth)
	if !ok || len(vals) != 1 {
		return unknownResult()
	}
	s, ok := vals[0].(string)
	if !ok || !e.budget.chargeBytes(len(s)) {
		return unknownResult()
	}
	switch name {
	case "tolower":
		return resolvedResult(strings.ToLower(s))
	case "toupper":
		return resolvedResult(strings.ToUpper(s))
	default:
		return resolvedResult(strings.TrimSpace(s))
	}
}

func (e *evalEnv) fnSplit(args []exprNode, depth int) evalResult {
	vals, ok := e.evalArgs(args, depth)
	if !ok || len(vals) != fnTwoArgCount {
		return unknownResult()
	}
	s, ok1 := vals[0].(string)
	sep, ok2 := vals[1].(string)
	if !ok1 || !ok2 {
		return unknownResult()
	}
	if !e.budget.chargeBytes((strings.Count(s, sep) + 1) * valueSlotBytes) {
		return unknownResult()
	}
	parts := strings.Split(s, sep)
	out := make([]any, len(parts))
	for i, p := range parts {
		out[i] = p
	}
	return resolvedResult(out)
}

func (e *evalEnv) fnJoin(args []exprNode, depth int) evalResult {
	vals, ok := e.evalArgs(args, depth)
	if !ok || len(vals) != fnTwoArgCount {
		return unknownResult()
	}
	arr, ok1 := vals[0].([]any)
	sep, ok2 := vals[1].(string)
	if !ok1 || !ok2 {
		return unknownResult()
	}
	parts, ok := formatScalars(arr)
	if !ok {
		return unknownResult()
	}
	size := len(parts) * len(sep)
	for _, part := range parts {
		size += len(part)
	}
	if !e.budget.chargeBytes(size) {
		return unknownResult()
	}
	return resolvedResult(strings.Join(parts, sep))
}

func (e *evalEnv) fnReplace(args []exprNode, depth int) evalResult {
	vals, ok := e.evalArgs(args, depth)
	if !ok || len(vals) != fnThreeArgCount {
		return unknownResult()
	}
	s, ok1 := vals[0].(string)
	oldStr, ok2 := vals[1].(string)
	newStr, ok3 := vals[2].(string)
	if !ok1 || !ok2 || !ok3 {
		return unknownResult()
	}
	if !e.budget.chargeBytes(len(s) + strings.Count(s, oldStr)*len(newStr)) {
		return unknownResult()
	}
	return resolvedResult(strings.ReplaceAll(s, oldStr, newStr))
}

func (e *evalEnv) fnSubstring(args []exprNode, depth int) evalResult {
	vals, ok := e.evalArgs(args, depth)
	if !ok || len(vals) < fnTwoArgCount || len(vals) > fnThreeArgCount {
		return unknownResult()
	}
	runes, ok := e.toRunes(vals[0])
	start, isInt := toInt64(vals[1])
	if !ok || !isInt || start < 0 || start > int64(len(runes)) {
		return unknownResult()
	}
	rest := runes[start:]
	if len(vals) == fnTwoArgCount {
		return resolvedResult(string(rest))
	}
	n, isInt := toInt64(vals[2])
	if !isInt || n < 0 || n > int64(len(rest)) {
		return unknownResult()
	}
	return resolvedResult(string(rest[:n]))
}

func (e *evalEnv) toRunes(v any) ([]rune, bool) {
	s, ok := v.(string)
	if !ok || !e.budget.chargeBytes(len(s)*utf8.UTFMax) {
		return nil, false
	}
	return []rune(s), true
}

func (e *evalEnv) fnStringPred(name string, args []exprNode, depth int) evalResult {
	vals, ok := e.evalArgs(args, depth)
	if !ok || len(vals) != fnTwoArgCount {
		return unknownResult()
	}
	if name == fnNameContains {
		switch container := vals[0].(type) {
		case []any:
			return e.listContains(container, vals[1])
		case map[string]any:
			key, isStr := vals[1].(string)
			if !isStr {
				return unknownResult()
			}
			_, exists := lookupKey(e.budget, container, key)
			return resolvedResult(exists)
		}
	}
	a, ok1 := vals[0].(string)
	b, ok2 := vals[1].(string)
	if !ok1 || !ok2 || !e.budget.chargeBytes(len(a)+len(b)) {
		return unknownResult()
	}
	switch name {
	case "startswith":
		return resolvedResult(strings.HasPrefix(strings.ToLower(a), strings.ToLower(b)))
	case "endswith":
		return resolvedResult(strings.HasSuffix(strings.ToLower(a), strings.ToLower(b)))
	default:
		return resolvedResult(strings.Contains(a, b))
	}
}

func (e *evalEnv) fnEmpty(args []exprNode, depth int) evalResult {
	if len(args) != 1 {
		return unknownResult()
	}
	res := e.eval(args[0], depth+1)
	if res.kind == evalOmitted {
		return resolvedResult(true)
	}
	if res.kind != evalResolved {
		return unknownResult()
	}
	switch v := res.value.(type) {
	case string:
		return resolvedResult(v == "")
	case []any:
		return resolvedResult(len(v) == 0)
	case map[string]any:
		return resolvedResult(len(v) == 0)
	default:
		return resolvedResult(false)
	}
}

func (e *evalEnv) fnLength(args []exprNode, depth int) evalResult {
	vals, ok := e.evalArgs(args, depth)
	if !ok || len(vals) != 1 {
		return unknownResult()
	}
	switch v := vals[0].(type) {
	case string:
		return resolvedResult(int64(utf8.RuneCountInString(v)))
	case []any:
		return resolvedResult(int64(len(v)))
	case map[string]any:
		return resolvedResult(int64(len(v)))
	default:
		return unknownResult()
	}
}

func (e *evalEnv) fnRange(args []exprNode, depth int) evalResult {
	vals, ok := e.evalArgs(args, depth)
	if !ok || len(vals) != fnTwoArgCount {
		return unknownResult()
	}
	start, ok1 := toInt64(vals[0])
	count, ok2 := toInt64(vals[1])
	if !ok1 || !ok2 {
		return unknownResult()
	}
	if err := checkLoopCount(count); err != nil {
		e.budget.fail(err)
		return unknownResult()
	}
	if !e.budget.chargeBytes(int(count) * valueSlotBytes) {
		return unknownResult()
	}
	out := make([]any, count)
	for i := range count {
		out[i] = start + i
	}
	return resolvedResult(out)
}

func (e *evalEnv) fnCoalesce(args []exprNode, depth int) evalResult {
	for _, arg := range args {
		res := e.eval(arg, depth+1)
		if res.kind == evalResolved {
			return res
		}
		if res.kind == evalUnknown {
			return unknownResult()
		}
	}
	return omittedResult()
}

func (e *evalEnv) fnString(args []exprNode, depth int) evalResult {
	vals, ok := e.evalArgs(args, depth)
	if !ok || len(vals) != 1 {
		return unknownResult()
	}
	s, ok := formatScalar(vals[0])
	if !ok {
		return unknownResult()
	}
	return resolvedResult(s)
}

func (e *evalEnv) fnInt(args []exprNode, depth int) evalResult {
	vals, ok := e.evalArgs(args, depth)
	if !ok || len(vals) != 1 {
		return unknownResult()
	}
	if i, isInt := toInt64(vals[0]); isInt {
		return resolvedResult(i)
	}
	if s, isStr := vals[0].(string); isStr {
		i, err := strconv.ParseInt(strings.TrimSpace(s), decimalBase, floatBitSize)
		if err != nil {
			return unknownResult()
		}
		return resolvedResult(i)
	}
	return unknownResult()
}

func (e *evalEnv) fnBool(args []exprNode, depth int) evalResult {
	vals, ok := e.evalArgs(args, depth)
	if !ok || len(vals) != 1 {
		return unknownResult()
	}
	switch v := vals[0].(type) {
	case bool:
		return resolvedResult(v)
	case string:
		b, err := strconv.ParseBool(strings.TrimSpace(v))
		if err != nil {
			return unknownResult()
		}
		return resolvedResult(b)
	case int64:
		return resolvedResult(v != 0)
	default:
		return unknownResult()
	}
}

func (e *evalEnv) fnJSON(args []exprNode, depth int) evalResult {
	vals, ok := e.evalArgs(args, depth)
	if !ok || len(vals) != 1 {
		return unknownResult()
	}
	s, ok := vals[0].(string)
	if !ok {
		return unknownResult()
	}
	if !e.budget.chargeBytes(len(s) * valueSlotBytes) {
		return unknownResult()
	}
	out, err := decodeJSON([]byte(s))
	if err != nil {
		return unknownResult()
	}
	return resolvedResult(normalizeJSON(out))
}

func (e *evalEnv) fnFirstLast(name string, args []exprNode, depth int) evalResult {
	vals, ok := e.evalArgs(args, depth)
	if !ok || len(vals) != 1 {
		return unknownResult()
	}
	items, ok := vals[0].([]any)
	if !ok {
		runes, isStr := e.toRunes(vals[0])
		if !isStr {
			return unknownResult()
		}
		if len(runes) == 0 {
			return resolvedResult("")
		}
		items = []any{string(runes[0]), string(runes[len(runes)-1])}
	}
	if len(items) == 0 {
		return omittedResult()
	}
	if name == fnNameFirst {
		return resolvedResult(items[0])
	}
	return resolvedResult(items[len(items)-1])
}

func (e *evalEnv) fnTakeSkip(name string, args []exprNode, depth int) evalResult {
	vals, ok := e.evalArgs(args, depth)
	if !ok || len(vals) != fnTwoArgCount {
		return unknownResult()
	}
	n, ok := toInt64(vals[1])
	if !ok {
		return unknownResult()
	}
	if items, isList := vals[0].([]any); isList {
		return resolvedResult(takeOrSkip(items, name, n))
	}
	runes, isStr := e.toRunes(vals[0])
	if !isStr {
		return unknownResult()
	}
	return resolvedResult(string(takeOrSkip(runes, name, n)))
}

func takeOrSkip[T any](items []T, name string, n int64) []T {
	n = max(0, min(n, int64(len(items))))
	if name == fnNameTake {
		return items[:n]
	}
	return items[n:]
}

func (e *evalEnv) fnMinMax(name string, args []exprNode, depth int) evalResult {
	vals, ok := e.evalArgs(args, depth)
	if !ok || len(vals) == 0 {
		return unknownResult()
	}
	if items, isList := vals[0].([]any); isList && len(vals) == 1 {
		vals = items
	}
	if len(vals) == 0 {
		return unknownResult()
	}
	best, ok := toInt64(vals[0])
	if !ok {
		return unknownResult()
	}
	for _, v := range vals[1:] {
		n, isInt := toInt64(v)
		if !isInt {
			return unknownResult()
		}
		if (name == fnNameMin && n < best) || (name == fnNameMax && n > best) {
			best = n
		}
	}
	return resolvedResult(best)
}

func (e *evalEnv) fnCopyIndex(args []exprNode, depth int) evalResult {
	vals, ok := e.evalArgs(args, depth)
	if !ok || len(vals) > fnTwoArgCount {
		return unknownResult()
	}
	loopName := ""
	if len(vals) > 0 {
		if name, isName := vals[0].(string); isName {
			loopName = strings.ToLower(name)
			vals = vals[1:]
		}
	}
	index, ok := e.copyIndex[loopName]
	if !ok || len(vals) > 1 {
		return unknownResult()
	}
	if len(vals) == 1 {
		offset, isInt := toInt64(vals[0])
		if !isInt {
			return unknownResult()
		}
		index += offset
	}
	return resolvedResult(index)
}

func (e *evalEnv) fnItems(args []exprNode, depth int) evalResult {
	if len(args) != 1 {
		return unknownResult()
	}
	obj, ok := e.eval(args[0], depth+1).value.(map[string]any)
	if !ok || !e.budget.chargeBytes(len(obj)*valueSlotBytes) {
		return unknownResult()
	}
	out := make([]any, 0, len(obj))
	for _, k := range sortedMapKeys(obj) {
		out = append(out, map[string]any{"key": k, "value": obj[k]})
	}
	return resolvedResult(out)
}

func (e *evalEnv) fnUnionIntersection(name string, args []exprNode, depth int) evalResult {
	vals, ok := e.evalArgs(args, depth)
	if !ok || len(vals) == 0 {
		return unknownResult()
	}
	acc := vals[0]
	for _, next := range vals[1:] {
		res := e.combine(name, acc, next)
		if res.kind != evalResolved {
			return unknownResult()
		}
		acc = res.value
	}
	return resolvedResult(acc)
}

func (e *evalEnv) combine(name string, left, right any) evalResult {
	switch l := left.(type) {
	case []any:
		if r, ok := right.([]any); ok {
			return e.combineLists(name, l, r)
		}
	case map[string]any:
		r, ok := right.(map[string]any)
		if !ok {
			break
		}
		if name == fnNameUnion {
			return e.mergeObjects(l, r, 0)
		}
		return e.intersectObjects(l, r)
	}
	return unknownResult()
}

func (e *evalEnv) combineLists(name string, left, right []any) evalResult {
	if !e.budget.chargeBytes((len(left) + len(right)) * valueSlotBytes) {
		return unknownResult()
	}
	out := []any{}
	candidates := left
	if name == fnNameUnion {
		candidates = append(append(make([]any, 0, len(left)+len(right)), left...), right...)
	}
	for _, item := range candidates {
		keep := negate(e.listContains(out, item))
		if name == fnNameIntersection && keep.kind == evalResolved && keep.value == true {
			keep = e.listContains(right, item)
		}
		if keep.kind != evalResolved {
			return unknownResult()
		}
		if keep.value == true {
			out = append(out, item)
		}
	}
	return resolvedResult(out)
}

func (e *evalEnv) mergeObjects(left, right map[string]any, depth int) evalResult {
	if depth > MaxNestingDepth || !e.budget.chargeBytes((len(left)+len(right))*valueSlotBytes) {
		return unknownResult()
	}
	out := newFoldedObject(e.budget, len(left)+len(right))
	if !out.setAll(left) {
		return unknownResult()
	}
	for _, k := range sortedMapKeys(right) {
		value := right[k]
		rm, rok := value.(map[string]any)
		lm, lok := out.values[out.casing[strings.ToLower(k)]].(map[string]any)
		if lok && rok {
			value = e.mergeObjects(lm, rm, depth+1).embed()
		}
		if !out.set(k, value) {
			return unknownResult()
		}
	}
	return resolvedResult(out.values)
}

func (e *evalEnv) intersectObjects(left, right map[string]any) evalResult {
	out := make(map[string]any)
	for _, k := range sortedMapKeys(left) {
		rv, exists := right[k]
		if !exists {
			continue
		}
		same := e.compareValues(left[k], rv, false)
		if same.kind != evalResolved {
			return unknownResult()
		}
		if same.value == true {
			out[k] = left[k]
		}
	}
	return resolvedResult(out)
}

func (e *evalEnv) fnResourceID(args []exprNode, depth int) evalResult {
	vals, ok := e.evalArgs(args, depth)
	if !ok || len(vals) < fnTwoArgCount {
		return unknownResult()
	}
	parts, ok := formatScalars(vals)
	if !ok {
		return unknownResult()
	}
	return resolvedResult(placeholderResourceID(parts...))
}

// placeholderResourceID builds an ID under a zero subscription. IDs only link
// resources; no price depends on one.
func placeholderResourceID(parts ...string) string {
	return "/subscriptions/" + placeholderSubscription + "/resourceGroups/rg/providers/" + strings.Join(parts, "/")
}
