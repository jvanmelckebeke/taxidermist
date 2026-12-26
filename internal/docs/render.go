package docs

import (
	"slices"
	"strings"

	"github.com/jvanmelckebeke/taxidermist/internal/schema"
	"github.com/jvanmelckebeke/taxidermist/internal/spec"
)

// typePage is one doctype's format page, rendered section by section.
type typePage struct {
	s        *schema.Schema
	t        *schema.Type
	names    []string // the doctype's fields: required, then optional
	required map[string]bool
}

func render(s *schema.Schema, t *schema.Type) string {
	p := &typePage{s: s, t: t, names: append(append([]string(nil), t.Required...), t.Optional...), required: map[string]bool{}}
	for _, n := range t.Required {
		p.required[n] = true
	}
	var L []string
	for _, section := range [][]string{p.heading(), p.copyThis(), p.conditions(), p.fieldGuide(), p.meanings(), p.addingAValue()} {
		L = append(L, section...)
	}
	return strings.Join(L, "\n")
}

// field is one of the doctype's fields, with a bare spec for one the doctype lists
// and nothing describes.
func (p *typePage) field(name string) spec.Field {
	out := spec.Field{Name: name}
	if level := p.t.DoctypeFields(); level != nil {
		if i := slices.IndexFunc(level.List, func(f spec.Field) bool { return f.Name == name }); i >= 0 {
			out = level.List[i]
		}
	}
	if out.Spec == nil {
		out.Spec = &spec.Spec{}
	}
	return out
}

// entryValue is what each entry of a map is when it is one value rather than the
// doctype's fields, or nil.
func (p *typePage) entryValue() *spec.Spec {
	if m := p.t.Root.Map; m != nil && p.t.DoctypeFields() == nil {
		return m.Value
	}
	return nil
}

// heading names the doctype, or the files a YAML doctype governs, and says what the
// file's top level is.
func (p *typePage) heading() []string {
	t := p.t
	L := []string{"# Frontmatter for `type: " + t.Doctype + "`", "", banner(p.s), ""}
	if t.IsYAML() {
		L[0] = "# Format of `" + t.Files + "`"
	}
	if len(t.Traits) > 0 {
		quoted := make([]string, len(t.Traits))
		for i, tr := range t.Traits {
			quoted[i] = "`" + tr + "`"
		}
		L = append(L, "Composes "+joinAnd(quoted)+", the field bundles in [../traits.yaml](../traits.yaml).", "")
	}
	switch {
	case t.Root.Map != nil:
		line := "One entry per top-level key, each with the fields below."
		if p.entryValue() != nil {
			line = "One entry per top-level key, each a single value as described below."
		}
		if k := t.Root.Map.Key; k != nil {
			if rule := keyRule(k); rule != "" {
				line += " The key " + rule + "."
			}
			if k.Guidance != "" {
				line += " " + k.Guidance
			}
		}
		L = append(L, line, "")
	case t.Root.List != nil:
		L = append(L, "A list, one item per entry, each with the fields below.", "")
	}
	return L
}

// copyThis is the fill-in template: a frontmatter block, or for a YAML doctype a
// whole file, one entry or one item.
func (p *typePage) copyThis() []string {
	t := p.t
	var body []string
	for _, name := range p.names {
		if name == "type" && !t.IsYAML() {
			body = append(body, "type: "+t.Doctype)
			continue
		}
		tail := ""
		if !p.required[name] {
			tail = "   # optional"
		}
		body = append(body, template(name, p.field(name).Spec, tail, "")...)
	}
	L := []string{"## Copy this", "", "```yaml"}
	switch {
	case !t.IsYAML():
		L = append(append(append(L, "---"), body...), "---")
	case p.entryValue() != nil:
		L = append(L, template("<name>", p.entryValue(), "", "")...)
	case t.Root.Map != nil:
		L = append(L, "<name>:")
		for _, b := range body {
			L = append(L, "  "+b)
		}
	case t.Root.List != nil:
		for i, b := range body {
			lead := "  "
			if i == 0 {
				lead = "- "
			}
			L = append(L, lead+b)
		}
	default:
		L = append(L, body...)
	}
	return append(L, "```", "")
}

// conditions are the doctype's `required_when` rules and where its pages live.
func (p *typePage) conditions() []string {
	var L []string
	for _, name := range p.t.Conditional {
		L = append(L, "**`"+name+"` is required only when "+whenText(p.field(name).RequiredWhen)+".**", "")
	}
	if p.t.Directory != "" || p.t.Stem != "" {
		L = append(L, whereItLives(p.t), "")
	}
	return L
}

// fieldGuide says, for every field, what to put there and which values it takes.
func (p *typePage) fieldGuide() []string {
	if v := p.entryValue(); v != nil {
		return append([]string{"## What to put in each entry", ""}, describe(spec.Field{Name: "<name>", Spec: v}, "")...)
	}
	L := []string{"## What to put in each field", ""}
	for _, name := range p.names {
		req := "optional"
		if p.required[name] {
			req = "required"
		}
		L = append(L, describe(p.field(name), " · "+req)...)
	}
	return L
}

