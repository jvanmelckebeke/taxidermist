package schema

import (
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/jvanmelckebeke/taxidermist/internal/spec"
	"go.yaml.in/yaml/v3"
)

// Type is one doctype.
type Type struct {
	Doctype     string // the literal `type:` value
	Slug        string // the file stem, used for the format page name
	Traits      []string
	Required    []string
	Optional    []string
	Own         []string   // the fields the type file itself defines
	Conditional []string   // the fields `required_when` names, in its order
	Directory   string     // where its pages live; `{field}` fills from the page
	Path        string     // the page's path without `.md`, a template; sets Directory and Stem
	SlugScope   string     // where a slug must be unique: prefix or directory
	Stem        string     // the filename part of Path, which a page's stem must equal once filled
	Files       string     // a path glob naming the YAML files of this doctype
	Root        *spec.Spec // what a page's frontmatter or a YAML file's top level must be
	file        *typeFile
}

// DoctypeFields is the level of the tree that holds the doctype's own fields: a whole
// file, or each entry or item of one. Nil when each entry is one value.
func (t *Type) DoctypeFields() *spec.Fields {
	r := t.Root
	switch {
	case r.Map != nil:
		r = r.Map.Value
	case r.List != nil:
		r = r.List
	}
	if r.Fields == nil || r.Fields.Of == "" {
		return nil
	}
	return r.Fields
}

// condition makes a field required when every listed field has the listed value.
type condition struct {
	Field string
	When  Ordered[any]
}

// typeFile is a types/<slug>.yaml as written.
type typeFile struct {
	Doctype      string          `yaml:"type"` // defaults to the slug
	Traits       []string        `yaml:"traits"`
	Required     []string        `yaml:"required"`
	Optional     []string        `yaml:"optional"`
	RequiredWhen []condition     `yaml:"-"`
	Directory    string          `yaml:"directory"`
	Path         string          `yaml:"path"`
	SlugScope    string          `yaml:"slug_scope"`
	Files        string          `yaml:"files"`
	Shape        string          `yaml:"shape"`  // a YAML file's top level: fields, map or list
	Key          *field          `yaml:"key"`    // `shape: map` only: what each top-level key must be
	Values       *field          `yaml:"values"` // `shape: map` only: what each entry is, when it is not a field set
	Fields       Ordered[*field] `yaml:"fields"`

	stem     string
	resolved map[string]*field // own fields, then singletons, then traits
}

func (t *typeFile) UnmarshalYAML(n *yaml.Node) error {
	if err := strict(n, "a type file", "type", "traits", "required", "optional", "required_when", "directory", "path", "slug_scope", "files", "shape", "key", "values", "fields"); err != nil {
		return err
	}
	type plain typeFile
	var raw struct {
		plain        `yaml:",inline"`
		RequiredWhen Ordered[Ordered[any]] `yaml:"required_when"`
	}
	if err := n.Decode(&raw); err != nil {
		return err
	}
	*t = typeFile(raw.plain)
	for i, f := range raw.RequiredWhen.Keys {
		if slices.Contains(raw.RequiredWhen.Keys[:i], f) {
			return fmt.Errorf("`required_when:` names `%s` twice; a field takes one condition", f)
		}
		t.RequiredWhen = append(t.RequiredWhen, condition{Field: f, When: raw.RequiredWhen.Vals[i]})
	}
	return nil
}

// Shapes are the values `shape:` takes. `fields` is the default.
var Shapes = []string{"fields", "map", "list"}

// SlugScopes are the values `slug_scope:` takes. `prefix` is the default.
var SlugScopes = []string{"prefix", "directory"}

// IsYAML is true for a doctype that governs plain YAML files rather than frontmatter.
func (t *Type) IsYAML() bool { return t.Files != "" }

// Declared is every field the doctype may carry.
func (t *Type) Declared() map[string]bool { return declared(t.Required, t.Optional) }

func declared(required, optional []string) map[string]bool {
	out := map[string]bool{}
	for _, n := range required {
		out[n] = true
	}
	for _, n := range optional {
		out[n] = true
	}
	return out
}

// loadTypes reads every types/<slug>.yaml.
func (s *Schema) loadTypes() error {
	files, _ := filepath.Glob(filepath.Join(s.Dir, "types", "*.yaml"))
	sort.Strings(files)
	for _, file := range files {
		if err := s.loadType(file); err != nil {
			return err
		}
	}
	return nil
}

