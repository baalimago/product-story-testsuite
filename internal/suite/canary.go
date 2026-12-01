package suite

import "fmt"

// Record is a piece of data a canary wrote, in a form every version's
// canary can read back: whatever the API looks like by then, an animal
// keeps its id, name and species.
type Record struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Species string `json:"species"`
}

// Canary writes data through one version's API and checks it through a
// later one's. psts uses it when the service keeps its data in a database:
// data written before the service is killed must be there after it
// restarts, and data written at the end of a version must be there after
// the upgrade to the next.
type Canary struct {
	Since, Until string
	// Write stores a few records and returns them.
	Write func(t *T) []Record
	// Check reads records, written by this or any earlier version's
	// canary, and fails the test for any that are missing or changed.
	Check func(t *T, rs []Record)
}

var canaries []Canary

// AddCanary registers a canary. Call from init() in a test package; the
// version ranges must not overlap.
func AddCanary(c Canary) {
	MustVersion(c.Since)
	if c.Until != "" {
		MustVersion(c.Until)
	}
	canaries = append(canaries, c)
}

// CanaryAt is the canary for v.
func CanaryAt(v Version) (Canary, error) {
	for _, c := range canaries {
		if (Test{Since: c.Since, Until: c.Until}).AppliesTo(v) {
			return c, nil
		}
	}
	return Canary{}, fmt.Errorf("no canary for %s", v)
}

// Migration checks one upgrade's data migration: Before writes data
// through the API of the version before To, at the end of that version's
// grading; After reads it through To's API and checks what the release
// note says the upgrade does to it. psts runs them with a database only.
type Migration struct {
	To          string // the version that migrates
	ID          string
	Title, Rule string
	Before      func(t *T) map[string]string
	After       func(t *T, state map[string]string)
}

var migrations = map[string]Migration{}

// AddMigration registers a migration check, one per version.
func AddMigration(m Migration) {
	MustVersion(m.To)
	if _, dup := migrations[m.To]; dup {
		panic("two migrations to " + m.To)
	}
	migrations[m.To] = m
}

// MigrationTo is the migration check of the upgrade to v, if there is one.
func MigrationTo(v Version) (Migration, bool) {
	m, ok := migrations[v.String()]
	return m, ok
}
