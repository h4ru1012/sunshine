#!/bin/sh
# Make a client certificate for one device (a phone). Run as root on the Pi.
# Usage: sudo sh new-client.sh <name> <export password>
# Writes /root/sunshine-clients/<name>.p12 — copy it off the Pi, then delete it.
set -eu
NAME="${1:?device name}"
PASS="${2:?export password}"
CA=/etc/sunshine/ca
OUT=/root/sunshine-clients
install -d -m 700 "$OUT"
openssl ecparam -name prime256v1 -genkey -noout -out "$OUT/$NAME.key"
openssl req -new -key "$OUT/$NAME.key" -out "$OUT/$NAME.csr" -subj "/CN=$NAME" -sha256
printf 'basicConstraints=CA:FALSE\nkeyUsage=digitalSignature\nextendedKeyUsage=clientAuth\n' > "$OUT/$NAME.ext"
openssl x509 -req -in "$OUT/$NAME.csr" -CA "$CA/ca.crt" -CAkey "$CA/ca.key" -CAcreateserial \
    -out "$OUT/$NAME.crt" -days 1825 -sha256 -extfile "$OUT/$NAME.ext"
openssl pkcs12 -export -inkey "$OUT/$NAME.key" -in "$OUT/$NAME.crt" -name "sunshine-$NAME" \
    -out "$OUT/$NAME.p12" -passout "pass:$PASS"
rm -f "$OUT/$NAME.csr" "$OUT/$NAME.ext" "$OUT/$NAME.key"
chmod 600 "$OUT/$NAME.p12" "$OUT/$NAME.crt"
openssl x509 -in "$OUT/$NAME.crt" -noout -subject -enddate
echo "wrote $OUT/$NAME.p12"
