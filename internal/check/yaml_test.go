package check

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jvanmelckebeke/taxidermist/internal/schema"
	"github.com/jvanmelckebeke/taxidermist/internal/testutil"
)

const goodTeams = `platform:
  purpose: Keeps the servers running.
  lead: bob
`

func TestAYAMLFileTakesTheDoctypeItsPathMatches(t *testing.T) {
	expect(t, faults(t, "config/teams.yaml", goodTeams))
	expect(t, faults(t, "config/other.yml", "a: 1\n"))
}

func TestAYAMLFileNoDoctypeClaimsIsNoFault(t *testing.T) {
	dir := testutil.CopyExample(t)
	testutil.Write(t, dir, "notes/garden/plan.yaml", "beds: 3\n")
	testutil.Write(t, dir, "projects/infra/deploy.yml", "- step: build\n")
	s, err := schema.Load(filepath.Join(dir, ".taxidermist"))
	if err != nil {
		t.Fatal(err)
	}
	files, err := Files(s, nil)
	if err != nil {
		t.Fatal(err)
	}
	r := New(s).Run(files)
	if len(r.Faults) != 0 || len(r.Ungoverned) != 0 {
		t.Errorf("faults %+v, ungoverned %v", r.Faults, r.Ungoverned)
	}
}

func TestAMapEntryFaultNamesThePathDownToTheKey(t *testing.T) {
	got := faults(t, "config/teams.yaml", goodTeams+"bus/gate:\n  purpose: p\n  lead: nobody\n  archvied: true\n  topics: [cooking]\n")
	expect(t, got, "value bus/gate", "value bus/gate.lead", "unknown bus/gate.archvied", "value bus/gate.topics[0]")
	expect(t, faults(t, "config/teams.yaml", "solo:\n"), "missing solo.purpose", "missing solo.lead")
	expect(t, faults(t, "config/teams.yaml", "solo: lonely\n"), "type solo")
}

func TestAListItemFaultNamesItsIndex(t *testing.T) {
	got := faults(t, "config/rota.yaml", "- {week: 2026-W27, team: platform, person: bob}\n- {week: 27, team: ghosts, person: bob}\n- nope\n")
	expect(t, got, "type [1].week", "value [1].team", "type [2]")
}

func TestTheTopLevelMustBeTheShapeTheDoctypeSays(t *testing.T) {
	expect(t, faults(t, "config/rota.yaml", "week: 2026-W27\n"), "type <file>")
	expect(t, faults(t, "config/teams.yaml", "- platform\n", noTeamVocabulary), "type <file>")
	expect(t, faults(t, "config/site.yaml", "just text\n"), "type <file>")
	expect(t, faults(t, "config/site.yaml", ""), "missing name", "missing timezone")
	expect(t, faults(t, "config/site.yaml", "a: [\n"), "parse <file>")
}

func TestAPatternChecksEveryScalar(t *testing.T) {
	expect(t, faults(t, "config/site.yaml", "name: n\ntimezone: Europe/Brussels\n"))
	expect(t, faults(t, "config/site.yaml", "name: n\ntimezone: tomorrow\n"), "value timezone")
	expect(t, faults(t, "notes/x.md", note(""), func(dir string) {
		p := filepath.Join(dir, ".taxidermist", "singletons.yaml")
		b, _ := os.ReadFile(p)
		_ = os.WriteFile(p, []byte(strings.Replace(string(b), "    vocabulary: topic\n", "    vocabulary: topic\n    pattern: '^h'\n", 1)), 0o644)
	}))
	expect(t, faults(t, "notes/x.md", strings.Replace(goodNote, "topic: hiring", "topic: infra", 1), func(dir string) {
		p := filepath.Join(dir, ".taxidermist", "singletons.yaml")
		b, _ := os.ReadFile(p)
		_ = os.WriteFile(p, []byte(strings.Replace(string(b), "    vocabulary: topic\n", "    vocabulary: topic\n    pattern: '^h'\n", 1)), 0o644)
	}), "value topic")
}

func TestAMapFieldChecksItsKeysAndValues(t *testing.T) {
	expect(t, faults(t, "config/site.yaml", "name: n\ntimezone: Europe/Brussels\nlabels:\n  wip: w\n  WIP: 3\n"),
		"value labels.WIP", "type labels.WIP")
	expect(t, faults(t, "config/site.yaml", "name: n\ntimezone: Europe/Brussels\nlabels: [wip]\n"), "type labels")
}

