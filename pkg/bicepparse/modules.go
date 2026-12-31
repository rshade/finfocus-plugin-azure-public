package bicepparse

import (
	"maps"
	"path"
	"strings"
)

func isExternalModuleRef(src string) bool {
	lower := strings.ToLower(strings.TrimSpace(src))
	return strings.HasPrefix(lower, "br:") ||
		strings.HasPrefix(lower, "br/") ||
		strings.HasPrefix(lower, "ts:") ||
		strings.HasPrefix(lower, "ts/")
}

func resolveRelativePath(fromFile, rel string) string {
	dir := path.Dir(fromFile)
	joined := path.Clean(path.Join(dir, rel))
	if strings.HasPrefix(joined, "../") || joined == ".." || strings.HasPrefix(joined, "/") {
		return ""
	}
	return joined
}

// localModuleTargets lists the files doc uses as modules, by real path when it
// names a symlink.
func (w *walker) localModuleTargets(doc *templateDocument) []string {
	var targets []string
	for _, mod := range doc.Modules {
		if isExternalModuleRef(mod.Source) {
			continue
		}
		target := resolveRelativePath(doc.Path, mod.Source)
		if targetDoc, ok := w.docs[target]; ok {
			target = targetDoc.Path
		}
		if target != "" {
			targets = append(targets, target)
		}
	}
	return targets
}

// selectBicepRoots returns the templates no other template uses as a module,
// each with its .bicepparam file. A template that no root reaches belongs to a
// module cycle, so one of each cycle is added for expandModule to reject.
func (w *walker) selectBicepRoots(sortedPaths []string) []rootTemplate {
	isModule := make(map[string]bool)
	for _, p := range sortedPaths {
		for _, target := range w.localModuleTargets(w.docs[p]) {
			isModule[target] = true
		}
	}
	params := w.bindParamFiles(sortedPaths, isModule)

	var roots []rootTemplate
	reached := make(map[string]bool)
	addRoots := func(eligible func(string) bool) {
		for _, p := range sortedPaths {
			doc := w.docs[p]
			if doc.IsParams || reached[p] || !eligible(p) {
				continue
			}
			roots = append(roots, rootTemplate{doc: doc, params: params[p]})
			w.markReached(p, reached)
		}
	}
	addRoots(func(p string) bool { return !isModule[p] })
	addRoots(func(string) bool { return true })
	return roots
}

func (w *walker) markReached(p string, reached map[string]bool) {
	queue := []string{p}
	for len(queue) > 0 {
		next := queue[0]
		queue = queue[1:]
		doc, ok := w.docs[next]
		if !ok || reached[next] {
			continue
		}
		reached[next] = true
		queue = append(queue, w.localModuleTargets(doc)...)
	}
}

// bindParamFiles maps each root template to its .bicepparam file. When several
// name the same template, the last path applies. Each file that is not applied
// gets a warning.
func (w *walker) bindParamFiles(sortedPaths []string, isModule map[string]bool) map[string]*templateDocument {
	bound := make(map[string]*templateDocument)
	for _, p := range sortedPaths {
		doc := w.docs[p]
		if !doc.IsParams {
			continue
		}
		target := resolveRelativePath(p, doc.UsingPath)
		targetDoc, ok := w.docs[target]
		if ok {
			target = targetDoc.Path
		}
		switch {
		case doc.UsingPath == "":
			w.warnUnusedParams(doc, "it names no template")
		case isExternalModuleRef(doc.UsingPath) || !ok || targetDoc.IsParams:
			w.warnUnusedParams(doc, "template "+doc.UsingPath+" is not in the input")
		case isModule[target]:
			w.warnUnusedParams(doc, "template "+doc.UsingPath+" is expanded as a module")
		default:
			if previous := bound[target]; previous != nil {
				w.warnUnusedParams(previous, p+" sets parameters for the same template")
			}
			if doc.Extends {
				w.warnf(WarningParametersSkipped, source{id: p, file: p},
					"parameters that %s inherits with extends are not applied", p)
			}
			bound[target] = doc
		}
	}
	return bound
}

