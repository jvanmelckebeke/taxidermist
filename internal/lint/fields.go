package lint

import (
	"slices"
	"strings"

	"github.com/jvanmelckebeke/taxidermist/internal/schema"
	"github.com/jvanmelckebeke/taxidermist/internal/spec"
)

// fieldLists checks each doctype's required and optional lists: no field in both,
// and every field it defines in one of them.
func fieldLists(s *schema.Schema, add adder) {
	doctypes := s.Doctypes()
	for _, dt := range doctypes {
		t := s.Types[dt]
		req := map[string]bool{}
		for _, n := range t.Required {
			req[n] = true
		}
		var both []string
		for _, n := range t.Optional {
			if req[n] {
				both = append(both, n)
			}
		}
		if len(both) > 0 {
			add("required-optional-disjoint", "`%s`: %s in both required and optional", dt, strings.Join(both, ", "))
		}
		declared := t.Declared()
		for _, name := range t.Own {
			if !declared[name] {
				add("own-fields-allowed", "`%s` defines `%s` but never lists it in required or optional", dt, name)
			}
		}
	}
}

// excludesDeclared: a top-level field's excludes names a field every doctype carrying
// it declares.
func excludesDeclared(s *schema.Schema, add adder) {
	doctypes := s.Doctypes()
	for _, dt := range doctypes {
		t := s.Types[dt]
		declared := t.Declared()
		level := t.DoctypeFields()
		if level == nil {
			continue
		}
		for _, n := range append(append([]string(nil), t.Required...), t.Optional...) {
			i := slices.IndexFunc(level.List, func(f spec.Field) bool { return f.Name == n })
			if f := level.List[i]; f.Excludes != "" && !declared[f.Excludes] {
				add("excludes-declared", "`%s`: `%s` excludes `%s`, which `%s` does not declare", dt, n, f.Excludes, dt)
			}
		}
	}
}

// fieldSpecs checks every field spec, nested keys included: a nested key's excludes
// names a key of its own mapping, and every field has guidance.
func fieldSpecs(s *schema.Schema, add adder) {
	guided := func(where string, sp *spec.Spec) {
		if sp.Guidance == "" {
			add("guidance", "%s has no guidance, so its format page says the schema has no opinion", where)
		}
	}
	for _, w := range s.WrittenFields() {
		guided(w.Where, w.Spec)
		spec.Walk(w.Spec, func(path []string, sp *spec.Spec) {
			if sp.Fields != nil {
				where := label(w.Where, w.Spec, path)
				for _, k := range sp.Fields.List {
					guided(where+"."+k.Name, k.Spec)
					if k.Excludes != "" && !slices.ContainsFunc(sp.Fields.List, func(o spec.Field) bool { return o.Name == k.Excludes }) {
						add("excludes-declared", "%s.%s excludes `%s`, which is not a key beside it", where, k.Name, k.Excludes)
					}
				}
			}
			// A map's `values:` is a field of its own; the mapping a `schema:` gives
			// each value is not.
			if m := sp.Map; m != nil && m.Value != nil && (m.Value.Fields == nil || m.Value.Type != "") {
				guided(label(w.Where, w.Spec, path)+".<values>", m.Value)
			}
		})
	}
}

// label names the spec at path under root, which is written at where. The values of
// a map with a `schema:` are named as the field itself.
func label(where string, root *spec.Spec, path []string) string {
	s := root
	for _, step := range path {
		switch step {
		case "[]":
			where, s = where+"[]", s.List
		case "<values>":
			s = s.Map.Value
			if s.Fields == nil || s.Type != "" {
				where += ".<values>"
			}
		default:
			where += "." + step
			i := slices.IndexFunc(s.Fields.List, func(f spec.Field) bool { return f.Name == step })
			s = s.Fields.List[i].Spec
		}
	}
	return where
}
