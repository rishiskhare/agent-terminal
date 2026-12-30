package jsonrpc

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"testing"
)

func TestConcurrentRepliesStayIntact(t *testing.T) {
	const requests = 500

	var in bytes.Buffer
	for i := range requests {
		msg := fmt.Sprintf(`{"jsonrpc":"2.0","id":"%d","method":"echo","params":{"n":%d}}`, i, i)
		in.Write(binary.LittleEndian.AppendUint32(nil, uint32(len(msg))))
		in.WriteString(msg)
	}

	outReader, outWriter := io.Pipe()
	defer outReader.Close()
	host := NewHost(slog.New(slog.DiscardHandler), &in, outWriter)
	host.HandleRequest("echo", func(params []byte) (any, error) {
		return json.RawMessage(params), nil
	})
	listenErr := make(chan error, 1)
	go func() { listenErr <- host.Listen() }()

	seen := map[string]bool{}
	for range requests {
		var length uint32
		if err := binary.Read(outReader, binary.LittleEndian, &length); err != nil {
			t.Fatal(err)
		}
		if length > 1024 {
			t.Fatalf("corrupt frame length %d after %d replies", length, len(seen))
		}
		msg := make([]byte, length)
		if _, err := io.ReadFull(outReader, msg); err != nil {
			t.Fatal(err)
		}
		var reply JSONRPCResponse
		if err := json.Unmarshal(msg, &reply); err != nil {
			t.Fatalf("corrupt reply %q: %v", msg, err)
		}
		if want := fmt.Sprintf(`{"n":%s}`, reply.ID); string(reply.Result) != want {
			t.Fatalf("reply %s: got %s, want %s", reply.ID, reply.Result, want)
		}
		seen[reply.ID] = true
	}
	if err := <-listenErr; err != nil {
		t.Fatal(err)
	}
	if len(seen) != requests {
		t.Fatalf("got %d distinct replies, want %d", len(seen), requests)
	}
}
