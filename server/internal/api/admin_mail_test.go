package api

import (
	"bufio"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"fmt"
	"io"
	"mime/quotedprintable"
	"net"
	"net/http"
	"net/http/httptest"
	"net/mail"
	"net/textproto"
	"strings"
	"testing"
	"time"

	"github.com/xiaoailx04/studyhub/internal/config"
)

func TestAdminRecoverySMTPDelivery(t *testing.T) {
	certificateServer := httptest.NewTLSServer(http.NotFoundHandler())
	defer certificateServer.Close()
	roots := x509.NewCertPool()
	roots.AddCert(certificateServer.Certificate())
	for _, mode := range []string{"implicit", "starttls"} {
		t.Run(mode, func(t *testing.T) {
			listener, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			defer listener.Close()
			result := make(chan error, 1)
			go func() { result <- acceptRecoveryMail(listener, certificateServer.TLS, mode) }()
			cfg := config.AdminMailConfig{Address: listener.Addr().String(), TLSMode: mode, Username: "test-smtp-user", Password: "test-smtp-password"}
			from := &mail.Address{Address: "studyhub@example.test"}
			to := &mail.Address{Address: "parent@example.test"}
			tlsConfig := &tls.Config{ServerName: "127.0.0.1", RootCAs: roots, MinVersion: tls.VersionTLS12}
			if err := sendAdminRecoveryMail(context.Background(), cfg, tlsConfig, from, to, "test-one-time-code"); err != nil {
				t.Fatal(err)
			}
			if err := <-result; err != nil {
				t.Fatal(err)
			}
		})
	}
}

func acceptRecoveryMail(listener net.Listener, tlsConfig *tls.Config, mode string) error {
	raw, err := listener.Accept()
	if err != nil {
		return err
	}
	defer raw.Close()
	raw.SetDeadline(time.Now().Add(5 * time.Second))
	conn := raw
	requiresStartTLS := mode == "starttls"
	if !requiresStartTLS {
		conn = tls.Server(raw, tlsConfig)
	}
	reader := textproto.NewReader(bufio.NewReader(conn))
	fmt.Fprint(conn, "220 Test SMTP\r\n")
	for {
		line, err := reader.ReadLine()
		if err != nil {
			return err
		}
		switch {
		case strings.HasPrefix(line, "EHLO "):
			fmt.Fprint(conn, "250-test\r\n")
			if requiresStartTLS {
				fmt.Fprint(conn, "250-STARTTLS\r\n")
			}
			fmt.Fprint(conn, "250 AUTH PLAIN\r\n")
		case line == "STARTTLS" && requiresStartTLS:
			fmt.Fprint(conn, "220 Begin TLS\r\n")
			conn = tls.Server(raw, tlsConfig)
			reader = textproto.NewReader(bufio.NewReader(conn))
			requiresStartTLS = false
		case line == "AUTH PLAIN "+base64.StdEncoding.EncodeToString([]byte("\x00test-smtp-user\x00test-smtp-password")):
			if requiresStartTLS {
				return fmt.Errorf("SMTP authentication attempted before TLS")
			}
			fmt.Fprint(conn, "235 Authenticated\r\n")
		case line == "MAIL FROM:<studyhub@example.test>", line == "RCPT TO:<parent@example.test>":
			fmt.Fprint(conn, "250 OK\r\n")
		case line == "DATA":
			fmt.Fprint(conn, "354 Send message\r\n")
			message, err := mail.ReadMessage(reader.DotReader())
			if err != nil {
				return err
			}
			body, err := io.ReadAll(quotedprintable.NewReader(message.Body))
			if err != nil || !strings.Contains(string(body), "test-one-time-code") {
				return fmt.Errorf("invalid recovery email body: %v", err)
			}
			_, err = fmt.Fprint(conn, "250 Queued\r\n")
			return err
		default:
			fmt.Fprint(conn, "500 Unexpected command\r\n")
			return fmt.Errorf("unexpected SMTP command")
		}
	}
}
