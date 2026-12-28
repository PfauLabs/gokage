package load

import (
	"bytes"
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/PfauLabs/gokage/internal/facts"
)

var (
	// envSample finds .env.example, env.sample, .env.prod.template and sample.env.
	envSample = regexp.MustCompile(`^\.?env[._-](example|sample|dist|template|default|tmpl)$|^\.env\.[\w.-]+\.(example|sample|dist|template)$|^(example|sample)\.env$`)
	readme    = regexp.MustCompile(`(?i)^readme\b`)
	variable  = regexp.MustCompile(`\b[A-Z][A-Z0-9_]{3,}\b`)
	// ofTools finds variables that Compose, a build tool or a common image reads.
	ofTools = regexp.MustCompile(`^(COMPOSE_\w+|DOCKER_\w+|NODE_ENV|TZ|MONGO_INITDB_\w+|POSTGRES_(USER|PASSWORD|DB)|(MYSQL|MARIADB)_ROOT_PASSWORD|MINIO_ROOT_\w+|KAFKA_\w+)$`)
	envLine = regexp.MustCompile(`^\s*(?:export\s+)?([A-Z][A-Z0-9_]{3,})\s*=`)
	// notNow finds texts about other versions than this one.
	notNow = regexp.MustCompile(`(?i)change|releas|history|backlog|summary|resolved|prompt|review|postmortem|incident|(^|/)(cr|bugs?|issues?|llm|notes?|templates?|plugins?|third_party)/|roadmap|plan|design|proposal|rfc|\badr|spec|migrat|upgrad|version|archive|blog|legacy|deprecat|todo|research|draft|idea|v\d|reports?/|/posts/|\d{4}-\d\d-\d\d`)
	// runner finds the variables that every job on GitHub has.
	runner = regexp.MustCompile(`^(GITHUB_(ACTIONS?|ACTOR|API_URL|BASE_REF|ENV|EVENT_NAME|EVENT_PATH|HEAD_REF|JOB|OUTPUT|PATH|REF|REF_NAME|REF_TYPE|REPOSITORY|REPOSITORY_OWNER|RUN_ATTEMPT|RUN_ID|RUN_NUMBER|SERVER_URL|SHA|STEP_SUMMARY|WORKFLOW|WORKSPACE)|RUNNER_\w+)$`)
	fence  = regexp.MustCompile("^\\s*(?:>\\s*)?(?:```+|~~~+)\\s*\\{?\\.?([\\w-]*)")
	// shells are the languages of a block of code with commands, or with anything.
	shells       = regexp.MustCompile(`(?i)^(|sh|bash|zsh|fish|shell|shell-session|shellsession|console|terminal|text|txt|powershell|ps1|pwsh|cmd|bat|make|makefile)$`)
	speaks       = regexp.MustCompile(`#\s*(gokage:ignore\S*\s[^\n]*)`)
	speaksInText = regexp.MustCompile(`^\s*<!--\s*(gokage:ignore\S*\s[^\n]*)`)
)

// sampleData finds examples that belong to a demonstration or a test.
var sampleData = regexp.MustCompile(`(?i)(^|/)(demo[\w-]*|assets|tests?|e2e|testdata)/`)

// envValue finds settings that take the name of a variable, as in `token_env: GITHUB_TOKEN`.
var envValue = regexp.MustCompile(`(?i:env\w*)["']?\s*[:=]\s*["']?([A-Z][A-Z0-9_]{3,})\b`)

// planned finds remarks behind a command.
var planned = regexp.MustCompile(`(?i)(#|//).*\b(planned|todo|not (yet )?(implemented|supported|available)|future|proposed|coming soon|upcoming)\b|\bif you add\b|--+>|\s(→|➜)\s`)

// block is where a line of a text stands.
type block int8

const (
	outside    block = iota
	ofCommands       // in a block of code for a shell, or without a language
	ofCode           // in another one
)

// fence tells whether a line begins or ends a block of code, and what follows.
func (b block) fence(line string) (next block, ok bool) {
	m := fence.FindStringSubmatch(line)
	switch {
	case m == nil:
		return b, false
	case b != outside:
		return outside, true
	case shells.MatchString(m[1]):
		return ofCommands, true
	}
	return ofCode, true
}

var old = regexp.MustCompile(`(?i)\b(outdated|superseded|obsolete|historical|history|removed|monorepo|built with (the|this)|no longer maintained|design (doc|document|record|proposal)|status\W{1,5}(draft|proposal|proposed|planned|completed?|done|fixed|resolved))\b`)

