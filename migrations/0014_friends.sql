-- 好友與好友邀請。accepted 為 false 代表 requester 送給 addressee、尚未回覆的邀請。
CREATE TABLE friendships (
    requester_id bigint      NOT NULL REFERENCES characters (id) ON DELETE CASCADE,
    addressee_id bigint      NOT NULL REFERENCES characters (id) ON DELETE CASCADE,
    accepted     boolean     NOT NULL DEFAULT false,
    created_at   timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (requester_id, addressee_id),
    CHECK (requester_id <> addressee_id)
);

-- 每對角色最多一列，不論由誰送出。
CREATE UNIQUE INDEX friendships_pair_key
    ON friendships (LEAST(requester_id, addressee_id), GREATEST(requester_id, addressee_id));

CREATE INDEX friendships_addressee_idx ON friendships (addressee_id);
