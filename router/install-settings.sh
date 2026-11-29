#!/bin/sh
# Install the independent settings worker. Does not apply dashboard/DB defaults.
set -eu
[ "$(id -u)" = 0 ] || { echo 'Run as root on OpenWrt' >&2; exit 1; }
binary=${1:?Supply the Linux router binary}
assets=${2:-$(dirname "$0")/files}
for command in ubus uci ucode jsonfilter fw4; do
 command -v "$command" >/dev/null || { echo "Missing required OpenWrt component: $command" >&2; exit 1; }
done
[ -f "$binary" ] && [ -f "$assets/etc/init.d/nethera-settings" ] && [ -f "$assets/lib/upgrade/keep.d/nethera-settings" ] || exit 1
if [ -f /etc/nethera/settings-control.json ]; then
 pending=$(jsonfilter -i /etc/nethera/settings-control.json -e '@.pendingUntil' 2>/dev/null || true)
 maintenance=$(jsonfilter -i /etc/nethera/settings-control.json -e '@.maintenance.state' 2>/dev/null || true)
 [ "${pending:-0}" -le "$(date +%s)" ] || { echo 'Confirm or roll back pending settings before upgrading' >&2; exit 1; }
 [ "$maintenance" != running ] || { echo 'Firmware maintenance is running; refusing concurrent update' >&2; exit 1; }
fi
"$binary" --version
"$binary" --settings-inspect >/dev/null
# Dependency installation is explicit and limited. It preserves configuration;
# no firmware upgrade is executed during installation.
if ! command -v owut >/dev/null; then
 apk add owut || { echo 'owut installation failed; settings worker was not installed' >&2; exit 1; }
fi
backup=$(mktemp -d /tmp/nethera-settings-install.XXXXXX)
chmod 700 "$backup"
files='/usr/bin/nethera-settings /usr/bin/nethera-priority /usr/bin/nethera-dns-guard /etc/init.d/nethera-settings /lib/upgrade/keep.d/nethera-settings /etc/sysctl.d/99-nethera-settings-bridge.conf'
# DNS enforcement gains the owned guest-interface scope. Its init script, saved
# rules and original DNS/time agent are preserved. Share the executable inode to
# avoid storing another 7 MB copy on small router flash.
guard_running=0
[ ! -x /etc/init.d/nethera-dns-guard ] || { /etc/init.d/nethera-dns-guard status >/dev/null 2>&1 && guard_running=1 || true; }
priority_running=0
[ ! -x /etc/init.d/nethera-priority ] || { /etc/init.d/nethera-priority status >/dev/null 2>&1 && priority_running=1 || true; }
old_v4=0
old_v6=0
[ ! -f /proc/sys/net/bridge/bridge-nf-call-iptables ] || old_v4=$(cat /proc/sys/net/bridge/bridge-nf-call-iptables)
[ ! -f /proc/sys/net/bridge/bridge-nf-call-ip6tables ] || old_v6=$(cat /proc/sys/net/bridge/bridge-nf-call-ip6tables)
settings_running=0
[ ! -x /etc/init.d/nethera-settings ] || { /etc/init.d/nethera-settings status >/dev/null 2>&1 && settings_running=1 || true; }
was_enabled=0
[ ! -x /etc/init.d/nethera-settings ] || { /etc/init.d/nethera-settings enabled && was_enabled=1 || true; }
for file in $files; do
 if [ -f "$file" ]; then
  mkdir -p "$backup$(dirname "$file")"
  if [ "$file" != /usr/bin/nethera-settings ] && [ "$file" -ef /usr/bin/nethera-settings ] && [ -f "$backup/usr/bin/nethera-settings" ]; then
   ln "$backup/usr/bin/nethera-settings" "$backup$file"
  else cp -p "$file" "$backup$file"; fi
 fi
