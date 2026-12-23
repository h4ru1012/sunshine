#!/bin/sh
# Add a PC or NAS to sunshine-relay, or change its name or address. Run as root on the Pi.
# Usage: sudo sh add-device.sh <id> <name> <pc|nas> <MAC[,MAC]> <IP>
#   <id>: short, a-z 0-9 and -, e.g. nas. The first PC (id "pc") is in relay.env, not here.
# Prints the agent token to enter on the device; an id that is already there keeps its token.
# To remove one, delete its entry from /etc/sunshine/devices.json and restart sunshine-relay.
set -eu
[ $# -eq 5 ] || { sed -n '3,4p' "$0" >&2; exit 1; }
FILE="${SUNSHINE_DEVICES:-/etc/sunshine/devices.json}"
umask 027
NEW="$(mktemp "$FILE.XXXXXX")"
trap 'rm -f "$NEW"' EXIT
python3 - "$FILE" "$NEW" "$@" <<'PY'
import ipaddress, json, os, re, secrets, sys
path, new, id_, name, type_, mac, ip = sys.argv[1:]
if not re.fullmatch(r"[a-z0-9][a-z0-9-]{0,31}", id_) or id_ == "pc":
    sys.exit("bad id: " + id_)
if type_ not in ("pc", "nas"):
    sys.exit("type must be pc or nas")
if not all(re.fullmatch(r"([0-9A-Fa-f]{2}[:-]){5}[0-9A-Fa-f]{2}", m.strip()) for m in mac.split(",")):
    sys.exit("bad MAC: " + mac)
ipaddress.IPv4Address(ip)
devices = json.load(open(path, encoding="utf-8")) if os.path.exists(path) else []
old = next((d for d in devices if d["id"] == id_), {})
entry = {**old, "id": id_, "name": name, "type": type_, "mac": mac, "agent_url": f"http://{ip}:8766"}
entry.setdefault("agent_token", secrets.token_hex(32))
devices = [entry if d["id"] == id_ else d for d in devices] if old else devices + [entry]
with open(new, "w", encoding="utf-8") as f:
    json.dump(devices, f, ensure_ascii=False, indent=2)
print(("updated " if old else "added ") + id_)
print("agent token: " + entry["agent_token"])
PY
if [ "$(id -u)" = 0 ]; then
    chown root:sunshine "$NEW"
    chmod 640 "$NEW"
fi
mv -f "$NEW" "$FILE"
[ -n "${SUNSHINE_DEVICES:-}" ] || systemctl restart sunshine-relay
