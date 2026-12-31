package bicepparse

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode"
)

// isRedactedField reports properties that hold credentials or opaque payloads. No
// price depends on them. Secure parameters are redacted by value instead.
func isRedactedField(key string) bool {
	name := strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, key)
	switch name {
	case "disablepasswordauthentication":
		return false
	case "customdata", "userdata", "additionalunattendcontent", "protectedsettings", "appsettings", "sslcertificates":
		return true
	}
	for _, fragment := range []string{
		"password", "secret", "token", "credential", "connectionstring",
		"privatekey", "apikey", "accesskey", "accountkey", "sharedkey",
	} {
		if strings.Contains(name, fragment) {
			return true
		}
	}
	return false
}

// isDeclarationField reports template syntax that is not a resource property.
// The ARM resource type must not reach attributes: pricing reads a "type"
// property as a setting, such as the gateway type of a VPN gateway.
func isDeclarationField(key string) bool {
	switch key {
	case "type", "apiVersion", "parent", "dependsOn", "resources", "copy", "condition":
		return true
	default:
		return false
	}
}

// resourceAttrs holds a resource's evaluated attributes, with ARM properties.*
// hoisted to the top level.
type resourceAttrs struct {
	values   map[string]any
	unknowns []string // Sorted dot-paths absent from values.
	// partial names unresolved values that a dot-path cannot express: members of
	// objects inside a list, and properties behind an unresolved spread or key.
	partial []string
}

func (a resourceAttrs) text(key string) string {
	s, _ := a.values[key].(string)
	return strings.TrimSpace(s)
}

func (a resourceAttrs) isUnresolved(key string) bool {
	return slices.Contains(a.unknowns, key)
}

func evalResourceAttrs(body exprNode, env *evalEnv) resourceAttrs {
	c := &attrCleaner{budget: env.budget, unknowns: make(map[string]bool)}
	raw := c.evalBody(body, env)
	values := make(map[string]any, len(raw))
	for _, key := range sortedMapKeys(raw) {
		if isRedactedField(key) {
			continue
		}
		switch val, state := c.clean(raw[key], key, false, 0); state {
		case cleanKept:
			values[key] = val
		case cleanUnknown:
			c.report(key, false)
		case cleanDropped:
		}
	}
	return resourceAttrs{values: values, unknowns: sortedMapKeys(c.unknowns), partial: c.partial}
}

// evalBody evaluates a declaration body and hoists its properties. Envelope
// fields win over a hoisted property of the same name.
func (c *attrCleaner) evalBody(body exprNode, env *evalEnv) map[string]any {
	obj, ok := body.(*objectExpr)
	if !ok {
		return nil
	}
	raw := make(map[string]any)
	hasSpread := slices.ContainsFunc(obj.Entries, func(entry objectEntry) bool {
		return entry.Spread || entry.KeyExpr != nil
	})
	envelope := make([]objectEntry, 0, len(obj.Entries))
	for _, entry := range obj.Entries {
		if entry.Key == keyProperties && !hasSpread {
			raw = maps.Clone(c.evalProperties(entry.Value, env))
		} else if !isDeclarationField(entry.Key) {
			envelope = append(envelope, entry)
		}
	}
	values, complete := env.evalEntries(envelope, 0)
	if !complete {
		c.partial = append(c.partial, "a computed key or spread")
	}
	switch properties := values[keyProperties].(type) {
	case map[string]any:
		raw = maps.Clone(properties)
	case unknownValue:
		c.report(keyProperties, false)
	}
	delete(values, keyProperties)
	maps.DeleteFunc(values, func(key string, _ any) bool { return isDeclarationField(key) })
	if raw == nil {
		return values
	}
	maps.Copy(raw, values)
	return raw
}

func (c *attrCleaner) evalProperties(node exprNode, env *evalEnv) map[string]any {
	if obj, ok := node.(*objectExpr); ok {
		values, complete := env.evalEntries(obj.Entries, 0)
		if !complete {
			c.partial = append(c.partial, "a computed key or spread in properties")
		}
		return values
	}
	res := env.eval(node, 0)
	if res.kind == evalUnknown {
		c.report(keyProperties, false)
	}
	values, _ := res.value.(map[string]any)
	return values
}

type cleanState int

const (
	cleanKept cleanState = iota
	cleanDropped
	cleanUnknown
)

// attrCleaner copies evaluated values into response attributes without nulls,
// secrets, or unresolved values, and records where the unresolved ones were.
type attrCleaner struct {
	budget   *evalBudget
	unknowns map[string]bool
	partial  []string
}

