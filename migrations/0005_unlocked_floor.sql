-- 已解鎖的最高起始層：1 起算，擊敗樓層 BOSS（第 5、10 層……）後改為 BOSS 層的下一層。
-- 起始層清單由遊戲內容的 boss_every 推算，不另存。
ALTER TABLE characters ADD COLUMN unlocked_floor integer NOT NULL DEFAULT 1 CHECK (unlocked_floor >= 1);
