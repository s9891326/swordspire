-- 多層塔（WLD-11）：unlocked_stages 第 i 項是第 i 層已解鎖的最高起始關（層內關數），0 代表尚未開放。
ALTER TABLE characters ADD COLUMN unlocked_stages integer[] NOT NULL DEFAULT '{1}';
-- 改版前每 5 層解鎖一次起始層（6、11、16），轉為第 1 層第 11、21、31 關。
UPDATE characters SET unlocked_stages = ARRAY[(unlocked_floor - 1) / 5 * 10 + 1];
ALTER TABLE characters DROP COLUMN unlocked_floor;