// outdated tells whether a text says at its top that it is not about the present. A status may stand below its
// heading.
func outdated(lines []string) bool {
	return old.MatchString(strings.Join(lines[:min(len(lines), 12)], "\n"))
}

// maxText is the size up to which a file is searched. Larger ones are data.
const maxText = 3 << 20

// name is what a text offers.
type name struct {
	Kind facts.OfferKind
	Text string
}

// use is a name in the documentation or in an example of an environment, behind a command such as `go run`.
type use struct {
	name
	command string
}

// offers finds what files for people name and what the project does not have. It reads more than the rest of
// the loader, so it only runs when a rule asks.
func (p *project) offers(tree []*treeFile, prog *facts.Program) *facts.Offered {
	out := &facts.Offered{}
	docs := newDocReader(p, tree)
	found := map[use][]facts.Place{}
	named := map[string]bool{} // variables that the documentation knows
	unknown := &unknownNames{names: map[name]bool{}, similar: map[name]bool{}, families: map[name]string{}}
	var code []string
	others := foreignParts(p.root, tree)
	for _, f := range tree {
		base := filepath.Base(f.path)
		rel, err := filepath.Rel(p.root, f.path)
		if err != nil {
			continue
		}
		rel = filepath.ToSlash(rel)
		isDoc := strings.HasSuffix(base, ".md") || strings.HasSuffix(base, ".mdx")
		vendored := strings.HasPrefix(rel, "vendor/") || strings.Contains(rel, "/vendor/")
		offering := !vendored && (envSample.MatchString(base) && !sampleData.MatchString(rel) || isDoc && !notNow.MatchString(rel))
		switch {
		case offering && (others.of(rel) || isDoc && docs.foreign(rel)):
			// Its settings are read by code that gokage does not know, or by the libraries of that.
		case offering:
			src, err := p.overlay.read(f.path)
			if err != nil || len(src) > maxText {
				continue
			}
			lines := strings.Split(string(src), "\n")
			if isDoc {
				for i := range lines {
					for _, m := range envValue.FindAllStringSubmatch(lines[i], -1) {
						named[m[1]] = true
					}
					if readme.MatchString(base) { // it says what a library makes of the names
						for _, m := range variable.FindAllString(lines[i], -1) {
							named[m] = true
						}
					}
				}
				if outdated(lines) {
					continue
				}
				add := func(kind facts.OfferKind, command, text string, line, col int) {
					u := use{name{kind, text}, command}
					found[u] = append(found[u], place(rel, lines, line, col, text))
				}
				// Other texts are often for a part of the project, for a plan or about another one.
				if strings.EqualFold(rel, "README.md") {
					docs.commands(lines, add)
				}
				docs.examples(rel, lines, add)
			} else {
				for i, l := range lines {
					m := envLine.FindStringSubmatchIndex(l)
					if len(m) == 0 || runner.MatchString(l[m[2]:m[3]]) || ofTools.MatchString(l[m[2]:m[3]]) {
						continue
					}
					u := use{name{facts.OfferVariable, l[m[2]:m[3]]}, ""}
					found[u] = append(found[u], place(rel, lines, i, m[2], u.Text))
				}
			}
			out.Comments = append(out.Comments, spoken(rel, isDoc, lines)...)
		case isDoc || strings.HasPrefix(base, ".env") || isData(base):
		default:
			code = append(code, f.path)
		}
	}
	for u := range found {
		if u.Kind == facts.OfferVariable && !named[u.Text] {
			unknown.names[u.name] = true
		}
	}
	for _, pkg := range prog.Packages {
		for _, r := range pkg.References {
			unknown.names[name{facts.OfferName, r.Name}] = true
		}
	}
	if len(unknown.names) > 0 {
		p.search(append(code, p.hiddenFiles()...), nil, unknown)
	}
	for n := range unknown.names {
		if n.Kind == facts.OfferName {
			out.Missing = append(out.Missing, n.Text)
			delete(unknown.names, n)
		}
	}
	slices.Sort(out.Missing)
	if len(unknown.names) > 0 {
		var immutable []string
		others := testSettings(tree)
		for _, pkg := range p.pkgs {
			to := &others
			if p.immutable(pkg) {
				to = &immutable
			} else if within(p.root, pkg.Dir) {
				continue
			}
			for _, name := range pkg.GoFiles {
				*to = append(*to, filepath.Join(pkg.Dir, name))
			}
		}
		p.search(others, immutable, unknown)
	}

	own := ownSamples(found, unknown.names)
	for u, at := range found {
		if u.Kind == facts.OfferVariable {
			at = slices.DeleteFunc(at, func(p facts.Place) bool { return !own[p.Path] })
		}
		if len(at) > 0 && (u.Kind != facts.OfferVariable || unknown.names[u.name]) {
			out.Offers = append(out.Offers, facts.Offer{Kind: u.Kind, Name: u.Text, Command: u.command, At: at, Similar: unknown.similar[u.name]})
		}
	}
	slices.SortFunc(out.Offers, func(a, b facts.Offer) int {
		return cmp.Or(cmp.Compare(a.At[0].Path, b.At[0].Path), cmp.Compare(a.At[0].Line, b.At[0].Line), cmp.Compare(a.At[0].Column, b.At[0].Column), cmp.Compare(a.Command, b.Command), cmp.Compare(a.Kind, b.Kind))
	})
	return out
}

