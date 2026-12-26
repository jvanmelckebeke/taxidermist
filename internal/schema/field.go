package schema

import (
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/jvanmelckebeke/taxidermist/internal/spec"
	"github.com/jvanmelckebeke/taxidermist/internal/value"
	"go.yaml.in/yaml/v3"
)

// Def is one allowed value and what it means.
type Def = spec.Def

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
// optional `not:` that says what the value is not for.
type Meaning struct {
	Means string `yaml:"means"`
	Not   string `yaml:"not"`
	Date  string `yaml:"date"`
}

// The keys 1.0 dropped, and what to write instead.
var dropped = map[string]string{
	"children":  "list each full path, such as `books::fiction`, as its own definition",
	"leaf_only": "list in `definitions:` only the full paths that are values",
}

func rejectDropped(n *yaml.Node) error {
	if n.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i < len(n.Content); i += 2 {
		k := n.Content[i]
		if instead, ok := dropped[k.Value]; ok {
			return fmt.Errorf("line %d: `%s:` was dropped in 1.0; %s", k.Line, k.Value, instead)
		}
	}
	return nil
}

func (m *Meaning) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind == yaml.ScalarNode {
		return n.Decode(&m.Means)
	}
	if err := rejectDropped(n); err != nil {
		return err
	}
	if err := strict(n, "a definition", "means", "not", "date"); err != nil {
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

// field is a field spec as written, or a key of an object field's `schema:` or a list's `items:`.
type field struct {
	Name        string           `yaml:"-"`
	Value       string           `yaml:"value"` // a type name or an `a|b` union; empty checks nothing
	Guidance    string           `yaml:"guidance"`
	Definitions Ordered[Meaning] `yaml:"definitions"`
	Vocabulary  string           `yaml:"vocabulary"`
	Dynamic     bool             `yaml:"dynamic"`
	Schema      Ordered[*field]  `yaml:"schema"`         // keys of a `value: object`, or of each value of a `value: map`
	Items       Ordered[*field]  `yaml:"items"`          // keys of each mapping in a `value: list`
	Reference   string           `yaml:"reference"`      // a directory of pages, `<dir>/*`, or a YAML glob such as `repos/*/*.yaml`, whose matched files' paths below the glob's root, extension removed, are the values
	RefType     string           `yaml:"reference_type"` // the `type:` a referenced page must declare
	Members     string           `yaml:"members"`        // a list field of the referenced page; `<slug>::<member>` is a value when the page lists the member there
	Pattern     string           `yaml:"pattern"`        // a regular expression every scalar value matches
	Key         *field           `yaml:"key"`            // a `value: map`'s keys
	Values      *field           `yaml:"values"`         // a `value: map`'s values, when they are not mappings with a `schema:`
	Required    bool             `yaml:"required"`       // nested keys only
	AppliesTo   []string         `yaml:"applies_to"`     // singletons only
	Excludes    string           `yaml:"excludes"`       // a field whose value this one never repeats
	written     []string         // the keys the file writes, in its order
	defs        []Def
	re          *regexp.Regexp
}

func (f *field) UnmarshalYAML(n *yaml.Node) error {
	if err := rejectDropped(n); err != nil {
		return err
	}
	if err := strict(n, "a field", ruleNames()...); err != nil {
		return err
	}
	type plain field
	if err := n.Decode((*plain)(f)); err != nil {
		return err
	}
	for i := 0; i < len(n.Content); i += 2 {
		f.written = append(f.written, n.Content[i].Value)
	}
	for i, name := range f.Schema.Keys {
		f.Schema.Vals[i].Name = name
	}
	for i, name := range f.Items.Keys {
		f.Items.Vals[i].Name = name
	}
	return nil
}

// mappingAs is how a mapping in this field is read: "object", "map", or "" when the
// field has no mapping form. In a union only a `schema:` gives one, and `object` wins
// over `map`.
func (f *field) mappingAs() string {
	for _, kind := range []string{"object", "map"} {
		if f.Value == kind || (len(f.Schema.Vals) > 0 && value.Allows(f.Value, kind)) {
			return kind
		}
	}
	return ""
}

// enum is the field's allowed values: its definitions, or its vocabulary's. Nil when
// the field is free, dynamic, or a reference.
func (f *field) enum() []Def {
	if f.Dynamic {
		return nil
	}
	return f.defs
}

// bind resolves a field's allowed values, for it and every nested key.
func (s *Schema) bind(f *field, at place, where string) error {
	if f.Value != "" {
		for _, alt := range strings.Split(f.Value, "|") {
			if !slices.Contains(value.Types, strings.TrimSpace(alt)) {
				return errf("%s: field `%s` has `value: %s`; it takes %s, alone or joined with `|`.",
					where, f.Name, f.Value, strings.Join(value.Types, ", "))
			}
		}
	}
	if err := f.checkPlace(at, where); err != nil {
		return err
	}
	if f.Pattern != "" {
		re, err := regexp.Compile(f.Pattern)
		if err != nil {
			return errf("%s: field `%s` has a pattern that does not compile: %v", where, f.Name, err)
		}
		f.re = re
	}
	if IsYAMLPath(f.Reference) && !IsYAMLGlob(f.Reference) {
		return errf("%s: field `%s` has `reference: %s`, and a reference to one YAML file was dropped in 1.0. "+
			"Name a vocabulary with `from: %s` under `vocabulary:`; a type with `files:` must govern that file.",
			where, f.Name, f.Reference, f.Reference)
	}
	if f.Reference != "" {
		for _, list := range []struct {
			key string
			set bool
		}{{"definitions", len(f.Definitions.Keys) > 0}, {"vocabulary", f.Vocabulary != ""}} {
			if list.set {
				return errf("%s: field `%s` has both `reference:` and `%s:`. The reference names the values, "+
					"so the list is never checked. Keep one.", where, f.Name, list.key)
			}
		}
	}
	if at == atMapKey && f.Value != "" && f.Value != "str" {
		return errf("%s: field `%s` has a `key:` with `value: %s`. A map's key is always a string, "+
			"so write `str` or leave `value:` out.", where, f.Name, f.Value)
	}
	if f.RefType != "" && (f.Reference == "" || IsYAMLGlob(f.Reference)) {
		return errf("%s: field `%s` has `reference_type:`, which goes with a `reference:` to pages; "+
			"a glob's files have no type.", where, f.Name)
	}
	if f.Members != "" && (f.Reference == "" || IsYAMLGlob(f.Reference)) {
		return errf("%s: field `%s` has `members:`, which goes with a `reference:` to pages; "+
			"a glob's files have no frontmatter to read members from, and without a `reference:` there is no page.", where, f.Name)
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
	for i, k := range f.Definitions.Keys {
		m := f.Definitions.Vals[i]
		if k == "" {
			return errf("%s: field `%s` has an empty definition key.", where, f.Name)
		}
		if m.Date != "" {
			return errf("%s: field `%s` has `date:` on `%s`. Only a vocabulary definition takes it, in a vocabulary with `requires_date: true`.", where, f.Name, k)
		}
		f.defs = append(f.defs, Def{Key: k, Means: m.Means, Not: m.Not})
	}
	if f.Key != nil {
		f.Key.Name = "key"
	}
	if f.Values != nil {
		f.Values.Name = "values"
	}
	for _, sub := range append(append([]*field(nil), f.Schema.Vals...), f.Items.Vals...) {
		if err := s.bind(sub, atNested, where+": "+f.Name); err != nil {
			return err
		}
	}
	for _, part := range []struct {
		at  place
		sub *field
	}{{atMapKey, f.Key}, {atMapValues, f.Values}} {
		if part.sub == nil {
			continue
		}
		if err := s.bind(part.sub, part.at, where+": "+f.Name); err != nil {
			return err
		}
	}
	return nil
}
