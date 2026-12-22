package chatgpt

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"path/filepath"
	"time"

	"github.com/google/uuid"

	"github.com/vitaliipsl/crappy/internal/oauth"

	"github.com/vitaliiPsl/crappy-adk/kit"
)

const (
	API     = "chatgpt"
	BaseURL = "https://api.openai.com/v1"

	refreshMargin = 5 * time.Minute
)

type Credentials struct {
	provider string
	store    *oauth.Store[registration]
	host     *oauth.Store[string]
}

func NewCredentials(provider, path string) *Credentials {
	return &Credentials{
		provider: provider,
		store:    oauth.NewStore[registration](path),
		host:     oauth.NewStore[string](filepath.Join(path, "chatgpt")),
	}
}

func (c *Credentials) Login(ctx context.Context, open func(string)) error {
	hostID, err := c.hostID()
	if err != nil {
		return err
	}

	saved, err := c.store.Load(c.provider)
	if err != nil {
		return err
	}

	if saved == nil {
		saved = &registration{}
	}

	err = saved.authorize(ctx, open, hostID)
	if errors.Is(err, errExpiredGrant) {
		err = saved.authorize(ctx, open, hostID)
	}

	if err != nil {
		return err
	}

	unlock, err := c.store.Lock(c.provider)
	if err != nil {
		return err
	}
	defer unlock()

	return c.saveGrant(saved)
}

func (c *Credentials) Logout(ctx context.Context) error {
	unlock, err := c.store.Lock(c.provider)
	if err != nil {
		return err
	}
	defer unlock()

	saved, err := c.store.Load(c.provider)
	if err != nil || saved == nil {
		return err
	}

	if saved.ClientID == "" || saved.Token == nil {
		return c.store.Delete(c.provider)
	}

	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	revokeErr := revoke(ctx, saved.ClientID, saved.Token.RefreshToken)
	if err := c.store.Delete(c.provider); err != nil {
		return errors.Join(err, revokeErr)
	}

	if revokeErr != nil {
		return fmt.Errorf("signed out locally, but remote revocation was not confirmed. Disconnect the app in ChatGPT settings: %w", revokeErr)
	}

	return nil
}

func (c *Credentials) Headers(ctx context.Context) (http.Header, error) {
	unlock, err := c.store.Lock(c.provider)
	if err != nil {
		return nil, err
	}
	defer unlock()

	saved, err := c.store.Load(c.provider)
	if err != nil {
		return nil, err
	}

	if saved == nil || saved.ClientID == "" || saved.Subject == "" || !saved.Token.authorized() {
		return nil, c.loginRequired()
	}

	if time.Until(saved.Token.Expiry) <= refreshMargin {
		if err := c.refresh(ctx, saved); err != nil {
			return nil, err
		}
	}

	return http.Header{"Authorization": {"Bearer " + saved.Token.AccessToken}}, nil
}

func (c *Credentials) hostID() (string, error) {
	unlock, err := c.host.Lock("host")
	if err != nil {
		return "", err
	}
	defer unlock()

	id, err := c.host.Load("host")
	if err != nil {
		return "", err
	}

	if id != nil {
		return *id, nil
	}

	value := uuid.New().URN()

	return value, c.host.Save("host", value)
}

func (c *Credentials) refresh(ctx context.Context, saved *registration) error {
	if saved.Token.RefreshToken == "" {
		return c.loginRequired()
	}

	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	next, err := requestToken(ctx, saved.ClientID, url.Values{
		"grant_type":    {"refresh_token"},
		"refresh_token": {saved.Token.RefreshToken},
	})
	if errors.Is(err, errExpiredGrant) {
		saved.Token = nil

		return errors.Join(c.loginRequired(), c.store.Save(c.provider, *saved))
	}

	if err != nil {
		return fmt.Errorf("refresh ChatGPT token: %w", err)
	}

	next.Scope = cmp.Or(next.Scope, saved.Token.Scope)
	next.RefreshToken = cmp.Or(next.RefreshToken, saved.Token.RefreshToken)
	next.IDToken = saved.Token.IDToken

	saved.Token = next

	return c.saveGrant(saved)
}

func (c *Credentials) saveGrant(saved *registration) error {
	saved.NeedsConsent = !saved.Token.authorized()
	if saved.NeedsConsent {
		saved.Token = nil
	}

	if err := c.store.Save(c.provider, *saved); err != nil {
		return err
	}

	if saved.NeedsConsent {
		return fmt.Errorf("%w: ChatGPT plan usage was not granted", kit.ErrAuthentication)
	}

	return nil
}

func (c *Credentials) loginRequired() error {
	return fmt.Errorf("%w: run crappy provider login %s", kit.ErrAuthentication, c.provider)
}
