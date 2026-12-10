// Package sandbox runs implementations in Docker: it builds a language image,
// builds a workspace in a fresh container and starts it with fixed limits.
// It shells out to the docker CLI, so nothing beyond Docker is needed.
package sandbox

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Port is where every implementation must listen inside its container.
const Port = "8080"

// Limits are the resources an implementation gets while graded.
type Limits struct {
	CPUs   string // e.g. "2"
	Memory string // e.g. "1g"
}

// Language is a folder under languages/: a Dockerfile and a prompt line.
type Language struct {
	Name  string
	Dir   string
	Image string
}

// LoadLanguage finds languages/<name>.
func LoadLanguage(root, name string) (Language, error) {
	dir := filepath.Join(root, name)
	if _, err := os.Stat(filepath.Join(dir, "Dockerfile")); err != nil {
		return Language{}, fmt.Errorf("language %q: no Dockerfile in %s", name, dir)
	}
	return Language{Name: name, Dir: dir, Image: "psts-lang-" + name}, nil
}

// BuildImage builds (or reuses from cache) the language image.
func (l Language) BuildImage(ctx context.Context) error {
	out, err := docker(ctx, "build", "-q", "-t", l.Image, l.Dir)
	if err != nil {
		return fmt.Errorf("build image %s: %w\n%s", l.Image, err, tail(out, 40))
	}
	return nil
}

// StepError is a failure the agent caused and should be told about, such as
// a missing build.sh or a build that fails. Log is what the agent needs.
type StepError struct {
	Step string // "workspace", "build" or "start"
	Msg  string
	Log  string
}

func (e *StepError) Error() string { return e.Step + ": " + e.Msg }

// Copy copies a workspace to a fresh temporary directory, leaving .git out,
// so grading never sees or changes the agent's working state.
func Copy(src string) (string, error) {
	for _, script := range []string{"build.sh", "start.sh"} {
		info, err := os.Stat(filepath.Join(src, script))
		if err != nil {
			return "", &StepError{Step: "workspace", Msg: script + " is missing from the workspace root"}
		}
		if info.Mode()&0o111 == 0 {
			return "", &StepError{Step: "workspace", Msg: script + " is not executable (chmod +x " + script + ")"}
		}
	}
	dst, err := os.MkdirTemp("", "psts-grade-")
	if err != nil {
		return "", err
	}
	err = filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, path)
		if rel == ".git" && d.IsDir() {
			return filepath.SkipDir
		}
		target := filepath.Join(dst, rel)
		info, err := d.Info()
		if err != nil {
			return err
		}
		switch {
		case d.IsDir():
			return os.MkdirAll(target, info.Mode().Perm()|0o700)
		case info.Mode()&fs.ModeSymlink != 0:
			link, err := os.Readlink(path)
			if err != nil {
				return err
			}
			return os.Symlink(link, target)
		case info.Mode().IsRegular():
			b, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			return os.WriteFile(target, b, info.Mode().Perm())
		}
		return nil // sockets, devices: not part of a workspace
	})
	if err != nil {
		os.RemoveAll(dst)
		return "", err
	}
	return dst, nil
}

// RunOpts describes one container.
type RunOpts struct {
	Image     string
	Workspace string            // mounted at /workspace, the working directory
	Mounts    map[string]string // more bind mounts: host dir -> container path
	Cmd       []string
	Env       map[string]string
	User      string // "uid:gid"; empty for the image's user
	CPUs      string // empty for no limit
	Memory    string
	Publish   bool // publish Port on a free loopback port
	// Networks are more Docker networks to join, besides the default
	// bridge, each with its alias ("" for none).
	Networks map[string]string
	// ReadOnly mounts the workspace read-only and makes the container's
	// own filesystem read-only, with /tmp an empty tmpfs: only what the
	// service writes elsewhere (its database) survives a restart.
	ReadOnly bool
}

// Container is a started, detached container.
type Container struct {
	ID      string
	BaseURL string // set when published
	Sampler *Sampler
	publish bool
}