// hiddenFiles lists the files in directories such as .github, which the tree of the project leaves out.
func (p *project) hiddenFiles() []string {
	entries, err := os.ReadDir(p.root)
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		if !strings.HasPrefix(e.Name(), ".") || slices.Contains([]string{".git", ".cache", ".venv", ".terraform", ".idea", ".vscode"}, e.Name()) {
			continue
		}
		if files, err := walk(filepath.Join(p.root, e.Name())); err == nil {
			for _, f := range files {
				if name := filepath.Base(f.path); !strings.HasSuffix(name, ".md") && !isData(name) {
					out = append(out, f.path)
				}
			}
		}
	}
	return out
}

// testSettings lists the YAML files in the directories testdata, which the tree leaves out. They show
// which variables the project hands on to other programs.
func testSettings(tree []*treeFile) []string {
	dirs := map[string]bool{}
	for _, f := range tree {
		dirs[filepath.Dir(f.path)] = true
	}
	var out []string
	for dir := range dirs {
		files, err := walk(filepath.Join(dir, "testdata"))
		if err != nil {
			continue // most have none
		}
		for _, f := range files {
			if ext := filepath.Ext(f.path); ext == ".yml" || ext == ".yaml" {
				out = append(out, f.path)
			}
		}
	}
	slices.Sort(out)
	return out
}

// ownSamples finds the examples of an environment for the project itself, which knows most of what they
// have. A tool that reads such files may have one with anything in it.
func ownSamples(found map[use][]facts.Place, unknown map[name]bool) map[string]bool {
	more := map[string]int{} // known names less the unknown ones
	for u, at := range found {
		if u.Kind != facts.OfferVariable {
			continue
		}
		for _, p := range at {
			if unknown[u.name] {
				more[p.Path]--
			} else {
				more[p.Path]++
			}
		}
	}
	out := map[string]bool{}
	for file, n := range more {
		out[file] = n > 0
	}
	return out
}

// parts are the directories of a project that hold a package of another language.
type parts map[string]bool

// foreignParts finds the directories with a manifest of another language and no Go file, such as a web
// interface or a client in Python.
func foreignParts(root string, tree []*treeFile) parts {
	manifest, hasGo := map[string]bool{}, map[string]bool{}
	for _, f := range tree {
		dir, base := filepath.Split(f.path)
		rel, err := filepath.Rel(root, filepath.Clean(dir))
		if err != nil {
			continue
		}
		switch rel = filepath.ToSlash(rel); {
		case strings.HasSuffix(base, ".go"):
			hasGo[rel] = true
		case slices.Contains([]string{"package.json", "pyproject.toml", "requirements.txt", "setup.py", "Cargo.toml", "Gemfile", "composer.json", "build.gradle", "pom.xml"}, base):
			manifest[rel] = true
		}
	}
	out := parts{}
	for dir := range manifest {
		out[dir] = !hasGo[dir] && dir != "."
	}
	return out
}

// of tells whether a file is in one of them.
func (p parts) of(rel string) bool {
	for dir := path.Dir(rel); dir != "."; dir = path.Dir(dir) {
		if p[dir] {
			return true
		}
	}
	return false
}

func place(rel string, lines []string, line, col int, name string) facts.Place {
	at := utf8.RuneCountInString(lines[line][:col]) + 1
	return facts.Place{Path: rel, Line: line + 1, Column: at, EndCol: at + utf8.RuneCountInString(name)}
}

// isData finds files that name things without being code.
func isData(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".lock", ".sum", ".svg", ".png", ".jpg", ".gif", ".ico", ".pdf", ".map", ".rst", ".adoc", ".txt", ".csv", ".log", ".woff", ".woff2", ".ttf", ".zip", ".gz":
		return true
	}
	return false
}

