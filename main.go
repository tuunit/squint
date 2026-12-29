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
	"github.com/tuunit/squint/internal/pager"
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
  -n, --line-numbers  frame the output and number its lines (default: from the
                      config, else off); --line-numbers=false turns it off
      --paging        page output longer than the terminal (default: from the
                      config, else on); --paging=false turns it off
      --theme NAME    auto, dark or light (default: from the config, else auto)
      --color WHEN    auto, always or never (default: auto)
      --background    paint the theme's background color (default: from the
                      config, else off); --background=false turns it off
      --config FILE   read this config file instead of the default
      --version       print the version
  -h, --help          print this help

Pager keys:
  j, k, arrows        one line down, up
  space, b            one page down, up (also page keys, ctrl-f, ctrl-b)
  d, u                half a page down, up
  g, G                start, end
  /pattern            search (regular expression; ignores case unless the
                      pattern has capitals)
  n, N or p           next, previous match, shown at the top
  q                   quit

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
		paging      bool
		lineNumbers bool
		showVersion bool
		help        bool
	)
	flags.IntVar(&width, "w", 0, "")
	flags.IntVar(&width, "width", 0, "")
	flags.StringVar(&themeName, "theme", "", "")
	flags.StringVar(&color, "color", "auto", "")
	flags.StringVar(&configPath, "config", "", "")
	flags.BoolVar(&background, "background", false, "")
	flags.BoolVar(&paging, "paging", true, "")
	flags.BoolVar(&lineNumbers, "n", false, "")
	flags.BoolVar(&lineNumbers, "line-numbers", false, "")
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
	tty := term.IsTerminal(int(stdout.Fd()))
	// A flag wins over the config only when it was given.
	given := map[string]bool{}
	flags.Visit(func(f *flag.Flag) { given[f.Name] = true })
	if !given["background"] {
		background = cfg.Background
	}
	if !given["paging"] {
		paging = cfg.Paging
	}
	if !given["n"] && !given["line-numbers"] {
		// Piped output stays clean unless numbers were asked for right there.
		lineNumbers = cfg.LineNumbers && tty
	}
	if themeName != "auto" && themeName != "dark" && themeName != "light" {
		return fmt.Errorf("--theme must be auto, dark or light, not %q", themeName)
	}
	if width < 0 {
		return fmt.Errorf("--width must not be negative")
	}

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

	docs, err := read(files, stdin)
	if err != nil {
		return err
	}

	// draw renders everything for a terminal of the given width, 0 when there is
	// none. With fold no row is wider than that.
	draw := func(columns int, fold bool) []render.Row {
		opts := render.Options{
			Width:       width,
			Theme:       th,
			Color:       useColor,
			Background:  background,
			Hyperlinks:  cfg.Hyperlinks && tty,
			FillTables:  cfg.Table.Fill,
			LineNumbers: lineNumbers,
		}
		if opts.Width == 0 {
			opts.Width = 80
			if columns > 0 {
				opts.Width = columns
			}
			if cfg.MaxWidth > 0 {
				opts.Width = min(opts.Width, cfg.MaxWidth)
			}
		}
		if fold {
			opts.Fold = columns
		}
		var rows []render.Row
		for i, doc := range docs {
			if i > 0 && !lineNumbers {
				rows = append(rows, render.Separator(opts))
			}
			opts.Name, opts.BaseDir = doc.name, doc.dir
			rows = append(rows, render.Render(doc.src, opts)...)
		}
		return rows
	}

	columns, height := 0, 0
	if tty {
		if w, h, err := term.GetSize(int(stdout.Fd())); err == nil {
			columns, height = w, h
		}
	}
	if paging && columns > 0 && height > 1 && os.Getenv("TERM") != "dumb" {
		// The shell's prompt needs a row too.
		if rows := draw(columns, true); len(rows) >= height {
			keys, err := pager.Keyboard(stdin)
			if err == nil {
				defer func() { _ = keys.Close() }()
				return pager.Run(keys, stdout, func(columns int) []render.Row { return draw(columns, true) })
			}
			// Without a keyboard there is no paging: write it all out.
		}
	}

	// Outside the pager long code stays in one piece, so that it can be copied,
	// unless folding is what keeps it inside the frame.
	var out bytes.Buffer
	for _, row := range draw(columns, lineNumbers) {
		out.WriteString(row.Gutter)
		out.WriteString(row.Text)
		out.WriteByte('\n')
	}
	_, err = stdout.Write(out.Bytes())
	return err
}

// document is one input.
type document struct {
	name string
	dir  string // what relative links are relative to; may be empty
	src  []byte
}

// read loads the named files; "-" is standard input.
func read(files []string, stdin io.Reader) ([]document, error) {
	var docs []document
	for _, name := range files {
		doc := document{name: name}
		var err error
		if name == "-" {
			doc.name = "STDIN"
			doc.src, err = io.ReadAll(stdin)
			if cwd, cwdErr := os.Getwd(); cwdErr == nil {
				doc.dir = cwd
			}
		} else {
			doc.src, err = os.ReadFile(name)
			if abs, absErr := filepath.Abs(name); absErr == nil {
				doc.dir = filepath.Dir(abs)
			}
		}
		if err != nil {
			return nil, err
		}
		docs = append(docs, doc)
	}
	return docs, nil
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