// Run starts a detached container and begins sampling its cgroup.
func Run(ctx context.Context, o RunOpts) (*Container, error) {
	ws := o.Workspace + ":/workspace"
	if o.ReadOnly {
		ws += ":ro"
	}
	// With more networks the container is created, connected, then started,
	// so it never runs without them.
	verb := []string{"run", "-d"}
	if len(o.Networks) > 0 {
		verb = []string{"create"}
	}
	args := append(verb, "--name", "psts-"+randHex(6), "-v", ws, "-w", "/workspace")
	if o.ReadOnly {
		args = append(args, "--read-only", "--tmpfs", "/tmp:exec,mode=1777")
	}
	for host, path := range o.Mounts {
		args = append(args, "-v", host+":"+path)
	}
	if o.User != "" {
		args = append(args, "--user", o.User)
	}
	if o.CPUs != "" {
		args = append(args, "--cpus", o.CPUs)
	}
	if o.Memory != "" {
		args = append(args, "--memory", o.Memory, "--memory-swap", o.Memory)
	}
	if o.Publish {
		args = append(args, "-p", "127.0.0.1::"+Port)
	}
	for k, v := range o.Env {
		args = append(args, "-e", k+"="+v)
	}
	args = append(args, o.Image)
	args = append(args, o.Cmd...)
	out, err := docker(ctx, args...)
	if err != nil {
		return nil, fmt.Errorf("start container: %w\n%s", err, tail(out, 20))
	}
	c := &Container{ID: strings.TrimSpace(string(out)), publish: o.Publish}
	if len(o.Networks) > 0 {
		for name, alias := range o.Networks {
			cargs := []string{"network", "connect"}
			if alias != "" {
				cargs = append(cargs, "--alias", alias)
			}
			if out, err := docker(ctx, append(cargs, name, c.ID)...); err != nil {
				_, _ = docker(context.Background(), "rm", "-f", c.ID)
				return nil, fmt.Errorf("connect container to %s: %w\n%s", name, err, tail(out, 5))
			}
		}
		if out, err := docker(ctx, "start", c.ID); err != nil {
			_, _ = docker(context.Background(), "rm", "-f", c.ID)
			return nil, fmt.Errorf("start container: %w\n%s", err, tail(out, 20))
		}
	}
	c.Sampler = Sample(c.ID, time.Second)
	// An exited container has no port: the caller reports the failed start.
	if err := c.findPort(ctx); err != nil && c.Running() {
		c.Remove()
		return nil, err
	}
	return c, nil
}

func (c *Container) findPort(ctx context.Context) error {
	if !c.publish {
		return nil
	}
	port, err := docker(ctx, "port", c.ID, Port+"/tcp")
	host := strings.TrimSpace(strings.Split(string(port), "\n")[0])
	if _, _, perr := net.SplitHostPort(host); err != nil || perr != nil {
		return fmt.Errorf("find published port: %q", host)
	}
	c.BaseURL = "http://" + host
	return nil
}

// Restart kills the container without warning (SIGKILL) and starts it
// again, as a crashed host would. A read-only container comes back with
// nothing but its mounts. The published port may change.
func (c *Container) Restart(ctx context.Context) error {
	_, _ = docker(ctx, "kill", "-s", "KILL", c.ID)
	if out, err := docker(ctx, "start", c.ID); err != nil {
		return fmt.Errorf("restart container: %w\n%s", err, tail(out, 10))
	}
	return c.findPort(ctx)
}

// Wait blocks until the container exits and returns its exit code. When ctx
// ends first, the container is killed and ctx's error returned.
func (c *Container) Wait(ctx context.Context) (int, error) {
	type result struct {
		out []byte
		err error
	}
	ch := make(chan result, 1)
	go func() {
		out, err := docker(context.Background(), "wait", c.ID)
		ch <- result{out, err}
	}()
	select {
	case r := <-ch:
		if r.err != nil {
			return -1, fmt.Errorf("docker wait: %w", r.err)
		}
		code, _ := strconv.Atoi(strings.TrimSpace(string(r.out)))
		return code, nil
	case <-ctx.Done():
		c.Kill()
		<-ch
		return -1, ctx.Err()
	}
}

