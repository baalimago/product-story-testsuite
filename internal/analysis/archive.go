package analysis

import (
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"sort"
)

// File is the analysis kept beside run.json where the workspace is not: in
// the leaderboard archive.
const File = "analysis.json"

// sketchSize is how many of a fingerprint's hashes are kept for comparing
// runs without their code. With 512 the similarity read from two sketches
// is within about two points of the exact one.
const sketchSize = 512

// sketch is the smallest hashes of a fingerprint, sorted. whole says they
// are all of them.
type sketch struct {
	hashes []uint64
	whole  bool
}

func sketchOf(fp fingerprint) sketch {
	hs := make([]uint64, 0, len(fp))
	for h := range fp {
		hs = append(hs, h)
	}
	sort.Slice(hs, func(i, j int) bool { return hs[i] < hs[j] })
	if len(hs) <= sketchSize {
		return sketch{hashes: hs, whole: true}
	}
	return sketch{hashes: hs[:sketchSize]}
}

// jaccard estimates the similarity of the two fingerprints the sketches
// were cut from: below the smaller sketch's largest hash both sets are
// known in full, and that part is an even sample of their union.
func (a sketch) jaccard(b sketch) float64 {
	limit := uint64(math.MaxUint64)
	for _, s := range []sketch{a, b} {
		if !s.whole && len(s.hashes) > 0 && s.hashes[len(s.hashes)-1] < limit {
			limit = s.hashes[len(s.hashes)-1]
		}
	}
	union, both, i, j := 0, 0, 0, 0
	for i < len(a.hashes) || j < len(b.hashes) {
		var h uint64
		switch {
		case j >= len(b.hashes) || (i < len(a.hashes) && a.hashes[i] < b.hashes[j]):
			h = a.hashes[i]
			i++
		case i >= len(a.hashes) || b.hashes[j] < a.hashes[i]:
			h = b.hashes[j]
			j++
		default:
			h = a.hashes[i]
			if h <= limit {
				both++
			}
			i++
			j++
		}
		if h > limit {
			break
		}
		union++
	}
	if union == 0 {
		return 0
	}
	return float64(both) / float64(union)
}

// archived is one version in the file. NaN has no JSON, so the shares that
// can be unknown are pointers.
type archived struct {
	Version string `json:"version"`
	Code
	Agent
	Tools        map[string]int `json:"tools,omitempty"`
	FilesTouched int            `json:"files_touched"`
	SpecLines    int            `json:"spec_lines_changed"`
	Kept         *float64       `json:"kept_from_previous"`
	Rewrite      bool           `json:"rewrite"`
	Survival     *float64       `json:"survival"`
	Regressions  int            `json:"regressions"`
	// The code's fingerprint, cut down: 8 bytes a hash, little-endian,
	// base64. SketchWhole: these are all of its hashes.
	Sketch      string `json:"sketch"`
	SketchWhole bool   `json:"sketch_whole"`
}

// Save writes the analysis of a run into dir, for Load to find when the
// workspace is gone. A run with nothing analysed writes nothing.
func Save(dir string, r Run) error {
	if len(r.Versions) == 0 {
		return nil
	}
	out := make([]archived, 0, len(r.Versions))
	for _, v := range r.Versions {
		a := archived{
			Version: v.Version, Code: v.Code, Agent: v.Agent, Tools: v.Tools,
			FilesTouched: v.FilesTouched, SpecLines: v.SpecLines, Kept: known(v.Kept), Rewrite: v.Rewrite,
			Survival: known(v.Survival), Regressions: v.Regressions, SketchWhole: v.sketch.whole,
		}
		b := make([]byte, 8*len(v.sketch.hashes))
		for i, h := range v.sketch.hashes {
			binary.LittleEndian.PutUint64(b[8*i:], h)
		}
		a.Sketch = base64.StdEncoding.EncodeToString(b)
		out = append(out, a)
	}
	b, err := json.Marshal(map[string]any{"versions": out})
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, File), append(b, '\n'), 0o644)
}

// read loads what Save wrote in dir; ok is false when there is no file.
func read(dir string) (Run, bool, error) {
	b, err := os.ReadFile(filepath.Join(dir, File))
	if os.IsNotExist(err) {
		return Run{}, false, nil
	}
	if err != nil {
		return Run{}, false, err
	}
	var in struct {
		Versions []archived `json:"versions"`
	}
	if err := json.Unmarshal(b, &in); err != nil {
		return Run{}, false, err
	}
	var r Run
	for _, a := range in.Versions {
		v := Version{Version: a.Version, Code: a.Code, Agent: a.Agent}
		v.Tools = a.Tools
		v.Change = Change{FilesTouched: a.FilesTouched, SpecLines: a.SpecLines, Kept: orNaN(a.Kept), Rewrite: a.Rewrite,
			Survival: orNaN(a.Survival), Regressions: a.Regressions}
		raw, err := base64.StdEncoding.DecodeString(a.Sketch)
		if err != nil {
			return Run{}, false, err
		}
		v.sketch.whole = a.SketchWhole
		for i := 0; i+8 <= len(raw); i += 8 {
			v.sketch.hashes = append(v.sketch.hashes, binary.LittleEndian.Uint64(raw[i:]))
		}
		r.Versions = append(r.Versions, v)
	}
	return r, true, nil
}

func known(v float64) *float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return nil
	}
	return &v
}

func orNaN(p *float64) float64 {
	if p == nil {
		return math.NaN()
	}
	return *p
}
