package check

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/jvanmelckebeke/taxidermist/internal/schema"
	"github.com/jvanmelckebeke/taxidermist/internal/testutil"
)

// The fields of one entry, as a type file writes them under `fields:` or `schema:`.
const (
	ownerField = "{value: str, pattern: '^[a-z]+$', guidance: g}"
	noteField  = "{value: str, guidance: g}"
)

// atBothDepths runs one case on the same entries held by a `shape: map` file and by
// a `value: map` field, whose faults differ only in the path.
func atBothDepths(t *testing.T, entries string, want ...string) {
	t.Helper()
	top := func(dir string) {
		testutil.Write(t, dir, ".taxidermist/types/t.yaml", "files: config/t.yaml\nshape: map\nrequired: [owner]\noptional: [note]\n"+
			"fields:\n  owner: "+ownerField+"\n  note: "+noteField+"\n")
	}
	expect(t, faults(t, "config/t.yaml", entries, top), want...)

	nested := func(dir string) {
		testutil.Write(t, dir, ".taxidermist/types/t.yaml", "files: config/t.yaml\nrequired: [m]\nfields:\n  m:\n    value: map\n"+
			"    schema:\n      owner: {value: str, pattern: '^[a-z]+$', required: true}\n      note: "+noteField+"\n")
	}
	under := make([]string, len(want))
	for i, w := range want {
		under[i] = strings.Replace(w, " ", " m.", 1)
	}
	indented := "m:\n  " + strings.ReplaceAll(strings.TrimSuffix(entries, "\n"), "\n", "\n  ") + "\n"
	expect(t, faults(t, "config/t.yaml", indented, nested), under...)
}

func TestAnAliasEntryIsCheckedAsTheEntryItStandsFor(t *testing.T) {
	atBothDepths(t, "one: &one {owner: bob}\ntwo: *one\n")
	atBothDepths(t, "one: &one {owner: BOB}\ntwo: *one\n", "value one.owner", "value two.owner")
}

func TestExcludesOnANestedKeyHoldsItToItsSibling(t *testing.T) {
	top := func(dir string) {
		testutil.Write(t, dir, ".taxidermist/types/t.yaml", "files: config/t.yaml\nshape: map\noptional: [a, b]\n"+
			"fields:\n  a: {value: str}\n  b: {value: list, excludes: a}\n")
	}
	expect(t, faults(t, "config/t.yaml", "one: {a: x, b: [y, x]}\ntwo: {b: [x]}\n", top), "value one.b")
	nested := func(dir string) {
		testutil.Write(t, dir, ".taxidermist/types/t.yaml", "files: config/t.yaml\nrequired: [m]\nfields:\n"+
			"  m: {value: map, schema: {a: {value: str}, b: {value: list, excludes: a}}}\n")
	}
	expect(t, faults(t, "config/t.yaml", "m:\n  one: {a: x, b: [y, x]}\n  two: {b: [x]}\n", nested), "value m.one.b")
}

func TestAMergedKeyIsCheckedAndAWrittenKeyWins(t *testing.T) {
	atBothDepths(t, "one: &one {owner: BOB}\ntwo:\n  <<: *one\n  note: n\n", "value one.owner", "value two.owner")
	atBothDepths(t, "one: &one {owner: BOB}\ntwo:\n  <<: *one\n  owner: bob\n", "value one.owner")
}

func TestARepeatedKeyIsOneParseFaultAtAnyDepth(t *testing.T) {
	atBothDepths(t, "one: {owner: bob}\ntwo: {owner: bob}\none: {owner: bob}\n", "parse one")
	atBothDepths(t, "one:\n  owner: bob\n  owner: eve\n", "parse one.owner")
	got := checked(t, "config/site.yaml", "name: n\ntimezone: Europe/Brussels\nname: m\n")
	if len(got) != 1 || got[0].Field != "name" || !strings.Contains(got[0].Why, "on line 1 and again on line 3") {
		t.Errorf("faults = %+v", got)
	}
}

func TestRepeatedFrontmatterKeyIsOneFaultOnTheBlock(t *testing.T) {
	got := checked(t, "notes/x.md", "---\ntype: note\ntype: note\n---\n")
	if len(got) != 1 || got[0].Field != "<frontmatter>" || !strings.Contains(got[0].Why, "`type` is defined on line 2 and again on line 3") {
		t.Errorf("faults = %+v", got)
	}
}

