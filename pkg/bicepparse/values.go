package bicepparse

import (
	"encoding/json"
	"math"
	"strconv"
	"strings"
)

// unknownValue marks an unresolved value held inside a resolved object, list,
// or parameter override, so it is never mistaken for an absent one.
type unknownValue struct{}

// valueSlotBytes is the evaluation byte charge for one list or object slot.
const valueSlotBytes = 16

// embed returns the form of a result stored inside a list or object: null for
// an omitted value and unknownValue for an unresolved one.
func (r evalResult) embed() any {
	switch r.kind {
	case evalResolved:
		return r.value
	case evalUnknown:
		return unknownValue{}
	case evalOmitted:
		return nil
	default:
		return unknownValue{}
	}
}

func toInt64(v any) (int64, bool) {
	switch n := v.(type) {
	case int64:
		return n, true
	case int:
		return int64(n), true
	case float64:
		if math.Trunc(n) != n || n < math.MinInt64 || n >= math.MaxInt64 {
			return 0, false
		}
		return int64(n), true
	default:
		return 0, false
	}
}

// formatScalar renders a string, number, or boolean. Lists, objects, null, and
// unresolved values have no scalar form.
func formatScalar(val any) (string, bool) {
	switch v := val.(type) {
	case string:
		return v, true
	case bool:
		return strconv.FormatBool(v), true
	case int64:
		return strconv.FormatInt(v, decimalBase), true
	case int:
		return strconv.Itoa(v), true
	case float64:
		return strconv.FormatFloat(v, 'f', -1, floatBitSize), true
	default:
		return "", false
	}
}

func formatScalars(vals []any) ([]string, bool) {
	out := make([]string, len(vals))
	for i, v := range vals {
		s, ok := formatScalar(v)
		if !ok {
			return nil, false
		}
		out[i] = s
	}
	return out, true
}

// normalizeJSON converts decoded json.Number values to int64 or float64.
func normalizeJSON(v any) any {
	switch val := v.(type) {
	case json.Number:
		if i, err := val.Int64(); err == nil {
			return i
		}
		f, err := val.Float64()
		if err != nil {
			return unknownValue{}
		}
		return f
	case []any:
		out := make([]any, len(val))
		for i, item := range val {
			out[i] = normalizeJSON(item)
		}
		return out
	case map[string]any:
		out := make(map[string]any, len(val))
		for k, item := range val {
			out[k] = normalizeJSON(item)
		}
		return out
	default:
		return v
	}
}

// findKey returns the key of m that equals key, ignoring case, or key itself
// when there is none. An exact match wins, then the first in sorted order. It
// charges for the bytes it compares, since a key can be as long as the input.
func findKey[V any](budget *evalBudget, m map[string]V, key string) (string, bool) {
	if !budget.chargeBytes(len(key)) {
		return key, false
	}
	if _, ok := m[key]; ok {
		return key, true
	}
	found, ok := key, false
	for k := range m {
		if !budget.chargeBytes(min(len(k), len(key)) + 1) {
			return key, false
		}
		if strings.EqualFold(k, key) && (!ok || k < found) {
			found, ok = k, true
		}
	}
	return found, ok
}

func lookupKey[V any](budget *evalBudget, m map[string]V, key string) (V, bool) {
	found, _ := findKey(budget, m, key)
	v, ok := m[found]
	return v, ok
}

// compareValues reports whether two values are equal. The result is unknown
// when the answer depends on an unresolved value.
func (e *evalEnv) compareValues(lv, rv any, foldCase bool) evalResult {
	if !e.budget.step() {
		return unknownResult()
	}
	switch l := lv.(type) {
	case unknownValue:
		return unknownResult()
	case string:
		if !e.budget.chargeBytes(len(l)) {
			return unknownResult()
		}
	case bool:
		if isNumber(rv) {
			return unknownResult() // Microsoft does not document this comparison.
		}
	case []any:
		if r, ok := rv.([]any); ok {
			return e.compareLists(l, r, foldCase)
		}
	case map[string]any:
		if r, ok := rv.(map[string]any); ok {
			return e.compareObjects(l, r, foldCase)
		}
	}
	if _, isUnknown := rv.(unknownValue); isUnknown {
		return unknownResult()
	}
	return resolvedResult(scalarsEqual(lv, rv, foldCase))
}

