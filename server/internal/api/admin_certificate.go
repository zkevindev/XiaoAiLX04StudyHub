package api

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/xiaoailx04/studyhub/internal/store"
)

const certificateAgentPath = "/_studyhub/certificate-agent"

type certificateRenewalStatus struct {
	Available bool   `json:"available"`
	Active    bool   `json:"active"`
	NextCheck string `json:"next_check"`
	LastCheck string `json:"last_check"`
	Result    string `json:"result"`
}

type publicCertificateStatus struct {
	Origin    string                   `json:"origin"`
	CheckedAt time.Time                `json:"checked_at"`
	Trusted   bool                     `json:"trusted"`
	CanRenew  bool                     `json:"can_renew"`
	Issuer    string                   `json:"issuer,omitempty"`
	Names     []string                 `json:"names,omitempty"`
	NotBefore *time.Time               `json:"not_before,omitempty"`
	ExpiresAt *time.Time               `json:"expires_at,omitempty"`
	Message   string                   `json:"message,omitempty"`
	Renewal   certificateRenewalStatus `json:"renewal"`
}

func (s *Server) publicCertificateOrigin() *url.URL {
	origin, err := url.Parse(strings.TrimSpace(s.cfg.ReleaseOrigin))
	if err != nil || origin.Scheme != "https" || origin.Hostname() == "" || origin.User != nil ||
		origin.Path != "" || origin.RawQuery != "" || origin.Fragment != "" {
		return nil
	}
	return origin
}

func probePublicCertificate(ctx context.Context, origin *url.URL) publicCertificateStatus {
	status := publicCertificateStatus{Origin: "https://" + origin.Host, CheckedAt: time.Now()}
	port := origin.Port()
	if port == "" {
		port = "443"
	}
	dialer := &tls.Dialer{Config: &tls.Config{ServerName: origin.Hostname(), MinVersion: tls.VersionTLS12}}
	conn, err := dialer.DialContext(ctx, "tcp", net.JoinHostPort(origin.Hostname(), port))
	var certificates []*x509.Certificate
	if err == nil {
		certificates = conn.(*tls.Conn).ConnectionState().PeerCertificates
		_ = conn.Close()
		status.Trusted = true
	} else {
		var invalid *tls.CertificateVerificationError
		if !errors.As(err, &invalid) {
			status.Message = "暂时无法连接公网 HTTPS 入口"
			return status
		}
		certificates = invalid.UnverifiedCertificates
		status.Message = "公网证书验证失败"
	}
	if len(certificates) == 0 {
		return status
	}
	cert := certificates[0]
	status.Issuer = strings.Join(cert.Issuer.Organization, ", ")
	if status.Issuer == "" {
		status.Issuer = cert.Issuer.CommonName
	}
	status.Names = append(status.Names, cert.DNSNames...)
	for _, ip := range cert.IPAddresses {
		status.Names = append(status.Names, ip.String())
	}
	status.NotBefore, status.ExpiresAt = &cert.NotBefore, &cert.NotAfter
	if !status.CheckedAt.Before(cert.NotAfter) {
		status.Message = "公网证书已过期"
	}
	return status
}

func (s *Server) certificateAgentKey() string {
	raw, err := os.ReadFile(filepath.Join(s.cfg.DataDir, "certificate-renew.key"))
	if err != nil {
		return ""
	}
	key := strings.TrimSpace(string(raw))
	decoded, err := hex.DecodeString(key)
	if err != nil || len(decoded) != 32 {
		return ""
	}
	return key
}

func callCertificateAgent(ctx context.Context, origin *url.URL, key, method string) (int, certificateRenewalStatus, error) {
	var status certificateRenewalStatus
	req, err := http.NewRequestWithContext(ctx, method, "https://"+origin.Host+certificateAgentPath, nil)
	if err != nil {
		return 0, status, err
	}
	req.Header.Set("Authorization", "Bearer "+key)
	client := &http.Client{Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	resp, err := client.Do(req)
	if err != nil {
		return 0, status, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusOK {
		err = json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&status)
	}
	return resp.StatusCode, status, err
}

func (s *Server) handleAdminCertificate(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	origin := s.publicCertificateOrigin()
	if origin == nil {
		writeJSON(w, 200, publicCertificateStatus{CheckedAt: time.Now(), Message: "请先配置公网 HTTPS 入口"})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	status := probePublicCertificate(ctx, origin)
	if key := s.certificateAgentKey(); key != "" && status.Trusted {
		if code, renewal, err := callCertificateAgent(ctx, origin, key, http.MethodGet); err == nil && code == http.StatusOK {
			status.Renewal = renewal
			status.CanRenew = renewal.Available && s.releaseOriginAllowed(r)
		}
	}
	writeJSON(w, 200, status)
}

func (s *Server) handleAdminCertificateRenew(w http.ResponseWriter, r *http.Request) {
	origin := s.publicCertificateOrigin()
	if origin == nil || !s.releaseOriginAllowed(r) {
		writeError(w, http.StatusForbidden, "请通过公网 HTTPS 后台操作证书")
		return
	}
	s.adminAuthRequest(w, r, func(credentials store.AdminCredentials, body adminAuthRequest) {
		if !s.verifyAdminSecurityAction(w, r, credentials, body.CurrentPassword) {
			return
		}
		key := s.certificateAgentKey()
		if key == "" {
			writeError(w, http.StatusServiceUnavailable, "证书续期服务尚未连接")
			return
		}
		code, _, err := callCertificateAgent(r.Context(), origin, key, http.MethodPost)
		switch {
		case err == nil && code == http.StatusAccepted:
			writeJSON(w, http.StatusAccepted, map[string]bool{"accepted": true})
		case code == http.StatusConflict:
			writeError(w, code, "证书续期检查正在运行")
		case code == http.StatusTooManyRequests:
			writeError(w, code, "刚提交过续期检查，请稍后查看结果")
		default:
			writeError(w, http.StatusBadGateway, "暂时无法连接证书续期服务")
		}
	})
}
