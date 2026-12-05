#!/usr/bin/env python3
"""Lists the strings of the interface that are new or changed since a
release, each in every language side by side: to be read by a person before
the next release, since no test knows whether a sentence says what is true.
A hint that sent its reader to the wrong window went out in 0.1.0-beta.9
for want of this reading.

    python3 scripts/release-strings.py            since the last tag
    python3 scripts/release-strings.py v0.1.0-beta.8
"""
import json
import os
import subprocess
import sys

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
LANGUAGES = ["en", "zh-Hant"]


def git(*args):
    return subprocess.run(["git", "-C", ROOT, *args], capture_output=True, text=True, check=True).stdout


def strings(text):
    return {k: v for k, v in json.loads(text).items() if not k.startswith("@")}


if __name__ == "__main__":
    since = sys.argv[1] if len(sys.argv) > 1 else git("describe", "--tags", "--abbrev=0").strip()
    now, then = {}, {}
    for language in LANGUAGES:
        file = f"locales/{language}.json"
        with open(os.path.join(ROOT, file), encoding="utf-8") as f:
            now[language] = strings(f.read())
        then[language] = strings(git("show", f"{since}:{file}"))
    count = 0
    for key in now["en"]:
        if all(then[language].get(key) == now[language].get(key) for language in LANGUAGES):
            continue
        count += 1
        print(key + ("" if key in then["en"] else "  (new)"))
        for language in LANGUAGES:
            print(f"  {language:8}{now[language].get(key, '—')}")
        print()
    gone = [key for key in then["en"] if key not in now["en"]]
    print(f"{count} new or changed since {since}" + (f", {len(gone)} gone: {', '.join(gone)}" if gone else ""))
