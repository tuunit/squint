package config

import (
	"path/filepath"
	"testing"

	"github.com/tuunit/squint/internal/theme"
)

// Every file in themes/ must load as a config and set every color of both
// palettes, so a theme never falls back to a built-in color by accident.
func TestThemeFiles(t *testing.T) {
	files, err := filepath.Glob("../../themes/*.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if len(files) == 0 {
		t.Fatal("no theme files found")
	}
	for _, file := range files {
		t.Run(filepath.Base(file), func(t *testing.T) {
			c, err := Load(file)
			if err != nil {
				t.Fatal(err)
			}
			for mode, colors := range map[string]map[string]string{"dark": c.Colors.Dark, "light": c.Colors.Light} {
				if _, err := theme.New(mode, colors); err != nil {
					t.Errorf("%s: %v", mode, err)
				}
				for name := range theme.Dark {
					if colors[name] == "" {
						t.Errorf("%s: %s is not set", mode, name)
					}
				}
			}
		})
	}
}
