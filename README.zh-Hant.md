<p align="right"><a href="README.md">English</a> · 繁體中文</p>

<p align="center"><img src="docs/images/icon.png" alt="" width="128"></p>

<h1 align="center">Catree</h1>

<p align="center">你的 git 歷史，並排攤開。<br>開源的 git 圖形介面，支援 macOS、Windows 和 Linux，線圖上還有貓腳印。</p>

<p align="center"><a href="https://github.com/vulcanshen/catree/releases"><b>下載 beta 版</b></a></p>

<p align="center"><a href="#下載">安裝</a> · <a href="#功能">功能</a> · <a href="#ai-幫你做不幫你決定">AI</a> · <a href="#catree-不碰的東西">隱私</a> · <a href="#回報問題">回報問題</a></p>

<p align="center"><img src="docs/images/across-dark.png" alt="Catree 的線圖轉成橫的：每個 commit 是一欄，下面是它的訊息和改到的檔案" width="820"></p>

不用再一個一個點開 commit。Catree 把歷史橫著攤開，每個 commit 一欄、改到的檔案列在
下面；也能挑任意幾個 commit 並排比較。日常的 git 工作也都在這裡：stage 和 commit、
開分支和合併、解衝突，還有在 GitHub 和 GitLab 上 review PR。它自帶 git，不用另外安裝
任何東西。

## 下載

