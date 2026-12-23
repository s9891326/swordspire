# 系統架構（初版提案）

## 技術選型

| 層 | 選擇 | 理由 |
|---|---|---|
| 後端 | Go | goroutine 適合「一場戰鬥一個房間」的模型 |
| 即時通訊 | WebSocket（`github.com/coder/websocket`） | 雙向、瀏覽器原生支援 |
| 帳號等 API | `net/http` | 需求簡單，先不引入框架 |
| 資料庫 | PostgreSQL（`github.com/jackc/pgx/v5`） | 製作與交易需要可靠的 transaction；標準庫沒有驅動，migration 自行實作（見 [database.md](database.md)） |
| 密碼雜湊 | argon2id（`golang.org/x/crypto`） | ACC-01；標準庫沒有 argon2 與 bcrypt |
| 文字正規化 | NFKC（`golang.org/x/text/unicode/norm`） | CRF-08 的武器名稱正規化；標準庫沒有 |
| 前端 | TypeScript + Vite | 文字介面不需要遊戲引擎 |
| 靜態版連線 | WebRTC＋Trystero（`trystero`，npm） | 不架伺服器就能用邀請碼配對；自行實作需處理多個公共中繼站、加密與重連 |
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
cmd/server/          伺服器進入點
cmd/wasm/            靜態網頁版進入點（瀏覽器的 Web Worker）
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
internal/local/      靜態網頁版的核心：本機存檔、組裝（見下方「靜態網頁版」）
internal/peer/       靜態網頁版的隊伍連線：身分確認、隊長與隊員之間的轉送、隊長轉移、隊員角色讀寫與重連、好友狀態與邀請
internal/pipe/       以事件收發的通道包裝成 `gateway.Conn`
internal/metrics/    指標（房間數、連線數、tick 耗時），標準函式庫輸出 Prometheus 文字格式
content/             招式、怪物、道具、配方、成就、戰報模板
web/                 前端
migrations/          資料庫 migration
```

目錄在實作到對應 issue 時才建立。

開發時前端由 Vite 提供，`/api` 與 `/ws` 代理到本機伺服器（見 `web/vite.config.ts`）；正式部署由伺服器提供建置好的靜態檔（`SWORDSPIRE_WEB_DIR`）。

前端只用 TypeScript 與 Vite，不用框架；畫面狀態與顯示規則（`web/src/state.ts`）與 DOM 分開，用 Node 內建的測試工具測試。

前端入口 `web/src/main.ts` 只綁定事件；共用狀態在 `app.ts`（各模組經 `app` 物件讀寫），大廳與角色請求在 `lobby.ts`，連線、登入與開機流程在 `session.ts`，戰鬥畫面在 `battleScreen.ts`。樣式 `style.css` 只列出 `@import`，內容依畫面分在 `web/src/styles/`，載入順序即層疊順序，不可調換。

## HTTP API

- `GET /healthz`：健康檢查。
- `GET /metrics`：指標，在獨立的監聽位址（`SWORDSPIRE_METRICS_ADDR`）。
- `GET /api/battle/options`：建立角色與開戰前的選項。`weapons` 與 `styles` 每項含 `id`、`name`；`refill_percents` 是自動補給可選的 HP 百分比門檻；`tick_ms` 是一個 tick 的毫秒數；`tower`（`layers`、`stages_per_layer`、`boss_every`）讓畫面把全塔序號換算成層與關；`advance_stages` 是連續推進最多打的關數；`start_stages` 是所有可能起始關的關卡資訊（格式同 `run.intermission` 的 `upcoming`），供出發畫面顯示；`event` 是開放中的限時活動魔王（格式同 `start_stages` 的項目，`floor` 為 -1），活動期間外省略。
- `POST /api/register`、`POST /api/login`：內文是 JSON `username`、`password`（`Content-Type` 必須是 `application/json`）；成功回 `username`（註冊 201、登入 200 並設定 session cookie）。註冊不自動登入。
- `POST /api/logout`：讓目前的 session 失效、清除 cookie，回 204。
- `GET /api/session`：回目前登入的 `username`，未登入回 401。
- `GET /api/character`：目前帳號的角色（能力值、等級、經驗、屬性點、晶幣、素材、熟練度與劍技解鎖狀態、劍技欄位數 `skill_slots`、各武器熟練度 `proficiencies`、戰鬥紀錄 `record`、剛開放且尚未通過任何一關的新層第 1 關 `new_layer_stage`，沒有時為 0）；沒有角色回 404 `no_character`。
- `POST /api/character/skills`：JSON `skills`（劍技 ID 陣列），設定目前武器的劍技欄，回更新後的角色；爬塔期間回 409 `in_run`。
- `POST /api/character`：JSON `name`、`weapon`，建立角色，成功回 201 與角色。
- `POST /api/character/attributes`：JSON `strength`、`agility`、`vitality`、`spirit`、`luck`（可省略，至少一項大於 0），分配屬性點，回更新後的角色。
- `POST /api/character/equipment`：JSON `equipment_id`、`slot`（`main_hand`、`off_hand`、`body`、`accessory_1`、`accessory_2`，空字串代表卸下），回更新後的角色。角色回應的 `equipment` 列出每件裝備。
- 爬塔期間（出發到回城或全滅，含整備點）`POST /api/character/attributes`、`/api/character/equipment`、`/api/shop/buy`、`/api/shop/sell`、`/api/craft`、`/api/enhance`、`/api/dismantle` 回 409 `in_run`，由 WebSocket 閘道提供判斷（`HandlerOptions.Busy`）。
- `GET /api/quests`：任務清單（`id`、`name`、`category`、`description`、`state`〔`locked`、`active`、`ready`、`done`〕、`goal`〔`type`、`target` 顯示名稱、`count`、`progress`〕、`reward`〔`exp`、`coins`、`items`〕）。`POST /api/quests/claim`：JSON `quest_id`，領獎並回更新後的角色；已領過的不重複發放。爬塔期間回 409 `in_run`。
- `GET /api/friends`：好友（PTY-16、17）。回 `friends`、`incoming`（收到的邀請）、`outgoing`（送出的邀請），每項含 `name`、`level`、`weapon`（武器名稱），`friends` 另有 `status`（`offline`、`town`、`party`、`run`）；以及上限 `max_friends`。`POST /api/friends/request`、`/accept`、`/decline`、`/cancel`、`/remove`：JSON `name`（對方角色名稱），回更新後的清單。爬塔期間可用。錯誤碼見[組隊系統](requirements/03-party.md)的好友。
- `GET /api/leaderboard`：爬塔排行榜（WLD-16），需登入。回 `entries`（最多 50 列），每列含 `rank`、`name`、`level`、`self`（是否自己）、`floor`（最高通過關）、`start_floor`、`end_floor`、`wiped`、`ended_at`、`members`（`name`、`weapon`、`weapon_kind`）。另回 `first_clears`（WLD-08 樓層首殺，關卡由高到低），每項含 `floor`、`cleared_at`、`self`、`members`；有掛稱號的角色在 `entries` 與 `members` 附 `title`。紀錄由戰鬥房間在一趟結束時以 `battle.WithRunLog`、通過 BOSS 關時以 `battle.WithBossClear` 回報，閘道交給 `account.Leaderboard` 保存。
- `GET /api/achievements`：成就清單（`id`、`name`、`description`、`title`、`unlocked`、`progress`、`count`）與目前掛上的 `selected`。`POST /api/character/title`：JSON `achievement_id`（空字串代表取下），回更新後的角色（角色回應的 `title` 是稱號文字）；未解鎖或不存在回 400 `invalid_input`。
- `GET /api/recipes`：製作配方（`id`、產物 `item`、`kind`、`slot`、`rarity`、`quantity`、`coins`、`materials`〔需求 `quantity` 與持有 `owned`〕、防具與飾品的 `quality`〔`min` 含鍛造熟練度加成、`max`、`base_min`〕、`named`〔主手武器〕、`can_craft`）、角色的 `forging` 與命名規則 `naming`（`max_length`、`min_percent`、`max_percent`）。`POST /api/craft`：JSON `request_id`、`recipe_id`、`quantity`（省略為 1，武器只能是 1）、`name`（武器必填，其他不可帶），回更新後的角色，鑄造武器時另有 `forged_id`；同一個 `request_id` 只執行一次。角色回應附 `forging`，裝備附 `quality`（100 為標準），命名鑄造的武器另有 `forged`（`name`、`attack_pct`、`strength_pct`、`agility_pct`）。
- `GET /api/enhance`：強化規則（`max_level`、`levels`〔`level`、`success`、`coins`〕、輔助素材 `boost`〔`item`、`per_item`、`max_items`、持有量 `owned`〕、各方向 `directions` 的每級加成與 `success_penalty`）。`POST /api/enhance`：JSON `request_id`、`equipment_id`、`direction`、`boosters`（省略為 0），回更新後的角色，首次執行時多一個 `result`（`success`、`rate`、`level`）；同一個 `request_id` 只執行一次。裝備附 `enhance` 與依序每一級方向的 `enhance_steps`。
- `POST /api/character/lock`：JSON `locked`（布林）加上 `equipment_id`（裝備）或 `item_id`（背包裡的素材與消耗品）擇一，鎖定或解鎖，回更新後的角色；重複設定不出錯，爬塔期間也可操作。鎖定的裝備不能賣出或分解，鎖定的道具不能賣出，也不會被製作與強化（增幅道具）消耗；角色回應的裝備與道具附 `locked`。
- `POST /api/dismantle`：JSON `request_id`、`equipment_id`，分解背包裡的一件裝備，回更新後的角色；同一個 `request_id` 只執行一次（與商店、製作、強化共用收據）。裝備附 `salvage`（分解可拆回的素材）。
- `GET /api/shop`：商店販售的道具（`id`、`name`、`kind`、`price`，裝備另有 `slot`）。`POST /api/shop/buy`：JSON `request_id`、`item_id`、`quantity`；`POST /api/shop/sell`：`request_id` 加上 `item_id` 與 `quantity`（素材與消耗品）或 `equipment_id`（背包裡的裝備）擇一。回更新後的角色；同一個 `request_id` 只執行一次，重送不重複扣款。角色回應的道具與裝備附 `sell_price`（0 代表不收購）。
- 角色與商店 API 需登入，錯誤格式同帳號 API，另有 `no_character`（404）、`character_exists`、`name_taken`（409）。欄位定義見 `internal/account/character_http.go`。
- 帳號 API 的錯誤是 `code` 與 `message`；`code` 有 `invalid_input`（400、415）、`username_taken`（409）、`bad_credentials`、`unauthorized`（401）、`internal`（500）。

## 核心原則

- **引擎是純函式式狀態機**：輸入「狀態＋指令＋tick」，輸出「新狀態＋事件」。亂數由外部注入。
- **房間狀態只由房間 goroutine 修改**：其他元件透過 channel 傳指令。
- **每次結算只做一次**：房間 goroutine 在過關、回城、全滅時各呼叫一次結算函式保存結果；這趟結束的結算完成後才送出結束訊息、接受下一趟。
- **事件與文案分離**：引擎送結構化事件，由文案模板依玩家選擇的風格轉成戰報。

## WebSocket 訊息格式

```json
{ "type": "party.join", "seq": 12, "data": { "code": "A1B2C3" } }
```

| 方向 | type | 用途 |
|---|---|---|
| C→S | `battle.start` | 用自己的角色開始單人爬塔（可省略的 `style`；`event` 為 true 時改為挑戰限時活動魔王），組隊中不可用 |
| C→S | `report.style` | 切換自己的戰報風格（`style`），伺服器回新的 `battle.snapshot` |
| C→S | `party.create` / `party.join` / `party.leave` | 建立（`public`、`name`、`description`，名稱與簡介可省略）、用邀請碼加入（`code`）、離開 |
| C→S | `party.mode` | 在城鎮改自己的戰鬥模式（`mode`：`attack`、`defend`） |
| C→S | `party.kick` / `party.transfer` / `party.floor` / `party.depart` | 隊長操作：踢人與轉移（`member_id`）、選起始關（`floor`，全塔序號；-1 是限時活動挑戰）、出發 |
| C→S | `friend.invite` | 邀請好友加入自己的隊伍（`name`） |
| S→C | `friend.invited` | 邀請已送達（`name`；同時建立了隊伍時帶 `created`） |
| S→C | `friend.invitation` | 收到好友的組隊邀請（`name`、`code`、`floor`） |
| S→C | `friend.changed` | 好友清單有變動，客戶端重新讀取（`data` 是空物件） |
| C→S / S→C | `party.list` | 查詢公開隊伍（可省略的 `floor` 篩選）；回應用同一個 type |
| S→C | `party.state` | 自己的隊伍狀態 |
| C→S | `run.mode` / `run.continue` / `run.return` | 整備點：改自己的戰鬥模式（`mode`）、隊長讓全隊繼續、隊長讓全隊回城（單人出戰時是本人）；`run.continue` 與 `run.return` 的 `data` 需為空物件 |
| C→S | `run.advance` | 整備點隊長讓全隊連續推進（WLD-12），限制與 `run.continue` 相同；`data` 需為空物件 |
| C→S | `run.retreat` | 關卡進行中隊長讓全隊撤退（WLD-17，單人出戰時是本人）；不在戰鬥中回 `not_fighting`；`data` 需為空物件 |
| C→S | `run.potion` | 整備點對自己喝回復藥水；`have` 是送出時看到的剩餘數量，用來擋掉重送 |
| C→S | `run.equip` | 整備點更換自己的主手武器或副手（WLD-15）：`equipment_id`（背包裡的裝備）、`slot`（`main_hand` 或 `off_hand`）；以裝備編號指定，重送不會換錯，被拒絕回 `equip_rejected` |
| C→S | `run.refill` | 設定自己的自動補給門檻（`percent`，0 是關閉），任何時候都可送，客戶端每次連線時送一次 |
| C→S | `chat.send` | 隊伍聊天（`text`） |
| S→C | `chat.messages` | 隊伍聊天訊息 |
| S→C | `run.intermission` | 進入整備點（或在整備點接回）時的收穫 |
| S→C | `battle.snapshot` | 完整狀態（進場、重連） |
| S→C | `battle.events` | 每個 tick 的事件批次 |
| S→C | `error` | 錯誤碼與訊息，附原請求 `seq` |

目前已實作 `battle.start`、`report.style`、`party.*`、`friend.*`、`run.*`、`chat.send`、`chat.messages`、`battle.snapshot`、`battle.events`、`run.intermission`、`error`。

- 端點是 `GET /ws`，只接受同來源的瀏覽器連線與文字訊息。需帶有效的 session cookie，否則回 401。
- 同一帳號只保留最新的連線。伺服器主動中斷時的關閉碼：`4001` 被新連線取代、`4002` 已登出、`1001` 伺服器關閉。
- 客戶端訊息的 `seq` 是客戶端遞增的正整數；外層與 `data` 都拒絕未知欄位。伺服器訊息只有 `error` 帶 `seq`（格式錯誤到讀不出 `seq` 時省略）。
- `error` 的 `data` 是 `code` 與 `message`；`code` 有 `bad_message`、`unknown_type`、`invalid_data`、`rate_limited`、`battle_in_progress`、`no_battle`、`no_character`、`internal`，`equip_rejected`（整備點換裝被拒絕，訊息說明原因），以及組隊的 `in_party`、`not_in_party`、`party_not_found`、`party_full`、`party_kicked`、`not_leader`、`member_offline`（有成員離線不能出發）、`floor_locked`、`no_member`、`no_attacker`，好友邀請的 `not_friends`、`friend_offline`、`friend_busy`，活動期間外挑戰的 `event_closed`，整備點的 `not_resting`（不在整備點）、`too_soon`（停留未滿 1 秒）、`top_floor`（已到本層最後一關，只能回城）、`not_fighting`（不在戰鬥中，不能撤退）、`full_hp`、`no_potion`、`potion_changed`（藥水數量與 `have` 不符）。
- `battle.snapshot`：`style`、`styles`（可選風格）、`you`（自己的角色 ID），加上 `battle.events` 的欄位，其中 `lines` 是目前為止的全部戰報。
- `battle.events`：`phase`（`fight` 關卡進行中、`rest` 整備點、`over` 這趟結束）、`floor`（目前的關，全塔序號，見 06-world.md）、`tick`（房間累計的 tick，戰鬥與整備點連續遞增）、`ended`（這趟結束）、`victory`（結束時 true 是回城、false 是全滅）、`retreat`（以撤退結束時的原因：`order`、`timeout`、`deserted`，此時 `victory` 為 true；其他時候省略）、`advancing`（連續推進進行中時為 true，其他時候省略）、`fighters`、`lines`（這個 tick 新增的戰報；每行有 `seq`、`tick`、`category`、`text`，另可有結構化標記 `tags` 與傷害數字位置 `damage_at`、`damage_len`，見 02-combat.md 的 UI-09）；狀態與戰報都沒變的 tick 不送。這趟結束的那一批附自己角色整趟累計的 `settlement`（是否保存成功、經驗 / 晶幣 / 掉落 / 消耗道具 / 熟練度、等級與屬性點變化、解鎖的劍技，全滅時另有 `lost_coins`、`lost_items`）。結束後另附全隊相同的 `stats`（每位角色的 `id`、`name`、`damage`、`parries`、`taken`、`switches`）。閘道預設啟用立即結算（`Options.Live` 為 true 時才逐 tick 進行）：房間在每一關開始時一次打完，整場戰報合成一批 `battle.events` 送出，之後才是 `run.intermission`；戰報行的 tick 仍是戰鬥內的時間。
- `run.intermission`：`gear`（自己的主手武器與耐久、副手與背包裡可換的武器 `spares`；主手空著時 `weapon.broken` 為 true）、`cleared`（剛通過的關）、`next`（繼續時的關，0 代表已到本層最後一關）、`continue_at`（隊長可按繼續的 tick，與 `battle.events` 的 `tick` 同一時鐘）、`gained`（這一關入帳的結算）、`haul`（`coins`、`items`：本趟尚未帶回的收穫，每位觀看者看到自己的）、`potions`（自己剩下的回復藥水，喝藥後整備點訊息重送給本人）、`event`（進整備點前遇到的關卡間事件，沒有時省略：`name`、`kind`〔`chest`、`spring`、`trap`〕、`line`，以及對自己的 `coins`、`items`、`hp`、`sp` 變化）、`upcoming`（下一關：`floor`、`boss`、`monsters` 各含 `name`、`count`、`weaknesses`〔`slash`、`pierce`、`blunt`〕、`drops` 道具名稱；本層最後一關時省略）、`opened`（自己剛開放的新層第 1 關，格式同 `upcoming`）、`advance`（停在這個整備點的連續推進彙總：`stages`、`reason`〔`done`、`boss`、`top`、`low_hp`、`timeout`〕、期間收穫 `coins`、`items`；此時 `gained` 是推進期間的合計）。進入整備點時緊接在該批 `battle.events` 之後送出；在整備點重連時緊接在 `battle.snapshot` 之後。
- `fighters` 每項含 ID、名稱、隊伍、HP / SP 與上限、階段、模式；玩家另有 `weapon`（武器名稱、耐久與上限、是否低耐久、是否已碎裂徒手）；怪物另有 `parts`（各部位的 ID、名稱、剩餘耐久與上限、是否破壞）；攻擊前搖與判定中附 `action`（招式、預兆、目標、下一段判定 tick）。欄位定義見 `internal/battle/message.go`。
- 一條連線同時只觀看一趟爬塔，這趟結束後才能再開。房間不因沒有觀看者而停止；這趟結束後，沒有觀看者且沒有角色還在重連時限內才回收。房間的階段是戰鬥（`fight`）→ 整備點（`rest`）→ 戰鬥……，直到隊長回城、全滅，或全員離線超過時限而自動回城；每一關建立新的引擎戰鬥，上一關的 HP / SP 以 `Carry` 帶入，戰報事件的 tick 加上該關的起點後接在同一份事件列表。
- 重連：閘道記錄每個帳號最近一場仍存在的戰鬥，新連線建立時向房間要求接回，成功即收到 `battle.snapshot`，客戶端不需送訊息。時限由房間以 tick 計算，超過時通知組隊系統移除保留的位置。
- 隊長出發時，全隊連線在房間啟動前訂閱同一個房間，各自收到 `battle.snapshot`，之後依相同順序收到 `battle.events`。`party.state` 與戰鬥訊息由不同 goroutine 送出，兩者之間沒有固定順序。
- 沒有 `data` 欄位的組隊操作（`party.leave`、`party.depart`）仍需帶空物件。成功的組隊操作不另外回應，結果由 `party.state` 送給受影響的成員。
- `party.state`：`party`（不在隊伍時為 null）、`reason`（`left`、`kicked`、`departed`、`returned`，一般變更省略）。`party` 含 `code`、`name`、`description`、`public`、`floor`、`floors`（可選的起始關）、`you`（自己的成員 ID）、`in_battle`、`members`（`id`、`name`、`level`、`weapon`、`mode`、`leader`、`offline`）。
- `party.list` 回應：`floor`、`parties`（`code`、`name`、`description`、`floor`、`leader`、`members`、`max`）。
- `chat.messages`：`history`（true 是加入或重連時的近期訊息，取代客戶端手上的內容）、`messages`（`seq`、`member_id`、`name`、`text`，由舊到新）。聊天與 `party.state` 走同一個佇列，彼此順序固定；發言被拒絕時回 `error`（`not_in_party` 或 `invalid_data`）。
- 組隊狀態由 `party.Service` 以單一鎖依序修改，成員看到一致的順序；跟不上進度的連線會被中斷。

## 部署

單機 Docker Compose：一個 PostgreSQL 容器與一個伺服器容器（`Dockerfile`），細節與安全關閉見[非功能需求](requirements/07-non-functional.md)。

## 靜態網頁版（T81 起）

需求見[靜態網頁版](requirements/08-static-web.md)。Go 後端編譯成 WASM，在瀏覽器的 Web Worker 執行：

```
隊長：頁面 ─postMessage─ Worker（閘道、隊伍、戰鬥房間、角色）─ IndexedDB
        │ WebRTC DataChannel
