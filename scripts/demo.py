#!/usr/bin/env python3
"""Makes the repository the pictures of the README are taken of: a small
project of invented people, with branches merged and open, tags and a remote.

    python3 scripts/demo.py <directory> [--changes]

With --changes it is left with work not committed: a flag, two harbors and a
note, for the picture of what AI does with them.

The directory must not exist. The same history comes of it each time.
"""
import datetime
import os
import subprocess
import sys

PEOPLE = {
    "mina": ("Mina Okafor", "mina@example.com"),
    "lucas": ("Lucas Brandt", "lucas@example.com"),
    "ada": ("Ada Lin", "ada@example.com"),
}

clock = datetime.datetime(2026, 9, 1, 9, 30, tzinfo=datetime.timezone.utc)


def git(repo, *args, who="mina"):
    """Runs git there as one of the people, a few hours after the last."""
    global clock
    clock += datetime.timedelta(hours=5, minutes=17)
    name, email = PEOPLE[who]
    when = clock.strftime("%Y-%m-%dT%H:%M:%S+0000")
    env = dict(
        os.environ,
        GIT_AUTHOR_NAME=name, GIT_AUTHOR_EMAIL=email, GIT_AUTHOR_DATE=when,
        GIT_COMMITTER_NAME=name, GIT_COMMITTER_EMAIL=email, GIT_COMMITTER_DATE=when,
        GIT_CONFIG_GLOBAL=os.devnull, GIT_CONFIG_NOSYSTEM="1",
    )
    subprocess.run(["git", "-C", repo, *args], check=True, env=env, stdout=subprocess.DEVNULL)


def write(repo, path, text):
    full = os.path.join(repo, path)
    os.makedirs(os.path.dirname(full), exist_ok=True)
    with open(full, "w") as f:
        f.write(text)


def commit(repo, who, subject, files, body=""):
    for path, text in files.items():
        write(repo, path, text)
    git(repo, "add", "-A", who=who)
    message = subject + ("\n\n" + body if body else "")
    git(repo, "commit", "-q", "-m", message, who=who)


def merge(repo, who, branch, subject):
    git(repo, "merge", "-q", "--no-ff", branch, "-m", subject, who=who)


MAIN = """package main

import (
	"fmt"
	"os"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Println("usage: tide <harbor>")
		os.Exit(2)
	}
%s}
"""

TIDE = """package tide

import "time"

// Tide is one high or low water at a harbor.
type Tide struct {
	At     time.Time
	Height float64 // in meters, above chart datum
	High   bool
}
%s"""

NEXT = """
// Next is the first tide after now, or false when the table ends before.
func Next(table []Tide, now time.Time) (Tide, bool) {
	for _, t := range table {
		if t.At.After(now) {
			return t, true
		}
	}
	return Tide{}, false
}
"""

RANGE = """
// Range is how far the water moves between two tides that follow.
func Range(a, b Tide) float64 {
	if a.Height > b.Height {
		return a.Height - b.Height
	}
	return b.Height - a.Height
}
"""


