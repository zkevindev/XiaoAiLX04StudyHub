package release

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"database/sql"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"testing"
	"time"
)

func TestReleaseUploadAndRollback(t *testing.T) {
	dir := t.TempDir()
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := x509.MarshalPKIXPublicKey(public)
	if err != nil {
		t.Fatal(err)
	}
	key := filepath.Join(dir, "pub.pem")
	mustWrite(t, key, pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: encoded}), 0o600)
	m, err := Open(dir, key)
	if err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", filepath.Join(dir, "studyhub.db"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec("CREATE TABLE live_data (content TEXT); INSERT INTO live_data VALUES ('retained')"); err != nil {
		t.Fatal(err)
	}
	db.Close()
	port, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := port.Addr().String()
	port.Close()
	t.Setenv("LISTEN_ADDR", addr)
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	launcher := []byte("#!/bin/sh\nexec " + strconv.Quote(exe) + " -test.run=^TestReleaseFixture$\n")
	image := filepath.Join(dir, "image")
	mustWrite(t, image, launcher, 0o700)
	mustWrite(t, filepath.Join(dir, "index.html"), []byte("image"), 0o600)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- m.Run(ctx, Runtime{DataDir: dir, ImageBinary: image, ImageWebDir: dir, ListenAddr: addr})
	}()
	t.Cleanup(func() {
		cancel()
		if err := <-done; err != nil {
			t.Error(err)
		}
	})

	await := func(active, result, content string) {
		t.Helper()
		client := &http.Client{Timeout: time.Second}
		for limit := time.Now().Add(12 * time.Second); time.Now().Before(limit); time.Sleep(100 * time.Millisecond) {
			state, err := m.State()
			if err != nil || state.Active != active || state.Result != result || state.Pending != "" {
				continue
			}
			res, err := client.Get("http://" + addr + "/")
			if err != nil {
				continue
			}
			body, _ := io.ReadAll(res.Body)
			res.Body.Close()
			if res.StatusCode == 200 && string(body) == content {
				return
			}
		}
		state, _ := m.State()
		t.Fatalf("expected %s / %s / %s, got %+v", active, result, content, state)
	}
	await("image", "idle", "image")
	badPath, auth := testBundle(t, private, "bad-path", launcher, "unsafe", true)
	if _, err = m.Upload(bytes.NewReader(badPath), auth); err == nil {
		t.Fatal("accepted a signed path traversal")
	}
	bad, auth := testBundle(t, private, "broken", []byte("#!/bin/sh\nexit 42\n"), "broken", false)
	wrong := append([]byte(nil), auth...)
	wrong[0] ^= 1
	if _, err = m.Upload(bytes.NewReader(bad), wrong); err == nil {
		t.Fatal("accepted a bad signature")
	}
	if _, err = m.Upload(bytes.NewReader(bad), auth); err != nil {
		t.Fatal(err)
	}
	if _, err = m.Upload(bytes.NewReader(bad), auth); !errors.Is(err, ErrBusy) {
		t.Fatalf("expected one pending update: %v", err)
	}
	await("image", "rolled_back", "image")
	good, auth := testBundle(t, private, "test-v2", launcher, "updated", false)
	if _, err = m.Upload(bytes.NewReader(good), auth); err != nil {
		t.Fatal(err)
	}
	await("test-v2", "applied", "updated")
	if _, err = m.Rollback(); err != nil {
		t.Fatal(err)
	}
	await("image", "applied", "image")
	snapshots, err := os.ReadDir(filepath.Join(dir, "server-updates", "backups"))
	if err != nil || len(snapshots) < 3 {
		t.Fatalf("expected database snapshot per switch: %v, %v", snapshots, err)
	}
}

func TestReleaseFixture(t *testing.T) {
	if os.Getenv("STUDYHUB_RELEASE_SUPERVISED") != "1" {
		return
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(`{"ok":true}`)) })
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		body, err := os.ReadFile(filepath.Join(os.Getenv("WEB_DIR"), "index.html"))
		if err != nil {
			http.Error(w, "unavailable", 500)
			return
		}
		w.Write(body)
	})
	if err := http.ListenAndServe(os.Getenv("LISTEN_ADDR"), mux); err != nil {
		t.Fatal(err)
	}
}

func mustWrite(t *testing.T, path string, data []byte, mode os.FileMode) {
	t.Helper()
	if err := os.WriteFile(path, data, mode); err != nil {
		t.Fatal(err)
	}
}

func testBundle(t *testing.T, key ed25519.PrivateKey, version string, binary []byte, web string, traversal bool) ([]byte, []byte) {
	t.Helper()
	var data bytes.Buffer
	compressor := gzip.NewWriter(&data)
	archive := tar.NewWriter(compressor)
	manifest, _ := json.Marshal(Manifest{Version: version, Target: runtime.GOOS + "/" + runtime.GOARCH})
	files := map[string][]byte{"manifest.json": manifest, "studyhub": binary, "web/index.html": []byte(web)}
	if traversal {
		files["web/../../outside"] = []byte("unsafe")
	}
	for name, body := range files {
		if err := archive.WriteHeader(&tar.Header{Name: name, Size: int64(len(body)), Mode: 0o644, Typeflag: tar.TypeReg}); err != nil {
			t.Fatal(err)
		}
		if _, err := archive.Write(body); err != nil {
			t.Fatal(err)
		}
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	if err := compressor.Close(); err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(data.Bytes())
	return data.Bytes(), ed25519.Sign(key, append([]byte(SignatureDomain), digest[:]...))
}
