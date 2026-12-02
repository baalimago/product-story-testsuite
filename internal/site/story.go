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
	var out []Release
	prev := ""
	for _, v := range versions {
		intro, err := changelogIntro(filepath.Join(dir, v, "CHANGES.md"))
		if err != nil {
			return nil, err
		}
		out = append(out, Release{Version: v, Kind: kindOf(v, prev), Intro: intro, NewScenarios: bench.Starts(v)})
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

var codeSpan = regexp.MustCompile("`([^`]+)`")

// inline renders a changelog sentence: escaped, with `code` spans kept.
func inline(s string) template.HTML {
	return template.HTML(codeSpan.ReplaceAllString(html.EscapeString(s), "<code>$1</code>"))
}
