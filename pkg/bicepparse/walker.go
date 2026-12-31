package bicepparse

import (
	"context"
	"fmt"
	"strings"
)

// walker expands root templates into resources and warnings.
type walker struct {
	docs          map[string]*templateDocument
	opts          Options
	budget        *evalBudget
	types         map[string]armType
	out           *Result
	sourceIDs     map[string]int
	missingRegion string // First regional resource with no resolvable location.
}

func newWalker(ctx context.Context, docs map[string]*templateDocument, opts Options) *walker {
	return &walker{
		docs:      docs,
		opts:      opts,
		budget:    newEvalBudget(ctx),
		types:     armTypesByLowerName(),
		out:       &Result{},
		sourceIDs: make(map[string]int),
	}
}

// scope is one template expansion: a root, module instance, or nested
// deployment.
type scope struct {
	env    *evalEnv
	prefix string
	depth  int
	stack  map[string]bool // Module paths being expanded, for cycle detection.
}

// source locates a declaration, or one loop instance of it, in the input.
type source struct {
	id   string
	file string
	line int
}

func (w *walker) warnf(code string, src source, format string, args ...any) {
	message := fmt.Sprintf(format, args...)
	if !w.budget.chargeBytes(len(message) + len(src.id)) {
		return
	}
	w.out.Warnings = append(w.out.Warnings, Warning{
		Severity: SeverityWarning,
		Code:     code,
		Message:  message,
		SourceID: src.id,
		File:     src.file,
		Line:     src.line,
	})
}

// claimSourceID makes id unique in the response. ARM names repeat across
// resource types, so later uses get a #2, #3 suffix.
func (w *walker) claimSourceID(id string) string {
	for {
		w.sourceIDs[id]++
		if w.sourceIDs[id] == 1 {
			return id
		}
		id = fmt.Sprintf("%s#%d", id, w.sourceIDs[id])
	}
}

func (w *walker) visitDocument(sc scope) error {
	for _, r := range sc.env.doc.Resources {
		if err := w.visitResource(sc, r, r.Type, sc.prefix, ""); err != nil {
			return err
		}
	}
	for _, m := range sc.env.doc.Modules {
		if err := w.visitModule(sc, m); err != nil {
			return err
		}
	}
	return nil
}

// forEach calls visit once per loop instance, with the loop variables bound. A
// declaration without a loop is visited once. So is one whose loop cannot be
// evaluated, with a warning, because its instance count is then a guess.
func (w *walker) forEach(env *evalEnv, loop *loopSpec, src source, visit func(source) error) error {
	if loop == nil {
		return visit(src)
	}
	count, bind := env.evalLoop(loop, 0)
	if bind == nil {
		w.warnf(WarningLoopUnresolved, src,
			"loop count for %q could not be statically evaluated; one instance included", src.id)
		defer env.bindLoopVars(loop, unknownResult(), unknownResult())()
		return visit(src)
	}
	if err := checkLoopCount(count); err != nil {
		return fmt.Errorf("%s: %w", src.id, err)
	}
	for i := range count {
		if !w.budget.step() || !w.budget.chargeBytes(len(src.id)) {
			return w.budget.err
		}
		instance := src
		instance.id = fmt.Sprintf("%s[%d]", src.id, i)
		undo := bind(i)
		err := visit(instance)
		undo()
		if err != nil {
			return err
		}
	}
	return nil
}

// evalLoop returns the instance count of a loop and a function that binds the
// loop variables for one instance, or a nil function when it is unresolved.
func (e *evalEnv) evalLoop(loop *loopSpec, depth int) (int64, func(int64) func()) {
	if loop.Count != nil {
		count, ok := toInt64(e.eval(loop.Count, depth).value)
		if !ok {
			return 0, nil
		}
		return count, func(i int64) func() {
			undoCurrent := bindScoped(e.copyIndex, "", i)
			undoNamed := bindScoped(e.copyIndex, strings.ToLower(loop.CopyName), i)
			return func() {
				undoNamed()
				undoCurrent()
			}
		}
	}
	items, ok := e.eval(loop.Source, depth).value.([]any)
	if !ok {
		return 0, nil
	}
	return int64(len(items)), func(i int64) func() {
		return e.bindLoopVars(loop, resolvedResult(items[i]), resolvedResult(i))
	}
}

