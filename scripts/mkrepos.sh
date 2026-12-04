#!/bin/sh
# Makes repositories to try Catree on, each from scratch:
#
#	scripts/mkrepos.sh <directory> [name...]
#
# Without names it makes them all. `make repos` runs it on .local/repos,
# which git ignores.
#
#	basic     branches, merges, a tag, a stash, a remote it is ahead of,
#	          and changes not committed
#	empty     no commit yet, one file to add
#	branches  merged and unmerged branches, upstreams, both kinds of tags
#	wide      thirty branches side by side
#	spans     branches that leave and come back across many lanes
#	long      three thousand commits, a branch merged every hundred
#	hooks     a pre-commit hook that refuses TODO, a commit-msg hook that
#	          wants a capital letter
#	conflict  a merge stopped by conflicts
#	unicode   Chinese and spaces in file names, messages and branches, a
#	          binary file
#	parts     a file with two changes far apart, not committed, to stage
#	          one at a time
#	history   a file written by two people over several commits and
#	          renamed on the way, with a line not committed yet, and
#	          commits to search for
#	rework    commits to reorder, join, reword and drop: two pushed to a
#	          remote and four not, and a file with several lines changed
#	          and not committed, to stage or discard line by line
#	sync      a remote with commits not fetched yet: main is behind it,
#	          diverged has commits on both sides, fresh was never pushed,
#	          clash conflicts with main
#	upstream  a branch, fix-login, that follows a branch of another name
#	          on the remote, bugfix/login, with a commit to push
#	stops     commits that stop on conflicts: on main, cherry-pick
#	          "Reword alpha on feature" or revert "Change beta"; on
#	          feature, rebase onto main
set -e

ROOT="$1"
[ -n "$ROOT" ] || { echo "usage: $0 <directory> [name...]" >&2; exit 2; }
shift
mkdir -p "$ROOT"
ROOT=$(cd "$ROOT" && pwd)
ALL="basic empty branches wide spans long hooks conflict unicode sync parts history rework upstream stops"

# The same commits every time, whoever runs it.
export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1
export GIT_AUTHOR_NAME=Ada GIT_AUTHOR_EMAIL=ada@example.com
export GIT_COMMITTER_NAME=Ada GIT_COMMITTER_EMAIL=ada@example.com
T=1767225600 # 2026-01-01, an hour more for every commit
tick() {
	T=$((T + 3600))
	export GIT_AUTHOR_DATE="$T +0000" GIT_COMMITTER_DATE="$T +0000"
}

# start <name>: an empty repository to work in.
start() {
	D="$ROOT/$1"
	rm -rf "$D" "$D.remote"
	mkdir -p "$D"
	cd "$D"
	git init -q -b main
}

# c <file> <line> <message>: add a line to a file and commit it.
c() {
	tick
	mkdir -p "$(dirname "$1")"
	printf '%s\n' "$2" >>"$1"
	git add -A
	git commit -q -m "$3"
}

# as <name> <email>: who makes the next commits.
as() {
	export GIT_AUTHOR_NAME="$1" GIT_AUTHOR_EMAIL="$2" GIT_COMMITTER_NAME="$1" GIT_COMMITTER_EMAIL="$2"
}

merge() {
	tick
	git merge -q --no-ff --no-edit "$@"
}

make_basic() {
	start basic
	c README.md "# demo" "Start the demo"
	c notes.txt "a" "Add notes"
	git checkout -q -b feature
	as Grace grace@example.com
	c feature.txt "one" "Add the feature"
	c feature.txt "two" "Grow the feature"
	git checkout -q main
	as Ada ada@example.com
	c README.md "More." "Say more"
	git checkout -q -b hotfix
	c fix.txt "fix" "Fix the crash"
	git checkout -q main
	merge feature
	git tag v0.1.0
	merge hotfix
	git checkout -q -b topic
	c topic.txt "topic" "Try a topic"
	git checkout -q feature
	as Grace grace@example.com
	c feature.txt "three" "Feature keeps going"
	git checkout -q main
	as Ada ada@example.com
	c README.md "And more." "Say even more

A commit with a body, to see how the right panel shows one:
several lines, and a list.

- first
- second"
	git init -q --bare "$D.remote"
	git remote add origin "$D.remote"
	git push -q -u origin main feature
	c README.md "Ahead." "Get ahead of origin"
	printf 'stashed\n' >>README.md
	git stash push -q -m "Half a thought"
	printf 'local change\n' >>notes.txt
	printf 'staged change\n' >>fix.txt
	git add fix.txt
	printf 'new\n' >untracked.txt
}

