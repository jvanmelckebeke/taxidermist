package cli

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/jvanmelckebeke/taxidermist/internal/testutil"
)

func run(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	return runIn(t, "", args...)
}

func runIn(t *testing.T, stdin string, args ...string) (int, string, string) {
	t.Helper()
	var out, errb bytes.Buffer
	code := Run(args, strings.NewReader(stdin), &out, &errb)
	return code, out.String(), errb.String()
}

func gitIn(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "user.email=t@t", "-c", "user.name=t"}, args...)...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func TestHook(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	dir := testutil.CopyExample(t)
	t.Chdir(dir)
	gitIn(t, dir, "init", "-q")
	gitIn(t, dir, "add", "-A")
	gitIn(t, dir, "commit", "-qm", "init")

	if code, _, errs := run(t, "hook"); code != 0 {
		t.Fatalf("nothing staged: exit %d\n%s", code, errs)
	}

	testutil.Write(t, dir, "elsewhere/x.md", "---\ntype: nonsense\n---\n")
	gitIn(t, dir, "add", "elsewhere/x.md")
	if code, _, errs := run(t, "hook"); code != 0 {
		t.Fatalf("ungoverned path staged: exit %d\n%s", code, errs)
	}

	testutil.Write(t, dir, "notes/bad.md", "---\ntype: note\ntitle: t\ntopic: nope\ndate: 2026-01-01\n---\n")
	gitIn(t, dir, "add", "notes/bad.md")
	code, _, errs := run(t, "hook")
	if code != 1 || !strings.Contains(errs, `[value] topic: "nope"`) || !strings.Contains(errs, "commit blocked") {
		t.Fatalf("bad note: exit %d\n%s", code, errs)
	}
	gitIn(t, dir, "reset", "-q")

	// A rename into a folder the vocabulary does not define is blocked.
	gitIn(t, dir, "mv", "projects/infra/build-cache.md", "projects/build-cache.md")
	code, _, errs = run(t, "hook")
	if code != 1 || !strings.Contains(errs, `[segment] projects/*: "build-cache"`) {
		t.Fatalf("rename into an undefined folder: exit %d\n%s", code, errs)
	}
	gitIn(t, dir, "reset", "-q", "--hard")

	// A field that disagrees with its folder warns and does not block.
	testutil.Write(t, dir, "projects/infra/x.md", "---\ntype: Project Plan\ntitle: x\ntopic: hiring\n---\n")
	gitIn(t, dir, "add", "projects/infra/x.md")
	code, _, errs = run(t, "hook")
	if code != 0 || !strings.Contains(errs, "1 warning(s)") || !strings.Contains(errs, "projects/infra    1 file(s) say topic: hiring 1") {
		t.Fatalf("mismatch: exit %d\n%s", code, errs)
	}
	gitIn(t, dir, "reset", "-q")

	// A vocabulary's data file renders into format/, so changing it can leave a page stale.
	data := "config/teams.yaml"
	b, _ := os.ReadFile(data)
	_ = os.WriteFile(data, []byte(strings.Replace(string(b), "Runs interviews", "Holds interviews", 1)), 0o644)
	gitIn(t, dir, "add", data)
	if code, _, errs := run(t, "hook"); code != 1 || !strings.Contains(errs, ".taxidermist/format is stale") {
		t.Fatalf("stale vocabulary page: exit %d\n%s", code, errs)
	}
	gitIn(t, dir, "reset", "-q", "--hard")

	testutil.Write(t, dir, "config/rota.yaml", "- {week: soon, team: platform, person: bob}\n")
	gitIn(t, dir, "add", "config/rota.yaml")
	if code, _, errs := run(t, "hook"); code != 1 || !strings.Contains(errs, `[value] [0].week: "soon"`) {
		t.Fatalf("bad yaml: exit %d\n%s", code, errs)
	}
	gitIn(t, dir, "reset", "-q", "--hard")

	p := ".taxidermist/types/person.yaml"
	b, _ = os.ReadFile(p)
	_ = os.WriteFile(p, []byte(strings.Replace(string(b), "How you know them.", "How you met.", 1)), 0o644)
	gitIn(t, dir, "add", p)
	if code, _, errs := run(t, "hook"); code != 1 || !strings.Contains(errs, ".taxidermist/format is stale") {
		t.Fatalf("stale pages: exit %d\n%s", code, errs)
	}
	if code, _, errs := run(t, "docs"); code != 0 {
		t.Fatal(errs)
	}
	gitIn(t, dir, "add", ".taxidermist")
	if code, _, errs := run(t, "hook"); code != 0 {
		t.Fatalf("after docs: exit %d\n%s", code, errs)
	}
}

