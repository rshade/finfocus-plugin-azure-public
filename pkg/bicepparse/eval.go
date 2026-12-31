package bicepparse

import (
	"context"
	"strings"
)

type evalKind int

const (
	evalResolved evalKind = iota
	evalUnknown
	evalOmitted
)

type evalResult struct {
	kind  evalKind
	value any
}

// resolvedResult wraps a concrete value. A null or unknownValue taken out of a
// list or object keeps its omitted or unresolved state.
func resolvedResult(v any) evalResult {
	switch v.(type) {
	case nil:
		return omittedResult()
	case unknownValue:
		return unknownResult()
	default:
		return evalResult{kind: evalResolved, value: v}
	}
}

func unknownResult() evalResult {
	return evalResult{kind: evalUnknown}
}

func omittedResult() evalResult {
	return evalResult{kind: evalOmitted}
}

type condState int

const (
	condUnknown condState = iota
	condFalse
	condTrue
)

type evalBudget struct {
	ctx   context.Context
	steps int
	bytes int
	err   error
}

func newEvalBudget(ctx context.Context) *evalBudget {
	return &evalBudget{ctx: ctx}
}

// fail stops evaluation with err unless it already stopped.
func (b *evalBudget) fail(err error) {
	if b.err == nil {
		b.err = err
	}
}

func (b *evalBudget) step() bool {
	if b.err != nil {
		return false
	}
	if err := b.ctx.Err(); err != nil {
		b.err = err
		return false
	}
	b.steps++
	if b.steps > MaxEvalSteps {
		b.err = errLimit("evaluation step budget %d exceeded", MaxEvalSteps)
		return false
	}
	return true
}

func (b *evalBudget) chargeBytes(n int) bool {
	if b.err != nil {
		return false
	}
	b.bytes += n
	if b.bytes > MaxEvalBytes {
		b.err = errLimit("evaluation byte budget %d exceeded", MaxEvalBytes)
		return false
	}
	return true
}

type evalEnv struct {
	doc            *templateDocument
	budget         *evalBudget
	scopeLocation  string
	paramOverrides map[string]any
	locals         map[string]evalResult
	paramCache     map[string]evalResult
	varCache       map[string]evalResult
	paramBusy      map[string]bool
	varBusy        map[string]bool
	resourceSyms   map[string]*resourceDecl
	resourceTypes  map[string][]*resourceDecl // Lower-case type; built by resourcesOfType.
	copyIndex      map[string]int64           // Lower-case ARM copy loop name to index; "" is the resource loop.
}

func newEvalEnv(
	doc *templateDocument,
	budget *evalBudget,
	scopeLocation string,
	paramOverrides map[string]any,
) *evalEnv {
	syms := make(map[string]*resourceDecl, len(doc.Resources))
	for _, r := range doc.Resources {
		if r.Symbol != "" {
			syms[r.Symbol] = r
		}
	}
	return &evalEnv{
		doc:            doc,
		budget:         budget,
		scopeLocation:  scopeLocation,
		paramOverrides: paramOverrides,
		locals:         make(map[string]evalResult),
		paramCache:     make(map[string]evalResult),
		varCache:       make(map[string]evalResult),
		paramBusy:      make(map[string]bool),
		varBusy:        make(map[string]bool),
		resourceSyms:   syms,
		copyIndex:      make(map[string]int64),
	}
}

// bindNestedSymbols makes nested resource symbols visible, as they are inside
// their parent's body, and returns a function that hides them again.
func (e *evalEnv) bindNestedSymbols(children []*resourceDecl) func() {
	e.budget.chargeBytes(len(children))
	undo := make([]func(), 0, len(children))
	for _, child := range children {
		undo = append(undo, bindScoped(e.resourceSyms, child.Symbol, child))
	}
	return func() {
		for i := len(undo) - 1; i >= 0; i-- {
			undo[i]()
		}
	}
}

// enterEnclosing binds the symbols that r's own body can see: its siblings and
// those of every resource it is nested in.
func (e *evalEnv) enterEnclosing(r *resourceDecl) func() {
	if r.Enclosing == nil {
		return func() {}
	}
	undoOuter := e.enterEnclosing(r.Enclosing)
	undoInner := e.bindNestedSymbols(r.Enclosing.Children)
	return func() {
		undoInner()
		undoOuter()
	}
}

