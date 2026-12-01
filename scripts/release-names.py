#!/usr/bin/env python3
"""Names the installers of a release so that each says its system first:
the names the tools give them differ by format, and some say no system at
all. Copies the files of a directory into another under these names, and
writes SHA256SUMS.txt beside them.

    python3 scripts/release-names.py <from> <to>

    catree-<version>-macos-arm64.dmg
    catree-<version>-windows-x64-setup.exe
    catree-<version>-windows-x64-portable.zip
    catree-<version>-linux-x64.deb   .rpm   .tar.gz
    catree-<version>-linux-arm64.deb .rpm   .tar.gz
"""
import hashlib
import json
import os
import re
import shutil
import sys

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
ARCH = {"amd64": "x64", "x86_64": "x64", "arm64": "arm64", "aarch64": "arm64"}


def name(old, version):
    """The name of an installer, or None for a file that is not one."""
    pre = "catree-" + version
    if m := re.fullmatch(r"catree-.*-(arm64|amd64)\.dmg", old):
        return f"{pre}-macos-{ARCH[m[1]]}.dmg"
    if m := re.fullmatch(r"catree-setup-.*-(arm64|amd64)\.exe", old):
        return f"{pre}-windows-{ARCH[m[1]]}-setup.exe"
    if re.fullmatch(r"catree-.*-windows-x64-portable\.zip", old):
        return f"{pre}-windows-x64-portable.zip"
    if m := re.fullmatch(r"catree-.*-linux-(arm64|amd64)\.tar\.gz", old):
        return f"{pre}-linux-{ARCH[m[1]]}.tar.gz"
    if m := re.fullmatch(r"catree_.*_(arm64|amd64)\.deb", old):
        return f"{pre}-linux-{ARCH[m[1]]}.deb"
    if m := re.fullmatch(r"catree-.*\.(aarch64|x86_64)\.rpm", old):
        return f"{pre}-linux-{ARCH[m[1]]}.rpm"
    return None


def main():
    if len(sys.argv) != 3:
        sys.exit(__doc__)
    src, dst = sys.argv[1], sys.argv[2]
    with open(os.path.join(ROOT, "mygo.json")) as f:
        version = json.load(f)["version"]
    os.makedirs(dst, exist_ok=True)
    sums = []
    for old in sorted(os.listdir(src)):
        new = name(old, version)
        if not new:
            continue
        shutil.copyfile(os.path.join(src, old), os.path.join(dst, new))
        with open(os.path.join(dst, new), "rb") as f:
            sums.append((hashlib.file_digest(f, "sha256").hexdigest(), new))
        print(f"{old}  ->  {new}")
    with open(os.path.join(dst, "SHA256SUMS.txt"), "w") as f:
        for digest, new in sorted(sums, key=lambda s: s[1]):
            f.write(f"{digest}  {new}\n")


if __name__ == "__main__":
    main()
