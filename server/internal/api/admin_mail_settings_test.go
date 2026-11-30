package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/xiaoailx04/studyhub/internal/config"
)

func TestAdminMailSettingsPersistAndKeepCredentialsScoped(t *testing.T) {
	const password = "test existing parent password"
	const secret = "smtp-specific secret"
	s := newAdminAuthTestServer(t, password)
	w, _ := callAdminAuth(t, s, "login", nil, map[string]string{"password": password}, 200)
	cookie := w.Result().Cookies()[0]
	const path = "/api/v1/admin/auth/mail"
	request := func(server *Server, method, origin, suffix string, body any, auth *http.Cookie, status int) map[string]any {
		t.Helper()
		data, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		r := httptest.NewRequest(method, origin+path+suffix, strings.NewReader(string(data)))
		r.Header.Set("Content-Type", "application/json")
		if auth != nil {
			r.AddCookie(auth)
		}
		w := httptest.NewRecorder()
		server.Handler().ServeHTTP(w, r)
		if w.Code != status || strings.Contains(w.Body.String(), secret) {
			t.Fatalf("%s %s -> %d (want %d): %s", method, suffix, w.Code, status, w.Body)
		}
		if w.Header().Get("Cache-Control") != "no-store" && auth != nil {
			t.Fatal("mail responses must not be cached")
		}
		var payload map[string]any
		if err := json.Unmarshal(w.Body.Bytes(), &payload); err != nil {
			t.Fatal(err)
		}
		return payload
	}
	const secureOrigin = "https://studyhub.example.test"
	request(s, "GET", secureOrigin, "", nil, nil, 401)
	request(s, "GET", "http://studyhub.example.test", "", nil, cookie, 403)
	initial := request(s, "GET", secureOrigin, "", nil, cookie, 200)
	if initial["configured"] != false || initial["password_set"] != false {
		t.Fatal(initial)
	}
	body := map[string]any{
		"enabled": true, "recipient": "parent@example.test", "smtp_addr": "smtp.example.test:465",
		"smtp_from": "studyhub@example.test", "smtp_username": "studyhub@example.test",
		"smtp_password": secret, "tls_mode": "implicit", "current_password": "wrong",
	}
	request(s, "PUT", secureOrigin, "", body, cookie, 403)
	if _, err := os.Stat(s.adminMailConfigPath()); !os.IsNotExist(err) {
		t.Fatal("bad password saved configuration")
	}
	body["current_password"] = password
	data := request(s, "PUT", secureOrigin, "", body, cookie, 200)
	if data["configured"] != true || data["password_set"] != true || data["smtp_password"] != nil {
		t.Fatal(data)
	}
	if info, err := os.Stat(s.adminMailConfigPath()); err != nil || info.Mode().Perm() != 0600 {
		t.Fatalf("mail settings permissions: %v, %v", info, err)
	}
	body["smtp_password"] = ""
	body["recipient"] = "other-parent@example.test"
	request(s, "PUT", secureOrigin, "", body, cookie, 200)
	body["smtp_addr"] = "other.example.test:465"
	request(s, "PUT", secureOrigin, "", body, cookie, 400)
	_, authStatus := callAdminAuth(t, s, "status", nil, nil, 200)
	if authStatus["email_recovery_available"] != true {
		t.Fatal(authStatus)
	}
	restored := NewServer(config.Config{DataDir: s.cfg.DataDir, AdminPassword: password}, s.store, nil, nil, nil, nil)
	data = request(restored, "GET", secureOrigin, "", nil, cookie, 200)
	if data["recipient"] != "other-parent@example.test" || data["smtp_addr"] != "smtp.example.test:465" || data["password_set"] != true {
		t.Fatal(data)
	}

	called := false
	restored.adminMail.sendTest = func(context.Context) error { called = true; return nil }
	request(restored, "POST", secureOrigin, "/test", map[string]string{"current_password": "wrong"}, cookie, 403)
	if called {
		t.Fatal("test message triggered without current password")
	}
	request(restored, "POST", secureOrigin, "/test", map[string]string{"current_password": password}, cookie, 200)
	if !called {
		t.Fatal("test message not sent")
	}
	body["enabled"] = false
	body["smtp_addr"] = "smtp.example.test:465"
	request(restored, "PUT", secureOrigin, "", body, cookie, 200)
	request(restored, "POST", secureOrigin, "/test", map[string]string{"current_password": password}, cookie, 409)
	_, authStatus = callAdminAuth(t, restored, "status", nil, nil, 200)
	if authStatus["email_recovery_available"] != false {
		t.Fatal(authStatus)
	}
}
