package main

import (
	"context"
	"fmt"
	"io"
	"slices"

	"github.com/vitaliipsl/crappy/internal/client/cli"
	"github.com/vitaliipsl/crappy/internal/model"
	"github.com/vitaliipsl/crappy/internal/settings"
)

func loginProvider(ctx context.Context, config settings.Settings, name string, output io.Writer) error {
	credentials, err := providerCredentials(config, name)
	if err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(ctx, loginTimeout)
	defer cancel()

	if err := credentials.Login(ctx, cli.BrowserOpener(name, output)); err != nil {
		return fmt.Errorf("sign in to %s: %w", name, err)
	}

	_, err = fmt.Fprintf(output, "Signed in to %s.\n", name)

	return err
}

func logoutProvider(ctx context.Context, config settings.Settings, name string, output io.Writer) error {
	credentials, err := providerCredentials(config, name)
	if err != nil {
		return err
	}

	if err := credentials.Logout(ctx); err != nil {
		return fmt.Errorf("sign out of %s: %w", name, err)
	}

	_, err = fmt.Fprintf(output, "Signed out of %s.\n", name)

	return err
}

func providerCredentials(config settings.Settings, name string) (model.OAuthCredentials, error) {
	index := slices.IndexFunc(config.Providers, func(provider model.Provider) bool { return provider.ID == name })
	if index < 0 {
		return nil, fmt.Errorf("model provider %q is not configured", name)
	}

	auth, err := model.ResolveOAuth(config.Providers[index], config.CredentialsPath)
	if err != nil {
		return nil, fmt.Errorf("provider %q: %w", name, err)
	}

	return auth.Credentials, nil
}
