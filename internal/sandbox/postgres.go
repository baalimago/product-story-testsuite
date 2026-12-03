package sandbox

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// PostgresImage is the database every service gets, pinned by digest so
// every run, in every language, talks to the same server.
const PostgresImage = "postgres:17-bookworm@sha256:1eff563f6c868b9b433566e9f3cf6e5c79fbd3b95bf70ec7277d376cdbfc50d7"

// The database the service is given. The values are not secret: the
// database is only reachable on its own Docker network.
const (
	pgUser     = "kennel"
	pgPassword = "kennel"
	pgDB       = "kennel"
	pgAlias    = "db" // its host name on the network
	pgKeep     = "kennel_keep"
	pgData     = "/var/lib/postgresql/data"
)

// DatabaseURL is how a service or agent reaches its database.
const DatabaseURL = "postgres://" + pgUser + ":" + pgPassword + "@" + pgAlias + ":5432/" + pgDB + "?sslmode=disable"

// Postgres is one database server in its own container, on a Docker
// network that only it and its clients join. Its data lives in a Docker
// volume, so it can be saved to and restored from snapshots.
type Postgres struct {
	Network string
	*Container
	volume string
	kept   bool
}

// Env is what a client needs to reach the database.
func (p *Postgres) Env() map[string]string {
	return map[string]string{
		"DATABASE_URL": DatabaseURL,
		"PGHOST":       pgAlias, "PGPORT": "5432",
		"PGUSER": pgUser, "PGPASSWORD": pgPassword, "PGDATABASE": pgDB,
	}
}

// Pull fetches an image unless it is there already.
func Pull(ctx context.Context, img string) error {
	if _, err := docker(ctx, "image", "inspect", img); err == nil {
		return nil
	}
	if out, err := docker(ctx, "pull", "-q", img); err != nil {
		return fmt.Errorf("pull %s: %w\n%s", img, err, tail(out, 5))
	}
	return nil
}

// Network creates a Docker network for one database and its clients.
func Network(ctx context.Context, name string) error {
	_, _ = docker(ctx, "network", "rm", name) // left over from a stopped run
	if out, err := docker(ctx, "network", "create", name); err != nil {
		return fmt.Errorf("create network %s: %w\n%s", name, err, tail(out, 5))
	}
	return nil
}

// RemoveNetwork deletes a network made by Network.
func RemoveNetwork(name string) { _, _ = docker(context.Background(), "network", "rm", name) }

// StartPostgres starts a database on network, empty or restored from the
// snapshot file (a tarball from Snapshot; "" for empty). Durability
// settings are off, so a slow host disk can't decide the speed gate; a
// clean stop still writes everything.
func StartPostgres(ctx context.Context, network, snapshot string, limits Limits) (*Postgres, error) {
	vol := "psts-pg-" + randHex(6)
	if out, err := docker(ctx, "volume", "create", vol); err != nil {
		return nil, fmt.Errorf("create database volume: %w\n%s", err, tail(out, 5))
	}
	p := &Postgres{Network: network, volume: vol}
	if snapshot != "" {
		dir, file := filepath.Split(snapshot)
		out, err := docker(ctx, "run", "--rm", "-v", vol+":"+pgData, "-v", dir+":/s:ro", "--entrypoint", "tar",
			PostgresImage, "-xzf", "/s/"+file, "-C", pgData)
		if err != nil {
			p.Remove()
			return nil, fmt.Errorf("restore database snapshot %s: %w\n%s", snapshot, err, tail(out, 10))
		}
	}
	// jit=off: with it on, the planner compiles any query it prices above
	// jit_above_cost on every execution, which costs tens of milliseconds
	// and decided the speed gate for reasonable queries.
	cmd := []string{
		"postgres", "-c", "fsync=off", "-c", "synchronous_commit=off",
		"-c", "full_page_writes=off", "-c", "max_connections=200", "-c", "jit=off",
	}
	// For experiments: more server settings, "name=value" separated by
	// spaces. A setting given twice takes its last value.
	for _, s := range strings.Fields(os.Getenv("PSTS_PG_SETTINGS")) {
		cmd = append(cmd, "-c", s)
	}
	c, err := Run(ctx, RunOpts{
		Image: PostgresImage, Workspace: emptyDir(), Mounts: map[string]string{vol: pgData},
		Env: map[string]string{
			"POSTGRES_USER": pgUser, "POSTGRES_PASSWORD": pgPassword, "POSTGRES_DB": pgDB,
		},
		Cmd:  cmd,
		CPUs: limits.CPUs, Memory: limits.Memory,
		Networks: map[string]string{network: pgAlias},
	})
	if err != nil {
		p.Remove()
		return nil, err
	}
	p.Container = c
	if err := p.wait(ctx, 60*time.Second); err != nil {
		logs := c.Logs(20)
		p.Remove()
		return nil, fmt.Errorf("%w\n%s", err, logs)
	}
	return p, nil
}

