// Package config loads squint's settings.
package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"go.yaml.in/yaml/v4"
)

// Config is the content of config.yaml. Every field has a working zero value
// or a default set by Default.
type Config struct {
	// Theme is "auto", "dark" or "light".
	Theme string `yaml:"theme"`
	// Background paints the theme's background color behind the content.
	Background bool `yaml:"background"`
	// Paging shows output longer than the terminal in the built-in pager.
	Paging bool `yaml:"paging"`
	// LineNumbers frames the output and numbers its lines, on a terminal.
	LineNumbers bool `yaml:"line_numbers"`
	// MaxWidth caps the content width in columns. 0 means the terminal width.
	MaxWidth int `yaml:"max_width"`
	// Hyperlinks makes link labels clickable (OSC 8) when writing to a terminal.
	Hyperlinks bool `yaml:"hyperlinks"`
	Table      struct {
		// Fill stretches tables to the content width.
		Fill bool `yaml:"fill"`
	} `yaml:"table"`
	// Colors overrides palette entries per theme.
	Colors struct {
		Dark  map[string]string `yaml:"dark"`
		Light map[string]string `yaml:"light"`
	} `yaml:"colors"`
}

// Default returns the settings used when no config file says otherwise.
func Default() Config {
	var c Config
	c.Theme = "auto"
	c.Paging = true
	c.Hyperlinks = true
	c.Table.Fill = true
	return c
}

// Dir is the directory squint keeps its configuration in: $SQUINT_CONFIG_DIR,
// else $XDG_CONFIG_HOME/squint, else ~/.config/squint.
func Dir() (string, error) {
	if dir := os.Getenv("SQUINT_CONFIG_DIR"); dir != "" {
		return dir, nil
	}
	if dir := os.Getenv("XDG_CONFIG_HOME"); dir != "" {
		return filepath.Join(dir, "squint"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".config", "squint"), nil
}

// Load reads the config file at path. An empty path means config.yaml in Dir,
// which may be missing; a path given explicitly must exist.
func Load(path string) (Config, error) {
	c := Default()
	explicit := path != ""
	if !explicit {
		dir, err := Dir()
		if err != nil {
			return c, nil
		}
		path = filepath.Join(dir, "config.yaml")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if !explicit && errors.Is(err, fs.ErrNotExist) {
			return c, nil
		}
		return c, err
	}
	// Unknown settings are errors: a typo should not pass silently.
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	decoder.KnownFields(true)
	if err := decoder.Decode(&c); err != nil && !errors.Is(err, io.EOF) {
		return c, fmt.Errorf("%s: %w", path, err)
	}
	switch c.Theme {
	case "auto", "dark", "light":
	default:
		return c, fmt.Errorf("%s: theme must be auto, dark or light, not %q", path, c.Theme)
	}
	if c.MaxWidth < 0 {
		return c, fmt.Errorf("%s: max_width must not be negative", path)
	}
	return c, nil
}
