# Catree

> 開源、跨 macOS／Linux／Windows 的 git GUI，功能跟 GitKraken 同級，畫面和程式全部自己寫。

## 要解決的問題

- GitKraken 功能完整，但不開源。SourceTree 不支援 Linux，Windows 版和 Mac 版的體驗也不一致。
- 想要一個三個平台都一樣、開源、功能跟 GitKraken 同級的 git GUI。
- 原本想逆向 GitKraken，但它的使用條款明文禁止（見 Brainstorm 筆記），所以改成「實際用 GitKraken、看畫面和操作流程，程式全部自己寫」，跟 gittu 參考 SourceTree 的方式一樣。
- 名字：cat + tree，共用 t。cat tree 是貓跳台，上面的貓抓柱布滿爪痕；git 的 commit 也是一棵 tree。icon 是 app 裡那個貓腳印：正的、深色主題的底色配強調色的紫，跟首頁的貓爪是同一個（不要出現貓頭或觸手，免得像 GitHub 的 Octocat）。原本想的是貓抓柱上的爪痕分岔成分支，試過各種「貓爪抓出 git 線」的畫法，縮小後都看不清楚，最後回到最簡單的。圖示由 `scripts/icon/make.py` 畫，`make icon` 重新產生 `resources/icon.png`。

## 現況（2026-11-27）

下面「核心功能」的勾選框是當初定案的設計，沒有逐項回填。這一節記目前做到哪裡，依據是程式裡的自動測試與實際在視窗、在真平台上試過的結果；沒列到的項目代表還沒逐項核對，不代表沒做。

### 已經能用

- **分頁與主畫面**：一個分頁一個 repo、重開時還原分頁、拖曳排序；三欄主畫面；背景定時 fetch、分頁上標 ↓ 數字與未 commit 的點；檔案監看自動更新，linked worktree 也會監看它放在原 repo 的 `.git`。
- **比較 commit**：在 commit 上按右鍵「加入比較」，不限個數；也可以用 Cmd／Shift 點選多個 commit，右鍵一次加入；選了哪些、誰是基準會記在 repo 的 `.catree/view.json`，下次打開還在；工具列的「比較」開出獨立頁面，commit 並排成卡片，其中一個是基準（換基準時位置不動），下面列出其他 commit 跟基準不同的檔案；點格子在下方直接顯示 diff，可以放大成整頁再回到比較；視窗太窄時卡片和檔案表一起左右捲動。
- **隱藏分支與 solo**：分支、remote 分支、tag 的右鍵選單可以「在線圖中隱藏」或「線圖只顯示這個」（可以同時選好幾個，目前分支一定會顯示）；側邊欄在該項目旁標「已隱藏」或「只顯示」，點一下取消；線圖上方多一行說明和「全部顯示」。狀態記在 repo 的 `.catree/view.json`，下次打開還在；被隱藏或 solo 的分支如果後來刪掉了，會自動從記錄裡拿掉。
- **線圖的右鍵選單**：commit 那一列只有 commit 的選項；分支或 tag 的膠囊是它自己的選項，分隔線以下接 commit 的選項。膠囊都是外框，滑鼠停上去填滿；只有目前分支的膠囊有貓腳印。
- **線圖**：腳印或圓點兩種節點（合併的比較大）、分支各有顏色、Current／All 切換、搜尋 commit；點 commit 看內容與檔案 diff。
- **日常操作**：stage／unstage（整檔、單一區塊、單行）、commit、amend、改上一個訊息、discard；分支的建立、改名、刪除、checkout；tag；stash、pop、apply、drop；merge、rebase、互動式 rebase、cherry-pick、revert、reset（soft／mixed／hard）；fetch、pull（分歧時可選 merge 或 rebase）、push、強制 push；分支選單可以只推拉那一條分支。
- **Undo／redo**：操作紀錄放 `.catree/`，discard 有備份；工作目錄在 app 外被改過、目標 commit 不在了都會拒絕並說明原因。
- **解衝突**：三欄畫面、逐段選用、可以直接打字；merge、rebase、cherry-pick 停在衝突時可以繼續或放棄。
- **檔案歷史與 blame**：跟著改名往前找、未 commit 的修改排在最上面。
- **Reflog 畫面、command palette、內建終端機、偏好設定（外觀、字型、終端機、帳號）、英文與繁體中文介面。**
- **Clone**：貼網址，或從已登入帳號的 repo 清單直接選。
- **新增 repo**：選一個資料夾做 `git init` 後開啟。
- **搜尋修改內容**：搜尋欄旁的「搜尋修改內容」開著時，找出新增或刪掉某段文字的 commit（`git log -S`）；commit 的檔案清單會標出是哪些檔案，打開時 diff 自動找到那段文字（只在新的那一側）。
- **GitHub、GitLab**
  - 登入：`github.com`、`gitlab.com` 走 device flow；自架主機貼 personal access token，有填應用程式 ID 才走 device flow；`http://` 與帶埠號的主機可用。token 放系統鑰匙圈，不讀 `gh`／`glab` 的登入。
  - PR／MR：清單（逐頁讀、可搜尋）、開 PR／MR（分支沒推會先推）、說明以 Markdown 顯示、CI 檢查與誰核准、改了哪些檔案與 diff、merge（merge／squash／rebase）、草稿與正式互轉、沒有合併權限時停用。
  - 討論：看留言、留言、核准、收回核准、要求修改（GitHub）；diff 上的行內留言可以看、寫、回覆，可以一次選多行留言，可以把留言串標成已解決（已解決的收成一行）；所在程式碼後來改過的留言列在討論頁，標「已過時」；留言可以先「加入 review」存著，最後一次送出（存在 app 裡，關掉 app 就沒了）；留言框可以插入 suggestion 區塊；別人留的 suggestion 可以在留言下面按「套用建議」，確認後在 PR／MR 的分支上加一個 commit（GitLab 用它的套用 API；GitHub 沒有公開的套用 API，由 app 讀出檔案、換掉那幾行、透過 Contents API 寫回分支，檔案在分支上已經變了就會被拒絕）。套用後本機分支要自己 pull。
  - 作者頭像：先問 repo 的主機（GitHub、GitLab、自架主機），沒有再問 Gravatar（預設開啟，偏好設定的「帳號」分頁可改成只問主機或都不問，並附上去 Gravatar 設定頭像的連結）。自架 GitLab 若限制公開可見度，頭像只給瀏覽器登入的人看，token 拿不到，只能靠 Gravatar。
  - 側邊欄 Remotes 依 remote 分層，旁邊用文字標出主機（GitHub、GitLab、Bitbucket、Gitee）。
