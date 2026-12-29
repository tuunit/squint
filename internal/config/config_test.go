package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func write(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLoad(t *testing.T) {
	c, err := Load(write(t, "theme: light\npaging: false\nline_numbers: true\nmax_width: 100\ntable:\n  fill: false\ncolors:\n  light:\n    md_heading: \"#ff0000\"\n"))
	if err != nil {
		t.Fatal(err)
	}
	if c.Theme != "light" || c.Paging || !c.LineNumbers || c.MaxWidth != 100 || c.Table.Fill || c.Colors.Light["md_heading"] != "#ff0000" {
		t.Errorf("unexpected config: %+v", c)
	}
	if !c.Hyperlinks {
		t.Error("a setting the file leaves out lost its default")
	}
}

func TestLoadDefaultPath(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("SQUINT_CONFIG_DIR", dir)
	if c, err := Load(""); err != nil || c.Theme != "auto" || !c.Paging || c.LineNumbers {
		t.Errorf("missing default config: got %+v, %v", c, err)
	}
	if err := os.WriteFile(filepath.Join(dir, "config.yaml"), []byte("theme: dark\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if c, err := Load(""); err != nil || c.Theme != "dark" {
		t.Errorf("default config: got %+v, %v", c, err)
	}
}

func TestLoadErrors(t *testing.T) {
	for name, content := range map[string]string{
		"unknown setting": "them: dark\n",
		"bad theme":       "theme: blue\n",
		"negative width":  "max_width: -1\n",
	} {
		if _, err := Load(write(t, content)); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	if _, err := Load(filepath.Join(t.TempDir(), "missing.yaml")); err == nil || !strings.Contains(err.Error(), "missing.yaml") {
		t.Errorf("explicit missing file: %v", err)
	}
}
