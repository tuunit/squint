# squint

Render Markdown in the terminal.

![Themes](themes.png)

```sh
squint README.md
curl -s https://example.com/notes.md | squint
squint CHANGELOG.md | less -R
```

squint reads Markdown from files or standard input and writes it to standard output: markup hidden, text wrapped to the terminal, tables drawn, code highlighted. It does not page, watch or edit.

## Install

**Install script** (Linux and macOS). Downloads the latest release, verifies its checksum and installs the binary into `/usr/local/bin` if writable, else `~/.local/bin`:

```sh
curl -fsSL https://raw.githubusercontent.com/tuunit/squint/main/install.sh | sh
```

Set `SQUINT_VERSION=v0.1.0` to pick a release and `SQUINT_INSTALL_DIR` to pick the directory.

**Homebrew:**

```sh
brew install tuunit/tap/squint
```

**Debian and Ubuntu:** download the `.deb` for your architecture from the [releases page](https://github.com/tuunit/squint/releases), then:

```sh
sudo dpkg -i squint_*_linux_amd64.deb
```

**From source:**

```sh
go install github.com/tuunit/squint@latest
```

## What it draws

- Headings, bold, italic, strikethrough and inline code in color, without their markers
- Links as their label only, clickable in terminals that support hyperlinks
- Lists and task lists, with wrapped text aligned under the start of the item
- Block quotes with their `>` on every row
- Tables as a grid that fills the width, columns aligned as the source says
- Horizontal rules across the width
- Fenced code blocks without their fences, syntax highlighted
- A dark and a light theme, with an optional painted background

## Usage

```
squint [options] [file ...]

  -w, --width N       wrap at N columns (default: the terminal width, capped
                      by max_width from the config)
      --theme NAME    auto, dark or light (default: from the config, else auto)
      --color WHEN    auto, always or never (default: auto)
      --background    paint the theme's background color (default: from the
                      config, else off); --background=false turns it off
      --config FILE   read this config file instead of the default
      --version       print the version
  -h, --help          print this help
```

- With no file, or with `-` as a file, squint reads standard input.
- Several files are rendered one after the other.
- When the output is not a terminal, squint writes plain text with the same layout, 80 columns wide unless `--width` says otherwise. `--color always` keeps the colors, for example in front of `less -R`.
- `NO_COLOR` turns colors off.

## Configuration

squint reads its `config.yaml` from the first of these that is set:

1. `$SQUINT_CONFIG_DIR`
2. `$XDG_CONFIG_HOME/squint`
3. `~/.config/squint`

The file is optional and so is every setting in it. [config.example.yaml](config.example.yaml) lists all options with their defaults:

```yaml
# auto, dark or light. auto reads COLORFGBG and falls back to dark.
theme: auto

# Paint the theme's background color behind the content.
background: false

# Widest the content may get, in columns. 0 uses the full terminal width.
max_width: 0

# Make link labels clickable (OSC 8).
hyperlinks: true

table:
  # Stretch tables to the content width.
  fill: true

# Palette overrides per theme: "#rrggbb" or an ANSI index (0-255).
colors:
  dark:
    md_heading: "#ff9e64"
```

Using ANSI indexes for every color makes squint follow your terminal's own color scheme.

An unknown setting or color name is an error, so a typo does not pass silently.

## Themes

[themes/](themes) holds ready-made palettes, each with a dark and a light variant:

| File | Dark | Light |
|:--|:--|:--|
| `opencode.yaml` | the built-in colors, written out in full | the same |
| `gruvbox.yaml` | Gruvbox dark | Gruvbox light |
| `catppuccin.yaml` | Mocha | Latte |
| `tokyo-night.yaml` | Night | Day |
| `nord.yaml` | Nord | unofficial, Nord has no light palette |
| `dracula.yaml` | Dracula | Alucard |
| `rose-pine.yaml` | Rosé Pine | Dawn |
| `solarized.yaml` | Solarized dark | Solarized light |

Try one without touching your config:

```sh
squint --config themes/gruvbox.yaml --background README.md
```

To keep it, copy its `colors` block into your `config.yaml`.

Every theme names its `background` color, but squint leaves your terminal's background alone unless you ask: set `background: true` in the config or pass `--background`. The color then fills every row out to the content width. It is never painted when colors are off.

## Development

`make help` lists every target. The common ones:

```sh
make check      # format, vet, lint and test: everything CI runs
make build      # build ./bin/squint
make snapshot   # build all release artifacts locally, without publishing
```

Pull requests run the same checks in CI: `go vet`, golangci-lint, shellcheck on the install script, the tests on Linux and macOS, and a full snapshot build that installs the Debian package.

## Releasing

```sh
git tag v0.1.0
git push origin v0.1.0
```

The release workflow runs the tests and then [GoReleaser](https://goreleaser.com), which publishes:

- archives for Linux, macOS and Windows on amd64 and arm64, with checksums
- Debian packages for amd64 and arm64
- a Homebrew cask, pushed to `tuunit/homebrew-tap`

## Related

[nvim-markdown-viewer](https://github.com/tuunit/nvim-markdown-viewer) applies the same rendering rules and palettes inside Neovim.