// spoken finds comments for gokage: `# gokage:ignore rule reason` covers the next line, and
// `<!-- gokage:ignore rule reason -->` the next block of code.
func spoken(rel string, isDoc bool, lines []string) []facts.DocComment {
	pattern := speaks
	if isDoc {
		pattern = speaksInText
	}
	var out []facts.DocComment
	inside := outside
	for i, l := range lines {
		if next, ok := inside.fence(l); ok {
			inside = next
			continue
		}
		m := pattern.FindStringSubmatchIndex(l)
		if m == nil || isDoc && inside != outside { // a text may show how it is done
			continue
		}
		text, _, _ := strings.Cut(l[m[2]:m[3]], "-->")
		to := i + 1
		if isDoc {
			for fences := 0; to < len(lines)-1 && fences < 2; to++ {
				if fence.MatchString(lines[to]) {
					fences++
				}
			}
		}
		at := place(rel, lines, i, m[0], "")
		out = append(out, facts.DocComment{Path: rel, Comment: facts.Comment{Text: "//" + strings.TrimSpace(text), Line: i + 1, Column: at.Column, From: i + 1, To: to + 1, Alone: strings.TrimSpace(l[:m[0]]) == ""}})
	}
	return out
}

// unknownNames are names that no file has had so far.
type unknownNames struct {
	mu    sync.Mutex
	names map[name]bool
	// similar holds those with a name in the code that a library may turn into them.
	similar map[name]bool
	// families holds for a name one that begins with it.
	families map[name]string
}

// squeeze brings the ways to write a name together: log-level, log_level and LogLevel.
func squeeze(name string) string { return strings.ToLower(dashes.Replace(name)) }

var dashes = strings.NewReplacer("-", "", "_", "", ".", "")

// searched is what a search leaves in unknownNames.
type searched struct{ Names, Similar []name }

// search takes the names that stand in some files from u. The immutable ones have a version in their path.
// The cache remembers the answer as long as the names and all files stay the same.
func (p *project) search(files, immutable []string, u *unknownNames) {
	key := p.searchKey(files, immutable, u)
	var out searched
	if key != "" && p.store.get(key, &out) {
		clear(u.names)
		for _, n := range out.Names {
			u.names[n] = true
		}
		for _, n := range out.Similar {
			u.similar[n] = true
		}
		return
	}
	p.scan(append(files, immutable...), u)
	if key != "" {
		out = searched{sortedNames(u.names), sortedNames(u.similar)}
		_ = p.store.put(key, &out) // the next run searches again
	}
}

func sortedNames(names map[name]bool) []name {
	return slices.SortedFunc(maps.Keys(names), func(a, b name) int {
		return cmp.Or(cmp.Compare(a.Kind, b.Kind), cmp.Compare(a.Text, b.Text))
	})
}

// searchKey names all that a search depends on. It is empty if a file may still change without a new stamp,
// or has another text in an editor.
func (p *project) searchKey(files, immutable []string, u *unknownNames) string {
	if len(p.overlay) > 0 {
		return ""
	}
	stamps, now := make([]stamp, len(files)), time.Now()
	at := make([]int, len(files))
	for i := range at {
		at[i] = i
	}
	var unsettled atomic.Bool
	forEach(at, func(i int) {
		info, err := os.Stat(files[i]) // of what a link leads to
		if err != nil || !info.Mode().IsRegular() {
			return // nobody can read it
		}
		s, ok := stampIn(info, now)
		if !ok {
			unsettled.Store(true)
		}
		stamps[i] = s
	})
	if unsettled.Load() {
		return ""
	}
	h := sha256.New()
	fmt.Fprintf(h, "search %d\n%v\n%v\n%q\n%v\n", facts.Version, sortedNames(u.names), sortedNames(u.similar), files, stamps)
	for _, name := range immutable {
		fmt.Fprintln(h, name)
	}
	return hex.EncodeToString(h.Sum(nil))
}