func bindScoped[V any](m map[string]V, k string, v V) func() {
	prev, had := m[k]
	m[k] = v
	return func() {
		if had {
			m[k] = prev
		} else {
			delete(m, k)
		}
	}
}

// bindLoopVars sets a for-expression's item and index variables and returns a
// function that restores the previous bindings.
func (e *evalEnv) bindLoopVars(loop *loopSpec, item, index evalResult) func() {
	undoItem := bindScoped(e.locals, loop.ItemVar, item)
	if loop.IndexVar == "" {
		return undoItem
	}
	undoIndex := bindScoped(e.locals, loop.IndexVar, index)
	return func() {
		undoIndex()
		undoItem()
	}
}

const (
	keyProperties = "properties"
	keyName       = "name"

	keywordResource = "resource"
	literalTrue     = "true"
	literalFalse    = "false"
)

func (e *evalEnv) evalCondition(node exprNode, depth int) condState {
	if node == nil {
		return condTrue
	}
	res := e.eval(node, depth)
	if res.kind != evalResolved {
		return condUnknown
	}
	if b, ok := res.value.(bool); ok {
		if b {
			return condTrue
		}
		return condFalse
	}
	return condUnknown
}

func (e *evalEnv) eval(node exprNode, depth int) evalResult {
	if node == nil || depth > MaxNestingDepth || !e.budget.step() {
		return unknownResult()
	}
	switch n := node.(type) {
	case *literalExpr:
		return resolvedResult(n.Val)
	case *unknownExpr:
		return unknownResult()
	case *identExpr:
		return e.evalIdent(n.Name, depth)
	case *interpExpr:
		return e.evalInterp(n, depth)
	case *arrayExpr:
		return e.evalArray(n, depth)
	case *objectExpr:
		return e.evalObject(n, depth)
	case *memberExpr:
		return e.evalMember(n, depth)
	case *indexExpr:
		return e.evalIndex(n, depth)
	case *callExpr:
		return e.evalCall(n, depth)
	case *unaryExpr:
		return e.evalUnary(n, depth)
	case *binaryExpr:
		return e.evalBinary(n, depth)
	case *ternaryExpr:
		return e.evalTernary(n, depth)
	case *forExpr:
		return e.evalForExpr(n, depth)
	case *copyExpr:
		return e.evalCopyExpr(n, depth)
	default:
		return unknownResult()
	}
}

func (e *evalEnv) evalIdent(name string, depth int) evalResult {
	if val, ok := e.locals[name]; ok {
		return val
	}
	if _, ok := e.doc.Params[name]; ok {
		return e.evalParam(name, depth)
	}
	if _, ok := e.doc.Vars[name]; ok {
		return e.evalVar(name, depth)
	}
	return unknownResult()
}

func (e *evalEnv) evalParam(name string, depth int) evalResult {
	decl, exists := e.doc.Params[name]
	if !exists {
		return unknownResult()
	}
	if decl.Secure {
		return unknownResult()
	}
	if ov, ok := e.paramOverrides[name]; ok {
		return resolvedResult(ov)
	}
	if cached, ok := e.paramCache[name]; ok {
		return cached
	}
	if decl.Default == nil && decl.nullable() {
		return omittedResult()
	}
	if e.paramBusy[name] || decl.Default == nil {
		return unknownResult()
	}
	e.paramBusy[name] = true
	res := e.eval(decl.Default, depth+1)
	delete(e.paramBusy, name)
	e.paramCache[name] = res
	return res
}

func (e *evalEnv) evalVar(name string, depth int) evalResult {
	expr, exists := e.doc.Vars[name]
	if !exists {
		return unknownResult()
	}
	if cached, ok := e.varCache[name]; ok {
		return cached
	}
	if e.varBusy[name] {
		return unknownResult()
	}
	e.varBusy[name] = true
	res := e.eval(expr, depth+1)
	delete(e.varBusy, name)
	e.varCache[name] = res
	return res
}

