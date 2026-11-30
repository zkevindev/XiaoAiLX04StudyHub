// Package release manages signed application releases on the persistent data volume.
package release

import (
	"archive/tar"
	"compress/gzip"
	"crypto/ed25519"
	"crypto/sha256"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
)

const (
	MaxArchive      = 64 << 20
	maxExpanded     = 128 << 20
	SignatureDomain = "studyhub-server-release-v1\x00"
	ImageVersion    = "image"
)

var (
	ErrBusy          = errors.New("已有服务端更新任务")
	ErrNoPrevious    = errors.New("没有可回滚的上一版")
	ErrAlreadyActive = errors.New("该版本已是当前版本")
	versionPattern   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)
)

type Manager struct {
	root string
	key  ed25519.PublicKey
}

type Manifest struct {
	Version string `json:"version"`
	Target  string `json:"target"`
}

type State struct {
	Active   string `json:"active"`
	Previous string `json:"previous,omitempty"`
	Result   string `json:"result"`
	Message  string `json:"message,omitempty"`
	Pending  string `json:"pending,omitempty"`
}

type job struct {
	Version   string `json:"version"`
	Archive   string `json:"archive,omitempty"`
	Signature []byte `json:"signature,omitempty"`
}

func Open(dataDir, publicKeyFile string) (*Manager, error) {
	keyFile, err := os.ReadFile(publicKeyFile)
	if err != nil {
		return nil, err
	}
	block, _ := pem.Decode(keyFile)
	if block == nil || block.Type != "PUBLIC KEY" {
		return nil, errors.New("expected an Ed25519 PEM public key")
	}
	parsed, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		return nil, err
	}
	key, ok := parsed.(ed25519.PublicKey)
	if !ok {
		return nil, errors.New("expected an Ed25519 public key")
	}
	root := filepath.Join(dataDir, "server-updates")
	for _, name := range []string{"releases", "incoming", "backups"} {
		if err := os.MkdirAll(filepath.Join(root, name), 0o700); err != nil {
			return nil, err
		}
	}
	return &Manager{root: root, key: key}, nil
}

func validVersion(v string) bool { return v != "." && v != ".." && versionPattern.MatchString(v) }

func (m *Manager) State() (State, error) {
	state, err := m.readState()
	if err != nil {
		return State{}, err
	}
	pending, err := m.readJob()
	state.Pending = pending.Version
	return state, err
}

func (m *Manager) readState() (State, error) {
	state := State{Active: ImageVersion, Result: "idle"}
	data, err := os.ReadFile(filepath.Join(m.root, "state.json"))
	if errors.Is(err, os.ErrNotExist) {
		return state, nil
	}
	if err != nil {
		return State{}, err
	}
	err = json.Unmarshal(data, &state)
	return state, err
}

func (m *Manager) readJob() (job, error) {
	var pending job
	data, err := os.ReadFile(filepath.Join(m.root, "pending.json"))
	if errors.Is(err, os.ErrNotExist) {
		return pending, nil
	}
	if err != nil {
		return pending, err
	}
	err = json.Unmarshal(data, &pending)
	return pending, err
}

func (m *Manager) writeJSON(name string, v any, exclusive bool) error {
	file, err := os.CreateTemp(m.root, ".state-")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	if err = json.NewEncoder(file).Encode(v); err == nil {
		err = file.Sync()
	}
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	target := filepath.Join(m.root, name)
	if !exclusive {
		return os.Rename(file.Name(), target)
	}
	err = os.Link(file.Name(), target)
	if errors.Is(err, os.ErrExist) {
		return ErrBusy
	}
	return err
}

