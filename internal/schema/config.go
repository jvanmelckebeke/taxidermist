package schema

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"go.yaml.in/yaml/v3"
)

// Segment ties the names directly under a directory to a vocabulary or a pattern:
// the first path component below Dir, a folder name or the stem of a page sitting
// directly there, must be an allowed value.
type Segment struct {
	Path       string // as written, ending in `/*`
	Dir        string // Path without the `/*`, relative to Base
	Vocabulary string
	Pattern    *regexp.Regexp
	Field      string // a frontmatter field expected to agree with the folder; disagreeing warns
	Values     []Def  // the vocabulary's definitions; nil for a pattern
}

// ConfigName is the config file that holds the roots, the docs folder and the rest of
// what a repo says about how taxidermist runs in it.
const ConfigName = ".taxidermist.yaml"

// legacyName is the config of the old layout, which sat inside the schema folder.
const legacyName = "scope.yaml"

// DefaultTaxonomy is the schema folder a config names when it does not say.
const DefaultTaxonomy = ".taxidermist"

// rawConfig is the config file as written. The old scope.yaml has the same keys minus
// `taxonomy` and `docs`.
type rawConfig struct {
	Taxonomy   string       `yaml:"taxonomy"`
	Docs       string       `yaml:"docs"`
	Roots      []string     `yaml:"roots"`
	Ungoverned string       `yaml:"ungoverned"`
	Invocation string       `yaml:"invocation"`
	Segments   []rawSegment `yaml:"segments"`
}

func (r *rawConfig) UnmarshalYAML(n *yaml.Node) error {
	if err := strict(n, "the config", "taxonomy", "docs", "roots", "ungoverned", "invocation", "segments"); err != nil {
		return err
	}
	type plain rawConfig
	return n.Decode((*plain)(r))
}

// legacyConfig is the old scope.yaml.
type legacyConfig rawConfig

func (r *legacyConfig) UnmarshalYAML(n *yaml.Node) error {
	if err := strict(n, "the config", "roots", "ungoverned", "invocation", "segments"); err != nil {
		return err
	}
	type plain legacyConfig
	return n.Decode((*plain)(r))
}

// where says which config file and schema folder a Load reads.
type where struct {
	config string // the config file
	dir    string // the schema folder
	legacy bool   // config is dir/scope.yaml
}

func exists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

// locate finds the config and the schema folder. With a folder given, the config is
// `.taxidermist.yaml` beside it. Without one, it is `.taxidermist.yaml` in the working
// directory and names the folder itself. The old `<dir>/scope.yaml` is still read when
// no `.taxidermist.yaml` exists, and both existing is a half-done move.
func locate(dir string) (where, error) {
	if dir != "" {
		abs, err := filepath.Abs(dir)
		if err != nil {
			return where{}, err
		}
		if st, err := os.Stat(abs); err != nil || !st.IsDir() {
			return where{}, errf("%s is not a directory. Pass --taxonomy DIR.", dir)
		}
		return decide(filepath.Join(filepath.Dir(abs), ConfigName), abs)
	}
	wd, err := os.Getwd()
	if err != nil {
		return where{}, err
	}
	cfg := filepath.Join(wd, ConfigName)
	if exists(cfg) {
		var c rawConfig
		if err := readFile(cfg, &c); err != nil {
			return where{}, err
		}
		folder := c.Taxonomy
		if folder == "" {
			folder = DefaultTaxonomy
		}
		return decide(cfg, filepath.Join(wd, filepath.FromSlash(folder)))
	}
	return decide(cfg, filepath.Join(wd, "taxonomy"))
}

func decide(cfg, dir string) (where, error) {
	old := filepath.Join(dir, legacyName)
	switch {
	case exists(cfg) && exists(old):
		return where{}, errf("both %s and %s exist, which is a half-done move. Keep %s and delete %s.",
			Display(cfg), Display(old), ConfigName, Display(old))
	case exists(cfg):
		if st, err := os.Stat(dir); err != nil || !st.IsDir() {
			return where{}, errf("%s names the schema folder %s, which is not a directory.", Display(cfg), Display(dir))
		}
		if err := checkNamed(cfg, dir); err != nil {
			return where{}, err
		}
		return where{config: cfg, dir: dir}, nil
	case exists(old):
		return where{config: old, dir: dir, legacy: true}, nil
	}
	return where{}, errf("no %s at %s and no %s. Run from the repo root, or pass --taxonomy DIR.",
		ConfigName, Display(filepath.Dir(cfg)), Display(old))
}