func isNumber(v any) bool {
	switch v.(type) {
	case int, int64, float64:
		return true
	}
	return false
}

func scalarsEqual(lv, rv any, foldCase bool) bool {
	if lv == nil || rv == nil {
		return lv == nil && rv == nil
	}
	switch l := lv.(type) {
	case string:
		r, ok := rv.(string)
		return ok && (l == r || foldCase && strings.EqualFold(l, r))
	case bool:
		r, ok := rv.(bool)
		return ok && l == r
	}
	li, lok := toInt64(lv)
	ri, rok := toInt64(rv)
	if lok && rok {
		return li == ri
	}
	lf, lok := lv.(float64)
	rf, rok := rv.(float64)
	return lok && rok && lf == rf
}

func (e *evalEnv) compareLists(l, r []any, foldCase bool) evalResult {
	if len(l) != len(r) {
		return resolvedResult(false)
	}
	return allEqual(len(l), func(i int) evalResult { return e.compareValues(l[i], r[i], foldCase) })
}

func (e *evalEnv) compareObjects(l, r map[string]any, foldCase bool) evalResult {
	if len(l) != len(r) {
		return resolvedResult(false)
	}
	keys := sortedMapKeys(l)
	return allEqual(len(keys), func(i int) evalResult {
		rv, ok := lookupKey(e.budget, r, keys[i])
		if !ok {
			return resolvedResult(false)
		}
		return e.compareValues(l[keys[i]], rv, foldCase)
	})
}

func allEqual(n int, equal func(int) evalResult) evalResult {
	result := resolvedResult(true)
	for i := range n {
		switch res := equal(i); {
		case res.kind != evalResolved:
			result = res
		case res.value == false:
			return res
		}
	}
	return result
}

// listContains reports whether items holds target, or unknown when only an
// unresolved element could match.
func (e *evalEnv) listContains(items []any, target any) evalResult {
	result := resolvedResult(false)
	for _, item := range items {
		switch res := e.compareValues(item, target, false); {
		case res.kind != evalResolved:
			result = res
		case res.value == true:
			return res
		}
	}
	return result
}

// foldedObject builds an object whose keys ignore case, as Bicep and ARM keys
// do. A later key replaces an earlier one, value and casing.
type foldedObject struct {
	budget   *evalBudget
	values   map[string]any
	casing   map[string]string // Lower-case key to the key in values.
	unmasked []string          // Keys set since the last mask.
}

func newFoldedObject(budget *evalBudget, size int) *foldedObject {
	return &foldedObject{
		budget: budget,
		values: make(map[string]any, size),
		casing: make(map[string]string, size),
	}
}

// set stores value under key and charges for the key. It reports false once the
// budget is spent.
func (o *foldedObject) set(key string, value any) bool {
	if !o.budget.chargeBytes(len(key)) {
		return false
	}
	lower := strings.ToLower(key)
	if old, ok := o.casing[lower]; ok {
		delete(o.values, old)
	}
	o.casing[lower] = key
	o.values[key] = value
	o.unmasked = append(o.unmasked, key)
	return true
}

func (o *foldedObject) setAll(src map[string]any) bool {
	for _, k := range sortedMapKeys(src) {
		if !o.set(k, src[k]) {
			return false
		}
	}
	return true
}

// mask makes every value set so far unresolved.
func (o *foldedObject) mask() {
	for _, k := range o.unmasked {
		if _, ok := o.values[k]; ok {
			o.values[k] = unknownValue{}
		}
	}
	o.unmasked = o.unmasked[:0]
}
