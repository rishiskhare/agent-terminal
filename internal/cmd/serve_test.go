package cmd

import (
	"bytes"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"

	"agent-terminal/internal/scrollback"
	"github.com/aymanbagabas/go-pty"
	"github.com/gorilla/websocket"
)

func TestDestroyEndsProcess(t *testing.T) {
	sessions := NewSessionManager(0, slog.New(slog.DiscardHandler))
	session, err := sessions.Create(func(tty pty.Pty, _, _ string) (*pty.Cmd, error) {
		if runtime.GOOS == "windows" {
			return tty.Command("cmd.exe", "/c", "echo ready & pause"), nil
		}
		return tty.Command("/bin/sh", "-c", "echo ready; exec cat"), nil
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Cmd.Process.Kill() })

	waitFor(t, "output from the process", func() bool {
		return bytes.Contains(session.Buf.Bytes(), []byte("ready"))
	})
	if err := sessions.Destroy(session.ID); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the process to exit", func() bool {
		err := session.Cmd.Process.Signal(syscall.Signal(0))
		// Windows returns EINVAL for a process that ended and was waited for.
		return errors.Is(err, os.ErrProcessDone) || errors.Is(err, syscall.EINVAL)
	})
}

func waitFor(t *testing.T, what string, done func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !done() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestWebSocketAcceptsOnlyExtensionOrigin(t *testing.T) {
	sessions := NewSessionManager(0, slog.New(slog.DiscardHandler))
	sessions.sessions["id"] = &Session{ID: "id", Buf: scrollback.New(16)}
	server := httptest.NewServer(NewWebSocketHandler(sessions))
	defer server.Close()
	url := "ws" + strings.TrimPrefix(server.URL, "http") + "/tty/id"

	tests := []struct {
		name, origin string
		wantStatus   int
	}{
		{"our extension", extensionOrigin, http.StatusSwitchingProtocols},
		{"website", "https://example.com", http.StatusForbidden},
		{"same host website", server.URL, http.StatusForbidden},
		{"other extension", "chrome-extension://" + strings.Repeat("a", 32), http.StatusForbidden},
		{"no origin", "", http.StatusForbidden},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			header := http.Header{}
			if tt.origin != "" {
				header.Set("Origin", tt.origin)
			}
			conn, resp, err := websocket.DefaultDialer.Dial(url, header)
			if conn != nil {
				defer conn.Close()
			}
			if resp == nil {
				t.Fatalf("no response: %v", err)
			}
			if resp.StatusCode != tt.wantStatus {
				t.Fatalf("got status %d, want %d", resp.StatusCode, tt.wantStatus)
			}
		})
	}
}
