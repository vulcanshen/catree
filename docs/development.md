# Building Catree from source

You need Go 1.27 or newer.

```sh
git clone https://github.com/vulcanshen/catree.git
cd catree
make git     # fetch the git that ships with the app
make run REPO=/path/to/a/git/repository
```

Without `make git`, Catree runs the git on your `PATH`, which has to be
2.38 or newer.

Other commands:

```sh
make test    # run the tests
make build   # package the app into build/
make help    # list everything
```

Catree is built with [MyGo](https://github.com/egoist/mygo), a native UI
toolkit for Go.


## Publishing

On a Mac, `make release` signs the app with a Developer ID certificate, has
Apple notarize it, and leaves the disk image in `build/`. It needs
`RELEASE_SIGN` in `.local/dev.mk`, and the notary profile `mygo.json` names;
the Makefile says how to make both. The installers for Windows and Linux
come from the CI, unsigned.

Before a release, `python3 scripts/release-strings.py` lists the strings of
the interface that are new or changed since the last one, each language
beside the other. Read them, and have someone who reads both read them: the
tests know that a name a sentence gives is one the interface has, not that
the sentence is true.

Before they are uploaded, `python3 scripts/release-names.py <from> <to>`
gives every installer a name that says its system and no version, as
`catree-macos-arm64.dmg`, and writes their checksums. The names do not
change from a release to the next, so that
`releases/latest/download/catree-macos-arm64.dmg` always leads to the
newest: a release is published as the latest one, not as a pre-release.

The Microsoft Store has a package of its own, made after the release is
out. `gh workflow run msix.yml --ref main` builds it on the CI, from the
commit released, and leaves `catree.msix` in the artifact `catree-msix`. It
is not signed: the Store signs it. Its version is not the app's, since the
Store wants four numbers, each package above the one before:
`python3 scripts/store-version.py` says which, `1.0.70.0` for
`0.1.0-beta.7`, and refuses a version no rule is decided for yet. The first
version that is no beta is 1.1.0, `1.1.0.0` for the Store: the betas took
its 1.0, so there is no 1.0.0.

From 1.1.0 on a version is three numbers, with no beta: the Store has no
word for one, and so the version is the same wherever the app is given.
The third goes up with every fix or small change, the second with a new
feature, and the first with the app made over.

In Partner Center, start an update of the product, upload the package
under Packages, where it takes the place of the one before, write what is
new in each language of the listing, and submit. Nothing is public before
the certification passes. An app installed from the Store does not ask
GitHub for new versions: the Store updates it.

Once the release is published, say so in the Announcements of the
repository's Discussions: one post, in English and then in Traditional
Chinese, titled as those before it (`Catree 1.1.1 is out / 1.1.1 發布了`),
with what changed and where to get it. The notes of the release hold the
whole list; the post holds what matters most to someone who uses Catree.

## The pictures of the README

They are taken without a window, of a repository made for them:

```sh
python3 scripts/demo.py /tmp/tide
CATREE_SNAPSHOT=$PWD/docs/images/across-dark.png CATREE_SNAPSHOT_REPO=/tmp/tide \
  CATREE_SNAPSHOT_WINDOW=1200,560 CATREE_SNAPSHOT_THEME="Catppuccin Mocha" \
  CATREE_SNAPSHOT_ACROSS=1 CATREE_SNAPSHOT_POINTER=700,520 \
  CATREE_SNAPSHOT_SELECT="All|Show the tides in the time of the harbor" \
  go test -count=1 -run TestSnapshotRepo ./internal/app
CATREE_SNAPSHOT=$PWD/docs/images/compare-dark.png CATREE_SNAPSHOT_REPO=/tmp/tide \
  CATREE_SNAPSHOT_WINDOW=1400,686 CATREE_SNAPSHOT_THEME="Catppuccin Mocha" \
  CATREE_SNAPSHOT_SELECT=All CATREE_SNAPSHOT_POINTER=1390,680 CATREE_SNAPSHOT_FILE=main.go \
  CATREE_SNAPSHOT_COMPARE="Explain how to add a harbor|Print the range beside the next tide|Tell the phase of the moon" \
  go test -count=1 -run TestSnapshotRepo ./internal/app
```

The picture of AI is of the same repository with work not committed, and
of an answer written for it: no model is asked.

```sh
python3 scripts/demo.py /tmp/tide-changes --changes
CATREE_SNAPSHOT=$PWD/docs/images/ai-split-dark.png CATREE_SNAPSHOT_REPO=/tmp/tide-changes \
  CATREE_SNAPSHOT_THEME="Catppuccin Mocha" \
  go test -count=1 -run TestSnapshotAISplit ./internal/app
```
