// Package schema loads a taxonomy directory.
//
//	../.taxidermist.yaml the config, beside the folder: the roots the schema governs, how it
//	                     treats doctypes it has no file for, the folders whose names must be
//	                     vocabulary values, and where the generated docs go
//	exempt.yaml          declared grandfathering: a path glob and the fields it may omit
//	traits.yaml          field bundles a doctype composes
//	singletons.yaml      shared fields that form no bundle, each naming its doctypes
//	vocabularies/*.yaml  value lists shared by fields on several doctypes
//	types/<slug>.yaml    one file per doctype: its traits, field set and own fields
//
// A field's `definitions` keys are its allowed values. There is no second list, so a
// value cannot exist until someone has written down what it means.
package schema

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"go.yaml.in/yaml/v3"
)

type Schema struct {
	Dir          string // the taxonomy directory
	Base         string // the config's folder: roots, references, exemptions and `docs:` resolve against it
	ConfigFile   string // the config file's name, for messages
	Legacy       bool   // the config is the old <Dir>/scope.yaml
	DocsDir      string // where `docs` writes the generated pages; <Dir>/format unless the config says
	Roots        []string
	Ungoverned   string // "error" or "report"
	Invocation   string // how this repo runs taxidermist, with `{command}` where the subcommand goes
	Segments     []*Segment
	Types        map[string]*Type
	Traits       []*Trait
	Singletons   []*Singleton
	Vocabularies map[string]*Vocabulary
	Exempt       []Exemption
	Owners       map[string]map[string]bool // field -> doctypes that declare it
}

// Command is how a reader of the generated pages runs one taxidermist subcommand in
// this repo, from the config's `invocation:`.
func (s *Schema) Command(sub string) string {
	return strings.Replace(s.Invocation, "{command}", sub, 1)
}

// Doctypes returns the doctype names, sorted.
func (s *Schema) Doctypes() []string {
	out := make([]string, 0, len(s.Types))
	for d := range s.Types {
		out = append(out, d)
	}
	sort.Strings(out)
	return out
}

// Error is a fault in the schema itself; nothing can be checked until it is fixed.
type Error struct{ Msg string }

func (e *Error) Error() string { return "taxonomy: " + e.Msg }

func errf(format string, a ...any) error { return &Error{fmt.Sprintf(format, a...)} }

// Load reads a schema. With dir set, the config is `.taxidermist.yaml` in dir's parent.
// With dir empty, it is `.taxidermist.yaml` in the working directory, and its `taxonomy:`
// names the folder. Either way a `scope.yaml` inside the folder is read when there is no
// `.taxidermist.yaml`, and Schema.Legacy says so.
func Load(dir string) (*Schema, error) {
	w, err := locate(dir)
	if err != nil {
		return nil, err
	}
	s := &Schema{
		Dir: w.dir, Base: filepath.Dir(w.config), ConfigFile: filepath.Base(w.config), Legacy: w.legacy,
		Types: map[string]*Type{}, Vocabularies: map[string]*Vocabulary{},
		Owners: map[string]map[string]bool{},
	}
	if w.legacy {
		s.Base = filepath.Dir(w.dir)
	}
	segments, err := s.loadConfig(w)
	if err != nil {
		return nil, err
	}
	if err := s.checkDocsDir(); err != nil {
		return nil, err
	}
	// Each step may use what the steps before it loaded: segments and fields bind to
	// vocabularies, types compose traits and singletons, and a vocabulary's source
	// must be governed by a type.
	steps := []func() error{
		s.loadExempt,
		s.loadVocabularies,
		func() error { return s.loadSegments(segments) },
		s.loadTraits,
		s.loadSingletons,
		s.loadTypes,
		s.buildTrees,
		s.checkReferenceTypes,
		s.checkSources,
	}
	for _, step := range steps {
		if err := step(); err != nil {
			return nil, err
		}
	}
	return s, nil
}

// checkReferenceTypes rejects a `reference_type:` that names no markdown doctype,
// which no page could ever satisfy.
func (s *Schema) checkReferenceTypes() error {
	var walk func(f *field, where string) error
	walk = func(f *field, where string) error {
		if f == nil {
			return nil
		}
		if f.RefType != "" {
			if t := s.Types[f.RefType]; t == nil || t.IsYAML() {
				return errf("%s: field `%s` has `reference_type: %s`, which is no page doctype. Known: %s.",
					where, f.Name, f.RefType, strings.Join(s.PageDoctypes(), ", "))
			}
		}
		for _, sub := range append(append([]*field{f.Key, f.Values}, f.Schema.Vals...), f.Items.Vals...) {
			if err := walk(sub, where+": "+f.Name); err != nil {
				return err
			}
		}
		return nil
	}
	for _, single := range s.Singletons {
		if err := walk(single.spec, "singletons.yaml"); err != nil {
			return err
		}
	}
	for _, tr := range s.Traits {
		for _, f := range tr.specs {
			if err := walk(f, "traits.yaml: "+tr.Name); err != nil {
				return err
			}
		}
	}
	for _, dt := range s.Doctypes() {
		t := s.Types[dt]
		for _, f := range append([]*field{t.file.Key, t.file.Values}, t.file.Fields.Vals...) {
			if err := walk(f, "types/"+t.Slug+".yaml"); err != nil {
				return err
			}
		}
	}
	return nil
}

