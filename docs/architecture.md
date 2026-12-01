# 系統架構（初版提案）

## 技術選型

| 層 | 選擇 | 理由 |
|---|---|---|
| 後端 | Go | goroutine 適合「一場戰鬥一個房間」的模型 |
| 即時通訊 | WebSocket（`github.com/coder/websocket`） | 雙向、瀏覽器原生支援 |
| 帳號等 API | `net/http` | 需求簡單，先不引入框架 |
| 資料庫 | PostgreSQL | 製作與交易需要可靠的 transaction |
| 前端 | TypeScript + Vite | 文字介面不需要遊戲引擎 |
| 遊戲內容 | YAML（`go.yaml.in/yaml/v3`） | 可讀、可版控、啟動時驗證 |

## 元件

```
瀏覽器 ──HTTP──▶ auth / character / inventory
       ──WS───▶ gateway ─▶ party ─▶ battle room (每房一個 goroutine)
                                        │
                                    combat engine（純邏輯，無 I/O）
                                        │ 結算
                                        ▼
                                    storage (PostgreSQL)
```

## 目錄規劃

```
cmd/server/          進入點
internal/config/     環境變數設定
internal/server/     HTTP 路由、健康檢查、啟動與安全關閉
internal/combat/     戰鬥引擎、自動戰鬥與怪物 AI（不依賴網路與資料庫）
internal/battle/     戰鬥房間、tick 迴圈、廣播
internal/party/      組隊
internal/gateway/    WebSocket 連線與協定
internal/account/    帳號、角色
internal/item/       背包、商店、製作
internal/content/    讀取與驗證 YAML
internal/narrate/    戰鬥事件轉戰報文字
internal/storage/    資料庫存取
content/             招式、怪物、道具、配方、戰報模板
web/                 前端
migrations/          資料庫 migration
```

目錄在實作到對應 issue 時才建立。

## 核心原則

- **引擎是純函式式狀態機**：輸入「狀態＋指令＋tick」，輸出「新狀態＋事件」。亂數由外部注入。
- **房間狀態只由房間 goroutine 修改**：其他元件透過 channel 傳指令。
- **事件與文案分離**：引擎送結構化事件，由文案模板依玩家選擇的風格轉成戰報。

## WebSocket 訊息格式

```json
{ "type": "party.join", "seq": 12, "data": { "code": "A1B2C3" } }
```

| 方向 | type | 用途 |
|---|---|---|
| C→S | `party.create` / `party.join` / `party.ready` | 組隊 |
| C→S | `run.mode` / `run.continue` / `run.return` | 改戰鬥模式、繼續、回城 |
| C→S | `chat.send` | 聊天 |
| S→C | `run.intermission` | 整備點狀態與本趟收穫 |
| S→C | `battle.snapshot` | 完整狀態（進場、重連） |
| S→C | `battle.events` | 每個 tick 的事件批次 |
| S→C | `error` | 錯誤碼與訊息，附原請求 `seq` |

## 尚未決定

部署環境、前端是否使用框架。
