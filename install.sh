#!/bin/sh
# Installs the latest squint release:
#
#   curl -fsSL https://raw.githubusercontent.com/tuunit/squint/main/install.sh | sh
#
# Settings, as environment variables:
#   SQUINT_VERSION      release to install, e.g. v0.1.0 (default: the latest)
#   SQUINT_INSTALL_DIR  where the binary goes (default: /usr/local/bin if
#                       writable, else ~/.local/bin)
set -eu

REPO="tuunit/squint"
# Where release assets are downloaded from; overridable for testing.
BASE_URL="${SQUINT_BASE_URL:-https://github.com/$REPO/releases}"

fail() {
	echo "install.sh: $*" >&2
	exit 1
}

need() {
	command -v "$1" >/dev/null 2>&1 || fail "$1 is required but not installed"
}

need curl
need tar
need uname

case "$(uname -s)" in
Linux) os=linux ;;
Darwin) os=darwin ;;
*) fail "unsupported operating system $(uname -s); see https://github.com/$REPO/releases" ;;
esac

case "$(uname -m)" in
x86_64 | amd64) arch=amd64 ;;
arm64 | aarch64) arch=arm64 ;;
*) fail "unsupported architecture $(uname -m); see https://github.com/$REPO/releases" ;;
esac

version="${SQUINT_VERSION:-}"
if [ -z "$version" ]; then
	# The "latest" page redirects to the newest tag; the tag is the last path segment.
	latest="$(curl -fsSLI -o /dev/null -w '%{url_effective}' "$BASE_URL/latest")" ||
		fail "could not find the latest release"
	version="${latest##*/}"
	case "$version" in
	v[0-9]*) ;;
	*) fail "could not find the latest release (no releases published yet?)" ;;
	esac
fi

archive="squint_${version#v}_${os}_${arch}.tar.gz"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT INT TERM

echo "Downloading squint $version for $os/$arch"
curl -fsSL -o "$tmp/$archive" "$BASE_URL/download/$version/$archive" ||
	fail "could not download $archive"
curl -fsSL -o "$tmp/checksums.txt" "$BASE_URL/download/$version/checksums.txt" ||
	fail "could not download checksums.txt"

expected="$(awk -v name="$archive" '$2 == name { print $1 }' "$tmp/checksums.txt")"
[ -n "$expected" ] || fail "checksums.txt has no entry for $archive"
if command -v sha256sum >/dev/null 2>&1; then
	actual="$(sha256sum "$tmp/$archive" | awk '{ print $1 }')"
elif command -v shasum >/dev/null 2>&1; then
	actual="$(shasum -a 256 "$tmp/$archive" | awk '{ print $1 }')"
else
	fail "sha256sum or shasum is required to verify the download"
fi
[ "$expected" = "$actual" ] || fail "checksum mismatch for $archive: expected $expected, got $actual"

tar -xzf "$tmp/$archive" -C "$tmp" squint

dir="${SQUINT_INSTALL_DIR:-}"
if [ -z "$dir" ]; then
	if [ -w /usr/local/bin ]; then
		dir=/usr/local/bin
	else
		dir="$HOME/.local/bin"
	fi
fi
mkdir -p "$dir"
install -m 0755 "$tmp/squint" "$dir/squint"
echo "Installed $dir/squint"

case ":$PATH:" in
*":$dir:"*) ;;
*) echo "Note: $dir is not on your PATH." ;;
esac
