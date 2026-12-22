package cli_test

import (
	"strings"
	"testing"

	"github.com/vitaliipsl/crappy/internal/client/cli"
)

func TestBrowserOpenerPrintsLoginURLWhenBrowserIsUnavailable(t *testing.T) {
	t.Setenv("PATH", t.TempDir())

	const address = "https://example.com/authorize?state=test"

	var output strings.Builder

	open := cli.BrowserOpener("work", &output)
	open(address)

	if !strings.Contains(output.String(), "work") || !strings.Contains(output.String(), address) {
		t.Fatalf("login instructions = %q", output.String())
	}
}

func TestBrowserOpenerOmitsIdentityTokenFromTerminal(t *testing.T) {
	t.Setenv("PATH", t.TempDir())

	var output strings.Builder
	cli.BrowserOpener("work", &output)("https://example.com/authorize?id_token_hint=private&state=test")

	if strings.Contains(output.String(), "private") || !strings.Contains(output.String(), "state=test") {
		t.Fatal("expected a usable fallback URL without the identity token")
	}
}
