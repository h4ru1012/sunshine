#!/bin/sh
# Make a client certificate for one device (a phone). Run as root on the Pi.
# Usage: sudo sh new-client.sh <name>
# Writes /root/sunshine-clients/<name>.p12 and <name>.p12.password — copy both off the Pi, then delete them.
# Keep <name>.crt there (not secret): revoke-client.sh needs it if the device is lost.
set -eu
NAME="${1:?device name}"
umask 077
CA=/etc/sunshine/ca
OUT=/root/sunshine-clients
case "$NAME" in *[!A-Za-z0-9_-]*) echo "name: letters, digits, - and _ only" >&2; exit 1 ;; esac
install -d -m 700 "$OUT"
openssl rand -hex 16 > "$OUT/$NAME.p12.password"
openssl ecparam -name prime256v1 -genkey -noout -out "$OUT/$NAME.key"
openssl req -new -key "$OUT/$NAME.key" -out "$OUT/$NAME.csr" -subj "/CN=$NAME" -sha256
printf 'basicConstraints=CA:FALSE\nkeyUsage=digitalSignature\nextendedKeyUsage=clientAuth\n' > "$OUT/$NAME.ext"
openssl x509 -req -in "$OUT/$NAME.csr" -CA "$CA/ca.crt" -CAkey "$CA/ca.key" -CAcreateserial \
    -out "$OUT/$NAME.crt" -days 1825 -sha256 -extfile "$OUT/$NAME.ext"
openssl pkcs12 -export -inkey "$OUT/$NAME.key" -in "$OUT/$NAME.crt" -name "sunshine-$NAME" \
    -out "$OUT/$NAME.p12" -passout "file:$OUT/$NAME.p12.password"
rm -f "$OUT/$NAME.csr" "$OUT/$NAME.ext" "$OUT/$NAME.key"
chmod 600 "$OUT/$NAME.p12" "$OUT/$NAME.crt"
openssl x509 -in "$OUT/$NAME.crt" -noout -subject -enddate
echo "wrote $OUT/$NAME.p12 and $NAME.p12.password"
