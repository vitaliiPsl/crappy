package oauth

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestCallbackFetchesAuthorizationCode(t *testing.T) {
	t.Parallel()

	callback, err := NewCallback(0, "/callback", func(url string) { visit(t, url) })
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = callback.Close() }()

	result, err := callback.Fetch(timeout(t), callback.URL()+"?code=code&state=state&iss=issuer")
	if err != nil || result.Get("code") != "code" || result.Get("state") != "state" || result.Get("iss") != "issuer" {
		t.Fatalf("authorization result = %+v, %v", result, err)
	}
}

func TestCallbackReportsDeniedAuthorization(t *testing.T) {
	t.Parallel()

	callback, err := NewCallback(0, "/callback", func(url string) { visit(t, url) })
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = callback.Close() }()

	args := callback.URL() + "?error=access_denied&error_description=User+declined"
	if _, err := callback.Fetch(timeout(t), args); err == nil || !strings.Contains(err.Error(), "User declined") {
		t.Fatalf("denied authorization = %v", err)
	}
}

func visit(t *testing.T, address string) {
	t.Helper()

	request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, address, nil)
	if err != nil {
		t.Error(err)

		return
	}

	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Error(err)

		return
	}

	_ = response.Body.Close()
}

func timeout(t *testing.T) context.Context {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	t.Cleanup(cancel)

	return ctx
}
