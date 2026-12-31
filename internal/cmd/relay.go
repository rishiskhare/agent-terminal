package cmd

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

// maxExtensionMessage is Chrome's 1 MB limit for a message to an extension, less
// some space for the fields that the relay adds. Chrome stops the whole program
// if a message is larger.
// See https://developer.chrome.com/docs/extensions/develop/concepts/native-messaging#native-messaging-host-protocol
const maxExtensionMessage = 1<<20 - 1024

// relayMessage carries one Chrome DevTools Protocol message.
type relayMessage struct {
	Terminal string          `json:"terminal,omitempty"`
	Client   string          `json:"client"`
	Message  json.RawMessage `json:"message,omitempty"`
}

// relay passes messages between agent-browser, which connects to it as if it
// were Chrome, and the extension, which controls Chrome's tabs.
type relay struct {
	sessions *SessionManager
	notify   func(method string, params any) error

	mu      sync.Mutex
	clients map[string]*relayClient
}

type relayClient struct {
	conn    *websocket.Conn
	writeMu sync.Mutex
}

func newRelay(sessions *SessionManager, notify func(string, any) error) *relay {
	return &relay{sessions: sessions, notify: notify, clients: map[string]*relayClient{}}
}

func (c *relayClient) write(message []byte) error {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	_ = c.conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
	return c.conn.WriteMessage(websocket.TextMessage, message)
}

// ServeHTTP connects an agent-browser that knows a terminal's secret address.
func (r *relay) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	terminal, ok := r.sessions.terminalForSecret(strings.TrimPrefix(req.URL.Path, "/browser/"))
	if !ok {
		http.Error(w, "unknown address", http.StatusForbidden)
		return
	}
	upgrader := websocket.Upgrader{
		// Browsers always send an origin, so this refuses every website.
		CheckOrigin: func(req *http.Request) bool { return req.Header.Get("Origin") == "" },
	}
	conn, err := upgrader.Upgrade(w, req, nil)
	if err != nil {
		return
	}
	defer conn.Close()

	id, client := rand.Text(), &relayClient{conn: conn}
	r.mu.Lock()
	r.clients[id] = client
	r.mu.Unlock()
	defer func() {
		r.mu.Lock()
		delete(r.clients, id)
		r.mu.Unlock()
		_ = r.notify("browser.close", relayMessage{Client: id})
	}()

	for {
		_, message, err := conn.ReadMessage()
		if err != nil {
			return
		}
		if len(message) > maxExtensionMessage {
			err = client.write(tooLargeReply(message))
		} else {
			err = r.notify("browser.message", relayMessage{Terminal: terminal, Client: id, Message: message})
		}
		if err != nil {
			return
		}
	}
}

// fromExtension passes a message from the extension to agent-browser.
func (r *relay) fromExtension(params []byte) error {
	var message relayMessage
	if err := json.Unmarshal(params, &message); err != nil {
		return err
	}
	r.mu.Lock()
	client, ok := r.clients[message.Client]
	r.mu.Unlock()
	if !ok {
		return nil // It disconnected in the meantime.
	}
	if err := client.write(message.Message); err != nil {
		_ = client.conn.Close()
		return fmt.Errorf("write to agent-browser: %w", err)
	}
	return nil
}

func tooLargeReply(message []byte) []byte {
	var reply struct {
		ID        int64          `json:"id"`
		SessionID string         `json:"sessionId,omitempty"`
		Error     map[string]any `json:"error"`
	}
	_ = json.Unmarshal(message, &reply)
	reply.Error = map[string]any{"code": -32000, "message": "The command is larger than Chrome's 1 MB limit"}
	data, _ := json.Marshal(reply)
	return data
}