func (w *walker) conditionHolds(env *evalEnv, cond exprNode, src source, kind string) bool {
	switch env.evalCondition(cond, 0) {
	case condFalse:
		w.warnf(WarningResourceSkipped, src, "%s %q skipped because condition evaluated to false", kind, src.id)
		return false
	case condUnknown:
		w.warnf(WarningConditionUnresolved, src,
			"condition for %s %q could not be statically evaluated; %s included", kind, src.id, kind)
		return true
	case condTrue:
		return true
	default:
		return true
	}
}

// visitResource expands a resource declaration. A nested child passes its
// qualified type and its parent's location.
func (w *walker) visitResource(sc scope, r *resourceDecl, qualifiedType, prefix, parentLocation string) error {
	if !w.budget.step() || !w.budget.chargeBytes(len(prefix)+len(r.Symbol)) {
		return w.budget.err
	}
	if r.Existing && len(r.Children) == 0 {
		return nil
	}
	src := source{id: prefix + r.Symbol, file: sc.env.doc.Path, line: r.Line}
	return w.forEach(sc.env, r.Loop, src, func(instance source) error {
		if !w.conditionHolds(sc.env, r.Condition, instance, "resource") {
			w.warnSkippedChildren(r, instance)
			return nil
		}
		return w.visitInstance(sc, r, qualifiedType, instance, parentLocation)
	})
}

func (w *walker) warnSkippedChildren(r *resourceDecl, parent source) {
	for _, child := range r.Children {
		if child.Existing || w.budget.err != nil {
			continue
		}
		src := source{id: parent.id + "/" + child.Symbol, file: parent.file, line: child.Line}
		w.warnf(WarningResourceSkipped, src, "resource %q skipped with its parent", src.id)
		w.warnSkippedChildren(child, src)
	}
}

func (w *walker) visitInstance(
	sc scope, r *resourceDecl, qualifiedType string, src source, parentLocation string,
) error {
	rawType, apiVersion := splitTypeAndVersion(qualifiedType)
	defer sc.env.bindNestedSymbols(r.Children)()
	if r.Existing {
		return w.visitChildren(sc, r, qualifiedType, src, sc.env.declaredLocation(r, 0))
	}
	src.id = w.claimSourceID(src.id)
	if strings.EqualFold(rawType, armDeploymentType) {
		return w.visitDeployment(sc, r, src)
	}

	if apiVersion == "" {
		node, _ := bodyProperty(r.Body, "apiVersion")
		apiVersion, _ = sc.env.eval(node, 0).value.(string)
	}
	attrs := evalResourceAttrs(r.Body, sc.env)
	region := attrs.text(optionLocationKey)
	if region == "" && !attrs.isUnresolved(optionLocationKey) {
		region = parentLocation
		if region == "" {
			var assumed bool
			region, assumed = sc.env.inheritedLocation(r, rawType)
			if assumed {
				w.warnf(
					WarningLocationAssumed,
					src,
					"parent of %q could not be identified; location %s taken from the declared candidates",
					src.id,
					region,
				)
			}
		}
	}
	w.emit(resourceMeta{
		source:     src,
		rawType:    rawType,
		apiVersion: apiVersion,
		region:     region,
	}, attrs)
	return w.visitChildren(sc, r, qualifiedType, src, region)
}

func (w *walker) visitChildren(sc scope, r *resourceDecl, parentType string, parent source, location string) error {
	for _, child := range r.Children {
		if err := w.visitResource(
			sc,
			child,
			qualifyChildType(parentType, child.Type),
			parent.id+"/",
			location,
		); err != nil {
			return err
		}
	}
	return nil
}

// qualifyChildType prefixes a nested child's relative type with its parent's,
// and gives it the parent's API version when it names none. A type whose first
// segment has a provider namespace is already complete.
func qualifyChildType(parentType, childType string) string {
	childName, childVersion := splitTypeAndVersion(childType)
	namespace, _, _ := strings.Cut(childName, "/")
	if strings.Contains(namespace, ".") {
		return childType
	}
	parentName, parentVersion := splitTypeAndVersion(parentType)
	if childVersion == "" {
		childVersion = parentVersion
	}
	qualified := parentName + "/" + childName
	if childVersion != "" {
		qualified += "@" + childVersion
	}
	return qualified
}

