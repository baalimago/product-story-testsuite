package status

import (
	"fmt"
	"math"
	"regexp"
	"strings"
	"time"
)

const (
	green   = "\033[32m"
	red     = "\033[31m"
	yellow  = "\033[33m"
	blue    = "\033[34m"
	magenta = "\033[35m"
	italic  = "\033[3m"
	cyan    = "\033[36m"
	dim     = "\033[2m"
	bold    = "\033[1m"
	reset   = "\033[0m"

	maxWidth = 84
	feedRows = 5
)

var (
	spinner = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}
	spark   = []rune("▁▂▃▄▅▆▇█")
)

// render redraws the dashboard in place. The caller holds b.mu.
func (b *Board) render() {
	if !b.tty {
		return
	}
	cols, rows := b.size()
	lines := b.frameLines(min(cols-1, maxWidth), rows-1)
	b.frame++
	var s strings.Builder
	if b.drawn > 0 {
		fmt.Fprintf(&s, "\033[%dA\r", b.drawn)
	} else {
		s.WriteString("\033[?25l") // hide the cursor while drawing
	}
	s.WriteString("\033[J")
	for _, l := range lines {
		s.WriteString(l)
		s.WriteString("\n")
	}
	if b.closed {
		s.WriteString("\033[?25h")
	}
	fmt.Fprint(b.w, s.String())
	b.drawn = len(lines)
	if b.closed {
		b.drawn = 0 // the last frame stays; later output goes below it
	}
}

// erase removes the last frame, so a line can be printed in its place.
func (b *Board) erase() {
	if b.drawn > 0 {
		fmt.Fprintf(b.w, "\033[%dA\r\033[J", b.drawn)
		b.drawn = 0
	}
}

// frameLines lays out one frame, width columns wide and at most height
// rows tall.
func (b *Board) frameLines(width, height int) []string {
	width = max(width, 44)
	now := time.Now()
	f := &frame{inner: width - 4}

	var m Meters
	if b.meters != nil {
		m = b.meters()
	}
	b.cpu.update(m, now)

	f.top(b.title, "elapsed "+Duration(now.Sub(b.start)))
	f.text(b.tokenLine(m))
	f.text(fmt.Sprintf("  in %s · out %s · cache %s read / %s write · %d calls",
		Count(m.Input), Count(m.Output), Count(m.CacheRead), Count(m.CacheWrite), m.Calls))
	f.text(b.cpuLine(m))

	feed := b.feed
	nFeed := feedRows
	fixed := len(f.lines) + 1 + 1 + 1 // plan rule, agent rule, bottom
	plan := b.planRows(now, 1<<30)
	if over := fixed + len(plan) + nFeed - height; over > 0 {
		nFeed = max(1, nFeed-over)
	}
	if over := fixed + len(plan) + nFeed - height; over > 0 {
		plan = b.planRows(now, len(plan)-over)
	}

	f.rule("plan")
	for _, r := range plan {
		f.text(r)
	}
	f.rule("agent")
	start := max(0, len(feed)-nFeed)
	shown := feed[start:]
	for _, l := range shown {
		f.text(dim + l.at.Format("15:04:05") + reset + "  " + colorFeed(l.text))
	}
	for i := len(shown); i < nFeed; i++ {
		if i == 0 && len(shown) == 0 {
			f.text(dim + "nothing yet" + reset)
			continue
		}
		f.text("")
	}
	f.bottom()
	if b.noColor {
		for i, l := range f.lines {
			f.lines[i] = sgr.ReplaceAllString(l, "")
		}
	}
	return f.lines
}

var (
	sgr      = regexp.MustCompile("\033\\[[0-9;]*m")
	countsRe = regexp.MustCompile(`(\d+) (passing|failing)`)
	editRe   = regexp.MustCompile(`  \+(\d+)( −(\d+))?$`)
)

// colorFeed colours a feed line by what it is: psts's own notes, the
// agent's words, and its tools by kind (reading, writing, running).
func colorFeed(s string) string {
	word, rest, _ := strings.Cut(s, " ")
	switch {
	case word == "psts":
		return cyan + "psts" + reset + " " + rest
	case word == "✗", word == "↳", strings.HasPrefix(s, "stopped"):
		return red + s + reset
	case strings.HasPrefix(s, `"`):
		return italic + s + reset
	case word == "done":
		return green + s + reset
	}
	color := ""
	switch word {
	case "Read", "Grep", "Glob", "WebFetch", "WebSearch":
		color = blue
	case "Edit", "Write", "MultiEdit":
		color = yellow
	case "Bash":
		color = magenta
	case "Todo", "Task", "Agent":
		color = dim
	}
	if color == "" {
		return s
	}
	rest = editRe.ReplaceAllStringFunc(rest, func(m string) string {
		g := editRe.FindStringSubmatch(m)
		out := "  " + green + "+" + g[1] + reset
		if g[3] != "" {
			out += " " + red + "−" + g[3] + reset
		}
		return out
	})
	return color + word + reset + " " + rest
}

