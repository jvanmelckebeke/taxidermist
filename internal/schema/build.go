package schema

import (
	"slices"
	"strings"

	"github.com/jvanmelckebeke/taxidermist/internal/spec"
	"github.com/jvanmelckebeke/taxidermist/internal/value"
)

// buildTrees gives every type its Root, the tree the check walks.
func (s *Schema) buildTrees() error {
	for _, dt := range s.Doctypes() {
		t := s.Types[dt]
		t.Root = root(t.file)
	}
	return nil
}

func root(t *typeFile) *spec.Spec {
	entry := func() *spec.Spec {
		if t.Values != nil {
			return build(t.Values)
		}
		return &spec.Spec{Fields: doctypeFields(t)}
	}
	switch t.Shape {
	case "map":
		m := &spec.Map{Value: entry()}
		if t.Key != nil {
			m.Key = keySpec(t.Key)
		}
		return &spec.Spec{Map: m}
	case "list":
		return &spec.Spec{List: entry()}
	}
	return entry()
}

// doctypeFields is every key a doctype allows: its required list, its optional list
// and the fields only `required_when` names.
func doctypeFields(t *typeFile) *spec.Fields {
	names := append(append([]string(nil), t.Required...), t.Optional...)
	when := map[string]condition{}
	for _, c := range t.RequiredWhen {
		when[c.Field] = c
		names = append(names, c.Field)
	}
	out := &spec.Fields{Of: t.Doctype}
	seen := map[string]bool{}
	for _, name := range names {
		if seen[name] {
			continue
		}
		seen[name] = true
		field := spec.Field{Name: name, Required: slices.Contains(t.Required, name)}
		if c, ok := when[name]; ok {
			for i, k := range c.When.Keys {
				field.RequiredWhen = append(field.RequiredWhen, spec.Match{Field: k, Value: value.Text(c.When.Vals[i])})
			}
			// A condition with nothing to meet always holds.
			field.Required = field.Required || len(c.When.Keys) == 0
		}
		if f := t.resolved[name]; f != nil {
			field.Spec, field.Excludes = build(f), f.Excludes
		}
		out.List = append(out.List, field)
	}
	return out
}

// Written is one field spec a schema file writes, as a tree, and where it is written.
type Written struct {
	Where string
	Spec  *spec.Spec
}

// WrittenFields is every field of traits.yaml, singletons.yaml and the type files,
// once each, whether or not a doctype lists it.
func (s *Schema) WrittenFields() []Written {
	var out []Written
	add := func(where string, f *field) { out = append(out, Written{where, build(f)}) }
	for _, tr := range s.Traits {
		for _, f := range tr.specs {
			add("traits.yaml "+tr.Name+"."+f.Name, f)
		}
	}
	for _, f := range s.Singletons {
		add("singletons.yaml "+f.Name, f.spec)
	}
	for _, dt := range s.Doctypes() {
		t := s.Types[dt]
		for _, f := range t.file.Fields.Vals {
			add("types/"+t.Slug+".yaml "+f.Name, f)
		}
		if t.file.Values != nil {
			add("types/"+t.Slug+".yaml <values>", t.file.Values)
		}
	}
	return out
}

// build turns a field spec into its tree.
func build(f *field) *spec.Spec {
	out := &spec.Spec{Type: f.Value, Guidance: f.Guidance}
	mapping := f.mappingAs()
	switch mapping {
	case "object":
		out.Fields = nestedFields(f.Schema.Vals)
	case "map":
		out.Map = &spec.Map{}
		if f.Key != nil {
			out.Map.Key = keySpec(f.Key)
		}
		switch {
		case len(f.Schema.Vals) > 0:
			out.Map.Value = &spec.Spec{Fields: nestedFields(f.Schema.Vals)}
		case f.Values != nil:
			out.Map.Value = build(f.Values)
		}
	}

	// The scalar rules hold every value that no other part of the spec takes, and
	// every item of a list that has no `items:`.
	types, scalar, list := []string(nil), f.Value == "", f.Value == ""
	for _, alt := range strings.Split(f.Value, "|") {
		switch alt = strings.TrimSpace(alt); alt {
		case "":
		case "list":
			list = true
		case "object", "map":
			scalar = scalar || mapping == ""
		default:
			scalar = true
			types = append(types, alt)
		}
	}
	rules := scalarRules(f)
	rules.Types = types
	if scalar {
		out.Scalar = rules
	}
	switch {
	case list && len(f.Items.Vals) > 0:
		out.List = &spec.Spec{Fields: nestedFields(f.Items.Vals)}
	case list:
		out.List = &spec.Spec{Scalar: rules}
	}
	return out
}

func keySpec(f *field) *spec.Spec {
	return &spec.Spec{Type: f.Value, Guidance: f.Guidance, Scalar: scalarRules(f)}
}

// nestedFields is the keys of a `schema:` or `items:` block.
func nestedFields(fs []*field) *spec.Fields {
	out := &spec.Fields{}
	for _, f := range fs {
		out.List = append(out.List, spec.Field{Name: f.Name, Spec: build(f), Required: f.Required, Excludes: f.Excludes})
	}
	return out
}

func scalarRules(f *field) *spec.Scalar {
	out := &spec.Scalar{Pattern: f.re}
	if defs := f.enum(); len(defs) > 0 {
		out.Values = &spec.Values{Vocabulary: f.Vocabulary, Defs: defs}
	}
	if f.Reference != "" {
		out.Ref = &spec.Reference{Path: f.Reference, Form: form(f.Reference), Type: f.RefType, Members: f.Members}
	}
	return out
}

func form(ref string) spec.Form {
	switch {
	case IsYAMLGlob(ref):
		return spec.Files
	case IsYAMLPath(ref):
		return spec.Keys
	case strings.HasSuffix(ref, "/*"):
		return spec.Folders
	}
	return spec.Pages
}
