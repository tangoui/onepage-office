#!/bin/sh
set -eu

if [ "$#" -ne 1 ]; then
	printf 'Usage: %s OUTPUT_DIRECTORY\n' "$0" >&2
	exit 2
fi
mkdir -p "$1"
ONEPAGE_AI_SHOTS_DIR=$(cd "$1" && pwd)
export ONEPAGE_AI_SHOTS_DIR CGO_ENABLED=0
cd "$(dirname "$0")/../.."
exec go test -p 2 -count=1 ./internal/ui/shell -run '^TestAISettings'