done
restore() {
 trap - EXIT INT TERM
 [ ! -x /etc/init.d/nethera-settings ] || { /etc/init.d/nethera-settings stop || true; /etc/init.d/nethera-settings disable || true; }
 [ "$guard_running" = 0 ] || /etc/init.d/nethera-dns-guard stop || true
 [ "$priority_running" = 0 ] || /etc/init.d/nethera-priority stop || true
 rm -f /usr/bin/nethera-settings.new /usr/bin/nethera-priority.new /usr/bin/nethera-dns-guard.new
 for file in $files; do rm -f "$file"; done
 for file in $files; do
  if [ -f "$backup$file" ]; then
   if [ "$file" != /usr/bin/nethera-settings ] && [ "$backup$file" -ef "$backup/usr/bin/nethera-settings" ] && [ -f /usr/bin/nethera-settings ]; then ln /usr/bin/nethera-settings "$file"; else cp -p "$backup$file" "$file"; fi
  fi
 done
 [ ! -f /proc/sys/net/bridge/bridge-nf-call-iptables ] || printf '%s\n' "$old_v4" > /proc/sys/net/bridge/bridge-nf-call-iptables
 [ ! -f /proc/sys/net/bridge/bridge-nf-call-ip6tables ] || printf '%s\n' "$old_v6" > /proc/sys/net/bridge/bridge-nf-call-ip6tables
 [ "$guard_running" = 0 ] || /etc/init.d/nethera-dns-guard start || true
 [ "$priority_running" = 0 ] || /etc/init.d/nethera-priority start || true
 if [ -x /etc/init.d/nethera-settings ]; then
  [ "$was_enabled" = 0 ] || /etc/init.d/nethera-settings enable
  [ "$settings_running" = 0 ] || /etc/init.d/nethera-settings start || true
 fi
 echo "Settings worker installation failed; previous files restored from $backup" >&2
 exit 1
}
trap restore EXIT INT TERM
# Add only missing, ABI-compatible dependencies; never upgrade unrelated packages
# or execute their boot/module hooks while the existing network is running.
plan=$(apk add --simulate --no-scripts --no-commit-hooks ip-full kmod-veth kmod-br-netfilter kmod-sched-flower)
case "$plan" in *Upgrading*|*Downgrading*|*Reinstalling*) echo 'Dependency plan changes existing packages; refusing installation' >&2; exit 1;; esac
sysctl=/etc/sysctl.d/99-nethera-settings-bridge.conf
if [ -e "$sysctl" ]; then
 grep -q '^# Nethera settings bridge' "$sysctl" || { echo 'Foreign bridge sysctl file; left unchanged' >&2; exit 1; }
else
 mkdir -p /etc/sysctl.d
 printf '# Nethera settings bridge\nnet.bridge.bridge-nf-call-iptables=%s\nnet.bridge.bridge-nf-call-ip6tables=%s\n' "$old_v4" "$old_v6" > "$sysctl"
 chmod 600 "$sysctl"
fi
apk add --no-scripts --no-commit-hooks ip-full kmod-veth kmod-br-netfilter kmod-sched-flower
modprobe ifb
modprobe br_netfilter
printf '%s\n' "$old_v4" > /proc/sys/net/bridge/bridge-nf-call-iptables
printf '%s\n' "$old_v6" > /proc/sys/net/bridge/bridge-nf-call-ip6tables
modprobe cls_flower
[ ! -x /etc/init.d/nethera-settings ] || /etc/init.d/nethera-settings stop
[ "$guard_running" = 0 ] || /etc/init.d/nethera-dns-guard stop
[ "$priority_running" = 0 ] || /etc/init.d/nethera-priority stop
cp "$binary" /usr/bin/nethera-settings.new
chmod 755 /usr/bin/nethera-settings.new
mv /usr/bin/nethera-settings.new /usr/bin/nethera-settings
if [ -x /etc/init.d/nethera-dns-guard ]; then
 ln /usr/bin/nethera-settings /usr/bin/nethera-dns-guard.new
 mv /usr/bin/nethera-dns-guard.new /usr/bin/nethera-dns-guard
 [ "$guard_running" = 0 ] || /etc/init.d/nethera-dns-guard start
fi
if [ -x /etc/init.d/nethera-priority ]; then
 ln /usr/bin/nethera-settings /usr/bin/nethera-priority.new
 mv /usr/bin/nethera-priority.new /usr/bin/nethera-priority
 [ "$priority_running" = 0 ] || /etc/init.d/nethera-priority start
fi
cp "$assets/etc/init.d/nethera-settings" /etc/init.d/nethera-settings
chmod 755 /etc/init.d/nethera-settings
mkdir -p /lib/upgrade/keep.d
cp "$assets/lib/upgrade/keep.d/nethera-settings" /lib/upgrade/keep.d/nethera-settings
/etc/init.d/nethera-settings enable
/etc/init.d/nethera-settings start
sleep 2
running=$(ubus call service list '{"name":"nethera-settings"}' | jsonfilter -e '@["nethera-settings"].instances.*.running')
[ "$running" = true ] || { echo 'Settings worker did not start' >&2; exit 1; }
trap - EXIT INT TERM
echo "Settings worker installed without applying router settings. Previous files: $backup"