- **側邊欄的 Worktrees 與 Submodules**：repo 有第二個 worktree 或有 submodule 時才出現；可以在新分頁開啟、移除 worktree、把 submodule 更新到記錄的 commit；分支的右鍵選單可以新增 worktree，建好會自動開成新分頁。
- **pull 前的衝突預警**：本機分支和它追蹤的遠端分支各自有新 commit 時，用 `merge-tree` 先算 pull 下來會不會衝突，會的話工具列的 Pull 按鈕變成紅色，滑鼠停上去列出會衝突的檔案；其他分支則寫在右鍵選單「Pull」那一項的提示裡。
- **輸入框**：commit 訊息、PR 說明、留言都是 Markdown 上色的編輯器，可以拉高，可以切到預覽。
- **不能按的按鈕**：只剩外框並稍微變淡，滑鼠停上去會說明原因（所有提示的字都用主題的 lavender，會出問題的警告用紅色）；選單裡不能選的項目也會說（Windows 的系統選單不顯示）。

### 在真平台上確認過的範圍

- `github.com`：登入、PR 清單、開 PR、merge、草稿互轉、留言、行內留言（看、寫、回覆）。
- `gitlab.com`：登入。
- 自架 GitLab（`https` 一台；本機 `http://localhost:8929` 一台）：登入、clone、MR 清單與內容、留言、行內留言、核准、收回核准、多行留言、標成已解決。
- 還沒確認：GitHub 上的核准、要求修改、收回核准（自己開的 PR 不能自己核准，要等有別人開的 PR）；Bitbucket、Gitee 只做了名稱標示，沒有整合。

### 設計裡有、還沒做

照 2026-11-27 排的先後：

接下來做：

1. AI 功能整塊（一定要做，細節見下面「AI」一節）。

暫緩：

- 草稿 review 存到磁碟。下次啟動時 PR／MR 可能已經變了（有新 commit、被 merge、留言的那幾行不在了），存下來的草稿不一定還對得上。
- 線圖：分支標籤上的 PR 與 CI 小圖示（PR 編號做過又拿掉，理由是不直觀）。
- 線圖：分支拖曳（merge、rebase、開 PR）。
- 發布準備（見下面「發布前要處理」）。

還沒決定要不要做：

- 解衝突：改用外部 `mergetool`。
- Blame：忽略空白、`.git-blame-ignore-revs`、邊算邊顯示。
- 多個 profile、LFS 標示。

不做：

- Issue 清單與從 issue 開分支：決定不做。這是專案管理的事，超出 git 用戶端的範圍（當初列進來是因為 GitKraken 有）。
- Markdown 輸入框的所見即所得（邊打邊變）：評估過，MyGo 的編輯器有現成的行樣式與替換可用，決定先不做。

### 發布前要處理

- 授權（2026-11-30 使用者定）：GPL-3.0。`LICENSE`、`THIRD-PARTY.md`（編進 app 的函式庫與授權）、`README.md` 和 `README.zh-Hant.md` 已加。依賴全部是 MIT／BSD／Apache-2.0，可以放進 GPL-3 的專案。
- **自帶的 git**：已接上（dugite-native v2.56.1，`make git` 下載到 `resources/<平台>/git`，打包時跟著進 app；`internal/git/bundled` 只讓 app 自己執行的 git 指令用它，不改 app 的環境變數）。macOS 用它跑過整套測試；Windows、Linux 由 CI 跑。git 出安全更新時改 `scripts/git.sh` 的版本並發新版。
- repo 要改成公開（目前是私有），公開後把整套測試和三個平台的打包搬上 GitHub Actions。
- 商標：規則與各家規範的網址在 `TRADEMARKS.md`；app 內不放任何平台的 logo，只用文字名稱。
- 三個平台的打包、簽名、公證還沒跑過完整流程；Windows 與 Linux 沒有實測。

## 核心功能（已定）

### 主畫面

- [ ] 上方一排分頁，一個分頁一個 repo
  - 按 `+` 出現「開 repo」頁：最近開過、開本機資料夾、clone、init
  - 重開 app 時，上次的分頁和順序都還在
  - 同一個 repo 不開兩次，再開就跳到原本的分頁
  - 分頁標題：repo 名稱加目前的分支
  - 背景分頁：監看工作目錄，有沒 commit 的修改就標一個點；定時 fetch（預設 5 分鐘，可調，0 是關掉，目前的分頁也照這個時間），遠端有新 commit 就標 ↓3 這類數字
  - 背景 fetch 不跳視窗要密碼：要 SSH passphrase 或 HTTPS 登入的 repo 就略過，分頁上標小鎖，切過去手動 fetch 時再問
