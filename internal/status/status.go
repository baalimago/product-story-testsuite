// Package status shows a run's progress. On a terminal it is a dashboard
// redrawn in place: live totals at the top, the whole plan in the middle
// (every spec version, the one in progress opened into its phases) and a
// feed of what the agent is doing at the bottom. Without a terminal only
// one line per finished phase is printed, so logs stay clean.
package status

import (
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"time"

	"golang.org/x/term"
)

// State is where a plan item or phase is.
type State int

const (
	Pending State = iota
	Running
	Passed
	Failed
)

// Meters are the live totals at the top of the dashboard.
type Meters struct {
	Tokens, Input, Output, CacheRead, CacheWrite int64
	Budget                                       int64 // 0 = no stop-loss
	Calls                                        int64
	CostUSD                                      float64 // what the harness reported so far; 0 hides it

	Container string        // what runs now: "agent", "build", "service"; "" = nothing
	CPU       time.Duration // that container's CPU time so far
	Mem       int64         // its memory now
	MemLimit  int64         // 0 = unknown
	AgentCPU  time.Duration // agent CPU over the whole run
}

// Board owns the output while a run is going.
type Board struct {
	w     io.Writer
	tty   bool
	size  func() (int, int)
	start time.Time

	mu      sync.Mutex
	title   string
	meters  func() Meters
	items   []*Item
	feed    []feedLine
	drawn   int // lines of the last frame
	frame   int
	cpu     cpuRate
	noColor bool // NO_COLOR is set
	closed  bool

	stop, done chan struct{}
}

type feedLine struct {
	at   time.Time
	text string
}

// Item is one line of the plan: setup, a spec version, the summary.
type Item struct {
	b                *Board
	name, note, done string
	state            State
	start, end       time.Time
	phases           []*Phase
}

// Phase is a step of an item: agent, build, start, test.
type Phase struct {
	it                *Item
	name, tag, detail string
	state             State
	start, end        time.Time
	probe             func() string
}

// New draws on f when f is a terminal and prints plain lines otherwise.
func New(f *os.File) *Board {
	fd := int(f.Fd())
	return NewWriter(f, term.IsTerminal(fd), func() (int, int) {
		if w, h, err := term.GetSize(fd); err == nil && w > 0 && h > 0 {
			return w, h
		}
		return 100, 40
	})
}

// NewWriter is New for any writer; size returns columns and rows and may be
// nil.
func NewWriter(w io.Writer, tty bool, size func() (int, int)) *Board {
	if size == nil {
		size = func() (int, int) { return 100, 40 }
	}
	b := &Board{w: w, tty: tty, size: size, start: time.Now(), noColor: os.Getenv("NO_COLOR") != ""}
	if tty {
		b.stop, b.done = make(chan struct{}), make(chan struct{})
		go b.loop()
	}
	return b
}

// Title sets the heading, e.g. "psts · go × claude-code · sonnet-5-5".
func (b *Board) Title(s string) {
	b.mu.Lock()
	b.title = s
	b.mu.Unlock()
}

// Meters sets where the live totals come from.
func (b *Board) Meters(fn func() Meters) {
	b.mu.Lock()
	b.meters = fn
	b.mu.Unlock()
}

// Add appends a plan item. note is shown while it hasn't finished, e.g.
// "29 tests".
func (b *Board) Add(name, note string) *Item {
	b.mu.Lock()
	defer b.mu.Unlock()
	it := &Item{b: b, name: name, note: note}
	b.items = append(b.items, it)
	return it
}

