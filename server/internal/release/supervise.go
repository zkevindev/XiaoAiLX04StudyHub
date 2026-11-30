package release

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	_ "modernc.org/sqlite"
)

type Runtime struct {
	DataDir     string
	ImageBinary string
	ImageWebDir string
	ListenAddr  string
}

type child struct {
	proc *os.Process
	done chan error
}

func (p *child) stop() {
	if p == nil {
		return
	}
	_ = p.proc.Signal(syscall.SIGTERM)
	select {
	case <-p.done:
	case <-time.After(8 * time.Second):
		_ = p.proc.Kill()
		<-p.done
	}
}

// Run keeps the update worker in the image and runs each application release as a child.
func (m *Manager) Run(ctx context.Context, rt Runtime) error {
	lock, err := os.OpenFile(filepath.Join(m.root, "supervisor.lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return err
	}
	defer lock.Close()
	if err = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		return errors.New("another release supervisor owns this volume")
	}
	state, err := m.readState()
	if err != nil {
		return err
	}
	pending, err := m.readJob()
	if err != nil {
		return err
	}
	if state.Result == "applying" && pending.Version != "" {
		state.Result, state.Message = "rolled_back", "上次切换中断，已启动此前版本"
		if err = m.writeJSON("state.json", state, false); err != nil {
			return err
		}
		m.removeJob(pending)
	} else if pending.Version != "" && pending.Version == state.Active {
		m.removeJob(pending) // Result was committed before the previous process exited.
	}
	m.prune(state)
	active, err := m.start(ctx, rt, state.Active)
	if err != nil && state.Previous != "" && ctx.Err() == nil {
		active, err = m.recover(ctx, rt, &state)
	}
	if err != nil {
		return err
	}
	defer func() { active.stop() }()
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case ended := <-active.done:
			active = nil
			if ctx.Err() != nil {
				return nil
			}
			if state.Previous == "" {
				return fmt.Errorf("active StudyHub process exited: %v", ended)
			}
			active, err = m.recover(ctx, rt, &state)
			if err != nil {
				return err
			}
		case <-ticker.C:
			pending, err = m.readJob()
			if err != nil {
				return err
			}
			if pending.Version == "" {
				continue
			}
			if err = m.apply(ctx, rt, pending, &state, &active); err != nil {
				return err
			}
			if ctx.Err() != nil {
				return nil
			}
		}
	}
}

func (m *Manager) recover(ctx context.Context, rt Runtime, state *State) (*child, error) {
	fallback, err := m.start(ctx, rt, state.Previous)
	if err != nil {
		return nil, fmt.Errorf("start fallback release: %w", err)
	}
	state.Active, state.Previous = state.Previous, ""
	state.Result, state.Message = "rolled_back", "运行版本退出，已恢复可用版本"
	if err = m.writeJSON("state.json", *state, false); err != nil {
		fallback.stop()
		return nil, err
	}
	m.prune(*state)
	return fallback, nil
}

func (m *Manager) apply(ctx context.Context, rt Runtime, pending job, state *State, active **child) error {
	previous := *state
	state.Result, state.Message = "applying", "正在检查发布包并备份数据库"
	if err := m.writeJSON("state.json", *state, false); err != nil {
		return err
	}
	if err := m.prepare(pending, previous); err != nil {
		log.Printf("validate server release: %v", err)
		return m.finish(pending, state, "failed", "发布包无法安装，当前版本仍在运行")
	}
	if err := m.backupDB(ctx, rt.DataDir); err != nil {
		log.Printf("backup before server release: %v", err)
		return m.finish(pending, state, "failed", "数据库快照未完成，已取消切换")
	}
	(*active).stop()
	*active = nil
	candidate, err := m.start(ctx, rt, pending.Version)
	if ctx.Err() != nil {
		return nil
	} // The startup path restores the previous release if interrupted.
	if err != nil {
		log.Printf("start candidate server release: %v", err)
		var restoreErr error
		*active, restoreErr = m.start(ctx, rt, previous.Active)
		if restoreErr != nil {
			return fmt.Errorf("restore previous server release: %w", restoreErr)
		}
		return m.finish(pending, state, "rolled_back", "新版本健康检查失败，已切回原版本")
	}
	*active = candidate
	state.Active, state.Previous = pending.Version, previous.Active
	return m.finish(pending, state, "applied", "版本已通过健康检查")
}

func (m *Manager) finish(pending job, state *State, result, message string) error {
	state.Result, state.Message = result, message
	if err := m.writeJSON("state.json", *state, false); err != nil {
		return err
	}
	m.removeJob(pending)
	m.prune(*state)
	return nil
}

func (m *Manager) removeJob(pending job) {
	_ = os.Remove(filepath.Join(m.root, "pending.json"))
	if strings.HasPrefix(pending.Archive, "bundle-") && filepath.Base(pending.Archive) == pending.Archive {
		_ = os.Remove(filepath.Join(m.root, "incoming", pending.Archive))
	}
}

