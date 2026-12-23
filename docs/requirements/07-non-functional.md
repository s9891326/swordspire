# 非功能需求

| ID | 優先級 | 需求 |
|---|---|---|
| NFR-01 | P0 | 伺服器權威：客戶端只送意圖，所有判定在伺服器（靜態版例外，由隊長的瀏覽器判定，見[靜態網頁版](08-static-web.md)） |
| NFR-02 | — | 作廢（戰鬥改為全自動，玩家沒有時機輸入） |
| NFR-03 | P0 | 客戶端訊息限流與輸入驗證；聊天內容做長度限制與跳脫 |
| NFR-04 | P0 | 測試：戰鬥引擎行覆蓋率 80% 以上；CI 執行 `go test -race`、`go vet`、lint |
| NFR-05 | P0 | 遊戲內容（招式、怪物、道具、配方）與程式分離 |
| NFR-06 | P1 | 效能目標：單機 100 場同時戰鬥（約 600 連線），tick 處理 p99 低於 20ms |
| NFR-07 | P1 | 可觀測性：結構化日誌、戰鬥房間數與 tick 耗時指標 |
| NFR-08 | P1 | 一鍵啟動：Docker Compose 啟動完整服務 |
| NFR-09 | P1 | 資料庫 migration 版本化，附備份方式 |
| NFR-10 | P1 | 伺服器關閉時等待或安全中止進行中的爬塔，不遺失已結算資料 |

## 客戶端訊息限制（NFR-03）

- 單則訊息上限 4096 位元組，超過或傳二進位訊息即中斷連線。
- 每條連線每秒 5 則、瞬間最多 10 則（含格式錯誤的訊息）；超量的訊息不處理並回 `rate_limited`，同一連線累積丟棄 50 則即中斷。
- 每 30 秒保活一次；保活回應或單次寫入超過 10 秒即中斷。接收太慢（積壓超過 64 則戰鬥訊息）也中斷。
- 聊天的長度限制與跳脫見[組隊系統](03-party.md)的隊伍聊天。

## 效能與壓力測試（NFR-06）

`task load`（或設 `SWORDSPIRE_LOADTEST=1` 執行 `go test ./internal/gateway/ -run "TestLoad$" -v`）建立 100 個 6 人隊伍、600 條 WebSocket 連線，以每 100ms 一個 tick 的逐步模式戰鬥 30 秒；tick 處理 p99 需低於 20ms、tick 數不得少於理論值的九成、沒有連線中斷。客戶端與伺服器在同一個程序，不含資料庫。耗時且受機器影響，不在 CI 執行；修改引擎、房間或閘道的效能相關部分時手動重跑。

2026-12-03 在開發機（Windows 11）的結果：tick p99 約 0.9ms，最大約 28ms。

## 可觀測性（NFR-07）

- 日誌是 `log/slog` 的 JSON 格式，寫到標準輸出。
- `GET /metrics`（Prometheus 文字格式）在另一個監聽位址提供：`SWORDSPIRE_METRICS_ADDR`，預設 `127.0.0.1:9090`，`off` 關閉。端點沒有驗證，不可對外開放。
- 指標：`swordspire_battle_rooms`（執行中的房間）、`swordspire_battle_rooms_started_total`、`swordspire_websocket_connections`、`swordspire_battle_tick_seconds`（直方圖）。tick 耗時包含引擎、事件處理與廣播，不含結算存檔；立即結算模式下每個模擬的 tick 各記一次，不含整批戰報的廣播。

## 部署（NFR-08）

- `docker compose up -d --build --wait` 啟動 PostgreSQL 與遊戲伺服器；伺服器容器同時提供網頁（`SWORDSPIRE_WEB_DIR`）、API 與 WebSocket，網址 <http://localhost:8080>，啟動時自動升級資料庫。
- 可覆寫的變數：`SWORDSPIRE_DB_PASSWORD`（只在第一次建立資料庫時生效）、`SWORDSPIRE_BIND`（預設 `127.0.0.1`）、`SWORDSPIRE_COOKIE_SECURE`、`SWORDSPIRE_LOG_LEVEL`。
- 目標是單機部署。對外服務需自備 HTTPS 反向代理，轉送時保留原本的 `Host`（WebSocket 只接受同來源）。備份方式見[資料庫](../database.md)。

## 安全關閉（NFR-10）

收到 `SIGINT` / `SIGTERM` 時依序：停止接受新的 HTTP 請求並等進行中的完成（最多 10 秒）→ 拒絕新的 WebSocket 連線 → 中止所有進行中的爬塔 → 把結束訊息送給客戶端（最多等 2 秒）→ 以關閉碼 `1001` 中斷連線 → 關閉資料庫。

中止爬塔視為全隊回城：先前通過的關卡已入帳的經驗、熟練度不變，尚未帶回的晶幣與掉落入帳；進行中的關卡作廢，沒有獎勵，也不扣戰鬥中用掉的道具，但主手武器到中止當下的磨損與碎裂照常保存（已碎裂的武器不再出現在裝備與背包）。預設的立即結算模式下每一關已在開始時打完並存檔，所以只需帶回收穫。程序被強制結束（`SIGKILL`、當機）時尚未帶回的收穫會遺失，已寫入資料庫的資料不受影響。