make_empty() {
	start empty
	printf '# New project\n' >README.md
}

make_branches() {
	start branches
	c README.md "# branches" "Start"
	c README.md "more" "Second"
	git tag v1.0
	tick
	git tag -a -m "The second release" v2.0
	git init -q --bare "$D.remote"
	git remote add origin "$D.remote"
	git push -q -u origin main

	# Merged: deleting it takes nothing off the graph.
	git checkout -q -b merged
	c a.txt "a" "Work that was merged"
	git checkout -q main
	merge merged

	# Not merged, pushed: its commits stay on origin's branch.
	git checkout -q -b pushed
	c b.txt "b" "Work that was pushed"
	git push -q -u origin pushed

	# Not merged, not pushed: its commits are on nothing else.
	git checkout -q -b fix/login main
	c c.txt "c" "Fix the login"
	c c.txt "cc" "Fix it again"
	c c.txt "ccc" "And once more"

	git checkout -q -b a-branch-with-a-rather-long-name-to-see-how-it-is-cut main
	c d.txt "d" "A commit on the long branch"

	# Only on the remote: no local branch for it.
	git checkout -q -b remote-only main
	c e.txt "e" "Only on the remote"
	git push -q origin remote-only
	git checkout -q main
	git branch -q -D remote-only
}

make_wide() {
	start wide
	c README.md "# wide" "Start"
	for round in 1 2 3; do
		for i in $(seq -w 1 30); do
			if [ "$round" = 1 ]; then
				git checkout -q -b "branch-$i" main
			else
				git checkout -q "branch-$i"
			fi
			c "file-$i.txt" "$round" "Branch $i, commit $round"
		done
	done
	git checkout -q main
	for i in 03 11 19 27; do merge "branch-$i"; done
}

make_spans() {
	start spans
	c README.md "# spans" "First"
	c README.md "2" "Second"
	git tag second
	c README.md "3" "Third"
	# Eight branches off the first three commits, still going at the end:
	# each keeps a lane between main and what main merges.
	for i in 1 2 3 4 5 6 7 8; do
		case $((i % 3)) in
		0) base=main ;;
		1) base=main~2 ;;
		2) base=second ;;
		esac
		git checkout -q -b "open-$i" "$base"
		c "open-$i.txt" "1" "Start open-$i"
	done
	# Two that main merges, across all of those.
	git checkout -q -b far second
	c far.txt "1" "Start far"
	c far.txt "2" "More on far"
	git checkout -q -b farther main
	c farther.txt "1" "Start farther"
	git checkout -q main
	merge far
	c README.md "4" "Fourth"
	merge farther
	# The open ones go on after the merges, so they are listed first.
	for i in 1 2 3 4 5 6 7 8; do
		git checkout -q "open-$i"
		c "open-$i.txt" "2" "Go on with open-$i"
	done
	git checkout -q main
	c README.md "5" "Fifth"
	git branch -q -d far farther
}

