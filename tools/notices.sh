#!/bin/sh
# Prints the licenses of everything that ends up in the released programs.
set -e
cat <<'T'
Fujimagine is licensed under the GNU General Public License, version 3; see
LICENSE. It contains the following work of others.

fujinet-lib, linked into the Atari program and given to every new app:
  GNU General Public License, version 3
  https://github.com/FujiNetWIFI/fujinet-lib
The cc65 runtime library, linked into the Atari program:
  zlib license, https://cc65.github.io
MekkoGX, the build system given to every new app:
  https://github.com/FozzTexx/MekkoGX
picoboot.bin, the boot loader on the Atari disks:
  https://github.com/jhallen/atari-tools

The Go libraries and their licenses:
T
show() { printf '\n%s\n%s\n\n' "======== $1" "" ; cat "$2"; }
show "Go" "$(go env GOROOT)/LICENSE"
for os in darwin linux windows; do
    GOOS=$os go list -deps -f '{{with .Module}}{{if not .Main}}{{.Path}} {{.Version}} {{.Dir}}{{end}}{{end}}' ./cmd/fujimagine
done | sort -u | while read -r path version dir; do
    file=$(ls "$dir"/LICENSE* "$dir"/LICENCE* "$dir"/COPYING* 2>/dev/null | head -1)
    # Some name their license only in the README.
    [ -n "$file" ] || file=$(grep -li license "$dir"/README* 2>/dev/null | head -1)
    [ -n "$file" ] || { echo "$path has no license" >&2; exit 1; }
    show "$path $version" "$file"
done
