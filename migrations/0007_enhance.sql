-- 武器強化：依序記錄每一級選的強化方向（逗號分隔），失敗時從尾端還原該級加成；enhance 等於方向的數量。
ALTER TABLE character_equipment ADD COLUMN enhance_path text NOT NULL DEFAULT '';