// scan reads the files and takes the names in them from u.
func (p *project) scan(files []string, u *unknownNames) {
	variables, mentioned := map[string]name{}, map[string]name{}
	// Some libraries find the setting port in the variable APP_PORT. An option "default-owner" becomes one as well.
	tails, spelled := map[string][]name{}, map[string][]name{}
	for n := range u.names {
		if n.Kind == facts.OfferName {
			mentioned[n.Text] = n
			if one, plural := strings.CutSuffix(n.Text, "s"); plural {
				mentioned[one] = n
			}
			continue
		}
		variables[n.Text] = n
		spelled[squeeze(n.Text)] = append(spelled[squeeze(n.Text)], n)
		if _, rest, _ := strings.Cut(n.Text, "_"); strings.Contains(rest, "_") { // a prefix such as "ferry"
			spelled[squeeze(rest)] = append(spelled[squeeze(rest)], n)
		}
		for rest := n.Text; rest != ""; _, rest, _ = strings.Cut(rest, "_") {
			tails[squeeze(rest)] = append(tails[squeeze(rest)], n)
		}
	}
	forEach(files, func(file string) {
		if !strings.HasSuffix(file, ".go") { // code is never that large
			if info, err := os.Stat(file); err != nil || info.Size() > maxText {
				return
			}
		}
		src, _, err := p.read(file)
		if err != nil || bytes.IndexByte(src[:min(len(src), 512)], 0) >= 0 {
			return
		}
		isGo := strings.HasSuffix(file, ".go")
		binds := isGo && bytes.Contains(src, []byte(".BindEnv("))
		var known, similar []name
		families := map[name][]string{}
		tokens(src, isGo, func(token string, computed, said, remark bool) {
			if n, ok := mentioned[token]; ok && !remark {
				known = append(known, n)
			} else if len(mentioned) > 0 && isGo && !remark && !said {
				// store.LimitReached stands for LimitReachedDaily and LimitReachedMonthly.
				for i := 1; i < len(token); i++ {
					if token[i] < 'A' || 'Z' < token[i] {
						continue
					}
					if n, ok := mentioned[token[:i]]; ok {
						families[n] = append(families[n], token)
					}
				}
			}
			if len(variables) == 0 {
				return
			}
			if n, ok := variables[token]; ok {
				known = append(known, n)
			} else if strings.HasSuffix(token, "_") && len(token) > 2 {
				for text, n := range variables {
					if strings.HasPrefix(text, token) {
						known = append(known, n)
					}
				}
			}
			if computed && strings.HasPrefix(token, "_") && len(token) > 2 { // prefix + "_URL"
				for text, n := range variables {
					if strings.HasSuffix(text, token) {
						known = append(known, n)
					}
				}
			}
			if isGo && said {
				known = append(known, spelled[squeeze(token)]...)
				if binds { // viper adds a prefix that stands somewhere else
					known = append(known, tails[squeeze(token)]...)
				}
			}
			similar = append(similar, tails[squeeze(token)]...)
		})
		u.mu.Lock()
		defer u.mu.Unlock()
		for n, members := range families {
			for _, m := range members {
				if first := u.families[n]; first == "" {
					u.families[n] = m
				} else if first != m {
					known = append(known, n)
				}
			}
		}
		for _, n := range known {
			delete(u.names, n)
		}
		for _, n := range similar {
			u.similar[n] = true
		}
	})
}

// addedTo finds the end of `prefix + "`.
var addedTo = regexp.MustCompile(`[\w)\]]\s*\+\s*"$`)

// tokens gives the words of a text, with dashes and underscores. A word is computed when it comes after a
// variable, as in `prefix + "_URL"`. It is said when it stands in a text of a Go file, and always in other
// files. A remark is in a comment of a Go file.
func tokens(src []byte, isGo bool, visit func(token string, computed, said, remark bool)) {
	isPart := func(c byte) bool {
		return c == '_' || c == '-' || '0' <= c && c <= '9' || 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z'
	}
	var in byte // what ends the text or the comment around the place, 0 in code
	for i := 0; i < len(src); {
		if isGo {
			switch c := src[i]; {
			case in == 0 && c == '/' && i+1 < len(src) && (src[i+1] == '/' || src[i+1] == '*'):
				in = map[byte]byte{'/': '\n', '*': '/'}[src[i+1]]
				i += 2
				continue
			case in == 0 && (c == '"' || c == '`' || c == '\''):
				in = c
				i++
				continue
			case c == '\\' && (in == '"' || in == '\''):
				i += 2
				continue
			case in != 0 && c == in && (in != '/' || src[i-1] == '*'), c == '\n' && in == '"':
				in = 0
				i++
				continue
			}
		}
		if src[i] == '%' && i+2 < len(src) && (src[i+1] == 's' || src[i+1] == 'v') && isPart(src[i+2]) {
			i += 2
		}
		start := i
		for i < len(src) && isPart(src[i]) {
			i++
		}
		if i > start {
			visit(string(src[start:i]), addedTo.Match(src[max(0, start-20):start]), !isGo || in == '"' || in == '`', in == '\n' || in == '/')
		} else {
			i++
		}
	}
}
