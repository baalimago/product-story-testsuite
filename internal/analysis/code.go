package analysis

import (
	"bytes"
	"encoding/json"
	"hash/fnv"
	"math"
	"path"
	"regexp"
	"strings"
)

// Code measures the agent's files at one version.
type Code struct {
	Files int `json:"files"` // tracked files the agent wrote, any kind
	// Source files only: languages, not config, docs or lock files.
	SourceFiles  int `json:"source_files"`
	CodeLines    int `json:"code_lines"` // not blank, not only a comment
	CommentLines int `json:"comment_lines"`
	BlankLines   int `json:"blank_lines"`
	// Tests the agent wrote: test files (or inline test modules) and the
	// test cases in them.
	TestFiles int `json:"test_files"`
	TestLines int `json:"test_lines"` // code lines in tests, also counted in CodeLines
	TestCases int `json:"test_cases"`
	// Direct dependencies declared in the build files.
	Dependencies int `json:"dependencies"`
	// Lines added and removed since the previous version's tag.
	Added   int `json:"lines_added"`
	Removed int `json:"lines_removed"`
}

// syntax is how comments look in a source language.
type syntax struct {
	line       []string // line comment starts
	blockStart string
	blockEnd   string
}

var (
	cLike = syntax{line: []string{"//"}, blockStart: "/*", blockEnd: "*/"}
	hash  = syntax{line: []string{"#"}}
)

// sources maps a file extension to its comment syntax. Anything not here
// is not counted as source.
var sources = map[string]syntax{
	".go": cLike, ".rs": cLike, ".java": cLike, ".kt": cLike, ".scala": cLike,
	".ts": cLike, ".tsx": cLike, ".mts": cLike, ".cts": cLike,
	".js": cLike, ".jsx": cLike, ".mjs": cLike, ".cjs": cLike,
	".c": cLike, ".h": cLike, ".cc": cLike, ".cpp": cLike, ".cs": cLike, ".swift": cLike, ".zig": cLike,
	".py": hash, ".rb": hash, ".sh": hash, ".bash": hash, ".ex": hash, ".exs": hash,
}

// testFile says whether a path is a test by the conventions of the
// languages psts knows.
func testFile(p string) bool {
	base := path.Base(p)
	switch {
	case strings.HasSuffix(base, "_test.go"),
		strings.Contains(base, ".test."), strings.Contains(base, ".spec."),
		strings.HasPrefix(base, "test_") && strings.HasSuffix(base, ".py"),
		strings.HasSuffix(base, "Test.java"), strings.HasSuffix(base, "Tests.java"),
		strings.HasPrefix(base, "Test") && strings.HasSuffix(base, ".java"),
		strings.HasPrefix(base, "test") && strings.HasSuffix(base, ".sh"):
		return true
	}
	for _, dir := range []string{"test/", "tests/", "__tests__/", "src/test/", "spec/"} {
		if strings.HasPrefix(p, dir) || strings.Contains(p, "/"+dir) {
			return true
		}
	}
	return false
}

// testCase matches one test case declaration: Go, Rust, Java/Kotlin,
// JavaScript/TypeScript test runners, Python.
var testCase = regexp.MustCompile(`(?m)^\s*(func Test[A-Z_]\w*\(|#\[(?:tokio::)?test\]|@Test\b|(?:it|test)(?:\.each\([^)]*\))?\s*\(\s*['"` + "`" + `]|def test_)`)

// inlineTests is where a Rust file's test module starts: everything after
// it is test code.
var inlineTests = regexp.MustCompile(`(?m)^\s*#\[cfg\(test\)\]`)

func measure(files []file) Code {
	var c Code
	for _, f := range files {
		c.Files++
		c.Dependencies += dependencies(f)
		if bytes.Contains(f.data[:min(len(f.data), 8000)], []byte{0}) {
			continue // binary
		}
		sx, ok := sources[path.Ext(f.path)]
		if !ok {
			continue
		}
		c.SourceFiles++
		isTest := testFile(f.path)
		testFrom := -1 // line index where inline tests start
		if !isTest {
			if loc := inlineTests.FindIndex(f.data); loc != nil {
				testFrom = bytes.Count(f.data[:loc[0]], []byte{'\n'})
			}
		}
		cases := len(testCase.FindAll(f.data, -1))
		if isTest || testFrom >= 0 || cases > 0 {
			c.TestFiles++
			c.TestCases += cases
		}
		code, comment, blank := countLines(f.data, sx, func(i int) {
			if isTest || (testFrom >= 0 && i >= testFrom) {
				c.TestLines++
			}
		})
		c.CodeLines += code
		c.CommentLines += comment
		c.BlankLines += blank
	}
	return c
}

// countLines classifies each line; onCode is called with the index of each
// code line.
func countLines(data []byte, sx syntax, onCode func(int)) (code, comment, blank int) {
	inBlock := false
	for i, raw := range strings.Split(strings.TrimSuffix(string(data), "\n"), "\n") {
		l := strings.TrimSpace(raw)
		switch {
		case inBlock:
			comment++
			if strings.Contains(l, sx.blockEnd) {
				inBlock = false
			}
		case l == "":
			blank++
		case sx.blockStart != "" && strings.HasPrefix(l, sx.blockStart):
			comment++
			inBlock = !strings.Contains(l[len(sx.blockStart):], sx.blockEnd)
		case hasAnyPrefix(l, sx.line):
			comment++
		default:
			code++
			onCode(i)
		}
	}
	return code, comment, blank
}

