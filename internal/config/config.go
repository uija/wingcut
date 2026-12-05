// Package config stores the application settings in the user's config
// directory.
package config

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

const appDir = "wingcut"

// Config holds the persistent application settings.
type Config struct {
	WindowWidth  int    `json:"window_width"`
	WindowHeight int    `json:"window_height"`
	Language     string `json:"language"`
	// LastFile is the surface opened at startup.
	LastFile string `json:"last_file"`
	// Machine is the ID of the active machine profile.
	Machine string `json:"machine"`

	path string
}

// Dir returns the application's config directory and creates it if needed.
func Dir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(base, appDir)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	return dir, nil
}

// Load reads the config from the application's config directory.
func Load() (*Config, error) {
	dir, err := Dir()
	if err != nil {
		return &Config{}, err
	}
	return LoadFile(filepath.Join(dir, "config.json"))
}

// LoadFile reads the config from path. A missing file yields an empty config
// that saves to path.
func LoadFile(path string) (*Config, error) {
	config := &Config{path: path}
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return config, nil
	}
	if err != nil {
		return config, err
	}
	if err := json.Unmarshal(data, config); err != nil {
		return &Config{path: path}, err
	}
	return config, nil
}

// Save writes the config to the file it was loaded from.
func (c *Config) Save() error {
	if c.path == "" {
		return errors.New("config has no file path")
	}
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(c.path, data, 0o600)
}
