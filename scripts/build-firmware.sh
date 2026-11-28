#!/usr/bin/env bash
# SPDX-License-Identifier: MIT
#
# Reproducible firmware build (Linux x86-64).
#
# Pins the Pico SDK and the Arm toolchain (verified by SHA-256), derives
# SOURCE_DATE_EPOCH from the last commit and strips build paths, so the same
# commit always produces byte-identical .uf2 files - on CI and on your PC.
#
#   scripts/build-firmware.sh            # -> dist/rp2350-gamepad-<version>.uf2
#   GP_VERSION=v1.2.3 scripts/build-firmware.sh
#
# Downloads, and the host tools picotool and pioasm, are cached in .cache/
# (git-ignored). The firmware build itself always starts from scratch.
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
CACHE="${GP_CACHE_DIR:-$ROOT/.cache}"
DIST="$ROOT/dist"
BUILD="$ROOT/build/firmware"

SDK_TAG="2.2.0"
SDK_COMMIT="a1438dff1d38bd9c65dbd693f0e5db4b9ae91779"
TINYUSB_COMMIT="86ad6e56c1700e85f1c5678607a762cfe3aa2f47"
PICOTOOL_TAG="2.2.0"
PICOTOOL_COMMIT="a7eb3988f0645239185fadb4e25d8279478c2dbb"
TC_VERSION="14.2.1-1.1"
TC_NAME="xpack-arm-none-eabi-gcc-${TC_VERSION}-linux-x64.tar.gz"
TC_URL="https://github.com/xpack-dev-tools/arm-none-eabi-gcc-xpack/releases/download/v${TC_VERSION}/${TC_NAME}"
TC_SHA256="ed8c7d207a85d00da22b90cf80ab3b0b2c7600509afadf6b7149644e9d4790a6"

if [[ "$(uname -s)-$(uname -m)" != "Linux-x86_64" ]]; then
	echo "This script pins a Linux x86-64 toolchain. On other systems follow docs/building.md." >&2
	exit 1
fi
missing=()
for tool in git cmake ninja python3 curl sha256sum tar; do
	command -v "$tool" >/dev/null || missing+=("$tool")
done
if ((${#missing[@]})); then
	echo "Missing tools: ${missing[*]}" >&2
	if command -v apt-get >/dev/null; then
		pkgs=()
		for t in "${missing[@]}"; do
			case "$t" in
			ninja) pkgs+=(ninja-build) ;;
			sha256sum) pkgs+=(coreutils) ;;
			*) pkgs+=("$t") ;;
			esac
		done
		echo "On Debian/Ubuntu: sudo apt-get install ${pkgs[*]}" >&2
	fi
	exit 1
fi
mkdir -p "$CACHE" "$DIST"

# --- toolchain -----------------------------------------------------------------
TC_DIR="$CACHE/xpack-arm-none-eabi-gcc-${TC_VERSION}"
if [[ ! -x "$TC_DIR/bin/arm-none-eabi-gcc" ]]; then
	echo ">> downloading $TC_NAME"
	curl -fsSL -o "$CACHE/$TC_NAME" "$TC_URL"
	echo "$TC_SHA256  $CACHE/$TC_NAME" | sha256sum -c -
	tar -xzf "$CACHE/$TC_NAME" -C "$CACHE"
	rm -f "$CACHE/$TC_NAME"
fi
export PATH="$TC_DIR/bin:$PATH"

# --- Pico SDK ------------------------------------------------------------------
SDK_DIR="$CACHE/pico-sdk-$SDK_TAG"
if [[ ! -d "$SDK_DIR/.git" ]]; then
	echo ">> cloning pico-sdk $SDK_TAG"
	git clone -q --depth 1 --branch "$SDK_TAG" https://github.com/raspberrypi/pico-sdk "$SDK_DIR"
	git -C "$SDK_DIR" submodule update -q --init --depth 1 lib/tinyusb