// describe is one field's section of the guide: its type, guidance and values. req
// follows the name, such as " · required".
func describe(f spec.Field, req string) []string {
	s := f.Spec
	L := []string{"**`" + f.Name + "`**" + req + " · `" + valueType(s) + "`" + matches(s) + "  "}
	if s.Guidance != "" {
		L = append(L, s.Guidance)
	} else {
		L = append(L, "_No guidance written yet. Add `guidance:` to this field in the schema._")
	}
	if f.Excludes != "" {
		L = append(L, "", excludesLine(f.Excludes))
	}
	if s.Map != nil && s.Map.Key != nil {
		if rule := keyRule(s.Map.Key); rule != "" {
			L = append(L, "", "Each key "+rule+".")
		}
	}
	return append(append(L, fieldValues(s)...), "")
}

func excludesLine(other string) string { return "Never repeats `" + other + "`. Checked." }

// specs are the doctype's top-level specs with the name each goes by: its fields,
// or the one `values:` spec.
func (p *typePage) specs() (names []string, specs []*spec.Spec) {
	if v := p.entryValue(); v != nil {
		return []string{"<name>"}, []*spec.Spec{v}
	}
	for _, name := range p.names {
		names, specs = append(names, name), append(specs, p.field(name).Spec)
	}
	return names, specs
}

// fieldValues describes what a field holds: its nested keys, a map's values, the
// pages or keys a reference names, or its allowed values.
func fieldValues(s *spec.Spec) []string {
	if sub := nested(s); len(sub) > 0 {
		return append([]string{""}, sub...)
	}
	rules := scalarRules(s)
	if ref := rules.Ref; ref != nil {
		if ref.Form == spec.Files || ref.Form == spec.Keys {
			return []string{"", "Values: any " + refTarget(ref) + ". Checked, so a name that is not one is a fault."}
		}
		by := "by its filename without `.md`"
		if ref.Form == spec.Folders {
			by = "by its directory name"
		}
		fault := "a name that resolves to no page is a fault."
		if ref.Type != "" {
			fault = "a name that resolves to no page, or to a page of another type, is a fault."
		}
		line := "Values: any " + refTarget(ref) + ", " + by + "."
		if ref.Members != "" {
			line += " `<name>::<member>` also works, where `<member>` is listed under `" + ref.Members +
				"` in that page's frontmatter."
			fault = "a name that resolves to no page, or a member the page does not list, is a fault."
			if ref.Type != "" {
				fault = "a name that resolves to no page, or to a page of another type, or a member the page does not list, is a fault."
			}
		}
		return []string{"", line + " Checked, so " + fault}
	}
	v := selectable(rules)
	if len(v) == 0 {
		return nil
	}
	ticked := make([]string, len(v))
	for i, x := range v {
		ticked[i] = "`" + x + "`"
	}
	end := "."
	if hasMeanings(rules.Values.Defs) {
		end = ", defined below."
	}
	return []string{"", "Values: " + strings.Join(ticked, " · ") + end}
}

// meanings is a table per field whose values have definitions.
func (p *typePage) meanings() []string {
	var L []string
	names, specs := p.specs()
	for i, name := range names {
		values := scalarRules(specs[i]).Values
		if values == nil || !hasMeanings(values.Defs) {
			continue
		}
		if len(L) == 0 {
			L = append(L, "## What the values mean", "")
		}
		L = append(L, "### `"+name+"`", "")
		if v := p.s.Vocabularies[values.Vocabulary]; v != nil && v.Source != nil {
			L = append(L, "Shared vocabulary "+vocabLink(values.Vocabulary)+", read from [`"+v.Source.From+"`](../../"+v.Source.From+").", "")
		} else if values.Vocabulary != "" {
			L = append(L, "Shared vocabulary from [../vocabularies/"+values.Vocabulary+".yaml](../vocabularies/"+values.Vocabulary+".yaml).", "")
		}
		L = append(L, valuesTable(values.Defs, values.Vocabulary != "")...)
		L = append(L, "")
	}
	return L
}