- [ ] 分頁下面分三欄
  - 左：本地分支、remote、stash、tag、submodule、worktree
  - 中：線圖，最上面一列是還沒 commit 的修改（WIP）
  - 右：選一般 commit 時顯示訊息和改了哪些檔案；選 WIP 時變成 staging（勾檔案、寫訊息、commit）；點檔案時中間換成 diff

### 線圖

- [ ] 點 commit：右邊顯示詳細內容
- [ ] Cmd／Ctrl 點兩個 commit：右邊列出兩者之間改了哪些檔案，點檔案看 diff
- [ ] 右鍵選單：checkout、從這裡開分支、cherry-pick、revert、reset（soft／mixed／hard）、加 tag、複製 SHA、從這裡開始 interactive rebase
- [ ] 雙擊分支標籤：checkout
- [ ] 拖拉：分支拖到另一個分支上 → 選單（merge、rebase、interactive rebase、開 PR／MR）；拖到左邊的 remote → push。放開時一律先跳選單，不直接執行
- [ ] 分支可以隱藏，或設成「只看這個」（solo）
- [ ] 分支標籤上的小圖示：在哪個 remote、有沒有開 PR／MR、CI 狀態
- [ ] 作者頭像
  - 依 remote 決定順序：GitHub 的 repo 先問 GitHub（noreply email 直接組網址，其他 email 查 commit API），GitLab 的先問 GitLab（`/api/v4/avatar?email=`），再問 Gravatar（加 `d=404` 判斷是否真的有頭像）
  - 都沒有就畫名字縮寫，顏色由 email 決定，同一個人永遠同色
  - 以 email 為單位快取在硬碟，大約一週更新一次
  - 設定裡可以關掉外部查詢（私人 repo 的同事 email 會被送出去），關掉就只畫縮寫

### 檔案歷史與 blame

- [ ] 從任何檔案的 diff 右上角按 History／Blame，或在檔案上按右鍵進入；中間換成檔案歷史，Esc 回線圖
- [ ] 左邊：改過這個檔案的 commit 列表，改過名也接著往前找（`git log --follow`）
- [ ] 右邊三個切換：Diff（那次改了什麼）、檔案（那個時間點的完整內容）、Blame（那個時間點的 blame，`git blame <sha> -- 檔案`）
- [ ] Blame 依作者上色，跟頭像縮寫同一套顏色；同一個 commit 的連續行只顯示一次
- [ ] 點 blame 的 commit：左邊跳到那個 commit、右邊切回 Diff
- [ ] 「看上一版」：跳到那個 commit 之前的 blame（用 `git blame --porcelain` 給的上一版 commit 和檔名，改名也接得上）
- [ ] 可勾選：忽略空白（`-w`）、套用 `.git-blame-ignore-revs`
- [ ] 大檔案邊算邊顯示（`--incremental`）

### Undo／redo

- [ ] 操作紀錄只記「各分支和 HEAD 指到哪個 commit」，操作前後各一張；undo 回到「前」，redo 回到「後」
- [ ] 不用 `git stash create`，`.git` 裡不放任何 app 的東西
- [ ] 紀錄放在 repo 根目錄的 `.catree/`，裡面放一個內容只有 `*` 的 `.gitignore`，git 完全看不到它，也不用改 repo 的 `.gitignore`
- [ ] 能 undo：checkout、commit、discard、刪分支、移除 remote（先記下網址和設定）、reset、merge、rebase、cherry-pick、revert、amend、stash、改分支名稱、加或刪 tag
- [ ] 不能 undo：push（要撤回請用 revert）；fetch 不需要；pull 只有 merge／rebase 那一半能 undo
- [ ] undo 前先確認目標 commit 還在，被 git gc 清掉就說明不能復原
- [ ] undo 移動分支時工作目錄跟著走，會蓋掉沒 commit 的修改時直接拒絕
- [ ] 例外：undo commit 只把分支退回去，工作目錄和 index 不動，那個 commit 的內容回到「已 stage」，跟按 Commit 之前一樣（2026-11-24 實測後改的：原本連檔案一起退掉，修改看起來像不見了）
- [ ] 在 app 外面動過 repo（目前狀態跟「後」那張對不上），那一步拒絕 undo 並說明原因
- [ ] discard 前把檔案原樣複製到 `.catree/`：用內容的雜湊命名、不帶副檔名（免得建置工具、測試工具、linter 把備份當原始碼），另存一份清單記原路徑
- [ ] 清除規則（都可在設定調整）：
  - 保留最近 50 步；備份跟著步驟走，步驟被擠出或 redo 不存在了，備份一起刪
  - 超過 30 天的步驟刪掉
  - 單次 discard 超過 100 MB 不備份，改成跳確認、說明這步不能 undo
  - 整個 `.catree/` 超過 500 MB，從最舊的備份開始刪，那些步驟標成「不能 undo」
  - 每次記新的一步、每次開啟 repo 時清
- [ ] app 自己清沒被追蹤的檔案時不加 `-x`，才不會清掉 `.catree/`

### 解衝突

