// Package app sets the FujiNet up and runs the server, for the command line and
// for the screens of internal/tui.
package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"fujimagine/internal/builder"
	"fujimagine/internal/fujinet"
)

// Config is what setup learned and what the user chose.
type Config struct {
	FujiNet    string   `json:"fujinet"`            // address of its web page
	Password   string   `json:"password,omitempty"` // of that page, if it has one
	HostSlot   int      `json:"host_slot"`
	Address    string   `json:"address,omitempty"` // this computer, if not to be detected
	Agent      string   `json:"agent"`             // claude or codex
	Model      string   `json:"model,omitempty"`
	Projects   string   `json:"projects"`
	Emulator   string   `json:"emulator,omitempty"` // AltirraSDL, if not found by itself
	References []string `json:"references"`         // folders the agent may read
	Builder    string   `json:"builder,omitempty"`  // native or defoogi, if not to be chosen by itself
	Engine     string   `json:"engine,omitempty"`   // docker or podman, likewise
	Image      string   `json:"image,omitempty"`    // of defoogi, if not the usual one

	Before *Before `json:"before,omitempty"`
}

// Before is the FujiNet's state before setup, for restore.
type Before struct {
	Boot  fujinet.BootConfig `json:"boot"`
	Host  string             `json:"host"`
	Drive fujinet.Drive      `json:"drive"`
	OnSD  bool               `json:"on_sd"` // the frontend went to the SD card
}

// Dir is where the settings and the log are.
func Dir() (string, error) {
	if dir := os.Getenv("FUJIMAGINE_CONFIG"); dir != "" {
		return dir, nil
	}
	dir, err := os.UserConfigDir()
	return filepath.Join(dir, "fujimagine"), err
}

func configPath() (string, error) {
	dir, err := Dir()
	return filepath.Join(dir, "config.json"), err
}

// Load reads the settings, or returns the defaults.
func Load() (*Config, error) {
	path, err := configPath()
	if err != nil {
		return nil, err
	}
	c := &Config{}
	data, err := os.ReadFile(path)
	if err == nil {
		if err := json.Unmarshal(data, c); err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	if c.Projects == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil, err
		}
		c.Projects = filepath.Join(home, "Fujimagine")
	}
	return c, nil
}

// Save stores the settings.
func (c *Config) Save() error {
	path, err := configPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	// It can hold the FujiNet's password.
	return os.WriteFile(path, append(data, '\n'), 0o600)
}

// BuildImage is the container image to build in.
func (c *Config) BuildImage() string {
	if c.Image != "" {
		return c.Image
	}
	return builder.DefaultImage
}
