# 開發路線與 Issue 清單

依序由上往下開發（代號不一定連號，以列的順序為準）。**一次開一個（或少數幾個）issue**，開出後在「Issue」欄填上編號。

## 里程碑

| 里程碑 | 目標 | 完成條件 |
|---|---|---|
| M0 基礎建設 | 專案能建置、測試、跑 CI | CI 綠燈 |
| M1 單人戰鬥 | 網頁上觀看角色自動打贏一隻怪 | 戰報看得到招架、迴避、劍技 |
| M2 多人組隊 | 邀請朋友一起打 | 6 人同場、可重連 |
| M3 爬塔與 BOSS | 第 1～5 層完整可玩（**MVP**） | 隊伍爬到第 5 層擊敗赤斧犬人王 |
| M4 裝備與製作 | 打素材、做武器 | 鍛造與強化循環可用 |
| M5 擴充與上線 | 更多內容、可部署 | 第 6 層以上與部署流程 |
| M6 介面修正 | 畫面回饋清楚 | UI-07 完成 |
| M7 玩法改版 | 命名鑄劍、新能力值、百關多層塔 | 單人能在第 1 層穩定推進並開放第 2 層 |
| M8 介面重整 | 城鎮好找功能、戰鬥結果好讀 | UI-08～10 完成，桌面與手機皆可操作 |
| M10 社交 | 找得到朋友一起打 | 加好友後能看到對方狀態並邀進隊伍 |
| M13 試玩回饋二 | 看得懂能力值、背包好找、有聲音 | CHR-08、UI-12～14、PTY-19 完成 |
| M14 試玩回饋三 | 看得懂招式、武器有取捨、劍技更多 | CHR-09、UI-15、16、CRF-10、CBT-23、24、WLD-15 完成 |
| M15 介面優化 | 戰況一眼看懂、主流程好找 | UI-17～20 完成，桌面與手機皆可操作 |
| M16 排行 | 看得到誰爬得最高 | WLD-16 完成 |
| M17 試玩回饋四 | 不卡關、組隊不吃虧、前期順手 | T70～T77 完成，單人與三人隊都能穩定開放第 2 層 |
| M18 成就 | 有稱號可以炫耀、看得到誰先打通 | WLD-08 完成 |
| M21 靜態網頁版 | 不架伺服器，開網頁就能單人遊玩 | WEB-01～05 完成，GitHub Pages 上可從建立角色玩到爬塔 |
| M22 靜態版好友連線 | 不架伺服器也能和朋友組隊 | WEB-06～08 完成，不同網路的好友能組隊爬塔並各自取得收穫 |

## Issue 清單

「相依」欄是本表的代號，代號不等於 GitHub issue 編號。

### M0 基礎建設