// evalResourceMember reads a declared property of the resource instance that a
// reference names.
func (e *evalEnv) evalResourceMember(r *resourceDecl, index exprNode, prop string, depth int) evalResult {
	if !e.budget.step() {
		return unknownResult()
	}
	undo, ok := e.bindInstance(r, index, depth)
	if !ok {
		return unknownResult()
	}
	defer undo()
	return e.evalResourceProperty(r, prop, depth)
}

// isSafeChain reports whether an access chain holds a safe dereference. When
// one finds null, Bicep skips the rest of the chain.
func isSafeChain(node exprNode) bool {
	switch n := node.(type) {
	case *memberExpr:
		return n.Safe || isSafeChain(n.Target)
	case *indexExpr:
		return n.Safe || isSafeChain(n.Target)
	default:
		return false
	}
}

// evalResourceProperty reads a declared property of another resource. Its
// runtime properties are unresolved.
func (e *evalEnv) evalResourceProperty(r *resourceDecl, prop string, depth int) evalResult {
	rawType, _ := splitTypeAndVersion(r.Type)
	if strings.EqualFold(prop, "type") {
		return resolvedResult(rawType)
	}
	if strings.EqualFold(prop, keyProperties) {
		return unknownResult()
	}
	if strings.EqualFold(prop, "id") {
		name := e.evalResourceProperty(r, keyName, depth+1)
		if s, ok := name.value.(string); ok {
			return resolvedResult(placeholderResourceID(rawType, s))
		}
		return unknownResult()
	}
	if value, ok := bodyProperty(r.Body, prop); ok {
		defer e.enterEnclosing(r)()
		return e.eval(value, depth+1)
	}
	return unknownResult()
}

// bodyProperty returns a property's expression from a declaration body. A later
// spread or computed key could replace it, or set a property the body does not
// name, so the result is then an unknown expression.
func bodyProperty(body exprNode, key string) (exprNode, bool) {
	obj, ok := body.(*objectExpr)
	if !ok {
		return nil, false
	}
	var value exprNode
	for _, entry := range obj.Entries {
		if entry.KeyExpr != nil || entry.Spread {
			value = &unknownExpr{Line: obj.Line}
		} else if strings.EqualFold(entry.Key, key) {
			value = entry.Value
		}
	}
	return value, value != nil
}

func (e *evalEnv) evalInterp(n *interpExpr, depth int) evalResult {
	var sb strings.Builder
	for _, part := range n.Parts {
		res := e.eval(part, depth+1)
		s, ok := formatScalar(res.value)
		if res.kind != evalResolved || !ok || !e.budget.chargeBytes(len(s)) {
			return unknownResult()
		}
		sb.WriteString(s)
	}
	return resolvedResult(sb.String())
}

func (e *evalEnv) evalArray(n *arrayExpr, depth int) evalResult {
	if !e.budget.chargeBytes(len(n.Elems) * valueSlotBytes) {
		return unknownResult()
	}
	out := make([]any, 0, len(n.Elems))
	for _, elem := range n.Elems {
		spread, isSpread := elem.(*spreadExpr)
		if !isSpread {
			out = append(out, e.eval(elem, depth+1).embed())
			continue
		}
		items, ok := e.eval(spread.Value, depth+1).value.([]any)
		if !ok || !e.budget.chargeBytes(len(items)*valueSlotBytes) {
			return unknownResult()
		}
		out = append(out, items...)
	}
	return resolvedResult(out)
}

func (e *evalEnv) evalObject(n *objectExpr, depth int) evalResult {
	out, complete := e.evalEntries(n.Entries, depth)
	if !complete {
		return unknownResult()
	}
	return resolvedResult(out)
}

// evalEntries evaluates object entries. It reports false when a computed key or
// a spread is unresolved, since the object may then hold other properties. It
// can also replace any entry before it, so those become unresolved too.
func (e *evalEnv) evalEntries(entries []objectEntry, depth int) (map[string]any, bool) {
	if !e.budget.chargeBytes(len(entries) * valueSlotBytes) {
		return nil, false
	}
	out := newFoldedObject(e.budget, len(entries))
	complete := true
	for _, entry := range entries {
		res := e.eval(entry.Value, depth+1)
		if entry.Spread {
			merged, ok := res.value.(map[string]any)
			if !ok {
				complete = false
				out.mask()
				continue
			}
			if !e.budget.chargeBytes(len(merged) * valueSlotBytes) {
				return out.values, false
			}
			if !out.setAll(merged) {
				return out.values, false
			}
			continue
		}
		key := entry.Key
		if entry.KeyExpr != nil {
			computed, ok := e.eval(entry.KeyExpr, depth+1).value.(string)
			if !ok {
				complete = false
				out.mask()
				continue
			}
			key = computed
		}
		if !out.set(key, res.embed()) {
			return out.values, false
		}
	}
	return out.values, complete
}