// Running reports whether the container is still up.
func (c *Container) Running() bool {
	out, err := docker(context.Background(), "inspect", "-f", "{{.State.Running}}", c.ID)
	return err == nil && strings.TrimSpace(string(out)) == "true"
}

// Exit is how a container ended.
type Exit struct {
	Code      int
	OOMKilled bool // killed by the kernel for going over its memory limit
}

// Exited reports whether the container has stopped, and how.
func (c *Container) Exited() (Exit, bool) {
	out, err := docker(context.Background(), "inspect", "-f", "{{.State.Running}} {{.State.ExitCode}} {{.State.OOMKilled}}", c.ID)
	if err != nil {
		return Exit{Code: -1}, true
	}
	f := strings.Fields(string(out))
	if len(f) != 3 || f[0] == "true" {
		return Exit{}, false
	}
	code, _ := strconv.Atoi(f[1])
	return Exit{Code: code, OOMKilled: f[2] == "true"}, true
}

// Logs returns the last lines of the container's output.
func (c *Container) Logs(lines int) string {
	out, _ := docker(context.Background(), "logs", "--tail", fmt.Sprint(lines), c.ID)
	return string(out)
}

// Follow streams the container's output to fn, one line at a time, until
// the container exits or is removed. The returned channel is closed when the
// stream ends.
func (c *Container) Follow(fn func(string)) <-chan struct{} {
	done := make(chan struct{})
	pr, pw := io.Pipe()
	cmd := exec.Command("docker", "logs", "-f", c.ID)
	cmd.Stdout, cmd.Stderr = pw, pw
	go func() {
		defer close(done)
		sc := bufio.NewScanner(pr)
		sc.Buffer(make([]byte, 64<<10), 16<<20)
		for sc.Scan() {
			fn(sc.Text())
		}
		_, _ = io.Copy(io.Discard, pr) // a line too long for the scanner
	}()
	if err := cmd.Start(); err != nil {
		pw.Close()
		return done
	}
	go func() {
		_ = cmd.Wait()
		pw.Close()
	}()
	return done
}

// Kill stops the container at once.
func (c *Container) Kill() { _, _ = docker(context.Background(), "kill", c.ID) }

// Remove stops sampling and deletes the container. It returns the final usage.
func (c *Container) Remove() Usage {
	u := c.Sampler.Stop()
	_, _ = docker(context.Background(), "rm", "-f", c.ID)
	return u
}

// Host is how grading containers run. They run as root, so build.sh may
// install whatever it needs; Chown hands files back to the host user.
type Host struct {
	Env map[string]string // added to every container
	// Caches are host dirs mounted into every build (host dir -> container
	// path): the language's dependency and compile caches, kept for the
	// whole run so a build doesn't start from nothing at every version.
	Caches map[string]string
	// Watch, when set, is told about each container as it starts, for live
	// usage readings.
	Watch func(*Container)
}

// CurrentUser is the host's "uid:gid".
func CurrentUser() string { return fmt.Sprintf("%d:%d", os.Getuid(), os.Getgid()) }

func (h Host) env(extra map[string]string) map[string]string {
	e := map[string]string{}
	for k, v := range h.Env {
		e[k] = v
	}
	for k, v := range extra {
		e[k] = v
	}
	return e
}

func (h Host) watch(c *Container) {
	if h.Watch != nil {
		h.Watch(c)
	}
}

// Build runs ./build.sh in a fresh container. A failure the agent caused is
// a *StepError carrying the log.
func (h Host) Build(ctx context.Context, img, dir string, limits Limits, timeout time.Duration) (Usage, error) {
	c, err := Run(ctx, RunOpts{
		Image: img, Workspace: dir, Mounts: h.Caches, Cmd: []string{"./build.sh"}, Env: h.env(nil),
		CPUs: limits.CPUs, Memory: limits.Memory,
	})
	if err != nil {
		return Usage{}, err
	}
	h.watch(c)
	wctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	code, err := c.Wait(wctx)
	log := tail([]byte(c.Logs(200)), 60)
	u := c.Remove()
	switch {
	case errors.Is(err, context.DeadlineExceeded) && ctx.Err() == nil:
		return u, &StepError{Step: "build", Msg: fmt.Sprintf("./build.sh did not finish within %s", timeout), Log: log}
	case err != nil:
		return u, err
	case code != 0:
		return u, &StepError{Step: "build", Msg: fmt.Sprintf("./build.sh failed with exit status %d", code), Log: log}
	}
	return u, nil
}

