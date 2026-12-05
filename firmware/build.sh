#!/bin/sh
# Builds the GRBL-Mega-5X firmware that WingCut flashes onto the RAMPS board
# and copies it into the app (internal/firmware). Needs git and PlatformIO.
set -eu
cd "$(dirname "$0")"

REPO=https://github.com/fra589/grbl-Mega-5X.git
COMMIT=baaa1be3fe6c33a287695bbd57121da0b2979d9c

rm -rf build
git clone -q "$REPO" build/grbl-Mega-5X
git -C build/grbl-Mega-5X checkout -q "$COMMIT"
git -C build/grbl-Mega-5X apply ../../config.patch
pio run -s
cp .pio/build/mega/firmware.hex ../internal/firmware/grbl-mega-5x.hex
echo "Firmware written to internal/firmware/grbl-mega-5x.hex"