func (s *Schema) loadType(file string) error {
	slug := strings.TrimSuffix(filepath.Base(file), ".yaml")
	rel := "types/" + filepath.Base(file)
	f := &typeFile{}
	if err := read(s.Dir, rel, f); err != nil {
		return err
	}
	if f.Doctype == "" {
		f.Doctype = slug
	}
	f.resolved = map[string]*field{}
	if other, dup := s.Types[f.Doctype]; dup {
		return errf("types/%s.yaml and %s both declare `type: %s`.", other.Slug, rel, f.Doctype)
	}
	if err := f.checkPath(rel); err != nil {
		return err
	}
	if err := f.checkDirectory(rel); err != nil {
		return err
	}
	if err := f.checkSlugScope(rel); err != nil {
		return err
	}
	if err := s.checkFiles(f, rel); err != nil {
		return err
	}
	for i, name := range f.Fields.Keys {
		own := f.Fields.Vals[i]
		own.Name = name
		if err := s.bind(own, rel); err != nil {
			return err
		}
	}

	if err := s.compose(f, rel); err != nil {
		return err
	}
	if err := f.checkValues(rel); err != nil {
		return err
	}
	t := &Type{
		Doctype: f.Doctype, Slug: slug, Traits: f.Traits, Required: f.Required, Optional: f.Optional,
		Own: f.Fields.Keys, Directory: f.Directory, Path: f.Path, SlugScope: f.SlugScope, Stem: f.stem,
		Files: f.Files, file: f,
	}
	for _, c := range f.RequiredWhen {
		t.Conditional = append(t.Conditional, c.Field)
	}
	s.Types[t.Doctype] = t
	return nil
}

// compose resolves every field the doctype carries: its traits' fields, then the
// singletons that apply to it, then its own, each later one winning.
func (s *Schema) compose(t *typeFile, rel string) error {
	allowed := declared(t.Required, t.Optional)
	for _, name := range t.Traits {
		tr := s.Trait(name)
		if tr == nil {
			var known []string
			for _, x := range s.Traits {
				known = append(known, x.Name)
			}
			return errf("%s composes unknown trait `%s`. traits.yaml has %s.", rel, name, strings.Join(known, ", "))
		}
		var missing []string
		for _, f := range tr.specs {
			if !allowed[f.Name] {
				missing = append(missing, f.Name)
			}
		}
		if len(missing) > 0 {
			sort.Strings(missing)
			return errf("%s composes trait `%s` but never allows %s. List them in required or optional, "+
				"or drop the trait: a trait list that omits its own fields cannot be trusted to mean what it says.",
				rel, name, strings.Join(missing, ", "))
		}
		for _, f := range tr.specs {
			t.resolved[f.Name] = f
			s.own(f.Name, t.Doctype)
		}
	}
	for _, single := range s.Singletons {
		for _, d := range single.AppliesTo {
			if d == t.Doctype {
				f := single.spec
				t.resolved[f.Name] = f
				s.own(f.Name, t.Doctype)
			}
		}
	}
	for _, f := range t.Fields.Vals {
		t.resolved[f.Name] = f
		s.own(f.Name, t.Doctype)
	}
	return nil
}

// Placeholder is a `{field}` in a type's `directory:`.
var Placeholder = regexp.MustCompile(`\{(\w+)\}`)

// DirectoryPrefix is the part of a `directory:` pattern before its first placeholder,
// the folder under which a page's slug must be unique. Empty when the pattern opens
// with a placeholder.
func DirectoryPrefix(pattern string) string {
	var fixed []string
	for _, part := range strings.Split(pattern, "/") {
		if Placeholder.MatchString(part) {
			break
		}
		fixed = append(fixed, part)
	}
	return strings.Join(fixed, "/")
}

// checkDirectory rejects a `directory:` placeholder naming a field the doctype never
// carries, which would otherwise drop out of the path and check nothing.
func (t *typeFile) checkDirectory(rel string) error {
	if t.Directory == "" {
		return nil
	}
	if strings.HasPrefix(t.Directory, "/") || strings.ContainsAny(t.Directory, "*?[") {
		return errf("%s: `directory: %s` must be a relative path with no wildcard.", rel, t.Directory)
	}
	key, pattern := "directory", t.Directory
	if t.Path != "" {
		key, pattern = "path", t.Path
	}
	allowed := declared(t.Required, t.Optional)
	for _, c := range t.RequiredWhen {
		allowed[c.Field] = true
	}
	for _, m := range Placeholder.FindAllStringSubmatch(pattern, -1) {
		if !allowed[m[1]] {
			return errf("%s: `%s: %s` fills `{%s}` from a field the doctype does not declare.", rel, key, pattern, m[1])
		}
	}
	return nil
}

// checkSlugScope rejects a `slug_scope:` outside its values, or on a doctype with no
// folder to scope it to.
func (t *typeFile) checkSlugScope(rel string) error {
	if t.SlugScope == "" {
		t.SlugScope = "prefix"
		return nil
	}
	if !slices.Contains(SlugScopes, t.SlugScope) {
		return errf("%s: `slug_scope: %s`; it takes %s.", rel, t.SlugScope, strings.Join(SlugScopes, ", "))
	}
	if t.Directory == "" {
		return errf("%s: `slug_scope:` scopes the slug check of `directory:` or `path:`; this doctype sets neither.", rel)
	}
	return nil
}

