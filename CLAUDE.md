# 劍塔紀元 SwordSpire

多人組隊的文字戰鬥 RPG。Go 後端（伺服器權威）＋ WebSocket ＋ PostgreSQL ＋ TypeScript/Vite 前端 ＋ YAML 遊戲內容。

回覆、文件、issue、PR、遊戲文案一律用繁體中文；程式識別字用英文。

## 指令對照

| 我說 | 你做 | 做到哪裡停 |
|---|---|---|
| `下一個` | 依開發順序找下一項，開 issue、加看板、回填 roadmap | issue 開好，不寫程式 |
| `開 T0X` | 同上，指定項目 | 同上 |
| `做` | 實作目前的 issue 並跑檢查 | 不 commit，回報結果 |
| `開 PR` | commit、push、開 PR（`Closes #N`），roadmap 該列標 ✅ | 不合併 |
| `收尾` | 確認 PR 已合併，看板設 Done，切回 `main` 並 pull | 回報下一項是什麼，不開 |
| `改需求：…` | 只更新需求文件與 roadmap | 不寫程式、不 commit |

只有 `開 PR` 代表同意 commit 與 push。合併 PR 由我自己做。

## 開發順序

- 依 `docs/roadmap.md` 的代號 T01 → T32，一次只做一項。roadmap 把需求依相依關係排好了，不要照需求文件的檔名順序做。
- 完成的判斷：roadmap 的 Issue 欄有 ✅。下一項＝第一個沒有 ✅ 的列。
- 前一項 PR 未合併時，不開始下一項。
- P2 需求不做，除非我指定。

## 省用量規則

- 只讀這次需要的內容：先在 `docs/roadmap.md` 搜尋代號，再用需求編號（如 `CBT-04`）搜尋對應文件的相關段落。不要整批讀 `docs/`。
- `docs/architecture.md` 只在新增套件、模組或通訊訊息時讀。
- 不使用 subagent，不上網搜尋；真的需要先問我。
- 找程式用搜尋，只讀相關行；剛改過的檔案不重讀。
- 開發中只測改到的套件，收尾才跑一次完整檢查。測試不加 `-v`。
- 只做 issue 範圍內的事；發現其他問題用一句話提出，不順手改。
- 回覆精簡：改了什麼、檢查結果、未完成事項。不貼整份檔案或 diff。
- 一個 issue 完成後，提醒我開新 session（或 `/clear`）。

## 規格

### 架構

- 目錄依 `docs/architecture.md`，實作到才建立。
- `internal/combat` 不依賴網路、資料庫、系統時間；亂數與 tick 由外部注入，相同輸入得相同結果。
- 戰鬥房間狀態只由該房間的 goroutine 修改，其他元件用 channel 傳指令。
- 客戶端只送意圖，判定、亂數、扣款全在伺服器。
- 引擎輸出結構化事件，戰鬥文字由文案模板產生。
- 招式、怪物、道具、配方、數值放 `content/` YAML，不寫死在程式。
- 製作與交易在單一資料庫 transaction 內完成，重送不重複扣款。

### 程式

- 標準函式庫優先；已核准：`github.com/coder/websocket`。其他第三方套件先問我。
- `log/slog` 記錄日誌；錯誤用 `fmt.Errorf("...: %w", err)` 包裝，不用 `panic` 處理可預期錯誤。
- `context.Context` 放第一個參數；介面定義在使用端。
- 表格驅動測試；`internal/combat` 覆蓋率 80% 以上，時間窗口要測邊界 tick。
- 名稱原創，不使用《刀劍神域》的角色、招式、地名。

### 完成定義

1. `gofmt -l .` 無輸出
2. `go build ./...`、`go vet ./...`、`go test ./...` 通過；有 `golangci-lint` 設定檔時 `golangci-lint run` 通過
3. issue 驗收條件逐項確認，做不到的明講
4. 行為與需求不同時，同一次修改更新需求文件

本機沒有 gcc（`CGO_ENABLED=0`），`go test -race` 由 CI 執行（T02 起）。

## Git 與 GitHub

- 分支：`feat/<issue編號>-<簡述>`，從最新的 `main` 開。已在對應分支就直接用，不必再問。
- Commit：`feat|fix|docs|test|chore: 中文摘要`。
- issue：標題 `[T0X] …`，內容依 `.github/ISSUE_TEMPLATE/feature.md`，標籤 `enhancement`。
- Repo：`s9891326/swordspire`；看板 owner `s9891326`、編號 `4`。ID 如下，直接用，不用再查：

```bash
gh project item-add 4 --owner s9891326 --url <issue網址> --format json --jq .id
gh project item-edit --id <item id> --project-id PVT_kwHOAqejU84Bt2QJ \
  --field-id PVTSSF_lAHOAqejU84Bt2QJzhr9lXU --single-select-option-id <狀態>
```

狀態：Todo `f75ad846`、In Progress `47fc9ee4`、Done `98236657`。開 issue 設 Todo，開始實作設 In Progress。
