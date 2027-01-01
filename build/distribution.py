"""Prepare a bounded set of release assets in a fresh directory."""
from concurrent.futures import ThreadPoolExecutor
from hashlib import sha256
import json
from pathlib import Path
import re
import shutil
import subprocess
import tarfile
import tempfile

DIST = Path("dist")
CACHE = Path(".work/release-sources")
LOCK = Path("build/runtime-sources.lock")


def require(ok, message):
    if not ok:
        raise SystemExit(message)


def digest(path):
    with path.open("rb") as f:
        h = sha256()
        for block in iter(lambda: f.read(1 << 20), b""):
            h.update(block)
        return h.hexdigest()


def source(line):
    name, version, expected, url, licenses = line.split()
    ext = ".tar.bz2" if url.endswith(".bz2") else ".tar.gz"
    require(re.fullmatch(r"[a-z0-9-]+", name) and url.startswith("https://"), name)
    archive = CACHE / (name + ext)
    if not archive.exists() or digest(archive) != expected:
        tmp = archive.with_suffix(".part")
        subprocess.run(["curl", "-fsSL", "--proto", "=https", "--retry", "3",
                        "--max-time", "150", "-o", tmp, url], check=True)
        require(digest(tmp) == expected, f"source checksum mismatch for {name}")
        tmp.replace(archive)
    return name, version, url, expected, licenses.split(","), archive


def bundle(dest, version):
    CACHE.mkdir(parents=True, exist_ok=True)
    with ThreadPoolExecutor(4) as pool:
        sources = list(pool.map(source, LOCK.read_text().splitlines()))
    versions = {n: v for n, v, *_ in sources}
    require(len(versions) == len(sources) and versions["podman-static"] == versions["podman"],
            "invalid source lock")
    require("version=" + versions["podman-static"] + "\n" in Path("build/runtime.sh").read_text(),
            "runtime source version changed")
    require("iptables-" + versions["iptables"] + ".tar.bz2" in Path("build/xtables.sh").read_text(),
            "iptables source version changed")
    components = []
    notices = []

    def notice(name, content):
        require(content.strip(), f"empty notice for {name}")
        notices.append("===== " + name + " =====\n" + content.decode("utf-8", errors="replace"))

    def component(name, ver, url=None, checksum=None, license_id=None):
        item = {"name": name, "version": ver, "type": "library"}
        if url:
            item["externalReferences"] = [{"type": "distribution", "url": url}]
        if checksum:
            item["hashes"] = [{"alg": "SHA-256", "content": checksum}]
        if license_id:
            item["licenses"] = [{"license": {"name": license_id}}]
        components.append(item)

    notice("NekoPod", Path("LICENSE").read_bytes())
    with tempfile.TemporaryDirectory(dir=".work") as td:
        folder = Path(td).resolve()
        shutil.copy(LOCK, folder)
        shutil.copy("docs/THIRD_PARTY.md", folder)
        for name, ver, url, checksum, names, archive in sources:
            component(name, ver, url, checksum)
            shutil.copy(archive, folder)
            found = set()
            with tarfile.open(archive) as tf:
                for member in tf:
                    path = member.name.partition("/")[2]
                    if name == "podman-static" and path == "Dockerfile":
                        recipe = tf.extractfile(member).read().decode()
                        for dep in ("crun", "runc", "podman", "libfuse", "catatonit", "conmon",
                                    "fuse-overlayfs", "netavark", "aardvark-dns", "passt"):
                            require("_VERSION=" + versions[dep] + "\n" in recipe, dep + " mismatch")
                        found.add("Dockerfile")
                    key = path.partition("/")[0]
                    if member.isfile() and key in names:
                        notice(name + "/" + path, tf.extractfile(member).read())
                        found.add(key)
            require(set(names) <= found and (name != "podman-static" or "Dockerfile" in found),
                    f"missing source metadata for {name}")

        # Vendor only build inputs from the two Go modules. No workspace copies.
        for module, work in (("app", "."), ("mcp", "tools/mcp")):
            vendor = folder / module / "vendor"
            subprocess.run(["go", "mod", "vendor", "-o", vendor], cwd=work, check=True)
            for line in (vendor / "modules.txt").read_text().splitlines():
                if not line.startswith("# "):
                    continue
                _, name, ver = line.split()
                if not (vendor / name).is_dir():  # go.mod-only entry without compiled packages
                    continue
                component("go/" + name, ver)
                texts = [p for p in (vendor / name).glob("*") if p.is_file()
                         and p.name.lower().startswith(("license", "licence", "copying", "notice"))]
                require(texts, "missing Go license " + name)
                for path in sorted(texts):
                    notice(name + " " + ver + "/" + path.name, path.read_bytes())
        subprocess.run(["tar", "--sort=name", "--mtime=@0", "--owner=0", "--group=0",
                        "--numeric-owner", "-czf", dest / "NekoPod-dependencies.tar.gz",
                        "-C", folder, "."], check=True)

    packages = json.loads(Path("web/package-lock.json").read_text())["packages"]
    for key, pkg in packages.items():
        if not key or pkg.get("dev"):
            continue
        directory = Path("web") / key
        name = key.split("node_modules/")[-1]
        component("npm/" + name, pkg["version"], pkg.get("resolved"), license_id=pkg.get("license"))
        legal = [p for p in directory.iterdir() if p.is_file() and
                 p.name.lower().startswith(("license", "licence", "notice", "copying"))]
        require(legal, "missing frontend license " + name)
        for path in sorted(legal):
            notice(name + " " + pkg["version"] + "/" + path.name, path.read_bytes())

    (dest / "THIRD-PARTY-NOTICES.txt").write_text("\n\n".join(notices) + "\n")
    bom = {"bomFormat": "CycloneDX", "specVersion": "1.5", "version": 1,
           "metadata": {"component": {"type": "application", "name": "NekoPod", "version": version}},
           "components": list({(c["name"], c["version"]): c for c in components}.values())}
    (dest / "NekoPod.cdx.json").write_text(json.dumps(bom, indent=2) + "\n")