func hasAnyPrefix(s string, ps []string) bool {
	for _, p := range ps {
		if strings.HasPrefix(s, p) {
			return true
		}
	}
	return false
}

// dependencies counts the direct dependencies a build file declares.
func dependencies(f file) int {
	switch path.Base(f.path) {
	case "go.mod":
		n, inBlock := 0, false
		for _, l := range strings.Split(string(f.data), "\n") {
			l = strings.TrimSpace(l)
			switch {
			case strings.HasPrefix(l, "require ("):
				inBlock = true
			case inBlock && l == ")":
				inBlock = false
			case strings.Contains(l, "// indirect"):
			case inBlock && l != "" && !strings.HasPrefix(l, "//"):
				n++
			case strings.HasPrefix(l, "require ") && !strings.HasSuffix(l, "("):
				n++
			}
		}
		return n
	case "Cargo.toml":
		n, in := 0, false
		for _, l := range strings.Split(string(f.data), "\n") {
			l = strings.TrimSpace(l)
			if strings.HasPrefix(l, "[") {
				in = strings.HasSuffix(l, "dependencies]")
				continue
			}
			if in && strings.Contains(l, "=") && !strings.HasPrefix(l, "#") {
				n++
			}
		}
		return n
	case "package.json":
		var pkg struct {
			Deps    map[string]any `json:"dependencies"`
			DevDeps map[string]any `json:"devDependencies"`
		}
		if json.Unmarshal(f.data, &pkg) != nil {
			return 0
		}
		return len(pkg.Deps) + len(pkg.DevDeps)
	case "pom.xml":
		return bytes.Count(f.data, []byte("<dependency>"))
	case "build.gradle", "build.gradle.kts":
		return len(gradleDep.FindAll(f.data, -1))
	case "requirements.txt":
		n := 0
		for _, l := range strings.Split(string(f.data), "\n") {
			if l = strings.TrimSpace(l); l != "" && !strings.HasPrefix(l, "#") {
				n++
			}
		}
		return n
	}
	return 0
}

var gradleDep = regexp.MustCompile(`(?m)^\s*(implementation|api|testImplementation|runtimeOnly|compileOnly)\b`)

// ---- fingerprints ---------------------------------------------------------------

// fingerprint is the set of hashed five-token sequences in the source files.
type fingerprint map[uint64]struct{}

const shingle = 5

var token = regexp.MustCompile("`[^`]*`|\"(?:[^\"\\\\\\n]|\\\\.)*\"|'(?:[^'\\\\\\n]|\\\\.)*'|[A-Za-z_][A-Za-z0-9_]*|[0-9][0-9.]*|[^\\sA-Za-z0-9_]")

func fingerprintOf(files []file) fingerprint {
	fp := fingerprint{}
	for _, f := range files {
		sx, ok := sources[path.Ext(f.path)]
		if !ok || bytes.Contains(f.data[:min(len(f.data), 8000)], []byte{0}) {
			continue
		}
		toks := tokens(stripComments(string(f.data), sx))
		for i := 0; i+shingle <= len(toks); i++ {
			h := fnv.New64a()
			for _, t := range toks[i : i+shingle] {
				h.Write([]byte(t))
				h.Write([]byte{0})
			}
			fp[h.Sum64()] = struct{}{}
		}
	}
	return fp
}

// tokens splits code into identifiers, numbers and punctuation; string
// literals become one placeholder, so message wording doesn't count.
func tokens(s string) []string {
	out := token.FindAllString(s, -1)
	for i, t := range out {
		if len(t) > 1 && strings.ContainsAny(t[:1], "\"'`") {
			out[i] = `""`
		}
	}
	return out
}

func stripComments(s string, sx syntax) string {
	var b strings.Builder
	inBlock := false
	for _, l := range strings.Split(s, "\n") {
		t := strings.TrimSpace(l)
		switch {
		case inBlock:
			if strings.Contains(t, sx.blockEnd) {
				inBlock = false
			}
			continue
		case sx.blockStart != "" && strings.HasPrefix(t, sx.blockStart):
			inBlock = !strings.Contains(t[len(sx.blockStart):], sx.blockEnd)
			continue
		case hasAnyPrefix(t, sx.line):
			continue
		}
		b.WriteString(l)
		b.WriteByte('\n')
	}
	return b.String()
}

func (a fingerprint) jaccard(b fingerprint) float64 {
	if len(a) == 0 && len(b) == 0 {
		return 0
	}
	if len(a) > len(b) {
		a, b = b, a
	}
	both := 0
	for h := range a {
		if _, ok := b[h]; ok {
			both++
		}
	}
	return float64(both) / float64(len(a)+len(b)-both)
}

// kept is the share of a's sequences that are still in b: how much of the
// old code the new code keeps, however much it adds.
func (a fingerprint) kept(b fingerprint) float64 {
	if len(a) == 0 {
		return math.NaN()
	}
	n := 0
	for h := range a {
		if _, ok := b[h]; ok {
			n++
		}
	}
	return float64(n) / float64(len(a))
}
