-- 劍技欄：每把武器各自保存配置的劍技；沒有資料列代表使用預設（已解鎖的前幾招）。
CREATE TABLE character_loadouts (
    character_id bigint NOT NULL REFERENCES characters (id) ON DELETE CASCADE,
    weapon_id    text   NOT NULL,
    skill_ids    text[] NOT NULL,
    PRIMARY KEY (character_id, weapon_id)
);

-- 戰鬥紀錄統計。
ALTER TABLE characters
    ADD COLUMN record_clears   integer NOT NULL DEFAULT 0,
    ADD COLUMN record_wipes    integer NOT NULL DEFAULT 0,
    ADD COLUMN record_floor    integer NOT NULL DEFAULT 0,
    ADD COLUMN record_damage   bigint  NOT NULL DEFAULT 0,
    ADD COLUMN record_taken    bigint  NOT NULL DEFAULT 0,
    ADD COLUMN record_parries  integer NOT NULL DEFAULT 0,
    ADD COLUMN record_switches integer NOT NULL DEFAULT 0;
