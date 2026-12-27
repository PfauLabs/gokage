package load

import (
	"bytes"
	"cmp"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/PfauLabs/gokage/internal/facts"
)

var (
	// envSample finds .env.example, env.sample, .env.prod.template and sample.env.
	envSample = regexp.MustCompile(`^\.?env[._-](example|sample|dist|template|default|tmpl)$|^\.env\.[\w.-]+\.(example|sample|dist|template)$|^(example|sample)\.env$`)
	envLine   = regexp.MustCompile(`^\s*(?:export\s+)?([A-Z][A-Z0-9_]{3,})\s*=`)
	// notNow finds texts about other versions than this one.
	notNow = regexp.MustCompile(`(?i)change|release|history|roadmap|plan|design|proposal|rfc|\badr|spec|migrat|upgrad|version|archive|blog|legacy|deprecat|todo|research|draft|idea|v\d`)
	// noSuch finds flags that an example gives to show what a wrong one does, and --help, which every
	// command has. wrongFlag is the answer to a wrong one.
	noSuch = regexp.MustCompile(`(?i)^(help$|nope|bogus|foo|bar|your-|my-|some-|invalid|unknown|no-such|not-a|does-not|nonexist)`)
	// runner finds the variables that every job on GitHub has.
	runner    = regexp.MustCompile(`^(GITHUB_(ACTIONS?|ACTOR|API_URL|BASE_REF|ENV|EVENT_NAME|EVENT_PATH|HEAD_REF|JOB|OUTPUT|PATH|REF|REF_NAME|REF_TYPE|REPOSITORY|REPOSITORY_OWNER|RUN_ATTEMPT|RUN_ID|RUN_NUMBER|SERVER_URL|SHA|STEP_SUMMARY|WORKFLOW|WORKSPACE)|RUNNER_\w+)$`)
	wrongFlag = regexp.MustCompile(`(?i)(unknown|unrecognized|invalid|no such) (long )?(flag|option|argument)|flag provided but not defined`)
	major     = regexp.MustCompile(`^v\d+$`)
	fence     = regexp.MustCompile("^\\s*(```|~~~)")
	quoted    = regexp.MustCompile(`"[^"]*"|'[^']*'|` + "`[^`]*`")
	ends      = regexp.MustCompile(`\s--\s|\s--$|[|;#<>]|&&|\$\(`)
	long      = regexp.MustCompile(`(?:^|\s)--([A-Za-z][\w-]*\w)`)
	speaks    = regexp.MustCompile(`(?:#|<!--)\s*(gokage:ignore\S*\s[^\n]*)`)
)

// maxText is the size up to which a file is searched. Larger ones are data.
const maxText = 3 << 20

// name is what a text offers.
type name struct {
	flag bool
	text string
}

// use is a name in a call of a command, or in an example of an environment.
type use struct {
	name
	command string
}

// offers finds the settings that files for people name and that nothing knows. It reads more than
// the rest of the loader, so it only runs when a rule asks.
func (p *project) offers(tree []*treeFile, prog *facts.Program) *facts.Offered {
	out := &facts.Offered{}
	commands := p.commands(prog)
	found := map[use][]facts.Place{}
	unknown := &unknownNames{names: map[name]bool{}, similar: map[name]bool{}}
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
		offering := envSample.MatchString(base) || isDoc && len(commands) > 0 && !notNow.MatchString(rel)
		switch {
		case offering && others.of(rel):
			// Its settings are read by code that gokage does not know, or by the libraries of that.
		case offering:
			src, err := p.overlay.read(f.path)
			if err != nil || len(src) > maxText {
				continue
			}
			lines := strings.Split(string(src), "\n")
			if isDoc {
				usages(lines, commands, func(command, flag string, line, col int) {
					u := use{name{true, flag}, command}
					found[u] = append(found[u], place(rel, lines, line, col, flag))
				})
			} else {
				for i, l := range lines {
					m := envLine.FindStringSubmatchIndex(l)
					if len(m) == 0 || runner.MatchString(l[m[2]:m[3]]) {
						continue
					}
					u := use{name{false, l[m[2]:m[3]]}, ""}
					found[u] = append(found[u], place(rel, lines, i, m[2], u.text))
				}
			}
			out.Comments = append(out.Comments, spoken(rel, lines)...)
		case isDoc || strings.HasPrefix(base, ".env") || isData(base):
		default:
			code = append(code, f.path)
		}
	}
	for u := range found {
		unknown.names[u.name] = true
	}
	if len(found) == 0 {
		return out
	}
	for _, dir := range []string{".github", ".gitlab", ".circleci", ".devcontainer", ".docker"} {
		if files, err := walk(filepath.Join(p.root, dir)); err == nil {
			for _, f := range files {
				code = append(code, f.path)
			}
		}
	}
	p.search(code, unknown)
	if len(unknown.names) > 0 {
		var others []string
		for _, pkg := range p.pkgs {
			if !within(p.root, pkg.Dir) || p.immutable(pkg) {
				for _, name := range pkg.GoFiles {
					others = append(others, filepath.Join(pkg.Dir, name))
				}
			}
		}
		p.search(others, unknown)
	}

	for u, at := range found {
		if unknown.names[u.name] {
			out.Offers = append(out.Offers, facts.Offer{Name: u.text, Flag: u.flag, Command: u.command, At: at, Similar: unknown.similar[u.name]})
		}
	}
	slices.SortFunc(out.Offers, func(a, b facts.Offer) int {
		return cmp.Or(cmp.Compare(a.At[0].Path, b.At[0].Path), cmp.Compare(a.At[0].Line, b.At[0].Line), cmp.Compare(a.At[0].Column, b.At[0].Column), cmp.Compare(a.Command, b.Command))
	})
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

