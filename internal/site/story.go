package site

import (
	"bufio"
	"html"
	"html/template"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/baalimago/product-story-testsuite/internal/bench"
)

// LoadStory reads the releases from a specs directory: one folder per
// version, each with a CHANGES.md whose opening words say why the release
// happened. A missing directory gives no releases and no error; the site
// then names versions only by number.
func LoadStory(dir string) ([]Release, error) {
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var versions []string
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		if _, err := os.Stat(filepath.Join(dir, e.Name(), "CHANGES.md")); err == nil {
			versions = append(versions, e.Name())
		}
	}
	sort.Slice(versions, func(i, j int) bool { return semverLess(versions[i], versions[j]) })
	said, quips := ownerLines()
	var out []Release
	prev := ""
	for _, v := range versions {
		path := filepath.Join(dir, v, "CHANGES.md")
		intro, err := changelogIntro(path)
		if err != nil {
			return nil, err
		}
		if line, ok := said[v]; ok {
			intro = line
		}
		sections, err := changelogSections(path)
		if err != nil {
			return nil, err
		}
		out = append(out, Release{Version: v, Kind: kindOf(v, prev), Intro: intro, Quip: quips[v], Changes: sections, NewScenarios: bench.Starts(v)})
		prev = v
	}
	return out, nil
}

// changelogIntro is the first paragraph under the title, or when the
// changelog goes straight to a section, its first bullet.
func changelogIntro(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	var para []string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		switch {
		case strings.HasPrefix(line, "# "):
			continue
		case line == "":
			if len(para) > 0 {
				return strings.Join(para, " "), nil
			}
		case strings.HasPrefix(line, "#"):
			if len(para) > 0 {
				return strings.Join(para, " "), nil
			}
		case strings.HasPrefix(line, "- "):
			if len(para) > 0 {
				return strings.Join(para, " "), nil
			}
			para = append(para, strings.TrimPrefix(line, "- "))
		default:
			para = append(para, line)
		}
	}
	return strings.Join(para, " "), sc.Err()
}

// Section is one "## Heading" of a changelog with its bullets.
type Section struct {
	Title string   `json:"title"`
	Items []string `json:"items"`
}

// changelogSections reads every "## " section's bullets, continuation
// lines joined. Paragraphs outside bullets are left out.
func changelogSections(path string) ([]Section, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var out []Section
	inItem := false
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		raw := sc.Text()
		line := strings.TrimSpace(raw)
		switch {
		case strings.HasPrefix(line, "## "):
			out = append(out, Section{Title: strings.TrimPrefix(line, "## ")})
			inItem = false
		case len(out) == 0:
		case strings.HasPrefix(line, "- "):
			s := &out[len(out)-1]
			s.Items = append(s.Items, strings.TrimPrefix(line, "- "))
			inItem = true
		case line == "":
			inItem = false
		case inItem && strings.HasPrefix(raw, " "):
			s := &out[len(out)-1]
			s.Items[len(s.Items)-1] += " " + line
		default:
			inItem = false
		}
	}
	return out, sc.Err()
}

var (
	codeSpan = regexp.MustCompile("`([^`]+)`")
	boldSpan = regexp.MustCompile(`\*\*([^*]+)\*\*`)
)

// inline renders a changelog sentence: escaped, with `code` and **bold**
// kept.
func inline(s string) template.HTML {
	h := codeSpan.ReplaceAllString(html.EscapeString(s), "<code>$1</code>")
	return template.HTML(boldSpan.ReplaceAllString(h, "<b>$1</b>"))
}

// ownerLines reads assets/owner.md: what the product owner said for each
// release, in their own voice, and the few-word quips ("> " lines) shown
// on the track. It is site only; the agent gets CHANGES.md. A release
// without a line keeps its changelog's opening words.
func ownerLines() (map[string]string, map[string]string) {
	b, err := assets.ReadFile("assets/owner.md")
	if err != nil {
		return nil, nil
	}
	out, quips := map[string]string{}, map[string]string{}
	v := ""
	for _, line := range strings.Split(string(b), "\n") {
		line = strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(line, "## "):
			v = strings.TrimPrefix(line, "## ")
		case v != "" && strings.HasPrefix(line, "> "):
			quips[v] = strings.TrimPrefix(line, "> ")
		case v != "" && line != "":
			if out[v] != "" {
				out[v] += " "
			}
			out[v] += line
		}
	}
	return out, quips
}
