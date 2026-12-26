package schema

import (
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/jvanmelckebeke/taxidermist/internal/value"
	"go.yaml.in/yaml/v3"
)

// Def is one allowed value and what it means.
type Def struct {
	Key   string
	Means string
	Not   string // what the value is not for, where a neighbour is easy to confuse with it
	Group string // the vocabulary group it sits under, if any
	Layer bool   // a layer of a `children:` tree that is not a value by itself
	Date  string // the ISO anchor date of a vocabulary definition, when its vocabulary has `requires_date:`
}

// SortedKeys are the keys of a list of definitions, sorted, once each.
func SortedKeys(defs []Def) []string {
	seen := map[string]bool{}
	var out []string
	for _, d := range defs {
		if !seen[d.Key] {
			seen[d.Key] = true
			out = append(out, d.Key)
		}
	}
	sort.Strings(out)
	return out
}

// Meaning is a definition: a one-line string, or a mapping with `means:` and an
// optional `not:` that says what the value is not for. `children:` nests definitions
// one layer down, so `books::fiction` is a value; `leaf_only:` overrides the field's
// setting for the node's own value.
type Meaning struct {
	Means    string           `yaml:"means"`
	Not      string           `yaml:"not"`
	Children Ordered[Meaning] `yaml:"children"`
	LeafOnly *bool            `yaml:"leaf_only"`
	Date     string           `yaml:"date"`
}

func (m *Meaning) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind == yaml.ScalarNode {
		return n.Decode(&m.Means)
	}
	if err := strict(n, "a definition", "means", "not", "children", "leaf_only", "date"); err != nil {
		return err
	}
	type plain Meaning
	if err := n.Decode((*plain)(m)); err != nil {
		return err
	}
	if m.Means == "" {
		return fmt.Errorf("line %d: a definition mapping needs `means:`", n.Line)
	}
	return nil
}

// isMeaning tells a `{means, not, date}` definition from a vocabulary group, which is
// also a mapping: a definition is the mapping with a `means`, `not` or `date` key, so
// none of them can be a value name inside a group.
func isMeaning(n *yaml.Node) bool {
	if n.Kind != yaml.MappingNode {
		return true
	}
	for i := 0; i < len(n.Content); i += 2 {
		if k := n.Content[i].Value; k == "means" || k == "not" || k == "date" {
			return true
		}
	}
	return false
}

// Field is a field spec, or a key of an object field's `schema:` or a list's `items:`.
type Field struct {
	Name        string           `yaml:"-"`
	Value       string           `yaml:"value"` // a type name or an `a|b` union; empty checks nothing
	Guidance    string           `yaml:"guidance"`
	Definitions Ordered[Meaning] `yaml:"definitions"`
	Vocabulary  string           `yaml:"vocabulary"`
	Dynamic     bool             `yaml:"dynamic"`
	Schema      Ordered[*Field]  `yaml:"schema"`         // keys of a `value: object`, or of each value of a `value: map`
	Items       Ordered[*Field]  `yaml:"items"`          // keys of each mapping in a `value: list`
	Reference   string           `yaml:"reference"`      // a directory of pages, `<dir>/*`, a YAML file whose top-level keys are the values, or a YAML glob such as `repos/*/*.yaml`, whose matched files' paths below the glob's root, extension removed, are the values
	RefType     string           `yaml:"reference_type"` // the `type:` a referenced page must declare
	Members     string           `yaml:"members"`        // a list field of the referenced page; `<slug>::<member>` is a value when the page lists the member there
	Pattern     string           `yaml:"pattern"`        // a regular expression every scalar value matches
	Key         *Field           `yaml:"key"`            // a `value: map`'s keys
	Values      *Field           `yaml:"values"`         // a `value: map`'s values, when they are not mappings with a `schema:`
	Required    bool             `yaml:"required"`       // nested keys only
	AppliesTo   []string         `yaml:"applies_to"`     // singletons only
	Excludes    string           `yaml:"excludes"`       // a field whose value this one never repeats
	LeafOnly    bool             `yaml:"leaf_only"`      // with nested `children:` definitions, only a path to a leaf is a value
	defs        []Def
	re          *regexp.Regexp
}

func (f *Field) UnmarshalYAML(n *yaml.Node) error {
	if err := strict(n, "a field", "value", "guidance", "definitions", "vocabulary", "dynamic",
		"schema", "items", "reference", "reference_type", "members", "pattern", "key", "values", "required", "applies_to", "excludes", "leaf_only"); err != nil {
		return err
	}
	type plain Field
	if err := n.Decode((*plain)(f)); err != nil {
		return err
	}
	for i, name := range f.Schema.Keys {
		f.Schema.Vals[i].Name = name
	}
	for i, name := range f.Items.Keys {
		f.Items.Vals[i].Name = name
	}
	return nil
}

// Nested is the key block of an object field, of each value of a map, or of a
// list's items. A union with `object` or `map` and a `schema:` gives the schema.
func (f *Field) Nested() []*Field {
	if f.MappingAs() != "" {
		return f.Schema.Vals
	}
	return f.Items.Vals
}

// MappingAs is how a mapping in this field is read: "object", "map", or "" when the
// field has no mapping form. In a union only a `schema:` gives one, and `object` wins
// over `map`.
func (f *Field) MappingAs() string {
	for _, kind := range []string{"object", "map"} {
		if f.Value == kind || (len(f.Schema.Vals) > 0 && value.Allows(f.Value, kind)) {
			return kind
		}
	}
	return ""
}