// commands lists the names of the commands of the project that say something.
func (p *project) commands(prog *facts.Program) map[string]bool {
	out := map[string]bool{}
	modules := map[string]bool{}
	for _, m := range prog.Modules {
		modules[m.Path] = true
	}
	for _, pkg := range p.pkgs {
		if pkg.Name != "main" || !modules[pkg.path()] && !within(p.root, pkg.Dir) {
			continue
		}
		name := path.Base(pkg.path())
		if major.MatchString(name) {
			name = path.Base(path.Dir(pkg.path()))
		}
		switch name {
		case "cmd", "main", "app", "server", "client", "cli", "tools", "tool", "example", "examples", "test", "run", "build", "src", "api", "web", "backend", "hack", "scripts", "script":
			continue
		}
		if len(name) > 2 {
			out[name] = true
		}
	}
	return out
}

// usages finds flags in the calls of commands in blocks of code.
func usages(lines []string, commands map[string]bool, add func(command, flag string, line, col int)) {
	inside, command := false, "" // the command goes on in the next line after a backslash
	for i, l := range lines {
		if fence.MatchString(l) {
			inside, command = !inside, ""
			continue
		}
		if !inside {
			continue
		}
		at := 0
		if command == "" {
			command, at = called(l, commands)
		}
		if command == "" {
			continue
		}
		// What stands in quotes or after `--` is for somebody else.
		rest := quoted.ReplaceAllStringFunc(l[at:], func(s string) string { return strings.Repeat("_", len(s)) })
		goesOn := strings.HasSuffix(strings.TrimRight(rest, " \t\r"), `\`)
		if end := ends.FindStringIndex(rest); end != nil {
			rest, goesOn = rest[:end[0]], false
		}
		wrong := i+1 < len(lines) && wrongFlag.MatchString(lines[i+1])
		for _, m := range long.FindAllStringSubmatchIndex(rest, -1) {
			if wrong || noSuch.MatchString(rest[m[2]:m[3]]) {
				continue
			}
			if m[3] < len(rest) && !strings.ContainsRune("= \t\r\\)]", rune(rest[m[3]])) {
				continue // --server.port has parts
			}
			add(command, rest[m[2]:m[3]], i, at+m[2])
		}
		if !goesOn {
			command = ""
		}
	}
}

var callee = regexp.MustCompile(`^\s*(?:[$>%]\s+)?(?:sudo\s+)?(?:[A-Z_][A-Z0-9_]*=\S*\s+)*(?:go\s+run\s+)?(?:[\w.~/-]*/)?([\w.-]+)(?:\s|$)`)

// registry finds the first part of the name of an image, such as ghcr.io/owner/ferry.
var registry = regexp.MustCompile(`(^|\s)[a-z0-9-]+(\.[a-z0-9-]+)*\.(io|com|dev|org|net)/`)

// called gives the command of the project that a line calls, and where its arguments begin.
func called(line string, commands map[string]bool) (string, int) {
	m := callee.FindStringSubmatchIndex(line)
	if len(m) == 0 || !commands[line[m[2]:m[3]]] || registry.MatchString(line[:m[2]]) && !strings.Contains(line[:m[2]], "go run ") {
		return "", 0
	}
	return line[m[2]:m[3]], m[3]
}

// spoken finds comments for gokage: `# gokage:ignore rule reason` covers the next line, and
// `<!-- gokage:ignore rule reason -->` the next block of code.
func spoken(rel string, lines []string) []facts.DocComment {
	var out []facts.DocComment
	for i, l := range lines {
		m := speaks.FindStringSubmatchIndex(l)
		if m == nil {
			continue
		}
		text, _, _ := strings.Cut(l[m[2]:m[3]], "-->")
		to := i + 1
		if strings.Contains(l, "<!--") {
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
}

// mayDeclare finds files other than those in Go that a flag may come from: programs in other languages,
// and specifications that are built into a command. A script or a sample of a configuration only uses what
// it hopes is there.
func mayDeclare(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".ts", ".tsx", ".js", ".jsx", ".mjs", ".cjs", ".py", ".rs", ".rb", ".java", ".kt", ".swift", ".c", ".cc", ".cpp", ".php", ".json", ".proto":
		return true
	}
	return false
}

// squeeze brings the ways to write a name together: log-level, log_level and LogLevel.
func squeeze(name string) string { return strings.ToLower(dashes.Replace(name)) }

var dashes = strings.NewReplacer("-", "", "_", "", ".", "")

// search takes the names that stand in some files from u.
func (p *project) search(files []string, u *unknownNames) {
	// A program that has --cache may take --no-cache as well. Some libraries make --log-level from a
	// field LogLevel, and find the setting port in the variable APP_PORT.
	flags, derived := map[string][]name{}, map[string][]name{}
	variables, tails := map[string]name{}, map[string][]name{}
	for n := range u.names {
		if n.flag {
			for _, form := range []string{n.text, strings.TrimPrefix(n.text, "no-")} {
				form = strings.ReplaceAll(form, "_", "-")
				flags[form] = append(flags[form], n)
				derived[squeeze(form)] = append(derived[squeeze(form)], n)
			}
			continue
		}
		variables[n.text] = n
		for rest := n.text; rest != ""; _, rest, _ = strings.Cut(rest, "_") {
			tails[squeeze(rest)] = append(tails[squeeze(rest)], n)
		}
	}
	forEach(files, func(file string) {
		info, err := os.Stat(file)
		if err != nil || info.Size() > maxText {
			return
		}
		src, _, err := p.read(file)
		if err != nil || bytes.IndexByte(src[:min(len(src), 512)], 0) >= 0 {
			return
		}
		isGo := strings.HasSuffix(file, ".go")
		takesFlags := len(flags) > 0 && !strings.HasSuffix(file, "_test.go") && (isGo || mayDeclare(file))
		if !within(p.root, file) || within(p.env.GOMODCACHE, file) { // a dependency adds a flag where it speaks of flags
			takesFlags = takesFlags && !within(p.env.GOROOT, file) && bytes.Contains(src, []byte("flag"))
		}
		var known, similar []name
		if m := onlyVerbs.Find(src); m != nil && takesFlags && isGo && bytes.Contains(src, []byte("lag")) {
			for form, names := range flags {
				if strings.Count(form, "-") >= bytes.Count(m, []byte("-")) {
					known = append(known, names...)
				}
			}
		}
		tokens(src, isGo, func(token string, computed, said bool) {
			if same := derived[squeeze(token)]; isGo {
				similar = append(similar, same...)
			} else if takesFlags {
				known = append(known, same...)
			}
			if takesFlags {
				dashed := strings.ReplaceAll(token, "_", "-")
				s := strings.Trim(dashed, "-")
				if said {
					known = append(known, flags[s]...)
				}
				if begins := strings.HasSuffix(dashed, "-"); len(s) > 1 && (begins || computed) { // "log-" + name
					for form, names := range flags {
						if begins && strings.HasPrefix(form, s+"-") || !begins && strings.HasSuffix(form, "-"+s) {
							known = append(known, names...)
						}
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
			similar = append(similar, tails[squeeze(token)]...)
		})
		u.mu.Lock()
		defer u.mu.Unlock()
		for _, n := range known {
			delete(u.names, n)
		}
		for _, n := range similar {
			u.similar[n] = true
		}
	})
}

// onlyVerbs finds formats that put a name together of nothing else, as in "%s-%s".
var onlyVerbs = regexp.MustCompile(`"(--)?%[sv](-%[sv])+"`)

// addedTo finds the end of `prefix + "`.
var addedTo = regexp.MustCompile(`[\w)\]]\s*\+\s*"$`)

// tokens gives the words of a text, with dashes and underscores. A word is computed when it comes after a
// verb of a format, as in "%s-dir", or after a variable, as in `prefix + "dir"`. It is said when it stands
// in a text of a Go file, and always in other files.
func tokens(src []byte, isGo bool, visit func(token string, computed, said bool)) {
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
		computed := false
		if src[i] == '%' && i+2 < len(src) && (src[i+1] == 's' || src[i+1] == 'v') && isPart(src[i+2]) {
			i += 2
			computed = true
		}
		start := i
		for i < len(src) && isPart(src[i]) {
			i++
		}
		if i > start {
			visit(string(src[start:i]), computed && src[start] == '-' || addedTo.Match(src[max(0, start-20):start]), !isGo || in == '"' || in == '`')
		} else {
			i++
		}
	}
}
