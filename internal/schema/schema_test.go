package schema_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jvanmelckebeke/taxidermist/internal/schema"
	"github.com/jvanmelckebeke/taxidermist/internal/testutil"
)

func loadWith(t *testing.T, rel, body string) error {
	t.Helper()
	dir := testutil.CopyExample(t)
	base := filepath.Join(dir, ".taxidermist")
	if rel == schema.ConfigName {
		base = dir
	}
	testutil.Write(t, base, rel, body)
	_, err := schema.Load(filepath.Join(dir, ".taxidermist"))
	return err
}

// defs are the values a doctype's field takes.
func defs(s *schema.Schema, doctype, field string) []schema.Def {
	for _, f := range s.Types[doctype].DoctypeFields().List {
		if f.Name == field {
			return f.Spec.Scalar.Values.Defs
		}
	}
	return nil
}

func TestLoadErrors(t *testing.T) {
	cases := []struct{ name, rel, body, want string }{
		{"unknown trait", "types/x.yaml", "traits: [nope]\nrequired: [type]\n", "unknown trait `nope`"},
		{"trait field not allowed", "types/x.yaml", "traits: [core]\nrequired: [type]\n", "never allows tags, title"},
		{"duplicate doctype", "types/other.yaml", "type: note\n", "both declare `type: note`"},
		{"unknown vocabulary", "types/x.yaml", "required: [type, f]\nfields:\n  f: {value: str, vocabulary: nope}\n", "vocabularies/nope.yaml does not exist"},
		{"definitions and vocabulary", "types/x.yaml", "required: [type, f]\nfields:\n  f: {value: str, vocabulary: topic, definitions: {a: b}}\n", "both `definitions:` and `vocabulary:`"},
		{"bad ungoverned", ".taxidermist.yaml", "roots: [notes]\nungoverned: ignore\n", "takes `error` or `report`"},
		{"vocabulary without definitions", "vocabularies/v.yaml", "requires_date: false\n", "no `definitions:` mapping"},
		{"schema on a scalar", "types/x.yaml", "required: [type, f]\nfields:\n  f: {value: str, schema: {a: {value: str}}}\n", "goes with `value: object`"},
		{"required_when field twice", "types/x.yaml", "required: [type]\noptional: [a, b]\nrequired_when:\n  b: {a: x}\n  b: {a: y}\n", "names `b` twice"},
		{"items on a str", "types/x.yaml", "required: [type, f]\nfields:\n  f: {value: str, items: {a: {value: str}}}\n", "goes with `value: list`"},
		{"items on an object", "types/x.yaml", "required: [type, f]\nfields:\n  f: {value: object, items: {a: {value: str}}}\n", "goes with `value: list`"},
		{"items without a value", "types/x.yaml", "required: [type, f]\nfields:\n  f: {items: {a: {value: str}}}\n", "goes with `value: list`"},
		{"typo in a vocabulary", "vocabularies/v.yaml", "values: [a]\n", "unknown key `values`"},
		{"unparseable", "traits.yaml", "traits: [\n", "traits.yaml"},
		{"typo in a field spec", "types/x.yaml", "required: [type, f]\nfields:\n  f: {value: str, defintions: {a: b}}\n", "unknown key `defintions`"},
		{"typo in a type file", "types/x.yaml", "requried: [type]\n", "unknown key `requried`"},
		{"directory placeholder undeclared", "types/x.yaml", "required: [type]\ndirectory: x/{kind}\n", "fills `{kind}` from a field the doctype does not declare"},
		{"directory with a wildcard", "types/x.yaml", "required: [type]\ndirectory: x/*\n", "no wildcard"},
		{"path and directory", "types/x.yaml", "required: [type, k]\ndirectory: x\npath: x/{k}\n", "drop `directory:`"},
		{"path with files", "types/x.yaml", "files: config/x.yaml\npath: config/x\n", "`path:` places markdown pages"},
		{"path with a wildcard", "types/x.yaml", "required: [type]\npath: x/*\n", "no wildcard"},
		{"path with .md", "types/x.yaml", "required: [type, k]\npath: x/{k}.md\n", "without its `.md`"},
		{"path ending in a folder", "types/x.yaml", "required: [type]\npath: x/\n", "needs a filename part"},
		{"path stem from an optional field", "types/x.yaml", "required: [type]\noptional: [k]\npath: x/{k}\n", "not required"},
		{"path folder placeholder undeclared", "types/x.yaml", "required: [type, k]\npath: x/{kind}/{k}\n", "`path: x/{kind}/{k}` fills `{kind}`"},
		{"reference_type without reference", "types/x.yaml", "required: [type, f]\nfields:\n  f: {value: str, reference_type: person}\n", "goes with a `reference:` to pages"},
		{"reference_type on a glob", "types/x.yaml", "required: [type, f]\nfields:\n  f: {value: str, reference: config/*.yaml, reference_type: person}\n", "goes with a `reference:` to pages"},
		{"reference_type naming no doctype", "types/x.yaml", "required: [type, f]\nfields:\n  f: {value: str, reference: people, reference_type: nobody}\n", "`reference_type: nobody`, which is no page doctype"},
		{"reference_type naming a YAML doctype", "types/x.yaml", "required: [type, f]\nfields:\n  f: {value: str, reference: people, reference_type: site}\n", "which is no page doctype"},
		{"members without reference", "types/x.yaml", "required: [type, f]\nfields:\n  f: {value: str, members: skills}\n", "goes with a `reference:` to pages"},
		{"members on a glob", "types/x.yaml", "required: [type, f]\nfields:\n  f: {value: str, reference: config/*.yaml, members: skills}\n", "goes with a `reference:` to pages"},
		{"children", "types/x.yaml", "required: [type, f]\nfields:\n  f: {value: str, definitions: {a: {means: b, children: {c: d}}}}\n", "`children:` was dropped in 1.0; list each full path"},
		{"leaf_only on a field", "types/x.yaml", "required: [type, f]\nfields:\n  f: {value: str, leaf_only: true, definitions: {a: b}}\n", "`leaf_only:` was dropped in 1.0"},
		{"leaf_only on a definition", "types/x.yaml", "required: [type, f]\nfields:\n  f: {value: str, definitions: {a: {means: b, leaf_only: true}}}\n", "`leaf_only:` was dropped in 1.0"},
		{"children in a vocabulary", "vocabularies/v.yaml", "definitions: {a: {means: b, children: {c: d}}}\n", "`children:` was dropped in 1.0"},
		{"reference to one YAML file", "types/x.yaml", "required: [type, f]\nfields:\n  f: {value: str, reference: config/teams.yaml}\n", "Name a vocabulary with `from: config/teams.yaml`"},
		{"map key reference to one YAML file", "types/x.yaml", "required: [type, f]\nfields:\n  f: {value: map, key: {reference: config/teams.yml}}\n", "dropped in 1.0"},
		{"reference beside definitions", "types/x.yaml", "required: [type, f]\nfields:\n  f: {value: str, reference: people, definitions: {a: b}}\n", "both `reference:` and `definitions:`"},
		{"reference beside vocabulary", "types/x.yaml", "required: [type, f]\nfields:\n  f: {value: str, reference: people, vocabulary: topic}\n", "both `reference:` and `vocabulary:`"},
		{"map key that is no string", "types/x.yaml", "required: [type, f]\nfields:\n  f: {value: map, key: {value: int}}\n", "A map's key is always a string"},
		{"type key that is no string", "types/x.yaml", "files: config/x.yaml\nshape: map\nkey: {value: str|int}\n", "A map's key is always a string"},
		{"empty definition key", "types/x.yaml", "required: [type, f]\nfields:\n  f: {value: str, definitions: {'': e}}\n", "an empty definition key"},
		{"shape without files", "types/x.yaml", "shape: map\n", "go with `files:`"},
		{"unknown shape", "types/x.yaml", "files: config/x.yaml\nshape: tree\n", "it takes fields, map, list"},
		{"key off a map", "types/x.yaml", "files: config/x.yaml\nkey: {pattern: x}\n", "`shape: fields`"},
		{"type values off a map", "types/x.yaml", "files: config/x.yaml\nvalues: {value: str}\n", "`shape: fields`"},
		{"type values on a page doctype", "types/x.yaml", "values: {value: str}\n", "go with `files:`"},
		{"type values and fields", "types/x.yaml", "files: config/x.yaml\nshape: map\nvalues: {value: str}\nrequired: [f]\nfields:\n  f: {value: str}\n", "but it has `required:`, `fields:`."},
		{"type values and a singleton", "types/meeting.yaml", "files: config/x.yaml\nshape: map\nvalues: {value: str}\n", "singletons.yaml"},
		{"type values with excludes", "types/x.yaml", "files: config/x.yaml\nshape: map\nvalues: {value: str, excludes: f}\n", "has `excludes:`"},
		{"excludes on a nested map's values", "types/x.yaml", "required: [type, f]\nfields:\n  f: {value: map, values: {value: str, excludes: g}}\n", "field `values` has `excludes:`"},
		{"excludes on a nested map's key", "types/x.yaml", "required: [type, f]\nfields:\n  f: {value: map, key: {excludes: g}}\n", "field `key` has `excludes:`"},
		{"required on a top-level field", "types/x.yaml", "required: [type, f]\nfields:\n  f: {value: str, required: true}\n", "`required:`, which goes on a key"},
		{"applies_to outside singletons", "types/x.yaml", "required: [type, f]\nfields:\n  f: {value: str, applies_to: [note]}\n", "`applies_to:`, which goes on a field of singletons.yaml"},
		{"required on a map's values", "types/x.yaml", "required: [type, f]\nfields:\n  f: {value: map, values: {value: str, required: true}}\n", "`required:`, which goes on a key"},
		{"pattern on a plain map", "types/x.yaml", "required: [type, f]\nfields:\n  f: {value: map, pattern: x}\n", "`pattern:`, which goes with a `value:` that holds single values"},
		{"definitions on a plain object", "types/x.yaml", "required: [type, f]\nfields:\n  f: {value: object, definitions: {a: b}}\n", "`definitions:`, which goes with"},
		{"reference beside items", "types/x.yaml", "required: [type, f]\nfields:\n  f: {value: list, reference: people, items: {a: {value: str}}}\n", "`reference:`, which goes with"},
		{"schema on a map's key", "types/x.yaml", "required: [type, f]\nfields:\n  f: {value: map, key: {value: str, schema: {a: {value: str}}}}\n", "`schema:`, which goes on a value"},
		{"items on a map's key", "types/x.yaml", "required: [type, f]\nfields:\n  f: {value: map, key: {items: {a: {value: str}}}}\n", "`items:`, which goes on a value"},
		{"values on a map's key", "types/x.yaml", "required: [type, f]\nfields:\n  f: {value: map, key: {values: {value: str}}}\n", "`values:`, which goes on a value"},
		{"files outside the repo", "types/x.yaml", "files: ../x.yaml\n", "inside it"},
		{"files with a directory", "types/x.yaml", "files: config/x.yaml\ndirectory: config\n", "`directory:` places markdown pages"},
		{"bad pattern", "types/x.yaml", "required: [type, f]\nfields:\n  f: {value: str, pattern: '('}\n", "does not compile"},
		{"values off a map", "types/x.yaml", "required: [type, f]\nfields:\n  f: {value: object, values: {value: str}}\n", "goes with `value: map`"},
		{"values and schema", "types/x.yaml", "required: [type, f]\nfields:\n  f: {value: map, values: {value: str}, schema: {a: {value: str}}}\n", "both `values:` and `schema:`"},
		{"from and definitions", "vocabularies/team.yaml", "from: config/teams.yaml\ndefinitions: {a: b}\n", "both `from:` and `definitions:`"},
		{"from a missing file", "vocabularies/team.yaml", "from: config/nope.yaml\n", "does not exist"},
		{"from outside the repo", "vocabularies/team.yaml", "from: ../teams.yaml\n", "a file in this repo"},
		{"from a file no type governs", "vocabularies/team.yaml", "from: people/alice.md\n", "which no type governs"},
		{"at without from", "vocabularies/v.yaml", "at: x\ndefinitions: {a: b}\n", "go with `from:`"},
		{"requires_date without a date", "vocabularies/v.yaml", "requires_date: true\ndefinitions:\n  a: {means: b}\n", "`a` has no `date:`"},
		{"requires_date with a plain meaning", "vocabularies/v.yaml", "requires_date: true\ndefinitions:\n  a: b\n", "`a` has no `date:`"},
		{"date without requires_date", "vocabularies/v.yaml", "definitions:\n  a: {means: b, date: 2026-01-02}\n", "needs `requires_date: true`"},
		{"date not ISO", "vocabularies/v.yaml", "requires_date: true\ndefinitions:\n  a: {means: b, date: 02/01/2026}\n", "not an ISO date"},
		{"date not a day", "vocabularies/v.yaml", "requires_date: true\ndefinitions:\n  a: {means: b, date: 2026-02-30}\n", "not an ISO date"},
		{"date as a list", "vocabularies/v.yaml", "requires_date: true\ndefinitions:\n  a: {means: b, date: [2026-01-02]}\n", "`a`"},
		{"date without means", "vocabularies/v.yaml", "requires_date: true\ndefinitions:\n  a: {date: 2026-01-02}\n", "a definition mapping needs `means:`"},
		{"date twice", "vocabularies/v.yaml", "requires_date: true\ndefinitions:\n  a: {means: b, date: 2026-01-02, date: 2026-01-03}\n", "date"},
		{"requires_date with from", "vocabularies/team.yaml", "requires_date: true\nfrom: config/teams.yaml\n", "goes with `definitions:`"},
		{"date in a field's definitions", "types/x.yaml", "required: [type, f]\nfields:\n  f: {value: str, definitions: {a: {means: b, date: 2026-01-02}}}\n", "Only a vocabulary definition takes it"},
		{"at naming no mapping", "vocabularies/team.yaml", "from: config/teams.yaml\nat: platform.lead\n", "holds no mapping there"},
	}
	for _, c := range cases {
		err := loadWith(t, c.rel, c.body)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: err = %v, want %q", c.name, err, c.want)
		}
	}
}

