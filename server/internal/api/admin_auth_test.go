package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/xiaoailx04/studyhub/internal/config"
	"github.com/xiaoailx04/studyhub/internal/store"
)

func newAdminAuthTestServer(t *testing.T, legacyPassword string) *Server {
	t.Helper()
	dir := t.TempDir()
	st, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return NewServer(config.Config{DataDir: dir, AdminPassword: legacyPassword, DeviceToken: "test-device"}, st, nil, nil, nil, nil)
}

func (s *Server) adminSessionToken() string {
	credentials, err := s.store.AdminCredentials()
	if err != nil {
		return ""
	}
	return s.newAdminSession(credentials)
}

func callAdminAuth(t *testing.T, s *Server, action string, cookie *http.Cookie, body map[string]string, want int) (*httptest.ResponseRecorder, map[string]any) {
	t.Helper()
	method := http.MethodPost
	if body == nil {
		method = http.MethodGet
	}
	path := "/api/v1/admin/auth/" + action
	if strings.HasPrefix(action, "/") {
		path = action
	}
	payload, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest(method, path, strings.NewReader(string(payload)))
	r.Header.Set("Content-Type", "application/json")
	if cookie != nil {
		r.AddCookie(cookie)
	}
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, r)
	if w.Code != want {
		t.Fatalf("%s returned %d, want %d: %s", path, w.Code, want, w.Body)
	}
	var data map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &data); err != nil {
		t.Fatal(err)
	}
	return w, data
}

func TestAdminSetupChangeAndOfflineReset(t *testing.T) {
	s := newAdminAuthTestServer(t, "")
	const first = "first secure 密码 for setup"
	const second = "second secure 密码 for edit"
	const third = "third secure 密码 for reset"
	_, status := callAdminAuth(t, s, "status", nil, nil, 200)
	if status["setup_required"] != true || status["authenticated"] != false {
		t.Fatalf("fresh status: %v", status)
	}
	callAdminAuth(t, s, "/api/v1/admin/settings", nil, nil, 401)
	callAdminAuth(t, s, "login", nil, map[string]string{"password": first}, 409)
	path, err := s.PrepareAdminSetup()
	if err != nil || path == "" {
		t.Fatalf("prepare setup: %q, %v", path, err)
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatalf("invalid setup permissions: %v, %v", info, err)
	}
	file, _ := os.ReadFile(path)
	if again, err := s.PrepareAdminSetup(); err != nil || again != path {
		t.Fatalf("setup code unavailable on restart: %q, %v", again, err)
	}
	callAdminAuth(t, s, "setup", nil, map[string]string{"code": "wrong", "password": first}, 401)
	callAdminAuth(t, s, "setup", nil, map[string]string{"code": string(file), "password": "short"}, 400)
	w, data := callAdminAuth(t, s, "setup", nil, map[string]string{"code": string(file), "password": first}, 200)
	cookie := w.Result().Cookies()[0]
	firstCode := data["recovery_code"].(string)
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("setup file remains: %v", err)
	}
	callAdminAuth(t, s, "setup", nil, map[string]string{"code": string(file), "password": second}, 409)
	callAdminAuth(t, s, "/api/v1/admin/settings", cookie, nil, 200)
	callAdminAuth(t, s, "password", cookie, map[string]string{"current_password": "wrong", "password": second}, 403)
	w, changed := callAdminAuth(t, s, "password", cookie, map[string]string{"current_password": first, "password": second}, 200)
	newCookie := w.Result().Cookies()[0]
	callAdminAuth(t, s, "/api/v1/admin/settings", cookie, nil, 401)
	callAdminAuth(t, s, "/api/v1/admin/settings", newCookie, nil, 200)
	callAdminAuth(t, s, "login", nil, map[string]string{"password": first}, 401)
	callAdminAuth(t, s, "reset", nil, map[string]string{"code": firstCode, "password": third}, 401)
	rotated := changed["recovery_code"].(string)
	callAdminAuth(t, s, "reset", nil, map[string]string{"code": rotated, "password": third}, 200)
	callAdminAuth(t, s, "reset", nil, map[string]string{"code": rotated, "password": first}, 401)
	callAdminAuth(t, s, "/api/v1/admin/settings", newCookie, nil, 401)
	// A new process and an old environment value still use the database credentials.
	restarted := NewServer(config.Config{DataDir: s.cfg.DataDir, AdminPassword: first}, s.store, nil, nil, nil, nil)
	callAdminAuth(t, restarted, "login", nil, map[string]string{"password": first}, 401)
	callAdminAuth(t, restarted, "login", nil, map[string]string{"password": third}, 200)
	credentials, err := s.store.AdminCredentials()
	if err != nil || strings.Contains(credentials.PasswordHash, third) || credentials.RecoveryHash == rotated {
		t.Fatal("expected only password and recovery hashes")
	}
}

func TestAdminEmailResetForExistingDeployment(t *testing.T) {
	s := newAdminAuthTestServer(t, "existing-deployment-password")
	sent := make(chan string, 2)
	s.adminMail = &adminRecoveryMailer{recipient: "parent@example.test", send: func(_ context.Context, code string) error {
		sent <- code
		return nil
	}}
	w, _ := callAdminAuth(t, s, "login", nil, map[string]string{"password": s.cfg.AdminPassword}, 200)
	oldCookie := w.Result().Cookies()[0]
	callAdminAuth(t, s, "email-code", nil, map[string]string{"email": "other@example.test"}, 202)
	if len(sent) != 0 {
		t.Fatal("mailed an unmatched address")
	}
	callAdminAuth(t, s, "email-code", nil, map[string]string{"email": s.adminMail.recipient}, 202)
	callAdminAuth(t, s, "email-code", nil, map[string]string{"email": s.adminMail.recipient}, 202)
	var code string
	select {
	case code = <-sent:
	case <-time.After(2 * time.Second):
		t.Fatal("expected an email for the configured recipient")
	}
	const password = "new password via email reset"
	expired := adminTimedCode(s.adminSigningKey(store.AdminCredentials{}), s.adminMail.purpose(), adminRandomCode(), time.Now().Add(-time.Second))
	callAdminAuth(t, s, "reset", nil, map[string]string{"code": expired, "password": password}, 401)
	w, _ = callAdminAuth(t, s, "reset", nil, map[string]string{"code": code, "password": password}, 200)
	if cookies := w.Result().Cookies(); len(cookies) != 1 || cookies[0].MaxAge >= 0 {
		t.Fatal("recovery should require a fresh login")
	}
	callAdminAuth(t, s, "reset", nil, map[string]string{"code": code, "password": password}, 401)
	callAdminAuth(t, s, "/api/v1/admin/settings", oldCookie, nil, 401)
	callAdminAuth(t, s, "login", nil, map[string]string{"password": password}, 200)
	if len(sent) != 0 {
		t.Fatal("a repeated request bypassed the email cooldown")
	}
}
