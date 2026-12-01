package status

import (
	"bytes"
	"regexp"
	"strings"
	"testing"
	"time"
)

func TestFormats(t *testing.T) {
	for got, want := range map[string]string{
		Duration(800 * time.Millisecond): "0.8s",
		Duration(42 * time.Second):       "42s",
		Duration(242 * time.Second):      "4m02s",
		Duration(63 * time.Minute):       "1h03m",
		Count(950):                       "950",
		Count(12_400):                    "12.4k",
		Count(1_000):                     "1k",
		Count(1_240_000):                 "1.24M",
		Bytes(512 << 20):                 "512Mi",
		Bytes(3 << 29):                   "1.5Gi",
		Thousands(1_000_000):             "1,000,000",
		Thousands(414_212):               "414,212",
		Thousands(12):                    "12",
	} {
		if got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}

// story drives a board through a version that needs a fix round.
func story(b *Board) {
	b.Title("psts · go × claude-code · sonnet")
	b.Meters(func() Meters {
		return Meters{
			Tokens: 414_212, Budget: 1_000_000, Input: 12_000, Output: 38_000, CacheRead: 352_000, Calls: 91,
			Container: "agent", CPU: time.Second, Mem: 1 << 30, MemLimit: 4 << 30,
		}
	})
	setup := b.Add("setup", "")
	setup.Plan("", "docker images", "meter")
	v1 := b.Add("1.0.0", "31 tests")
	b.Add("1.1.0", "45 tests")
	b.Add("summary", "")
	setup.Begin("docker images", nil).Done(true, "built")
	setup.Begin("meter", nil).Done(true, "up")
	setup.Finish(true, "ready")
	v1.Plan("", "agent", "build", "start", "test")
	v1.Begin("agent", func() string { return "live" }).Done(true, "218k tok")
	v1.Begin("build", nil).Done(true, "")
	v1.Begin("start", nil).Done(true, "healthy")
	v1.Begin("test", nil).Done(false, "30/31")
	v1.Plan("fix 1", "agent", "build", "start", "test")
	v1.Begin("agent", nil)
	b.Feed("Edit  main.go  +24 −3")
}

var ansi = regexp.MustCompile("\033\\[[0-9;?]*[A-Za-z]")

func TestPlainOutputHasOnlyFinalLines(t *testing.T) {
	var out bytes.Buffer
	b := NewWriter(&out, false, nil)
	story(b)
	b.Close()
	s := out.String()
	if strings.Contains(s, "\033") || strings.Contains(s, "live") || strings.Contains(s, "main.go") {
		t.Fatalf("live output without a terminal: %q", s)
	}
	lines := strings.Split(strings.TrimSpace(s), "\n")
	if len(lines) != 7 || !strings.HasPrefix(lines[0], "✓ setup  docker images") ||
		!strings.HasPrefix(lines[2], "✓ setup ") || !strings.HasPrefix(lines[6], "✗ 1.0.0  test") {
		t.Fatalf("unexpected output:\n%s", s)
	}
}

func TestFrame(t *testing.T) {
	var out bytes.Buffer
	b := NewWriter(&out, true, func() (int, int) { return 70, 40 })
	story(b)
	b.mu.Lock()
	lines := b.frameLines(69, 39)
	b.mu.Unlock()
	b.Close()
	text := ansi.ReplaceAllString(strings.Join(lines, "\n"), "")
	for _, l := range strings.Split(text, "\n") {
		if n := len([]rune(l)); n != 69 {
			t.Errorf("line is %d wide, want 69: %q", n, l)
		}
	}
	for _, want := range []string{
		"tokens 414,212 / 1,000,000", "✓ setup", "1.0.0", "✓ agent   218k tok", "✗ test    30/31",
		"agent   fix 1", "○ build (fix 1)  ○ start  ○ test", "○ 1.1.0", "Edit  main.go",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("frame lacks %q:\n%s", want, text)
		}
	}
}

func TestFrameFoldsToFit(t *testing.T) {
	b := NewWriter(&bytes.Buffer{}, false, nil)
	setup := b.Add("setup", "")
	setup.Finish(true, "")
	for _, v := range []string{"1.0.0", "1.1.0", "1.1.1", "1.2.0"} {
		b.Add(v, "").Finish(true, "")
	}
	cur := b.Add("2.0.0", "")
	cur.Plan("", "agent", "build", "start", "test")
	cur.Begin("agent", nil)
	for _, v := range []string{"2.1.0", "2.2.0", "3.0.0"} {
		b.Add(v, "")
	}
	b.Add("summary", "")
	lines := b.frameLines(80, 16)
	if len(lines) > 16 {
		t.Fatalf("frame is %d rows, want at most 16", len(lines))
	}
	text := ansi.ReplaceAllString(strings.Join(lines, "\n"), "")
	for _, want := range []string{"2.1.0 … 3.0.0", "2.0.0", "○ build"} {
		if !strings.Contains(text, want) {
			t.Errorf("folded frame lacks %q:\n%s", want, text)
		}
	}
}
