// Package spec is the tree a type file loads into: what one value must be, and what
// each value inside it must be. A markdown page's frontmatter and a YAML file's top
// level are both held against the root of a tree. It knows nothing about type files;
// internal/schema builds the trees.
package spec

import "regexp"

// Spec is what one value must be. A value picks its part by its own kind, so
// `str|object` has both a Scalar and Fields, and each is checked.
type Spec struct {
	Type     string // `value:` as written, for faults and format pages; empty takes any kind
	Guidance string
	Scalar   *Scalar
	List     *Spec   // what every item must be
	Map      *Map    // a spec has Map or Fields, never both
	Fields   *Fields // the keys of a mapping
}

// Map is a mapping whose keys are names rather than fields.
type Map struct {
	Key   *Spec // only its Scalar applies, since a key is always a string
	Value *Spec // nil when the values are not checked
}

// Fields is a mapping with a set of named keys.
type Fields struct {
	Of   string // the doctype, or empty for a nested mapping
	List []Field
}

// Field is one key of a Fields.
type Field struct {
	Name         string
	Spec         *Spec // nil when the doctype lists a field nothing describes
	Required     bool
	RequiredWhen []Match // every one must hold
	Excludes     string  // a sibling in the same Fields whose value this one never repeats
}

// Match is a sibling having a value, as YAML writes it.
type Match struct{ Field, Value string }

// Scalar is the rules on a value that is no list or mapping of its own.
type Scalar struct {
	Types   []string // empty takes any scalar
	Pattern *regexp.Regexp
	Values  *Values // definitions or a vocabulary
	Ref     *Reference
}

// Def is one allowed value and what it means.
type Def struct {
	Key   string
	Means string
	Not   string // what the value is not for, where a neighbour is easy to confuse with it
	Group string // the vocabulary group it sits under, if any
	Layer bool   // a layer of a `children:` tree that is not a value by itself
	Date  string // the ISO anchor date of a vocabulary definition, when its vocabulary has `requires_date:`
}

// Values is a closed list of values.
type Values struct {
	Vocabulary string // empty for definitions written on the field
	Defs       []Def
}

// Selectable is Defs without the layers that are not values by themselves.
func (v *Values) Selectable() []Def {
	var out []Def
	for _, d := range v.Defs {
		if !d.Layer {
			out = append(out, d)
		}
	}
	return out
}

// Form is what a reference's path names, and so where its values come from.
type Form int

const (
	Pages   Form = iota // the slugs of the pages under a directory, recursively
	Folders             // `<dir>/*`: the folders directly under dir that hold an index.md
	Files               // a YAML glob: each matched file's path below the glob's root
	Keys                // one YAML file: its top-level keys
)

// Reference is a value that must name something in the repo.
type Reference struct {
	Path    string // as written
	Form    Form
	Type    string // the `type:` a referenced page must declare
	Members string // a list field of the referenced page, for `<slug>::<member>`
}

// Walk calls visit for root and every spec under it, a parent before its parts. path
// is the steps from root: a key's name, `[]` for a list's items, and `<key>` and
// `<values>` for a map's keys and values.
func Walk(root *Spec, visit func(path []string, s *Spec)) {
	walk(nil, root, visit)
}

func walk(path []string, s *Spec, visit func([]string, *Spec)) {
	if s == nil {
		return
	}
	visit(path, s)
	down := func(step string, sub *Spec) {
		walk(append(path[:len(path):len(path)], step), sub, visit)
	}
	down("[]", s.List)
	if s.Map != nil {
		down("<key>", s.Map.Key)
		down("<values>", s.Map.Value)
	}
	if s.Fields != nil {
		for _, f := range s.Fields.List {
			down(f.Name, f.Spec)
		}
	}
}