// Upload verifies the detached signature and bundle before publishing a job for the worker.
func (m *Manager) Upload(src io.Reader, signature []byte) (string, error) {
	if len(signature) != ed25519.SignatureSize {
		return "", errors.New("签名文件应为 64 字节")
	}
	state, err := m.State()
	if err != nil {
		return "", err
	}
	if state.Pending != "" {
		return "", ErrBusy
	}
	file, err := os.CreateTemp(filepath.Join(m.root, "incoming"), "bundle-")
	if err != nil {
		return "", err
	}
	defer file.Close()
	keep := false
	defer func() {
		if !keep {
			_ = os.Remove(file.Name())
		}
	}()
	n, err := io.Copy(file, io.LimitReader(src, MaxArchive+1))
	if err != nil {
		return "", err
	}
	if n > MaxArchive {
		return "", errors.New("发布包超过 64 MiB")
	}
	manifest, err := m.verify(file, signature, "")
	if err != nil {
		return "", err
	}
	if manifest.Version == state.Active || manifest.Version == state.Previous {
		return "", ErrAlreadyActive
	}
	if err := file.Sync(); err != nil {
		return "", err
	}
	pending := job{Version: manifest.Version, Archive: filepath.Base(file.Name()), Signature: signature}
	if err := m.writeJSON("pending.json", pending, true); err != nil {
		return "", err
	}
	keep = true
	return manifest.Version, nil
}

func (m *Manager) Rollback() (string, error) {
	state, err := m.State()
	if err != nil {
		return "", err
	}
	if state.Pending != "" {
		return "", ErrBusy
	}
	if state.Previous == "" {
		return "", ErrNoPrevious
	}
	return state.Previous, m.writeJSON("pending.json", job{Version: state.Previous}, true)
}

func (m *Manager) verify(file *os.File, signature []byte, destination string) (Manifest, error) {
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return Manifest{}, err
	}
	digest := sha256.New()
	n, err := io.Copy(digest, io.LimitReader(file, MaxArchive+1))
	if err != nil {
		return Manifest{}, err
	}
	if n > MaxArchive || !ed25519.Verify(m.key, append([]byte(SignatureDomain), digest.Sum(nil)...), signature) {
		return Manifest{}, errors.New("发布包签名无效")
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return Manifest{}, err
	}
	return readArchive(file, destination)
}

func readArchive(src io.Reader, destination string) (Manifest, error) {
	gz, err := gzip.NewReader(src)
	if err != nil {
		return Manifest{}, errors.New("发布包应为 tar.gz")
	}
	defer gz.Close()
	bundle := tar.NewReader(gz)
	var manifest Manifest
	var expanded int64
	seen := make(map[string]bool)
	for {
		header, err := bundle.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return Manifest{}, err
		}
		name := strings.TrimSuffix(header.Name, "/")
		if name != path.Clean(name) || strings.Contains(name, "\\") || seen[name] || len(seen) >= 12000 ||
			(name != "manifest.json" && name != "studyhub" && name != "web" && !strings.HasPrefix(name, "web/")) {
			return Manifest{}, fmt.Errorf("发布包包含无效路径 %q", name)
		}
		seen[name] = true
		if header.Typeflag == tar.TypeDir && (name == "web" || strings.HasPrefix(name, "web/")) && name != "web/index.html" {
			continue
		}
		if header.Typeflag != tar.TypeReg || name == "web" || header.Size < 0 || header.Size > maxExpanded-expanded {
			return Manifest{}, errors.New("发布包含链接、特殊文件或超过解包容量")
		}
		expanded += header.Size
		if name == "manifest.json" {
			if header.Size > 4096 {
				return Manifest{}, errors.New("发布清单过大")
			}
			data, err := io.ReadAll(bundle)
			if err != nil {
				return Manifest{}, err
			}
			if err = json.Unmarshal(data, &manifest); err != nil {
				return Manifest{}, errors.New("发布清单无效")
			}
			continue
		}
		if (name == "studyhub" || name == "web/index.html") && header.Size == 0 {
			return Manifest{}, errors.New("程序或首页为空")
		}
		if destination != "" {
			if err := extractFile(destination, name, bundle); err != nil {
				return Manifest{}, err
			}
		}
	}
	if !seen["studyhub"] || !seen["web/index.html"] || manifest.Version == ImageVersion || !validVersion(manifest.Version) || manifest.Target != runtime.GOOS+"/"+runtime.GOARCH {
		return Manifest{}, errors.New("发布包缺少程序或前端首页，或版本、平台和当前服务器不匹配")
	}
	return manifest, nil
}

func extractFile(root, name string, src io.Reader) error {
	filename := filepath.Join(root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(filename), 0o700); err != nil {
		return err
	}
	mode := os.FileMode(0o600)
	if name == "studyhub" {
		mode = 0o700
	}
	file, err := os.OpenFile(filename, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return err
	}
	_, err = io.Copy(file, src)
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	return err
}
