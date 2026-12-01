package sandbox

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Usage is what a container has used so far.
type Usage struct {
	CPU       time.Duration // CPU time, all cores summed
	Mem       int64         // bytes in use now
	PeakMem   int64         // high-water mark, bytes
	MemTime   float64       // integral of memory over time, GiB·s
	Available bool          // false when the cgroup could not be found
}

// cgroup reads one container's accounting files, cgroup v2 or v1.
type cgroup struct {
	cpuFile, cpuKey string // v2: cpu.stat "usage_usec"; v1: cpuacct.usage (ns)
	memFile         string
	peakFile        string
	v1              bool
}

// findCgroup locates a container's cgroup under the layouts Docker uses:
// v2 with the systemd or cgroupfs driver, and v1.
func findCgroup(id string) (*cgroup, bool) {
	root := "/sys/fs/cgroup"
	for _, dir := range []string{
		filepath.Join(root, "system.slice", "docker-"+id+".scope"),
		filepath.Join(root, "docker", id),
	} {
		if exists(filepath.Join(dir, "cpu.stat")) {
			return &cgroup{
				cpuFile: filepath.Join(dir, "cpu.stat"), cpuKey: "usage_usec",
				memFile:  filepath.Join(dir, "memory.current"),
				peakFile: filepath.Join(dir, "memory.peak"),
			}, true
		}
	}
	for _, sub := range []string{"docker/" + id, "system.slice/docker-" + id + ".scope"} {
		cpu := filepath.Join(root, "cpuacct", sub, "cpuacct.usage")
		mem := filepath.Join(root, "memory", sub)
		if exists(cpu) && exists(filepath.Join(mem, "memory.usage_in_bytes")) {
			return &cgroup{
				v1: true, cpuFile: cpu,
				memFile:  filepath.Join(mem, "memory.usage_in_bytes"),
				peakFile: filepath.Join(mem, "memory.max_usage_in_bytes"),
			}, true
		}
	}
	return nil, false
}

func (c *cgroup) read() (cpu time.Duration, mem, peak int64, ok bool) {
	if c.v1 {
		ns, err := readInt(c.cpuFile)
		if err != nil {
			return 0, 0, 0, false
		}
		cpu = time.Duration(ns)
	} else {
		b, err := os.ReadFile(c.cpuFile)
		if err != nil {
			return 0, 0, 0, false
		}
		for _, line := range strings.Split(string(b), "\n") {
			if f := strings.Fields(line); len(f) == 2 && f[0] == c.cpuKey {
				us, _ := strconv.ParseInt(f[1], 10, 64)
				cpu = time.Duration(us) * time.Microsecond
			}
		}
	}
	mem, err := readInt(c.memFile)
	if err != nil {
		return 0, 0, 0, false
	}
	peak, err = readInt(c.peakFile)
	if err != nil {
		peak = mem
	}
	return cpu, mem, peak, true
}

// Sampler polls a container's cgroup until stopped.
type Sampler struct {
	mu    sync.Mutex
	usage Usage
	stop  chan struct{}
	done  chan struct{}
}

// Sample starts polling the container every interval. The last reading is
// kept after the container exits.
func Sample(id string, interval time.Duration) *Sampler {
	s := &Sampler{stop: make(chan struct{}), done: make(chan struct{})}
	go func() {
		defer close(s.done)
		var cg *cgroup
		last := time.Now()
		// A restarted container starts its CPU counter again; base keeps
		// what it used before.
		var base, prev time.Duration
		tick := time.NewTicker(interval)
		defer tick.Stop()
		for {
			if cg == nil {
				cg, _ = findCgroup(id)
			}
			final := false
			select {
			case <-s.stop:
				final = true // one last reading before the container goes
			default:
			}
			if cg != nil {
				if cpu, mem, peak, ok := cg.read(); ok {
					if cpu < prev {
						base += prev
					}
					prev = cpu
					cpu += base
					now := time.Now()
					s.mu.Lock()
					u := &s.usage
					u.Available = true
					u.MemTime += float64(mem) / (1 << 30) * now.Sub(last).Seconds()
					u.CPU, u.Mem = cpu, mem
					if peak > u.PeakMem {
						u.PeakMem = peak
					}
					if mem > u.PeakMem {
						u.PeakMem = mem
					}
					s.mu.Unlock()
					last = now
				}
			}
			if final {
				return
			}
			select {
			case <-s.stop:
			case <-tick.C:
			}
		}
	}()
	return s
}

// Usage returns the latest reading.
func (s *Sampler) Usage() Usage {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.usage
}

// Stop ends polling and returns the final reading.
func (s *Sampler) Stop() Usage {
	close(s.stop)
	<-s.done
	return s.Usage()
}

func readInt(path string) (int64, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return 0, err
	}
	return strconv.ParseInt(strings.TrimSpace(string(b)), 10, 64)
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
