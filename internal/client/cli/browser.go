package cli

import (
	"fmt"
	"io"
	"net/url"
	"os/exec"
	"runtime"
)

func BrowserOpener(name string, output io.Writer) func(string) {
	command := "xdg-open"
	if runtime.GOOS == "darwin" {
		command = "open"
	}

	return func(address string) {
		_, _ = fmt.Fprintf(output, "Opening the browser to authorize %s. If it does not open, visit:\n%s\n", name, fallbackURL(address))

		cmd := exec.Command(command, address)
		if err := cmd.Start(); err == nil {
			go func() { _ = cmd.Wait() }()
		}
	}
}

func fallbackURL(address string) string {
	parsed, err := url.Parse(address)
	if err != nil {
		return ""
	}

	query := parsed.Query()
	if !query.Has("id_token_hint") {
		return address
	}

	query.Del("id_token_hint")
	parsed.RawQuery = query.Encode()

	return parsed.String()
}
