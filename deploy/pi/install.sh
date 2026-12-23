#!/bin/sh
# Install or update sunshine-relay on the Raspberry Pi. Run as root from a folder holding:
#   sunshine-relay (linux/arm64 binary), sunshine-relay.service, sunshine.h4ru.xyz.conf, *-client.sh
# Usage: sudo sh install.sh <PC MAC> <PC IP>
# Safe to run again: keeps existing tokens and certificates, updates the PC address to the one given.
set -eu
umask 027
MAC="${1:?PC MAC}"
PCIP="${2:?PC IP}"
case "$MAC" in ??[:-]??[:-]??[:-]??[:-]??[:-]??) ;; *) echo "bad MAC: $MAC" >&2; exit 1 ;; esac
case "$PCIP" in *[!0-9.]*|"") echo "bad IP: $PCIP" >&2; exit 1 ;; esac
HERE="$(cd "$(dirname "$0")" && pwd)"
SITE=sunshine.h4ru.xyz

id sunshine >/dev/null 2>&1 || useradd --system --no-create-home --shell /usr/sbin/nologin sunshine

install -d -m 750 -o root -g sunshine /etc/sunshine
install -d -m 700 -o root -g root /etc/sunshine/ca

if [ ! -f /etc/sunshine/relay.env ]; then
    cat > /etc/sunshine/relay.env <<EOF
SUNSHINE_LISTEN=127.0.0.1:8765
SUNSHINE_API_TOKEN=$(openssl rand -hex 32)
SUNSHINE_AGENT_URL=http://$PCIP:8766
SUNSHINE_AGENT_TOKEN=$(openssl rand -hex 32)
SUNSHINE_PC_MAC=$MAC
SUNSHINE_BROADCAST=${PCIP%.*}.255,255.255.255.255
EOF
    chown root:sunshine /etc/sunshine/relay.env
    chmod 640 /etc/sunshine/relay.env
    echo "created /etc/sunshine/relay.env"
else
    cp -p /etc/sunshine/relay.env /etc/sunshine/relay.env.bak
    # Rewrite in place (cat >) so owner and mode stay as they are.
    sed -e "s|^SUNSHINE_PC_MAC=.*|SUNSHINE_PC_MAC=$MAC|" \
        -e "s|^SUNSHINE_AGENT_URL=.*|SUNSHINE_AGENT_URL=http://$PCIP:8766|" \
        -e "s|^SUNSHINE_BROADCAST=.*|SUNSHINE_BROADCAST=${PCIP%.*}.255,255.255.255.255|" \
        /etc/sunshine/relay.env.bak > /etc/sunshine/relay.env.new
    if cmp -s /etc/sunshine/relay.env.new /etc/sunshine/relay.env.bak; then
        echo "relay.env unchanged"
    else
        cat /etc/sunshine/relay.env.new > /etc/sunshine/relay.env
        echo "updated the PC address in relay.env (old copy: relay.env.bak)"
    fi
    rm -f /etc/sunshine/relay.env.new
fi

# Client-certificate CA (only the Pi keeps ca.key).
if [ ! -f /etc/sunshine/ca/ca.key ]; then
    (umask 077; openssl ecparam -name prime256v1 -genkey -noout -out /etc/sunshine/ca/ca.key)
    openssl req -new -x509 -key /etc/sunshine/ca/ca.key -out /etc/sunshine/ca/ca.crt \
        -days 3650 -subj "/CN=Sunshine client CA" -sha256
    chmod 600 /etc/sunshine/ca/ca.key
    chmod 644 /etc/sunshine/ca/ca.crt
    echo "created client CA"
fi
# nginx (www-data) must read ca.crt
chmod 711 /etc/sunshine/ca
# Serials of lost devices, written by revoke-client.sh; nginx includes it.
[ -f /etc/sunshine/ca/revoked.map ] || : > /etc/sunshine/ca/revoked.map
chmod 644 /etc/sunshine/ca/revoked.map

install -m 755 "$HERE/sunshine-relay" /usr/local/bin/sunshine-relay
install -m 644 "$HERE/sunshine-relay.service" /etc/systemd/system/sunshine-relay.service
install -m 644 "$HERE/$SITE.conf" /etc/nginx/sites-available/$SITE
ln -sf /etc/nginx/sites-available/$SITE /etc/nginx/sites-enabled/$SITE

systemctl daemon-reload
systemctl enable sunshine-relay >/dev/null 2>&1
systemctl restart sunshine-relay
nginx -t
systemctl reload nginx
sleep 1
systemctl --no-pager --lines=5 status sunshine-relay
