# 劍塔紀元 SwordSpire

多人組隊的文字戰鬥 RPG。Go 後端（伺服器權威）＋ WebSocket ＋ PostgreSQL ＋ TypeScript/Vite 前端 ＋ YAML 遊戲內容。

回覆、文件、issue、PR、遊戲文案一律用繁體中文；程式識別字用英文。

## 指令對照

| 我說 | 你做 | 做到哪裡停 |
|---|---|---|
| `T0X`、`做 T0X`、`#N` | 該項目的完整流程 | PR 開好並交給 CI 自動合併 |
| `下一個` | 依開發順序找下一項，跑完整流程 | 同上 |
| `開 T0X` | 只開 issue、加看板、回填 roadmap | issue 開好，不寫程式 |
| `改需求：…` | 只更新需求文件與 roadmap | 不寫程式、不 commit |

我只負責指定做哪個 issue。完整流程的指令即代表同意 commit、push、開 PR，以及 CI 通過後合併，中途不用問我，也不用叫我看 PR。

## 完整流程

1. **同步**：確認前一項 PR 已合併（沒合併先處理它），切到 `main` 並 pull。
2. **issue**：沒有就開，看板設 In Progress，開分支。
3. **實作**：完成到符合下方「完成定義」。
4. **PR**：roadmap 該列標 ✅，commit、push、開 PR（內文含 `Closes #N`）。
5. **合併**：由 `.github/workflows/ci.yml` 在所有檢查通過後自動 squash 合併並刪分支。所有檢查通過而 PR 仍未合併時，你可以自行執行 `gh pr merge --squash --delete-branch`；檢查未跑完或失敗時不可合併。在 App 綁定 PR 並開啟 Auto-fix，CI 失敗時修正後再 push。不要輪詢 CI。
6. **回報**後停止，不自動開始下一項。合併後看板由 GitHub 自動設為 Done。

### 停下來問我

遇到以下情況，不要讓 PR 被合併（尚未開 PR 就不開，已開則轉 draft），說明原因：

- 驗收條件做不到或無法驗證
- 需要未核准的第三方套件
- 需求矛盾，或有需要我決定的設計（遊戲規劃、規則與數值除外）
- CI 修了 3 次仍失敗
- `ci.yml` 不存在（建立它的 T02 除外）

不可用刪測試、跳過檢查、放寬 CI 的方式讓它通過。

## 遊戲設計由你決定

遊戲的規劃、規則與數值（招式、怪物、道具、時序、判定順序等）需求沒寫清楚時，由你自行定義，不用問我。決定寫進對應的需求文件（數值放 `content/`），並在回報與 PR 內文列出。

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

- 標準函式庫優先；已核准：`github.com/coder/websocket`、`go.yaml.in/yaml/v3`。其他第三方套件先問我。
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

### 自動合併（T02 建立）

- repo 是免費方案的私有 repo，沒有 GitHub auto-merge 與分支保護，所以用 workflow job 合併。
- 合併 job 以 `needs` 依賴所有檢查 job，只處理本 repo 分支、作者為 `s9891326`、非 draft、目標 `main` 的 PR；用 `GITHUB_TOKEN` 執行 `gh pr merge --squash --delete-branch`，權限只給合併所需。
- workflow 的 `pull_request` 事件需包含 `ready_for_review`。
