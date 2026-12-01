-- 裝備實例。slot 為 NULL 代表放在背包；屬性、強化與耐久每件各自保存。
CREATE TABLE character_equipment (
    id             bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    character_id   bigint  NOT NULL REFERENCES characters (id) ON DELETE CASCADE,
    item_id        text    NOT NULL,
    slot           text    CHECK (slot IN ('main_hand', 'off_hand', 'body', 'accessory_1', 'accessory_2')),
    attack         integer NOT NULL CHECK (attack >= 0),
    defense        integer NOT NULL CHECK (defense >= 0),
    strength       integer NOT NULL CHECK (strength >= 0),
    agility        integer NOT NULL CHECK (agility >= 0),
    enhance        integer NOT NULL DEFAULT 0 CHECK (enhance BETWEEN 0 AND 10),
    durability     integer NOT NULL CHECK (durability >= 0),
    max_durability integer NOT NULL CHECK (max_durability >= 1),
    CHECK (durability <= max_durability)
);

CREATE INDEX character_equipment_character_idx ON character_equipment (character_id);
-- 一個裝備欄只能放一件。
CREATE UNIQUE INDEX character_equipment_slot_key ON character_equipment (character_id, slot)
    WHERE slot IS NOT NULL;

-- 既有角色補發起始裝備與消耗品；數值是本次建立時 content/ 的起始值。
INSERT INTO character_equipment
    (character_id, item_id, slot, attack, defense, strength, agility, durability, max_durability)
SELECT c.id, s.item_id, s.slot, s.attack, s.defense, 0, 0, s.durability, s.durability
FROM characters c
JOIN (VALUES
    ('sword_shield', 'iron_sword',     'main_hand', 8, 0, 100),
    ('sword_shield', 'wooden_shield',  'off_hand',  0, 2, 100),
    ('sword_shield', 'padded_armor',   'body',      0, 2, 100),
    ('rapier',       'iron_rapier',    'main_hand', 8, 0, 80),
    ('rapier',       'leather_armor',  'body',      0, 4, 100),
    ('great_axe',    'iron_great_axe', 'main_hand', 8, 0, 120),
    ('great_axe',    'leather_armor',  'body',      0, 4, 100)
) AS s (weapon_id, item_id, slot, attack, defense, durability) ON s.weapon_id = c.weapon_id;

INSERT INTO character_items (character_id, item_id, quantity)
SELECT c.id, s.item_id, s.quantity
FROM characters c
CROSS JOIN (VALUES ('healing_potion', 3), ('revive_crystal', 1)) AS s (item_id, quantity)
ON CONFLICT (character_id, item_id) DO NOTHING;
