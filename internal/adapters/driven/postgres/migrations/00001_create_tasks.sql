-- +goose Up
-- id is text, not uuid: the domain treats IDs as opaque strings. COLLATE "C"
-- makes ordering byte-wise, so time-ordered UUIDv7 strings sort by creation.
CREATE TABLE tasks (
    id         text COLLATE "C" PRIMARY KEY,
    title      text        NOT NULL CHECK (btrim(title) <> ''),
    status     text        NOT NULL CHECK (status IN ('open', 'completed', 'archived')),
    version    bigint      NOT NULL CHECK (version > 0),
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL
);

-- Serves ListTasks: filter by status, page by id.
CREATE INDEX tasks_status_id_idx ON tasks (status, id);

-- +goose Down
DROP TABLE tasks;