func TestAnAliasThatContainsItselfIsAParseFault(t *testing.T) {
	for _, body := range []string{"a: &a {b: *a}\n", "&a [*a]\n"} {
		expect(t, faults(t, "config/teams.yaml", body, noTeamVocabulary), "parse <file>")
	}
}

func TestExpandingAliasesHasALimit(t *testing.T) {
	body := "a: &a [x, x, x, x, x, x, x, x, x]\n"
	for c := 'b'; c <= 'i'; c++ {
		prev := string(c - 1)
		body += string(c) + ": &" + string(c) + " [" + strings.Repeat("*"+prev+", ", 8) + "*" + prev + "]\n"
	}
	got := checked(t, "config/site.yaml", body)
	if len(got) != 1 || !strings.Contains(got[0].Why, "excessive aliasing") {
		t.Errorf("faults = %+v", got)
	}
}

func TestAUnionWithASchemaTakesAStringOrTheKeys(t *testing.T) {
	edit := func(dir string) {
		testutil.Write(t, dir, ".taxidermist/types/t.yaml", "files: config/t.yaml\nrequired: [f]\nfields:\n"+
			"  f: {value: str|object, schema: {a: {value: str, required: true}}}\n  g: {value: str|list, pattern: '^x'}\noptional: [g]\n")
	}
	expect(t, faults(t, "config/t.yaml", "f: text\ng: xy\n", edit))
	expect(t, faults(t, "config/t.yaml", "f: {}\ng: [xy, no]\n", edit), "missing f.a", "value g[1]")
}

func TestAnUndeclaredKeyAndAnEmptyEntryDifferBetweenADoctypeAndANestedMapping(t *testing.T) {
	top := func(dir string) {
		testutil.Write(t, dir, ".taxidermist/types/t.yaml", "files: config/t.yaml\nshape: map\nrequired: [owner]\nfields:\n  owner: "+ownerField+"\n")
	}
	expect(t, faults(t, "config/t.yaml", "one: {owner: bob, x: 1}\ntwo:\n", top), "unknown one.x", "missing two.owner")
	nested := func(dir string) {
		testutil.Write(t, dir, ".taxidermist/types/t.yaml", "files: config/t.yaml\nrequired: [m]\nfields:\n"+
			"  m: {value: map, schema: {owner: {value: str, required: true}}}\n")
	}
	expect(t, faults(t, "config/t.yaml", "m:\n  one: {owner: bob, x: 1}\n  two:\n", nested), "shape m.one.x", "shape m.two")
}

func TestAnExemptionCoversOnlyTheDoctypesOwnLevel(t *testing.T) {
	edit := func(dir string) {
		testutil.Write(t, dir, ".taxidermist/types/t.yaml", "files: config/t.yaml\nrequired: [name, m]\nfields:\n"+
			"  name: {value: str}\n  m: {value: object, schema: {name: {value: str, required: true}}}\n")
		testutil.Write(t, dir, ".taxidermist/exempt.yaml", "exempt:\n- {paths: config/t.yaml, omit: [name]}\n")
	}
	expect(t, faults(t, "config/t.yaml", "m: {}\n", edit), "missing m.name")
}

func TestFacetsCountAnAliasEntryAndARepeatedKeyOnce(t *testing.T) {
	dir := testutil.CopyExample(t)
	testutil.Write(t, dir, ".taxidermist/types/t.yaml", "files: config/t.yaml\nshape: map\noptional: [owner]\nfields:\n  owner: {value: str}\n")
	testutil.Write(t, dir, "config/t.yaml", "one: &one {owner: bob}\ntwo: *one\nthree:\n  owner: bob\n  owner: eve\n")
	s, err := schema.Load(filepath.Join(dir, ".taxidermist"))
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	Facets(&out, s, []string{filepath.Join(dir, "config", "t.yaml")})
	if want := "t  (3 entries)\n    owner: 3/3  "; !strings.Contains(out.String(), want) {
		t.Errorf("facets lack %q:\n%s", want, out.String())
	}
}
