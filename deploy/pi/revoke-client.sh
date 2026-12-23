#!/bin/sh
# Lock out one lost device without touching the others. Run as root on the Pi.
# Usage: sudo sh revoke-client.sh <name or certificate serial>
#   <name>: as given to new-client.sh; needs /root/sunshine-clients/<name>.crt, which that script leaves there.
# Change SUNSHINE_API_TOKEN in /etc/sunshine/relay.env too: the lost device knows it.
set -eu
WHO="${1:?device name or serial}"
MAP=/etc/sunshine/ca/revoked.map
CRT="/root/sunshine-clients/$WHO.crt"
if [ -f "$CRT" ]; then
    SERIAL="$(openssl x509 -in "$CRT" -noout -serial | cut -d= -f2)"
else
    SERIAL="$WHO"
fi
case "$SERIAL" in
    ''|*[!0-9A-Fa-f]*) echo "no $CRT, and '$WHO' is not a serial" >&2; exit 1 ;;
esac
if grep -qi "^$SERIAL " "$MAP" 2>/dev/null; then
    echo "already revoked: $SERIAL"
    exit 0
fi
echo "$SERIAL 1;" >> "$MAP"
nginx -t
systemctl reload nginx
echo "revoked $SERIAL"
