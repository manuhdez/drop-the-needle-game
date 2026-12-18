package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadEnvFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, ".env")
	content := `# comment
SPOTIFY_CLIENT_ID=abc123
export SPOTIFY_CLIENT_SECRET="secret value"
QUOTED_SINGLE='single # kept'
UNQUOTED=plain # inline comment
EMPTY_VALUE=
OVERRIDE_ME=from-file
SPOTIFY_REDIRECT_URI=http://localhost:5173/api/auth/spotify/callback
`
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	t.Setenv("OVERRIDE_ME", "from-env")
	t.Setenv("EMPTY_VALUE", "")
	t.Setenv("SPOTIFY_CLIENT_ID", "")
	t.Setenv("SPOTIFY_CLIENT_SECRET", "")
	t.Setenv("QUOTED_SINGLE", "")
	t.Setenv("UNQUOTED", "")
	t.Setenv("SPOTIFY_REDIRECT_URI", "")

	loaded, err := loadEnvFile(path)
	if err != nil {
		t.Fatalf("loadEnvFile error: %v", err)
	}
	if !loaded {
		t.Fatal("expected file to be loaded")
	}
	checks := map[string]string{
		"SPOTIFY_CLIENT_ID":     "abc123",
		"SPOTIFY_CLIENT_SECRET": "secret value",
		"QUOTED_SINGLE":         "single # kept",
		"UNQUOTED":              "plain",
		"EMPTY_VALUE":           "",
		"OVERRIDE_ME":           "from-env",
		"SPOTIFY_REDIRECT_URI":  "http://localhost:5173/api/auth/spotify/callback",
	}
	for key, want := range checks {
		if got := os.Getenv(key); got != want {
			t.Errorf("%s = %q, want %q", key, got, want)
		}
	}
}

func TestLoadEnvFileMissingIsIgnored(t *testing.T) {
	loaded, err := loadEnvFile(filepath.Join(t.TempDir(), "missing.env"))
	if err != nil {
		t.Fatalf("expected missing file to be ignored, got %v", err)
	}
	if loaded {
		t.Fatal("missing file should not report loaded")
	}
}
