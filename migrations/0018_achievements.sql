-- 稱號與樓層首殺紀錄榜（WLD-08）。
-- title 是目前掛上的稱號所屬成就 ID，空字串代表不掛。
ALTER TABLE characters ADD COLUMN title text NOT NULL DEFAULT '';

-- 每個 BOSS 關（全塔序號）第一支通過的隊伍。
CREATE TABLE floor_first_clears (
    floor      integer     PRIMARY KEY CHECK (floor >= 1),
    cleared_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE floor_first_clear_members (
    floor        integer NOT NULL REFERENCES floor_first_clears (floor) ON DELETE CASCADE,
    seat         integer NOT NULL CHECK (seat >= 0),
    character_id bigint  NOT NULL REFERENCES characters (id) ON DELETE CASCADE,
    name         text    NOT NULL,
    weapon       text    NOT NULL,
    weapon_kind  text    NOT NULL,
    PRIMARY KEY (floor, seat)
);

-- 回填：既有爬塔紀錄中，每個 BOSS 關（每 10 關）最早結束的那一趟。
CREATE TEMPORARY TABLE first_runs ON COMMIT DROP AS
SELECT DISTINCT ON (f.floor) f.floor, r.id AS run_id, r.ended_at
FROM tower_runs r CROSS JOIN LATERAL generate_series(10, r.best_floor, 10) AS f (floor)
WHERE f.floor >= r.start_floor
ORDER BY f.floor, r.ended_at, r.id;

INSERT INTO floor_first_clears (floor, cleared_at) SELECT floor, ended_at FROM first_runs;

INSERT INTO floor_first_clear_members (floor, seat, character_id, name, weapon, weapon_kind)
SELECT f.floor, m.seat, m.character_id, m.name, m.weapon, m.weapon_kind
FROM first_runs f JOIN tower_run_members m ON m.run_id = f.run_id;
