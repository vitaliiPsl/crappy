package oauth_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/vitaliipsl/crappy/internal/oauth"
)

func TestStoreKeepsCredentialsPrivate(t *testing.T) {
	t.Parallel()

	directory := filepath.Join(t.TempDir(), "credentials")
	store := oauth.NewStore[string](directory)

	if credential, err := store.Load("work"); credential != nil || err != nil {
		t.Fatalf("missing credential = %v, %v", credential, err)
	}

	if err := store.Save("work", "access"); err != nil {
		t.Fatal(err)
	}

	if err := store.Save("../personal", "other"); err != nil {
		t.Fatal(err)
	}

	loaded, err := store.Load("work")
	if err != nil || loaded == nil || *loaded != "access" {
		t.Fatalf("loaded credential = %v, %v", loaded, err)
	}

	entries, err := os.ReadDir(directory)
	if err != nil || len(entries) != 2 {
		t.Fatalf("credentials directory = %v, %v", entries, err)
	}

	for _, entry := range entries {
		if info, err := entry.Info(); err != nil || info.Mode().Perm() != 0o600 {
			t.Fatalf("credential file = %v, %v", info, err)
		}
	}

	if err := store.Delete("work"); err != nil {
		t.Fatal(err)
	}

	if credential, err := store.Load("work"); credential != nil || err != nil {
		t.Fatalf("deleted credential = %v, %v", credential, err)
	}
}