// Start runs ./start.sh detached with limits and the port published. With
// a database the service joins its network and runs read-only (see
// RunOpts.ReadOnly).
func (h Host) Start(ctx context.Context, img, dir string, limits Limits, env map[string]string, db *Postgres) (*Container, error) {
	e := map[string]string{"PORT": Port}
	for k, v := range env {
		e[k] = v
	}
	o := RunOpts{
		Image: img, Workspace: dir, Cmd: []string{"./start.sh"},
		CPUs: limits.CPUs, Memory: limits.Memory, Publish: true,
	}
	if db != nil {
		for k, v := range db.Env() {
			e[k] = v
		}
		o.Networks, o.ReadOnly = map[string]string{db.Network: ""}, true
	}
	o.Env = h.env(e)
	c, err := Run(ctx, o)
	if err == nil {
		h.watch(c)
	}
	return c, err
}

// Gateway is the address containers on the default bridge reach the host
// at. Services for containers bind here, never on all interfaces.
func Gateway(ctx context.Context) (string, error) {
	out, err := docker(ctx, "network", "inspect", "bridge", "-f", "{{(index .IPAM.Config 0).Gateway}}")
	if err != nil {
		return "", fmt.Errorf("find the docker bridge gateway: %w\n%s", err, out)
	}
	ip := strings.TrimSpace(string(out))
	if net.ParseIP(ip) == nil {
		return "", fmt.Errorf("unexpected docker bridge gateway %q", ip)
	}
	return ip, nil
}

// ImageID returns an image's content digest, for provenance.
func ImageID(ctx context.Context, img string) string {
	out, err := docker(ctx, "image", "inspect", "-f", "{{.Id}}", img)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func docker(ctx context.Context, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "docker", args...)
	var buf bytes.Buffer
	cmd.Stdout, cmd.Stderr = &buf, &buf
	err := cmd.Run()
	return buf.Bytes(), err
}

func tail(b []byte, n int) string {
	lines := strings.Split(strings.TrimRight(string(b), "\n"), "\n")
	if len(lines) > n {
		lines = append([]string{fmt.Sprintf("… %d earlier lines", len(lines)-n)}, lines[len(lines)-n:]...)
	}
	return strings.Join(lines, "\n")
}

func randHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// Chown gives dir back to the host user after root containers wrote to it,
// so the host can commit and remove it. It is a no-op when psts runs as root.
func Chown(ctx context.Context, img, dir string) error {
	if os.Getuid() == 0 {
		return nil
	}
	out, err := docker(ctx, "run", "--rm", "-v", dir+":/w", "--entrypoint", "chown", img, "-R", CurrentUser(), "/w")
	if err != nil {
		return fmt.Errorf("chown %s: %w\n%s", dir, err, tail(out, 10))
	}
	return nil
}

// CacheDirs maps the container paths an image names in its psts.cache
// label (space separated) to host dirs under root, creating them.
func CacheDirs(ctx context.Context, img, root string) (map[string]string, error) {
	out := map[string]string{}
	for _, path := range strings.Fields(Label(ctx, img, "psts.cache")) {
		if !strings.HasPrefix(path, "/") {
			return nil, fmt.Errorf("psts.cache of %s: %q is not an absolute path", img, path)
		}
		host := filepath.Join(root, strings.ReplaceAll(strings.Trim(path, "/"), "/", "_"))
		if err := os.MkdirAll(host, 0o755); err != nil {
			return nil, err
		}
		out[host] = path
	}
	return out, nil
}

// Label reads one label of an image, or "".
func Label(ctx context.Context, img, key string) string {
	out, err := docker(ctx, "image", "inspect", "-f", "{{index .Config.Labels \""+key+"\"}}", img)
	if err != nil {
		return ""
	}
	if s := strings.TrimSpace(string(out)); s != "<no value>" {
		return s
	}
	return ""
}
