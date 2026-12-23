package client_test

import (
	"strings"
	"testing"

	"github.com/vitaliipsl/crappy/internal/client"
)

func TestSessionTitle(t *testing.T) {
	t.Parallel()

	text := " Review\n  " + strings.Repeat("界", client.SessionTitleLimit)

	want := "Review " + strings.Repeat("界", client.SessionTitleLimit-len("Review ")-1) + "…"
	if got := client.SessionTitle(text); got != want {
		t.Fatalf("title = %q, want %q", got, want)
	}
}