func TestTypeDefaultsToTheFileStem(t *testing.T) {
	s, err := schema.Load(filepath.Join(testutil.Example(), ".taxidermist"))
	if err != nil {
		t.Fatal(err)
	}
	if s.Types["note"] == nil || s.Types["Project Plan"] == nil || s.Types["Project Plan"].Slug != "project-plan" {
		t.Errorf("doctypes = %v", s.Doctypes())
	}
}

func TestOwnFieldsWinOverSingletonsOverTraits(t *testing.T) {
	dir := testutil.CopyExample(t)
	tax := filepath.Join(dir, ".taxidermist")
	p := filepath.Join(tax, "types", "note.yaml")
	b, _ := os.ReadFile(p)
	_ = os.WriteFile(p, []byte(string(b)+"  topic:\n    value: str\n    definitions:\n      only: The note's own list.\n    guidance: g\n"), 0o644)
	s, err := schema.Load(tax)
	if err != nil {
		t.Fatal(err)
	}
	if got := defs(s, "note", "topic"); len(got) != 1 || got[0].Key != "only" {
		t.Errorf("note topic enum = %v", got)
	}
	if got := defs(s, "Project Plan", "topic"); len(got) != 4 {
		t.Errorf("Project Plan topic enum = %v", got)
	}
}

