# 從原始碼編譯 Catree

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


## 發布

在 Mac 上跑 `make release`：用 Developer ID 憑證簽章、送 Apple 公證，dmg 會放在
`build/`。需要在 `.local/dev.mk` 設 `RELEASE_SIGN`，以及 `mygo.json` 指定的公證
設定檔，兩者怎麼準備寫在 Makefile 裡。Windows 和 Linux 的安裝檔由 CI 產生，沒有簽章。

發版前先跑 `python3 scripts/release-strings.py`：它會列出上一版之後新增和改過的介面
字串，各語言並排。請逐句讀過，也請看得懂兩種語言的人讀一遍。測試只能檢查句子裡提到的
介面名稱確實存在，沒辦法判斷句子講的對不對。

上傳前用 `python3 scripts/release-names.py <來源> <目的>` 把每個安裝檔改成只寫平台、不帶版本的檔名，
例如 `catree-macos-arm64.dmg`，並產生 checksum 檔。檔名每一版都一樣，
所以 `releases/latest/download/catree-macos-arm64.dmg` 永遠連到最新版：
發布時要設成 latest，不要標成 pre-release。

Microsoft Store 用的是另一個套件，在 release 發布之後才做。
`gh workflow run msix.yml --ref main` 會在 CI 上用發布的那個 commit 打包，
`catree.msix` 放在 `catree-msix` 這個 artifact 裡。套件不用自己簽章，Store 會簽。
套件的版本號和 app 的不一樣：Store 要四段數字，而且每次上傳都要比上一次大。
`python3 scripts/store-version.py` 會算出該用哪個，例如 `0.1.0-beta.7` 是
`1.0.70.0`；還沒定規則的版本它會直接報錯。第一個正式版是 1.1.0，Store 上是
`1.1.0.0`：Store 的 1.0 已經被 beta 用掉了，所以沒有 1.0.0。

從 1.1.0 開始，版本號就是三段數字，不再有 beta：Store 的版本號沒辦法標示 beta，
不用 beta 的話每個管道的版本號就都一樣。修 bug 或小更新加第三段，有新功能加第二段，
大改版或大重構加第一段。

到 Partner Center 對產品開一個更新（Start update），在 Packages 上傳新套件，
舊的會被它取代；在每個語言的商店頁寫這一版的新內容，然後送審。
審核通過之前不會公開。從 Store 安裝的 app 不會向 GitHub 查新版本，由 Store 更新。

release 公開之後，到 repo 的 Discussions 在 Announcements 分類發一則公告：
英文在前、繁體中文在後，標題照先前的寫法（`Catree 1.1.1 is out / 1.1.1 發布了`），
寫這一版改了什麼、從哪裡下載。完整清單放在 release 的說明裡，
公告只挑對使用者最重要的幾項。

## README 的截圖

截圖不開視窗，拍的是專門做出來的示範 repo。指令見
[development.md](development.md#the-pictures-of-the-readme)。
