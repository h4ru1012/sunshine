"""Builds the Synology package dist/sunshine-agent-<version>.spk from deploy/nas.

    python tools/build-spk.py 0.2.0-1
"""
import gzip, hashlib, io, os, re, subprocess, sys, tarfile

REPO = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
NAS = os.path.join(REPO, "deploy", "nas")
DIST = os.path.join(REPO, "dist")


def read(*parts):
    with open(os.path.join(NAS, *parts), "rb") as f:
        return f.read()


def add(tar, name, data, mode=0o644):
    info = tarfile.TarInfo(name)
    info.size, info.mode = len(data), mode
    tar.addfile(info, io.BytesIO(data))


def folder(tar, name):
    info = tarfile.TarInfo(name)
    info.type, info.mode = tarfile.DIRTYPE, 0o755
    tar.addfile(info)


def main():
    if len(sys.argv) != 2 or not re.fullmatch(r"\d+\.\d+\.\d+-\d+", sys.argv[1]):
        sys.exit("usage: python tools/build-spk.py X.Y.Z-BUILD")
    version = sys.argv[1]
    os.makedirs(DIST, exist_ok=True)
    binary = os.path.join(DIST, "sunshine-agent-linux-amd64")
    subprocess.run(
        ["go", "build", "-trimpath", "-ldflags", f"-s -w -X main.version={version.split('-')[0]}", "-o", binary, "./cmd/agent"],
        cwd=REPO, check=True, env={**os.environ, "GOOS": "linux", "GOARCH": "amd64", "CGO_ENABLED": "0"})

    payload = io.BytesIO()
    with gzip.GzipFile(fileobj=payload, mode="wb", mtime=0) as gz, tarfile.open(fileobj=gz, mode="w") as tar:
        with open(binary, "rb") as f:
            add(tar, "sunshine-agent", f.read(), 0o755)
        add(tar, "allow-power.sh", read("files", "allow-power.sh"), 0o755)
    payload = payload.getvalue()

    info = read("INFO").replace(b"@VERSION@", version.encode())
    info += f'checksum="{hashlib.md5(payload).hexdigest()}"\n'.encode()
    out = os.path.join(DIST, f"sunshine-agent-{version}.spk")
    with tarfile.open(out, "w") as spk:
        add(spk, "INFO", info)
        add(spk, "package.tgz", payload)
        for name in ("scripts", "conf", "WIZARD_UIFILES"):
            folder(spk, name)
            for f in sorted(os.listdir(os.path.join(NAS, name))):
                add(spk, f"{name}/{f}", read(name, f), 0o755 if name == "scripts" else 0o644)
        for icon in ("PACKAGE_ICON.PNG", "PACKAGE_ICON_256.PNG"):
            add(spk, icon, read(icon))
    print(out)


main()