- [ ] merge／rebase／cherry-pick 停在衝突時，線圖上方一條提示（「合併中：3 個檔案有衝突」），有「放棄」和「繼續」，全部解完才能按「繼續」
- [ ] 右邊 WIP 列表裡衝突的檔案排最前面
- [ ] 解衝突畫面分三欄：左「目前分支」｜中「base → 結果（可以改）」｜右「要合進來的分支」
  - 中間一開始是 base（共同祖先），沒有衝突的修改打開時自動放進中間，用顏色標出、可以撤掉
  - 每段衝突左右兩邊都要選「採用」或「不要」，兩邊都選了才算解完
  - 中間隨時可以手動改
  - 可以切成唯讀的原始 base 對照
  - 三欄對齊、一起捲動
  - 上方顯示還剩幾段、上一段／下一段；整個檔案可以一鍵全用左邊或全用右邊
  - 每段都解完才能儲存，儲存時自動 `git add`
  - 兩邊寫分支名稱或 commit 訊息，不寫 ours／theirs（rebase 時意思相反）
  - 打開時左右兩側面板自動收起、佔滿整個視窗，換檔案用上方的切換選單（「1/3 檔案 ▾」），關掉時面板回來
- [ ] 二進位檔只能整個選一邊；一邊刪、一邊改的檔案選保留或刪除
- 照 git 的 `mergetool` 設定改用外部工具：先不做（2026-11-30 使用者定）
- [ ] 事先預警：每次 fetch 完，用 `git merge-tree --write-tree` 試合目前分支和預設分支、以及它的上游；會衝突就在分支標籤上標警告，點開列出會衝突的檔案

### GitHub、GitLab

- [ ] 支援 GitHub，以及 GitLab（含自架）；畫面上 GitHub 寫 PR、GitLab 寫 MR，app 內部當成同一種東西
- [ ] 登入：github.com、gitlab.com 只用 device flow（使用者看不到 token 這回事）；自架的主機預設貼 personal access token（畫面上一步一步教怎麼產生），有填在上面註冊的應用程式 ID 才改用 device flow；不讀使用者機器上 `gh`／`glab` 的登入（Catree 自帶一切，不依賴使用者自己裝的工具與設定）；token 存在系統鑰匙圈
- [ ] Issue：左邊列出指派給你的 issue；從 issue 一鍵開分支（例如 `42-fix-login`）；開新 issue、改 issue 交給瀏覽器
- [ ] PR／MR 在 app 裡完整 review
  - 列表、開 PR／MR（含拖拉）、說明、CI 結果、誰核准了、改了哪些檔案、merge
  - 在 diff 上對一行或多行留言、回覆討論串、標成已解決
  - 先存草稿、最後一次送出，送出時選核准、要求修改或只留言
  - suggestion 區塊，可以一鍵套用
  - 推了新 commit 後，舊程式碼上的留言標成「已過時」

### 其他

