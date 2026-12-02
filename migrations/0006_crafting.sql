-- 鍛造熟練度：每製作一件裝備累積，提高之後製作的品質下限。
ALTER TABLE characters ADD COLUMN forging integer NOT NULL DEFAULT 0 CHECK (forging >= 0);

-- 裝備品質（百分比）：成品屬性 = 基礎數值 × 品質 ÷ 100；商店買的、起始與既有裝備都是 100。
ALTER TABLE character_equipment ADD COLUMN quality integer NOT NULL DEFAULT 100 CHECK (quality >= 1);
