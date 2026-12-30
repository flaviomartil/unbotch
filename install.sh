#!/bin/sh
# Installs unbotch on macOS or Linux from the latest GitHub release, after checking the
# download against the release's SHA256SUMS.
#
#   curl -fsSL https://raw.githubusercontent.com/pritam-ago/unbotch/main/install.sh | sh
#
# It installs to ~/.local/bin. With --global (sh -s -- --global) it installs to /usr/local/bin,
# asking for your password through sudo when that folder isn't writable. UNBOTCH_VERSION=v0.9.0
# picks a version; UNBOTCH_INSTALL_DIR picks the folder. On Windows, use Scoop (see the README).
set -eu

repo=pritam-ago/unbotch
dir=${UNBOTCH_INSTALL_DIR:-"$HOME/.local/bin"}
case "${1:-}" in
"") ;;
--global) dir=/usr/local/bin ;;
*)
	echo "usage: install.sh [--global]" >&2
	exit 2
	;;
esac

say() { printf '%s\n' "$*"; }
die() {
	printf 'unbotch install: %s\n' "$*" >&2
	exit 1
}

command -v curl >/dev/null 2>&1 || die "needs curl"
command -v tar >/dev/null 2>&1 || die "needs tar"

case "$(uname -s)" in
Linux) os=linux ;;
Darwin) os=darwin ;;
*) die "this script is for macOS and Linux. On Windows, install with Scoop: https://github.com/$repo#install" ;;
esac
case "$(uname -m)" in
x86_64 | amd64) arch=amd64 ;;
arm64 | aarch64) arch=arm64 ;;
*) die "no download for $(uname -m). With Go 1.22+: go install github.com/$repo@latest" ;;
esac

tag=${UNBOTCH_VERSION:-}
if [ -z "$tag" ]; then
	# github.com/<repo>/releases/latest redirects to .../releases/tag/<latest tag>.
	url=$(curl -fsSLI -o /dev/null -w '%{url_effective}' "https://github.com/$repo/releases/latest") ||
		die "couldn't reach GitHub to find the latest release"
	tag=${url##*/}
fi
case "$tag" in
v[0-9]*) ;;
*) die "couldn't tell the latest version (got '$tag')" ;;
esac

name=unbotch-$tag-$os-$arch
base=https://github.com/$repo/releases/download/$tag
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT INT TERM

say "Downloading unbotch $tag for $os-$arch"
curl -fsSL -o "$tmp/$name.tar.gz" "$base/$name.tar.gz" || die "download failed: $base/$name.tar.gz"
curl -fsSL -o "$tmp/SHA256SUMS" "$base/SHA256SUMS" || die "download failed: $base/SHA256SUMS"

want=$(awk -v f="$name.tar.gz" '$2 == f || $2 == "*" f { print $1 }' "$tmp/SHA256SUMS")
[ -n "$want" ] || die "$name.tar.gz isn't listed in SHA256SUMS"
if command -v sha256sum >/dev/null 2>&1; then
	got=$(sha256sum "$tmp/$name.tar.gz" | awk '{ print $1 }')
elif command -v shasum >/dev/null 2>&1; then
	got=$(shasum -a 256 "$tmp/$name.tar.gz" | awk '{ print $1 }')
else
	die "needs sha256sum or shasum to check the download"
fi
[ "$got" = "$want" ] || die "checksum mismatch for $name.tar.gz: the download isn't the released file"

tar -xzf "$tmp/$name.tar.gz" -C "$tmp"
[ -f "$tmp/$name/unbotch" ] || die "the archive has no unbotch in $name/"

if mkdir -p "$dir" 2>/dev/null && [ -w "$dir" ]; then
	cp "$tmp/$name/unbotch" "$dir/unbotch"
	chmod 755 "$dir/unbotch"
elif [ "${1:-}" = --global ]; then
	say "Installing to $dir needs sudo"
	sudo mkdir -p "$dir"
	sudo cp "$tmp/$name/unbotch" "$dir/unbotch"
	sudo chmod 755 "$dir/unbotch"
else
	die "can't write to $dir. Set UNBOTCH_INSTALL_DIR, or run with --global"
fi

say "Installed $("$dir/unbotch" -v) to $dir/unbotch"
case ":$PATH:" in
*":$dir:"*) say "Try it: unbotch -h" ;;
*)
	say "$dir isn't on your PATH yet. Add this line to ~/.zshrc or ~/.bashrc, then open a new terminal:"
	say "  export PATH=\"$dir:\$PATH\""
	;;
esac
