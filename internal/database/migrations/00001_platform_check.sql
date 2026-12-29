-- This table only proves that migrations work. A later migration can remove it.

-- +goose Up
CREATE TABLE platform_check (
    id         smallint    PRIMARY KEY,
    created_at timestamptz NOT NULL DEFAULT now()
);
INSERT INTO platform_check (id) VALUES (1);

-- +goose Down
DROP TABLE platform_check;
