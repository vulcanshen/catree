<p align="right">English · <a href="README.zh-Hant.md">繁體中文</a></p>

<p align="center"><img src="docs/images/icon.png" alt="" width="128"></p>

<h1 align="center">Catree</h1>

<p align="center">Your git history, side by side.<br>An open-source git GUI for macOS, Windows and Linux, with paw prints in its graph.</p>

<p align="center"><a href="https://github.com/vulcanshen/catree/releases"><b>Download the beta</b></a></p>

<p align="center"><a href="#download">Install</a> · <a href="#what-it-does">What it does</a> · <a href="#ai-does-the-work-you-make-the-call">AI</a> · <a href="#what-catree-keeps-to-itself">Privacy</a> · <a href="#feedback">Feedback</a></p>

<p align="center"><img src="docs/images/across-dark.png" alt="The graph of Catree turned on its side: each commit is a column, with its message and the files it changed under it" width="820"></p>

Stop clicking through commits one at a time. Catree lays your history out
sideways, one commit per column with the files it changed beneath, or sets
any commits you pick side by side. Everyday git is all there too: stage and
commit, branch and merge, resolve conflicts, and review pull requests on
GitHub and GitLab. It brings its own git, so there is nothing else to
install.

## Download

Catree is in **beta**: it works and is used every day on macOS, and has seen
much less use on Windows and Linux. Get it from the
[releases page](https://github.com/vulcanshen/catree/releases).

| System | File | Notes |
| --- | --- | --- |
| macOS 13 or newer, Apple Silicon | `.dmg` | Signed and notarized. Intel Macs are not supported. |
| Windows, x64 | [Microsoft Store](https://apps.microsoft.com/detail/9MVDLGBWCM2C), or `portable.zip` | The Store installs it and keeps it up to date, and may be a version behind while Microsoft reviews the newest. The zip needs no installing: unpack it and open `Catree.exe`. It is not signed, so Windows shows a warning the first time: choose **More info**, then **Run anyway**. |
| Linux, x64 or ARM64 | `.deb`, `.rpm` or `.tar.gz` | The `.tar.gz` installs for your user alone, with the `install.sh` inside. |

Or with a package manager:

```sh
# macOS, with Homebrew
brew install --cask vulcanshen/tap/catree

# Windows, with Scoop
scoop bucket add vulcanshen https://github.com/vulcanshen/scoop-bucket
scoop install catree
```

## What it does

- **The graph, sideways.** Turn it on its side and every commit is a
  column, with its whole message and the files it changed listed under it.
  Read what a branch did, commit by commit, without opening one.
- **Compare any commits.** Pick the ones that matter, neighbours or not,
  and see them side by side from oldest to newest, as many as you like.
  Choose a file to see it under every commit, or make any commit the base.
  In the app this is the Diff screen.
- **The graph.** Commits as paw prints or dots, a color for each branch,
  the current branch alone or all of them, and search by message, author,
  branch, tag or hash, or by what a commit added or removed. The search
  can leave out everything it did not find.
- **Undo and redo.** Rebased the wrong branch, or reset too far? What
  Catree does to your branches can be undone and redone, and a discard
  keeps a backup. No digging through the reflog. What has already gone to
  a remote, a push or a merged pull request, stays there.
- **Everyday git.** Stage whole files, hunks or single lines; commit, amend
  and reword; branches, tags and stashes; merge, rebase, interactive rebase,
  cherry-pick, revert and reset; fetch, pull and push.
- **Conflicts.** Three columns: both sides, and the result in the middle,
  taken a part at a time or typed by hand.
- **GitHub and GitLab**, self-hosted too. Sign in from the app; list, open,
  review and merge pull requests and merge requests; comment on lines,
  suggest changes and apply the suggestions of others.
- **History of a file and blame**, which can look past whitespace changes
  and past code that was moved.
- **Worktrees and submodules**, a built-in terminal, a command palette,
  and an interface in English and Traditional Chinese.
- **Thirty-five themes**, light and dark: Catppuccin, Dracula, Tokyo Night,
  Gruvbox, Nord, Solarized, Rosé Pine and more. Copy one to make your own.
- **A log of what failed.** A git command, a push or an AI request that
  went wrong is kept with what was said, and exports as a file to attach to
  a report.
- **Git LFS** files are marked, and their diff shows how their size changed.

<p align="center"><img src="docs/images/compare-dark.png" alt="Three commits side by side, from oldest to newest, with the files in which each differs from the base, and one file shown under every commit" width="820"></p>

## AI does the work. You make the call.

<p align="center"><img src="docs/images/ai-split-dark.png" alt="A dialog where AI proposes two commits for the changes not yet committed, each with a message that can be edited, and one file left out of both" width="820"></p>

AI answers change with the model you pick and the instructions you write,
and in Catree everyone picks their own. So AI drafts, and you decide.

Nothing is sent until you set up a service in Preferences with your own
API key, and one switch there turns all of it off. Any provider that speaks
the OpenAI-compatible API works, a model running on your own computer
included. Free, no subscription.

Set up as many as five services, in the order you want them asked: when one
does not answer, because its quota ran out or it is busy, the next one is
asked.

So far it has been tried with Gemini and Claude only. ChatGPT, Grok, models
on your own computer and other services are offered but have not been
tested: if one of them does not work,
[please report it](https://github.com/vulcanshen/catree/issues).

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

Catree ships its own git and runs it for everything you do in the app,
instead of reimplementing git. So it does not depend on the git your
computer has, or lacks. It reads the same `~/.gitconfig`, so your settings
apply.

Catree does not read the sign-ins or settings of other tools on your
computer, such as `gh` or `glab`. It signs in on its own, and keeps tokens
and API keys in the keychain of your system.

The terminal in the app is your own shell, as it is anywhere else: it runs
the git your shell finds, signed in the way you set it up.

Once a day Catree asks GitHub which version is the latest, and tells you
when there is a newer one. It sends nothing about you or your repositories,
and downloads and installs nothing: you do. Preferences, About turns the
daily check off.

The log of what failed stays on your computer, and nothing sends it
anywhere. API keys, tokens and passwords are never written to it. It can
hold the paths of your repositories, branch names and remote addresses, so
read it before you pass it on.

Your name and email for commits are git's own settings. Catree shows them
and writes them only where you say: for one repository, or as your default.

## Feedback

Something broken, or missing?
[Open an issue](https://github.com/vulcanshen/catree/issues). For a beta,
reports from Windows and Linux help the most.

A question, an idea, or a theme you made to show? That goes in
[Discussions](https://github.com/vulcanshen/catree/discussions).

## Thanks

To the people who tried Catree where I could not, and said what they saw:

- [yanyi-nita-lin](https://github.com/yanyi-nita-lin), the first to run
  Catree on Windows. Asked for the portable build, found the console
  windows that flashed on every git command and the window buttons that
  vanished in a dark theme, and confirmed each fix.

## Support Catree

Catree is free, with no ads. If it saves you time, you can
[buy me a coffee on Ko-fi](https://ko-fi.com/vulcanshen).

<a href="https://ko-fi.com/vulcanshen"><picture><source media="(prefers-color-scheme: dark)" srcset="docs/images/kofi-beige.png"><img src="docs/images/kofi-dark.png" alt="Support me on Ko-fi" width="200"></picture></a>

## Development

To build Catree from source, see [docs/development.md](docs/development.md).

## License

Catree is free software, released under the
[GNU General Public License, version 3](LICENSE).

The libraries it is built with, and their licenses, are listed in
[THIRD-PARTY.md](THIRD-PARTY.md).

## Trademarks

Catree names GitHub, GitLab and other hosts in plain text and uses none of
their logos. It is an independent project, not affiliated with any of them.
See [TRADEMARKS.md](TRADEMARKS.md).