func TestCheckOutputs(t *testing.T) {
	dir := testutil.CopyExample(t)
	t.Chdir(dir)
	testutil.Write(t, dir, "notes/bad.md", "---\ntype: note\ntitle: t\ntopic: nope, really\ndate: 2026-01-01\n---\n")
	code, out, _ := run(t, "check", "--toon")
	if code != 1 || !strings.Contains(out, `notes/bad.md,value,topic,"nope, really",`) {
		t.Errorf("toon: exit %d\n%s", code, out)
	}
	code, out, _ = run(t, "check", "notes/bad.md", "--json")
	if code != 1 || !strings.Contains(out, `"value": "nope, really"`) {
		t.Errorf("json: exit %d\n%s", code, out)
	}
	if code, _, _ := run(t, "check", "--kind", "missing"); code != 0 {
		t.Errorf("--kind missing should filter the value fault out, exit %d", code)
	}
	if code, _, errs := run(t, "check", "--json", "--toon"); code != 2 {
		t.Errorf("exclusive flags: exit %d %s", code, errs)
	}
}

func TestCheckStdin(t *testing.T) {
	dir := testutil.CopyExample(t)
	t.Chdir(dir)
	bad := "---\ntype: note\ntitle: t\ntopic: nope\ndate: 2026-01-01\n---\n"
	code, out, _ := runIn(t, bad, "check", "--stdin-filename", "notes/new.md", "--json")
	if code != 1 || !strings.Contains(out, `"file": "notes/new.md"`) || !strings.Contains(out, `"value": "nope"`) {
		t.Errorf("json: exit %d\n%s", code, out)
	}
	if code, _, errs := runIn(t, bad, "check", "--stdin-filename", "notes/new.md"); code != 1 || !strings.Contains(errs, `[value] topic: "nope"`) {
		t.Errorf("text: exit %d\n%s", code, errs)
	}
	if code, out, _ := runIn(t, bad, "check", "--stdin-filename", "notes/new.md", "--json", "--kind", "missing"); code != 0 || !strings.Contains(out, `"faults": []`) {
		t.Errorf("--kind: exit %d\n%s", code, out)
	}
	if code, _, errs := runIn(t, bad, "check", "--stdin-filename", "elsewhere/x.md", "--json"); code != 2 || !strings.Contains(errs, "elsewhere/x.md") {
		t.Errorf("outside the roots: exit %d\n%s", code, errs)
	}
	if code, _, _ := runIn(t, bad, "check", "--stdin-filename", "notes/new.md", "notes/tomato-blight.md"); code != 2 {
		t.Errorf("with FILE arguments: exit %d", code)
	}
	code, out, _ = runIn(t, "platform:\n  purpose: p\n  lead: bob\n  archvied: true\n", "check", "--stdin-filename", "config/teams.yaml", "--json")
	if code != 1 || !strings.Contains(out, `"field": "platform.archvied"`) {
		t.Errorf("yaml: exit %d\n%s", code, out)
	}
}

func TestDashDashEndsFlags(t *testing.T) {
	dir := testutil.CopyExample(t)
	t.Chdir(dir)
	for _, n := range []string{"-a.md", "-b.md"} {
		testutil.Write(t, dir, "notes/"+n, "---\ntype: note\ntitle: t\ntopic: nope\ndate: 2026-01-01\n---\n")
	}
	t.Chdir(filepath.Join(dir, "notes"))
	code, out, errs := run(t, "check", "--taxonomy", "../.taxidermist", "--json", "--", "-a.md", "-b.md")
	if code != 1 || strings.Count(out, `"value": "nope"`) != 2 {
		t.Errorf("exit %d\n%s%s", code, out, errs)
	}
}

func TestWarningsSummarisePerFolder(t *testing.T) {
	dir := testutil.CopyExample(t)
	t.Chdir(dir)
	for i, topic := range []string{"hiring", "hiring", "garden"} {
		testutil.Write(t, dir, "projects/infra/w"+strconv.Itoa(i)+".md", "---\ntype: Project Plan\ntitle: w\ntopic: "+topic+"\n---\n")
	}
	code, _, errs := run(t, "check")
	if code != 0 || !strings.Contains(errs, "3 warning(s)") ||
		!strings.Contains(errs, "projects/infra    3 file(s) say topic: hiring 2, garden 1") ||
		strings.Contains(errs, "w0.md") {
		t.Errorf("summary: exit %d\n%s", code, errs)
	}
	if _, _, errs := run(t, "check", "--verbose"); !strings.Contains(errs, "projects/infra/w0.md") ||
		!strings.Contains(errs, "[mismatch] topic: \"hiring\"") {
		t.Errorf("verbose:\n%s", errs)
	}
	if _, out, _ := run(t, "check", "--json"); !strings.Contains(out, `"kind": "mismatch"`) {
		t.Errorf("json:\n%s", out)
	}
	if _, out, _ := run(t, "check", "--toon"); !strings.Contains(out, "warnings[3]{file,kind,field,value,why}:") {
		t.Errorf("toon:\n%s", out)
	}
	if _, _, errs := run(t, "check", "--kind", "segment"); strings.Contains(errs, "warning") {
		t.Errorf("--kind segment kept warnings:\n%s", errs)
	}
}

