// squint renders Markdown in the terminal.
package main

import (
	"bytes"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/term"

	"github.com/tuunit/squint/internal/config"
	"github.com/tuunit/squint/internal/render"
	"github.com/tuunit/squint/internal/theme"
)

// version is set at build time.
var version = "dev"

const usage = `Usage: squint [options] [file ...]

Render Markdown in the terminal. Reads standard input when no file is given
or a file is "-".

Options:
  -w, --width N       wrap at N columns (default: the terminal width, capped
                      by max_width from the config)
      --theme NAME    auto, dark or light (default: from the config, else auto)
      --color WHEN    auto, always or never (default: auto)
      --background    paint the theme's background color (default: from the
                      config, else off); --background=false turns it off
      --config FILE   read this config file instead of the default
      --version       print the version
  -h, --help          print this help

Config: $XDG_CONFIG_HOME/squint/config.yaml, else ~/.config/squint/config.yaml.
`

func main() {
	if err := run(os.Args[1:], os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "squint:", err)
		os.Exit(1)
	}
}

func run(args []string, stdin *os.File, stdout *os.File) error {
	flags := flag.NewFlagSet("squint", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	var (
		width       int
		themeName   string
		color       string
		configPath  string
		background  bool
		showVersion bool
		help        bool
	)
	flags.IntVar(&width, "w", 0, "")
	flags.IntVar(&width, "width", 0, "")
	flags.StringVar(&themeName, "theme", "", "")
	flags.StringVar(&color, "color", "auto", "")
	flags.StringVar(&configPath, "config", "", "")
	flags.BoolVar(&background, "background", false, "")
	flags.BoolVar(&showVersion, "version", false, "")
	flags.BoolVar(&help, "h", false, "")
	flags.BoolVar(&help, "help", false, "")
	if err := flags.Parse(args); err != nil {
		return fmt.Errorf("%w (see squint --help)", err)
	}
	if help {
		_, err := fmt.Fprint(stdout, usage)
		return err
	}
	if showVersion {
		_, err := fmt.Fprintln(stdout, "squint", version)
		return err
	}

	cfg, err := config.Load(configPath)
	if err != nil {
		return err
	}
	if themeName == "" {
		themeName = cfg.Theme
	}
	// The flag wins over the config only when it was given.
	backgroundSet := false
	flags.Visit(func(f *flag.Flag) { backgroundSet = backgroundSet || f.Name == "background" })
	if !backgroundSet {
		background = cfg.Background
	}
	if themeName != "auto" && themeName != "dark" && themeName != "light" {
		return fmt.Errorf("--theme must be auto, dark or light, not %q", themeName)
	}
	if width < 0 {
		return fmt.Errorf("--width must not be negative")
	}

	tty := term.IsTerminal(int(stdout.Fd()))
	var useColor bool
	switch color {
	case "always":
		useColor = true
	case "never":
		useColor = false
	case "auto":
		useColor = tty && os.Getenv("NO_COLOR") == ""
	default:
		return fmt.Errorf("--color must be auto, always or never, not %q", color)
	}

	if width == 0 {
		width = 80
		if tty {
			if columns, _, err := term.GetSize(int(stdout.Fd())); err == nil && columns > 0 {
				width = columns
			}
		}
		if cfg.MaxWidth > 0 && cfg.MaxWidth < width {
			width = cfg.MaxWidth
		}
	}

	if themeName == "auto" {
		themeName = detectTheme()
	}
	overrides := cfg.Colors.Dark
	if themeName == "light" {
		overrides = cfg.Colors.Light
	}
	th, err := theme.New(themeName, overrides)
	if err != nil {
		return fmt.Errorf("config: %w", err)
	}

	files := flags.Args()
	if len(files) == 0 {
		if term.IsTerminal(int(stdin.Fd())) {
			return fmt.Errorf("no input: name a file or pipe Markdown in (see squint --help)")
		}
		files = []string{"-"}
	}

	opts := render.Options{
		Width:      width,
		Theme:      th,
		Color:      useColor,
		Background: background,
		Hyperlinks: cfg.Hyperlinks && tty,
		FillTables: cfg.Table.Fill,
	}
	var out bytes.Buffer
	for i, name := range files {
		var src []byte
		opts.BaseDir = ""
		if name == "-" {
			src, err = io.ReadAll(stdin)
			if cwd, cwdErr := os.Getwd(); cwdErr == nil {
				opts.BaseDir = cwd
			}
		} else {
			src, err = os.ReadFile(name)
			if abs, absErr := filepath.Abs(name); absErr == nil {
				opts.BaseDir = filepath.Dir(abs)
			}
		}
		if err != nil {
			return err
		}
		if i > 0 {
			out.Write(render.Separator(opts))
		}
		out.Write(render.Render(src, opts))
	}
	_, err = stdout.Write(out.Bytes())
	return err
}

// detectTheme guesses whether the terminal is light or dark from COLORFGBG
// ("foreground;background" as ANSI indexes), which many terminals set. Dark
// when it cannot tell.
func detectTheme() string {
	parts := strings.Split(os.Getenv("COLORFGBG"), ";")
	switch parts[len(parts)-1] {
	case "7", "15":
		return "light"
	}
	return "dark"
}
