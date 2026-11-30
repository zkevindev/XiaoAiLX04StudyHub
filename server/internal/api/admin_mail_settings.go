package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"net/textproto"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/xiaoailx04/studyhub/internal/config"
	"github.com/xiaoailx04/studyhub/internal/store"
)

type adminMailConfigRecord struct {
	Enabled   bool   `json:"enabled"`
	Recipient string `json:"recipient"`
	Address   string `json:"smtp_addr"`
	From      string `json:"smtp_from"`
	Username  string `json:"smtp_username"`
	Password  string `json:"smtp_password"`
	TLSMode   string `json:"tls_mode"`
}

func (c adminMailConfigRecord) mailer() (*adminRecoveryMailer, error) {
	if !c.Enabled {
		return nil, nil
	}
	if c.Recipient == "" || c.From == "" || c.Address == "" {
		return nil, errors.New("请填写找回邮箱、发件邮箱和 SMTP 主机端口")
	}
	return newAdminRecoveryMailer(config.AdminMailConfig{
		Recipient: c.Recipient, Address: c.Address, From: c.From, Username: c.Username, Password: c.Password, TLSMode: c.TLSMode,
	})
}

func (s *Server) adminMailConfigPath() string { return filepath.Join(s.cfg.DataDir, "admin-mail.json") }

func (s *Server) initializeAdminMail() {
	var record adminMailConfigRecord
	data, err := os.ReadFile(s.adminMailConfigPath())
	switch {
	case errors.Is(err, os.ErrNotExist):
		legacy := s.cfg.AdminMail
		record = adminMailConfigRecord{
			Enabled:   legacy.Recipient != "" || legacy.Address != "" || legacy.From != "" || legacy.Username != "" || legacy.Password != "",
			Recipient: legacy.Recipient, Address: legacy.Address, From: legacy.From, Username: legacy.Username, Password: legacy.Password, TLSMode: legacy.TLSMode,
		}
	case err == nil:
		err = json.Unmarshal(data, &record)
		if err != nil {
			log.Print("Admin recovery email disabled: stored settings cannot be decoded")
			return
		}
	default:
		log.Printf("Admin recovery email disabled: could not read stored settings: %T", err)
		return
	}
	if record.TLSMode == "" {
		record.TLSMode = "implicit"
	}
	s.adminMailConfig = record
	s.adminMail, err = record.mailer()
	if err != nil {
		log.Printf("Admin recovery email disabled: %v", err)
	}
}

func (s *Server) currentAdminMailer() *adminRecoveryMailer {
	s.adminMailMu.RLock()
	defer s.adminMailMu.RUnlock()
	return s.adminMail
}

func (s *Server) allowAdminMailConfiguration(w http.ResponseWriter, r *http.Request) bool {
	w.Header().Set("Cache-Control", "no-store")
	scheme := "https"
	if !s.verifiedAdminHTTPS(r) {
		scheme = "http"
		authority, err := url.Parse("http://" + r.Host)
		host, _, remoteErr := net.SplitHostPort(r.RemoteAddr)
		remote, ipErr := netip.ParseAddr(host)
		if err != nil || remoteErr != nil || ipErr != nil || !remote.IsLoopback() ||
			(authority.Hostname() != "localhost" && authority.Hostname() != "127.0.0.1" && authority.Hostname() != "::1") {
			writeError(w, http.StatusForbidden, "请通过 HTTPS 打开家长后台配置邮件")
			return false
		}
	}
	if origin := r.Header.Get("Origin"); origin != "" && !strings.EqualFold(origin, scheme+"://"+r.Host) {
		writeError(w, http.StatusForbidden, "请在家长后台页面内操作")
		return false
	}
	return true
}

func writeAdminMailConfiguration(w http.ResponseWriter, record adminMailConfigRecord, configured bool) {
	writeJSON(w, http.StatusOK, map[string]any{
		"enabled": record.Enabled, "configured": configured, "recipient": record.Recipient,
		"smtp_addr": record.Address, "smtp_from": record.From, "smtp_username": record.Username,
		"tls_mode": record.TLSMode, "password_set": record.Password != "",
	})
}