// Feed adds a line to the activity feed.
func (b *Board) Feed(text string) {
	text = strings.TrimSpace(text)
	if text == "" {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.feed = append(b.feed, feedLine{time.Now(), text})
	if len(b.feed) > 50 {
		b.feed = b.feed[len(b.feed)-50:]
	}
}

// Println prints a line under the dashboard.
func (b *Board) Println(s string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.tty && !b.closed {
		b.erase()
		fmt.Fprintln(b.w, s)
		b.render()
		return
	}
	fmt.Fprintln(b.w, s)
}

// Paint colours s green when ok and red otherwise, on a terminal that
// takes colour.
func (b *Board) Paint(ok bool, s string) string {
	if !b.tty || b.noColor {
		return s
	}
	if ok {
		return green + s + reset
	}
	return red + s + reset
}

// Elapsed is the time since the board was made.
func (b *Board) Elapsed() time.Duration { return time.Since(b.start) }

// Close draws the last frame and stops redrawing. It is safe to call twice.
func (b *Board) Close() {
	b.mu.Lock()
	if b.closed {
		b.mu.Unlock()
		return
	}
	b.closed = true
	b.mu.Unlock()
	if b.stop != nil {
		close(b.stop)
		<-b.done
	}
}

func (b *Board) loop() {
	defer close(b.done)
	t := time.NewTicker(250 * time.Millisecond)
	defer t.Stop()
	for {
		b.mu.Lock()
		b.render()
		b.mu.Unlock()
		select {
		case <-b.stop:
			b.mu.Lock()
			b.render()
			b.mu.Unlock()
			return
		case <-t.C:
		}
	}
}

// Note replaces the item's note.
func (it *Item) Note(s string) {
	it.b.mu.Lock()
	it.note = s
	it.b.mu.Unlock()
}

// Plan sets the phases still to come, shown up front and ticked off as they
// run; phases left pending from an earlier plan are dropped. tag marks the
// round, e.g. "fix 1"; "" for the first.
func (it *Item) Plan(tag string, names ...string) {
	it.b.mu.Lock()
	defer it.b.mu.Unlock()
	it.dropPending()
	for _, n := range names {
		it.phases = append(it.phases, &Phase{it: it, name: n, tag: tag})
	}
}

// Begin runs the first pending phase called name, adding one if there is
// none. probe, when set, gives the phase's live detail.
func (it *Item) Begin(name string, probe func() string) *Phase {
	b := it.b
	b.mu.Lock()
	var p *Phase
	for _, q := range it.phases {
		if q.state == Pending && q.name == name {
			p = q
			break
		}
	}
	if p == nil {
		p = &Phase{it: it, name: name}
		it.phases = append(it.phases, p)
	}
	now := time.Now()
	if it.state == Pending {
		it.state, it.start = Running, now
	}
	p.state, p.start, p.probe = Running, now, probe
	b.mu.Unlock()
	return p
}

// Finish ends the item; detail replaces its note on the collapsed line.
// Phases still pending are dropped.
func (it *Item) Finish(ok bool, detail string) {
	b := it.b
	b.mu.Lock()
	defer b.mu.Unlock()
	now := time.Now()
	if it.start.IsZero() {
		it.start = now
	}
	it.state, it.end, it.done = mark(ok), now, detail
	it.dropPending()
	if !b.tty {
		fmt.Fprintf(b.w, "%s %-22s %7s  %s\n", glyph(it.state), it.name, Duration(it.end.Sub(it.start)), detail)
	}
}

func (it *Item) dropPending() {
	kept := it.phases[:0]
	for _, p := range it.phases {
		if p.state != Pending {
			kept = append(kept, p)
		}
	}
	it.phases = kept
}

// Done ends the phase with its final detail.
func (p *Phase) Done(ok bool, detail string) {
	b := p.it.b
	b.mu.Lock()
	defer b.mu.Unlock()
	p.state, p.end, p.detail, p.probe = mark(ok), time.Now(), detail, nil
	if !b.tty {
		fmt.Fprintf(b.w, "%s %-22s %7s  %s\n", glyph(p.state), p.label(), Duration(p.end.Sub(p.start)), detail)
	}
}

func (p *Phase) label() string {
	s := p.it.name + "  " + p.name
	if p.tag != "" {
		s += " (" + p.tag + ")"
	}
	return s
}

func mark(ok bool) State {
	if ok {
		return Passed
	}
	return Failed
}

// cpuRate turns a container's growing CPU time into a percentage and keeps
// a short history for the sparkline.
type cpuRate struct {
	container string
	last      time.Duration
	at        time.Time
	pct       float64
	hist      []float64
}

func (c *cpuRate) update(m Meters, now time.Time) {
	if m.Container == "" {
		c.container, c.pct = "", 0
		return
	}
	if m.Container != c.container || m.CPU < c.last {
		c.container, c.last, c.at, c.pct, c.hist = m.Container, m.CPU, now, 0, nil
		return
	}
	dt := now.Sub(c.at)
	if dt < time.Second {
		return
	}
	c.pct = float64(m.CPU-c.last) / float64(dt) * 100
	c.last, c.at = m.CPU, now
	c.hist = append(c.hist, c.pct)
	if len(c.hist) > 12 {
		c.hist = c.hist[len(c.hist)-12:]
	}
}

// Duration formats d compactly: 0.8s, 42s, 4m02s, 1h03m.
func Duration(d time.Duration) string {
	switch {
	case d < 10*time.Second:
		return fmt.Sprintf("%.1fs", d.Seconds())
	case d < time.Minute:
		return fmt.Sprintf("%ds", int(d.Seconds()))
	case d < time.Hour:
		return fmt.Sprintf("%dm%02ds", int(d.Minutes()), int(d.Seconds())%60)
	}
	return fmt.Sprintf("%dh%02dm", int(d.Hours()), int(d.Minutes())%60)
}

// Count formats a count compactly: 950, 12.4k, 1.24M.
func Count(n int64) string {
	switch {
	case n < 1000:
		return fmt.Sprint(n)
	case n < 1_000_000:
		return trimZero(fmt.Sprintf("%.1f", float64(n)/1e3)) + "k"
	}
	return trimZero(fmt.Sprintf("%.2f", float64(n)/1e6)) + "M"
}

// Bytes formats a size in binary units: 512Mi, 1.2Gi.
func Bytes(n int64) string {
	switch {
	case n < 1<<20:
		return fmt.Sprintf("%dKi", n>>10)
	case n < 1<<30:
		return fmt.Sprintf("%dMi", n>>20)
	}
	return trimZero(fmt.Sprintf("%.1f", float64(n)/(1<<30))) + "Gi"
}

// Thousands formats n with separators: 1,000,000.
func Thousands(n int64) string {
	s := fmt.Sprint(n)
	if n < 0 {
		return "-" + Thousands(-n)
	}
	var out []byte
	for i := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			out = append(out, ',')
		}
		out = append(out, s[i])
	}
	return string(out)
}

func trimZero(s string) string {
	if strings.Contains(s, ".") {
		s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	}
	return s
}
