# squint

Render Markdown in the terminal.

![Themes](themes.png)

```sh
squint README.md
curl -s https://example.com/notes.md | squint
squint -n CHANGELOG.md
```

squint reads Markdown from files or standard input and writes it to standard output: markup hidden, text wrapped to the terminal, tables drawn, code highlighted. Output longer than the terminal opens in a built-in pager. It does not watch or edit.

## Install

```sh
curl -fsSL https://raw.githubusercontent.com/tuunit/squint/main/install.sh | sh
```

Set `SQUINT_VERSION=v0.1.0` to pick a release and `SQUINT_INSTALL_DIR` to pick the directory.

**Homebrew:**

```sh
brew install tuunit/tap/squint
# or explicitly add it as trusted tap
brew tap tuunit/tap
brew trust kubara-io/tap
```

**Debian and Ubuntu:** download the `.deb` for your architecture from the [releases page](https://github.com/tuunit/squint/releases), then:

```sh
sudo dpkg -i squint_*_linux_amd64.deb
```

**From source:**

```sh
go install github.com/tuunit/squint@latest
```

## What it can draw

- Headings, bold, italic, strikethrough and inline code in color without their markers.
- Links as their label only clickable in terminals that support hyperlinks.
- Lists and task lists with wrapped text aligned under the start of the item.
- Block quotes with their `>` on every row.
- Tables as a grid that fills the width, columns aligned as the source says, long cells wrapped.
- Horizontal rules across the width.
- Fenced code blocks without their fences plus syntax highlighted.
- Line numbers of the source file in a frame, on request.
- A dark and a light theme with an optional painted background.

## Usage

```
squint [options] [file ...]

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
```

- With no file, or with `-` as a file squint reads standard input.
- Several files are rendered one after another.
- When the output is not a terminal, squint writes plain text with the same layout, 80 columns wide unless `--width` says otherwise. `--color always` keeps the colors, for example in front of `less -R`.
- `NO_COLOR` turns colors off.

### Pager

Output that does not fit the terminal is paged. Turn that off with `--paging=false` or `paging: false` in the config. Output that fits, or that goes to a pipe or a file, is never paged.

| Key | Action |
|:--|:--|
| `j` `k`, arrow down and up | one line down, up |
| `space` `b`, page down and up, `ctrl-f` `ctrl-b` | one page down, up |
| `d` `u` | half a page down, up |
| `g` `G`, home and end | start, end |
| `/` | search |
| `n`, `N` or `p` | next, previous match, shown at the top |
| `esc` | clear the search |
| `q` | quit |

Searches are regular expressions and ignore case unless the pattern has capitals. They look at one row at a time, so a phrase that wraps onto the next row is not found.

### Line numbers

`-n`, or `line_numbers: true` in the config, draws the output in a frame with line numbers. The numbers are those of the source file: lines that are not drawn, such as code fences, are skipped, and wrapped rows have none. The config setting applies only on a terminal; `-n` also numbers piped output.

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

# Page output that is longer than the terminal.
paging: true

# Frame the output and show the line numbers of the source file.
line_numbers: false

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

## Themes

[themes/](themes) holds ready-made palettes, each with a dark and a light variant:

| File | Dark | Light | Source | License |
|:--|:--|:--|:--|:--|
| [`opencode.yaml`](themes/opencode.yaml) | the built-in colors, written out in full | the same | [opencode](https://github.com/anomalyco/opencode) | [MIT](https://github.com/anomalyco/opencode/blob/HEAD/LICENSE) |
| [`gruvbox.yaml`](themes/gruvbox.yaml) | Gruvbox dark | Gruvbox light | [Gruvbox](https://github.com/morhetz/gruvbox) | [MIT](https://github.com/morhetz/gruvbox#license) |
| [`catppuccin.yaml`](themes/catppuccin.yaml) | Mocha | Latte | [Catppuccin](https://github.com/catppuccin/catppuccin) | [MIT](https://github.com/catppuccin/catppuccin/blob/HEAD/LICENSE) |
| [`tokyo-night.yaml`](themes/tokyo-night.yaml) | Night | Day | [tokyonight.nvim](https://github.com/folke/tokyonight.nvim) | [Apache-2.0](https://github.com/folke/tokyonight.nvim/blob/HEAD/LICENSE) |
| [`nord.yaml`](themes/nord.yaml) | Nord | unofficial, Nord has no light palette | [Nord](https://github.com/nordtheme/nord) | [MIT](https://github.com/nordtheme/nord/blob/HEAD/license) |
| [`dracula.yaml`](themes/dracula.yaml) | Dracula | Alucard | [Dracula](https://github.com/dracula/dracula-theme) | [MIT](https://github.com/dracula/dracula-theme/blob/HEAD/LICENSE) |
| [`rose-pine.yaml`](themes/rose-pine.yaml) | Rosé Pine | Dawn | [Rosé Pine](https://github.com/rose-pine/rose-pine-theme) | [MIT](https://github.com/rose-pine/rose-pine-theme/blob/HEAD/LICENSE) |
| [`solarized.yaml`](themes/solarized.yaml) | Solarized dark | Solarized light | [Solarized](https://github.com/altercation/solarized) | [MIT](https://github.com/altercation/solarized/blob/HEAD/LICENSE) |

The palettes belong to their authors. Each theme file carries the license text of its source at the top.

Try one without touching your config:

```sh
squint --config themes/gruvbox.yaml --background README.md
```

To keep it, copy its `colors` block into your `config.yaml`.

Every theme names its `background` color, but squint leaves your terminal's background alone unless you set `background: true` in the config or pass `--background`. The color then fills every row out to the content width. It is never painted when colors are off.

## Related

[nvim-markdown-viewer](https://github.com/tuunit/nvim-markdown-viewer) applies the same rendering rules and palettes inside Neovim.
