-- 武器耐久與碎裂（CRF-10）：只有主手武器有耐久，其他裝備兩欄都是 0。
ALTER TABLE character_equipment
    ADD COLUMN durability     integer NOT NULL DEFAULT 0 CHECK (durability >= 0),
    ADD COLUMN max_durability integer NOT NULL DEFAULT 0 CHECK (max_durability >= 0),
    ADD CONSTRAINT character_equipment_durability_within_max CHECK (durability <= max_durability);

-- 現有武器耐久全滿；堅韌強化出的防禦加成（CRF-09）換回耐久，每級增加道具基礎上限的 10%（至少 1）。
UPDATE character_equipment AS e
SET max_durability = x.total,
    durability     = x.total,
    defense        = GREATEST(0, e.defense - x.levels)
FROM (
    SELECT q.id, q.levels,
           d.base + q.levels * GREATEST(1, round(d.base * 0.1)::integer) AS total
    FROM (
        SELECT id, item_id,
               (SELECT count(*) FROM unnest(string_to_array(enhance_path, ',')) AS step WHERE step = 'sturdy')::integer AS levels
        FROM character_equipment
    ) AS q
    JOIN (VALUES
        ('iron_sword', 1000), ('iron_rapier', 1800), ('iron_great_axe', 600), ('iron_dagger', 2500), ('iron_spear', 900),
        ('scale_sword', 1500), ('scale_rapier', 2700), ('scale_great_axe', 900), ('scale_dagger', 3750), ('scale_spear', 1350),
        ('obsidian_sword', 2000), ('obsidian_rapier', 3600), ('obsidian_great_axe', 1200), ('obsidian_dagger', 5000), ('obsidian_spear', 1800)
    ) AS d (item_id, base) ON d.item_id = q.item_id
) AS x
WHERE e.id = x.id;
