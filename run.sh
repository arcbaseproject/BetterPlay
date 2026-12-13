#!/bin/sh
# Builds and starts BetterPlay. Changing settings also needs: sudo scripts/install.sh
set -eu
cd "$(dirname "$0")"
scripts/build.sh
exec build/bin/betterplay
