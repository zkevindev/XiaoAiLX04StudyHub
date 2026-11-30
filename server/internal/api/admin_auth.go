package api

import (
	"crypto/hmac"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/xiaoailx04/studyhub/internal/store"
)

const (
	adminCookieName        = "studyhub_admin"
	adminSessionLife       = 30 * 24 * time.Hour
	adminEmailCodeLife     = 15 * time.Minute
	adminPasswordRounds    = 600_000
	adminMinPasswordLength = 15
	adminMaxPasswordBytes  = 1024
)

func (s *Server) registerAdminAuthRoutes() {
	const root = "/api/v1/admin/auth/"
	s.mux.HandleFunc("GET "+root+"status", s.handleAdminAuthStatus)
	s.mux.HandleFunc("POST "+root+"login", s.handleAdminLogin)
	s.mux.HandleFunc("POST "+root+"logout", s.handleAdminLogout)
	s.mux.HandleFunc("POST "+root+"setup", s.handleAdminSetup)
	s.mux.HandleFunc("POST "+root+"password", s.handleAdminPasswordChange)
	s.mux.HandleFunc("POST "+root+"recovery-code", s.handleAdminRecoveryCode)
	s.mux.HandleFunc("POST "+root+"email-code", s.handleAdminEmailCode)
	s.mux.HandleFunc("POST "+root+"reset", s.handleAdminReset)
	s.mux.HandleFunc("GET "+root+"mail", s.requireAdmin(s.handleGetAdminMail))
	s.mux.HandleFunc("PUT "+root+"mail", s.requireAdmin(s.handlePutAdminMail))
	s.mux.HandleFunc("POST "+root+"mail/test", s.requireAdmin(s.handleTestAdminMail))
}

func (s *Server) adminSetupPath() string { return filepath.Join(s.cfg.DataDir, "admin-setup-code") }

// PrepareAdminSetup creates the bootstrap code before the HTTP listener starts.
// It returns a path safe to log, and never logs or returns the code itself.
func (s *Server) PrepareAdminSetup() (string, error) {
	credentials, err := s.store.AdminCredentials()
	if err != nil || s.hasAdminPassword(credentials) {
		return "", err
	}
	path := s.adminSetupPath()
	if _, err := os.Stat(path); err == nil {
		return path, nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	tmp, err := os.CreateTemp(s.cfg.DataDir, ".admin-setup-*")
	if err != nil {
		return "", err
	}
	defer os.Remove(tmp.Name())
	_, err = fmt.Fprintln(tmp, adminRandomCode())
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		// Publish a complete file without replacing a code created by another process.
		err = os.Link(tmp.Name(), path)
		if errors.Is(err, os.ErrExist) {
			err = nil
		}
	}
	return path, err
}

func (s *Server) hasAdminPassword(credentials store.AdminCredentials) bool {
	return credentials.PasswordHash != "" || s.cfg.AdminPassword != ""
}

func (s *Server) adminPasswordConfigured() bool {
	credentials, err := s.store.AdminCredentials()
	return err == nil && s.hasAdminPassword(credentials)
}

func adminRandomCode() string { return base64.RawURLEncoding.EncodeToString(adminRandomBytes(24)) }

func adminRandomBytes(size int) []byte {
	data := make([]byte, size)
	rand.Read(data)
	return data
}

func adminCodeHash(code string) string {
	sum := sha256.Sum256([]byte(code))
	return hex.EncodeToString(sum[:])
}

func adminHashPassword(password string) string {
	salt := adminRandomBytes(16)
	digest, err := pbkdf2.Key(sha256.New, password, salt, adminPasswordRounds, 32)
	if err != nil {
		// Fixed, valid PBKDF2 parameters.
		panic(err)
	}
	return fmt.Sprintf("pbkdf2-sha256$%d$%x$%x", adminPasswordRounds, salt, digest)
}

func (s *Server) verifyAdminPassword(credentials store.AdminCredentials, password string) bool {
	if password == "" || len(password) > adminMaxPasswordBytes {
		return false
	}
	if credentials.PasswordHash == "" {
		return s.cfg.AdminPassword != "" && hmac.Equal([]byte(adminCodeHash(password)), []byte(adminCodeHash(s.cfg.AdminPassword)))
	}
	parts := strings.Split(credentials.PasswordHash, "$")
	if len(parts) != 4 || parts[0] != "pbkdf2-sha256" {
		return false
	}
	rounds, err := strconv.Atoi(parts[1])
	salt, saltErr := hex.DecodeString(parts[2])
	stored, storedErr := hex.DecodeString(parts[3])
	if err != nil || saltErr != nil || storedErr != nil || len(salt) != 16 || len(stored) != 32 || rounds < 600_000 || rounds > 2_000_000 {
		return false
	}
	digest, err := pbkdf2.Key(sha256.New, password, salt, rounds, 32)
	return err == nil && hmac.Equal(digest, stored)
}

