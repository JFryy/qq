package tui

import (
	"bufio"
	"context"
	"errors"
	"strings"
	"testing"
	"testing/iotest"
)

func TestLSPRecoversAfterReadTimeout(t *testing.T) {
	s := startLSP()
	t.Cleanup(func() {
		if err := s.close(); err != nil {
			t.Error(err)
		}
	})
	var items []lspItem
	if err := s.lookup(t.Context(), "completion", "map", 3, &items); err != nil {
		t.Fatal(err)
	}
	// Interrupt the next document update while jq-lsp writes its reply.
	s.reader = bufio.NewReader(iotest.ErrReader(iotest.ErrTimeout))
	if err := s.lookup(t.Context(), "completion", "sel", 3, &items); !errors.Is(err, iotest.ErrTimeout) {
		t.Fatalf("expected a read timeout, got %v", err)
	}
	var hover struct{ Contents string }
	if err := s.lookup(t.Context(), "hover", "select(.)", 6, &hover); err != nil || !strings.Contains(hover.Contents, "select(") {
		t.Fatalf("hover after timeout: %q, %v", hover.Contents, err)
	}
	if err := s.lookup(t.Context(), "completion", "sel", 3, &items); err != nil || len(items) == 0 || !strings.HasPrefix(items[0].Label, "select(") {
		t.Fatalf("completion after timeout: %+v, %v", items, err)
	}
}

func TestLSPDocument(t *testing.T) {
	s := startLSP()
	t.Cleanup(func() {
		if err := s.close(); err != nil {
			t.Error(err)
		}
	})
	for _, tc := range []struct{ query, label string }{
		{".items[] | sel", "select("},
		{".items[] as $item | $it", "$item"},
		{"def deploy(x): x;\n\"🍎\" | dep", "deploy("},
	} {
		var items []lspItem
		if err := s.lookup(t.Context(), "completion", tc.query, len(tc.query), &items); err != nil {
			t.Fatal(err)
		}
		if len(items) == 0 || !strings.HasPrefix(items[0].Label, tc.label) {
			t.Fatalf("completion for %q: %+v", tc.query, items)
		}
	}
	var hover struct{ Contents string }
	query := ".items[] | select(.ready)"
	if err := s.lookup(t.Context(), "hover", query, strings.Index(query, "("), &hover); err != nil || !strings.Contains(hover.Contents, "select(") {
		t.Fatalf("hover: %q, %v", hover.Contents, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := s.lookup(ctx, "hover", query, 1, &hover); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled lookup: %v", err)
	}
}
