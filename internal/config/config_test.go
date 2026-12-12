package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadDefaultsWhenMissing(t *testing.T) {
	t.Setenv("JAPP_CONFIG_DIR", t.TempDir())
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.RepoURL != DefaultRepoURL {
		t.Errorf("RepoURL = %q, want %q", cfg.RepoURL, DefaultRepoURL)
	}
	if cfg.ClonePath == "" {
		t.Error("ClonePath is empty")
	}
}

func TestSaveLoadRoundTrip(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("JAPP_CONFIG_DIR", dir)
	want := &Config{RepoURL: "https://example.com/exercises", ClonePath: filepath.Join(dir, "clone")}
	if err := want.Save(); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "config.json")); err != nil {
		t.Fatalf("config.json not written: %v", err)
	}
	got, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if *got != *want {
		t.Errorf("Load = %+v, want %+v", got, want)
	}
}

func TestPartialConfigGetsDefaults(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("JAPP_CONFIG_DIR", dir)
	if err := os.WriteFile(filepath.Join(dir, "config.json"), []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.RepoURL != DefaultRepoURL || cfg.ClonePath == "" {
		t.Errorf("Load = %+v, want filled defaults", cfg)
	}
}

func TestCorruptConfig(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("JAPP_CONFIG_DIR", dir)
	if err := os.WriteFile(filepath.Join(dir, "config.json"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(); err == nil {
		t.Fatal("expected an error for corrupt config")
	}
}