// colorCounts makes "3 failing" red and "42 passing" green.
func colorCounts(s string) string {
	return countsRe.ReplaceAllStringFunc(s, func(m string) string {
		g := countsRe.FindStringSubmatch(m)
		switch {
		case g[2] == "failing" && g[1] != "0":
			return red + m + reset
		case g[2] == "passing":
			return green + m + reset
		}
		return m
	})
}

func (b *Board) tokenLine(m Meters) string {
	s := "tokens " + bold + Thousands(m.Tokens) + reset
	if m.Budget > 0 {
		frac := float64(m.Tokens) / float64(m.Budget)
		s += " / " + Thousands(m.Budget) + "  " + bar(frac, 16) + fmt.Sprintf(" %d%%", int(math.Round(frac*100)))
	}
	if m.CostUSD > 0 {
		s += fmt.Sprintf("  ~$%.2f", m.CostUSD)
	}
	return s
}

func (b *Board) cpuLine(m Meters) string {
	total := ""
	if m.AgentCPU > 0 {
		total = " · agent cpu total " + Duration(m.AgentCPU)
	}
	if m.Container == "" {
		return "cpu " + dim + "idle" + reset + total
	}
	s := fmt.Sprintf("%s cpu %s %3.0f%%", m.Container, sparkline(b.cpu.hist, 8), b.cpu.pct)
	if m.Mem > 0 {
		s += " · mem " + Bytes(m.Mem)
		if m.MemLimit > 0 {
			s += " / " + Bytes(m.MemLimit)
		}
	}
	return s + total
}

// planRows lays out the plan in at most limit rows: finished and pending
// items on one line each, the running item opened into its phases. When
// there isn't room, the pending items and then the finished ones fold into
// one line each.
func (b *Board) planRows(now time.Time, limit int) []string {
	type row struct {
		item int
		s    string
	}
	var rows []row
	for i, it := range b.items {
		rows = append(rows, row{i, b.itemRow(it, now)})
		if it.state == Running {
			for _, p := range b.phaseRows(it, now) {
				rows = append(rows, row{i, p})
			}
		}
	}
	fold := func(lo, hi int) {
		if hi-lo < 1 {
			return
		}
		first, last := b.items[lo], b.items[hi]
		g := b.glyph(first.state)
		line := g + " " + dim + fmt.Sprintf("%s … %s  (%d versions)", first.name, last.name, hi-lo+1) + reset
		var kept []row
		for _, r := range rows {
			switch {
			case r.item == lo:
				if len(kept) == 0 || kept[len(kept)-1].item != lo {
					kept = append(kept, row{lo, line})
				}
			case r.item > lo && r.item <= hi:
			default:
				kept = append(kept, r)
			}
		}
		rows = kept
	}
	if len(rows) > limit {
		hi := len(b.items) - 1
		if hi >= 0 && b.items[hi].name == "summary" {
			hi--
		}
		lo := hi
		for lo > 0 && b.items[lo-1].state == Pending {
			lo--
		}
		if hi >= 0 && b.items[hi].state == Pending {
			fold(lo, hi)
		}
	}
	if len(rows) > limit {
		lo := 0
		if len(b.items) > 0 && b.items[0].name == "setup" {
			lo = 1
		}
		hi := lo - 1
		for hi+1 < len(b.items) && b.items[hi+1].state == Passed {
			hi++
		}
		fold(lo, hi)
	}
	out := make([]string, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.s)
	}
	if len(out) > limit {
		out = out[:max(limit, 1)]
	}
	return out
}

func (b *Board) itemRow(it *Item, now time.Time) string {
	text, right := it.note, ""
	switch it.state {
	case Running:
		right = Duration(now.Sub(it.start))
	case Passed:
		text, right = it.done, Duration(it.end.Sub(it.start))
	case Failed:
		text, right = red+it.done+reset, Duration(it.end.Sub(it.start))
	}
	name := fmt.Sprintf("%-8s", it.name)
	if it.state == Pending {
		return cols(b.glyph(it.state)+" "+dim+name+"  "+text+reset, right)
	}
	return cols(b.glyph(it.state)+" "+bold+name+reset+"  "+text, right)
}

