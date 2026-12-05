package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestMissingFileGivesEmptyConfig(t *testing.T) {
	config, err := LoadFile(filepath.Join(t.TempDir(), "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	if config.WindowWidth != 0 || config.Language != "" {
		t.Fatalf("unexpected config %+v", config)
	}
}

func TestSaveAndLoad(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	config, err := LoadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	config.WindowWidth = 1200
	config.WindowHeight = 800
	config.Language = "de"
	if err := config.Save(); err != nil {
		t.Fatal(err)
	}
	loaded, err := LoadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.WindowWidth != 1200 || loaded.WindowHeight != 800 || loaded.Language != "de" {
		t.Fatalf("unexpected config %+v", loaded)
	}
}

func TestInvalidFileReportsError(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	config, err := LoadFile(path)
	if err == nil {
		t.Fatal("expected error")
	}
	if err := config.Save(); err != nil {
		t.Fatalf("config from invalid file cannot be saved: %v", err)
	}
}
