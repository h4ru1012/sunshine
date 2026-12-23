#!/usr/bin/env python3
"""Build sunshine-setup.json (the file the Android app imports once) from local secrets.

Reads, all from the secrets folder (never from this public repo):
  <name>.p12            client certificate + key, made on the Pi by deploy/pi/new-client.sh
  <name>.p12.password   its export password
  tokens.env            SUNSHINE_API_TOKEN=... (copied from the Pi's /etc/sunshine/relay.env)

Writes <secrets>/sunshine-setup.json (or --out, which must also be inside the secrets folder).
Needs the `openssl` command. Prints only field names and sizes, never values.

  python -I tools/make-setup.py --secrets E:/claude/sunshine_secrets --lan <Pi LAN address> --vpn <Pi WireGuard address>
"""
import argparse
import base64
import json
import os
import shutil
import subprocess
import sys


def openssl(*args, stdin=None):
    r = subprocess.run(["openssl", *args], input=stdin, capture_output=True)
    if r.returncode != 0:
        sys.exit("openssl failed: " + (r.stderr.decode(errors="replace").strip() or f"exit {r.returncode}").splitlines()[-1])
    return r.stdout


def read_token(path):
    with open(path, encoding="utf-8") as f:
        for line in f:
            k, _, v = line.strip().partition("=")
            if k == "SUNSHINE_API_TOKEN" and v:
                return v
    sys.exit(f"SUNSHINE_API_TOKEN not found in {path}")


def inside(path, folder):
    try:
        return os.path.commonpath([path, folder]) == folder
    except ValueError:  # different drives
        return False


def main():
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("--secrets", required=True, help="secrets folder (outside the repo)")
    ap.add_argument("--client", default="phone", help="client cert name: <client>.p12 (default phone)")
    ap.add_argument("--host", default="sunshine.h4ru.xyz")
    ap.add_argument("--lan", default="", help="relay address on home Wi-Fi")
    ap.add_argument("--vpn", default="", help="relay address over WireGuard")
    ap.add_argument("--name", default="Workbench", help="PC name shown in the app")
    ap.add_argument("--out", default="", help="output file (default <secrets>/sunshine-setup.json)")
    a = ap.parse_args()

    if not shutil.which("openssl"):
        sys.exit("openssl not found on PATH")
    secrets = os.path.realpath(a.secrets)
    repo = os.path.realpath(os.path.join(os.path.dirname(__file__), ".."))
    if inside(secrets, repo):
        sys.exit("secrets folder must be outside the repo")
    out = os.path.realpath(a.out or os.path.join(secrets, "sunshine-setup.json"))
    if not inside(out, secrets):
        sys.exit("--out must be inside the secrets folder")

    p12 = os.path.join(secrets, a.client + ".p12")
    pw = os.path.join(secrets, a.client + ".p12.password")
    for f in (p12, pw):
        if not os.path.isfile(f):
            sys.exit(f"missing {f}")
    passin = "file:" + pw

    # -legacy is not needed for p12s made by OpenSSL 3; the password comes from the file, not argv.
    cert_pem = openssl("pkcs12", "-in", p12, "-passin", passin, "-nokeys", "-clcerts")
    cert_der = openssl("x509", "-outform", "DER", stdin=cert_pem)
    key_pem = openssl("pkcs12", "-in", p12, "-passin", passin, "-nocerts", "-nodes")
    key_der = openssl("pkcs8", "-topk8", "-nocrypt", "-outform", "DER", stdin=key_pem)
    end = openssl("x509", "-inform", "DER", "-noout", "-enddate", stdin=cert_der).decode().strip()

    data = {
        "v": 1,
        "host": a.host,
        "lan": a.lan,
        "vpn": a.vpn,
        "token": read_token(os.path.join(secrets, "tokens.env")),
        "name": a.name,
        "cert": base64.b64encode(cert_der).decode(),
        "key": base64.b64encode(key_der).decode(),
    }
    tmp = out + ".tmp"
    with open(tmp, "w", encoding="utf-8") as f:
        json.dump(data, f)
    os.replace(tmp, out)
    print(f"wrote {out}")
    print(f"fields: {', '.join(data)}; cert {len(cert_der)} B, key {len(key_der)} B; cert {end}")
    print("copy it to the phone, import it in the app, then delete it from the phone.")


if __name__ == "__main__":
    main()
