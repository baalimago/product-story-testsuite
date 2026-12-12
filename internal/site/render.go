package site

import (
	"bytes"
	"embed"
	"encoding/json"
	"html/template"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/baalimago/product-story-testsuite/internal/app"
)

//go:embed assets
var assets embed.FS

type pageData struct {
	Site
	CSS   template.CSS
	JS    template.JS
	Data  template.HTML
	Run   template.JS // starts the script with the data
	LD    template.JS // structured data (schema.org JSON-LD)
	Base  string      // the site's URL, ending in /
	Title string
	Desc  string
}

// Write renders the page into dir as index.html, with its data beside it
// as site.json, and what crawlers and link previews read (seo.go). The page carries its own CSS, script and data, so it works
// opened from disk.
func Write(dir string, s Site) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if s.URL == "" {
		s.URL = URL
	}
	if err := writeSEO(dir, s); err != nil {
		return err
	}
	css, err := assets.ReadFile("assets/site.css")
	if err != nil {
		return err
	}
	js, err := assets.ReadFile("assets/site.js")
	if err != nil {
		return err
	}
	data, err := json.Marshal(map[string]any{
		"generated": s.Generated, "tracks": s.Tracks, "langs": s.Langs, "runs": s.Runs, "releases": s.Releases, "sims": s.Sims, "rates": s.Rates,
	})
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "site.json"), data, 0o644); err != nil {
		return err
	}
	t, err := template.New("").Funcs(funcs).ParseFS(assets, "assets/layout.html", "assets/index.html")
	if err != nil {
		return err
	}
	var b bytes.Buffer
	// json.Marshal escapes <, > and &, so the data can't end the script.
	pd := pageData{
		Site: s, CSS: template.CSS(css), JS: template.JS(js),
		Data: template.HTML(`<script type="application/json" id="psts-data">` + string(data) + `</script>`),
		Run:  template.JS(`psts(JSON.parse(document.getElementById('psts-data').textContent))`),
		LD:   jsonLD(s), Base: s.base(), Title: Title, Desc: Summary,
	}
	if s.Fetch {
		// The page stays small for crawlers and phones; it needs a server.
		pd.Data = ""
		pd.Run = template.JS(`fetch('site.json').then(r => r.json()).then(psts)`)
	}
	if err := t.ExecuteTemplate(&b, "layout", pd); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "index.html"), b.Bytes(), 0o644)
}

var funcs = template.FuncMap{
	"num":    func(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) },
	"date":   func(s Site) string { return s.Generated.Format("2 January 2006") },
	"inline": inline,
	"bench":  func() string { return app.Version },
	"model":  modelName,
	"day":    func(t time.Time) string { return t.UTC().Format("2 Jan 2006") },
	"list":   func(xs []string) string { return strings.Join(xs, ", ") },
	// tens rounds dollars to the nearest ten: "about $130".
	"board":   func(s Site) [][]Entry { return s.Board() },
	"lname":   func(s Site, k string) string { return s.langName(k) },
	"harness": harnessName,
	"money":   money,
	"tokens":  tokens,
	"inc":     func(i int) int { return i + 1 },
	"tens":    func(v float64) string { return strconv.Itoa(int(v/10+0.5) * 10) },
	// times is a cost for n of something.
	"times": func(v float64, n int) float64 { return v * float64(n) },
}

var claudeModel = regexp.MustCompile(`^claude-([a-z]+)-(\d+)(?:-(\d+))?$`)

// modelName shows claude-sonnet-5-5 as Sonnet 5.5, like the page's script.
func modelName(m string) string {
	x := claudeModel.FindStringSubmatch(m)
	if x == nil {
		return m
	}
	out := strings.ToUpper(x[1][:1]) + x[1][1:] + " " + x[2]
	if x[3] != "" {
		out += "." + x[3]
	}
	return out
}