func (w *walker) visitModule(sc scope, mod *moduleDecl) error {
	if !w.budget.step() || !w.budget.chargeBytes(len(sc.prefix)+len(mod.Symbol)) {
		return w.budget.err
	}
	src := source{id: sc.prefix + mod.Symbol, file: sc.env.doc.Path, line: mod.Line}
	if isExternalModuleRef(mod.Source) {
		w.warnf(WarningModuleSkipped, src, "external Bicep module %s skipped offline", mod.Source)
		return nil
	}
	targetPath := resolveRelativePath(src.file, mod.Source)
	if targetPath == "" {
		return errInvalid("%s:%d: module path %q escapes root", src.file, src.line, mod.Source)
	}
	targetDoc, ok := w.docs[targetPath]
	if !ok {
		w.warnf(WarningModuleSkipped, src, "local Bicep module %s not found in input", mod.Source)
		return nil
	}
	targetPath = targetDoc.Path
	if sc.stack[targetPath] {
		return errInvalid("%s:%d: cyclic module reference to %q", src.file, src.line, targetPath)
	}
	if sc.depth >= MaxModuleDepth {
		return errInvalid("%s:%d: module nesting depth exceeds %d", src.file, src.line, MaxModuleDepth)
	}
	sc.stack[targetPath] = true
	defer delete(sc.stack, targetPath)

	return w.forEach(sc.env, mod.Loop, src, func(instance source) error {
		if !w.conditionHolds(sc.env, mod.Condition, instance, "module") {
			return nil
		}
		child := newEvalEnv(
			targetDoc,
			w.budget,
			w.moduleLocation(sc.env, mod.Scope),
			moduleOverrides(mod, targetDoc, sc.env),
		)
		return w.visitDocument(scope{
			env:    child,
			prefix: instance.id + "/",
			depth:  sc.depth + 1,
			stack:  sc.stack,
		})
	})
}

// moduleLocation is the resourceGroup().location a module sees: the location of
// the resource group its scope names when this template declares it, otherwise
// the enclosing one.
func (w *walker) moduleLocation(env *evalEnv, scopeExpr exprNode) string {
	decl, _ := env.referencedResource(scopeExpr)
	if decl == nil {
		return env.scopeLocation
	}
	rawType, _ := splitTypeAndVersion(decl.Type)
	if !strings.EqualFold(rawType, armResourceGroupType) {
		return env.scopeLocation
	}
	return env.referencedLocation(scopeExpr, 0)
}

// moduleOverrides evaluates the params a module call passes. When a computed key
// or spread is unresolved, any parameter not named could be set too, so those
// are unresolved instead of defaulted.
func moduleOverrides(mod *moduleDecl, target *templateDocument, env *evalEnv) map[string]any {
	if mod.Params == nil {
		return nil
	}
	if obj, ok := mod.Params.(*objectExpr); ok {
		overrides, complete := env.evalEntries(obj.Entries, 0)
		if !complete {
			overrides = withUnresolvedParams(env.budget, target, overrides)
		}
		return overrides
	}
	overrides, ok := env.eval(mod.Params, 0).value.(map[string]any)
	if !ok {
		return withUnresolvedParams(env.budget, target, nil)
	}
	return overrides
}

// withUnresolvedParams returns overrides with every other parameter of target
// unresolved.
func withUnresolvedParams(budget *evalBudget, target *templateDocument, overrides map[string]any) map[string]any {
	if !budget.chargeBytes(len(target.Params) * valueSlotBytes) {
		return overrides
	}
	out := make(map[string]any, len(target.Params))
	for name := range target.Params {
		out[name] = unknownValue{}
	}
	maps.Copy(out, overrides)
	return out
}