func TestSegmentFaultsPrintOncePerFolder(t *testing.T) {
	dir := testutil.CopyExample(t)
	t.Chdir(dir)
	for _, n := range []string{"a", "b", "c"} {
		testutil.Write(t, dir, "projects/foobar/"+n+".md", "---\ntype: Project Plan\ntitle: x\ntopic: infra\n---\n")
	}
	code, _, errs := run(t, "check")
	if code != 1 || strings.Count(errs, "[segment]") != 1 || !strings.Contains(errs, "projects/foobar/  (3 file(s))") {
		t.Errorf("summary: exit %d\n%s", code, errs)
	}
	if _, _, errs := run(t, "check", "--verbose"); strings.Count(errs, "[segment]") != 3 {
		t.Errorf("verbose:\n%s", errs)
	}
}

func TestHintsNameTheRepoInvocation(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	dir := testutil.CopyExample(t)
	t.Chdir(dir)
	scope := ".taxidermist.yaml"
	b, _ := os.ReadFile(scope)
	_ = os.WriteFile(scope, []byte(string(b)+"invocation: bin/tax {command}\n"), 0o644)
	run(t, "docs")
	testutil.Write(t, dir, "projects/infra/w.md", "---\ntype: Project Plan\ntitle: w\ntopic: hiring\n---\n")
	if _, _, errs := run(t, "check"); !strings.Contains(errs, "  -> bin/tax check --verbose lists each file") {
		t.Errorf("warnings hint:\n%s", errs)
	}
	gitIn(t, dir, "init", "-q")
	gitIn(t, dir, "add", "-A")
	gitIn(t, dir, "commit", "-qm", "init")
	p := ".taxidermist/types/person.yaml"
	b, _ = os.ReadFile(p)
	_ = os.WriteFile(p, []byte(strings.Replace(string(b), "How you know them.", "How you met.", 1)), 0o644)
	gitIn(t, dir, "add", p)
	if _, _, errs := run(t, "hook"); !strings.Contains(errs, "  -> bin/tax docs   then re-stage") {
		t.Errorf("hook hint:\n%s", errs)
	}
}

// moveDocs points the copied example's docs at a folder of its own and regenerates it.
func moveDocs(t *testing.T, dir string) {
	t.Helper()
	cfg := filepath.Join(dir, ".taxidermist.yaml")
	b, _ := os.ReadFile(cfg)
	_ = os.WriteFile(cfg, []byte(strings.Replace(string(b), "docs: .taxidermist/format", "docs: formatting-docs", 1)), 0o644)
	_ = os.RemoveAll(filepath.Join(dir, ".taxidermist", "format"))
}

func TestConfigIsFoundFromTheWorkingDirectory(t *testing.T) {
	dir := testutil.CopyExample(t)
	t.Chdir(dir)
	if code, out, errs := run(t, "check"); code != 0 {
		t.Fatalf("exit %d\n%s%s", code, out, errs)
	}
}

func TestADocsFolderTakesEveryPageAndCheckSkipsIt(t *testing.T) {
	dir := testutil.CopyExample(t)
	moveDocs(t, dir)
	t.Chdir(dir)
	if code, out, errs := run(t, "docs"); code != 0 {
		t.Fatalf("docs: exit %d\n%s%s", code, out, errs)
	}
	for _, p := range []string{"formatting-docs/README.md", "formatting-docs/note.md", "formatting-docs/vocabularies/team.md"} {
		if _, err := os.Stat(p); err != nil {
			t.Errorf("%s not written", p)
		}
	}
	b, _ := os.ReadFile("formatting-docs/site.md")
	n, _ := os.ReadFile("formatting-docs/note.md")
	for file, want := range map[string]string{"site.md": "(../config/teams.yaml)", "note.md": "[../.taxidermist/traits.yaml](../.taxidermist/traits.yaml)"} {
		body := map[string][]byte{"site.md": b, "note.md": n}[file]
		if !strings.Contains(string(body), want) {
			t.Errorf("%s lacks %q", file, want)
		}
	}
	if code, out, errs := run(t, "docs", "--check"); code != 0 {
		t.Errorf("docs --check: exit %d\n%s%s", code, out, errs)
	}
	// Under a root of `.` the generated pages, with their fill-in templates, would be governed.
	cfg, _ := os.ReadFile(".taxidermist.yaml")
	root := strings.Replace(string(cfg), "- notes\n- people\n- meetings\n- projects\n- config\n", "- .\n", 1)
	_ = os.WriteFile(".taxidermist.yaml", []byte(root), 0o644)
	if code, out, errs := run(t, "check"); code != 0 {
		t.Errorf("check reads the docs folder: exit %d\n%s%s", code, out, errs)
	}
}