| 代號 | 標題 | 需求 | 相依 | Issue |
|---|---|---|---|---|
| T01 | 建立 Go 專案骨架、目錄、設定讀取、健康檢查端點 | NFR-01 | — | [#1](https://github.com/s9891326/swordspire/issues/1) ✅ |
| T02 | CI：build、vet、lint、race 測試，通過後自動合併 | NFR-04 | T01 | [#3](https://github.com/s9891326/swordspire/issues/3) ✅ |
| T03 | 遊戲內容 YAML 格式、載入與驗證 | NFR-05、MON-01 | T01 | [#5](https://github.com/s9891326/swordspire/issues/5) ✅ |

### M1 單人戰鬥

| 代號 | 標題 | 需求 | 相依 | Issue |
|---|---|---|---|---|
| T04 | 戰鬥引擎：tick、動作生命週期、普通攻擊、傷害公式 | CBT-01、02 | T01 | [#7](https://github.com/s9891326/swordspire/issues/7) ✅ |
| T05 | 劍技、SP、冷卻、打斷；三種武器招式資料 | CBT-03、08、09 | T03、T04 | [#9](https://github.com/s9891326/swordspire/issues/9) ✅ |
| T06 | 迴避、格擋、招架與破綻 | CBT-04～06 | T04 | [#12](https://github.com/s9891326/swordspire/issues/12) ✅ |
| T07 | 怪物 AI 與攻擊預兆 | MON-02、03 | T03、T06 | [#14](https://github.com/s9891326/swordspire/issues/14) ✅ |
| T33 | 角色自動戰鬥：戰鬥模式、自動攻擊與防禦 | CBT-16、17、19 | T07 | [#16](https://github.com/s9891326/swordspire/issues/16) ✅ |
| T08 | 戰報文字與兩種風格、倒地、勝負結算 | CBT-10～12、20 | T33 | [#18](https://github.com/s9891326/swordspire/issues/18) ✅ |
| T09 | WebSocket gateway、戰鬥房間、輸入驗證與限流 | NFR-01、03 | T08 | [#20](https://github.com/s9891326/swordspire/issues/20) ✅ |
| T10 | 網頁戰鬥觀看畫面與風格切換 | UI-01、03、06 | T09 | [#22](https://github.com/s9891326/swordspire/issues/22) ✅ |
| T11 | 資料庫、migration、註冊登入 | ACC-01～03、NFR-09 | T01 | [#24](https://github.com/s9891326/swordspire/issues/24) ✅ |
| T12 | 角色建立、屬性、升級、熟練度、結算存檔 | CHR-01～04 | T08、T11 | [#26](https://github.com/s9891326/swordspire/issues/26) ✅ |

### M2 多人組隊

| 代號 | 標題 | 需求 | 相依 | Issue |
|---|---|---|---|---|
| T13 | 建立 / 加入隊伍、公開列表、隊長操作（已取消準備步驟） | PTY-01～03 | T09、T12 | [#28](https://github.com/s9891326/swordspire/issues/28) ✅ |
| T14 | 多人戰鬥同步、仇恨、人數縮放 | PTY-04、07、09 | T13 | [#30](https://github.com/s9891326/swordspire/issues/30) ✅ |
| T15 | 切換機制 | CBT-07 | T14 | [#32](https://github.com/s9891326/swordspire/issues/32) ✅ |
| T16 | 斷線重連 | PTY-05 | T14 | [#34](https://github.com/s9891326/swordspire/issues/34) ✅ |
| T17 | 隊伍聊天與獨立掉落 | PTY-06、08 | T14 | [#36](https://github.com/s9891326/swordspire/issues/36) ✅ |

### M3 爬塔與 BOSS（MVP）

| 代號 | 標題 | 需求 | 相依 | Issue |
|---|---|---|---|---|
| T18 | 背包、裝備欄、消耗品、自動使用與復活 | ITM-01～03、CBT-11、18 | T12 | [#38](https://github.com/s9891326/swordspire/issues/38) ✅ |
| T19 | 城鎮、商店、出發進塔 | ITM-04、WLD-01 | T18 | [#40](https://github.com/s9891326/swordspire/issues/40) ✅ |
| T34 | 爬塔循環：整備點、繼續與回城、收穫與全滅懲罰 | WLD-09、PTY-15、UI-05 | T14、T19 | [#42](https://github.com/s9891326/swordspire/issues/42) ✅ |
| T20 | BOSS 框架：階段、預兆、範圍攻擊、狂暴 | BOS-01～04 | T14 | [#44](https://github.com/s9891326/swordspire/issues/44) ✅ |
| T21 | 第 1～5 層內容、裂牙獸王、起始層解鎖與數值平衡 | WLD-03、BOS-05 | T15、T20、T34 | [#46](https://github.com/s9891326/swordspire/issues/46) ✅ |
| T35 | 戰鬥立即結算與武器耐久消耗 | CBT-22、CRF-05（消耗與損壞） | T21 | [#48](https://github.com/s9891326/swordspire/issues/48) ✅ |

### M4 裝備與製作

| 代號 | 標題 | 需求 | 相依 | Issue |
|---|---|---|---|---|
| T22 | 稀有度與飾品特效 | ITM-05、06 | T18 | [#50](https://github.com/s9891326/swordspire/issues/50) ✅ |
| T23 | 配方製作與品質浮動 | CRF-01、02 | T18 | [#52](https://github.com/s9891326/swordspire/issues/52) ✅ |
| T24 | 武器強化 | CRF-03、04 | T23 | [#54](https://github.com/s9891326/swordspire/issues/54) ✅ |
| T25 | 耐久、修理、分解 | CRF-05、06 | T23 | [#56](https://github.com/s9891326/swordspire/issues/56) ✅ |
| T26 | 部位破壞、召喚小怪、最後一擊獎勵 | BOS-06～08 | T21 | [#58](https://github.com/s9891326/swordspire/issues/58) ✅ |

### M5 擴充與上線

| 代號 | 標題 | 需求 | 相依 | Issue |
|---|---|---|---|---|
| T27 | 狀態異常、連擊、隊友支援 | CBT-13、14、PTY-12 | T21 | [#60](https://github.com/s9891326/swordspire/issues/60) ✅ |
| T28 | 劍技欄、角色資訊頁、戰後統計、追加戰報風格 | CHR-05、06、PTY-11、CBT-21 | T21 | [#62](https://github.com/s9891326/swordspire/issues/62) ✅ |
| T29 | 手機版面 | UI-04 | T10 | [#64](https://github.com/s9891326/swordspire/issues/64) ✅ |
| T30 | 關卡間事件、任務與新手引導、安全區回復 | WLD-04～06 | T21 | [#66](https://github.com/s9891326/swordspire/issues/66) ✅ |
| T31 | 第 6～15 層與新武器 | WLD-07 | T26、T30 | [#68](https://github.com/s9891326/swordspire/issues/68) ✅ |
| T32 | 部署、監控、壓力測試、安全關閉 | NFR-06～08、10 | T21 | [#70](https://github.com/s9891326/swordspire/issues/70) ✅ |

### M6 介面修正

| 代號 | 標題 | 需求 | 相依 | Issue |
|---|---|---|---|---|
| T36 | 介面修正與操作回饋 | UI-07 | T32 | [#72](https://github.com/s9891326/swordspire/issues/72) ✅ |

### M7 玩法改版

| 代號 | 標題 | 需求 | 相依 | Issue |
|---|---|---|---|---|
| T40 | 命名鑄劍、移除耐久與修理 | CRF-08、09 | T36 | [#74](https://github.com/s9891326/swordspire/issues/74) ✅ |
| T41 | 整備點使用藥水與自動補給 | WLD-10 | T36 | [#76](https://github.com/s9891326/swordspire/issues/76) ✅ |
| T42 | 追加能力值：體力、精神、幸運 | CHR-07 | T36 | [#78](https://github.com/s9891326/swordspire/issues/78) ✅ |
| T43 | 多層塔結構：層與關、起始關、解鎖與進度轉換 | WLD-11 | T40 | [#80](https://github.com/s9891326/swordspire/issues/80) ✅ |
| T44 | 兩層百關內容與單人平衡 | WLD-11、14 | T42、T43 | [#82](https://github.com/s9891326/swordspire/issues/82) ✅ |
| T45 | 連續推進 10 關、進度與下一關資訊 | WLD-12、13 | T41、T44 | [#84](https://github.com/s9891326/swordspire/issues/84) ✅ |

### M8 介面重整

| 代號 | 標題 | 需求 | 相依 | Issue |
|---|---|---|---|---|
| T37 | 城鎮版面重整 | UI-08 | T40、T42、T45 | [#86](https://github.com/s9891326/swordspire/issues/86) ✅ |
| T38 | 戰鬥與整備點版面、戰報重點篩選 | UI-09 | T45 | [#88](https://github.com/s9891326/swordspire/issues/88) ✅ |
| T39 | 視覺風格與無障礙 | UI-10 | T37、T38 | [#90](https://github.com/s9891326/swordspire/issues/90) ✅ |

### M9 試玩回饋

| 代號 | 標題 | 需求 | 相依 | Issue |
|---|---|---|---|---|
| T46 | 戰報清除先前關卡、每級屬性點調為 3、裝備分區 | CHR-03、CHR-07、UI-09、WLD-14 | T39 | [#92](https://github.com/s9891326/swordspire/issues/92) ✅ |

### M10 社交

| 代號 | 標題 | 需求 | 相依 | Issue |
|---|---|---|---|---|
| T47 | 好友名單、線上狀態與好友組隊邀請 | PTY-16～18 | T39 | [#94](https://github.com/s9891326/swordspire/issues/94) ✅ |

### M11 介面改版

| 代號 | 標題 | 需求 | 相依 | Issue |
|---|---|---|---|---|
| T48 | 介面改版：緊湊版面與戰鬥上下排 | UI-11 | T47 | [#96](https://github.com/s9891326/swordspire/issues/96) ✅ |
| T49 | 修正配點時畫面閃爍 | UI-07 | T48 | [#98](https://github.com/s9891326/swordspire/issues/98) ✅ |

### M12 怪物改版

| 代號 | 標題 | 需求 | 相依 | Issue |
|---|---|---|---|---|
| T50 | 經典致敬怪物：改名與戰鬥文案 | MON-04 | T49 | [#100](https://github.com/s9891326/swordspire/issues/100) ✅ |
| T51 | 噬人花苞的果實與部位召喚 | MON-05 | T50 | [#102](https://github.com/s9891326/swordspire/issues/102) ✅ |
| T52 | 稀有怪琥珀角兔 | MON-06 | T50 | [#104](https://github.com/s9891326/swordspire/issues/104) ✅ |
| T53 | 限時活動魔王霜夜背誓者 | MON-07 | T50 | [#106](https://github.com/s9891326/swordspire/issues/106) ✅ |
| T54 | 修正閘道測試受稀有怪影響而偶發失敗 | NFR-04 | T52 | [#108](https://github.com/s9891326/swordspire/issues/108) ✅ |

### M13 試玩回饋二

| 代號 | 標題 | 需求 | 相依 | Issue |
|---|---|---|---|---|
| T55 | 能力值效果說明與任務分區 | CHR-08、UI-12 | T54 | [#110](https://github.com/s9891326/swordspire/issues/110) ✅ |
| T56 | 沒有隊伍時從好友清單直接邀請 | PTY-19 | T47 | [#111](https://github.com/s9891326/swordspire/issues/111) ✅ |
| T57 | 圖示背包與道具說明 | UI-13 | T48 | [#112](https://github.com/s9891326/swordspire/issues/112) ✅ |
| T58 | 音效與音量設定 | UI-14 | T48 | [#113](https://github.com/s9891326/swordspire/issues/113) ✅ |

### M14 試玩回饋三

| 代號 | 標題 | 需求 | 相依 | Issue |
|---|---|---|---|---|
| T59 | 劍技說明、戰報招式說明與防禦用詞 | CHR-09、UI-15、UI-16 | T55 | [#116](https://github.com/s9891326/swordspire/issues/116) ✅ |
| T60 | 武器耐久與碎裂、拳頭、整備點換武器 | CRF-10、CBT-23、WLD-15 | T45 | [#117](https://github.com/s9891326/swordspire/issues/117) ✅ |
| T61 | 追加劍技與範圍劍技 | CBT-24 | T59、T60 | [#118](https://github.com/s9891326/swordspire/issues/118) ✅ |
| T62 | 後端大檔拆分重構（room／gateway／party） | — | T61 | [#126](https://github.com/s9891326/swordspire/issues/126) ✅ |
| T63 | 前端大檔拆分重構（main.ts／style.css） | — | T62 | [#128](https://github.com/s9891326/swordspire/issues/128) ✅ |
| T64 | 內容載入、戰鬥引擎與前端協定分檔重構 | — | T63 | [#130](https://github.com/s9891326/swordspire/issues/130) ✅ |

### M15 介面優化

| 代號 | 標題 | 需求 | 相依 | Issue |
|---|---|---|---|---|
| T65 | 戰鬥視覺回饋：受擊閃爍、浮動傷害、破綻倒數、手機戰報高度 | UI-17 | T64 | [#132](https://github.com/s9891326/swordspire/issues/132) ✅ |
| T66 | 主要按鈕強調與建立角色武器卡片 | UI-18、UI-19 | T64 | [#134](https://github.com/s9891326/swordspire/issues/134) ✅ |
| T67 | 城鎮動線：引導摘要、出發分頁優先、出發頁精簡、配點按鈕 | UI-20 | T66 | [#136](https://github.com/s9891326/swordspire/issues/136) ✅ |
| T68 | 整備點裝備排序與版面 | UI-21 | T67 | [#138](https://github.com/s9891326/swordspire/issues/138) ✅ |

### M16 排行

| 代號 | 標題 | 需求 | 相依 | Issue |
|---|---|---|---|---|
| T69 | 爬塔排行榜與隊伍明細 | WLD-16 | T68 | [#140](https://github.com/s9891326/swordspire/issues/140) ✅ |

### M17 試玩回饋四

| 代號 | 標題 | 需求 | 相依 | Issue |
|---|---|---|---|---|
| T70 | 戰鬥卡死：關卡時限、戰鬥中撤退、全員離線結束 | WLD-17、WLD-12、PTY-05 | T69 | [#142](https://github.com/s9891326/swordspire/issues/142) ✅ |
| T71 | 隊伍成員資料即時更新（起始關、等級、武器） | PTY-03、WLD-11 | T69 | [#143](https://github.com/s9891326/swordspire/issues/143) ✅ |
| T72 | 伺服器中止爬塔的結算檢查 | NFR、CRF-10 | T70 | [#144](https://github.com/s9891326/swordspire/issues/144) ✅ |
| T73 | 組隊人數縮放平衡 | PTY-09、WLD-14 | T71 | [#145](https://github.com/s9891326/swordspire/issues/145) ✅ |
| T74 | 第 1 層前期難度曲線 | WLD-14 | T73 | [#146](https://github.com/s9891326/swordspire/issues/146) ✅ |
| T75 | 連續推進停在 BOSS 關前與武器耐久低時 | WLD-12、CRF-10 | T70 | [#147](https://github.com/s9891326/swordspire/issues/147) ✅ |
| T76 | 晶幣用途與收支平衡 | ITM-04、CRF | T74 | [#148](https://github.com/s9891326/swordspire/issues/148) ✅ |
| T77 | 徒手買武器自動裝備、樓層介紹文案修正 | CBT-23、WLD-11 | T69 | [#149](https://github.com/s9891326/swordspire/issues/149) ✅ |

### M18 成就

| 代號 | 標題 | 需求 | 相依 | Issue |
|---|---|---|---|---|
| T78 | 稱號與成就、樓層首殺紀錄榜 | WLD-08 | T69 | [#158](https://github.com/s9891326/swordspire/issues/158) ✅ |

### M19 署名

| 代號 | 標題 | 需求 | 相依 | Issue |
|---|---|---|---|---|
| T79 | 製作者署名 | CRF-07 | T40 | [#160](https://github.com/s9891326/swordspire/issues/160) ✅ |

### M20 熟練預兆

| 代號 | 標題 | 需求 | 相依 | Issue |
|---|---|---|---|---|
| T80 | 熟練預兆：假動作與變招 | BOS-09 | T26 | [#162](https://github.com/s9891326/swordspire/issues/162) ✅ |

### M21 靜態網頁版

T81 是技術驗證，WASM 或瀏覽器直連做不到時不開始 T82。

| 代號 | 標題 | 需求 | 相依 | Issue |
|---|---|---|---|---|
| T81 | 技術驗證：瀏覽器 WASM 戰鬥與跨網路直連 | WEB-01 | T80 | [#164](https://github.com/s9891326/swordspire/issues/164) ✅ |
| T82 | 閘道與 WebSocket 脫鉤、前端傳輸層抽換 | WEB-02 | T81 | [#166](https://github.com/s9891326/swordspire/issues/166) ✅ |
| T83 | WASM 進入點與 IndexedDB 存檔 | WEB-02、WEB-03 | T82 | [#168](https://github.com/s9891326/swordspire/issues/168) ✅ |
| T84 | 單人靜態版：免登入、個人紀錄、存檔匯出與匯入 | WEB-03、WEB-04 | T83 | [#170](https://github.com/s9891326/swordspire/issues/170) ✅ |
| T85 | 自動發布到 GitHub Pages | WEB-05 | T84 | [#172](https://github.com/s9891326/swordspire/issues/172) ✅ |

### M22 靜態版好友連線

| 代號 | 標題 | 需求 | 相依 | Issue |
|---|---|---|---|---|
| T86 | WebRTC 隊伍連線（城鎮）：邀請碼、手動連線碼、隊長主機與轉移 | WEB-06 | T84 | [#174](https://github.com/s9891326/swordspire/issues/174) ✅ |
| T87 | 連線爬塔：隊員角色讀寫、結算補送與斷線重連 | WEB-07 | T86 | [#176](https://github.com/s9891326/swordspire/issues/176) ✅ |
| T88 | 好友碼、好友狀態與組隊邀請 | WEB-08 | T87 | [#178](https://github.com/s9891326/swordspire/issues/178) ✅ |
| T89 | 發布改用本 repo 的 GitHub Pages | WEB-05 | T85 | [#180](https://github.com/s9891326/swordspire/issues/180) ✅ |

### M23 第 3 層

| 代號 | 標題 | 需求 | 相依 | Issue |
|---|---|---|---|---|
| T90 | 第 3 層「風鳴浮空島」 | WLD-04、05、08、11、14 | T89 | [#182](https://github.com/s9891326/swordspire/issues/182) ✅ |

## P2（暫不排程）

PTY-13、PTY-14、ITM-07
