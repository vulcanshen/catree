# catree — run / test / build
#
# 跑 `make`（或 `make help`）列出所有指令。都在 repo 根目錄執行，不用 cd。

.DEFAULT_GOAL := help

REPO   ?= basic
LINES  ?= 2000
STEP   ?= 3
FRAMES ?= 600
STATS  ?= 8

GRAPH  := spikes/graph
MERGE  := spikes/merge
DUGITE := spikes/dugite
SPIKES := $(GRAPH) $(MERGE) $(DUGITE)

# What this computer alone has to say, which git ignores: SIGN, most of all.
-include .local/dev.mk

# SIGN is the identity that signs the app run here, on macOS: the SHA-1 of
# a certificate for development (`security find-identity -v -p codesigning`).
# Signed so, the app is the same app to the system each time it is built,
# and the keychain asks once whether it may read what it keeps there, not
# at every start. Without it the app is not signed, and is asked each time.
SIGN    ?=
DEV_BIN := .local/bin/catree
DEV_ID  := io.github.vulcanshen.catree.dev
# The app run here keeps its settings here, apart from those of the app
# installed on this computer.
DEV_DATA := $(abspath .local/data)

# REPO is one of the repositories of .local/repos, by its name, or a path.
REPOS    := .local/repos
REPO_DIR := $(abspath $(if $(wildcard $(REPOS)/$(REPO)/.git),$(REPOS)/$(REPO),$(REPO)))

# The git that ships with the app, when `make git` has fetched it: the app
# run here runs it too, for its own commands. Without it, the git of this
# computer runs.
GIT_DIR := $(wildcard $(abspath resources/$(shell go env GOOS)-$(shell go env GOARCH)/git))

.PHONY: help
help: ## 列出所有指令
	@awk 'BEGIN {FS = ":.*## "} /^##@/ {printf "\n%s\n", substr($$0, 5)} /^[a-zA-Z_-]+:.*## / {printf "  \033[36m%-14s\033[0m %s\n", $$1, $$2}' $(MAKEFILE_LIST)

##@ app

.PHONY: run
run: generate ## 開 Catree：make run [REPO=<測試用 repo 的名字，或任何 git repo 的路徑>]，預設開 basic
	@test -e "$(REPO_DIR)/.git" || { echo "沒有 $(REPO_DIR)：先跑 make repos，或把 REPO 設成一個 git repo 的路徑" >&2; exit 1; }
	@mkdir -p $(dir $(DEV_BIN))
	go build -o $(DEV_BIN) .
	@test -z "$(SIGN)" || codesign --force --sign "$(SIGN)" --identifier $(DEV_ID) $(DEV_BIN)
	CATREE_GIT="$(GIT_DIR)" CATREE_DATA="$(DEV_DATA)" $(DEV_BIN) "$(REPO_DIR)"

.PHONY: dev
dev: ## 開 Catree，改程式碼或語言檔會自動重新載入（開的是 catree 自己這個 repo，別在上面測會改 repo 的功能）
	go tool mygo dev

.PHONY: repos
repos: ## 在 .local/repos 重建測試用的 repo：make repos [NAMES="basic hooks"]，不寫就全部重建
	sh scripts/mkrepos.sh $(REPOS) $(NAMES)

.PHONY: generate
generate: ## 語言檔（locales/*.json）改過後，重新產生 locales/catalog_gen.go
	go tool mygo generate

.PHONY: icon
icon: ## 重畫 app 圖示（scripts/icon/make.py → resources/icon.png），需要 rsvg-convert
	python3 scripts/icon/make.py
	mkdir -p resources
	rsvg-convert -w 1024 -h 1024 scripts/icon/icon.svg -o resources/icon.png

.PHONY: git
git: ## 下載 app 自帶的 git（dugite-native）到 resources/<平台>/git：make git [PLATFORM=windows-amd64]，不寫就是這台電腦的平台
	sh scripts/git.sh $(PLATFORM)

.PHONY: build
build: ## 打包成 app（輸出到 build/），不簽章也不公證：只能在這台電腦開
	go tool mygo build -skip-notarize

