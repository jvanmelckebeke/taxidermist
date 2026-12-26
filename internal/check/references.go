package check

import (
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/jvanmelckebeke/taxidermist/internal/frontmatter"
	"github.com/jvanmelckebeke/taxidermist/internal/schema"
	"github.com/jvanmelckebeke/taxidermist/internal/spec"
	"github.com/jvanmelckebeke/taxidermist/internal/value"
)

// references checks that every value is one the reference names. For a directory that
// is the slug of a page anywhere under it, so `reference: collections` reaches every
// kind's subfolder. A `<dir>/*` reference names directories instead: the value is a folder
// directly under <dir> that holds an index.md, and the pages inside it are not values.
// A reference to a YAML file takes that file's top-level keys. A reference to a YAML
// glob, such as `repos/*/*.yaml`, takes one value per matched file: its path below the
// directory before the first wildcard, without the extension (`bus/key-proxy`). With `reference_type:`,
// only a page whose own `type:` is that doctype counts, read from index.md for `<dir>/*`.
func (c *Checker) references(label string, v any, ref *spec.Reference, add adder) {
	pages := c.pages(ref)
	dir := strings.TrimSuffix(ref.Path, "/*")
	shown := schema.Display(filepath.Join(c.S.Base, dir))
	for _, x := range each(v) {
		if x == nil {
			continue
		}
		slug, member, pointed := value.Text(x), "", false
		if ref.Members != "" && !pages[slug] {
			slug, member, pointed = strings.Cut(slug, "::")
		}
		if pages[slug] {
			if ref.Type != "" && !c.referenceType(label, slug, x, ref, add) {
				continue
			}
			if pointed {
				c.member(label, slug, member, x, ref, add)
			}
			continue
		}
		var why string
		switch ref.Form {
		case spec.Files:
			why = "not the path of a file matching " + schema.Display(filepath.Join(c.S.Base, ref.Path)) +
				", without its extension. The glob matches " + strconv.Itoa(len(pages)) + " files"
			add("value", label, x, why)
			continue
		case spec.Keys:
			why = "not a top-level key of " + shown
			if _, err := os.Stat(filepath.Join(c.S.Base, ref.Path)); err != nil {
				why += ", which does not exist"
			} else {
				why += ", which has " + strconv.Itoa(len(pages)) + " keys"
			}
			add("value", label, x, why)
			continue
		case spec.Folders:
			why = "no page at " + shown + "/" + slug + "/index.md"
		default:
			why = "no page at " + shown + "/" + slug + ".md"
		}
		noun := "pages"
		if ref.Form == spec.Folders {
			noun = "directories with an index.md"
		}
		if len(pages) > 0 {
			why += ". " + shown + "/ has " + strconv.Itoa(len(pages)) + " " + noun
		} else {
			why += ". " + shown + "/ holds no " + noun
		}
		add("value", label, x, why)
	}
}

// referenceType checks that a page the value names declares the field's
// `reference_type:`, and reports whether it does. Two pages may share a stem under
// the referenced directory, and one of the right type is enough.
func (c *Checker) referenceType(label, slug string, x any, ref *spec.Reference, add adder) bool {
	types := c.pageTypes(ref)[slug]
	if slices.Contains(types, ref.Type) {
		return true
	}
	var shown []string
	for _, t := range types {
		if t == "" {
			t = "no type"
		}
		shown = append(shown, "`"+t+"`")
	}
	add("value", label, x, "the page is "+strings.Join(shown, ", ")+"; this field takes only `"+ref.Type+"` pages")
	return false
}

// member checks the part of `<slug>::<member>` after the separator against what the
// page lists under the field's `members:`. Two pages may share a stem, and a member
// of either counts.
func (c *Checker) member(label, slug, member string, x any, ref *spec.Reference, add adder) {
	got := c.pageMembers(ref)[slug]
	if slices.Contains(got, member) {
		return
	}
	why := "`" + member + "` is not listed under `" + ref.Members + "` on page `" + slug + "`"
	if len(got) > 0 {
		why += ". It lists " + strings.Join(got, " · ")
	} else {
		why += ", which lists none"
	}
	add("value", label, x, why)
}