func (p *typePage) addingAValue() []string {
	L := []string{"## Adding a value", "",
		"A field's `definitions` keys **are** its allowed values, so a value cannot exist until " +
			"someone writes down what it means. Prefer an existing one, because a near-synonym " +
			"fragments every filter. If nothing fits, add it to the right file under " + readmeLink(p.s) +
			" with its one line, in the same change that uses it. `" + p.s.Command("check") + "` fails otherwise.", ""}
	// A vocabulary read with `from:` takes new values in its data file, not the schema.
	seen := map[string]bool{}
	_, specs := p.specs()
	for _, sp := range specs {
		values := scalarRules(sp).Values
		if values == nil {
			continue
		}
		name := values.Vocabulary
		v := p.s.Vocabularies[name]
		if v == nil || v.Source == nil || seen[name] {
			continue
		}
		seen[name] = true
		line := "The values of " + vocabLink(name) + " are the keys of "
		if v.Source.At != "" {
			line += "`" + v.Source.At + "` in "
		}
		line += "[`" + v.Source.From + "`](../../" + v.Source.From + "), so a new one is added there"
		if v.Source.Means != "" {
			line += ", with its `" + v.Source.Means + ":`"
		}
		L = append(L, line+", not under "+readmeLink(p.s)+".", "")
	}
	return L
}

func matches(s *spec.Spec) string {
	re := scalarRules(s).Pattern
	if re == nil {
		return ""
	}
	return " · matches `" + re.String() + "`"
}

// keyRule says what a map's key must be, as a predicate: "matches `^x$`".
func keyRule(k *spec.Spec) string {
	var parts []string
	rules := scalarRules(k)
	if rules.Pattern != nil {
		parts = append(parts, "matches `"+rules.Pattern.String()+"`")
	}
	if rules.Values != nil && rules.Values.Vocabulary != "" {
		parts = append(parts, "is a value of "+vocabLink(rules.Values.Vocabulary))
	} else if v := selectable(rules); len(v) > 0 {
		parts = append(parts, "is one of `"+strings.Join(v, "` · `")+"`")
	}
	if rules.Ref != nil {
		parts = append(parts, "is a "+refTarget(rules.Ref))
	}
	return joinAnd(parts)
}

func joinAnd(xs []string) string {
	switch len(xs) {
	case 0:
		return ""
	case 1:
		return xs[0]
	}
	return strings.Join(xs[:len(xs)-1], ", ") + " and " + xs[len(xs)-1]
}

// refTarget names what a `reference:` resolves against, linked: the pages anywhere
// under a directory, for `<dir>/*` the directories directly under it that hold an
// index.md, the top-level keys of a YAML file, or the extensionless paths a YAML glob matches.
func refTarget(r *spec.Reference) string {
	ref := r.Path
	switch r.Form {
	case spec.Files:
		root, _ := schema.GlobRoot(ref)
		return "path of a file matching `" + ref + "`, below [`" + root + "/`](../../" + root + "/) and without its extension"
	case spec.Keys:
		return "top-level key of [`" + ref + "`](../../" + ref + ")"
	}
	typed := ""
	if r.Type != "" {
		typed = " whose `type:` is `" + r.Type + "`"
	}
	if r.Form == spec.Folders {
		dir := strings.TrimSuffix(ref, "/*")
		return "directory under [`" + dir + "/`](../../" + dir + "/) that holds an `index.md`" + typed
	}
	return "page under [`" + ref + "/`](../../" + ref + "/)" + typed
}

// whereItLives says which folder a doctype's pages sit in, from its `directory:`, and
// what the file is named, from its `path:`.
func whereItLives(t *schema.Type) string {
	if t.Directory == "" {
		return "The page is named `" + t.Stem + ".md`, filled from its own frontmatter, in any folder. " +
			"A page named anything else fails the check."
	}
	at := t.Directory + "/<slug>"
	if t.Stem != "" {
		at = t.Path
	}
	line := "The page lives at `" + at + ".md`"
	if schema.Placeholder.MatchString(at) {
		line += ", filled from its own frontmatter"
	}
	if t.SlugScope == "directory" {
		line += ", and its slug is unique within its own folder."
	} else if prefix := schema.DirectoryPrefix(t.Directory); prefix != "" {
		line += ", and its slug is unique under [`" + prefix + "/`](../../" + prefix + "/)."
	} else {
		line += ", and its slug is unique under [the taxonomy's parent](../../)."
	}
	for _, part := range strings.Split(t.Directory, "/") {
		m := schema.Placeholder.FindStringSubmatch(part)
		if m == nil || m[0] != part || slices.Contains(t.Required, m[1]) {
			continue
		}
		if rest := strings.Trim(strings.Replace("/"+t.Directory+"/", "/"+part+"/", "/", 1), "/"); rest != "" {
			line += " A page with no `" + m[1] + "` sits directly in `" + rest + "/`."
		}
	}
	if t.Stem != "" {
		return line + " A page anywhere else, or named anything else, fails the check."
	}
	return line + " A page anywhere else fails the check."
}

// whenText words a required_when condition. An empty value matches an absent key as
// well as an empty one, so it reads "not set" instead of a dangling "key: ".
func whenText(w []spec.Match) string {
	var parts []string
	for _, m := range w {
		if m.Value == "" {
			parts = append(parts, "`"+m.Field+"` is not set")
		} else {
			parts = append(parts, "`"+m.Field+": "+m.Value+"`")
		}
	}
	return strings.Join(parts, ", ")
}