func (e *evalEnv) evalMember(n *memberExpr, depth int) evalResult {
	if r, index := e.referencedResource(n.Target); r != nil {
		return e.evalResourceMember(r, index, n.Property, depth)
	}
	target := e.eval(n.Target, depth+1)
	if target.kind == evalOmitted && isSafeChain(n.Target) {
		return omittedResult()
	}
	return e.lookupMember(target, n.Property, n.Safe)
}

// lookupMember reads a key from an evaluated object. Safe access turns a null
// target or a missing key into null, but never an unresolved target.
func (e *evalEnv) lookupMember(target evalResult, key string, safe bool) evalResult {
	if target.kind == evalUnknown {
		return unknownResult()
	}
	if m, ok := target.value.(map[string]any); ok {
		if v, exists := lookupKey(e.budget, m, key); exists {
			return resolvedResult(v)
		}
	}
	if safe {
		return omittedResult()
	}
	return unknownResult()
}

func (e *evalEnv) evalIndex(n *indexExpr, depth int) evalResult {
	target := e.eval(n.Target, depth+1)
	if target.kind == evalOmitted && isSafeChain(n.Target) {
		return omittedResult()
	}
	idx := e.eval(n.Index, depth+1)
	if target.kind == evalUnknown || idx.kind != evalResolved {
		return unknownResult()
	}
	if key, ok := idx.value.(string); ok {
		return e.lookupMember(target, key, n.Safe)
	}
	items, _ := target.value.([]any)
	i, ok := toInt64(idx.value)
	if n.FromEnd {
		i = int64(len(items)) - i
	}
	if ok && i >= 0 && i < int64(len(items)) {
		return resolvedResult(items[i])
	}
	if n.Safe {
		return omittedResult()
	}
	return unknownResult()
}

func (e *evalEnv) evalUnary(n *unaryExpr, depth int) evalResult {
	res := e.eval(n.Operand, depth+1)
	if res.kind != evalResolved {
		return unknownResult()
	}
	switch n.Op {
	case "!":
		return negate(res)
	case "-":
		if i, ok := res.value.(int64); ok {
			return resolvedResult(-i)
		}
		if f, ok := res.value.(float64); ok {
			return resolvedResult(-f)
		}
		return unknownResult()
	default:
		return unknownResult()
	}
}

func (e *evalEnv) evalBinary(n *binaryExpr, depth int) evalResult {
	if n.Op == "??" {
		left := e.eval(n.Left, depth+1)
		if left.kind == evalResolved {
			return left
		}
		if left.kind == evalOmitted {
			return e.eval(n.Right, depth+1)
		}
		return unknownResult()
	}
	if n.Op == "&&" || n.Op == "||" {
		return e.evalLogical(n, depth)
	}
	left := e.eval(n.Left, depth+1)
	right := e.eval(n.Right, depth+1)
	switch n.Op {
	case "==":
		return e.compareValues(left.embed(), right.embed(), false)
	case "!=":
		return negate(e.compareValues(left.embed(), right.embed(), false))
	case "=~":
		return e.compareValues(left.embed(), right.embed(), true)
	case "!~":
		return negate(e.compareValues(left.embed(), right.embed(), true))
	case "<", "<=", ">", ">=":
		return evalCompare(n.Op, left.value, right.value)
	default:
		return evalArithmetic(n.Op, left.value, right.value)
	}
}

func negate(res evalResult) evalResult {
	if b, ok := res.value.(bool); ok {
		return resolvedResult(!b)
	}
	return unknownResult()
}

