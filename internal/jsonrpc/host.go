package jsonrpc

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"sync"
)

type RequestHandlerFunc = func(params []byte) (result any, err error)
type NotificationHandlerFunc = func(params []byte) error

type Host struct {
	logger               *slog.Logger
	in                   io.Reader
	out                  io.Writer
	outMu                sync.Mutex // keeps concurrent replies from interleaving
	requestsHandler      map[string]RequestHandlerFunc
	notificationsHandler map[string]NotificationHandlerFunc
}

func (h *Host) HandleRequest(method string, handler RequestHandlerFunc) {
	h.requestsHandler[method] = handler
}

func (h *Host) HandleNotification(method string, handler NotificationHandlerFunc) {
	h.notificationsHandler[method] = handler
}

// NewHost returns a host that reads requests from in and writes replies to out.
func NewHost(logger *slog.Logger, in io.Reader, out io.Writer) *Host {
	return &Host{
		logger:               logger,
		in:                   in,
		out:                  out,
		requestsHandler:      make(map[string]RequestHandlerFunc),
		notificationsHandler: make(map[string]NotificationHandlerFunc),
	}
}

func (h *Host) Listen() error {
	for {
		lengthBytes := make([]byte, 4)
		if _, err := io.ReadFull(h.in, lengthBytes); err != nil {
			if err == io.EOF {
				h.logger.Info("EOF reached, stopping listener")
				return nil
			}

			h.logger.Error("failed to read message length", "error", err)
			return err
		}

		length := binary.LittleEndian.Uint32(lengthBytes)

		msgBytes := make([]byte, length)
		if _, err := io.ReadFull(h.in, msgBytes); err != nil {
			h.logger.Error("failed to read message", "error", err)
			continue
		}

		var msg map[string]any
		if err := json.Unmarshal(msgBytes, &msg); err != nil {
			h.logger.Error("failed to unmarshal message", "error", err)
			continue
		}

		if _, ok := msg["jsonrpc"]; !ok {
			h.logger.Error("invalid message format, missing jsonrpc field")
			continue
		}

		var request JSONRPCRequest
		if err := json.Unmarshal(msgBytes, &request); err != nil {
			h.logger.Error("failed to unmarshal request", "error", err)
			return err
		}

		if request.ID == "" {
			handler, ok := h.notificationsHandler[request.Method]
			if !ok {
				h.logger.Error("no handler found for notification", "method", request.Method)
				continue
			}

			// Not in a goroutine, because notifications must stay in order.
			if err := handler(request.Params); err != nil {
				h.logger.Error("failed to handle notification", "method", request.Method, "error", err)
			}
			continue
		}

		handler, ok := h.requestsHandler[request.Method]
		if !ok {
			h.logger.Error("no handler found for request", "method", request.Method)

			errorBytes, err := json.Marshal(map[string]any{
				"code":    -32601,
				"message": fmt.Sprintf("Method not found: %s", request.Method),
			})
			if err != nil {
				h.logger.Error("failed to marshal error response", "error", err)
				continue
			}

			if err := h.writeMessage(JSONRPCResponse{
				JSONRPC: "2.0",
				ID:      request.ID,
				Error:   errorBytes,
			}); err != nil {
				h.logger.Error("failed to write response", "error", err)
			}
			continue
		}

		go func() {
			res, err := handler(request.Params)
			if err != nil {
				h.logger.Error("failed to handle request", "method", request.Method, "err", err)
				errorBytes, err := json.Marshal(map[string]any{
					"code":    -32603,
					"message": fmt.Sprintf("Internal error: %s", err),
				})
				if err != nil {
					h.logger.Error("failed to marshal error response", "error", err)
					return
				}

				if err := h.writeMessage(JSONRPCResponse{
					JSONRPC: "2.0",
					ID:      request.ID,
					Error:   errorBytes,
				}); err != nil {
					h.logger.Error("failed to write response", "error", err)
				}
				return
			}

			resBytes, err := json.Marshal(res)
			if err != nil {
				h.logger.Error("failed to marshal result", "error", err)
				return
			}

			response := JSONRPCResponse{
				JSONRPC: "2.0",
				ID:      request.ID,
				Result:  resBytes,
				Error:   nil,
			}

			if err := h.writeMessage(response); err != nil {
				h.logger.Error("failed to write response", "error", err)
				return
			}
		}()
	}
}

// Notify sends a message that gets no reply.
func (h *Host) Notify(method string, params any) error {
	return h.writeMessage(map[string]any{"jsonrpc": "2.0", "method": method, "params": params})
}

// writeMessage writes a 4-byte length header and the message as one frame.
func (h *Host) writeMessage(data any) error {
	var msg bytes.Buffer
	encoder := json.NewEncoder(&msg)
	encoder.SetEscapeHTML(false) // Escaping makes a message with HTML much longer.
	if err := encoder.Encode(data); err != nil {
		return err
	}
	frame := make([]byte, 0, 4+msg.Len())
	frame = binary.LittleEndian.AppendUint32(frame, uint32(msg.Len()))
	frame = append(frame, msg.Bytes()...)

	h.outMu.Lock()
	defer h.outMu.Unlock()
	_, err := h.out.Write(frame)
	return err
}