func TestSegmentLoadErrors(t *testing.T) {
	scope := "roots: [notes, people, meetings, projects]\nsegments:\n%s"
	cases := []struct{ name, seg, want string }{
		{"missing vocabulary", "- {path: projects/*, vocabulary: nope}\n", "vocabularies/nope.yaml does not exist"},
		{"both", "- {path: projects/*, vocabulary: topic, pattern: x}\n", "exactly one of"},
		{"neither", "- {path: projects/*}\n", "exactly one of"},
		{"bad pattern", "- {path: people/*, pattern: '('}\n", "pattern"},
		{"no trailing star", "- {path: projects, vocabulary: topic}\n", "followed by `/*`"},
		{"star mid-path", "- {path: projects/*/x/*, vocabulary: topic}\n", "no other wildcard"},
		{"typo", "- {path: projects/*, vocabulary: topic, feild: topic}\n", "unknown key `feild`"},
	}
	for _, c := range cases {
		err := loadWith(t, ".taxidermist.yaml", strings.Replace(scope, "%s", c.seg, 1))
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: err = %v, want %q", c.name, err, c.want)
		}
	}
}

func TestADefinitionCanSayWhatAValueIsNotFor(t *testing.T) {
	dir := testutil.CopyExample(t)
	tax := filepath.Join(dir, ".taxidermist")
	testutil.Write(t, tax, "vocabularies/v.yaml", "definitions:\n"+
		"  plain: A string.\n"+
		"  full: {means: Yes this., not: Not that.}\n"+
		"  grp:\n    inner: {means: In a group., not: Not outside it.}\n    flat: Also in a group.\n")
	s, err := schema.Load(tax)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]schema.Def{}
	for _, d := range s.Vocabularies["v"].Defs {
		got[d.Key] = d
	}
	want := map[string]schema.Def{
		"plain": {Key: "plain", Means: "A string."},
		"full":  {Key: "full", Means: "Yes this.", Not: "Not that."},
		"inner": {Key: "inner", Means: "In a group.", Not: "Not outside it.", Group: "grp"},
		"flat":  {Key: "flat", Means: "Also in a group.", Group: "grp"},
	}
	for k, w := range want {
		if got[k] != w {
			t.Errorf("%s = %+v, want %+v", k, got[k], w)
		}
	}
	if len(got) != len(want) {
		t.Errorf("defs = %+v", got)
	}

	for _, bad := range []string{"definitions:\n  x: {not: only a not}\n", "definitions:\n  x: {means: m, nott: typo}\n"} {
		testutil.Write(t, tax, "vocabularies/v.yaml", bad)
		if _, err := schema.Load(tax); err == nil {
			t.Errorf("loaded %q", bad)
		}
	}
}