func (w *walker) emit(meta resourceMeta, attrs resourceAttrs) {
	def, supported := w.types[strings.ToLower(meta.rawType)]
	if !supported {
		w.warnf(WarningResourceSkipped, meta.source, "unsupported Azure resource type %q skipped", meta.rawType)
		return
	}
	if kind := attrs.text("kind"); def.pulumiType == functionAppToken && !isFunctionAppKind(kind) {
		w.warnf(WarningResourceSkipped, meta.source,
			"non-function Microsoft.Web/sites resource %q (kind=%q) skipped", meta.source.id, kind)
		return
	}
	if meta.region == "" && !def.zeroCost && !isRegionlessDeployment(meta.rawType, attrs.values) {
		if w.missingRegion == "" {
			w.missingRegion = meta.source.id
		}
		return
	}
	for _, p := range attrs.partial {
		w.warnf(WarningPropertyUnresolved, meta.source, "%s of %q could not be statically evaluated", p, meta.source.id)
	}
	w.out.Resources = append(w.out.Resources, newResource(def, meta, attrs))
	w.emitInlineChildren(def, meta, attrs)
}

// emitInlineChildren emits the child resources a parent declares as a list
// property, such as the subnets of a virtual network.
func (w *walker) emitInlineChildren(def armType, parent resourceMeta, attrs resourceAttrs) {
	if def.inlineField == "" {
		return
	}
	items, _ := attrs.values[def.inlineField].([]any)
	child := w.types[strings.ToLower(def.name+"/"+def.inlineField)]
	for i, item := range items {
		m, isMap := item.(map[string]any)
		if !isMap {
			continue
		}
		name, _ := m[keyName].(string)
		if name == "" {
			name = fmt.Sprintf("%s_%d", def.inlineField, i)
		}
		if !w.budget.chargeBytes(len(parent.source.id) + len(name)) {
			return
		}
		src := parent.source
		src.id = w.claimSourceID(src.id + "/" + name)
		w.out.Resources = append(w.out.Resources, newResource(child, resourceMeta{
			source:     src,
			rawType:    child.name,
			apiVersion: parent.apiVersion,
			region:     parent.region,
		}, resourceAttrs{values: unwrapInlineChild(m)}))
	}
}

func (w *walker) visitDeployment(sc scope, r *resourceDecl, src source) error {
	properties, _ := bodyProperty(r.Body, keyProperties)
	if _, linked := bodyProperty(properties, "templateLink"); linked {
		w.warnf(WarningNestedDeploymentSkipped, src, "linked ARM deployment (templateLink) skipped offline")
		return nil
	}
	if r.Nested == nil {
		w.warnf(WarningNestedDeploymentSkipped, src, "ARM deployment without inline template skipped offline")
		return nil
	}
	if sc.depth >= MaxModuleDepth {
		return errInvalid("%s: nested deployment depth exceeds %d", src.id, MaxModuleDepth)
	}
	return w.visitDocument(scope{
		env:    nestedEnv(sc.env, r.Nested, properties),
		prefix: src.id + "/",
		depth:  sc.depth + 1,
		stack:  sc.stack,
	})
}

// nestedEnv builds the evaluation scope of an inline deployment template. With
// inner scope it sees only its own parameters and variables. With outer scope,
// the default before languageVersion 2.0, its expressions read the enclosing
// template's.
func nestedEnv(parent *evalEnv, nested *nestedTemplate, properties exprNode) *evalEnv {
	if strings.EqualFold(nested.Scope, "inner") || nested.Scope == "" && parent.doc.InnerScopeDefault {
		return newEvalEnv(
			nested.Doc,
			parent.budget,
			parent.scopeLocation,
			deploymentParams(parent, nested.Doc, properties),
		)
	}
	doc := *nested.Doc
	doc.Params = parent.doc.Params
	doc.Vars = parent.doc.Vars
	env := newEvalEnv(&doc, parent.budget, parent.scopeLocation, parent.paramOverrides)
	env.copyIndex = parent.copyIndex
	return env
}

// deploymentParams evaluates the parameters a nested deployment passes, keyed by
// the names target declares. ARM ignores the case of parameter names.
func deploymentParams(env *evalEnv, target *templateDocument, properties exprNode) map[string]any {
	node, ok := bodyProperty(properties, optionParametersKey)
	if !ok {
		return nil
	}
	res := env.eval(node, 0)
	if res.kind == evalUnknown {
		return withUnresolvedParams(env.budget, target, nil)
	}
	params, _ := res.value.(map[string]any)
	out := make(map[string]any, len(params))
	for _, name := range sortedMapKeys(params) {
		declared, _ := findKey(env.budget, target.Params, name)
		out[declared] = unknownValue{}
		if m, isMap := params[name].(map[string]any); isMap {
			if val, exists := m["value"]; exists {
				out[declared] = val
			}
		}
	}
	return out
}