make_long() {
	start long
	# Written as a stream for git fast-import: thousands of commits in a
	# moment, where a commit at a time would take minutes.
	awk -v t="$T" '
	function commit(ref, msg, file, from, merge) {
		n++; t += 600
		printf "commit %s\nmark :%d\ncommitter Ada <ada@example.com> %d +0000\n", ref, n, t
		printf "data %d\n%s\n", length(msg) + 1, msg
		if (from) printf "from :%d\n", from
		if (merge) printf "merge :%d\n", merge
		body = "line " n
		printf "M 100644 inline %s\ndata %d\n%s\n\n", file, length(body) + 1, body
		return n
	}
	BEGIN {
		main = commit("refs/heads/main", "Start", "README.md", 0, 0)
		for (i = 2; i <= 3000; i++) {
			if (i % 100 == 0) {
				side = commit("refs/heads/side", "Side work " i, "side.txt", main, 0)
				side = commit("refs/heads/side", "More side work " i, "side.txt", side, 0)
				main = commit("refs/heads/main", "Commit " i, "file" (i % 7) ".txt", main, 0)
				main = commit("refs/heads/main", "Merge side work " i, "README.md", main, side)
			} else {
				main = commit("refs/heads/main", "Commit " i, "file" (i % 7) ".txt", main, 0)
			}
			if (i % 500 == 0) printf "reset refs/tags/v%d\nfrom :%d\n\n", i / 500, main
		}
	}' | git fast-import --quiet
	git branch -q -D side
	git reset -q --hard main
}

make_hooks() {
	start hooks
	c README.md "# hooks" "Start"
	cat >.git/hooks/pre-commit <<'EOF'
#!/bin/sh
# Refuses a commit that adds a TODO.
if git diff --cached | grep -q '^+.*TODO'; then
	echo "pre-commit: a staged change adds a TODO:"
	git diff --cached --name-only | sed 's/^/  /'
	echo "Take it out, or finish it, then commit again."
	exit 1
fi
EOF
	cat >.git/hooks/commit-msg <<'EOF'
#!/bin/sh
# Wants the subject to start with a capital letter.
if ! head -1 "$1" | grep -q '^[A-Z]'; then
	echo "commit-msg: start the subject with a capital letter."
	exit 1
fi
EOF
	chmod +x .git/hooks/pre-commit .git/hooks/commit-msg
	printf 'fine\n' >passes.txt
	printf '// TODO: finish this\n' >refused.txt
}

make_conflict() {
	start conflict
	printf 'x\nb\nc\nd\ne\nx1\nx2\nx3\nx4\nf\ng\n' >conflict.txt
	printf 'only one side changes this\n' >clean.txt
	tick
	git add -A
	git commit -q -m "Start"
	git checkout -q -b incoming
	printf 'x\nB from incoming\nc\nd\ne\nx1\nx2\nx3\nx4\nF from incoming\ng\n' >conflict.txt
	printf 'data\000from incoming\n' >blob.bin
	tick
	git add -A
	git commit -q -m "Change conflict.txt on incoming"
	c clean.txt "incoming adds a line" "Change clean.txt on incoming"
	git checkout -q main
	printf 'x\nB from main\nc\nd\ne\nx1\nx2\nx3\nx4\nF from main\ng\n' >conflict.txt
	printf 'data\000from main\n' >blob.bin
	tick
	git add -A
	git commit -q -m "Change conflict.txt on main"
	tick
	git merge -q --no-edit incoming >/dev/null 2>&1 || true # stops on the conflicts
}

make_unicode() {
	start unicode
	as 沈小明 ming@example.com
	c 說明.md "# 專案說明" "開始：加入說明"
	c "docs/安裝 步驟.md" "先裝 git" "加入安裝步驟"
	git checkout -q -b 功能/登入
	c "src/登入.go" "package 登入" "加入登入功能 🚀"
	git checkout -q main
	as "José Ñandú" jose@example.com
	c "name with spaces.txt" "spaces" "Añade un archivo con espacios"
	printf '\211PNG\r\n\032\n\000\000\000\rIHDR' >圖示.png
	tick
	git add -A
	git commit -q -m "加入圖示（二進位檔）"
	tick
	git mv 說明.md README.md
	git commit -q -m "把說明改名成 README"
	git tag 版本-1.0
	printf '還沒 commit 的修改\n' >>README.md
}

# behind <branch> <file> <message>: a commit of the branch that only the
# remote has, as someone else pushed it; the repository has not fetched it.
behind() {
	old=$(git rev-parse "$1")
	git checkout -q "$1"
	as Grace grace@example.com
	c "$2" "from elsewhere" "$3"
	as Ada ada@example.com
	git push -q origin "$1"
	git reset -q --hard "$old"
	git update-ref "refs/remotes/origin/$1" "$old"
}

