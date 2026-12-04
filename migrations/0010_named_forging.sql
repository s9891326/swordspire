-- 命名鑄劍（CRF-08）：武器保存自訂名稱、由名字與日期決定的百分比，以及鑄造它的請求編號。
ALTER TABLE character_equipment
    ADD COLUMN custom_name   text    NOT NULL DEFAULT '',
    ADD COLUMN attack_pct    integer NOT NULL DEFAULT 0 CHECK (attack_pct >= 0),
    ADD COLUMN strength_pct  integer NOT NULL DEFAULT 0 CHECK (strength_pct >= 0),
    ADD COLUMN agility_pct   integer NOT NULL DEFAULT 0 CHECK (agility_pct >= 0),
    ADD COLUMN forge_request text    NOT NULL DEFAULT '';

-- 移除耐久（CRF-09）：強化方向「堅韌」改為每級防禦 +1，已強化出的等級換成防禦。
UPDATE character_equipment
SET defense = defense + (SELECT count(*) FROM unnest(string_to_array(enhance_path, ',')) AS step WHERE step = 'sturdy')
WHERE enhance_path <> '';

-- CASCADE 一併刪掉比較兩個耐久欄位的限制。
ALTER TABLE character_equipment
    DROP COLUMN durability CASCADE,
    DROP COLUMN max_durability CASCADE;

-- 伺服器的機密值（鑄造鹽值），第一次啟動時產生。
CREATE TABLE server_secrets (
    name  text PRIMARY KEY,
    value bytea NOT NULL
);
