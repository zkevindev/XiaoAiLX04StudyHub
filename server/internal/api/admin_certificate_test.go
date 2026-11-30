package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestCertificateStatusShowsUntrustedPeerExpiry(t *testing.T) {
	peer := httptest.NewTLSServer(http.NotFoundHandler())
	defer peer.Close()
	origin, err := url.Parse(peer.URL)
	if err != nil {
		t.Fatal(err)
	}
	status := probePublicCertificate(context.Background(), origin)
	if status.Trusted || status.ExpiresAt == nil || !status.ExpiresAt.Equal(peer.Certificate().NotAfter) {
		t.Fatalf("unexpected public certificate status: %+v", status)
	}
}

func TestCertificateRenewRequiresPublicHTTPSAndCurrentPassword(t *testing.T) {
	const password = "local certificate test password"
	const origin = "https://studyhub.example.test"
	const route = "/api/v1/admin/certificate"
	s := newAdminAuthTestServer(t, password)
	s.cfg.ReleaseOrigin = origin
	callAdminAuth(t, s, route, nil, nil, http.StatusUnauthorized)
	login, _ := callAdminAuth(t, s, "login", nil, map[string]string{"password": password}, http.StatusOK)
	cookie := login.Result().Cookies()[0]
	for _, tc := range []struct {
		name, requestOrigin, body string
		want                      int
	}{
		{"plain HTTP", "http://studyhub.example.test", `{"current_password":"` + password + `"}`, http.StatusForbidden},
		{"wrong password", origin, `{"current_password":"invalid"}`, http.StatusForbidden},
		{"authorized without agent", origin, `{"current_password":"` + password + `"}`, http.StatusServiceUnavailable},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodPost, tc.requestOrigin+route+"/renew", strings.NewReader(tc.body))
			r.Header.Set("Content-Type", "application/json")
			r.AddCookie(cookie)
			w := httptest.NewRecorder()
			s.Handler().ServeHTTP(w, r)
			if w.Code != tc.want {
				t.Fatalf("status %d, want %d: %s", w.Code, tc.want, w.Body)
			}
		})
	}
}