func (e *evalEnv) evalLogical(n *binaryExpr, depth int) evalResult {
	left := e.eval(n.Left, depth+1)
	if left.kind == evalResolved {
		lb, ok := left.value.(bool)
		if !ok {
			return unknownResult()
		}
		if n.Op == "&&" && !lb {
			return resolvedResult(false)
		}
		if n.Op == "||" && lb {
			return resolvedResult(true)
		}
	}
	right := e.eval(n.Right, depth+1)
	if right.kind == evalResolved {
		rb, ok := right.value.(bool)
		if !ok {
			return unknownResult()
		}
		if left.kind == evalResolved {
			return resolvedResult(rb)
		}
		if n.Op == "&&" && !rb {
			return resolvedResult(false)
		}
		if n.Op == "||" && rb {
			return resolvedResult(true)
		}
	}
	return unknownResult()
}

func evalArithmetic(op string, lv, rv any) evalResult {
	li, lok := toInt64(lv)
	ri, rok := toInt64(rv)
	if !lok || !rok {
		return unknownResult()
	}
	switch op {
	case "+":
		return resolvedResult(li + ri)
	case "-":
		return resolvedResult(li - ri)
	case "*":
		return resolvedResult(li * ri)
	case "/":
		if ri == 0 {
			return unknownResult()
		}
		return resolvedResult(li / ri)
	case "%":
		if ri == 0 {
			return unknownResult()
		}
		return resolvedResult(li % ri)
	default:
		return unknownResult()
	}
}

func evalCompare(op string, lv, rv any) evalResult {
	li, lok := toInt64(lv)
	ri, rok := toInt64(rv)
	if !lok || !rok {
		return unknownResult()
	}
	switch op {
	case "<":
		return resolvedResult(li < ri)
	case "<=":
		return resolvedResult(li <= ri)
	case ">":
		return resolvedResult(li > ri)
	case ">=":
		return resolvedResult(li >= ri)
	default:
		return unknownResult()
	}
}

func (e *evalEnv) evalTernary(n *ternaryExpr, depth int) evalResult {
	switch e.evalCondition(n.Cond, depth+1) {
	case condTrue:
		return e.eval(n.TrueExpr, depth+1)
	case condFalse:
		return e.eval(n.FalseExpr, depth+1)
	case condUnknown:
		return unknownResult()
	default:
		return unknownResult()
	}
}

func (e *evalEnv) evalForExpr(n *forExpr, depth int) evalResult {
	items, ok := e.eval(n.Loop.Source, depth+1).value.([]any)
	if !ok {
		return unknownResult()
	}
	if err := checkLoopCount(int64(len(items))); err != nil {
		e.budget.fail(err)
		return unknownResult()
	}
	if !e.budget.chargeBytes(len(items) * valueSlotBytes) {
		return unknownResult()
	}
	out := make([]any, 0, len(items))
	for i, item := range items {
		undo := e.bindLoopVars(n.Loop, resolvedResult(item), resolvedResult(int64(i)))
		cond := e.evalCondition(n.Filter, depth+1)
		res := e.eval(n.Body, depth+1)
		undo()
		switch cond {
		case condTrue:
			out = append(out, res.embed())
		case condUnknown:
			return unknownResult()
		case condFalse:
		}
	}
	return resolvedResult(out)
}

func (e *evalEnv) evalCopyExpr(n *copyExpr, depth int) evalResult {
	count, ok := toInt64(e.eval(n.Count, depth+1).value)
	if !ok {
		return unknownResult()
	}
	if err := checkLoopCount(count); err != nil {
		e.budget.fail(err)
		return unknownResult()
	}
	if !e.budget.chargeBytes(int(count) * valueSlotBytes) {
		return unknownResult()
	}
	out := make([]any, 0, count)
	for i := range count {
		undo := bindScoped(e.copyIndex, strings.ToLower(n.Name), i)
		out = append(out, e.eval(n.Input, depth+1).embed())
		undo()
	}
	return resolvedResult(out)
}

func checkLoopCount(count int64) error {
	if count < 0 {
		return errInvalid("loop count %d is negative", count)
	}
	if count > MaxLoopIterations {
		return errInvalid("loop count %d exceeds maximum %d", count, MaxLoopIterations)
	}
	return nil
}