// VocabularyNames returns the vocabulary names, sorted.
func (s *Schema) VocabularyNames() []string {
	out := make([]string, 0, len(s.Vocabularies))
	for v := range s.Vocabularies {
		out = append(out, v)
	}
	sort.Strings(out)
	return out
}

// HasYAML is true when some doctype governs YAML files. Until one does, a YAML file
// under a governed root is not taxidermist's business.
func (s *Schema) HasYAML() bool {
	for _, t := range s.Types {
		if t.IsYAML() {
			return true
		}
	}
	return false
}

// TypesOf returns the doctypes that claim the YAML file rel, a slash path relative to
// Base, sorted by doctype. It is the one place a file's type is resolved: every doctype
// whose `files:` glob matches competes, and a glob with a literal segment beats one
// with a wildcard in the same place, compared segment by segment from the left. So
// `repos/*/org.yaml` beats `repos/*/*.yaml` for repos/bus/org.yaml. More than one
// result means no match beats the others, which callers report as a fault. The result
// holds every match that no other match beats, so it does not depend on doctype order.
func (s *Schema) TypesOf(rel string) []*Type {
	var matches, out []*Type
	for _, dt := range s.Doctypes() {
		if t := s.Types[dt]; t.IsYAML() && Fnmatch(rel, t.Files) {
			matches = append(matches, t)
		}
	}
	for _, t := range matches {
		beaten := false
		for _, o := range matches {
			beaten = beaten || moreSpecific(o.Files, t.Files) > 0
		}
		if !beaten {
			out = append(out, t)
		}
	}
	return out
}

// moreSpecific is 1 when glob a beats b, -1 when b beats a and 0 when neither does. The
// first segment, from the left, where exactly one glob is literal decides. Only the
// segments both globs have are compared, so a glob that runs out first ties.
func moreSpecific(a, b string) int {
	as, bs := strings.Split(a, "/"), strings.Split(b, "/")
	for i := 0; i < len(as) && i < len(bs); i++ {
		la, lb := !strings.ContainsAny(as[i], "*?["), !strings.ContainsAny(bs[i], "*?[")
		switch {
		case la && !lb:
			return 1
		case lb && !la:
			return -1
		}
	}
	return 0
}

// PageDoctypes are the doctypes a markdown page's `type:` may name, sorted.
func (s *Schema) PageDoctypes() []string {
	var out []string
	for _, dt := range s.Doctypes() {
		if !s.Types[dt].IsYAML() {
			out = append(out, dt)
		}
	}
	return out
}

// Globs lists every YAML doctype's `files:`, in doctype order.
func (s *Schema) Globs() []string {
	var out []string
	for _, dt := range s.Doctypes() {
		if t := s.Types[dt]; t.IsYAML() {
			out = append(out, t.Files)
		}
	}
	return out
}

// IsYAMLPath is true for a .yaml or .yml path, a glob such as `repos/*/*.yaml` included.
func IsYAMLPath(p string) bool {
	return strings.HasSuffix(p, ".yaml") || strings.HasSuffix(p, ".yml")
}

// IsYAMLGlob is true for a YAML path with a wildcard in it. A `reference:` to one
// takes a value per matched file, not per key.
func IsYAMLGlob(p string) bool {
	return IsYAMLPath(p) && strings.ContainsAny(p, "*?[")
}

// GlobRoot splits a glob into the directory before its first wildcard segment and
// the rest, so `repos/*/*.yaml` gives `repos` and `*/*.yaml`.
func GlobRoot(glob string) (root, rest string) {
	segs := strings.Split(glob, "/")
	for i, s := range segs {
		if strings.ContainsAny(s, "*?[") {
			return strings.Join(segs[:i], "/"), strings.Join(segs[i:], "/")
		}
	}
	return glob, ""
}

// readStrict is read for a file whose top level takes only these keys.
func readStrict(dir, rel string, out any, keys ...string) error {
	var doc yaml.Node
	if err := read(dir, rel, &doc); err != nil {
		return err
	}
	if len(doc.Content) == 0 || doc.Content[0].ShortTag() == "!!null" {
		return nil
	}
	if err := strict(doc.Content[0], "the file", keys...); err != nil {
		return errf("%s: %v", rel, err)
	}
	if err := doc.Decode(out); err != nil {
		return errf("%s: %v", rel, err)
	}
	return nil
}

// read decodes one schema file. A missing file is empty.
func read(dir, rel string, out any) error {
	raw, err := os.ReadFile(filepath.Join(dir, rel))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := yaml.Unmarshal(raw, out); err != nil {
		return errf("%s: %v", rel, err)
	}
	return nil
}
