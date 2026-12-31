package bicepparse

import (
	"strings"
)

// referencedResource resolves `sym`, `sym[i]`, or `sym::child` to a declared
// resource. The second result is the index expression, or nil.
func (e *evalEnv) referencedResource(ref exprNode) (*resourceDecl, exprNode) {
	switch n := ref.(type) {
	case *identExpr:
		if _, shadowed := e.locals[n.Name]; !shadowed {
			return e.resourceSyms[n.Name], nil
		}
	case *nestedRefExpr:
		parent, _ := e.referencedResource(n.Parent)
		if parent == nil {
			return nil, nil
		}
		for _, child := range parent.Children {
			if child.Symbol == n.Child {
				return child, nil
			}
		}
	case *indexExpr:
		if id, ok := n.Target.(*identExpr); ok {
			return e.resourceSyms[id.Name], n.Index
		}
	}
	return nil, nil
}

// bindInstance binds the loop variables of the instance of decl that index
// selects. It reports false when a looped resource has no resolvable instance.
func (e *evalEnv) bindInstance(decl *resourceDecl, index exprNode, depth int) (func(), bool) {
	if decl.Loop == nil {
		return func() {}, index == nil
	}
	if index == nil {
		return nil, false
	}
	i, ok := toInt64(e.eval(index, depth+1).value)
	count, bind := e.evalLoop(decl.Loop, depth+1)
	if bind == nil || !ok || i < 0 || i >= count {
		return nil, false
	}
	return bind(i), true
}

// referencedLocation evaluates the location of the resource ref names. For an
// indexed reference it binds that instance's loop variables first.
func (e *evalEnv) referencedLocation(ref exprNode, hops int) string {
	decl, index := e.referencedResource(ref)
	if decl == nil {
		return ""
	}
	undo, ok := e.bindInstance(decl, index, 0)
	if !ok {
		return ""
	}
	defer undo()
	return e.declaredLocation(decl, hops)
}

// declaredLocation returns a resource's own location, else its parent's. An
// existing resource with neither is assumed to be in the deployment's scope
// location. A location that is set but unresolved returns "".
func (e *evalEnv) declaredLocation(r *resourceDecl, hops int) string {
	if node, ok := bodyProperty(r.Body, optionLocationKey); ok {
		defer e.enterEnclosing(r)()
		location, _ := e.eval(node, 0).value.(string)
		return strings.TrimSpace(location)
	}
	if r.Enclosing != nil {
		return e.declaredLocation(r.Enclosing, hops)
	}
	if r.Parent != nil && hops < MaxNestingDepth {
		return e.referencedLocation(r.Parent, hops+1)
	}
	if r.Existing {
		return e.scopeLocation
	}
	return ""
}

// inheritedLocation returns the location a child resource with none of its own
// takes from its parent: the one its parent property names, or the ARM sibling
// its "parent/child" name points to. A parent outside the template is assumed to
// be in the scope location. Top-level types inherit nothing. A nested Bicep
// child already had its parent's location, which was unresolved. When a name is
// unresolved, the location that every possible parent shares is used, and the
// second result is true.
func (e *evalEnv) inheritedLocation(r *resourceDecl, rawType string) (string, bool) {
	if r.Enclosing != nil {
		return "", false
	}
	if r.Parent != nil {
		return e.referencedLocation(r.Parent, 0), false
	}
	parentType := rawType[:max(0, strings.LastIndex(rawType, "/"))]
	if !strings.Contains(parentType, "/") {
		return "", false
	}

	nameNode, _ := bodyProperty(r.Body, keyName)
	name, _ := e.eval(nameNode, 0).value.(string)
	parentName := name[:max(0, strings.LastIndex(name, "/"))]

	var candidates []*resourceDecl
	for _, other := range e.resourcesOfType(parentType) {
		otherNameNode, _ := bodyProperty(other.Body, keyName)
		otherName, _ := e.eval(otherNameNode, 0).value.(string)
		if parentName != "" && strings.EqualFold(otherName, parentName) {
			return e.declaredLocation(other, 0), false
		}
		if parentName == "" || otherName == "" {
			candidates = append(candidates, other)
		}
	}
	if len(candidates) == 0 {
		return e.scopeLocation, false
	}
	location := e.declaredLocation(candidates[0], 0)
	for _, other := range candidates[1:] {
		if e.declaredLocation(other, 0) != location {
			return "", false
		}
	}
	return location, location != ""
}

func (e *evalEnv) resourcesOfType(rawType string) []*resourceDecl {
	if e.resourceTypes == nil {
		e.resourceTypes = make(map[string][]*resourceDecl)
		for _, r := range e.doc.Resources {
			name, _ := splitTypeAndVersion(r.Type)
			name = strings.ToLower(name)
			e.resourceTypes[name] = append(e.resourceTypes[name], r)
		}
	}
	return e.resourceTypes[strings.ToLower(rawType)]
}