func adminMAC(key, text string) string {
	mac := hmac.New(sha256.New, []byte(key))
	mac.Write([]byte(text))
	return hex.EncodeToString(mac.Sum(nil))
}

func (s *Server) adminSigningKey(credentials store.AdminCredentials) string {
	if credentials.PasswordHash != "" {
		return credentials.SessionKey
	}
	if s.cfg.AdminPassword != "" {
		return adminMAC(s.cfg.AdminPassword, "lx04-studyhub-admin-key-v2")
	}
	return ""
}

func adminTimedCode(key, purpose, nonce string, expires time.Time) string {
	value := strconv.FormatInt(expires.Unix(), 10) + "." + nonce
	return value + "." + adminMAC(key, purpose+":"+value)
}

func adminValidTimedCode(key, purpose, code string, now time.Time) bool {
	expiryText, rest, found := strings.Cut(code, ".")
	if key == "" || !found {
		return false
	}
	nonce, signature, found := strings.Cut(rest, ".")
	expiry, err := strconv.ParseInt(expiryText, 10, 64)
	return found && nonce != "" && err == nil && expiry > now.Unix() &&
		hmac.Equal([]byte(signature), []byte(adminMAC(key, purpose+":"+expiryText+"."+nonce)))
}

func (s *Server) newAdminSession(credentials store.AdminCredentials) string {
	key := s.adminSigningKey(credentials)
	if key == "" {
		return ""
	}
	return adminTimedCode(key, "session", adminRandomCode(), time.Now().Add(adminSessionLife))
}

func (s *Server) isAdminAuthed(r *http.Request) bool {
	if _, err := r.Cookie(adminCookieName); err != nil || s.store == nil {
		return false
	}
	credentials, err := s.store.AdminCredentials()
	return err == nil && s.validAdminSession(r, credentials)
}

func (s *Server) validAdminSession(r *http.Request, credentials store.AdminCredentials) bool {
	cookie, err := r.Cookie(adminCookieName)
	if err != nil {
		return false
	}
	if credentials.PasswordHash == "" && s.cfg.AdminPassword != "" && len(cookie.Value) == 64 {
		return hmac.Equal([]byte(cookie.Value), []byte(adminMAC(s.cfg.AdminPassword, "lx04-studyhub-admin-v1")))
	}
	return adminValidTimedCode(s.adminSigningKey(credentials), "session", cookie.Value, time.Now())
}

func setAdminCookie(w http.ResponseWriter, r *http.Request, value string) {
	maxAge := int(adminSessionLife.Seconds())
	if value == "" {
		maxAge = -1
	}
	http.SetCookie(w, &http.Cookie{
		Name: adminCookieName, Value: value, Path: "/", HttpOnly: true,
		Secure:   r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https"),
		SameSite: http.SameSiteLaxMode, MaxAge: maxAge,
	})
}

func (s *Server) handleAdminAuthStatus(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	credentials, err := s.store.AdminCredentials()
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "暂时无法读取家长账号")
		return
	}
	configured := s.hasAdminPassword(credentials)
	writeJSON(w, http.StatusOK, map[string]bool{
		"password_required":        true,
		"authenticated":            s.validAdminSession(r, credentials),
		"setup_required":           !configured,
		"email_recovery_available": configured && s.currentAdminMailer() != nil,
		"recovery_code_available":  credentials.RecoveryHash != "",
	})
}

type adminAuthRequest struct {
	Password        string `json:"password"`
	CurrentPassword string `json:"current_password"`
	Code            string `json:"code"`
	Email           string `json:"email"`
}

func (s *Server) adminAuthRequest(w http.ResponseWriter, r *http.Request, action func(store.AdminCredentials, adminAuthRequest)) {
	w.Header().Set("Cache-Control", "no-store")
	contentType, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if contentType != "application/json" {
		writeError(w, http.StatusUnsupportedMediaType, "请使用 JSON 请求")
		return
	}
	var body adminAuthRequest
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10))
	if err := decoder.Decode(&body); err != nil || decoder.Decode(new(any)) != io.EOF {
		writeError(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	select {
	case s.adminAuthJobs <- struct{}{}:
		defer func() { <-s.adminAuthJobs }()
	default:
		w.Header().Set("Retry-After", "2")
		writeError(w, http.StatusTooManyRequests, "请求较多，请稍后再试")
		return
	}
	credentials, err := s.store.AdminCredentials()
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "暂时无法读取家长账号")
		return
	}
	action(credentials, body)
}

func (s *Server) handleAdminLogin(w http.ResponseWriter, r *http.Request) {
	s.adminAuthRequest(w, r, func(credentials store.AdminCredentials, body adminAuthRequest) {
		if !s.hasAdminPassword(credentials) {
			writeError(w, http.StatusConflict, "请先设置家长密码")
			return
		}
		if !s.verifyAdminPassword(credentials, body.Password) {
			writeError(w, http.StatusUnauthorized, "密码错误")
			return
		}
		setAdminCookie(w, r, s.newAdminSession(credentials))
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	})
}

