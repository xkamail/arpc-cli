#!/bin/sh
# Install arpc from the GitHub releases of xkamail/arpc-cli.
#
#   ARPC_VERSION      release tag, e.g. v0.1.0 (default: latest)
#   ARPC_INSTALL_DIR  target directory (default: ~/.local/bin)
set -eu

die() {
	echo "install arpc: $*" >&2
	exit 1
}

# A function, so a partly downloaded script does nothing.
main() {
	repo=https://github.com/xkamail/arpc-cli
	dir=${ARPC_INSTALL_DIR:-$HOME/.local/bin}

	os=$(uname -s | tr '[:upper:]' '[:lower:]')
	case $os in
	darwin | linux) ;;
	*) die "unsupported OS: $os" ;;
	esac
	arch=$(uname -m)
	case $arch in
	x86_64 | amd64) arch=amd64 ;;
	arm64 | aarch64) arch=arm64 ;;
	*) die "unsupported architecture: $arch" ;;
	esac

	if [ -n "${ARPC_VERSION:-}" ]; then
		url=$repo/releases/download/$ARPC_VERSION
	else
		url=$repo/releases/latest/download
	fi
	asset=arpc_${os}_${arch}.tar.gz

	tmp=$(mktemp -d)
	trap 'rm -rf "$tmp"' EXIT
	curl -fsSL -o "$tmp/$asset" "$url/$asset" || die "download failed: $url/$asset"
	curl -fsSL -o "$tmp/checksums.txt" "$url/checksums.txt" || die "download failed: $url/checksums.txt"

	if command -v sha256sum >/dev/null; then
		actual=$(sha256sum "$tmp/$asset")
	else
		actual=$(shasum -a 256 "$tmp/$asset")
	fi
	expected=$(awk -v f="$asset" '$2 == f { print $1 }' "$tmp/checksums.txt")
	[ "${actual%% *}" = "$expected" ] || die "checksum mismatch for $asset"

	tar -xzf "$tmp/$asset" -C "$tmp" arpc
	mkdir -p "$dir"
	# Rename into place: macOS can kill a binary that is overwritten in place.
	install -m 755 "$tmp/arpc" "$dir/.arpc.new"
	mv -f "$dir/.arpc.new" "$dir/arpc"

	echo "installed $("$dir/arpc" --version) to $dir/arpc"
	case ":$PATH:" in
	*":$dir:"*) ;;
	*) echo "add it to your PATH: export PATH=\"$dir:\$PATH\"" ;;
	esac
}

main