# RELEASE_SIGN is the identity that signs what is published, on macOS: the
# SHA-1 of a Developer ID Application certificate, in .local/dev.mk. The
# notary is asked with the profile mygo.json names, which is made once:
#   xcrun notarytool store-credentials catree-notary --apple-id <Apple ID> --team-id <team>
RELEASE_SIGN ?=

.PHONY: release
release: ## 打包要發布的 macOS app：Developer ID 簽章、送 Apple 公證（要在 .local/dev.mk 設 RELEASE_SIGN）
	@test -n "$(RELEASE_SIGN)" || { echo "要在 .local/dev.mk 設 RELEASE_SIGN=<Developer ID Application 憑證的 SHA-1>" >&2; exit 1; }
	@test -n "$(GIT_DIR)" || { echo "沒有自帶的 git：先跑 make git" >&2; exit 1; }
	go tool mygo build -platform darwin/arm64 -sign "$(RELEASE_SIGN)"

.PHONY: test
test: ## 跑 app 的測試（有下載自帶的 git 就用它跑）
	CATREE_GIT="$(GIT_DIR)" go test -count=1 ./...

.PHONY: vet
vet: ## gofmt 檢查加 go vet（app 和小測試）
	@test -z "$$(gofmt -l main.go internal $(SPIKES))" || { gofmt -l main.go internal $(SPIKES); exit 1; }
	go vet ./...
	@for d in $(SPIKES); do go -C $$d vet ./... || exit 1; done

.PHONY: snapshot
snapshot: ## 不開視窗，把主畫面畫成圖：make snapshot OUT=<png 路徑> [DIFF=1 看 diff 畫面，WIP=1 看 staging 畫面]
	@test -n "$(OUT)" || { echo "要設 OUT=<png 路徑>" >&2; exit 1; }
	CATREE_SNAPSHOT="$(abspath $(OUT))" CATREE_SNAPSHOT_DIFF=$(DIFF) CATREE_SNAPSHOT_WIP=$(WIP) go test -count=1 -run TestSnapshot ./internal/app

##@ 開工前的小測試（spikes/）

.PHONY: spike-graph
spike-graph: ## 線圖：make spike-graph REPO=<測試用 repo 的名字或路徑>
	go -C $(GRAPH) run . "$(REPO_DIR)"

.PHONY: spike-merge
spike-merge: ## 三欄解衝突加 commit 訊息框：make spike-merge [LINES=2000]
	go -C $(MERGE) run . $(LINES)

.PHONY: spike-graph-bench
spike-graph-bench: ## 線圖自動捲動，跑完印出每格時間：make spike-graph-bench REPO=<路徑> [STEP=3 FRAMES=600 STATS=8]
	CATREE_AUTOSCROLL=$(STEP) CATREE_FRAMES=$(FRAMES) MYGO_FRAME_STATS=$(STATS) go -C $(GRAPH) run . "$(REPO_DIR)"

.PHONY: spike-merge-bench
spike-merge-bench: ## 三欄自動捲動 600 格，STEP 是每格捲幾個 DIP：make spike-merge-bench STEP=20 LINES=4000
	CATREE_AUTOSCROLL=$(STEP) MYGO_FRAME_STATS=$(STATS) go -C $(MERGE) run . $(LINES)

.PHONY: spike-test
spike-test: ## 跑小測試的測試（自帶 git 的測試要設 DUGITE_DIR，沒設會略過）
	@for d in $(SPIKES); do go -C $$d test -count=1 ./... || exit 1; done

.PHONY: spike-dugite
spike-dugite: ## 驗證自帶的 git：make spike-dugite DUGITE_DIR=<解開的 dugite-native 目錄>
	@test -n "$(DUGITE_DIR)" || { echo "要設 DUGITE_DIR=<解開的 dugite-native 目錄>" >&2; exit 1; }
	DUGITE_DIR="$(abspath $(DUGITE_DIR))" go -C $(DUGITE) test -count=1 -v ./...
