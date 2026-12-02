-- 商店買賣的請求編號：同一個角色的同一個編號只執行一次，重送不重複扣款。
CREATE TABLE shop_receipts (
    character_id bigint      NOT NULL REFERENCES characters (id) ON DELETE CASCADE,
    request_id   text        NOT NULL,
    created_at   timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (character_id, request_id)
);

CREATE INDEX shop_receipts_created_idx ON shop_receipts (created_at);
