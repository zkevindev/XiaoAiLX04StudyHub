package api

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAdminWebReadsFilesFromDisk(t *testing.T) {
	webDir := t.TempDir()
	index := filepath.Join(webDir, "index.html")
	if err := os.WriteFile(index, []byte("first deployment"), 0600); err != nil {
		t.Fatal(err)
	}

	s := &Server{mux: http.NewServeMux()}
	s.cfg.WebDir = webDir
	s.registerRoutes()
	handler := s.Handler()
	checkIndex := func(want string) {
		t.Helper()
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/admin/", nil))
		if recorder.Code != http.StatusOK || !strings.Contains(recorder.Body.String(), want) {
			t.Fatalf("admin response = %d %q, want %q", recorder.Code, recorder.Body.String(), want)
		}
		if recorder.Header().Get("Cache-Control") != "no-cache" {
			t.Fatal("admin responses should revalidate cached files")
		}
	}
	checkIndex("first deployment")
	if err := os.WriteFile(index, []byte("next deployment"), 0600); err != nil {
		t.Fatal(err)
	}
	checkIndex("next deployment")

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/admin/missing.js", nil))
	if recorder.Code != http.StatusNotFound {
		t.Fatalf("missing asset status = %d, want 404", recorder.Code)
	}
}
