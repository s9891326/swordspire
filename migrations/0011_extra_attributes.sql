-- 追加能力值（CHR-07）：體力、精神、幸運。
ALTER TABLE characters
    ADD COLUMN vitality_points integer NOT NULL DEFAULT 0 CHECK (vitality_points >= 0),
    ADD COLUMN spirit_points   integer NOT NULL DEFAULT 0 CHECK (spirit_points >= 0),
    ADD COLUMN luck_points     integer NOT NULL DEFAULT 0 CHECK (luck_points >= 0);

-- 每升一級的屬性點由 3 改為 4，依已升的級數補發差額。
UPDATE characters SET unspent_points = unspent_points + (level - 1);
