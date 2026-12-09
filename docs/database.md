# 資料庫

PostgreSQL。本機開發用根目錄的 [compose.yaml](../compose.yaml) 啟動：

```powershell
docker compose up -d --wait db
```

完整服務（含遊戲伺服器）的啟動方式見[非功能需求](requirements/07-non-functional.md)。

伺服器用 `SWORDSPIRE_DATABASE_URL` 連線（必填），範例見 [.env.example](../.env.example)。

## Migration（NFR-09）

- 檔案放 [migrations/](../migrations/)，檔名 `四位數版本_說明.sql`，版本從 `0001` 起連續遞增，編譯時內嵌進伺服器。
- 伺服器啟動時、接受連線前套用尚未套用的版本；全部在同一個 transaction，任何一個失敗就全部不套用並結束啟動。因此檔案內不可使用不能放在 transaction 裡的語法（例如 `CREATE INDEX CONCURRENTLY`）。
- 套用紀錄在 `schema_migrations`（版本、檔名、內容雜湊、時間）。已套用的檔案被改過，或資料庫版本比程式新，啟動失敗。
- 只往前升級，沒有降版腳本；要退回舊版時用升級前的備份還原。
- 同時啟動多個伺服器時以 advisory lock 排隊，不會重複套用。

## 角色資料

`characters`（每帳號一列，含 `forging` 鍛造熟練度與五項能力的已分配屬性點 `*_points`）、`character_proficiency`、`character_items`（素材與消耗品的堆疊數量）、`character_equipment`（每件裝備一列，`quality` 是品質百分比、預設 100，命名鑄造的武器另存 `custom_name`、三項百分比與鑄造它的 `forge_request`，`slot` 為 NULL 代表在背包，同一欄位唯一）、`character_loadouts`（每把配置過劍技欄的武器一列）、`character_counters`（任務進度用的擊倒與製作累計次數，以及限時活動魔王每天的擊倒次數 `event:怪物 ID:日期`）、`character_quests`（已領過獎的任務）。戰鬥紀錄是 `characters` 的 `record_*` 欄位。爬塔排行榜（WLD-16）在 `tower_runs`（每趟通過至少一關的爬塔一列：起始關、最高通過關、結束關、是否全滅、結束時間）與 `tower_run_members`（隊員的角色、當時的名稱與主手武器，刪除角色時一併刪除）。好友在 `friendships`：每對角色最多一列，`accepted` 為 false 代表 `requester_id` 送給 `addressee_id`、尚未回覆的邀請；修改時依角色 ID 順序鎖定雙方角色列。塔的解鎖進度是 `characters.unlocked_stages`（第 i 項是第 i 層已解鎖的最高起始關，0 代表該層尚未開放）。`server_secrets` 保存伺服器第一次啟動時產生的機密值（命名鑄劍的鹽值）；遺失或更換會改變同一天同一名字的數值，已鑄出的武器不受影響。能力值不存，由等級、已分配的屬性點與 `content/` 的數值算出。結算與分配屬性點都在單一 transaction 內以 `FOR UPDATE` 鎖定角色列。

## 備份與還原

升級版本前先備份。備份檔含帳號資料與密碼雜湊，不要放進版本控制。

備份（custom 格式，在容器內產生後複製出來，避免 PowerShell 重導向破壞二進位內容）：

```powershell
docker compose exec db pg_dump -U swordspire -d swordspire -Fc -f /tmp/swordspire.dump
```

```powershell
docker compose cp db:/tmp/swordspire.dump ./swordspire.dump
```

還原（先停止伺服器，容器中的用 `docker compose stop server`；會覆蓋目前的資料）：

```powershell
docker compose cp ./swordspire.dump db:/tmp/swordspire.dump
```

```powershell
docker compose exec db pg_restore -U swordspire -d swordspire --clean --if-exists --single-transaction /tmp/swordspire.dump
```

## 測試

資料庫測試需要 `SWORDSPIRE_TEST_DATABASE_URL`，每個測試建立自己的 schema，結束後刪除。沒設定時略過（CI 上視為失敗）。

```powershell
$env:SWORDSPIRE_TEST_DATABASE_URL = "postgres://swordspire:swordspire@127.0.0.1:5432/swordspire?sslmode=disable"
```

```powershell
go test ./...
```
