package sandbox

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"
)

// TestPostgresSnapshotChain needs Docker: PSTS_DOCKER_TESTS=1 go test ./internal/sandbox
func TestPostgresSnapshotChain(t *testing.T) {
	if os.Getenv("PSTS_DOCKER_TESTS") == "" {
		t.Skip("set PSTS_DOCKER_TESTS=1 to run against Docker")
	}
	ctx := context.Background()
	net := "psts-test-" + randHex(4)
	if err := Network(ctx, net); err != nil {
		t.Fatal(err)
	}
	defer RemoveNetwork(net)
	limits := Limits{CPUs: "1", Memory: "512m"}

	// A client on the network, read-only like a graded service.
	psql := func(db *Postgres, sql string) string {
		t.Helper()
		c, err := Run(ctx, RunOpts{
			Image: PostgresImage, Workspace: t.TempDir(), Env: db.Env(), ReadOnly: true,
			Networks: map[string]string{net: ""},
			Cmd:      []string{"psql", "-At", "-v", "ON_ERROR_STOP=1", "-c", sql},
		})
		if err != nil {
			t.Fatal(err)
		}
		defer c.Remove()
		code, err := c.Wait(ctx)
		if err != nil || code != 0 {
			t.Fatalf("psql %q: exit %d %v\n%s", sql, code, err, c.Logs(20))
		}
		return strings.TrimSpace(c.Logs(20))
	}

	db, err := StartPostgres(ctx, net, "", limits)
	if err != nil {
		t.Fatal(err)
	}
	psql(db, "CREATE TABLE dogs (name text); INSERT INTO dogs VALUES ('Rex')")
	dir := t.TempDir()
	snap, err := db.Snapshot(ctx, dir, "1.0.0-r0")
	if u := db.Remove(); err != nil || u.CPU <= 0 {
		t.Fatalf("snapshot: %v, usage %+v", err, u)
	}
	if b, _ := os.ReadFile(dir + "/1.0.0-r0.sql"); !strings.Contains(string(b), "Rex") {
		t.Fatalf("the dump holds the data:\n%s", b)
	}

	start := time.Now()
	db, err = StartPostgres(ctx, net, snap, limits)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Remove()
	t.Logf("restored in %s", time.Since(start))
	if got := psql(db, "SELECT name FROM dogs"); got != "Rex" {
		t.Fatalf("restored data: %q", got)
	}
}
