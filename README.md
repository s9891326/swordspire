# 劍塔紀元 SwordSpire

多人連線的**文字戰鬥 RPG**。玩家在瀏覽器裡組隊、整備角色並選擇戰鬥模式，透過戰報觀看全自動戰鬥，逐層攻略浮空高塔、擊敗樓層 BOSS、蒐集素材打造自己的武器。

戰鬥風格參考《刀劍神域》的概念（劍技、硬直、切換、樓層 BOSS），但世界觀、名稱與招式皆為原創。

```
【第 5 層 BOSS】赤斧犬人王 HP ████████░░ 78%
⚠ 赤斧犬人王壓低身體，赤斧泛起紅光——「赤斧橫掃」即將發動！(2.5 秒)
阿凱 使出【招架】…… 成功！赤斧犬人王出現破綻！
小雪 切換上前，【三連突刺】命中弱點！ 412 傷害
```

## 狀態

開發中（M2 多人組隊）。目前可在網頁上註冊登入、建立角色，觀看角色自動對戰一隻怪，累積經驗、熟練度與素材；可以建立或加入隊伍、選擇戰鬥模式，由隊長出發讓全隊一起挑戰依人數增強的敵人。

## 一行啟動

只需要 Docker，建置並啟動資料庫與遊戲伺服器，然後開啟 <http://localhost:8080>：

```powershell
docker compose up -d --build --wait
```

停止用 `docker compose down`（資料保留）。部署設定、指標與壓力測試見[非功能需求](docs/requirements/07-non-functional.md)。

## 啟動與測試

已安裝 [go-task](https://taskfile.dev) 時，一行指令啟動資料庫、伺服器與前端，然後開啟 <http://localhost:5173> 遊玩（Ctrl+C 結束）：

```powershell
task dev
```

其他工作用 `task` 列出：`task db:reset` 清空本機資料、`task check` 跑收尾檢查。以下是不用 task 的手動步驟。

需要 Go 1.27、Node.js 24 以上與 Docker（或自備 PostgreSQL）。先啟動資料庫：

```powershell
docker compose up -d --wait db
```

設定資料庫連線字串（目前的終端機有效）：

```powershell
$env:SWORDSPIRE_DATABASE_URL = "postgres://swordspire:swordspire@127.0.0.1:5432/swordspire?sslmode=disable"
```

再啟動伺服器（會自動升級資料庫結構，備份方式見[資料庫](docs/database.md)）：

```powershell
go run ./cmd/server
```

遊戲內容放在 [content/](content/)，啟動時驗證，有誤就啟動失敗；格式見[怪物與 BOSS](docs/requirements/04-monster-boss.md)。請在專案根目錄啟動。

啟動後開啟 <http://127.0.0.1:8080/healthz>，應回傳 `{"status":"ok"}`。按 Ctrl+C 結束。設定用的環境變數見 [.env.example](.env.example)。

網頁前端在另一個終端機啟動，開啟終端機顯示的網址（預設 <http://localhost:5173>）即可遊玩。伺服器要監聽預設的 `127.0.0.1:8080`。

```powershell
npm --prefix web install
```

```powershell
npm --prefix web run dev
```

測試與前端建置：

```powershell
go test ./...
```

```powershell
npm --prefix web test
```

```powershell
npm --prefix web run build
```

```
docker compose up -d --build --wait

"/c/Program Files (x86)/cloudflared/cloudflared.exe" tunnel --url http://localhost:8080
```

## 文件

| 文件 | 內容 |
|---|---|
| [需求總覽](docs/requirements/00-overview.md) | 願景、核心循環、範圍、名詞表 |
| [帳號與角色](docs/requirements/01-account-character.md) | 登入、角色、等級、熟練度 |
| [戰鬥系統](docs/requirements/02-combat.md) | 時間軸、劍技、防禦、切換、狀態 |
| [組隊系統](docs/requirements/03-party.md) | 房間、聊天、協力、戰利品 |
| [怪物與 BOSS](docs/requirements/04-monster-boss.md) | AI、預兆、階段、部位破壞 |
| [裝備與製作](docs/requirements/05-item-crafting.md) | 武器、防具、飾品、鍛造、強化 |
| [世界與進程](docs/requirements/06-world.md) | 城鎮、樓層、探索、任務 |
| [非功能需求](docs/requirements/07-non-functional.md) | 效能、安全、測試、維運 |
| [靜態網頁版](docs/requirements/08-static-web.md) | 免伺服器遊玩、本機存檔、好友連線（規劃中） |
| [系統架構](docs/architecture.md) | 技術選型、模組、通訊協定 |
| [開發路線與 Issue 清單](docs/roadmap.md) | 里程碑、待開 issue、相依關係 |
| [資料庫](docs/database.md) | 本機資料庫、migration、備份與還原 |

## 技術

Go 後端（伺服器權威）＋ WebSocket ＋ TypeScript 網頁前端。詳見[系統架構](docs/architecture.md)。

## 開發流程

1. 從[開發路線](docs/roadmap.md)挑下一個項目，用 Feature issue 範本開 issue 並加入 GitHub Project。
2. 從 `main` 開分支：`feat/<issue編號>-<簡述>`。
3. 開 PR，內文寫 `Closes #<編號>`；CI 通過後自動合併（T02 起），規則見 [CLAUDE.md](CLAUDE.md)。
4. 需求有變動時，同一個 PR 內更新對應的需求文件。