func TestFieldDefinitionsTakeTheSameForms(t *testing.T) {
	dir := testutil.CopyExample(t)
	tax := filepath.Join(dir, ".taxidermist")
	p := filepath.Join(tax, "types", "note.yaml")
	b, _ := os.ReadFile(p)
	_ = os.WriteFile(p, []byte(strings.Replace(string(b), "draft: Still being written.",
		"draft: {means: Still being written., not: Abandoned; delete those.}", 1)), 0o644)
	s, err := schema.Load(tax)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range defs(s, "note", "status") {
		if d.Key == "draft" && d.Not != "Abandoned; delete those." {
			t.Errorf("draft = %+v", d)
		}
	}
}

func TestADirectoryPlaceholderMayNameARequiredWhenField(t *testing.T) {
	body := "required: [type, course]\nrequired_when:\n  kind:\n    course: main\ndirectory: x/{kind}\n"
	if err := loadWith(t, "types/x.yaml", body); err != nil {
		t.Error(err)
	}
}

func TestAVocabularyReadsItsValuesFromADataFile(t *testing.T) {
	dir := testutil.CopyExample(t)
	testutil.Write(t, dir, "config/site.yaml", "name: n\ntimezone: Europe/Brussels\ntopics:\n  a: {meaning: The first.}\n  b: {}\n")
	tax := filepath.Join(dir, ".taxidermist")
	testutil.Write(t, tax, "vocabularies/listed.yaml", "from: config/site.yaml\nat: topics\nmeans: meaning\n")
	s, err := schema.Load(tax)
	if err != nil {
		t.Fatal(err)
	}
	got := s.Vocabularies["listed"].Defs
	if len(got) != 2 || got[0] != (schema.Def{Key: "a", Means: "The first."}) || got[1] != (schema.Def{Key: "b"}) {
		t.Errorf("defs = %+v", got)
	}
	if got := s.Vocabularies["team"].Defs; len(got) != 2 || got[1].Key != "platform" || got[1].Means != "Keeps the servers and the build running." {
		t.Errorf("team = %+v", got)
	}
}

