-- 鎖定：鎖定的裝備與道具不能賣出、分解，也不會被製作與強化當成材料消耗。
ALTER TABLE character_equipment ADD COLUMN locked boolean NOT NULL DEFAULT false;
ALTER TABLE characters ADD COLUMN locked_items text[] NOT NULL DEFAULT '{}';
