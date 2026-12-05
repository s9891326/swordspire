-- 每升一級的屬性點由 4 改為 3（CHR-07），依已升的級數收回差額。
-- 尚未分配的點數夠扣就只扣它；不夠時五項配點歸零，依新規則全部退回重新分配。
UPDATE characters SET
    strength_points = CASE WHEN unspent_points >= level - 1 THEN strength_points ELSE 0 END,
    agility_points  = CASE WHEN unspent_points >= level - 1 THEN agility_points ELSE 0 END,
    vitality_points = CASE WHEN unspent_points >= level - 1 THEN vitality_points ELSE 0 END,
    spirit_points   = CASE WHEN unspent_points >= level - 1 THEN spirit_points ELSE 0 END,
    luck_points     = CASE WHEN unspent_points >= level - 1 THEN luck_points ELSE 0 END,
    unspent_points  = CASE WHEN unspent_points >= level - 1 THEN unspent_points - (level - 1) ELSE 3 * (level - 1) END;