- [ ] Command palette（Cmd／Ctrl+P）：所有操作，跳到分支、commit、檔案、分頁
- 身分（git 的名字和 email；2026-11-30 使用者定，先說超出範圍、後來決定做，全域也做）：commit 按鈕上方顯示這次 commit 會記上的名字和 email，並標明是預設（全域）還是這個 repo 自己設的；沒設定時用警告色說明。點一下會開這個 repo 的設定。repo 的設定有兩個分頁（使用者定：不在 commit 那邊選，repo 要有自己的身分設定；AI 是其中一個分頁，不是整個視窗）：「身分」可以從偏好設定存的幾組裡挑一組給這個 repo（寫進 repo 的 .git/config），或跟預設一樣；「AI」一頁放語言、commit 格式、PR／MR 範本、review 原則。偏好設定有「身分」分頁：顯示全域的、管理常用的幾組、把某一組設為全域（寫 ~/.gitconfig，按之前會確認並說明影響所有 repo 和所有工具）。一律走 git config，只碰 user.name 和 user.email。不做：依路徑或 remote 自動切換（要改 ~/.gitconfig 的結構）、跟平台帳號綁定、簽章與 SSH 金鑰。測試用假的全域設定檔，不碰真的。
- [ ] Hooks：用 git 指令操作，hooks 自然會跑；把 hook 的輸出（例如 pre-commit 失敗訊息）顯示出來
- [x] LFS：在檔案上標出 LFS 檔（2026-11-30）：檔案清單裡，git 的屬性說由 LFS 存放的檔案旁邊標「LFS」；看這種檔案的 diff 時不顯示指標那幾行，改成一行大小的變化（81.0 MB → 85.0 MB）。只是顯示，上傳、下載、鎖定都還是 git 自己做。只用假的指標檔跑過自動測試，沒在裝了 git-lfs 的真 repo 上看過。
- [ ] 搜尋 commit：訊息、作者、SHA，以及「哪個 commit 加入或刪掉某段程式碼」（`git log -S`）
- [ ] Interactive rebase 畫面：列出 commit、拖拉換順序、每個選 pick／squash／改訊息／drop
- [ ] Stash、tag、submodule、worktree：左邊面板列出，右鍵操作
- [ ] 內建終端機
  - 工具列一個按鈕開關，或 Ctrl+`
  - 預設在下方展開，分隔線可拖，可以放到最大
  - 每個 repo 分頁一個，起始目錄是那個 repo；切走時在背景繼續跑
  - 在終端機裡改了 repo，靠檔案監看自動更新畫面
- [ ] 介面語言：英文和繁體中文，預設跟系統語言，設定可改；字串全部抽到語言檔，其他語言開放社群用 PR 加；照語意翻，不逐字直譯

### AI

2026-11-28 和使用者談定的方向：

- 定位：AI 是補強 Catree 在介面和 git 細節上的每個步驟，不是另外一塊功能。決勝在細節。
- 名稱：整個 app 的設定叫「偏好設定」（Preferences），「設定」（Settings）留給單一 repo 的設定。
- [ ] 原則：AI 只提建議，不直接動 repo；都要使用者確認才執行，執行後一樣能 undo；結果寫進原本的欄位讓使用者改，絕不自動送出
- [ ] 偏好設定的「AI」分頁（全部 repo 共用）：先選「用哪一家」，清單用大家認得的產品名（Gemini、Claude、ChatGPT、Grok、本機模型、其他），不講 provider；再貼 API key，旁邊附「去哪裡拿 key」的連結；模型替使用者選好預設，進階才改。key 存系統鑰匙圈。只放文字名稱，不放 logo
  - Gemini 排第一：免費額度多，多數人會從它開始
  - 要白話講清楚：ChatGPT Plus、Claude Pro 這類訂閱不含 API，key 要另外申請
  - 不沿用這台機器上其他工具的登入（Catree 自帶一切）
- [ ] 預設關閉；沒設定的人完全看不到 AI 的按鈕
- [ ] repo 的「設定」（工具列補回 Settings 按鈕，只管目前這個 repo）：這個 repo 要不要用 AI、commit 訊息的格式、PR／MR 說明的範本、review 原則
  - 規則只來自使用者在這裡填的內容，沒填就沒有；Catree 不讀 repo 裡的範本檔或規範檔，也不往 repo 寫。團隊要統一就各自貼同一份
  - 存在 app 自己的設定裡，以 repo 為單位
- [ ] 揭露：用雲端的 AI 會把 diff 送出去，這件事要明確告訴使用者；各家的條款（拿不拿去訓練等）不替使用者管，也不逐家提醒，要不要用由使用者自己決定
- 只支援講 OpenAI 相容格式的 provider（2026-11-28 使用者定）：一套連線程式全部共用，自己打 HTTP、不加依賴。Gemini、ChatGPT、Grok、Ollama、LM Studio 都有；Claude 也有相容入口（官方說主要供測試比較、不是主推的路，但會維持可用）
- [ ] 模型不寫死：貼完 key 之後向那一家要模型清單，替使用者選一個，想換再從清單挑
- [ ] 錯誤用白話說是哪一種（key 不對、額度用完、內容太大）
- [ ] 功能：
  - commit 訊息（讀已 stage 的 diff 和 repo 過去的 commit 推出內容，再套使用者填的格式；沒填格式就照過去 commit 的樣子）
  - PR／MR 標題和說明（套使用者填的範本）
  - Review 幫手（照使用者填的 review 原則先看一圈，把發現做成草稿留言，送不送由使用者決定）
  - 摘要（一段 commit 範圍做了什麼，可以寫 release notes）
  - 解衝突建議（像 suggestion 一樣採用或不要；採用等於手動編輯，左右兩邊仍要各自選）
  - 拆 commit（把一大包修改建議拆成幾個 commit，確認後依序 commit）
  - 其他可以補的細節：建議分支名稱、squash／amend 時合併訊息、stash 的名稱
- 分段：第一段做偏好設定的 AI 分頁、repo 的設定（AI 開關、commit 格式）、commit 訊息；第二段做 PR／MR 說明和 review 那一圈。
- 現況（2026-11-28）：第一段做完了。偏好設定有「AI」分頁（選哪一家、貼 key、從對方的清單選模型）；工具列有 repo 的「設定」（這個 repo 用不用 AI、commit 訊息的格式）；commit 訊息框旁有「用 AI 寫」（送已 stage 的 diff、最近 15 則 commit 訊息和使用者填的格式，邊產生邊寫進訊息框，可以停止，原本寫的可以換回來；diff 超過約 12 萬字元只送前面一段並告知）。勾了 amend 時仍只看已 stage 的部分。送出前沒有另外跳確認：偏好設定、repo 設定和按鈕的提示都寫明會送給誰。
- 之後補上的（2026-11-29）：AI 的東西有自己的顏色（主題裡的 sapphire）和星星圖示；偏好設定可以指定 AI 用什麼語言寫（預設跟之前的 commit 一樣）；選模型後當場送一句測試，能不能用直接顯示在那裡，清單不藏任何模型；給模型的指示帶上分支名稱，並要求不能編造卡號。第二段的前半也做了：開 PR／MR 的對話框有「用 AI 寫」，依分支離開 base 之後的 commit 和 diff 寫標題與說明，repo 的設定可以填說明的範本。review 那一圈還沒做。
- Review 幫手（2026-11-30）：repo 的設定可以填 review 原則，填了之後 PR／MR 下方才有「用 AI 先看一遍」。送出的是這個 PR／MR 的 diff（每一行標上新檔的行號，模型不用自己數）、標題和原則；模型只回 JSON 清單（檔案、行號、留言），只留下落在 diff 內的行，一行最多一則，變成帶「AI」標記的待送出留言，跟使用者自己的草稿放在一起。草稿多了「編輯」，改過就不再標 AI；檔案清單用黃色數字標出哪些檔有待送出的留言。再看一次會換掉上次 AI 留的、保留使用者寫的。AI 不會自己送出任何東西。真的 Gemini 試過：留言掛在對的行、照原則講；GitHub 與 GitLab 的送出 review、GitHub 的套用 suggestion 都對真平台跑過。
- 解衝突建議（2026-11-30）：每處衝突下方有「請 AI 建議」，送出這處衝突兩邊的內容和前後各最多 40 行；模型回一段理由和要放進去的那幾行，顯示在衝突下方，「採用」等於手動編輯（還能再改，按存檔才寫檔），「不要」就丟掉。回的內容裡還留著衝突記號就當作讀不出來。真的 Gemini 試過：能合的合起來，互斥的值會講明選了哪邊。兩邊和建議的程式碼照檔案的語言上色。
- 小細節（2026-11-30）：開分支的對話框有「建議名稱」（只在有還沒 commit 的修改、且分支開在目前位置時可用；送出修改和其他分支的名稱，照既有的命名方式取）；改寫歷史的對話框裡，被別的 commit 併入的那一列有「用 AI 合成一則訊息」（只送那幾個 commit 的訊息，寫好後那一列變成改訊息、其他改成併入不留訊息）。stash 取名沒做：現在 stash 是按了就存、沒有輸入名稱的步驟。這兩項只過自動測試。
- 摘要（2026-11-30）：在線圖選好幾個 commit 按右鍵，或對 tag 按右鍵（摘要這個 tag 之後到目前 checkout 位置的 commit），會開一個對話框，先列出是哪些 commit、寫明會送出什麼，按「寫摘要」才送。送的是每個 commit 的訊息（全部）和修改內容（約 12 萬字元為限，超過會告知）。模型寫的摘要以 Markdown 顯示在同一個對話框，可以重寫、可以複製；只顯示、不寫進 repo 的任何地方。真的 Gemini 試過（2026-11-30）。寫介紹文（README、網站）時要講清楚它什麼時候有用：發版本時整理上一個 tag 之後改了什麼、寫週報、接手別人的分支先看大概；commit 少又小的時候摘要會跟 commit 訊息差不多，看不出用處（使用者第一次用時就看不懂它要幹嘛）。
- 拆 commit（2026-11-30）：commit 訊息框上方、amend 那一列的右邊有「拆 commit…」。按了先開對話框，列出所有還沒 commit 的修改（不管有沒有 stage，新檔案也算），一個 hunk 算一塊；按「請 AI 分組」才送出（每一塊編號，加上最近的 commit 訊息和 repo 設定的格式）。模型回每個 commit 的訊息和它包含哪幾塊；顯示出來的標題和內文都可以改，沒被分到的那幾塊列在最下面、維持未 commit。按「建立這些 commit」才依序 stage、commit，每個 commit 都能各自 undo，hooks 照跑。第一個就被擋下來（例如 hook 拒絕）會把原本 stage 的狀態放回去；做到一半被擋，前面建好的留著並告知。限制：只能改訊息，不能在對話框裡把某一塊搬到別的 commit；修改超過約 12 萬字元不送（拆一半沒有意義）；repo 還沒有任何 commit 時不能用。真的 Gemini 試過（2026-11-30）。
- stash 取名（2026-11-30）：按「暫存」不再直接存，先開一個小對話框，可以填名稱（可不填，游標已在欄位裡，直接按 Enter 就跟以前一樣）。有設定 AI 時旁邊有「建議名稱」，送出還沒 commit 的修改，回一句短的說明寫進欄位，可以再改。側邊欄的暫存列先顯示取的名稱（不顯示 git 加在前面的「On 分支:」，完整的在提示裡）。真的 Gemini 試過（2026-11-30），多一步使用者可以接受。
- repo 的設定改成「repo 的 AI 設定」（2026-11-30 使用者定）：樣式跟偏好設定一致，上方分頁「一般／Commit／PR 或 MR／Review」，一頁一件事。「在這個 repo 使用 AI」的開關拿掉：偏好設定有選好模型就能用，沒有就不能用，不另外問。「一般」頁可以指定這個 repo 的 AI 用什麼語言寫（跟偏好設定一樣／English／繁體中文（台灣）），repo 有指定就優先。偏好設定「一般」多一個開關：在 GitHub 套用別人的 suggestion 時，commit 要不要加 Co-authored-by（預設關，自己提的不加，GitLab 不受影響）。語言名稱「繁體中文」全部改成「繁體中文（台灣）」。
- 模型清單的順序（2026-11-30）：不藏任何模型，但正式版排前面，名字看得出是預覽版、實驗版或帶日期的版本排後面（各自維持對方給的順序）。清單本來就能邊打邊過濾（連續的字，不是模糊搜尋）；真的模糊搜尋要自己重做元件，MyGo 沒開放需要的行為，沒做。
- blame 的選項（2026-11-30）：blame 畫面上方有「忽略空白」（git blame -w）和「追蹤搬移」（-M -C），勾選會記住、對所有檔案生效，改了就重讀。外部 mergetool 決定先不做。

## 技術選擇

- **前端**：Go + MyGo（`egoist/mygo`，MIT）的 native UI，自己用 GPU 畫，不用 webview。備案是 Rust + GPUI（加 `longbridge/gpui-kit`，都是 Apache-2.0），小測試沒過就換。
- **後端**：沒有伺服器。
  - git 操作一律呼叫 git 指令（hooks 才會照常跑），用 app 自帶的 git：`desktop/dugite-native`（GitHub Desktop 用的，GPL-2.0，已包含 Git LFS 和 Git Credential Manager），至少要 2.38（`merge-tree --write-tree`）。
  - GitHub、GitLab 的 API 和 AI provider 都由 app 直接呼叫。
- **資料庫**：不用。
  - 每個 repo 的 undo 紀錄和 discard 備份：repo 根目錄的 `.catree/`。
  - app 設定、頭像快取：系統放 app 資料的地方（MyGo 的資料目錄）。
  - token、API key：系統鑰匙圈（macOS Keychain、Windows 認證管理員、Linux Secret Service）。
- **部署**：MyGo 在 Mac 上一次編出三個平台（純 Go、沒有 cgo）：macOS 的 `.app`、dmg（簽名、公證）；Windows 10 以上的 exe 和安裝程式（只發 amd64；arm64 在 2026-12-01 決定先不支援，有人開 issue 再處理）；Linux 的 `.deb`、`.rpm`、PKGBUILD、安裝腳本（amd64／arm64，需要 GTK 3）。不支援 32 位元。
- **MyGo 現成能用的**：`ui.List`（只畫看得到的列，號稱幾百萬列）、`Painter`（路徑、曲線，畫線圖）、`editor`（程式碼編輯器、語法上色、LSP）、`editor.DiffView`（左右或上下、行內差異、收起沒改的行、可編輯、大檔案背景比對、行號旁留言、行間放留言串）、拖拉、分欄、樹、表格、分頁、terminal plugin（Ghostty 的 libghostty-vt，GoRex 就是用它）。
- **終端機**：MyGo 的 terminal plugin；內建終端機就是使用者自己的 shell，用它找到的 git，Catree 不改它的環境（2026-11-30 定：原本想把自帶的 git 放到 PATH 最前面，但 shell 的設定檔會重排 PATH，硬改等於插手使用者的 shell）。`~/.gitconfig` 共用。
- **AI**：兩種格式的轉接（Anthropic、OpenAI 相容）。
- **參考的開源程式**：GitHub Desktop（MIT，TypeScript）、Gittyup（MIT，C++）、lazygit（MIT，reflog 式 undo）、VS Code 的 merge editor（MIT）、`microsoft/vscode-pull-request-github`（MIT，GitHub PR review 的 API 用法）、`gitlab-org/gitlab-vscode-extension`（MIT，GitLab MR review 的 API 用法）、`noahbclarkson/rgitui`（MIT，GPUI 做的 git client）。Gitnuro 是 GPL-3.0，拿它的程式碼專案就得用 GPL。

## 架構概述

- **畫面（MyGo）**：分頁列、三欄主畫面、檔案歷史、解衝突、PR／MR review、command palette、終端機面板。
- **每個分頁一個 repo 服務**：呼叫自帶的 git、監看工作目錄、定時 fetch、fetch 後用 `merge-tree` 做衝突預警、線圖資料分批載入。
- **操作紀錄**：每次操作前後記下各 ref 的位置，寫進 `.catree/`；undo／redo、discard 備份、清除規則都在這一層。
- **平台轉接**：GitHub 和 GitLab 各一層，對外是同一個「PR／MR」模型。兩邊留言位置的格式不同（GitHub：commit、檔案、行號、左右邊；GitLab：base／start／head 三個 commit 加新舊兩邊的檔名和行號），核准規則也不同。
- **頭像**：依 remote 決定查詢順序，以 email 為單位快取。
- **AI**：組 prompt（我們的指示加 diff）送給使用者設定的 provider，回來的結果一律當成建議。
- **終端機**：每個分頁一個 PTY，起始目錄是 repo，環境就是使用者 shell 的環境。

## 已知代價與待釐清事項

### 代價

- MyGo 才兩個月大（2026-09 開），七週內從 0.3 跳到 0.10，主要是作者一個人寫，API 一定還會變。GPUI 背後有 Zed 公司，但也還是 0.x（0.2.2）。
- 自帶 git 讓每個平台的 app 多 25 到 65 MB（壓縮後）；git 出安全更新時要跟著發新版（CI 盯 dugite-native）。dugite-native 是 GPL-2.0：當成獨立程式呼叫，app 本身不會因此變 GPL，但要附上 git 的授權和取得原始碼的方式。
- 背景定時 fetch：開十個分頁就是每 5 分鐘連十次遠端。
- 查頭像會把 commit 作者的 email（或雜湊）送到 GitHub、GitLab、Gravatar；GitHub API 沒登入每小時 60 次。
- `.catree/` 在工作目錄裡，編輯器和 Finder 看得到；使用者自己跑 `git clean -x` 會把 undo 紀錄整個清掉。
- 解衝突三欄，一欄只剩三分之一寬，所以要佔滿整個視窗。
- PR／MR 完整 review 要為 GitHub、GitLab 各寫一層，工作量最大。
- AI 功能會把程式碼送出去，所以預設關閉。
- Linux 的 fsmonitor：git 內建的 fsmonitor 只有 macOS 和 Windows 有，Linux 的大型工作目錄只能靠 git 自己掃。

### 開工前的小測試（決定 MyGo 或 GPUI）

1. git 的 repo（約 8 萬個 commit）：線圖在三個平台都捲得順。
2. Linux kernel（`--filter=blob:none` 只抓歷史）：能開，往下捲時接著載入。
3. 三欄解衝突：對齊同步捲動，中間可以編輯。
4. 三個平台都能用中文輸入法在 commit 訊息框打繁體中文。
5. Windows：自帶的 git 跑得動 shell 腳本寫的 hooks；Linux：dugite-native 是在 Ubuntu 上編的，其他發行版要確認能跑。
- Linux 最好用實體機測，虛擬機裡的 OpenGL 常常是軟體繪圖，會把效能測得太差。

### 效能目標

- 一般專案（1 萬個 commit 以內）：開啟到看到線圖不超過 1 秒。
- 大型專案（git 的 repo，約 8 萬個 commit）：整份線圖捲動不掉格。
- 超大型（Linux kernel，超過 100 萬個 commit）：能開、能捲，先載最近的，往下捲再接著載。
- 分支、tag 上千個不卡；工作目錄 10 萬個檔案時開啟 fsmonitor。

### 待定

- app 本身用什麼開源授權。
- Homebrew 用 cask 還是 tap、自動更新（MyGo 有簽章的自動更新）要不要做。
- 頭像快取、app 設定的實際位置與格式。

## 後續可擴充

- Bitbucket、Azure DevOps、Jira、Trello 的整合。
- 呼叫使用者已裝好的 `claude -p` 當 AI 來源（用他自己的訂閱）：Anthropic 對第三方產品使用 claude.ai 帳號有限制，要先確認條款。
- 更多介面語言（社群 PR）。

## Brainstorm 筆記

- **不逆向 GitKraken**：GitKraken 的使用條款寫明禁止「decompile, reverse engineer, disassemble, attempt to derive the source code of the Software」（反組譯、逆向工程、拆解、試圖取得原始碼），也禁止衍生作品。解開 `app.asar` 改一改放進 repo 就是衍生作品，公開會收到 DMCA。只看畫面、操作流程、公開的 git 指令和 API 是合法的；名字、logo、圖示不碰。
- **不用 REA**（`morluto/rea`，讓 agent 逆向任何程式的 MCP）：拿它分析 GitKraken 本身就違反條款，而且用不到：git 操作就是 git 指令，畫面打開就看得到，難的部分有開源程式可參考。
- **GitKraken 宣傳頁（gitkraken-vs-sourcetree）讀到的細節**：一個視窗三欄（贏 SourceTree 的三個分頁）；線圖上有頭像和 remote／PR 小圖示；undo 支援 checkout、commit、discard、刪分支、移除 remote、reset；拖拉可以 merge、rebase、interactive rebase、開 PR、push；解衝突畫面左右加下方結果、可以逐行勾（改結果要付費）。這張比較表是 GitKraken 自己做的，Sourcetree 那欄有些不準（例如 Sourcetree 也能連 GitHub、GitLab）。
- **undo 不能只靠 reflog**：reflog 只記分支位置，discard 和移除 remote 要另外先存；最後定成 app 自己的操作紀錄。
- **否決的 undo 做法**：`git stash create` 加 app 自己的 ref（user 不要在 `.git` 放 app 的東西）；不跨重開保留（手滑後重開就救不回）；20 步（只記 ref 不佔空間，user 定 50）。`.catree/` 放系統 app 資料夾的方案也否決（repo 搬家紀錄會斷）。
- **解衝突畫面的演變**：先提三格（GitKraken）→ user 要四格、base 在上整條、下面三欄 → user 提議把 base 直接放中間當結果的起點、兩邊強制參與、中間可手動改。這不是新發明：JetBrains 的 merge 工具就是中間一開始是 base、每段兩邊選 accept／ignore；Meld 透過 `git mergetool` 也是中間放 base。沒衝突的修改選自動放進中間（JetBrains 是給一個按鈕）。
- **技術選擇的過程**：
  - Wails（Go）、Tauri（Rust）：畫面還是網頁技術，不符合「技術 base 重新設計」。
  - A2UI（a2ui.org）：不是 GUI 函式庫，是 AI agent 用 JSON 描述畫面、由 React／Flutter 等 renderer 畫的協定；git GUI 的畫面是固定的，難的部分（線圖、大列表、merge editor）還是得在 renderer 的框架裡自己寫，也沒有 Go／Rust 的 renderer。
  - Fyne、Gio、Cogent Core：沒有現成的程式碼編輯器元件，要自己寫。
  - Slint：開源只能用 GPLv3。
  - Zed 的 editor、terminal、git_ui crate 是 GPL-3.0，而且綁在 Zed 的編輯器上，選 GPUI 也不能直接拿來用。
  - MyGo 是從 `egoist/gorex`（Rex 終端機的複製品，沒有授權檔，只能看不能拿）發現的。
- **git 從哪來**：原本建議用系統的 git（跟終端機一致），user 偏好自帶，理由是系統 git 版本有問題會連帶讓 app 出問題。
- **Git flow 不做**：現在多數團隊只用 `main` 加功能分支走 PR；提出 git flow 的作者 2020 年也補充說持續部署的軟體用更簡單的流程比較合適。
- **背景分頁選 C（本機加遠端定時 fetch）**，否決只在切過去時更新的 A、B。
- **PR／MR 選完整 review（C）**：兩邊 API 都支援，VS Code 的 GitHub、GitLab 擴充套件（都是 MIT）已經做到。
- **名字**：否決 weft、plait、skein、ravel、gitloom、treadle（單字都被用掉，gitloom 已有 git CLI）、Histree、Commitree、Gitvas、Branchive、Weavit、Gitopo、Giterra、Gitinerary、Gitapestry、gitalas（跟 GitAtlas 只差一個 t，GitAtlas 已有好幾個 git 視覺化工具）、Gitten（git + kitten，已有五個以上同名 git 小工具、npm 和 crates 被佔）、Gitpurr、Gitneko、Gitty、Clawmit（不好念）、GAT（Git + cAT／Get A Git：`getgat-dev/gat` 是 1k★ 的 git 大檔案儲存工具、Homebrew 的 gat 被 cat 替代品佔走、GAT 也是機器學習的知名縮寫）。最後定 Catree：只撞到一個 6★ 的遞迴 cat CLI 和幾個 0★ 小專案，Homebrew 空著。