func (m *Manager) prune(state State) {
	root := filepath.Join(m.root, "releases")
	entries, _ := os.ReadDir(root)
	for _, e := range entries {
		if e.IsDir() && e.Name() != state.Active && e.Name() != state.Previous {
			_ = os.RemoveAll(filepath.Join(root, e.Name()))
		}
	}
}

func (m *Manager) prepare(pending job, state State) error {
	if !validVersion(pending.Version) || pending.Version == state.Active {
		return errors.New("invalid target release")
	}
	if pending.Archive == "" {
		if pending.Version != state.Previous {
			return ErrNoPrevious
		}
		return nil
	}
	if !strings.HasPrefix(pending.Archive, "bundle-") || filepath.Base(pending.Archive) != pending.Archive || pending.Version == ImageVersion {
		return errors.New("invalid queued bundle")
	}
	if pending.Version == state.Previous {
		return errors.New("use rollback to activate the saved previous version")
	}
	file, err := os.Open(filepath.Join(m.root, "incoming", pending.Archive))
	if err != nil {
		return err
	}
	defer file.Close()
	root := filepath.Join(m.root, "releases")
	dest, err := os.MkdirTemp(root, ".extract-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dest)
	manifest, err := m.verify(file, pending.Signature, dest)
	if err != nil {
		return err
	}
	if manifest.Version != pending.Version {
		return errors.New("bundle version mismatch")
	}
	return os.Rename(dest, filepath.Join(root, pending.Version))
}

func (m *Manager) backupDB(parent context.Context, dataDir string) error {
	ctx, cancel := context.WithTimeout(parent, 20*time.Second)
	defer cancel()
	dbURL := url.URL{Scheme: "file", Path: filepath.Join(dataDir, "studyhub.db"), RawQuery: "mode=ro&_pragma=busy_timeout(5000)"}
	db, err := sql.Open("sqlite", dbURL.String())
	if err != nil {
		return err
	}
	defer db.Close()
	target := filepath.Join(m.root, "backups", fmt.Sprintf("%d.db", time.Now().UnixNano()))
	if _, err = db.ExecContext(ctx, "VACUUM INTO ?", target); err != nil {
		_ = os.Remove(target)
		return err
	}
	return os.Chmod(target, 0o600)
}

func (m *Manager) start(ctx context.Context, rt Runtime, version string) (*child, error) {
	if !validVersion(version) {
		return nil, errors.New("invalid release state")
	}
	binary, web := rt.ImageBinary, rt.ImageWebDir
	var stagedBinary string
	if version != ImageVersion {
		root := filepath.Join(m.root, "releases", version)
		binary, web = filepath.Join(root, "studyhub"), filepath.Join(root, "web")
		var err error
		stagedBinary, err = stageExecutable(binary)
		if err != nil {
			return nil, err
		}
		binary = stagedBinary
	}
	started := false
	defer func() {
		if !started && stagedBinary != "" {
			_ = os.Remove(stagedBinary)
		}
	}()
	binary, err := filepath.Abs(binary)
	if err != nil {
		return nil, err
	}
	host, port, err := net.SplitHostPort(rt.ListenAddr)
	if err != nil {
		return nil, err
	}
	switch host {
	case "", "0.0.0.0", "::":
		host = "127.0.0.1"
	}
	cmd := exec.Command(binary)
	cmd.Env = append(os.Environ(), "WEB_DIR="+web, "STUDYHUB_RELEASE_SUPERVISED=1")
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err = cmd.Start(); err != nil {
		return nil, err
	}
	started = true
	p := &child{proc: cmd.Process, done: make(chan error, 1)}
	go func() {
		err := cmd.Wait()
		if stagedBinary != "" {
			_ = os.Remove(stagedBinary)
		}
		p.done <- err
	}()
	client := &http.Client{Timeout: time.Second, Transport: &http.Transport{Proxy: nil, DisableKeepAlives: true}}
	deadline := time.NewTimer(35 * time.Second)
	defer deadline.Stop()
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			p.stop()
			return nil, ctx.Err()
		case err := <-p.done:
			return nil, fmt.Errorf("release exited before becoming healthy: %v", err)
		case <-deadline.C:
			p.stop()
			return nil, errors.New("release health check timed out")
		case <-ticker.C:
			resp, err := client.Get("http://" + net.JoinHostPort(host, port) + "/healthz")
			if err != nil {
				continue
			}
			var status struct {
				OK bool `json:"ok"`
			}
			err = json.NewDecoder(io.LimitReader(resp.Body, 1024)).Decode(&status)
			_ = resp.Body.Close()
			if resp.StatusCode == http.StatusOK && err == nil && status.OK {
				return p, nil
			}
		}
	}
}

// Some bind mounts can be noexec. Keep the release persistent but execute a
// private copy from the container's writable layer.
func stageExecutable(source string) (string, error) {
	input, err := os.Open(source)
	if err != nil {
		return "", err
	}
	defer input.Close()
	output, err := os.CreateTemp("", "studyhub-exec-")
	if err != nil {
		return "", err
	}
	if _, err = io.Copy(output, input); err == nil {
		err = output.Chmod(0o700)
	}
	if closeErr := output.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		_ = os.Remove(output.Name())
		return "", err
	}
	return output.Name(), nil
}
