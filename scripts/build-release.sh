#!/usr/bin/env bash
# Builds the release archives and their checksums in dist/.
# Usage: scripts/build-release.sh VERSION
set -euo pipefail
version=${1:?usage: scripts/build-release.sh VERSION}
cd "$(dirname "$0")/.."
rm -rf dist
mkdir dist

for target in amd64 arm64 armv7; do
	name=sesame_linux_$target
	mkdir "dist/$name"
	arch=$target arm=
	if [ "$target" = armv7 ]; then arch=arm arm=7; fi
	CGO_ENABLED=0 GOOS=linux GOARCH=$arch GOARM=$arm go build -trimpath -tags timetzdata \
		-ldflags "-s -w -X main.version=$version" -o "dist/$name/sesame" .
	cp LICENSE "dist/$name/"
	tar -C dist --sort=name --owner=0 --group=0 --numeric-owner -czf "dist/$name.tar.gz" "$name"
	rm -r "dist/$name"
done
cd dist
sha256sum -- *.tar.gz > checksums.txt
