-- name: GetTask :one
SELECT id, title, status, version, created_at, updated_at
FROM tasks
WHERE id = @id;

-- name: CreateTask :execrows
INSERT INTO tasks (id, title, status, version, created_at, updated_at)
VALUES (@id, @title, @status, @version, @created_at, @updated_at)
ON CONFLICT (id) DO NOTHING;

-- name: UpdateTask :execrows
-- Compare-and-swap on version: zero rows means missing or stale.
UPDATE tasks
SET title = @title, status = @status, version = @version, updated_at = @updated_at
WHERE id = @id AND version = @expected_version;

-- name: TaskExists :one
SELECT EXISTS (SELECT 1 FROM tasks WHERE id = @id);

-- name: ListTasks :many
SELECT id, title, status, version, created_at, updated_at
FROM tasks
WHERE status = ANY (@statuses::text[]) AND id > @after
ORDER BY id
LIMIT @max_rows::bigint;