// Enum is the field's allowed values: its definitions, or its vocabulary's. Nil when
// the field is free, dynamic, or a reference.
func (f *Field) Enum() []Def {
	if f.Dynamic {
		return nil
	}
	return f.defs
}

// Selectable is the allowed values: Enum without the layers of a `children:` tree
// that are not values by themselves.
func (f *Field) Selectable() []Def {
	var out []Def
	for _, d := range f.Enum() {
		if !d.Layer {
			out = append(out, d)
		}
	}
	return out
}

// Matches is true when the field has no pattern or text matches it.
func (f *Field) Matches(text string) bool {
	return f.re == nil || f.re.MatchString(text)
}

// bind resolves a field's allowed values, for it and every nested key.
func (s *Schema) bind(f *Field, where string) error {
	if f.Value != "" {
		for _, alt := range strings.Split(f.Value, "|") {
			if !slices.Contains(value.Types, strings.TrimSpace(alt)) {
				return errf("%s: field `%s` has `value: %s`; it takes %s, alone or joined with `|`.",
					where, f.Name, f.Value, strings.Join(value.Types, ", "))
			}
		}
	}
	if f.Pattern != "" {
		re, err := regexp.Compile(f.Pattern)
		if err != nil {
			return errf("%s: field `%s` has a pattern that does not compile: %v", where, f.Name, err)
		}
		f.re = re
	}
	if f.RefType != "" && (f.Reference == "" || IsYAMLPath(f.Reference)) {
		return errf("%s: field `%s` has `reference_type:`, which goes with a `reference:` to pages; "+
			"a YAML file's keys have no type.", where, f.Name)
	}
	if f.Members != "" && (f.Reference == "" || IsYAMLPath(f.Reference)) {
		return errf("%s: field `%s` has `members:`, which goes with a `reference:` to pages; "+
			"a YAML file's keys have no frontmatter to read members from, and without a `reference:` there is no page.", where, f.Name)
	}
	if (f.Key != nil || f.Values != nil) && f.Value != "map" {
		return errf("%s: field `%s` has `key:` or `values:`, which go with `value: map`.", where, f.Name)
	}
	if len(f.Schema.Keys) > 0 && !value.Allows(f.Value, "object") && !value.Allows(f.Value, "map") {
		return errf("%s: field `%s` has `schema:`, which goes with `value: object` or `value: map`, alone or in a union.", where, f.Name)
	}
	if f.Values != nil && len(f.Schema.Keys) > 0 {
		return errf("%s: field `%s` has both `values:` and `schema:`. A map's values are one or the other.", where, f.Name)
	}
	if f.Vocabulary != "" {
		if len(f.Definitions.Keys) > 0 {
			return errf("%s: field `%s` has both `definitions:` and `vocabulary:`. Keep one list.", where, f.Name)
		}
		v, ok := s.Vocabularies[f.Vocabulary]
		if !ok {
			return errf("%s: field `%s` names vocabulary `%s`, and vocabularies/%s.yaml does not exist.",
				where, f.Name, f.Vocabulary, f.Vocabulary)
		}
		f.defs = v.Defs
	}
	tree := false
	var flatten func(prefix string, o Ordered[Meaning]) error
	flatten = func(prefix string, o Ordered[Meaning]) error {
		for i, k := range o.Keys {
			m := o.Vals[i]
			key := prefix + k
			if k == "" {
				return errf("%s: field `%s` has an empty definition key.", where, f.Name)
			}
			if strings.Contains(k, "::") {
				return errf("%s: field `%s` has a definition `%s` containing `::`, which separates the layers of a path.", where, f.Name, k)
			}
			if m.Date != "" {
				return errf("%s: field `%s` has `date:` on `%s`. Only a vocabulary definition takes it, in a vocabulary with `requires_date: true`.", where, f.Name, key)
			}
			kids := len(m.Children.Keys) > 0
			if m.LeafOnly != nil && !kids {
				return errf("%s: field `%s` has `leaf_only:` on `%s`, which has no `children:`.", where, f.Name, key)
			}
			leaf := f.LeafOnly
			if m.LeafOnly != nil {
				leaf = *m.LeafOnly
			}
			tree = tree || kids
			f.defs = append(f.defs, Def{Key: key, Means: m.Means, Not: m.Not, Layer: kids && leaf})
			if err := flatten(key+"::", m.Children); err != nil {
				return err
			}
		}
		return nil
	}
	if err := flatten("", f.Definitions); err != nil {
		return err
	}
	if f.LeafOnly && !tree {
		return errf("%s: field `%s` has `leaf_only:`, which goes with `children:` in its `definitions:`.", where, f.Name)
	}
	if f.Key != nil {
		f.Key.Name = "key"
	}
	if f.Values != nil {
		f.Values.Name = "values"
	}
	for _, sub := range append(append([]*Field(nil), f.Schema.Vals...), f.Items.Vals...) {
		if err := s.bind(sub, where+": "+f.Name); err != nil {
			return err
		}
	}
	for _, sub := range []*Field{f.Key, f.Values} {
		if sub == nil {
			continue
		}
		if err := s.bind(sub, where+": "+f.Name); err != nil {
			return err
		}
	}
	return nil
}