func (b *Board) phaseRows(it *Item, now time.Time) []string {
	var rows, pending []string
	flush := func() {
		if len(pending) > 0 {
			rows = append(rows, "    "+dim+strings.Join(pending, "  ")+reset)
			pending = nil
		}
	}
	for i, p := range it.phases {
		if p.state == Pending {
			s := "○ " + p.name
			if p.tag != "" && (i == 0 || it.phases[i-1].tag != p.tag || it.phases[i-1].state != Pending) {
				s += " (" + p.tag + ")"
			}
			pending = append(pending, s)
			continue
		}
		flush()
		detail := p.detail
		right := ""
		if p.state == Running {
			if p.probe != nil {
				detail = p.probe()
			}
			right = Duration(now.Sub(p.start))
		} else {
			right = Duration(p.end.Sub(p.start))
		}
		switch {
		case p.state == Failed:
			detail = red + detail + reset
		case p.state == Running:
			detail = colorCounts(detail)
		case p.name == "test":
			detail = green + detail + reset
		}
		if p.tag != "" {
			detail = strings.TrimSuffix(yellow+p.tag+reset+" · "+detail, " · ")
		}
		rows = append(rows, cols("    "+b.glyph(p.state)+" "+fmt.Sprintf("%-6s", p.name)+"  "+detail, right))
	}
	flush()
	return rows
}

func (b *Board) glyph(s State) string {
	switch s {
	case Running:
		return cyan + spinner[b.frame%len(spinner)] + reset
	case Passed:
		return green + "✓" + reset
	case Failed:
		return red + "✗" + reset
	}
	return dim + "○" + reset
}

func glyph(s State) string {
	switch s {
	case Passed:
		return "✓"
	case Failed:
		return "✗"
	}
	return "·"
}

// cols marks a row as text plus a right-aligned column; frame.wrap lays it
// out.
func cols(text, right string) string { return text + "\x00" + right }

// frame collects the boxed lines of one redraw.
type frame struct {
	inner int
	lines []string
}

func (f *frame) top(title, right string) {
	title = cut(title, f.inner-len(right)-4)
	fill := f.inner + 4 - 2 - visible(title) - 1 - 1 - visible(right) - 2
	f.lines = append(f.lines, dim+"┌ "+reset+bold+title+reset+dim+" "+strings.Repeat("─", max(fill, 1))+" "+reset+right+dim+" ┐"+reset)
}

func (f *frame) rule(name string) {
	f.lines = append(f.lines, dim+"├ "+name+" "+strings.Repeat("─", max(f.inner-visible(name), 1))+"┤"+reset)
}

func (f *frame) bottom() {
	f.lines = append(f.lines, dim+"└"+strings.Repeat("─", f.inner+2)+"┘"+reset)
}

func (f *frame) text(s string) { f.lines = append(f.lines, f.wrap(s)) }

// wrap boxes one row, cutting it to fit; a row made with cols gets its
// right part aligned to the edge.
func (f *frame) wrap(s string) string {
	text, right, _ := strings.Cut(s, "\x00")
	room := f.inner
	if right != "" {
		room -= visible(right) + 1
	}
	text = cut(text, room)
	pad := f.inner - visible(text) - visible(right)
	return dim + "│ " + reset + text + strings.Repeat(" ", max(pad, 0)) + right + dim + " │" + reset
}

func bar(frac float64, n int) string {
	frac = math.Max(0, math.Min(1, frac))
	eighths := int(math.Round(frac * float64(n) * 8))
	full, part := eighths/8, eighths%8
	s := strings.Repeat("█", full)
	if part > 0 && full < n {
		s += string([]rune("▏▎▍▌▋▊▉")[part-1])
		full++
	}
	color := green
	switch {
	case frac > 0.85:
		color = red
	case frac > 0.6:
		color = yellow
	}
	return color + s + reset + dim + strings.Repeat("░", n-full) + reset
}

func sparkline(hist []float64, n int) string {
	if len(hist) > n {
		hist = hist[len(hist)-n:]
	}
	top := 100.0
	for _, v := range hist {
		top = math.Max(top, v)
	}
	var s strings.Builder
	s.WriteString(strings.Repeat(" ", n-len(hist)))
	for _, v := range hist {
		s.WriteRune(spark[int(math.Min(7, math.Max(0, v/top*7.99)))])
	}
	return cyan + s.String() + reset
}

// visible counts the columns s takes, leaving out colour codes.
func visible(s string) int {
	n, esc := 0, false
	for _, r := range s {
		switch {
		case esc:
			esc = r != 'm'
		case r == '\033':
			esc = true
		default:
			n++
		}
	}
	return n
}

// cut shortens s to n visible columns, keeping colour codes and ending with
// a reset so a cut colour doesn't leak.
func cut(s string, n int) string {
	if visible(s) <= n {
		return s
	}
	if n <= 0 {
		return ""
	}
	var out strings.Builder
	cols, esc := 0, false
	for _, r := range s {
		switch {
		case esc:
			esc = r != 'm'
			out.WriteRune(r)
			continue
		case r == '\033':
			esc = true
			out.WriteRune(r)
			continue
		}
		if cols == n-1 {
			break
		}
		out.WriteRune(r)
		cols++
	}
	return out.String() + "…" + reset
}