// wait blocks until the server accepts connections over the network (the
// entrypoint's first start, which creates the database, only listens on a
// socket).
func (p *Postgres) wait(ctx context.Context, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for {
		out, err := docker(ctx, "exec", p.ID, "pg_isready", "-h", "127.0.0.1", "-U", pgUser, "-d", pgDB)
		if err == nil {
			// The first start restarts the server once the database exists;
			// make sure the real one is up by asking twice.
			time.Sleep(300 * time.Millisecond)
			if _, err := docker(ctx, "exec", p.ID, "pg_isready", "-h", "127.0.0.1", "-U", pgUser, "-d", pgDB); err == nil {
				return nil
			}
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("database not ready within %s: %s", timeout, strings.TrimSpace(string(out)))
		}
		time.Sleep(200 * time.Millisecond)
	}
}

// Keep copies the database aside as it is now. Snapshot then saves that
// copy: whatever is written after Keep (the benchmark's data) is dropped.
func (p *Postgres) Keep(ctx context.Context) error {
	script := fmt.Sprintf("set -eo pipefail; createdb -U %[1]s -T template0 %[2]s; pg_dump -U %[1]s -d %[3]s | psql -q -v ON_ERROR_STOP=1 -U %[1]s -d %[2]s >/dev/null; psql -q -U %[1]s -d %[2]s -c ANALYZE",
		pgUser, pgKeep, pgDB)
	if out, err := docker(ctx, "exec", p.ID, "bash", "-c", script); err != nil {
		_, _ = docker(ctx, "exec", p.ID, "dropdb", "-U", pgUser, "--if-exists", pgKeep)
		return fmt.Errorf("copy database aside: %w\n%s", err, tail(out, 10))
	}
	p.kept = true
	return nil
}

// Analyze refreshes the planner's statistics for every table. After a bulk
// load the server would do it by itself within a minute or so; doing it at
// a fixed moment keeps that timing from deciding the query plans.
func (p *Postgres) Analyze(ctx context.Context) error {
	if out, err := docker(ctx, "exec", p.ID, "psql", "-q", "-v", "ON_ERROR_STOP=1", "-U", pgUser, "-d", pgDB, "-c", "ANALYZE"); err != nil {
		return fmt.Errorf("analyze database: %w\n%s", err, tail(out, 10))
	}
	return nil
}

// Snapshot writes a plain SQL dump (for reading) to dir/name.sql, then
// stops the server cleanly and saves its data directory to
// dir/name.tar.gz (for restoring). The database can't be used after.
func (p *Postgres) Snapshot(ctx context.Context, dir, name string) (string, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	if p.kept {
		out, err := docker(ctx, "exec", p.ID, "psql", "-q", "-v", "ON_ERROR_STOP=1", "-U", pgUser, "-d", "postgres",
			"-c", "DROP DATABASE "+pgDB+" WITH (FORCE)", "-c", "ALTER DATABASE "+pgKeep+" RENAME TO "+pgDB)
		if err != nil {
			return "", fmt.Errorf("drop the benchmark's data: %w\n%s", err, tail(out, 10))
		}
		p.kept = false
	}
	var dump, errOut bytes.Buffer
	cmd := exec.CommandContext(ctx, "docker", "exec", p.ID, "pg_dump", "-U", pgUser, "-d", pgDB, "--no-owner")
	cmd.Stdout, cmd.Stderr = &dump, &errOut
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("dump database: %w\n%s", err, tail(errOut.Bytes(), 10))
	}
	if err := os.WriteFile(filepath.Join(dir, name+".sql"), dump.Bytes(), 0o644); err != nil {
		return "", err
	}
	if out, err := docker(ctx, "stop", "-t", "60", p.ID); err != nil {
		return "", fmt.Errorf("stop database: %w\n%s", err, tail(out, 5))
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	out, err := docker(ctx, "run", "--rm", "-v", p.volume+":"+pgData+":ro", "-v", abs+":/s", "--entrypoint", "sh",
		PostgresImage, "-c", fmt.Sprintf("tar -czf /s/%s.tar.gz -C %s . && chown %s /s/%s.tar.gz", name, pgData, CurrentUser(), name))
	if err != nil {
		return "", fmt.Errorf("save database snapshot: %w\n%s", err, tail(out, 10))
	}
	return filepath.Join(abs, name+".tar.gz"), nil
}

// Usage is what the database used so far.
func (p *Postgres) Usage() Usage {
	if p == nil || p.Container == nil {
		return Usage{}
	}
	return p.Sampler.Usage()
}

// Remove deletes the server and its data volume, returning its usage.
func (p *Postgres) Remove() Usage {
	if p == nil {
		return Usage{}
	}
	var u Usage
	if p.Container != nil {
		u = p.Container.Remove()
	}
	_, _ = docker(context.Background(), "volume", "rm", "-f", p.volume)
	return u
}

// emptyDir is an empty folder to mount as a container's /workspace when it
// needs none.
func emptyDir() string {
	dir := filepath.Join(os.TempDir(), "psts-empty")
	_ = os.MkdirAll(dir, 0o755)
	return dir
}
