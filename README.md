# Catree

An open-source git GUI for macOS, Linux and Windows, written in Go.

[繁體中文](README.zh-Hant.md)

> **Status: before the first release.** Catree has been built and used on
> macOS only. Linux and Windows builds are not tested yet, and there are no
> installers to download. To try it, build it from source.

## What it does

- **The graph.** Commits as paw prints or dots, a color for each branch,
  the current branch alone or all of them, and search by message, author,
  branch, tag or hash, or by what a commit added or removed.
- **Everyday git.** Stage whole files, hunks or single lines; commit, amend
  and reword; branches, tags and stashes; merge, rebase, interactive rebase,
  cherry-pick, revert and reset; fetch, pull and push.
- **Undo and redo.** What Catree does to your branches can be taken back,
  and a discard keeps a backup.
- **Conflicts.** Three columns: both sides, and the result in the middle,
  taken a part at a time or typed by hand.
- **GitHub and GitLab**, self-hosted too. Sign in from the app; list, open,
  review and merge pull requests and merge requests; comment on lines,
  suggest changes and apply the suggestions of others.
- **History of a file and blame**, which can look past whitespace changes
  and past code that was moved.
- **Compare** any number of commits side by side.
- **Worktrees and submodules**, a built-in terminal, a command palette,
  themes, and an interface in English and Traditional Chinese.
- **Git LFS** files are marked, and their diff shows how their size changed.

### AI, if you want it

Off until you choose a provider in Preferences and paste your own API key.
Any provider that speaks the OpenAI-compatible API works, a model running
on your own computer included.

AI only proposes. Every button says what it sends before you press it, and
nothing is committed, sent or posted for you.

- Write a commit message from what is staged, or the title and description
  of a pull request.
- Read a pull request against the review rules you wrote, and leave its
  findings as draft comments for you to send or drop.
- Suggest how to resolve a conflict.
- Split uncommitted changes into several commits.
- Suggest a name for a branch or a stash, and one message for commits being
  squashed.
- Summarize a set of commits. This one earns its place when there is a lot
  to go through: what changed since the last tag when you write release
  notes, a week of work for a report, or a branch you are taking over. On a
  handful of small commits it says little more than their messages do.

## What Catree keeps to itself

Catree does not read the sign-ins or settings of other tools on your
computer, such as `gh` or `glab`. It signs in on its own, and keeps tokens
and API keys in the keychain of your system.

Catree ships its own git and runs that one for what you do in the app, so
it does not depend on the git your computer has, or lacks. It reads the
same `~/.gitconfig`, so your settings apply.

The terminal in the app is your own shell, as it is anywhere else: it runs
the git your shell finds, signed in the way you set it up.

Your name and email for commits are git's own settings. Catree shows them
and writes them only where you say: for one repository, or as your default.

## Build from source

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

## License

Catree is free software, released under the
[GNU General Public License, version 3](LICENSE).

The libraries it is built with, and their licenses, are listed in
[THIRD-PARTY.md](THIRD-PARTY.md).

## Trademarks

Catree names GitHub, GitLab and other hosts in plain text and uses none of
their logos. It is an independent project, not affiliated with any of them.
See [TRADEMARKS.md](TRADEMARKS.md).
