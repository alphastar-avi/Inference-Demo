#!/usr/bin/env bash
set -euo pipefail

mkdir -p dist
stage=$(mktemp -d)
trap 'rm -rf "$stage"' EXIT
output="$PWD/dist"
archives=()

for os in darwin linux windows; do
  for arch in amd64 arm64; do
    platform=$os
    executable=inference-benchmark
    case "$os" in
      darwin) platform=macos ;;
      windows) executable+=.exe ;;
    esac
    cpu=$arch
    if [[ "$arch" == amd64 ]]; then cpu=x64; fi
    archive="benchmark-$platform-$cpu.zip"
    CGO_ENABLED=0 GOOS="$os" GOARCH="$arch" go build -trimpath -o "$stage/$executable" .
    (cd "$stage" && zip -q "$output/$archive" "$executable")
    archives+=("$archive")
  done
done

(cd dist && shasum -a 256 "${archives[@]}" > SHA256SUMS.txt)
