package api

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/xiaoailx04/studyhub/internal/music"
	"github.com/xiaoailx04/studyhub/internal/store"
)

func TestWebDAVImportsAndPublishesBackup(t *testing.T) {
	s, _ := textbookServer(t)
	var err error
	s.music, err = music.NewLibrary(filepath.Join(s.cfg.DataDir, "music"))
	if err != nil {
		t.Fatal(err)
	}
	const song = "童谣 #100%20.mp3"
	const pdf = "%PDF-1.4\nWebDAV textbook fixture\n"
	const secret = "webdav-test-secret"
	var mu sync.Mutex
	var pending, published []byte
	var pendingPath, publishedPath string
	failMove := true
	dav := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		username, password, _ := r.BasicAuth()
		if username != "webdav" || password != secret {
			w.WriteHeader(401)
			return
		}
		switch r.Method {
		case "PROPFIND":
			if r.URL.Path != "/dav/共享/教材/" && r.URL.Path != "/dav/共享/媒体/" && r.URL.Path != "/dav/备份/" {
				w.WriteHeader(404)
				return
			}
			w.WriteHeader(207)
			fmt.Fprint(w, `<D:multistatus xmlns:D="DAV:">`)
			entry := func(href, kind string) {
				fmt.Fprint(w, "<D:response><D:href>")
				_ = xml.EscapeText(w, []byte(href))
				fmt.Fprintf(w, "</D:href><D:propstat><D:prop><D:resourcetype>%s</D:resourcetype><D:getcontentlength>42</D:getcontentlength></D:prop><D:status>HTTP/1.1 200 OK</D:status></D:propstat></D:response>", kind)
			}
			entry(r.URL.EscapedPath(), "<D:collection/>")
			if r.Header.Get("Depth") == "1" {
				if r.URL.Path == "/dav/共享/媒体/" {
					entry(r.URL.EscapedPath()+url.PathEscape(song), "")
					entry(r.URL.EscapedPath()+"%2E%2E/secret.mp3", "")
					entry(r.URL.EscapedPath()+"unexpected%2Fsubdir.mp3", "")
					entry("http://outside.invalid"+r.URL.EscapedPath()+"foreign.mp3", "")
				} else {
					entry(r.URL.EscapedPath()+"book.pdf", "")
					entry(r.URL.EscapedPath()+"note.txt", "")
				}
			}
			fmt.Fprint(w, "</D:multistatus>")
		case http.MethodGet, http.MethodHead:
			switch r.URL.Path {
			case "/dav/共享/媒体/" + song:
				w.Header().Set("Set-Cookie", "unsafe-webdav-cookie=1")
				http.ServeContent(w, r, song, time.Time{}, strings.NewReader("ID3 example media"))
			case "/dav/共享/教材/book.pdf":
				fmt.Fprint(w, pdf)
			default:
				w.WriteHeader(404)
			}
		case http.MethodPut:
			mu.Lock()
			defer mu.Unlock()
			if !strings.HasPrefix(r.URL.Path, "/dav/备份/") || !strings.HasSuffix(r.URL.Path, ".zip.upload") || r.Header.Get("If-None-Match") != "*" {
				t.Errorf("unexpected staged upload: %s", r.URL.Path)
			}
			pendingPath = r.URL.Path
			pending, _ = io.ReadAll(r.Body)
			if int64(len(pending)) != r.ContentLength {
				t.Error("backup content length differs from uploaded bytes")
			}
			w.WriteHeader(201)
		case "MOVE":
			mu.Lock()
			defer mu.Unlock()
			destination, err := url.Parse(r.Header.Get("Destination"))
			if err != nil || r.URL.Path != pendingPath || r.Header.Get("Overwrite") != "F" ||
				destination.Host != r.Host || destination.Path != strings.TrimSuffix(pendingPath, ".upload") {
				t.Errorf("unexpected backup publish destination: %v", destination)
			}
			if failMove {
				w.WriteHeader(403)
				return
			}
			published, publishedPath = pending, destination.Path
			pending, pendingPath = nil, ""
			w.WriteHeader(201)
		case http.MethodDelete:
			mu.Lock()
			defer mu.Unlock()
			if r.URL.Path != pendingPath || !strings.HasSuffix(r.URL.Path, ".zip.upload") {
				t.Errorf("unexpected backup cleanup: %s", r.URL.Path)
			}
			pending, pendingPath = nil, ""
			w.WriteHeader(204)
		default:
			t.Errorf("unexpected WebDAV method: %s", r.Method)
			w.WriteHeader(405)
		}
	}))
	defer dav.Close()

	const api = "/api/v1/admin/webdav"
	req := func(method, suffix, body string, status int) *httptest.ResponseRecorder {
		t.Helper()
		w := customRequest(s, method, api+suffix, body, "parent")
		if w.Code != status {
			t.Fatalf("%s %s: %d %s", method, suffix, w.Code, w.Body.String())
		}
		return w
	}
	if w := customRequest(s, "GET", api, "", "device"); w.Code != 401 {
		t.Fatal("device token accessed WebDAV settings")
	}
	adminPassword := s.cfg.AdminPassword
	s.cfg.AdminPassword = ""
	req("GET", "", "", 401)
	s.cfg.AdminPassword = adminPassword
	settings := fmt.Sprintf(`{"enabled":true,"url":%q,"username":"webdav","media_dir":"共享/媒体","textbook_dir":"共享/教材","backup_dir":"备份"`, dav.URL+"/dav")
	req("PUT", "", strings.Replace(settings, `"备份"`, `"共享/媒体/备份"`, 1)+"}", 400)
	req("POST", "/test", settings+`,"password":"wrong"}`, 502)
	req("POST", "/test", settings+fmt.Sprintf(`,"password":%q}`, secret), 200)
	if w := req("PUT", "", settings+fmt.Sprintf(`,"password":%q}`, secret), 200); strings.Contains(w.Body.String(), secret) {
		t.Fatal("settings response includes password")
	}
	info, err := os.Stat(s.webDAVStatePath())
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatalf("incorrect settings file permissions: %v %v", info, err)
	}
	req("POST", "/test", settings+"}", 200) // Leaving the password blank reuses it for the same account.
	req("GET", "/files?kind=media&path=..%2F", "", 400)
	listing := req("GET", "/files?kind=media", "", 200).Body.String()
	if !strings.Contains(listing, song) || strings.Contains(listing, "secret.mp3") ||
		strings.Contains(listing, "subdir.mp3") || strings.Contains(listing, "foreign.mp3") {
		t.Fatalf("incorrect media listing: %s", listing)
	}
	listing = req("GET", "/files?kind=textbooks", "", 200).Body.String()
	if !strings.Contains(listing, "book.pdf") || strings.Contains(listing, "note.txt") {
		t.Fatalf("incorrect textbook listing: %s", listing)
	}
	r := httptest.NewRequest("GET", api+"/media?path="+url.QueryEscape(song), nil)
	r.AddCookie(&http.Cookie{Name: "studyhub_admin", Value: s.adminSessionToken()})
	r.Header.Set("Range", "bytes=0-2")
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, r)
	if w.Code != 206 || w.Body.String() != "ID3" || w.Header().Get("Set-Cookie") != "" || w.Header().Get("Content-Range") == "" {
		t.Fatalf("incorrect proxied media: %d %s %v", w.Code, w.Body.String(), w.Header())
	}
	r.Header.Set("Range", "bytes=0-2,5-7")
	w = httptest.NewRecorder()
	s.Handler().ServeHTTP(w, r)
	if w.Code != 206 || !strings.HasPrefix(w.Header().Get("Content-Type"), "multipart/byteranges;") {
		t.Fatalf("incorrect multi-range media response: %d %v", w.Code, w.Header())
	}
	musicBody := fmt.Sprintf(`{"path":%q,"playlist":"晨读"}`, song)
	req("POST", "/music/import", musicBody, 201)
	req("POST", "/music/import", musicBody, 409)
	pdfBody := `{"path":"book.pdf","title":"一年级语文","school_grade":1,"semester":"first","subject":"chinese","confirmed":true}`
	w = req("POST", "/textbooks/import", pdfBody, 201)
	var book store.Textbook
	if err := json.Unmarshal(w.Body.Bytes(), &book); err != nil || book.Confirmed || book.PageCount != 10 || len(book.SHA256) != 64 {
		t.Fatalf("incorrect textbook import: %v %v", book, err)
	}
	if w := customRequest(s, "GET", book.PDFURL, "", "device"); w.Code != 404 {
		t.Fatal("WebDAV-imported textbook was exposed before confirmation")
	}

	waitForBackup := func() webDAVBackup {
		t.Helper()
		for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
			var state struct {
				Running bool         `json:"backup_running"`
				Backup  webDAVBackup `json:"backup"`
			}
			w := req("GET", "", "", 200)
			if err := json.Unmarshal(w.Body.Bytes(), &state); err != nil {
				t.Fatal(err)
			}
			if !state.Running {
				return state.Backup
			}
		}
		t.Fatal("backup did not complete")
		return webDAVBackup{}
	}
	req("POST", "/backup", "{}", 202)
	if result := waitForBackup(); !strings.Contains(result.Error, "403") || !result.LastSuccess.IsZero() {
		t.Fatalf("failed backup was reported as published: %+v", result)
	}
	mu.Lock()
	cleaned := len(pending) == 0 && len(published) == 0
	failMove = false
	mu.Unlock()
	if !cleaned {
		t.Fatal("failed publish left an archive on WebDAV")
	}
	req("POST", "/backup", "{}", 202)
	result := waitForBackup()
	mu.Lock()
	archive, archivePath := published, publishedPath
	mu.Unlock()
	if result.Error != "" || result.LastSuccess.IsZero() || result.File != filepath.Base(archivePath) {
		t.Fatalf("incorrect successful backup status: %+v", result)
	}
	z, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	if err != nil || len(z.File) != 2 {
		t.Fatalf("invalid backup archive: %v", err)
	}
	for _, entry := range z.File {
		file, err := z.Open(entry.Name)
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(file)
		file.Close()
		if err != nil {
			t.Fatal(err)
		}
		switch {
		case entry.Name == "studyhub.db" && bytes.HasPrefix(data, []byte("SQLite format 3\x00")):
		case strings.HasPrefix(entry.Name, "textbooks/book-") && string(data) == pdf:
		default:
			t.Fatalf("unexpected archive entry: %s", entry.Name)
		}
	}
	req("PUT", "", settings+`,"daily_backup":true}`, 200)
	if err := s.startWebDAVBackup(t.Context(), result.LastSuccess, true); err != nil {
		t.Fatal(err)
	}
	if backup := waitForBackup(); backup.File != result.File {
		t.Fatal("daily scheduler repeated a successful backup")
	}
	if err := s.startWebDAVBackup(t.Context(), result.LastSuccess.Add(24*time.Hour), true); err != nil {
		t.Fatalf("daily scheduler could not start next day's backup: %v", err)
	}
	if backup := waitForBackup(); backup.Error != "" || backup.File == result.File {
		t.Fatalf("next day's backup was not independently published: %+v", backup)
	}
}
