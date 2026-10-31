#!/bin/sh
# Kullanım: packaging/build-deb.sh <sürüm> <amd64|arm64> <ikili dosya> <çıktı klasörü>
set -eu
VER="$1"; ARCH="$2"; BIN="$3"; OUT="$4"
HERE="$(cd "$(dirname "$0")" && pwd)"
ROOT="$(mktemp -d)"
chmod 755 "$ROOT"
install -Dm755 "$BIN"                      "$ROOT/usr/bin/kopru"
install -Dm644 "$HERE/deb/kopru.service"   "$ROOT/lib/systemd/system/kopru.service"
install -Dm440 "$HERE/deb/kopru.sudoers"   "$ROOT/etc/sudoers.d/kopru"
install -Dm644 "$HERE/../README.md"        "$ROOT/usr/share/doc/kopru/README.md"
mkdir -p "$ROOT/DEBIAN"
for f in postinst prerm postrm; do install -m755 "$HERE/deb/$f" "$ROOT/DEBIAN/$f"; done
echo "/etc/sudoers.d/kopru" > "$ROOT/DEBIAN/conffiles"
SIZE=$(du -sk "$ROOT" | cut -f1)
cat > "$ROOT/DEBIAN/control" <<CTRL
Package: kopru
Version: $VER
Architecture: $ARCH
Maintainer: Atilla Şimşek <atilla.simsek@vd.net.tr>
Installed-Size: $SIZE
Depends: adb, systemd, iproute2
Section: net
Priority: optional
Homepage: https://github.com/atillakurtulussimsek/kopru
Description: Android telefonun mobil verisini USB ile bilgisayara paylaşır
 PdaNet benzeri, root gerektirmeyen USB internet paylaşımı. Telefonda Köprü
 uygulaması, bilgisayarda bu paket çalışır. "kopru on" ile açılır,
 "kopru off" ile kapanır.
CTRL
mkdir -p "$OUT"
dpkg-deb --root-owner-group -Zxz --build "$ROOT" "$OUT/kopru_${VER}_${ARCH}.deb"
rm -rf "$ROOT"
