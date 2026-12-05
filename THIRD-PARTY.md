# Third-party software

Catree is built with the software below. Each is the work of its authors
and is used under its own license, which stays in force for that part.
The full text of each license is in the project it names.

## Built into the app

| Project | License | Copyright |
|---|---|---|
| [MyGo](https://github.com/egoist/mygo) | MIT | © 2026 MyGo contributors |
| [purego](https://github.com/ebitengine/purego) | Apache-2.0 | © The Ebitengine authors |
| [go-text/typesetting](https://github.com/go-text/typesetting) | BSD-3-Clause, or the Unlicense | © 2021 The go-text authors |
| [golang.org/x/image](https://pkg.go.dev/golang.org/x/image) | BSD-3-Clause | © 2009 The Go Authors |
| [golang.org/x/text](https://pkg.go.dev/golang.org/x/text) | BSD-3-Clause | © 2009 The Go Authors |
| [golang.org/x/sys](https://pkg.go.dev/golang.org/x/sys) (some platforms) | BSD-3-Clause | © 2009 The Go Authors |
| [The Go standard library](https://go.dev) | BSD-3-Clause | © 2009 The Go Authors |

All of these licenses allow the software to be part of a program released
under the GNU General Public License, version 3, as Catree is.

## Drawings and colors

| Work | License | What Catree takes from it |
|---|---|---|
| [Lucide](https://lucide.dev) | ISC, with parts from Feather under MIT | Several icons of the toolbar and the panels are Lucide's, or are drawn after them. |
| [Catppuccin](https://catppuccin.com) | MIT | The first four themes that come with the app are its palettes: Catppuccin Latte, Frappé, Macchiato and Mocha. The icon of the app uses the colors of Mocha. |
| [Dracula](https://github.com/dracula/dracula-theme) | MIT | The palette of the themes: Dracula and Alucard. |
| [Tokyo Night](https://github.com/tokyo-night/tokyo-night-vscode-theme) | MIT | The palette of the themes: Tokyo Night, Tokyo Night Storm and Tokyo Night Light. |
| [Gruvbox](https://github.com/morhetz/gruvbox) | MIT/X11, as its README says | The palette of the themes: Gruvbox Dark and Gruvbox Light. |
| [Nord](https://github.com/nordtheme/nord) | MIT | The palette of the theme: Nord. |
| [Solarized](https://github.com/altercation/solarized) | MIT | The palette of the themes: Solarized Dark and Solarized Light. |
| [One Dark](https://github.com/atom/one-dark-syntax) | MIT | The palette of the theme: One Dark. |
| [One Light](https://github.com/atom/one-light-syntax) | MIT | The palette of the theme: One Light. |
| [Rosé Pine](https://github.com/rose-pine/palette) | MIT | The palette of the themes: Rosé Pine, Rosé Pine Moon and Rosé Pine Dawn. |
| [Everforest](https://github.com/sainnhe/everforest) | MIT | The palette of the themes: Everforest Dark and Everforest Light. |
| [Kanagawa](https://github.com/rebelot/kanagawa.nvim) | MIT | The palette of the themes: Kanagawa Wave, Kanagawa Dragon and Kanagawa Lotus. |
| [Ayu](https://github.com/ayu-theme/vscode-ayu) | MIT | The palette of the themes: Ayu Dark, Ayu Mirage and Ayu Light. |
| [Night Owl](https://github.com/sdras/night-owl-vscode-theme) | MIT | The palette of the themes: Night Owl and Light Owl. |
| [Palenight](https://github.com/whizkydee/vscode-palenight-theme) | MIT | The palette of the theme: Palenight. |
| [Tomorrow](https://github.com/chriskempson/tomorrow-theme) | MIT | The palette of the themes: Tomorrow and Tomorrow Night. |
| [Flexoki](https://github.com/kepano/flexoki) | MIT | The palette of the themes: Flexoki Dark and Flexoki Light. |
| [Oceanic Next](https://github.com/voronianski/oceanic-next-color-scheme) | MIT, as its README says | The palette of the theme: Oceanic Next. |

A theme of Catree has twelve neutrals and fourteen colors, by the names
Catppuccin gives them. The colors a palette above has are taken as its
project publishes them; those it has not are made of the ones it has, a
neutral between its background and its text, a color between two of its
own. The names of the themes are their projects', used to say whose
palette it is; Catree is affiliated with none of them.

The paw print, the trail of paw prints, the tag with the head of a cat and
the icon of the app are drawn for Catree, and are part of it.

## The terminal

The terminal in the app is drawn by MyGo with
[libghostty-vt](https://github.com/ghostty-org/ghostty), the part of Ghostty
that reads what a terminal is sent (MIT, © 2024 Mitchell Hashimoto, Ghostty
contributors). It ships with the app as a library of its own.

## Shipped with the app, and run by it

Catree runs **git** as a separate program for everything it does to a
repository, and ships the one it runs: the build of
[dugite-native](https://github.com/desktop/dugite-native) v2.56.1, which
is git 2.56.1 with the two programs below. `scripts/git.sh` fetches it and
checks it against the checksum dugite-native publishes.

| Program | License | Source |
|---|---|---|
| [git](https://git-scm.com) | GPL-2.0 | <https://github.com/git/git/tree/v2.56.1>, built as <https://github.com/desktop/dugite-native/tree/v2.56.1> builds it |
| [Git LFS](https://git-lfs.com) | MIT | <https://github.com/git-lfs/git-lfs> |
| [Git Credential Manager](https://github.com/git-ecosystem/git-credential-manager) | MIT | <https://github.com/git-ecosystem/git-credential-manager> |

The Windows build also carries the programs git needs there, from
[Git for Windows](https://gitforwindows.org), each under its own license.

The texts of these licenses, and of those of Lucide, Catppuccin, the other
themes and Ghostty, are in [licenses](licenses), and ship with the app beside this file. Git stays a program of its own: Catree starts it and
reads what it prints, and is not linked with it.

An app built from the sources without `make git` runs the git already
installed on the computer.

## Used to build and package, not shipped

The MyGo build tool also uses
[klauspost/compress](https://github.com/klauspost/compress) (BSD-3-Clause,
MIT and Apache-2.0 parts), [ulikunitz/xz](https://github.com/ulikunitz/xz)
(BSD-3-Clause), [go.digitalxero.dev/rpm](https://go.digitalxero.dev/rpm)
(MIT), [ProtonMail/go-crypto](https://github.com/ProtonMail/go-crypto)
(BSD-3-Clause), [cloudflare/circl](https://github.com/cloudflare/circl)
(BSD-3-Clause), and golang.org/x/crypto and golang.org/x/net
(BSD-3-Clause).
