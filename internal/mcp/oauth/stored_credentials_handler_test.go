package oauth_test

import (
	"errors"
	"io"
	"net/http"
	"testing"

	"golang.org/x/oauth2"

	"github.com/vitaliipsl/crappy/internal/mcp"
	"github.com/vitaliipsl/crappy/internal/mcp/oauth"
)

func TestStoredCredentialsHandlerUsesExistingTokens(t *testing.T) {
	t.Parallel()

	source := oauth2.StaticTokenSource(&oauth2.Token{AccessToken: "access"})
	handler := oauth.NewStoredCredentialsHandler(source)

	tokens, err := handler.TokenSource(t.Context())
	if err != nil || tokens != source {
		t.Fatalf("token source = %v, %v", tokens, err)
	}
}

func TestStoredCredentialsHandlerClosesUnauthorizedResponse(t *testing.T) {
	t.Parallel()

	body, writer := io.Pipe()
	_ = writer.Close()

	response := &http.Response{StatusCode: http.StatusUnauthorized, Body: body}

	handler := oauth.NewStoredCredentialsHandler(nil)
	if err := handler.Authorize(t.Context(), nil, response); !errors.Is(err, mcp.ErrAuthorizationRequired) {
		t.Fatalf("authorize = %v, want authorization required", err)
	}

	if _, err := body.Read(nil); !errors.Is(err, io.ErrClosedPipe) {
		t.Fatalf("response body = %v, want closed pipe", err)
	}
}