func TestAMapFieldWithASchemaChecksEachValuesKeys(t *testing.T) {
	edit := func(dir string) {
		testutil.Write(t, dir, ".taxidermist/types/site.yaml", "files: config/site.yaml\nrequired: [topics]\nfields:\n"+
			"  topics:\n    value: map\n    schema:\n      meaning: {value: str, required: true, guidance: g}\n    guidance: g\n")
	}
	expect(t, faults(t, "config/site.yaml", "topics:\n  a: {meaning: m}\n", edit))
	expect(t, faults(t, "config/site.yaml", "topics:\n  a: {meening: m}\n  b: text\n", edit),
		"missing topics.a.meaning", "shape topics.a.meening", "shape topics.b")
}

func TestAReferenceToAYAMLFileTakesItsTopLevelKeys(t *testing.T) {
	got := checked(t, "config/rota.yaml", "- {week: 2026-W27, team: ghosts, person: bob}\n")
	if len(got) != 1 || !strings.Contains(got[0].Why, "config/teams.yaml, which has 2 keys") {
		t.Errorf("faults = %+v", got)
	}
}

// globRef points rota's team field at one file per repo, repos/<org>/<name>.yaml.
func globRef(t *testing.T) func(dir string) {
	return func(dir string) {
		p := filepath.Join(dir, ".taxidermist", "types", "rota-week.yaml")
		b, _ := os.ReadFile(p)
		b = []byte(strings.Replace(string(b), "reference: config/teams.yaml", "reference: repos/*/*.yaml", 1))
		if err := os.WriteFile(p, b, 0o644); err != nil {
			t.Fatal(err)
		}
		testutil.Write(t, dir, "repos/bus/key-proxy.yaml", "x: 1\n")
		testutil.Write(t, dir, "repos/lab/ci.yml", "x: 1\n")
		testutil.Write(t, dir, "repos/lab/deep/er.yaml", "x: 1\n")
		testutil.Write(t, dir, "repos/loose.yaml", "x: 1\n")
	}
}

func TestAReferenceToAYAMLGlobTakesEachFilesPathWithoutItsExtension(t *testing.T) {
	week := func(team string) string { return "- {week: 2026-W27, team: " + team + ", person: bob}\n" }
	expect(t, faults(t, "config/rota.yaml", week("bus/key-proxy"), globRef(t)))
	got := checked(t, "config/rota.yaml", week("lab/ci"), globRef(t))
	if len(got) != 1 || !strings.Contains(got[0].Why, "repos/*/*.yaml, without its extension. The glob matches 1 files") {
		t.Errorf("a .yml file does not match a .yaml glob: %+v", got)
	}
	for _, miss := range []string{"loose", "lab/deep/er", "bus/key-proxy.yaml", "bus", "ghosts/none"} {
		expect(t, faults(t, "config/rota.yaml", week(miss), globRef(t)), "value [0].team")
	}
}