// checkNamed rejects a config whose `taxonomy:` is not the folder it is being loaded
// with. The flag reaches only the folder beside the config, so `taxonomy:` must name
// one, and a caller passing another folder must not get this config's roots applied to it.
func checkNamed(cfg, dir string) error {
	var c rawConfig
	if err := readFile(cfg, &c); err != nil {
		return err
	}
	if c.Taxonomy == "" {
		return nil
	}
	name := filepath.Clean(filepath.FromSlash(c.Taxonomy))
	if name == "." || name == ".." || strings.ContainsRune(name, filepath.Separator) {
		return errf("%s sets `taxonomy: %s`; it must name a folder directly beside the config.", Display(cfg), c.Taxonomy)
	}
	if want := filepath.Join(filepath.Dir(cfg), name); want != dir {
		return errf("%s sets `taxonomy: %s`, but the schema folder being loaded is %s.", Display(cfg), c.Taxonomy, Display(dir))
	}
	return nil
}

func readFile(path string, out any) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if err := yaml.Unmarshal(raw, out); err != nil {
		return errf("%s: %v", filepath.Base(path), err)
	}
	return nil
}

// loadConfig reads the config: the roots, how it treats unknown doctypes, how the repo
// runs taxidermist and where the docs go. It returns the segment rules, which bind once
// the vocabularies have loaded.
func (s *Schema) loadConfig(w where) ([]rawSegment, error) {
	var c rawConfig
	if w.legacy {
		var old legacyConfig
		if err := readFile(w.config, &old); err != nil {
			return nil, err
		}
		c = rawConfig(old)
	} else if err := readFile(w.config, &c); err != nil {
		return nil, err
	}
	name := filepath.Base(w.config)
	s.Roots, s.Ungoverned = c.Roots, c.Ungoverned
	if s.Ungoverned == "" {
		s.Ungoverned = "error"
	}
	if s.Ungoverned != "error" && s.Ungoverned != "report" {
		return nil, errf("%s sets `ungoverned: %s`; it takes `error` or `report`.", name, s.Ungoverned)
	}
	s.Invocation = strings.TrimSpace(c.Invocation)
	if s.Invocation == "" {
		s.Invocation = "taxidermist"
	}
	if !strings.Contains(s.Invocation, "{command}") {
		s.Invocation += " {command}"
	}
	s.DocsDir = filepath.Join(s.Dir, "format")
	if c.Docs != "" {
		s.DocsDir = filepath.Join(s.Base, filepath.FromSlash(c.Docs))
	}
	return c.Segments, nil
}

// checkDocsDir rejects a docs folder that is, or contains, the schema folder, the
// config's folder or a governed root. Generated pages there would be read as schema or
// as governed pages, `check` skips everything under the docs folder, and `docs` deletes
// the pages it no longer generates.
func (s *Schema) checkDocsDir() error {
	type kept struct{ path, what string }
	bad := []kept{{s.Dir, "the schema folder"}, {s.Base, "the folder holding the config"}}
	for _, r := range s.Roots {
		bad = append(bad, kept{filepath.Clean(filepath.Join(s.Base, r)), "a governed root"})
	}
	for _, k := range bad {
		if k.path == s.DocsDir || strings.HasPrefix(k.path, s.DocsDir+string(filepath.Separator)) {
			return errf("`docs: %s` is or contains %s (%s). Name a folder of its own for the generated pages.",
				Display(s.DocsDir), k.what, Display(k.path))
		}
	}
	return nil
}

// loadExempt reads exempt.yaml.
func (s *Schema) loadExempt() error {
	var exempt struct {
		Exempt []Exemption `yaml:"exempt"`
	}
	if err := readStrict(s.Dir, "exempt.yaml", &exempt, "exempt"); err != nil {
		return err
	}
	for i, e := range exempt.Exempt {
		if e.Paths == "" {
			return errf("exempt.yaml entry %d has no `paths:` glob.", i+1)
		}
	}
	s.Exempt = exempt.Exempt
	return nil
}

