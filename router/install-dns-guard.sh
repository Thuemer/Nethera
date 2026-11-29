#!/bin/sh
# Run on OpenWrt: sh install-dns-guard.sh BINARY [INIT_SCRIPT]
# The current DNS/time agent and all saved dashboard rules remain in place.
set -eu
[ "$(id -u)" = 0 ] || { echo 'Run as root on OpenWrt' >&2; exit 1; }
binary=${1:?Supply the Linux router binary}
init=${2:-$(dirname "$0")/files/etc/init.d/nethera-dns-guard}
[ -f "$binary" ] && [ -f "$init" ] || exit 1
"$binary" --version
backup=$(mktemp -d /tmp/nethera-dns-guard-install.XXXXXX)
chmod 700 "$backup"
dnsdir=
for directory in /tmp/dnsmasq*.d; do [ ! -d "$directory" ] || { dnsdir=$directory; break; }; done
[ -n "$dnsdir" ] || { echo 'No dnsmasq include directory' >&2; exit 1; }
files='/usr/bin/nethera-dns-guard /etc/init.d/nethera-dns-guard /usr/share/nftables.d/table-post/91-nethera-dns-guard.nft /lib/upgrade/keep.d/nethera-dns-guard'
files="$files $dnsdir/nethera-dns-guard.conf"
previous_enabled=0
[ ! -x /etc/init.d/nethera-dns-guard ] || { /etc/init.d/nethera-dns-guard enabled && previous_enabled=1 || true; }
for file in $files; do
    if [ -f "$file" ]; then mkdir -p "$backup$(dirname "$file")"; cp -p "$file" "$backup$file"; fi
done
restore() {
    trap - EXIT INT TERM
    [ ! -x /etc/init.d/nethera-dns-guard ] || { /etc/init.d/nethera-dns-guard stop || true; /etc/init.d/nethera-dns-guard disable || true; }
    for file in $files; do
        if [ -f "$backup$file" ]; then cp -p "$backup$file" "$file"; else rm -f "$file"; fi
    done
    fw4 reload || true
    /etc/init.d/dnsmasq restart || true
    if [ -x /etc/init.d/nethera-dns-guard ]; then
        [ "$previous_enabled" = 0 ] || /etc/init.d/nethera-dns-guard enable
        /etc/init.d/nethera-dns-guard start || true
    fi
    echo "DNS guard installation failed; restored previous files from $backup" >&2
    exit 1
}
trap restore EXIT INT TERM
[ ! -x /etc/init.d/nethera-dns-guard ] || /etc/init.d/nethera-dns-guard stop
cp "$binary" /usr/bin/nethera-dns-guard.new
chmod 755 /usr/bin/nethera-dns-guard.new
mv /usr/bin/nethera-dns-guard.new /usr/bin/nethera-dns-guard
cp "$init" /etc/init.d/nethera-dns-guard
chmod 755 /etc/init.d/nethera-dns-guard
mkdir -p /lib/upgrade/keep.d
cat > /lib/upgrade/keep.d/nethera-dns-guard <<'KEEP'
/usr/bin/nethera-dns-guard
/etc/init.d/nethera-dns-guard
/etc/rc.d/S99nethera-dns-guard
/etc/rc.d/K10nethera-dns-guard
/usr/share/nftables.d/table-post/91-nethera-dns-guard.nft
KEEP
/usr/bin/nethera-dns-guard --dns-guard-once
/etc/init.d/nethera-dns-guard enable
/etc/init.d/nethera-dns-guard start
trap - EXIT INT TERM
echo "DNS guard installed; previous owned files are in $backup"
cat /tmp/nethera-dns-guard-status.json