func TestAYAMLGlobTakesTheQuestionMarkAndBracketWildcards(t *testing.T) {
	week := func(team string) string { return "- {week: 2026-W27, team: " + team + ", person: bob}\n" }
	with := func(glob string) func(dir string) {
		return func(dir string) {
			globRef(t)(dir)
			p := filepath.Join(dir, ".taxidermist", "types", "rota-week.yaml")
			b, _ := os.ReadFile(p)
			if err := os.WriteFile(p, []byte(strings.Replace(string(b), "repos/*/*.yaml", glob, 1)), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	expect(t, faults(t, "config/rota.yaml", week("bus/key-proxy"), with("repos/b?s/*.yaml")))
	expect(t, faults(t, "config/rota.yaml", week("lab/ci"), with("repos/[bl]*/*.yml")))
	expect(t, faults(t, "config/rota.yaml", week("bus/key-proxy"), with("repos/[a-c]*/*.yaml")))
	expect(t, faults(t, "config/rota.yaml", week("lab/ci"), with("repos/[a-c]*/*.yml")), "value [0].team")
	expect(t, faults(t, "config/rota.yaml", week("bus/key-proxy"), with("repos/b?/*.yaml")), "value [0].team")
}

func TestAYAMLGlobFollowsASymlinkedSubdirectory(t *testing.T) {
	edit := func(dir string) {
		globRef(t)(dir)
		testutil.Write(t, dir, "elsewhere/svc.yaml", "x: 1\n")
		if err := os.Symlink(filepath.Join(dir, "elsewhere"), filepath.Join(dir, "repos", "lnk")); err != nil {
			t.Fatal(err)
		}
	}
	expect(t, faults(t, "config/rota.yaml", "- {week: 2026-W27, team: lnk/svc, person: bob}\n", edit))
}

func TestTwoEquallySpecificGlobsMatchingOneFileIsAFault(t *testing.T) {
	expect(t, faults(t, "config/site.yaml", "name: n\ntimezone: Europe/Brussels\n", func(dir string) {
		testutil.Write(t, dir, ".taxidermist/types/site.yaml", strings.Replace(read(t, dir, ".taxidermist/types/site.yaml"), "files: config/site.yaml", "files: config/si*.yaml", 1))
		testutil.Write(t, dir, ".taxidermist/types/everything.yaml", "files: config/*.yaml\n")
	}), "value <file>")
}

func TestALiteralSegmentBeatsAWildcardOne(t *testing.T) {
	// config/site.yaml is also matched by config/*.yaml, and the literal glob wins.
	expect(t, faults(t, "config/site.yaml", "name: n\ntimezone: Europe/Brussels\n", func(dir string) {
		testutil.Write(t, dir, ".taxidermist/types/everything.yaml", "files: config/*.yaml\n")
	}))
}

func TestTheLeftmostLiteralSegmentDecides(t *testing.T) {
	// Both globs match config/site.yaml. `*/site.yaml` is literal in the last segment,
	// `config/*.yaml` in the first, and the first wins, so site.yaml's own type is used
	// and the other two never compete.
	expect(t, faults(t, "config/site.yaml", "name: n\ntimezone: Europe/Brussels\n", func(dir string) {
		testutil.Write(t, dir, ".taxidermist/types/site.yaml", strings.Replace(read(t, dir, ".taxidermist/types/site.yaml"), "files: config/site.yaml", "files: config/*.yaml", 1))
		testutil.Write(t, dir, ".taxidermist/types/other.yaml", "files: '*/site.yaml'\n")
	}))
}

func read(t *testing.T, dir, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, rel))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestYAMLIsLeftAloneUntilADoctypeHasFiles(t *testing.T) {
	expect(t, faults(t, "config/stray.yaml", "a: 1\n", func(dir string) {
		for _, f := range []string{"site", "team", "rota-week"} {
			_ = os.Remove(filepath.Join(dir, ".taxidermist", "types", f+".yaml"))
		}
		_ = os.Remove(filepath.Join(dir, ".taxidermist", "vocabularies", "team.yaml"))
	}))
}

// noTeamVocabulary drops the vocabulary read from config/teams.yaml, so a test can
// break that file's shape without breaking the schema load.
func noTeamVocabulary(dir string) {
	_ = os.Remove(filepath.Join(dir, ".taxidermist", "vocabularies", "team.yaml"))
	p := filepath.Join(dir, ".taxidermist", "types", "site.yaml")
	b, _ := os.ReadFile(p)
	_ = os.WriteFile(p, []byte(strings.Replace(string(b), "    vocabulary: team\n", "", 1)), 0o644)
}

func TestTheTaxonomysOwnYAMLIsNotChecked(t *testing.T) {
	dir := testutil.CopyExample(t)
	scope := filepath.Join(dir, ".taxidermist.yaml")
	b, _ := os.ReadFile(scope)
	_ = os.WriteFile(scope, []byte(strings.Replace(string(b), "- config\n", "- config\n- .taxidermist\n", 1)), 0o644)
	s, err := schema.Load(filepath.Join(dir, ".taxidermist"))
	if err != nil {
		t.Fatal(err)
	}
	files, _ := Files(s, nil)
	if r := New(s).Run(files); len(r.Faults) > 0 {
		t.Errorf("faults = %+v", r.Faults)
	}
}

func TestUngovernedYAMLIsTalliedInReportMode(t *testing.T) {
	dir := testutil.CopyExample(t)
	scope := filepath.Join(dir, ".taxidermist.yaml")
	b, _ := os.ReadFile(scope)
	_ = os.WriteFile(scope, []byte(strings.Replace(string(b), "ungoverned: error", "ungoverned: report", 1)), 0o644)
	p := testutil.Write(t, dir, "config/stray.yaml", "a: 1\n")
	s, err := schema.Load(filepath.Join(dir, ".taxidermist"))
	if err != nil {
		t.Fatal(err)
	}
	r := New(s).Run([]string{p})
	if len(r.Faults) != 0 || len(r.Ungoverned[NoFilesMatch]) != 1 {
		t.Errorf("faults %+v, ungoverned %v", r.Faults, r.Ungoverned)
	}
}

func TestAPageCannotTakeAYAMLDoctype(t *testing.T) {
	got := checked(t, "notes/x.md", "---\ntype: team\n---\n")
	if len(got) != 1 || got[0].Field != "type" || !strings.Contains(got[0].Why, "doctype of config/teams.yaml") {
		t.Errorf("faults = %+v", got)
	}
}

func TestFacetsCountYAMLEntries(t *testing.T) {
	s, err := schema.Load(filepath.Join(testutil.Example(), ".taxidermist"))
	if err != nil {
		t.Fatal(err)
	}
	files, _ := Files(s, nil)
	var b strings.Builder
	Facets(&b, s, files)
	for _, want := range []string{"\nsite  (1 files)\n", "\nteam  (2 entries)\n", "    lead: 2/2  alice(1), bob(1)\n",
		"\nrota-week  (2 entries)\n", "    week: 2/2  2026-W27(1), 2026-W28(1)\n"} {
		if !strings.Contains(b.String(), want) {
			t.Errorf("facets lacks %q:\n%s", want, b.String())
		}
	}
}

func TestFacetsKeepABlockScalarOnOneLine(t *testing.T) {
	dir := testutil.CopyExample(t)
	testutil.Write(t, dir, "config/site.yaml", "name: |\n  two\n  lines\ntimezone: Europe/Brussels\n")
	s, err := schema.Load(filepath.Join(dir, ".taxidermist"))
	if err != nil {
		t.Fatal(err)
	}
	files, _ := Files(s, nil)
	var b strings.Builder
	Facets(&b, s, files)
	if want := "    name: 1/1  two\\nlines\\n(1)\n"; !strings.Contains(b.String(), want) {
		t.Errorf("facets lacks %q:\n%s", want, b.String())
	}
}

func TestTheResultDoesNotDependOnDoctypeOrder(t *testing.T) {
	// All three match config/a/x.yaml. `b` ties `a` and `c`, and `c` beats `a`, so the
	// answer is a fault however the doctypes are named.
	for _, names := range [][3]string{{"a", "b", "c"}, {"b", "c", "a"}, {"c", "a", "b"}} {
		expect(t, faults(t, "config/a/x.yaml", "k: 1\n", func(dir string) {
			testutil.Write(t, dir, ".taxidermist/types/"+names[0]+".yaml", "files: config/*/*\n")
			testutil.Write(t, dir, ".taxidermist/types/"+names[1]+".yaml", "files: config/*\n")
			testutil.Write(t, dir, ".taxidermist/types/"+names[2]+".yaml", "files: config/*/x.yaml\n")
		}), "value <file>")
	}
}

func TestAMapWithValuesChecksEachEntryAsOneValue(t *testing.T) {
	owners := func(dir string) {
		testutil.Write(t, dir, ".taxidermist/types/owner.yaml", "files: config/owners.yaml\nshape: map\n"+
			"key: {pattern: '^[a-z]+$'}\nvalues: {value: str, vocabulary: team, guidance: g}\n")
	}
	expect(t, faults(t, "config/owners.yaml", "gate: platform\n", owners))
	got := faults(t, "config/owners.yaml", "BAD: platform\ngate: ghosts\nlist: [platform]\nempty:\nnested: {a: b}\n", owners)
	expect(t, got, "value BAD", "value gate", "type list", "type empty", "type nested")
}

func TestFacetsCountTheEntriesOfAMapWithValues(t *testing.T) {
	dir := testutil.CopyExample(t)
	testutil.Write(t, dir, ".taxidermist/types/owner.yaml", "files: config/owners.yaml\nshape: map\nvalues: {value: str}\n")
	testutil.Write(t, dir, "config/owners.yaml", "gate: platform\nrelay: platform\nboard: ops\n")
	s, err := schema.Load(filepath.Join(dir, ".taxidermist"))
	if err != nil {
		t.Fatal(err)
	}
	files, _ := Files(s, nil)
	var b strings.Builder
	Facets(&b, s, files)
	if want := "\nowner  (3 entries)\n    <name>: 3/3  platform(2), ops(1)\n"; !strings.Contains(b.String(), want) {
		t.Errorf("facets lacks %q:\n%s", want, b.String())
	}
}

func TestARepeatedEntryNameInAMapFileIsAFault(t *testing.T) {
	expect(t, faults(t, "config/teams.yaml", goodTeams+goodTeams), "parse platform")
}