// checkPath splits a `path:` template into the directory rule and the stem template.
// The stem may only name fields the page must carry, since an absent one would leave
// the filename unchecked.
func (t *typeFile) checkPath(rel string) error {
	if t.Path == "" {
		return nil
	}
	if t.Directory != "" {
		return errf("%s: `path:` already names the directory; drop `directory:`.", rel)
	}
	if t.Files != "" {
		return errf("%s: `path:` places markdown pages; a YAML doctype's place is its `files:` glob.", rel)
	}
	if strings.HasPrefix(t.Path, "/") || strings.ContainsAny(t.Path, "*?[") {
		return errf("%s: `path: %s` must be a relative path with no wildcard.", rel, t.Path)
	}
	if strings.HasSuffix(t.Path, ".md") {
		return errf("%s: `path: %s` names the page without its `.md`.", rel, t.Path)
	}
	dir, stem := "", t.Path
	if i := strings.LastIndex(t.Path, "/"); i >= 0 {
		dir, stem = t.Path[:i], t.Path[i+1:]
	}
	if stem == "" {
		return errf("%s: `path: %s` ends in a folder; it needs a filename part.", rel, t.Path)
	}
	required := map[string]bool{}
	for _, n := range t.Required {
		required[n] = true
	}
	for _, c := range t.RequiredWhen {
		required[c.Field] = true
	}
	for _, m := range Placeholder.FindAllStringSubmatch(stem, -1) {
		if !required[m[1]] {
			return errf("%s: `path: %s` fills `{%s}` in the filename from a field that is not required. "+
				"An absent field would leave the filename unchecked.", rel, t.Path, m[1])
		}
	}
	t.Directory, t.stem = dir, stem
	return nil
}

// checkFiles validates the keys that only a YAML doctype takes.
func (s *Schema) checkFiles(t *typeFile, rel string) error {
	if t.Files == "" {
		if t.Shape != "" || t.Key != nil || t.Values != nil {
			return errf("%s: `shape:`, `key:` and `values:` go with `files:`; a markdown doctype's shape is its frontmatter.", rel)
		}
		return nil
	}
	if strings.HasPrefix(t.Files, "/") || slices.Contains(strings.Split(t.Files, "/"), "..") {
		return errf("%s: `files: %s` must be a path glob relative to %s, inside it.", rel, t.Files, Display(s.Base))
	}
	if t.Directory != "" {
		return errf("%s: `directory:` places markdown pages; a YAML doctype's place is its `files:` glob.", rel)
	}
	if t.Shape == "" {
		t.Shape = "fields"
	}
	if !slices.Contains(Shapes, t.Shape) {
		return errf("%s: `shape: %s`; it takes %s.", rel, t.Shape, strings.Join(Shapes, ", "))
	}
	if t.Key != nil {
		if t.Shape != "map" {
			return errf("%s: `key:` describes the entry names of `shape: map`, and this type is `shape: %s`.", rel, t.Shape)
		}
		t.Key.Name = "key"
		if err := s.bind(t.Key, rel); err != nil {
			return err
		}
	}
	if t.Values != nil {
		if t.Shape != "map" {
			return errf("%s: `values:` describes the entries of `shape: map`, and this type is `shape: %s`.", rel, t.Shape)
		}
		if t.Values.Excludes != "" {
			return errf("%s: `values:` has `excludes:`, but an entry is one value and has no other field to repeat.", rel)
		}
		t.Values.Name = "values"
		if err := s.bind(t.Values, rel); err != nil {
			return err
		}
	}
	return nil
}

// checkValues rejects `values:` beside anything that gives the doctype fields,
// which an entry that is one value cannot carry.
func (t *typeFile) checkValues(rel string) error {
	if t.Values == nil {
		return nil
	}
	var both []string
	for _, k := range []struct {
		key string
		set bool
	}{
		{"traits", len(t.Traits) > 0},
		{"required", len(t.Required) > 0},
		{"optional", len(t.Optional) > 0},
		{"required_when", len(t.RequiredWhen) > 0},
		{"fields", len(t.Fields.Keys) > 0},
	} {
		if k.set {
			both = append(both, "`"+k.key+":`")
		}
	}
	// What is left can only come from a singleton's `applies_to`.
	if len(both) == 0 && len(t.resolved) > 0 {
		both = append(both, "a field of singletons.yaml that applies to it")
	}
	if len(both) > 0 {
		return errf("%s: `values:` makes each entry one value, so the type takes no fields, but it has %s. "+
			"Drop `values:` if the entries are mappings of fields.", rel, strings.Join(both, ", "))
	}
	return nil
}

func (s *Schema) own(field, doctype string) {
	if s.Owners[field] == nil {
		s.Owners[field] = map[string]bool{}
	}
	s.Owners[field][doctype] = true
}
