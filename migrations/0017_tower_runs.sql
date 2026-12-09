-- 爬塔排行榜（WLD-16）：每一趟通過至少一關的爬塔紀錄。關都是全塔序號。
CREATE TABLE tower_runs (
    id          bigint      GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    start_floor integer     NOT NULL CHECK (start_floor >= 1),
    best_floor  integer     NOT NULL CHECK (best_floor >= 1), -- 這一趟通過的最高關
    end_floor   integer     NOT NULL CHECK (end_floor >= 1),  -- 全滅時是倒下的關，回城時同 best_floor
    wiped       boolean     NOT NULL,
    ended_at    timestamptz NOT NULL DEFAULT now()
);

-- 隊員與結束當下的主手武器；名稱是當時的紀錄。
CREATE TABLE tower_run_members (
    run_id       bigint  NOT NULL REFERENCES tower_runs (id) ON DELETE CASCADE,
    seat         integer NOT NULL CHECK (seat >= 0),
    character_id bigint  NOT NULL REFERENCES characters (id) ON DELETE CASCADE,
    name         text    NOT NULL,
    weapon       text    NOT NULL,
    weapon_kind  text    NOT NULL,
    PRIMARY KEY (run_id, seat)
);

CREATE INDEX tower_run_members_character_idx ON tower_run_members (character_id);
CREATE INDEX tower_runs_rank_idx ON tower_runs (best_floor DESC, ended_at);