隊員：頁面 ─postMessage─ Worker（角色與城鎮）─ IndexedDB
```

- 閘道依賴連線介面 `gateway.Conn`（依序、可靠的文字訊息），由 `Gateway.Serve` 服務；WebSocket 是其中一種實作，只編進伺服器版。Worker 訊息與 DataChannel 之後各自實作。
- 前端的請求與連線集中在 `web/src/transport.ts`，其他模組不直接使用 `fetch` 與 `WebSocket`；靜態版以 `useTransport` 換成瀏覽器內的核心。
- 閘道只透過 `Characters` 介面（`Get`、`Settle`、`Equip`）存取角色：隊長自己的讀本機存檔，隊員的轉成 DataChannel 請求。
- `internal/local` 組裝閘道、角色 API 與存檔。存檔是一份 JSON，實作 `internal/account` 的儲存介面；每次修改在副本上進行，整份寫入 IndexedDB 成功後才生效。
- 頁面與 Worker 的訊息格式定義在 `web/src/static/core.ts`：HTTP API 請求、即時連線的開啟、收發與關閉。`internal/pipe` 把這種事件式的通道包裝成 `gateway.Conn`。
- `internal/peer` 的 `Node` 介於頁面與本機閘道之間：沒有組隊或自己是隊長時交給本機閘道，加入別人的隊伍後改為轉送給隊長。隊員在隊長的閘道是一般連線，帳號 ID 由隊員的公鑰對應，只在隊長的瀏覽器有意義。
- 瀏覽器之間的訊息是 JSON，`t` 為種類：`hello`、`proof`（確認版本與身分，完成前不接受其他訊息）、`game`（包一則閘道訊息）、`call`／`reply`（隊長請隊員的瀏覽器執行一件事，例如回傳角色）、`bye`、`transfer`／`moved`／`move`（轉移隊長）。定義見 `internal/peer/link.go`。
- 隊員的角色在自己的存檔裡，隊長以 `Node.Characters` 與 `Node.Runs` 存取（`internal/peer/characters.go`）：讀取與換裝等對方回覆；結算以角色副本先算出結果，內容放進待送清單，收到回覆才移除，重連後依序補送。隊員以 `account.Characters.SettleOnce` 檢查內容並略過重複的編號。
- 隊員把隊長送來的訊息放進佇列，由一個 goroutine 依序處理，存檔更新一定早於對應的畫面。
- 好友（`internal/peer/friends.go`）與隊伍連線分開：每位好友一個配對房間，名稱由排序後的兩把公鑰雜湊而成，雙方各自算出相同結果。連上後以同一套 `hello`／`proof` 確認金鑰，再交換 `profile`（角色與狀態）與 `invite`（組隊邀請）。`internal/local/friends.go` 提供與伺服器版格式相同的 `/api/friends`，以好友碼指定對象。頁面端是 `web/src/static/friendRooms.ts`。
- WebRTC 只能在頁面使用：`web/src/static/network.ts` 依核心的要求配對與收發文字，`link.ts` 用 Trystero 以邀請碼配對，並以流水號確保依序交付（`ordered.ts`；大訊息會分塊，小訊息可能先到），`manual.ts` 是手動連線碼。核心只看得到連線編號。
- 靜態版的閘道設定 `FixedLeader`：隊長不會換人，隊長離開時隊伍解散，`party.state` 的 `reason` 為 `disbanded`；和隊長斷線時為 `lost`。
- 前端以 Vite 的 `static` 模式建置，`web/src/edition.ts` 的 `STATIC` 區分兩版；另一版的程式不會打包。
- 進入點是 `cmd/wasm/`，內容由根目錄的 `embed.go` 內嵌。`npm --prefix web run build:static` 編譯 WASM 並建置到 `web/dist-static/`；`dev:static` 是開發伺服器（先執行一次 `npm --prefix web run wasm`）。
- WASM 自行以 gzip 壓縮成 `game.bin`，由 Worker 解壓縮，不依賴主機的壓縮設定。
- 靜態版專用的前端在 `web/src/static/`：`start.ts` 是啟動流程、`page.ts` 把共用的頁面調整成靜態版、`core.ts` 啟動 Worker 並實作傳輸層、`save.ts` 匯出與匯入存檔、`link.ts` 是瀏覽器之間的連線。
