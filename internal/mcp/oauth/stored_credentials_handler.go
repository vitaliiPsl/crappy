package oauth

import (
	"context"
	"net/http"

	"golang.org/x/oauth2"

	"github.com/vitaliipsl/crappy/internal/mcp"
)

type StoredCredentialsHandler struct {
	tokens oauth2.TokenSource
}

func NewStoredCredentialsHandler(tokens oauth2.TokenSource) *StoredCredentialsHandler {
	return &StoredCredentialsHandler{tokens: tokens}
}

func (h *StoredCredentialsHandler) TokenSource(context.Context) (oauth2.TokenSource, error) {
	return h.tokens, nil
}

func (h *StoredCredentialsHandler) Authorize(_ context.Context, _ *http.Request, response *http.Response) error {
	_ = response.Body.Close()

	return mcp.ErrAuthorizationRequired
}
