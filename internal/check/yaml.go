package check

import (
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/jvanmelckebeke/taxidermist/internal/spec"
	"github.com/jvanmelckebeke/taxidermist/internal/value"
)

// YAML files no doctype's `files:` matches are tallied under this name when
// the config says `ungoverned: report`, since they have no doctype to tally under.
const NoFilesMatch = "<yaml>"

// yamlFile checks a YAML file against the one doctype whose `files:` glob matches
// its path, holding the whole document against the root of the doctype's tree.
func (c *Checker) yamlFile(path string, raw []byte, r *Result, add adder) {
	rel := c.rel(path)
	types := c.S.TypesOf(rel)
	switch {
	case len(types) == 0:
		// Like a page with no frontmatter, a YAML file no `files:` claims says nothing
		// the schema could check, so it is never a fault. Report mode still lists it.
		if c.S.Ungoverned == "report" {
			r.Ungoverned[NoFilesMatch] = append(r.Ungoverned[NoFilesMatch], path)
		}
		return
	case len(types) > 1:
		var names []string
		for _, t := range types {
			names = append(names, "types/"+t.Slug+".yaml")
		}
		add("value", "<file>", nil, "matched by the `files:` of "+joinAnd(names)+"; they are equally specific, and a file has one doctype")
		return
	}
	t := types[0]
	if !utf8.Valid(raw) {
		add("parse", "<file>", nil, "the file is not UTF-8")
		return
	}
	doc, repeats, err := value.Decode(raw)
	if err != nil {
		add("parse", "<file>", nil, "the file does not parse, so every reader of it fails: "+firstLine(err.Error()))
		return
	}
	for _, r := range repeats {
		add("parse", r.Path, nil, "the key is defined on line "+strconv.Itoa(r.First)+" and again on line "+
			strconv.Itoa(r.Again)+", so a reader either fails or drops one of the two")
	}
	if doc != nil && !kindFits(doc, t.Root) {
		add("type", "<file>", nil, "the top level is "+kindName(doc)+"; the doctype wants "+wanted(t.Root))
		return
	}
	// An empty file is still a mapping of fields, with all of them missing.
	if doc == nil && t.Root.Fields == nil {
		return
	}
	walker{c: c, add: add, skip: c.exemptions(path)}.value("", doc, t.Root)
}

// kindFits is true when a document is the kind the root of a tree holds.
func kindFits(doc any, root *spec.Spec) bool {
	if root.List != nil {
		_, ok := doc.([]any)
		return ok
	}
	_, ok := doc.(*value.Mapping)
	return ok
}

func wanted(root *spec.Spec) string {
	switch {
	case root.Map != nil:
		return "a mapping of entries (`shape: map`)"
	case root.List != nil:
		return "a list of items (`shape: list`)"
	}
	return "a mapping of fields"
}

func kindName(v any) string {
	switch v.(type) {
	case *value.Mapping:
		return "a mapping"
	case []any:
		return "a list"
	}
	return "a " + value.TypeName(v)
}

// rel is a path relative to the taxonomy's parent, with slashes.
func (c *Checker) rel(path string) string {
	rel, err := filepath.Rel(c.S.Base, path)
	if err != nil {
		return path
	}
	return filepath.ToSlash(rel)
}

func joinAnd(xs []string) string {
	if len(xs) < 2 {
		return strings.Join(xs, "")
	}
	return strings.Join(xs[:len(xs)-1], ", ") + " and " + xs[len(xs)-1]
}