// loadSegments binds the config's segment rules.
func (s *Schema) loadSegments(segments []rawSegment) error {
	for i, r := range segments {
		seg, err := s.segment(r)
		if err != nil {
			return errf("%s segment %d: %v", s.ConfigFile, i+1, err)
		}
		s.Segments = append(s.Segments, seg)
	}
	return nil
}

type rawSegment struct {
	Path       string `yaml:"path"`
	Vocabulary string `yaml:"vocabulary"`
	Pattern    string `yaml:"pattern"`
	Field      string `yaml:"field"`
}

func (r *rawSegment) UnmarshalYAML(n *yaml.Node) error {
	if err := strict(n, "a segment", "path", "vocabulary", "pattern", "field"); err != nil {
		return err
	}
	type plain rawSegment
	return n.Decode((*plain)(r))
}

type Exemption struct {
	Paths string   `yaml:"paths"`
	Omit  []string `yaml:"omit"`
	Why   string   `yaml:"why"`
}

func (e *Exemption) UnmarshalYAML(n *yaml.Node) error {
	if err := strict(n, "an exemption", "paths", "omit", "why"); err != nil {
		return err
	}
	type plain Exemption
	return n.Decode((*plain)(e))
}

func (s *Schema) segment(r rawSegment) (*Segment, error) {
	dir, ok := strings.CutSuffix(r.Path, "/*")
	if !ok || dir == "" || strings.ContainsAny(dir, "*?[") {
		return nil, fmt.Errorf("`path: %s` must be a directory followed by `/*`, with no other wildcard", r.Path)
	}
	seg := &Segment{Path: r.Path, Dir: filepath.ToSlash(filepath.Clean(dir)), Vocabulary: r.Vocabulary, Field: r.Field}
	switch {
	case (r.Vocabulary == "") == (r.Pattern == ""):
		return nil, fmt.Errorf("`%s` needs exactly one of `vocabulary:` and `pattern:`", r.Path)
	case r.Vocabulary != "":
		v, ok := s.Vocabularies[r.Vocabulary]
		if !ok {
			return nil, fmt.Errorf("`%s` names vocabulary `%s`, and vocabularies/%s.yaml does not exist", r.Path, r.Vocabulary, r.Vocabulary)
		}
		seg.Values = v.Defs
	default:
		re, err := regexp.Compile(r.Pattern)
		if err != nil {
			return nil, fmt.Errorf("`%s` pattern: %v", r.Path, err)
		}
		seg.Pattern = re
	}
	return seg, nil
}

// GovernedRoots returns the absolute roots the config declares. A root is a directory,
// governed recursively, or a single file, which governs that file alone. A listed root
// that does not exist is a fault in the config, not a reason to quietly check less: a
// typo would otherwise drop a whole area from the gate and every commit would pass.
func (s *Schema) GovernedRoots() ([]string, error) {
	if len(s.Roots) == 0 {
		return nil, errf("%s declares no roots, so nothing would be checked. "+
			"List the directories or files this schema governs, relative to %s.", s.ConfigFile, Display(s.Base))
	}
	var out, missing []string
	for _, r := range s.Roots {
		p := filepath.Clean(filepath.Join(s.Base, r))
		if _, err := os.Stat(p); err != nil {
			missing = append(missing, r)
			continue
		}
		out = append(out, p)
	}
	if len(missing) > 0 {
		return nil, errf("%s lists %s, which do not exist under %s. Fix the path or drop the root.",
			s.ConfigFile, strings.Join(missing, ", "), Display(s.Base))
	}
	return out, nil
}

// Display shows a path relative to the working directory when it sits under it.
func Display(p string) string {
	wd, err := os.Getwd()
	if err != nil {
		return p
	}
	rel, err := filepath.Rel(wd, p)
	if err != nil || strings.HasPrefix(rel, "..") {
		return p
	}
	return filepath.ToSlash(rel)
}