fi
[[ "$(git -C "$SDK_DIR" rev-parse HEAD)" == "$SDK_COMMIT" ]] || { echo "unexpected pico-sdk commit" >&2; exit 1; }
[[ "$(git -C "$SDK_DIR/lib/tinyusb" rev-parse HEAD)" == "$TINYUSB_COMMIT" ]] || { echo "unexpected tinyusb commit" >&2; exit 1; }
export PICO_SDK_PATH="$SDK_DIR"

# --- host tools ------------------------------------------------------------------
# The SDK would otherwise clone and compile picotool and pioasm inside every
# fresh build directory, which is most of the build time. Built once per
# SDK/picotool version and installed into the cache. (Ninja already runs as
# many jobs as there are cores, so no -j is needed anywhere.)
TOOLS_DIR="$CACHE/host-tools-sdk-$SDK_TAG-picotool-${PICOTOOL_COMMIT:0:12}"
PICOTOOL_SRC="$CACHE/picotool-$PICOTOOL_TAG"
if [[ ! -d "$PICOTOOL_SRC/.git" ]]; then
	echo ">> cloning picotool $PICOTOOL_TAG"
	git clone -q --depth 1 --branch "$PICOTOOL_TAG" https://github.com/raspberrypi/picotool "$PICOTOOL_SRC"
fi
[[ "$(git -C "$PICOTOOL_SRC" rev-parse HEAD)" == "$PICOTOOL_COMMIT" ]] || { echo "unexpected picotool commit" >&2; exit 1; }

# build_tool <name> <source dir> [cmake args...]: configure, build, install.
build_tool() {
	local name="$1" src="$2" tmp="$CACHE/build-$1"
	shift 2
	echo ">> building $name (host tool, cached)"
	rm -rf "$tmp"
	cmake -S "$src" -B "$tmp" -G Ninja -DCMAKE_INSTALL_PREFIX="$TOOLS_DIR" -DCMAKE_INSTALL_MESSAGE=NEVER "$@" >/dev/null
	cmake --build "$tmp" --target install >/dev/null
	rm -rf "$tmp"
}
# Same options the SDK uses when it builds them itself.
[[ -x "$TOOLS_DIR/pioasm/pioasm" ]] ||
	build_tool pioasm "$SDK_DIR/tools/pioasm" -DPIOASM_FLAT_INSTALL=1 -DPIOASM_VERSION_STRING="$SDK_TAG"
[[ -x "$TOOLS_DIR/picotool/picotool" ]] ||
	build_tool picotool "$PICOTOOL_SRC" -DPICO_SDK_PATH="$SDK_DIR" -DPICOTOOL_NO_LIBUSB=1 -DPICOTOOL_FLAT_INSTALL=1

# --- build -----------------------------------------------------------------------
VERSION="${GP_VERSION:-$(git -C "$ROOT" describe --tags --always --dirty 2>/dev/null || echo dev)}"
export SOURCE_DATE_EPOCH="${SOURCE_DATE_EPOCH:-$(git -C "$ROOT" log -1 --format=%ct 2>/dev/null || echo 0)}"
export TZ=UTC LC_ALL=C

echo ">> building firmware $VERSION (SOURCE_DATE_EPOCH=$SOURCE_DATE_EPOCH)"
rm -rf "$BUILD"
cmake -S "$ROOT/firmware" -B "$BUILD" -G Ninja -DCMAKE_BUILD_TYPE=Release -DGP_VERSION="$VERSION" \
	-Dpicotool_DIR="$TOOLS_DIR/picotool" -Dpioasm_DIR="$TOOLS_DIR/pioasm" >/dev/null
ninja -C "$BUILD"

cp "$BUILD/rp2350-gamepad.uf2" "$DIST/rp2350-gamepad-$VERSION.uf2"
cp "$BUILD/rp2350-gamepad.elf" "$DIST/rp2350-gamepad-$VERSION.elf"
cp "$BUILD/reset-settings.uf2" "$DIST/rp2350-gamepad-reset-settings.uf2"
echo ">> results in dist/:"
(cd "$DIST" && sha256sum rp2350-gamepad-"$VERSION".uf2 rp2350-gamepad-"$VERSION".elf rp2350-gamepad-reset-settings.uf2)
