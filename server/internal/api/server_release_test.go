package api

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/xiaoailx04/studyhub/internal/config"
)

func TestServerReleaseOriginRequiresTrustedProxy(t *testing.T) {
	s := &Server{cfg: config.Config{ReleaseOrigin: "https://192.0.2.30"}, releaseProxyKey: "release-proxy-test-secret"}
	r := httptest.NewRequest(http.MethodPost, "http://192.0.2.30/api/v1/admin/server-update/upload", nil)
	r.Header.Set("Origin", "https://192.0.2.30")
	r.Header.Set("X-Forwarded-Proto", "https")
	if s.releaseOriginAllowed(r) {
		t.Fatal("spoofed forwarded protocol authorized a release")
	}
	r.Header.Set("X-StudyHub-Release-Proxy", s.releaseProxyKey)
	if !s.releaseOriginAllowed(r) {
		t.Fatal("configured proxy and origin should be accepted")
	}
	r.Header.Set("Origin", "https://other.example.test")
	if s.releaseOriginAllowed(r) {
		t.Fatal("different origin authorized a release")
	}
	s.cfg.ReleaseOrigin = "http://192.0.2.30"
	r.Header.Del("Origin")
	if s.releaseOriginAllowed(r) {
		t.Fatal("public cleartext authorized a release")
	}
}
