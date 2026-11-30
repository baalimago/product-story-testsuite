package status

import (
	"bytes"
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
	} {
		if got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}

func TestPlainOutputHasOnlyFinalLines(t *testing.T) {
	var b bytes.Buffer
	p := NewWriter(&b, false, nil)
	p.Phase("1.0.0  agent", func() string { return "live" })
	time.Sleep(300 * time.Millisecond)
	p.Done(true, "812k tok")
	p.Phase("1.0.0  test", nil)
	p.Done(false, "61/74 passed")
	out := b.String()
	if strings.Contains(out, "\r") || strings.Contains(out, "live") {
		t.Fatalf("live output without a terminal: %q", out)
	}
	if lines := strings.Split(strings.TrimSpace(out), "\n"); len(lines) != 2 ||
		!strings.HasPrefix(lines[0], "✓ 1.0.0  agent") || !strings.HasPrefix(lines[1], "✗ 1.0.0  test") {
		t.Fatalf("unexpected output %q", out)
	}
}

func TestLiveLineIsRedrawnAndCut(t *testing.T) {
	var b bytes.Buffer
	p := NewWriter(&b, true, func() int { return 40 })
	p.Phase("1.0.0  agent", func() string { return strings.Repeat("x", 100) })
	time.Sleep(300 * time.Millisecond)
	p.Done(true, "done")
	for _, frame := range strings.Split(b.String(), "\r\033[K") {
		if n := len([]rune(strings.TrimSuffix(frame, "\n"))); n > 39 && !strings.HasPrefix(frame, "✓") {
			t.Fatalf("frame of %d runes is wider than the terminal: %q", n, frame)
		}
	}
	if !strings.Contains(b.String(), "\r\033[K✓ 1.0.0  agent") {
		t.Fatalf("final line does not replace the live line: %q", b.String())
	}
}