def main():
    changes = sys.argv[2:] == ["--changes"]
    if len(sys.argv) < 2 or (sys.argv[2:] and not changes) or os.path.exists(sys.argv[1]):
        sys.exit(__doc__)
    repo = os.path.abspath(sys.argv[1])
    remote = repo + ".remote"
    os.makedirs(repo)
    git(repo, "init", "-q", "-b", "main")

    commit(repo, "mina", "Start the tide clock", {
        "README.md": "# tide\n\nWhen the water is high, and when it is low.\n",
        "go.mod": "module example.com/tide\n\ngo 1.27\n",
        "main.go": MAIN % '\tfmt.Println("no tides yet for", os.Args[1])\n',
    })
    commit(repo, "mina", "Say what a tide is", {"tide/tide.go": TIDE % ""})
    commit(repo, "lucas", "Find the next tide of a table", {"tide/tide.go": TIDE % NEXT})

    git(repo, "checkout", "-q", "-b", "harbors", who="ada")
    commit(repo, "ada", "Read the harbors from a file", {
        "harbor/harbor.go": "package harbor\n\n// Harbor is a place with a table of tides.\ntype Harbor struct {\n\tName     string\n\tLat, Lon float64\n}\n",
        "harbor/harbors.csv": "name,lat,lon\nKeelung,25.15,121.75\nBrest,48.38,-4.49\n",
    })
    commit(repo, "ada", "Add the harbors of the north coast", {
        "harbor/harbors.csv": "name,lat,lon\nKeelung,25.15,121.75\nTamsui,25.18,121.41\nSu-ao,24.59,121.87\nBrest,48.38,-4.49\n",
    })
    git(repo, "checkout", "-q", "main", who="mina")
    commit(repo, "mina", "Print the next tide", {
        "main.go": MAIN % '\tfmt.Println("next tide at", os.Args[1], "is not known yet")\n',
    })
    merge(repo, "mina", "harbors", "Merge branch harbors: the places with tides")
    git(repo, "tag", "v0.1.0", who="mina")

    git(repo, "checkout", "-q", "-b", "range", who="lucas")
    commit(repo, "lucas", "Measure the range between two tides", {"tide/tide.go": TIDE % (NEXT + RANGE)})
    commit(repo, "lucas", "Call a range over four meters a spring tide", {
        "tide/spring.go": "package tide\n\n// Spring reports a range of a spring tide.\nfunc Spring(r float64) bool { return r > 4 }\n",
    })
    git(repo, "checkout", "-q", "main", who="mina")
    git(repo, "checkout", "-q", "-b", "fix-timezone", who="ada")
    commit(repo, "ada", "Show the tides in the time of the harbor", {
        "harbor/zone.go": "package harbor\n\nimport \"time\"\n\n// Zone is the time the harbor keeps.\nfunc (h Harbor) Zone() *time.Location {\n\treturn time.FixedZone(h.Name, int(h.Lon/15)*3600)\n}\n",
    }, "They were shown in the time of whoever asked, which is of no use to a\nboat that is there.")
    git(repo, "checkout", "-q", "main", who="mina")
    merge(repo, "mina", "fix-timezone", "Merge branch fix-timezone: the time of the harbor")
    commit(repo, "mina", "Explain how to add a harbor", {
        "README.md": "# tide\n\nWhen the water is high, and when it is low.\n\n## Harbors\n\nAdd a line to `harbor/harbors.csv`: its name, latitude and longitude.\n",
    })
    merge(repo, "lucas", "range", "Merge branch range: how far the water moves")
    git(repo, "tag", "v0.2.0", who="mina")

    git(repo, "checkout", "-q", "-b", "moon", who="ada")
    commit(repo, "ada", "Tell the phase of the moon", {
        "moon/moon.go": "package moon\n\nimport \"time\"\n\n// Phase is the age of the moon, from 0 to 1.\nfunc Phase(t time.Time) float64 {\n\tconst month = 29.530588\n\tdays := t.Sub(time.Date(2000, 1, 6, 18, 14, 0, 0, time.UTC)).Hours() / 24\n\tage := days / month\n\treturn age - float64(int(age))\n}\n",
    })
    git(repo, "checkout", "-q", "main", who="lucas")
    commit(repo, "lucas", "Print the range beside the next tide", {
        "main.go": MAIN % '\tfmt.Println("next tide at", os.Args[1])\n\tfmt.Println("range: not known yet")\n',
    })
    git(repo, "checkout", "-q", "-b", "json", who="mina")
    commit(repo, "mina", "Print the tides as JSON when asked", {
        "main.go": MAIN % '\tjson := len(os.Args) > 2 && os.Args[2] == "--json"\n\tfmt.Println("next tide at", os.Args[1], json)\n',
    })
    git(repo, "checkout", "-q", "moon", who="ada")
    commit(repo, "ada", "Name the phases", {
        "moon/names.go": "package moon\n\n// Name is what the phase is called.\nfunc Name(p float64) string {\n\tswitch {\n\tcase p < 0.03 || p > 0.97:\n\t\treturn \"new\"\n\tcase p < 0.47:\n\t\treturn \"waxing\"\n\tcase p < 0.53:\n\t\treturn \"full\"\n\t}\n\treturn \"waning\"\n}\n",
    })
    git(repo, "checkout", "-q", "main", who="lucas")
    commit(repo, "lucas", "Test the next tide at the end of a table", {
        "tide/tide_test.go": "package tide\n\nimport (\n\t\"testing\"\n\t\"time\"\n)\n\nfunc TestNextAfterTheLast(t *testing.T) {\n\tif _, ok := Next(nil, time.Now()); ok {\n\t\tt.Error(\"a tide of an empty table\")\n\t}\n}\n",
    })

    # The remote has all but the last commit of main, and the branch moon.
    subprocess.run(["git", "init", "-q", "--bare", "-b", "main", remote], check=True)
    git(repo, "remote", "add", "origin", remote)
    git(repo, "push", "-q", "origin", "main~1:refs/heads/main", "moon", "--tags")
    git(repo, "fetch", "-q", "origin")
    git(repo, "branch", "-q", "--set-upstream-to=origin/main", "main")
    if changes:
        with open(os.path.join(repo, "main.go")) as f:
            text = f.read()
        write(repo, "main.go", text.replace(
            '\tfmt.Println("range: not known yet")\n',
            '\tif len(os.Args) > 2 && os.Args[2] == "--moon" {\n\t\tfmt.Println("moon: waxing")\n\t}\n\tfmt.Println("range: not known yet")\n'))
        with open(os.path.join(repo, "harbor/harbors.csv"), "a") as f:
            f.write("Kaohsiung,22.61,120.28\nSaint-Malo,48.64,-2.02\n")
        with open(os.path.join(repo, "README.md"), "a") as f:
            f.write("\n## The moon\n\n`tide <harbor> --moon` says the phase of the moon too.\n")
        write(repo, "todo.txt", "ask Lucas about the datum of Brest\n")
    print(repo)


if __name__ == "__main__":
    main()
