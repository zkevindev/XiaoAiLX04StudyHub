package api

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"log"
	"mime"
	"mime/quotedprintable"
	"net"
	"net/http"
	"net/mail"
	"net/smtp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/xiaoailx04/studyhub/internal/config"
	"github.com/xiaoailx04/studyhub/internal/store"
)

type adminRecoveryMailer struct {
	recipient string
	send      func(context.Context, string) error
	sendTest  func(context.Context) error
	mu        sync.Mutex
	nextSend  time.Time
}

func (m *adminRecoveryMailer) purpose() string { return "email-reset:" + m.recipient }

func (m *adminRecoveryMailer) reserveSend(now time.Time) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if now.Before(m.nextSend) {
		return false
	}
	m.nextSend = now.Add(time.Minute)
	return true
}

func newAdminRecoveryMailer(cfg config.AdminMailConfig) (*adminRecoveryMailer, error) {
	if cfg.Recipient == "" && cfg.Address == "" && cfg.From == "" && cfg.Username == "" && cfg.Password == "" {
		return nil, nil
	}
	to, toErr := mail.ParseAddress(strings.TrimSpace(cfg.Recipient))
	from, fromErr := mail.ParseAddress(strings.TrimSpace(cfg.From))
	host, port, addressErr := net.SplitHostPort(strings.TrimSpace(cfg.Address))
	if toErr != nil || fromErr != nil || strings.ContainsAny(cfg.Recipient+cfg.From, "\r\n") {
		return nil, errors.New("请填写有效的找回邮箱和发件邮箱")
	}
	portNumber, portErr := strconv.Atoi(port)
	if addressErr != nil || portErr != nil || portNumber < 1 || portNumber > 65535 || host == "" || strings.ContainsAny(host, " /@\t\r\n") {
		return nil, errors.New("请填写 SMTP 主机和端口，例如 smtp.example.com:465")
	}
	if (cfg.Username == "") != (cfg.Password == "") {
		return nil, errors.New("SMTP 登录账号和授权码需要一起填写")
	}
	if cfg.TLSMode != "implicit" && cfg.TLSMode != "starttls" {
		return nil, errors.New("请选择 SMTP 加密方式")
	}
	tlsConfig := &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}
	return &adminRecoveryMailer{
		recipient: to.Address,
		send: func(ctx context.Context, code string) error {
			return sendAdminRecoveryMail(ctx, cfg, tlsConfig, from, to, code)
		},
		sendTest: func(ctx context.Context) error {
			return sendAdminMail(ctx, cfg, tlsConfig, from, to, "StudyHub 邮件找回测试", "这是一封 StudyHub 测试邮件。收到此邮件表示当前发件配置可以投递到你设置的找回邮箱。\r\n")
		},
	}, nil
}

func sendAdminRecoveryMail(ctx context.Context, cfg config.AdminMailConfig, tlsConfig *tls.Config, from, to *mail.Address, code string) error {
	body := fmt.Sprintf("请把下面的重置码粘贴到 StudyHub 家长控制台。重置码 15 分钟内有效。\r\n\r\n%s\r\n\r\n如果你没有申请重置密码，可以忽略这封邮件。\r\n", code)
	return sendAdminMail(ctx, cfg, tlsConfig, from, to, "StudyHub 家长密码重置", body)
}

func sendAdminMail(ctx context.Context, cfg config.AdminMailConfig, tlsConfig *tls.Config, from, to *mail.Address, subject, content string) error {
	deadline := time.Now().Add(10 * time.Second)
	dialer := net.Dialer{Deadline: deadline}
	conn, err := dialer.DialContext(ctx, "tcp", strings.TrimSpace(cfg.Address))
	if err != nil {
		return err
	}
	defer conn.Close()
	if err := conn.SetDeadline(deadline); err != nil {
		return err
	}
	host := tlsConfig.ServerName
	if cfg.TLSMode == "implicit" {
		conn = tls.Client(conn, tlsConfig)
	}
	client, err := smtp.NewClient(conn, host)
	if err != nil {
		return err
	}
	defer client.Close()
	if cfg.TLSMode == "starttls" {
		if ok, _ := client.Extension("STARTTLS"); !ok {
			return errors.New("SMTP server did not offer STARTTLS")
		}
		if err := client.StartTLS(tlsConfig); err != nil {
			return err
		}
	}
	if cfg.Username != "" {
		if err := client.Auth(smtp.PlainAuth("", cfg.Username, cfg.Password, host)); err != nil {
			return err
		}
	}
	if err := client.Mail(from.Address); err != nil {
		return err
	}
	if err := client.Rcpt(to.Address); err != nil {
		return err
	}
	writer, err := client.Data()
	if err != nil {
		return err
	}
	message := fmt.Sprintf("From: %s\r\nTo: %s\r\nSubject: %s\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=UTF-8\r\nContent-Transfer-Encoding: quoted-printable\r\n\r\n",
		from.String(), to.String(), mime.QEncoding.Encode("UTF-8", subject))
	if _, err := fmt.Fprint(writer, message); err != nil {
		return err
	}
	body := quotedprintable.NewWriter(writer)
	if _, err := fmt.Fprint(body, content); err != nil {
		return err
	}
	if err := body.Close(); err != nil {
		return err
	}
	if err := writer.Close(); err != nil {
		return err
	}
	return nil
}

func (s *Server) handleAdminEmailCode(w http.ResponseWriter, r *http.Request) {
	s.adminAuthRequest(w, r, func(credentials store.AdminCredentials, body adminAuthRequest) {
		mailer := s.currentAdminMailer()
		now := time.Now()
		if mailer != nil && s.hasAdminPassword(credentials) && strings.EqualFold(strings.TrimSpace(body.Email), mailer.recipient) && mailer.reserveSend(now) {
			code := adminTimedCode(s.adminSigningKey(credentials), mailer.purpose(), adminRandomCode(), now.Add(adminEmailCodeLife))
			go func() {
				ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 10*time.Second)
				defer cancel()
				if err := mailer.send(ctx, code); err != nil {
					log.Printf("send admin recovery email: %T", err)
				}
			}()
		}
		// Use the same response for unmatched addresses, throttled requests and delivery failures.
		writeJSON(w, http.StatusAccepted, map[string]bool{"ok": true})
	})
}
