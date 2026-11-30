package api

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"testing"

	"github.com/xiaoailx04/studyhub/internal/music"
)

// ServeMux decodes wildcard path segments before Request.PathValue. Literal
// percent sequences in a filename must not be decoded a second time.
// https://pkg.go.dev/net/http#ServeMux
func TestMusicSpecialNamesStreamAndDelete(t *testing.T) {
	s, _ := customServer(t)
	library, err := music.NewLibrary(filepath.Join(t.TempDir(), "library"))
	if err != nil {
		t.Fatal(err)
	}
	s.music = library
	content := []byte("ID3 synthetic transport fixture, not a real song")
	for _, playlist := range []string{"Kids' Songs", "百分号%歌单"} {
		for _, filename := range []string{"100%喜欢.mp3", "literal%20.mp3", "don't worry.mp3", "晨读·春天.mp3"} {
			track, err := library.SaveTrack(playlist, filename, bytes.NewReader(content))
			if err != nil {
				t.Fatal(err)
			}
			w := customRequest(s, "GET", track.Stream, "", "device")
			if w.Code != 200 || !bytes.Equal(w.Body.Bytes(), content) {
				t.Fatalf("stream %q/%q: %d %s", playlist, filename, w.Code, w.Body.String())
			}
			r := httptest.NewRequest("GET", track.Stream, nil)
			r.Header.Set("X-Device-Token", s.cfg.DeviceToken)
			r.Header.Set("Range", "bytes=0-2")
			partial := httptest.NewRecorder()
			s.Handler().ServeHTTP(partial, r)
			if partial.Code != http.StatusPartialContent || partial.Body.String() != "ID3" {
				t.Fatalf("range %s: %d %s", track.Stream, partial.Code, partial.Body.String())
			}
			path := fmt.Sprintf("/api/v1/admin/music/%s/%s", url.PathEscape(playlist), url.PathEscape(filename))
			if denied := customRequest(s, "DELETE", path, "", "device"); denied.Code != 401 {
				t.Fatal("device deleted parent library")
			}
			w = customRequest(s, "DELETE", path, "", "parent")
			if w.Code != 200 {
				t.Fatalf("delete %q/%q: %d %s", playlist, filename, w.Code, w.Body.String())
			}
			if _, err := library.ResolveTrackPath(playlist, filename); !os.IsNotExist(err) {
				t.Fatalf("file still present: %v", err)
			}
		}
	}
}

func TestMusicPathTraversalRemainsBlocked(t *testing.T) {
	s, _ := customServer(t)
	parent := t.TempDir()
	library, err := music.NewLibrary(filepath.Join(parent, "library"))
	if err != nil {
		t.Fatal(err)
	}
	s.music = library
	outside := filepath.Join(parent, "outside.mp3")
	marker := []byte("must remain private and present")
	if err := os.WriteFile(outside, marker, 0600); err != nil {
		t.Fatal(err)
	}
	for _, suffix := range []string{"%2e%2e/outside.mp3", "%2e%2e%2flibrary/outside.mp3", "safe/%2e%2e%2foutside.mp3", "safe/sub%2foutside.mp3"} {
		if w := customRequest(s, "GET", "/api/v1/music/stream/"+suffix, "", "device"); w.Code != 404 {
			t.Fatalf("traversal GET %s returned %d", suffix, w.Code)
		}
		if w := customRequest(s, "DELETE", "/api/v1/admin/music/"+suffix, "", "parent"); w.Code != 404 {
			t.Fatalf("traversal DELETE %s returned %d", suffix, w.Code)
		}
	}
	actual, err := os.ReadFile(outside)
	if err != nil || !bytes.Equal(actual, marker) {
		t.Fatalf("outside file modified: %q %v", actual, err)
	}
}
