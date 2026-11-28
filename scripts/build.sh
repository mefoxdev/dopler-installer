#!/bin/sh
# Builds Dopler with the official Go toolchain only (CGO_ENABLED=0, no C compiler).
#   dist/dopler, dist/dopler-packer       for this machine
#   dist/stubs/dopler-installer-<os>-<arch>[.exe]   installer executables for every target
set -e
cd "$(dirname "$0")/.."
export CGO_ENABLED=0
mkdir -p dist/stubs
go build -trimpath -o dist/dopler ./cmd/cli
go build -trimpath -o dist/dopler-packer ./cmd/packer
for t in linux/amd64 linux/arm64 windows/amd64 windows/arm64 darwin/amd64 darwin/arm64; do
	os=${t%/*}; arch=${t#*/}; ext=""
	[ "$os" = windows ] && ext=".exe"
	flags=""
	[ "$os" = windows ] && flags="-H=windowsgui"
	GOOS=$os GOARCH=$arch go build -trimpath -ldflags "-s -w $flags" -o "dist/stubs/dopler-installer-$os-$arch$ext" ./cmd/installer
	echo "built dist/stubs/dopler-installer-$os-$arch$ext"
done