def main():
    version = Path("VERSION").read_text().strip()
    require(re.fullmatch(r"\d+\.\d+\.\d+-\d{4}", version), "invalid version")
    heading = Path("CHANGELOG.md").read_text().split("## ", 2)[1].splitlines()[0]
    require(heading.startswith(version + " · ") and "开发预览" in heading, "missing preview notes")
    dest = DIST / "release"
    dest.mkdir(exist_ok=True)
    require(not any(dest.iterdir()), "release directory must be empty")
    for asset in [f"NekoPod-{version}-x86_64.spk", "NekoPod-x86_64.spk",
                  "NekoPod-engine.tar.gz", "MCP-SHA256SUMS",
                  "nekopod-mcp-windows-amd64.zip",
                  *(f"nekopod-mcp-{os}-{arch}.tar.gz" for os in ["darwin", "linux"]
                    for arch in ["amd64", "arm64"])]:
        path = DIST / asset
        require(path.is_file() and not path.is_symlink() and path.stat().st_size, asset)
        shutil.copyfile(path, dest / asset)
    require(digest(dest / f"NekoPod-{version}-x86_64.spk") == digest(dest / "NekoPod-x86_64.spk"),
            "SPK alias mismatch")
    subprocess.run(["sha256sum", "-c", "MCP-SHA256SUMS"], cwd=dest, check=True)
    bundle(dest, version)
    sums = [digest(path) + "  " + path.name for path in sorted(dest.iterdir())]
    (dest / "SHA256SUMS").write_text("\n".join(sums) + "\n")
    subprocess.run(["sha256sum", "-c", "SHA256SUMS"], cwd=dest, check=True)


if __name__ == "__main__":
    main()
