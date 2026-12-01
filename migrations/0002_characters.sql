-- 角色、武器熟練度與持有素材。能力值由等級、屬性點與 content/ 的數值算出，不另外存。
CREATE TABLE characters (
    id              bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    account_id      bigint      NOT NULL CONSTRAINT characters_account_id_key UNIQUE
                                REFERENCES accounts (id) ON DELETE CASCADE,
    name            text        NOT NULL,
    weapon_id       text        NOT NULL,
    level           integer     NOT NULL DEFAULT 1 CHECK (level >= 1),
    exp             bigint      NOT NULL DEFAULT 0 CHECK (exp >= 0), -- 目前等級累積的經驗
    unspent_points  integer     NOT NULL DEFAULT 0 CHECK (unspent_points >= 0),
    strength_points integer     NOT NULL DEFAULT 0 CHECK (strength_points >= 0),
    agility_points  integer     NOT NULL DEFAULT 0 CHECK (agility_points >= 0),
    coins           bigint      NOT NULL DEFAULT 0 CHECK (coins >= 0),
    created_at      timestamptz NOT NULL DEFAULT now()
);

-- 名稱不分大小寫不可重複。
CREATE UNIQUE INDEX characters_name_key ON characters (lower(name));

CREATE TABLE character_proficiency (
    character_id bigint  NOT NULL REFERENCES characters (id) ON DELETE CASCADE,
    weapon_id    text    NOT NULL,
    points       integer NOT NULL CHECK (points >= 0),
    PRIMARY KEY (character_id, weapon_id)
);

CREATE TABLE character_items (
    character_id bigint  NOT NULL REFERENCES characters (id) ON DELETE CASCADE,
    item_id      text    NOT NULL,
    quantity     integer NOT NULL CHECK (quantity > 0),
    PRIMARY KEY (character_id, item_id)
);
