# 開工前的小測試：結果

2026-11-24 在 M3 Pro（macOS 27.2，60 Hz 外接螢幕）上做的。對應 `idea.md`「開工前的小測試」五項。

## 結論

MyGo 在 macOS 上通過了能測的每一項，沒有遇到需要換成 GPUI 的理由。還不能定案，因為下面這些沒有驗：

- Windows 的捲動效能：GitHub Actions 的 runner 沒有實體 GPU，上面量到的每格時間不能當真。
- Windows 和 Linux 用真的輸入法打繁體中文：只跑過 MyGo 測試器模擬的組字，要人實際打。macOS 已實際打過，編輯器和 commit 訊息框都正常。
- 120 Hz：測試都在 60 Hz 螢幕上。
- Linux 實體機加 GPU：只在容器和 runner 的虛擬螢幕上跑過，用 CPU 繪製。

GitHub Actions（Windows x64、Windows arm64、Ubuntu 22.04 x64、Ubuntu 24.04 arm64）上通過的：自帶的 git 全部檢查、兩個小測試的無視窗測試、線圖視窗開得起來並畫完 300 格。

## 各項結果

| 項目 | 結果 | 程式 |
|---|---|---|
| 1. git 的 repo（86,419 個 commit）線圖捲動 | macOS 通過：60 Hz 沒掉格，每格運算約 4 到 7 ms | `graph/` |
| 2. 百萬個 commit，邊捲邊載 | macOS 通過：Android frameworks/base（1,064,617 個），0.7 秒出現第一批列，在第 100 萬列附近捲跟開頭一樣快 | `graph/` |
| 3. 三欄解衝突 | macOS 通過：對齊、同步捲動、中間可編輯、兩側唯讀；4,000 行的檔案每格 7 ms | `merge/` |
| 4. 中文輸入法 | macOS 通過（實際打過）；Windows、Linux 只過了模擬的組字測試 | `merge/` 的 `TestCompose` |
| 5. 自帶的 git（dugite-native 2.56.1） | macOS、Windows 通過（只用它自帶的 `sh.exe` 就跑得動 shell 寫的 hook）；Linux 有條件通過 | `dugite/` |

## 要帶進正式設計的事

**線圖**

- repo 要有 commit-graph 檔：百萬 commit 的 repo 沒有它時，`git log --topo-order` 吐出第一列要 12 秒，有了是 0.6 秒。寫一次約 10 秒、62 MB。
- commit 資料要用緊湊的格式存：直接存字串時，百萬個 commit 佔 708 MB。
- 線圖排版要另外設計：這裡用的簡單分道法在 Android 的歷史上最寬到 29,520 道。
- 一格跳很多列時（每格 300 列）MyGo 的版面計算要 11 到 22 ms 以上，拖捲軸快速拉動可能掉格，原因還沒查。
- `Element.Clip()` 不會裁 `Draw` 畫的內容，要在 `Draw` 裡呼叫 `Painter.Clip`。

**解衝突**

- 對齊用的行間區塊（`editor.State.SetBlocks`）在 v0.10.0 還沒有，`merge/` 用的是 main 分支（`b602b22`）。這就是 `idea.md` 寫的「API 還會變」。
- 中間每打一個字就重新比對兩邊再對齊，4,000 行的檔案在 CPU 繪製下每次 12.8 ms。
- 超過 10,000 行或 1 MB 的文字，MyGo 的比對會改到背景做，這裡的對齊做法沒有處理那種情況。

**自帶的 git（Windows）**

- git 的目錄依架構不同：x64 在 `ucrt64/`，arm64 在 `clangarm64/`，`GIT_EXEC_PATH` 要跟著設。
- x64 和 arm64 都有 LFS 和 Credential Manager。

**自帶的 git（Linux）**

- 需要 glibc 2.34 以上：Ubuntu 20.04 跑不起來，22.04 可以。
- 不支援 musl：Alpine 跑不起來。
- HTTPS 靠系統的 `libcurl.so.4`：套件要把 libcurl 列為相依。
- Credential Manager 只有 x64 版有，還需要系統的 ICU；arm64 版沒有。
- 裝好相依後，Ubuntu 22.04／26.04、Debian 13、Fedora、openSUSE、Arch 都通過。

## 怎麼重跑

不用人、不用 GPU 的部分（自帶的 git、無視窗測試、視窗開不開得起來）在 GitHub Actions 的 Windows 和 Linux runner 上跑，見 `.github/workflows/spikes.yml`。

都在 repo 根目錄用 `make` 跑，`make help` 列出全部：

```sh
make spike-graph REPO=<repo 路徑>                # 線圖：開視窗
make spike-graph-bench REPO=<repo 路徑> STEP=30  # 線圖：自動捲動量時間
make spike-merge                              # 三欄解衝突加 commit 訊息框
make spike-test                             # 全部的測試
make spike-dugite DUGITE_DIR=<解開的 dugite-native 目錄>
```

量時間時不想讓視窗擋畫面，前面加 `spikes/run-hidden.sh`，視窗會搬到 AeroSpace 的 catree-test。
