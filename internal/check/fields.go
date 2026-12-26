package check

import (
	"sort"
	"strconv"
	"strings"

	"github.com/jvanmelckebeke/taxidermist/internal/schema"
	"github.com/jvanmelckebeke/taxidermist/internal/spec"
	"github.com/jvanmelckebeke/taxidermist/internal/value"
)

// walker holds one file's values against a type's tree. A label names a value by the
// path down to it, and is empty for the whole file.
type walker struct {
	c    *Checker
	add  adder
	skip map[string]bool // the fields exempt.yaml lets this file omit
}

// value checks one value against its spec. The value's kind picks the part of the
// spec that holds it.
func (w walker) value(label string, v any, s *spec.Spec) {
	if s.Fields != nil && s.Fields.Of != "" {
		w.entry(label, v, s.Fields)
		return
	}
	if !value.Is(v, s.Type) {
		w.add("type", label, v, "expected "+s.Type+", got "+value.TypeName(v))
		return
	}
	switch x := v.(type) {
	case *value.Mapping:
		switch {
		case s.Fields != nil:
			w.fields(label, x, s.Fields)
			return
		case s.Map != nil:
			w.entries(label, x, s.Map)
			return
		}
	case []any:
		if s.List != nil {
			for i, item := range x {
				w.value(label+"["+strconv.Itoa(i)+"]", item, s.List)
			}
			return
		}
	}
	// A spec that is only a set of keys, as an item or a map's entry is, takes a
	// mapping and nothing else.
	if s.Type == "" && s.Scalar == nil && s.Fields != nil {
		w.add("shape", label, v, "expected a mapping with "+strings.Join(sortedNames(s.Fields), " · ")+", got "+value.TypeName(v))
		return
	}
	w.scalar(label, v, s.Scalar)
}

// scalar checks one value against the pattern, the reference or the allowed values.
func (w walker) scalar(label string, v any, rules *spec.Scalar) {
	if rules == nil || v == nil {
		return
	}
	if rules.Pattern != nil && value.IsScalar(v) && !rules.Pattern.MatchString(value.Text(v)) {
		w.add("value", label, v, "does not match `"+rules.Pattern.String()+"`")
	}
	if rules.Ref != nil {
		w.c.references(label, v, rules.Ref, w.add)
		return
	}
	if rules.Values != nil {
		if allowed := rules.Values.Selectable(); !member(v, allowed) {
			w.add("value", label, v, "allowed: "+strings.Join(schema.SortedKeys(allowed), " · "))
		}
	}
}

// entries checks a mapping of names: every key, then what it holds.
func (w walker) entries(label string, m *value.Mapping, s *spec.Map) {
	for _, k := range m.Keys {
		key := value.Join(label, k)
		if s.Key != nil {
			w.scalar(key, k, s.Key.Scalar)
		}
		if s.Value != nil {
			w.value(key, m.Fields[k], s.Value)
		}
	}
}

// entry checks a doctype's own level: a whole file, or one entry or item of one. An
// empty one is a mapping with nothing in it.
func (w walker) entry(label string, v any, f *spec.Fields) {
	if v == nil {
		v = &value.Mapping{}
	}
	m, ok := v.(*value.Mapping)
	if !ok {
		w.add("type", label, v, "expected a mapping of `"+f.Of+"`'s fields, got "+value.TypeName(v))
		return
	}
	w.fields(label, m, f)
}

// fields checks a mapping of named keys: first the missing ones, then the ones it
// has, in the file's order. It returns the keys required here, `required_when`
// included.
func (w walker) fields(label string, m *value.Mapping, f *spec.Fields) []string {
	var required []string
	declared := map[string]spec.Field{}
	for _, field := range f.List {
		declared[field.Name] = field
		if !obliged(m, field) {
			continue
		}
		required = append(required, field.Name)
		if _, ok := m.Get(field.Name); ok {
			continue
		}
		switch {
		case f.Of == "":
			w.add("missing", value.Join(label, field.Name), nil, "required key of `"+label+"`")
		case !w.skip[field.Name]:
			w.add("missing", value.Join(label, field.Name), nil, "required on `"+f.Of+"`")
		}
	}

	for _, name := range m.Keys {
		v, key := m.Fields[name], value.Join(label, name)
		field, ok := declared[name]
		switch {
		case !ok && f.Of == "":
			w.add("shape", key, v, "not a key of `"+label+"`. Allowed: "+strings.Join(sortedNames(f), " · "))
		case !ok:
			w.add("unknown", key, v, "not declared for `"+f.Of+"` in types/"+w.c.S.Types[f.Of].Slug+".yaml")
		case field.Spec == nil:
			if len(w.c.S.Owners[name]) > 0 {
				w.add("value", key, v, "`"+name+"` does not apply to `"+f.Of+"`")
			}
		default:
			w.value(key, v, field.Spec)
			w.excluded(key, v, m, field.Excludes)
		}
	}
	return required
}

// excluded faults each value that the sibling named other holds too.
func (w walker) excluded(label string, v any, m *value.Mapping, other string) {
	if other == "" {
		return
	}
	got, ok := m.Get(other)
	if !ok {
		return
	}
	for _, x := range each(v) {
		for _, y := range each(got) {
			if x != nil && value.Text(x) == value.Text(y) {
				w.add("value", label, x, "repeats the file's own `"+other+"`")
			}
		}
	}
}

// obliged is true when the mapping must have the field.
func obliged(m *value.Mapping, f spec.Field) bool {
	if f.Required || len(f.RequiredWhen) == 0 {
		return f.Required
	}
	for _, match := range f.RequiredWhen {
		if got, _ := m.Get(match.Field); value.Text(got) != match.Value {
			return false
		}
	}
	return true
}

func sortedNames(f *spec.Fields) []string {
	out := make([]string, len(f.List))
	for i, field := range f.List {
		out[i] = field.Name
	}
	sort.Strings(out)
	return out
}