func (c *attrCleaner) report(path string, inList bool) {
	if inList {
		c.partial = append(c.partial, path)
		return
	}
	c.unknowns[path] = true
}

func (c *attrCleaner) clean(v any, path string, inList bool, depth int) (any, cleanState) {
	if depth > MaxNestingDepth || !c.budget.step() || !c.budget.chargeBytes(valueSlotBytes) {
		return nil, cleanUnknown
	}
	switch val := v.(type) {
	case nil:
		return nil, cleanDropped
	case unknownValue:
		return nil, cleanUnknown
	case string:
		if !c.budget.chargeBytes(len(val)) {
			return nil, cleanUnknown
		}
		return val, cleanKept
	case []any:
		return c.cleanList(val, path, depth)
	case map[string]any:
		return c.cleanObject(val, path, inList, depth)
	default:
		return v, cleanKept
	}
}

// cleanList drops a list with an unresolved element, whose position a consumer
// could not tell, but keeps one whose element is an object with an unresolved
// member: an agent pool keeps its size when only its subnet ID is unknown.
func (c *attrCleaner) cleanList(items []any, path string, depth int) (any, cleanState) {
	out := make([]any, 0, len(items))
	for i, item := range items {
		switch val, state := c.clean(item, fmt.Sprintf("%s[%d]", path, i), true, depth+1); state {
		case cleanKept:
			out = append(out, val)
		case cleanUnknown:
			return nil, cleanUnknown
		case cleanDropped:
		}
	}
	return out, cleanKept
}

// cleanObject drops an object only when redaction empties it. An empty object
// is kept, because a block such as windowsConfiguration: {} carries meaning.
func (c *attrCleaner) cleanObject(obj map[string]any, path string, inList bool, depth int) (any, cleanState) {
	out := make(map[string]any, len(obj))
	redacted := false
	for _, k := range sortedMapKeys(obj) {
		if isRedactedField(k) {
			redacted = true
			continue
		}
		childPath := path + "." + k
		val, state := c.clean(obj[k], childPath, inList, depth+1)
		switch state {
		case cleanKept:
			if !c.budget.chargeBytes(len(k)) {
				return nil, cleanUnknown
			}
			out[k] = val
		case cleanUnknown:
			if !isPathSegment(k) {
				return nil, cleanUnknown
			}
			c.report(childPath, inList)
		case cleanDropped:
		}
	}
	if len(out) == 0 && redacted {
		return nil, cleanDropped
	}
	return out, cleanKept
}

// isPathSegment reports whether an unknown_properties path can hold key. The
// parse contract has no escape for these characters.
func isPathSegment(key string) bool {
	return key != "" && !strings.ContainsAny(key, `.[]\`)
}

type resourceMeta struct {
	source     source
	rawType    string
	apiVersion string
	region     string
}

func newResource(def armType, meta resourceMeta, attrs resourceAttrs) Resource {
	if meta.region != "" {
		attrs.values[optionLocationKey] = meta.region
	}
	return Resource{
		SourceID:          meta.source.id,
		Type:              meta.rawType,
		APIVersion:        meta.apiVersion,
		PulumiType:        def.pulumiType,
		SKU:               extractSKU(attrs.values),
		Region:            meta.region,
		Tags:              extractStringTags(attrs.values),
		Attributes:        attrs.values,
		UnknownProperties: attrs.unknowns,
		File:              meta.source.file,
		Line:              meta.source.line,
	}
}

func extractSKU(attrs map[string]any) string {
	for _, path := range [][2]string{{"sku", keyName}, {"hardwareProfile", "vmSize"}} {
		block, _ := attrs[path[0]].(map[string]any)
		if name, _ := block[path[1]].(string); strings.TrimSpace(name) != "" {
			return strings.TrimSpace(name)
		}
	}
	return ""
}

func extractStringTags(attrs map[string]any) map[string]string {
	rawTags, _ := attrs["tags"].(map[string]any)
	var out map[string]string
	for k, v := range rawTags {
		if s, isStr := v.(string); isStr {
			if out == nil {
				out = make(map[string]string, len(rawTags))
			}
			out[k] = s
		}
	}
	return out
}

func unwrapInlineChild(m map[string]any) map[string]any {
	out := maps.Clone(m)
	delete(out, keyProperties)
	if properties, ok := m[keyProperties].(map[string]any); ok {
		maps.Copy(out, properties)
	}
	return out
}