func (s *Server) handleGetAdminMail(w http.ResponseWriter, r *http.Request) {
	if !s.allowAdminMailConfiguration(w, r) {
		return
	}
	s.adminMailMu.RLock()
	defer s.adminMailMu.RUnlock()
	writeAdminMailConfiguration(w, s.adminMailConfig, s.adminMail != nil)
}

func (s *Server) handlePutAdminMail(w http.ResponseWriter, r *http.Request) {
	if !s.allowAdminMailConfiguration(w, r) {
		return
	}
	mediaType, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if mediaType != "application/json" {
		writeError(w, http.StatusUnsupportedMediaType, "请使用 JSON 请求")
		return
	}
	var request struct {
		adminMailConfigRecord
		CurrentPassword string `json:"current_password"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10))
	if err := decoder.Decode(&request); err != nil || decoder.Decode(new(any)) != io.EOF {
		writeError(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	select {
	case s.adminAuthJobs <- struct{}{}:
		defer func() { <-s.adminAuthJobs }()
	default:
		writeError(w, http.StatusTooManyRequests, "请求较多，请稍后再试")
		return
	}
	credentials, err := s.store.AdminCredentials()
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "暂时无法读取家长账号")
		return
	}
	if !s.verifyAdminSecurityAction(w, r, credentials, request.CurrentPassword) {
		return
	}
	next := request.adminMailConfigRecord
	for _, field := range []*string{&next.Recipient, &next.Address, &next.From, &next.Username, &next.TLSMode} {
		*field = strings.TrimSpace(*field)
	}
	if !validAdminMailFields(next) {
		writeError(w, http.StatusBadRequest, "邮件配置包含无效字符、过长字段或不支持的加密方式")
		return
	}
	s.adminMailMu.Lock()
	defer s.adminMailMu.Unlock()
	previous := s.adminMailConfig
	if next.Password == "" && next.Username != "" && previous.Username == next.Username &&
		strings.EqualFold(previous.Address, next.Address) && previous.TLSMode == next.TLSMode {
		next.Password = previous.Password
	}
	mailer, err := next.mailer()
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.saveAdminMail(next); err != nil {
		log.Printf("save admin mail config: %T", err)
		writeError(w, http.StatusInternalServerError, "无法保存邮件配置")
		return
	}
	s.adminMailConfig, s.adminMail = next, mailer
	writeAdminMailConfiguration(w, next, mailer != nil)
}

func validAdminMailFields(c adminMailConfigRecord) bool {
	for _, value := range []string{c.Recipient, c.Address, c.From, c.Username} {
		if len(value) > 320 || strings.ContainsAny(value, "\r\n\x00") {
			return false
		}
	}
	return len(c.Password) <= 1024 && !strings.ContainsAny(c.Password, "\r\n\x00") &&
		(c.TLSMode == "implicit" || c.TLSMode == "starttls") && (c.Username != "" || c.Password == "")
}

func (s *Server) saveAdminMail(record adminMailConfigRecord) error {
	f, err := os.CreateTemp(s.cfg.DataDir, ".admin-mail-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	err = json.NewEncoder(f).Encode(record)
	if err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), s.adminMailConfigPath())
}

func (s *Server) handleTestAdminMail(w http.ResponseWriter, r *http.Request) {
	if !s.allowAdminMailConfiguration(w, r) {
		return
	}
	s.adminAuthRequest(w, r, func(credentials store.AdminCredentials, body adminAuthRequest) {
		if !s.verifyAdminSecurityAction(w, r, credentials, body.CurrentPassword) {
			return
		}
		mailer := s.currentAdminMailer()
		if mailer == nil {
			writeError(w, http.StatusConflict, "请先启用并保存邮件配置")
			return
		}
		if err := mailer.sendTest(r.Context()); err != nil {
			var smtpErr *textproto.Error
			if errors.As(err, &smtpErr) {
				writeError(w, http.StatusBadGateway, fmt.Sprintf("邮件服务器拒绝请求（SMTP %d），请检查发件邮箱和授权码", smtpErr.Code))
				return
			}
			writeError(w, http.StatusBadGateway, "无法通过 SMTP 发送，请检查服务地址、加密方式和网络连接")
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"accepted": true})
	})
}