func TestSlugScopeTakesKnownValuesAndNeedsAFolder(t *testing.T) {
	dir := testutil.CopyExample(t)
	tax := filepath.Join(dir, ".taxidermist")
	for _, c := range []struct {
		body string
		ok   bool
	}{
		{"required: [type]\ndirectory: notes\nslug_scope: directory\n", true},
		{"required: [type]\ndirectory: notes\nslug_scope: prefix\n", true},
		{"required: [type]\ndirectory: notes\nslug_scope: nope\n", false},
		{"required: [type]\nslug_scope: directory\n", false},
	} {
		testutil.Write(t, tax, "types/scoped.yaml", c.body)
		if _, err := schema.Load(tax); (err == nil) != c.ok {
			t.Errorf("%q: err = %v", c.body, err)
		}
	}
}

func TestRequiresDateVocabulary(t *testing.T) {
	body := "requires_date: true\ndefinitions:\n  a: {means: one, date: 2026-11-26}\n  g:\n    b: {means: two, date: 2026-01-02}\n"
	dir := testutil.CopyExample(t)
	tax := filepath.Join(dir, ".taxidermist")
	testutil.Write(t, tax, "vocabularies/v.yaml", body)
	s, err := schema.Load(tax)
	if err != nil {
		t.Fatal(err)
	}
	v := s.Vocabularies["v"]
	if !v.RequiresDate || len(v.Defs) != 2 || v.Defs[0].Date != "2026-11-26" || v.Defs[1].Date != "2026-01-02" {
		t.Errorf("vocabulary v = %+v", v)
	}
}

func TestATypoInABundleFileFailsTheLoad(t *testing.T) {
	for rel, c := range map[string]struct{ body, want string }{
		"traits.yaml":             {"trait: {}\n", "unknown key `trait`"},
		"singletons.yaml":         {"field: {}\n", "unknown key `field`"},
		"exempt.yaml":             {"exempt:\n- paths: a/**\n  omits: [topic]\n", "unknown key `omits`"},
		"vocabularies/topic.yaml": {"definitions: {a: b}\nrequire_date: true\n", "unknown key `require_date`"},
		"types/x.yaml":            {"fields:\n  a:\n    value: str|strng\n", "`value: str|strng`"},
		"../.taxidermist.yaml":    {"", "unknown key `exempt`"},
	} {
		dir := testutil.CopyExample(t)
		tax := filepath.Join(dir, ".taxidermist")
		body := c.body
		if body == "" {
			rel, body = "../.taxidermist.yaml", "roots: [notes]\nexempt: []\n"
		}
		testutil.Write(t, tax, rel, body)
		if _, err := schema.Load(tax); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: err = %v, want %q", rel, err, c.want)
		}
	}
}