// eachPage calls fn with the slug and path of every page a reference names.
func (c *Checker) eachPage(ref *spec.Reference, fn func(slug, path string)) {
	if ref.Form == spec.Folders {
		root := filepath.Join(c.S.Base, strings.TrimSuffix(ref.Path, "/*"))
		for name := range c.pages(ref) {
			fn(name, filepath.Join(root, name, "index.md"))
		}
		return
	}
	for _, p := range walkPages(filepath.Join(c.S.Base, ref.Path)) {
		if stem := strings.TrimSuffix(filepath.Base(p), ".md"); stem != "index" {
			fn(stem, p)
		}
	}
}

// pageMembers maps each slug of a page reference to the scalars listed under field in
// the frontmatter of every page with that slug. A page without the field lists none.
func (c *Checker) pageMembers(ref *spec.Reference) map[string][]string {
	field := ref.Members
	key := ref.Path + "\x00" + field + "\x00" + ref.Type
	if out, ok := c.members[key]; ok {
		return out
	}
	out := map[string][]string{}
	c.eachPage(ref, func(slug, p string) {
		raw, _ := os.ReadFile(p)
		fm, err := frontmatter.Bytes(raw)
		if err != nil || fm == nil {
			return
		}
		if ref.Type != "" {
			if t, _ := fm.Get("type"); !value.IsScalar(t) || value.Text(t) != ref.Type {
				return
			}
		}
		v, ok := fm.Get(field)
		if !ok {
			return
		}
		for _, m := range each(v) {
			if m != nil && value.IsScalar(m) {
				out[slug] = append(out[slug], value.Text(m))
			}
		}
	})
	c.members[key] = out
	return out
}

// pageTypes maps each value of a page reference to the `type:` of every page it names.
// A page with no readable `type:` maps to "".
func (c *Checker) pageTypes(ref *spec.Reference) map[string][]string {
	if out, ok := c.types[ref.Path]; ok {
		return out
	}
	out := map[string][]string{}
	read := func(name, p string) {
		raw, _ := os.ReadFile(p)
		t := ""
		if fm, err := frontmatter.Bytes(raw); err == nil && fm != nil {
			if v, ok := fm.Get("type"); ok && value.IsScalar(v) {
				t = value.Text(v)
			}
		}
		out[name] = append(out[name], t)
	}
	c.eachPage(ref, read)
	c.types[ref.Path] = out
	return out
}

// pages is every value the reference takes, the slugs of its pages unless its form
// says otherwise.
func (c *Checker) pages(ref *spec.Reference) map[string]bool {
	if p, ok := c.refs[ref.Path]; ok {
		return p
	}
	out := map[string]bool{}
	switch ref.Form {
	case spec.Files:
		root, rest := schema.GlobRoot(ref.Path)
		fsys := os.DirFS(filepath.Join(c.S.Base, root))
		matches, _ := fs.Glob(fsys, rest)
		for _, rel := range matches {
			if st, err := fs.Stat(fsys, rel); err != nil || st.IsDir() {
				continue
			}
			out[strings.TrimSuffix(rel, path.Ext(rel))] = true
		}
	case spec.Keys:
		raw, _ := os.ReadFile(filepath.Join(c.S.Base, ref.Path))
		doc, _, _ := value.Decode(raw)
		if m, ok := doc.(*value.Mapping); ok {
			for _, k := range m.Keys {
				out[k] = true
			}
		}
	case spec.Folders:
		root := filepath.Join(c.S.Base, strings.TrimSuffix(ref.Path, "/*"))
		entries, _ := os.ReadDir(root)
		for _, e := range entries {
			if st, err := os.Stat(filepath.Join(root, e.Name(), "index.md")); err == nil && !st.IsDir() {
				out[e.Name()] = true
			}
		}
	default:
		for _, p := range walkPages(filepath.Join(c.S.Base, ref.Path)) {
			if stem := strings.TrimSuffix(filepath.Base(p), ".md"); stem != "index" {
				out[stem] = true
			}
		}
	}
	c.refs[ref.Path] = out
	return out
}
