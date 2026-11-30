# Catree

開源的 git 圖形介面，支援 macOS、Linux 和 Windows，用 Go 寫成。

[English](README.md)

> **目前狀態：還沒有正式發布。** Catree 只在 macOS 上編譯和使用過，Linux 和
> Windows 的版本還沒測試，也還沒有安裝檔可以下載。想試用的話，請從原始碼編譯。

## 功能

- **線圖**：commit 可以畫成貓腳印或圓點，每條分支有自己的顏色；可以只看目前的分支或
  看全部；可以用訊息、作者、分支、tag、hash 搜尋，也能找出新增或刪掉某段文字的
  commit。
- **日常的 git 操作**：整個檔案、單一區塊或單行的 stage；commit、amend、改訊息；
  分支、tag、stash；merge、rebase、互動式 rebase、cherry-pick、revert、reset；
  fetch、pull、push。
- **復原與重做**：Catree 對分支做的事可以退回去，discard 也會留備份。
- **解衝突**：三欄畫面，兩邊各一欄、中間是結果，可以一段一段選用，也可以直接打字。
- **GitHub 和 GitLab**（自架的主機也可以）：在 app 裡登入；列出、開啟、review、
  合併 PR 和 MR；在程式碼的某幾行留言、提出修改建議、套用別人的建議。
- **檔案歷史與 blame**：blame 可以忽略只改空白的修改，也可以追蹤被搬移的程式碼。
- **比較**：任意幾個 commit 並排比較。
- **worktree 和 submodule**、內建終端機、指令面板、主題，介面有英文和繁體中文。
- **Git LFS**：LFS 的檔案會有標示，diff 顯示的是檔案大小的變化。

### AI（想用再開）

預設是關的。到偏好設定選一家服務、貼上你自己的 API key 才會啟用。只要是相容 OpenAI
格式的服務都能用，包含跑在你自己電腦上的模型。

AI 只提建議。每個按鈕在你按下去之前都會說明會送出什麼；它不會替你 commit、送出或發布
任何東西。

- 依已經 stage 的修改寫 commit 訊息，或寫 PR 的標題和說明。
- 照你寫的 review 原則先把 PR 看過一遍，把發現的問題存成草稿留言，送不送由你決定。
- 建議怎麼解一處衝突。
- 把還沒 commit 的修改拆成幾個 commit。
- 替分支或 stash 建議名稱；squash 的時候，把幾則訊息合寫成一則。
- 摘要一批 commit。這個功能在東西很多的時候才派得上用場：寫 release notes 時整理
  上一個 tag 之後改了什麼、寫週報時整理一週的工作、接手別人的分支時先看個大概。如果只
  是少少幾個小 commit，摘要出來會跟 commit 訊息差不多。

## Catree 不碰的東西

Catree 不會去讀你電腦上其他工具的登入狀態或設定，例如 `gh`、`glab`。它自己登入，
token 和 API key 存在系統的鑰匙圈裡。

Catree 自帶 git，你在 app 介面上做的操作用的都是這一個，所以不管你的電腦有沒有裝
git、裝的是哪一版都能用。它讀的還是同一份 `~/.gitconfig`，你原本的設定照樣有效。

內建終端機就是你自己的 shell，跟你在別處開的一樣：用的是你的 shell 找到的 git，登入
方式也是你原本設定的。

commit 上的名字和 email 是 git 自己的設定。Catree 會顯示出來，並且只在你指定的地方
寫入：單一個 repo，或是這台電腦的預設值。

## 從原始碼編譯

需要 Go 1.27 以上。

```sh
git clone https://github.com/vulcanshen/catree.git
cd catree
make git     # 下載 app 自帶的 git
make run REPO=/某個/git/repo/的路徑
```

沒跑 `make git` 的話，Catree 會用 `PATH` 裡的 git，版本要 2.38 以上。

其他指令：

```sh
make test    # 跑測試
make build   # 打包成 app，輸出到 build/
make help    # 列出所有指令
```

Catree 用 [MyGo](https://github.com/egoist/mygo) 開發，這是 Go 的原生介面工具包。

## 授權

Catree 是自由軟體，以 [GNU General Public License 第 3 版](LICENSE) 釋出。

它用到的函式庫和各自的授權列在 [THIRD-PARTY.md](THIRD-PARTY.md)。

## 商標

Catree 提到 GitHub、GitLab 和其他主機時只用文字名稱，不使用它們的 logo。Catree 是
獨立的專案，跟這些公司沒有任何關係。詳見 [TRADEMARKS.md](TRADEMARKS.md)。