make_parts() {
	start parts
	seq 1 40 >list.txt
	tick
	git add -A
	git commit -q -m "Add a list"
	c notes.txt "a note" "Add notes"
	seq 1 40 | sed -e 's/^3$/three/' -e 's/^37$/thirty-seven/' >list.txt
}

make_history() {
	start history
	c README.md "# history" "Start"
	c recipe.txt "Flour" "Start the recipe"
	c recipe.txt "Water" "Add the water"
	as Grace grace@example.com
	c recipe.txt "Yeast" "Add the yeast"
	c README.md "A recipe, line by line." "Describe the recipe"
	as Ada ada@example.com
	tick
	git mv recipe.txt bread.txt
	git commit -q -m "Rename the recipe to bread"
	as Grace grace@example.com
	tick
	sed -e 's/^Water$/Warm water/' bread.txt >bread.tmp && mv bread.tmp bread.txt
	git commit -q -am "Fix the water"
	as Ada ada@example.com
	c bread.txt "Salt" "Add the salt"
	git checkout -q -b oven
	c oven.txt "220 degrees" "Note the oven"
	git checkout -q main
	printf '%s\n' "Olive oil" >>bread.txt
}

make_rework() {
	start rework
	c README.md "# rework" "Start"
	seq 1 12 >list.txt
	tick
	git add -A
	git commit -q -m "Add a list"
	git init -q --bare "$D.remote"
	git remote add origin "$D.remote"
	git push -q -u origin main
	c soup.txt "Onion" "Start the soup"
	c soup.txt "Carot" "Add the carrot, misspelled"
	c notes.txt "Buy salt" "Note the salt"
	c soup.txt "Stock" "Add the stock"
	seq 1 12 | sed -e "s/^2\$/two/" -e "s/^5\$/five/" -e "s/^6\$/six/" -e "s/^7\$/seven/" -e "s/^11\$/eleven/" >list.txt
}

make_sync() {
	start sync
	c README.md "# sync" "Start"
	c README.md "more" "Second"
	git init -q --bare "$D.remote"
	git remote add origin "$D.remote"
	git checkout -q -b diverged
	git push -q -u origin main diverged
	behind main a.txt "Fix a bug elsewhere"
	behind diverged d.txt "Work pushed by someone else"
	git checkout -q diverged
	c mine.txt "mine" "My own work"
	git checkout -q -b clash main~1
	c README.md "something else" "Change the same line"
	git checkout -q -b fresh main
	c fresh.txt "fresh" "Never pushed"
	git checkout -q main
}

make_upstream() {
	start upstream
	c README.md "# upstream" "Start"
	git init -q --bare "$D.remote"
	git remote add origin "$D.remote"
	git push -q -u origin main
	git checkout -q -b fix-login
	git push -q origin fix-login:bugfix/login
	git branch -q --set-upstream-to=origin/bugfix/login
	c login.txt "fixed" "Fix the login"
}

# w <text> <message>: write notes.txt anew and commit it.
w() {
	tick
	printf "$1" >notes.txt
	git add -A
	git commit -q -m "$2"
}

make_stops() {
	start stops
	w 'title\n\nalpha\n\nmiddle\n\nbeta\n\nend\n' "Start"
	git checkout -q -b feature
	w 'title\n\nalpha from feature\n\nmiddle\n\nbeta\n\nend\n' "Reword alpha on feature"
	c extra.txt "extra" "Add extra on feature"
	git checkout -q main
	w 'title\n\nalpha\n\nmiddle\n\nbeta, first\n\nend\n' "Change beta"
	w 'title\n\nalpha\n\nmiddle\n\nbeta, second\n\nend\n' "Change beta again"
	w 'title\n\nalpha from main\n\nmiddle\n\nbeta, second\n\nend\n' "Reword alpha on main"
}

for name in ${*:-$ALL}; do
	case " $ALL " in
	*" $name "*) ;;
	*)
		echo "no repository named $name: $ALL" >&2
		exit 2
		;;
	esac
	as Ada ada@example.com
	"make_$name"
	echo "made $ROOT/$name"
done
