package api

import (
	"crypto/hmac"
	"errors"
	"io"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"

	"github.com/xiaoailx04/studyhub/internal/release"
	"github.com/xiaoailx04/studyhub/internal/store"
)

func (s *Server) registerServerReleaseRoutes() {
	const route = "/api/v1/admin/server-update"
	s.mux.HandleFunc("GET "+route, s.requireAdmin(s.handleServerReleaseState))
	s.mux.HandleFunc("POST "+route+"/upload", s.requireAdmin(s.handleServerReleaseUpload))
	s.mux.HandleFunc("POST "+route+"/rollback", s.requireAdmin(s.handleServerReleaseRollback))
}

func (s *Server) releaseOriginAllowed(r *http.Request) bool {
	origin, err := url.Parse(strings.TrimSpace(s.cfg.ReleaseOrigin))
	if err != nil || origin.Host == "" || origin.User != nil || origin.Path != "" || origin.RawQuery != "" || origin.Fragment != "" || !strings.EqualFold(r.Host, origin.Host) {
		return false
	}
	if requestOrigin := r.Header.Get("Origin"); requestOrigin != "" && !strings.EqualFold(requestOrigin, origin.String()) {
		return false
	}
	switch origin.Scheme {
	case "https":
		return s.verifiedAdminHTTPS(r)
	case "http":
		if origin.Hostname() == "localhost" {
			return true
		}
		address, err := netip.ParseAddr(origin.Hostname())
		return err == nil && (address.IsPrivate() || address.IsLoopback())
	default:
		return false
	}
}

func (s *Server) verifiedAdminHTTPS(r *http.Request) bool {
	return r.TLS != nil || (s.releaseProxyKey != "" &&
		strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https") &&
		hmac.Equal([]byte(r.Header.Get("X-StudyHub-Release-Proxy")), []byte(s.releaseProxyKey)))
}

func (s *Server) handleServerReleaseState(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	state := release.State{Active: release.ImageVersion, Result: "idle"}
	if s.serverReleases != nil {
		var err error
		state, err = s.serverReleases.State()
		if err != nil {
			writeError(w, 503, "暂时无法读取发布状态")
			return
		}
	}
	writeJSON(w, 200, struct {
		release.State
		Enabled   bool `json:"enabled"`
		CanUpload bool `json:"can_upload"`
	}{state, s.serverReleases != nil, s.serverReleases != nil && s.releaseOriginAllowed(r)})
}

func (s *Server) canChangeServerRelease(w http.ResponseWriter, r *http.Request) bool {
	w.Header().Set("Cache-Control", "no-store")
	if s.serverReleases == nil {
		writeError(w, 503, "服务端更新未启用")
		return false
	}
	if !s.releaseOriginAllowed(r) {
		writeError(w, 403, "请通过配置的 HTTPS 或局域网入口上传和回滚")
		return false
	}
	return true
}

func (s *Server) handleServerReleaseUpload(w http.ResponseWriter, r *http.Request) {
	if !s.canChangeServerRelease(w, r) {
		return
	}
	controller := http.NewResponseController(w)
	_ = controller.SetReadDeadline(time.Now().Add(3 * time.Minute))
	_ = controller.SetWriteDeadline(time.Now().Add(3 * time.Minute))
	r.Body = http.MaxBytesReader(w, r.Body, release.MaxArchive+(1<<20))
	if err := r.ParseMultipartForm(256 << 10); err != nil {
		writeError(w, 400, "请选择 64 MiB 以内的发布包及签名文件")
		return
	}
	defer r.MultipartForm.RemoveAll()
	credentials, err := s.store.AdminCredentials()
	if err != nil {
		writeError(w, 503, "暂时无法读取家长账号")
		return
	}
	if !s.verifyAdminSecurityAction(w, r, credentials, r.FormValue("current_password")) {
		return
	}
	if len(r.MultipartForm.File["package"]) != 1 || len(r.MultipartForm.File["signature"]) != 1 {
		writeError(w, 400, "请选择一份发布包和对应的签名文件")
		return
	}
	bundle, _, err := r.FormFile("package")
	if err != nil {
		writeError(w, 400, "无法读取发布包")
		return
	}
	defer bundle.Close()
	signatureFile, _, err := r.FormFile("signature")
	if err != nil {
		writeError(w, 400, "无法读取签名文件")
		return
	}
	defer signatureFile.Close()
	signature, err := io.ReadAll(io.LimitReader(signatureFile, 65))
	if err != nil {
		writeError(w, 400, "无法读取签名文件")
		return
	}
	version, err := s.serverReleases.Upload(bundle, signature)
	writeServerReleaseJob(w, version, err)
}

func (s *Server) handleServerReleaseRollback(w http.ResponseWriter, r *http.Request) {
	if !s.canChangeServerRelease(w, r) {
		return
	}
	s.adminAuthRequest(w, r, func(credentials store.AdminCredentials, body adminAuthRequest) {
		if !s.verifyAdminSecurityAction(w, r, credentials, body.CurrentPassword) {
			return
		}
		version, err := s.serverReleases.Rollback()
		writeServerReleaseJob(w, version, err)
	})
}

func writeServerReleaseJob(w http.ResponseWriter, version string, err error) {
	if err == nil {
		writeJSON(w, 202, map[string]string{"version": version})
		return
	}
	if errors.Is(err, release.ErrBusy) || errors.Is(err, release.ErrNoPrevious) || errors.Is(err, release.ErrAlreadyActive) {
		writeError(w, 409, err.Error())
		return
	}
	writeError(w, 400, err.Error())
}