func TestDocsRefusesAFolderWithHandWrittenPages(t *testing.T) {
	dir := testutil.CopyExample(t)
	moveDocs(t, dir)
	t.Chdir(dir)
	testutil.Write(t, dir, "formatting-docs/mine.md", "# mine\n")
	for _, args := range [][]string{{"docs"}, {"docs", "--check"}} {
		code, _, errs := run(t, args...)
		if code != 2 || !strings.Contains(errs, "mine.md") {
			t.Errorf("%v: exit %d\n%s", args, code, errs)
		}
	}
	if _, err := os.Stat("formatting-docs/mine.md"); err != nil {
		t.Error("the hand-written page was deleted")
	}
}

func TestDocsCheckWithNoFolderIsNotAFault(t *testing.T) {
	dir := testutil.CopyExample(t)
	moveDocs(t, dir)
	t.Chdir(dir)
	code, out, _ := run(t, "docs", "--check")
	if code != 0 || !strings.Contains(out, "formatting-docs: not generated") {
		t.Errorf("exit %d\n%s", code, out)
	}
}

func TestTheOldLayoutStillWorksAndSaysSo(t *testing.T) {
	dir := testutil.CopyExample(t)
	cfg := filepath.Join(dir, ".taxidermist.yaml")
	b, _ := os.ReadFile(cfg)
	old := strings.Replace(strings.Replace(string(b), "taxonomy: .taxidermist\n", "", 1), "docs: .taxidermist/format\n", "", 1)
	_ = os.Remove(cfg)
	testutil.Write(t, dir, ".taxidermist/scope.yaml", old)
	t.Chdir(dir)
	if err := os.Rename(".taxidermist", "taxonomy"); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"check"}, {"check", "--taxonomy", "taxonomy"}} {
		code, out, errs := run(t, args...)
		if code != 0 || !strings.Contains(errs, "taxonomy/scope.yaml is the old layout; see the README's Config file section") {
			t.Errorf("%v: exit %d\n%s%s", args, code, out, errs)
		}
	}
}

func TestHookRunsDocsCheckForAStagedConfigAndAStagedDocsFile(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	dir := testutil.CopyExample(t)
	moveDocs(t, dir)
	t.Chdir(dir)
	if code, _, errs := run(t, "docs"); code != 0 {
		t.Fatal(errs)
	}
	gitIn(t, dir, "init", "-q")
	gitIn(t, dir, "add", "-A")
	gitIn(t, dir, "commit", "-qm", "init")

	// A page in the docs folder edited by hand is stale, and staging it says so.
	p := "formatting-docs/note.md"
	b, _ := os.ReadFile(p)
	_ = os.WriteFile(p, append(b, "edited\n"...), 0o644)
	gitIn(t, dir, "add", p)
	if code, _, errs := run(t, "hook"); code != 1 || !strings.Contains(errs, "formatting-docs is stale") {
		t.Fatalf("staged docs file: exit %d\n%s", code, errs)
	}
	gitIn(t, dir, "reset", "-q", "--hard")

	// The config moves where the docs go, so staging it must recheck them.
	cfg, _ := os.ReadFile(".taxidermist.yaml")
	if err := os.Rename("formatting-docs", "other-docs"); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(".taxidermist.yaml", append([]byte(strings.Replace(string(cfg), "docs: formatting-docs", "docs: other-docs", 1)), "# touched\n"...), 0o644)
	b, _ = os.ReadFile("other-docs/README.md")
	_ = os.WriteFile("other-docs/README.md", append(b, "stale\n"...), 0o644)
	gitIn(t, dir, "add", ".taxidermist.yaml")
	if code, _, errs := run(t, "hook"); code != 1 || !strings.Contains(errs, "other-docs is stale") {
		t.Fatalf("staged config: exit %d\n%s", code, errs)
	}
}