func (s *Server) handleAdminLogout(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	setAdminCookie(w, r, "")
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func validNewAdminPassword(w http.ResponseWriter, password string) bool {
	if len(password) <= adminMaxPasswordBytes && utf8.RuneCountInString(password) >= adminMinPasswordLength && strings.TrimSpace(password) != "" {
		return true
	}
	writeError(w, http.StatusBadRequest, "新密码需至少 15 个字符，最多 1024 字节")
	return false
}

func (s *Server) handleAdminSetup(w http.ResponseWriter, r *http.Request) {
	s.adminAuthRequest(w, r, func(credentials store.AdminCredentials, body adminAuthRequest) {
		if s.hasAdminPassword(credentials) {
			writeError(w, http.StatusConflict, "家长密码已设置，请登录")
			return
		}
		code, err := os.ReadFile(s.adminSetupPath())
		expected := strings.TrimSpace(string(code))
		if err != nil || expected == "" || !hmac.Equal([]byte(adminCodeHash(strings.TrimSpace(body.Code))), []byte(adminCodeHash(expected))) {
			writeError(w, http.StatusUnauthorized, "初始化码无效，请在服务器上核对")
			return
		}
		if validNewAdminPassword(w, body.Password) && s.saveAdminCredentials(w, r, credentials, body.Password, true) {
			if err := os.Remove(s.adminSetupPath()); err != nil && !errors.Is(err, os.ErrNotExist) {
				log.Printf("remove used admin setup file: %v", err)
			}
		}
	})
}

func (s *Server) verifyAdminSecurityAction(w http.ResponseWriter, r *http.Request, credentials store.AdminCredentials, password string) bool {
	if !s.validAdminSession(r, credentials) {
		writeError(w, http.StatusUnauthorized, "请重新登录")
		return false
	}
	if !s.verifyAdminPassword(credentials, password) {
		writeError(w, http.StatusForbidden, "当前密码错误")
		return false
	}
	return true
}

func (s *Server) handleAdminPasswordChange(w http.ResponseWriter, r *http.Request) {
	s.adminAuthRequest(w, r, func(credentials store.AdminCredentials, body adminAuthRequest) {
		if s.verifyAdminSecurityAction(w, r, credentials, body.CurrentPassword) && validNewAdminPassword(w, body.Password) {
			s.saveAdminCredentials(w, r, credentials, body.Password, true)
		}
	})
}

func (s *Server) handleAdminRecoveryCode(w http.ResponseWriter, r *http.Request) {
	s.adminAuthRequest(w, r, func(credentials store.AdminCredentials, body adminAuthRequest) {
		if !s.verifyAdminSecurityAction(w, r, credentials, body.CurrentPassword) {
			return
		}
		var password string
		if credentials.PasswordHash == "" {
			// Preserve the existing deployment password when enrolling its first recovery code.
			password = s.cfg.AdminPassword
		}
		s.saveAdminCredentials(w, r, credentials, password, password != "")
	})
}

func (s *Server) handleAdminReset(w http.ResponseWriter, r *http.Request) {
	s.adminAuthRequest(w, r, func(credentials store.AdminCredentials, body adminAuthRequest) {
		code := strings.TrimSpace(body.Code)
		offlineValid := credentials.RecoveryHash != "" && hmac.Equal([]byte(adminCodeHash(code)), []byte(credentials.RecoveryHash))
		mailer := s.currentAdminMailer()
		emailValid := mailer != nil && adminValidTimedCode(s.adminSigningKey(credentials), mailer.purpose(), code, time.Now())
		if !offlineValid && !emailValid {
			writeError(w, http.StatusUnauthorized, "恢复码或邮件重置码无效或已过期")
			return
		}
		if validNewAdminPassword(w, body.Password) {
			s.saveAdminCredentials(w, r, credentials, body.Password, false)
		}
	})
}

func (s *Server) saveAdminCredentials(w http.ResponseWriter, r *http.Request, previous store.AdminCredentials, password string, login bool) bool {
	code := adminRandomCode()
	next := previous
	next.RecoveryHash = adminCodeHash(code)
	if password != "" {
		next.PasswordHash = adminHashPassword(password)
		next.SessionKey = adminRandomCode()
	}
	ok, err := s.store.UpdateAdminCredentials(previous, next)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "暂时无法保存家长账号")
		return false
	}
	if !ok {
		writeError(w, http.StatusConflict, "账号状态已变更，请重新操作")
		return false
	}
	if login {
		setAdminCookie(w, r, s.newAdminSession(next))
	} else if password != "" {
		setAdminCookie(w, r, "")
	}
	writeJSON(w, http.StatusOK, map[string]string{"recovery_code": code})
	return true
}
