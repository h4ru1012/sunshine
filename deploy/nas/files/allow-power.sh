#!/bin/sh
# Run once as root (Control Panel > Task Scheduler, user root). DSM 7 gives packages no root rights,
# so this allows the package's own user exactly two commands: power off and restart.
set -eu
[ "$(id -u)" = 0 ] || { echo "root 로 실행해야 합니다 (run as root)" >&2; exit 1; }
DIR="${1:-/etc/sudoers.d}"
OUT="$DIR/sunshine-agent"
mkdir -p "$DIR"
umask 337
rm -f "$OUT"
echo 'sunshine-agent ALL=(root) NOPASSWD: /sbin/poweroff "", /sbin/reboot ""' > "$OUT"
echo "종료·재시작 권한을 허용했습니다: $OUT"
