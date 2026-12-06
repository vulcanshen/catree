#!/usr/bin/env python3
"""Says the version the Microsoft Store is given for a version of the app.
The Store wants four numbers, the first not 0 and the last 0, each package
above the one before: so not the version of the app as it is.

    python3 scripts/store-version.py            the version in mygo.json
    python3 scripts/store-version.py 0.1.0-beta.7

    0.1.0-beta.6.1  1.0.61.0    the betas, ten apart for a fix between
    0.1.0-beta.10   1.0.100.0
    1.1.0           1.1.0.0     the first that is no beta, and those after it
    1.2.3           1.2.3.0     as they are, with a 0 after

From 1.1.0 on a version is three numbers and nothing after them, the
same wherever the app is given: the Store has no word for a beta, so
there are none. The first is 1.1.0 and not 1.0.0: the betas took the 1.0
of the Store, and it is given nothing that is not above what it has. Any
other version is refused: none has been decided for it.
"""
import json
import os
import re
import sys


def store(version):
    if m := re.fullmatch(r"0\.1\.0-beta\.(\d+)(?:\.(\d))?", version):
        return f"1.0.{int(m[1]) * 10 + int(m[2] or 0)}.0"
    if m := re.fullmatch(r"([1-9]\d*)\.(\d+)\.(\d+)", version):
        if (int(m[1]), int(m[2])) >= (1, 1):
            return f"{m[1]}.{m[2]}.{m[3]}.0"
    sys.exit(f"no version for the Store is decided for {version}")


if __name__ == "__main__":
    if len(sys.argv) > 1:
        version = sys.argv[1]
    else:
        root = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
        with open(os.path.join(root, "mygo.json")) as f:
            version = json.load(f)["version"]
    print(store(version))
