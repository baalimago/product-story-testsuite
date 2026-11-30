// Package status prints a run's progress: one live line, redrawn in place
// with \r while a phase runs, and one final line per finished phase. Without
// a terminal only the final lines are printed, so logs stay clean.
package status

import (
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"golang.org/x/term"
)

// Probe returns the live metrics part of the line.
type Probe func() string

// Printer owns the output while a run is going.
type Printer struct {
	w     io.Writer
	tty   bool
	width func() int
	start time.Time

	mu         sync.Mutex
	label      string
	phaseStart time.Time
	probe      Probe
	frame      int
	drawn      bool
	stop, done chan struct{}
}

// New prints to f, live only when f is a terminal.
func New(f *os.File) *Printer {
	fd := int(f.Fd())
	tty := term.IsTerminal(fd)
	return NewWriter(f, tty, func() int {
		if w, _, err := term.GetSize(fd); err == nil && w > 0 {
			return w
		}
		return 100
	})
}

// NewWriter is New for any writer; width may be nil.
func NewWriter(w io.Writer, tty bool, width func() int) *Printer {
	if width == nil {
		width = func() int { return 100 }
	}
	return &Printer{w: w, tty: tty, width: width, start: time.Now()}
}

// Phase starts a phase. label names it, e.g. "1.1.0  agent". probe is called
// on every redraw.
func (p *Printer) Phase(label string, probe Probe) {
	p.endLive()
	p.mu.Lock()
	p.label, p.probe, p.phaseStart = label, probe, time.Now()
	p.mu.Unlock()
	if !p.tty {
		return
	}
	p.stop, p.done = make(chan struct{}), make(chan struct{})
	go func(stop, done chan struct{}) {
		defer close(done)
		t := time.NewTicker(250 * time.Millisecond)
		defer t.Stop()
		for {
			p.draw()
			select {
			case <-stop:
				return
			case <-t.C:
			}
		}
	}(p.stop, p.done)
}

// Done ends the current phase with a final line: a mark, the label, the
// phase's duration and detail.
func (p *Printer) Done(ok bool, detail string) {
	p.endLive()
	p.mu.Lock()
	defer p.mu.Unlock()
	mark := "✓"
	if !ok {
		mark = "✗"
	}
	p.clear()
	fmt.Fprintf(p.w, "%s %-16s %7s  %s\n", mark, p.label, Duration(time.Since(p.phaseStart)), detail)
	p.label, p.probe = "", nil
}

// Println prints a line above the live line.
func (p *Printer) Println(s string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.clear()
	fmt.Fprintln(p.w, s)
}

// Elapsed is the time since the printer was made.
func (p *Printer) Elapsed() time.Duration { return time.Since(p.start) }

// Close stops redrawing.
func (p *Printer) Close() { p.endLive() }

func (p *Printer) endLive() {
	if p.stop != nil {
		close(p.stop)
		<-p.done
		p.stop = nil
	}
}

var spinner = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}

func (p *Printer) draw() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.label == "" {
		return
	}
	metrics := ""
	if p.probe != nil {
		metrics = p.probe()
	}
	line := fmt.Sprintf("%s %-16s %7s of %-7s %s", spinner[p.frame%len(spinner)], p.label,
		Duration(time.Since(p.phaseStart)), Duration(time.Since(p.start)), metrics)
	p.frame++
	// A line that wraps can't be redrawn with \r, so cut it to the width.
	line = cut(line, p.width()-1)
	fmt.Fprint(p.w, "\r\033[K"+line)
	p.drawn = true
}

func (p *Printer) clear() {
	if p.tty && p.drawn {
		fmt.Fprint(p.w, "\r\033[K")
		p.drawn = false
	}
}

func cut(s string, n int) string {
	if n <= 0 || utf8.RuneCountInString(s) <= n {
		return s
	}
	r := []rune(s)
	return string(r[:n-1]) + "…"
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

func trimZero(s string) string {
	if strings.Contains(s, ".") {
		s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	}
	return s
}
