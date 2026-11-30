#!/bin/sh
# Puts the git that ships with the app, dugite-native, where the build
# takes the resources of a platform from: resources/<system>-<arch>/git.
#
#   sh scripts/git.sh                  for this computer
#   sh scripts/git.sh windows-amd64    for another platform
#
# The version is one place: here. THIRD-PARTY.md names it too.
set -eu

VERSION=v2.56.1
BUILD=238326e
BASE=https://github.com/desktop/dugite-native/releases/download/$VERSION/dugite-native-$VERSION-$BUILD

platform=${1:-}
if [ -z "$platform" ]; then
	case "$(uname -s)" in
	Darwin) os=darwin ;;
	Linux) os=linux ;;
	*) os=windows ;;
	esac
	case "$(uname -m)" in
	arm64 | aarch64 | ARM64) arch=arm64 ;;
	*) arch=amd64 ;;
	esac
	platform=$os-$arch
fi

case "$platform" in
darwin-arm64) name=macOS-arm64 ;;
darwin-amd64) name=macOS-x64 ;;
linux-amd64) name=ubuntu-x64 ;;
linux-arm64) name=ubuntu-arm64 ;;
windows-amd64) name=windows-x64 ;;
windows-arm64) name=windows-arm64 ;;
*)
	echo "no git for $platform" >&2
	exit 1
	;;
esac

# Relative paths throughout: tar on Windows reads "D:\..." wrongly.
cd "$(dirname "$0")/.."
dir=resources/$platform/git
mark=$dir/.version
if [ -f "$mark" ] && [ "$(cat "$mark")" = "$VERSION-$BUILD" ]; then
	echo "$dir is $VERSION already"
	exit 0
fi

tmp=.local/git-$platform
mkdir -p .local
[ ! -e "$tmp" ] || mv "$tmp" "$tmp.old.$$"
mkdir -p "$tmp/git"
curl -fsSL -o "$tmp/git.tar.gz" "$BASE-$name.tar.gz"
want=$(curl -fsSL "$BASE-$name.tar.gz.sha256")
if command -v sha256sum >/dev/null 2>&1; then
	got=$(sha256sum "$tmp/git.tar.gz" | cut -d" " -f1)
else
	got=$(shasum -a 256 "$tmp/git.tar.gz" | cut -d" " -f1)
fi
if [ "$want" != "$got" ]; then
	echo "the download is not what dugite-native published: $got, not $want" >&2
	exit 1
fi
tar -xzf "$tmp/git.tar.gz" -C "$tmp/git"
echo "$VERSION-$BUILD" >"$tmp/git/.version"

mkdir -p "resources/$platform"
[ ! -e "$dir" ] || mv "$dir" "$tmp/replaced.$$"
mv "$tmp/git" "$dir"
echo "$dir is $VERSION"
