package tts

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"syscall"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

type edgeTimeout struct{}

func (edgeTimeout) Error() string   { return "read deadline reached" }
func (edgeTimeout) Timeout() bool   { return true }
func (edgeTimeout) Temporary() bool { return true }

func TestRetryableEdgeTransport(t *testing.T) {
	cases := []struct {
		name  string
		err   error
		retry bool
	}{
		{"eof", io.EOF, true}, {"unexpected eof", io.ErrUnexpectedEOF, true},
		{"reset", &net.OpError{Op: "read", Net: "tcp", Err: fmt.Errorf("read: %w", syscall.ECONNRESET)}, true},
		{"pipe", fmt.Errorf("write: %w", syscall.EPIPE), false}, {"closed socket", net.ErrClosed, false},
		{"abnormal websocket close", &websocket.CloseError{Code: websocket.CloseAbnormalClosure, Text: "unexpected EOF"}, true},
		{"server going away", &websocket.CloseError{Code: websocket.CloseGoingAway}, false},
		{"server internal error", &websocket.CloseError{Code: websocket.CloseInternalServerErr}, false},
		{"server restarting", &websocket.CloseError{Code: websocket.CloseServiceRestart}, false},
		{"try later", &websocket.CloseError{Code: websocket.CloseTryAgainLater}, false},
		{"no error", nil, false}, {"timeout", &net.OpError{Op: "read", Net: "tcp", Err: edgeTimeout{}}, false},
		{"canceled", context.Canceled, false}, {"deadline", context.DeadlineExceeded, false},
		{"auth", errors.New("HTTP 403 forbidden"), false}, {"voice", errors.New("invalid voice name"), false},
		{"normal close", &websocket.CloseError{Code: websocket.CloseNormalClosure}, false},
		{"policy close", &websocket.CloseError{Code: websocket.ClosePolicyViolation}, false},
		{"unsupported data", &websocket.CloseError{Code: websocket.CloseUnsupportedData}, false},
		{"protocol", &websocket.CloseError{Code: websocket.CloseProtocolError}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := retryableEdgeTransport(context.Background(), tc.err); got != tc.retry {
				t.Fatalf("retry=%v want=%v", got, tc.retry)
			}
		})
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if retryableEdgeTransport(ctx, io.EOF) {
		t.Fatal("Do not retry any transport error after request cancellation")
	}
}

func TestEdgeAttemptsRecoversOnceAfterReset(t *testing.T) {
	calls := 0
	want := []byte("complete mp3 audio")
	got, err := edgeTTSAttempts(context.Background(), func() ([]byte, bool, error) {
		calls++
		if calls == 1 {
			return nil, true, syscall.ECONNRESET
		}
		return want, false, nil
	})
	if err != nil || calls != 2 || !bytes.Equal(got, want) {
		t.Fatalf("calls=%d err=%v audio=%q", calls, err, got)
	}
}

func TestEdgeAttemptsNeverExceedsTwoOrRetriesPermanentErrors(t *testing.T) {
	for _, retry := range []bool{false, true} {
		calls := 0
		upstream := errors.New("upstream failure")
		got, err := edgeTTSAttempts(context.Background(), func() ([]byte, bool, error) { calls++; return nil, retry, upstream })
		expected := 1
		if retry {
			expected = 2
		}
		if got != nil || !errors.Is(err, upstream) || calls != expected {
			t.Fatalf("retry=%v calls=%d err=%v", retry, calls, err)
		}
	}
}

func TestEdgeAttemptsStopsOnCancellationOrDeadline(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	calls := 0
	_, err := edgeTTSAttempts(ctx, func() ([]byte, bool, error) { calls++; cancel(); return nil, true, syscall.ECONNRESET })
	if calls != 1 || !errors.Is(err, context.Canceled) {
		t.Fatalf("Cancellation calls=%d err=%v", calls, err)
	}
	expired, stop := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	defer stop()
	calls = 0
	_, err = edgeTTSAttempts(expired, func() ([]byte, bool, error) { calls++; return nil, true, io.EOF })
	if calls != 0 || !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Expired request calls=%d err=%v", calls, err)
	}
}

func TestEdgeDialerCancelsWhileWaitingForUpgrade(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	client, upstream := net.Pipe()
	defer client.Close()
	defer upstream.Close()
	dialer, stop := edgeDialer(ctx, func(context.Context, string, string) (net.Conn, error) { return client, nil })
	result := make(chan error, 1)
	go func() {
		defer stop()
		_, _, err := dialer.DialContext(ctx, "ws://edge.invalid/", nil)
		result <- err
	}()
	if err := upstream.SetReadDeadline(time.Now().Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	request, err := http.ReadRequest(bufio.NewReader(upstream))
	if err != nil {
		t.Fatal(err)
	}
	request.Body.Close()
	// The upstream has read the full request but never sends a response.
	cancel()
	select {
	case err := <-result:
		if err == nil {
			t.Fatal("unexpected successful upgrade")
		}
	case <-time.After(time.Second):
		t.Fatal("request cancellation did not unblock the upgrade")
	}
}