Catree 目前是 **beta 版**：在 macOS 上每天都在用，功能正常；Windows 和 Linux 上
用得還很少。安裝檔在 [releases 頁面](https://github.com/vulcanshen/catree/releases)。

| 系統 | 檔案 | 說明 |
| --- | --- | --- |
| macOS 13 以上，Apple Silicon | `.dmg` | 已簽章並通過 Apple 公證。不支援 Intel 的 Mac。 |
| Windows，x64 | [Microsoft Store](https://apps.microsoft.com/detail/9MVDLGBWCM2C)，或 `portable.zip` | 從 Store 安裝會自動更新；新版要等 Microsoft 審核，所以 Store 上的可能慢一版。zip 免安裝：解壓縮後直接開 `Catree.exe`。zip 沒有簽章，第一次執行時 Windows 會跳出警告：按「其他資訊」，再按「仍要執行」。 |
| Linux，x64 或 ARM64 | `.deb`、`.rpm` 或 `.tar.gz` | `.tar.gz` 用裡面的 `install.sh` 安裝，只裝給你自己這個使用者。 |

也可以用套件管理工具安裝：

```sh
# macOS，用 Homebrew
brew install --cask vulcanshen/tap/catree

# Windows，用 Scoop
scoop bucket add vulcanshen https://github.com/vulcanshen/scoop-bucket
scoop install catree
```

## 功能

- **橫式線圖**：把線圖轉成橫的，每個 commit 是一欄，完整的 commit 訊息和它改到的
  檔案就列在下面。不用一個一個點開，就能看完一條分支上每個 commit 做了什麼。
- **挑任意 commit 來比**：不必相鄰，挑出你在意的幾個，由舊到新並排，數量不限。選一個
  檔案就能看它在每個 commit 裡的樣子，也能把任何一個 commit 設成比較基準。在 app 裡
  這個畫面叫 Diff。
- **線圖**：commit 可以畫成貓腳印或圓點，每條分支有自己的顏色；可以只看目前的分支或
  看全部；可以用訊息、作者、分支、tag、hash 搜尋，也能找出新增或刪掉某段文字的
  commit。搜尋可以只留下找到的，其他的都收起來。
- **復原與重做**：rebase 錯分支、reset 過頭？Catree 對分支做的事都能復原、重做，
  discard 也會留備份，不用去翻 reflog。已經送到遠端的東西，例如 push 或已合併的 PR，
  不會被收回。
- **日常的 git 操作**：整個檔案、單一區塊或單行的 stage；commit、amend、改訊息；
  分支、tag、stash；merge、rebase、互動式 rebase、cherry-pick、revert、reset；
  fetch、pull、push。
- **解衝突**：三欄畫面，兩邊各一欄、中間是結果，可以一段一段選用，也可以直接打字。
- **GitHub 和 GitLab**（自架的主機也可以）：在 app 裡登入；列出、開啟、review、
  合併 PR 和 MR；在程式碼的某幾行留言、提出修改建議、套用別人的建議。
- **檔案歷史與 blame**：blame 可以忽略只改空白的修改，也可以追蹤被搬移的程式碼。
- **worktree 和 submodule**、內建終端機、指令面板，介面有英文和繁體中文。
- **35 個 theme**，深色淺色都有：Catppuccin、Dracula、Tokyo Night、Gruvbox、Nord、
  Solarized、Rosé Pine 等等。也可以複製一個來改成自己的。
- **出錯紀錄**：失敗的 git 指令、push 或 AI 請求會連同當時的訊息留下來，可以匯出成
  檔案附在回報裡。
- **Git LFS**：LFS 的檔案會有標示，diff 顯示的是檔案大小的變化。

<p align="center"><img src="docs/images/compare-dark.png" alt="三個 commit 由舊到新並排，列出每個跟基準不一樣的檔案，並在每個 commit 下面顯示同一個檔案" width="820"></p>

## AI 幫你做，不幫你決定

<p align="center"><img src="docs/images/ai-split-dark.png" alt="AI 把還沒 commit 的修改拆成兩個 commit 的對話框，每個都有可以修改的訊息，另有一個檔案沒被放進任何一個" width="820"></p>

AI 的回答會隨你選的模型、你寫的 instructions 而不同；在 Catree 裡，每個人選的都
不一樣。所以 AI 負責起草，決定由你。

你到偏好設定用自己的 API key 設定好服務之前，不會傳任何內容出去；那裡也有一個開關
可以把 AI 整個關掉。只要是相容 OpenAI 格式的服務都能用，包含跑在你自己電腦上的模型。
免費，不必另外訂閱。

最多可以設定五個服務，照你排的順序使用：前一個沒回應（例如額度用完或忙線），就換
下一個。

目前實際測試過的只有 Gemini 和 Claude。ChatGPT、Grok、自己電腦上的模型和其他服務雖然
可以選，但還沒有測試過：如果有哪一個不能用，
請[回報給我](https://github.com/vulcanshen/catree/issues)。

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

你在 app 裡做的每個操作，都交給 Catree 自帶的 git 執行，而不是自己重寫一套 git
邏輯。所以不管你的電腦有沒有裝 git、裝的是哪一版都能用。它讀的還是同一份
`~/.gitconfig`，你原本的設定照樣有效。

Catree 不會去讀你電腦上其他工具的登入狀態或設定，例如 `gh`、`glab`。它自己登入，
token 和 API key 存在系統的鑰匙圈裡。

內建終端機就是你自己的 shell，跟你在別處開的一樣：用的是你的 shell 找到的 git，登入
方式也是你原本設定的。

Catree 每天會向 GitHub 查詢一次最新的版本，有新版時通知你。它不會送出任何關於你或
你的 repo 的資料，也不會下載或安裝任何東西，更新由你自己來。到偏好設定的「關於」可以
關掉每天的自動檢查。

出錯紀錄只存在你的電腦上，不會自動傳到任何地方。API key、token 和密碼不會寫進去；
裡面可能有 repo 的路徑、分支名稱和遠端網址，傳給別人之前請先看過。

commit 上的名字和 email 是 git 自己的設定。Catree 會顯示出來，並且只在你指定的地方
寫入：單一個 repo，或是這台電腦的預設值。

## 回報問題

哪裡壞了，或少了什麼功能，歡迎[開 issue](https://github.com/vulcanshen/catree/issues)。
現在是 beta 階段，Windows 和 Linux 上的回報最有幫助。

想問問題、提想法，或分享你做的主題，請到
[Discussions](https://github.com/vulcanshen/catree/discussions)。

## 致謝

感謝這些人在我測不到的地方試用 Catree，並把看到的狀況告訴我：

- [yanyi-nita-lin](https://github.com/yanyi-nita-lin)：第一位在 Windows 上執行 Catree 的人。
  免安裝版是他提出的需求；每次執行 git 就閃出命令列視窗、深色主題下視窗按鈕看不見，
  這兩個問題都是他發現的，修好之後也是他一一確認。

## 支持 Catree

Catree 免費、沒有廣告。如果它幫你省了時間，可以
[到 Ko-fi 請我喝杯咖啡](https://ko-fi.com/vulcanshen)。

<a href="https://ko-fi.com/vulcanshen"><picture><source media="(prefers-color-scheme: dark)" srcset="docs/images/kofi-beige.png"><img src="docs/images/kofi-dark.png" alt="到 Ko-fi 支持我" width="200"></picture></a>

## 開發

想從原始碼編譯 Catree，請看 [docs/development.zh-Hant.md](docs/development.zh-Hant.md)。

## 授權

Catree 是自由軟體，以 [GNU General Public License 第 3 版](LICENSE) 釋出。

它用到的函式庫和各自的授權列在 [THIRD-PARTY.md](THIRD-PARTY.md)。

## 商標

Catree 提到 GitHub、GitLab 和其他主機時只用文字名稱，不使用它們的 logo。Catree 是
獨立的專案，跟這些公司沒有任何關係。詳見 [TRADEMARKS.md](TRADEMARKS.md)。
