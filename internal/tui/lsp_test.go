package tui

import (
	"context"
	"errors"
	"strings"
	"testing"
)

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
