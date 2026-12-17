package tui

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/textproto"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/wader/jq-lsp/lsp"
)

// languageServer owns one in-memory jq-lsp document for the lifetime of the editor.
type languageServer struct {
	conn    net.Conn
	reader  *bufio.Reader
	gate    chan struct{}
	done    chan error
	version int
}

type lspItem struct {
	Label         string
	InsertText    string
	Documentation struct{ Value string }
}

func startLSP() *languageServer {
	client, server := net.Pipe()
	s := &languageServer{
		conn: client, reader: bufio.NewReader(client),
		gate: make(chan struct{}, 1), done: make(chan error, 1),
	}
	go func() {
		defer server.Close()
		status, err := lsp.Run(lsp.Env{
			Args: []string{"jq-lsp"}, Stdin: server, Stdout: server, Stderr: io.Discard,
			ReadFile: func(string) ([]byte, error) { return nil, fs.ErrNotExist },
		})
		if status != 0 && err == nil {
			err = fmt.Errorf("jq-lsp exited with status %d", status)
		}
		s.done <- err
	}()
	return s
}

func (s *languageServer) close() error {
	// EOF stops jq-lsp even if it is waiting for another document change.
	if err := s.conn.Close(); err != nil {
		return err
	}
	select {
	case err := <-s.done:
		return err
	case <-time.After(250 * time.Millisecond):
		return fmt.Errorf("jq-lsp did not stop after closing the editor")
	}
}

// Serialize the document update and lookup so concurrent edits cannot cross replies.
func (s *languageServer) lookup(ctx context.Context, method, query string, pos int, result any) error {
	ctx, cancel := context.WithTimeout(ctx, 150*time.Millisecond)
	defer cancel()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case s.gate <- struct{}{}:
		defer func() { <-s.gate }()
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	deadline, _ := ctx.Deadline()
	if err := s.conn.SetDeadline(deadline); err != nil {
		return err
	}
	if s.version == 0 {
		if err := s.exchange("initialize", 1, map[string]any{"capabilities": struct{}{}}, nil); err != nil {
			return err
		}
	}
	s.version++
	const uri = "file:///qq-editor.jq"
	doc := map[string]any{"uri": uri, "version": s.version}
	change := map[string]any{"textDocument": doc}
	event := "textDocument/didChange"
	if s.version == 1 {
		event = "textDocument/didOpen"
		doc["text"], doc["languageId"] = query, "jq"
	} else {
		change["contentChanges"] = []map[string]string{{"text": query}}
	}
	if err := s.exchange(event, 0, change, nil); err != nil {
		return err
	}
	line := query[strings.LastIndexByte(query[:pos], '\n')+1 : pos]
	params := map[string]any{
		"textDocument": map[string]string{"uri": uri},
		"position":     map[string]int{"line": strings.Count(query[:pos], "\n"), "character": len(utf16.Encode([]rune(line)))},
	}
	return s.exchange("textDocument/"+method, s.version+1, params, result)
}

// jq-lsp v0.1.19 sends exactly one diagnostics notification for each full sync.
// Consume it before writing the next request: both ends of net.Pipe are unbuffered.
func (s *languageServer) exchange(method string, id int, params, result any) error {
	req := map[string]any{"jsonrpc": "2.0", "method": method, "params": params}
	if id != 0 {
		req["id"] = id
	}
	body, err := json.Marshal(req)
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintf(s.conn, "Content-Length: %d\r\n\r\n%s", len(body), body); err != nil {
		return err
	}
	header, err := textproto.NewReader(s.reader).ReadMIMEHeader()
	if err != nil {
		return err
	}
	size, err := strconv.Atoi(header.Get("Content-Length"))
	if err != nil || size < 1 || size > 8<<20 {
		return fmt.Errorf("invalid jq-lsp response size %q", header.Get("Content-Length"))
	}
	buf := make([]byte, size)
	if _, err := io.ReadFull(s.reader, buf); err != nil {
		return err
	}
	var response struct {
		ID     int
		Method string
		Error  *struct{ Message string }
		Result json.RawMessage
	}
	if err := json.Unmarshal(buf, &response); err != nil {
		return err
	}
	if response.Error != nil {
		return fmt.Errorf("jq-lsp %s: %s", method, response.Error.Message)
	}
	if response.ID != id || (id == 0 && response.Method != "textDocument/publishDiagnostics") {
		return fmt.Errorf("unexpected jq-lsp reply to %s", method)
	}
	if result != nil {
		return json.Unmarshal(response.Result, result)
	}
	return nil
}
