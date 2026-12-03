-- 任務進度用的累計次數（擊倒、製作）。
CREATE TABLE character_counters (
    character_id bigint  NOT NULL REFERENCES characters (id) ON DELETE CASCADE,
    key          text    NOT NULL,
    count        integer NOT NULL CHECK (count >= 0),
    PRIMARY KEY (character_id, key)
);

-- 已領過獎的任務；每個角色每個任務只有一次。
CREATE TABLE character_quests (
    character_id bigint NOT NULL REFERENCES characters (id) ON DELETE CASCADE,
    quest_id     text   NOT NULL,
    PRIMARY KEY (character_id, quest_id)
);
