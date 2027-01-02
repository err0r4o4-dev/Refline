-- name: AllocateTaskNumber :one
UPDATE workspaces SET next_task_number = next_task_number + 1
WHERE id = $1 AND archived_at IS NULL AND next_task_number <= 9007199254740991
RETURNING (next_task_number - 1)::bigint AS task_number;

-- name: LockTaskRepository :one
SELECT i.github_installation_id, (CASE WHEN r.state = 'active' AND i.state <> 'active' THEN 'unavailable' ELSE r.state END)::text AS state
FROM repositories r JOIN github_installations i ON i.workspace_id = r.workspace_id AND i.id = r.installation_id
WHERE r.workspace_id = $1 AND r.id = $2
FOR SHARE OF r, i;

-- name: InsertTask :one
INSERT INTO tasks (id, workspace_id, repository_id, task_number, title, description, status, priority, due_date, position, created_by, task_type)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12) RETURNING *;

-- name: FindMemberTask :one
SELECT t.* FROM tasks t JOIN workspace_members m ON m.workspace_id = t.workspace_id
JOIN workspaces w ON w.id = t.workspace_id
WHERE t.id = sqlc.arg(task_id) AND m.user_id = sqlc.arg(actor_id) AND m.removed_at IS NULL AND w.archived_at IS NULL AND t.deleted_at IS NULL;

-- name: GetWorkspaceTask :one
-- Also returns a deleted task, because its branches still refer to it.
SELECT * FROM tasks WHERE workspace_id = $1 AND id = $2;

-- name: UpdateTask :one
UPDATE tasks SET repository_id = sqlc.arg(repository_id), title = sqlc.arg(title), description = sqlc.arg(description),
status = sqlc.arg(status), priority = sqlc.arg(priority), task_type = sqlc.narg(task_type), due_date = sqlc.narg(due_date), position = sqlc.arg(position), version = version + 1, updated_at = now()
WHERE workspace_id = sqlc.arg(workspace_id) AND id = sqlc.arg(id) AND version = sqlc.arg(expected_version) AND archived_at IS NULL RETURNING *;

-- name: ArchiveTask :one
UPDATE tasks SET archived_at = now(), updated_at = now(), version = version + 1
WHERE workspace_id = $1 AND id = $2 AND version = $3 AND archived_at IS NULL RETURNING *;

-- name: RestoreTask :one
UPDATE tasks SET archived_at = NULL, position = sqlc.arg(position), updated_at = now(), version = version + 1
WHERE workspace_id = sqlc.arg(workspace_id) AND id = sqlc.arg(id) AND version = sqlc.arg(expected_version) AND archived_at IS NOT NULL AND deleted_at IS NULL RETURNING *;

-- name: DeleteTask :one
UPDATE tasks SET deleted_at = now(), updated_at = now(), version = version + 1
WHERE workspace_id = $1 AND id = $2 AND version = $3 AND archived_at IS NOT NULL AND deleted_at IS NULL RETURNING *;

-- name: ListColumnTasks :many
SELECT id, position FROM tasks WHERE workspace_id = $1 AND repository_id = $2 AND status = $3 AND archived_at IS NULL
ORDER BY position, id;

-- name: SetTaskPosition :exec
UPDATE tasks SET position = $3 WHERE workspace_id = $1 AND id = $2;

-- name: ListTaskAssignees :many
SELECT user_id FROM task_assignees WHERE workspace_id = $1 AND task_id = $2 ORDER BY user_id;

-- name: ListAssigneesOfTasks :many
SELECT task_id, user_id FROM task_assignees WHERE workspace_id = $1 AND task_id = ANY(sqlc.arg(task_ids)::uuid[]) ORDER BY user_id;

-- name: RemoveTaskAssigneesExcept :exec
DELETE FROM task_assignees WHERE workspace_id = $1 AND task_id = $2 AND user_id <> ALL(sqlc.arg(keep_ids)::uuid[]);

-- name: AddTaskAssignee :execrows
INSERT INTO task_assignees (workspace_id, task_id, user_id)
SELECT m.workspace_id, sqlc.arg(task_id), m.user_id FROM workspace_members m
WHERE m.workspace_id = sqlc.arg(workspace_id) AND m.user_id = sqlc.arg(user_id) AND m.removed_at IS NULL;

-- name: ListTasks :many
-- Newest first: UUID v7 identifiers follow creation time. A search also matches the names of created branches, deleted ones
-- included, but only in repositories that the actor can read.
SELECT t.* FROM tasks t WHERE t.workspace_id = sqlc.arg(workspace_id) AND t.archived_at IS NULL
AND t.repository_id = ANY(sqlc.arg(readable_repository_ids)::uuid[])
AND (sqlc.narg(after_id)::uuid IS NULL OR t.id < sqlc.narg(after_id)::uuid)
AND (sqlc.narg(repository_id)::uuid IS NULL OR t.repository_id = sqlc.narg(repository_id)::uuid)
AND (sqlc.narg(status)::text IS NULL OR t.status = sqlc.narg(status)::text)
AND (sqlc.narg(priority)::text IS NULL OR t.priority = sqlc.narg(priority)::text)
AND (sqlc.narg(search)::text IS NULL OR strpos(lower(t.title), lower(sqlc.narg(search)::text)) > 0 OR t.task_number = sqlc.narg(search_number)::bigint
    OR EXISTS (SELECT 1 FROM branches b WHERE b.workspace_id = t.workspace_id AND b.task_id = t.id AND b.status = 'created'
        AND b.repository_id = ANY(sqlc.arg(readable_repository_ids)::uuid[]) AND strpos(lower(b.branch_name), lower(sqlc.narg(search)::text)) > 0))
AND (sqlc.narg(assignee_id)::uuid IS NULL OR EXISTS (SELECT 1 FROM task_assignees a WHERE a.workspace_id = t.workspace_id AND a.task_id = t.id AND a.user_id = sqlc.narg(assignee_id)::uuid))
ORDER BY t.id DESC LIMIT sqlc.arg(page_limit);

-- name: ListArchivedTasks :many
-- Last archived first. The ID separates tasks with the same archive time.
SELECT t.* FROM tasks t WHERE t.workspace_id = sqlc.arg(workspace_id) AND t.archived_at IS NOT NULL AND t.deleted_at IS NULL
AND t.repository_id = ANY(sqlc.arg(readable_repository_ids)::uuid[])
AND (sqlc.narg(after_id)::uuid IS NULL OR (t.archived_at, t.id) < (sqlc.narg(after_archived)::timestamptz, sqlc.narg(after_id)::uuid))
AND (sqlc.narg(repository_id)::uuid IS NULL OR t.repository_id = sqlc.narg(repository_id)::uuid)
AND (sqlc.narg(status)::text IS NULL OR t.status = sqlc.narg(status)::text)
AND (sqlc.narg(priority)::text IS NULL OR t.priority = sqlc.narg(priority)::text)
AND (sqlc.narg(search)::text IS NULL OR strpos(lower(t.title), lower(sqlc.narg(search)::text)) > 0 OR t.task_number = sqlc.narg(search_number)::bigint
    OR EXISTS (SELECT 1 FROM branches b WHERE b.workspace_id = t.workspace_id AND b.task_id = t.id AND b.status = 'created'
        AND b.repository_id = ANY(sqlc.arg(readable_repository_ids)::uuid[]) AND strpos(lower(b.branch_name), lower(sqlc.narg(search)::text)) > 0))
AND (sqlc.narg(assignee_id)::uuid IS NULL OR EXISTS (SELECT 1 FROM task_assignees a WHERE a.workspace_id = t.workspace_id AND a.task_id = t.id AND a.user_id = sqlc.narg(assignee_id)::uuid))
ORDER BY t.archived_at DESC, t.id DESC LIMIT sqlc.arg(page_limit);

-- name: ListWorkspaceRepositoryIDs :many
SELECT id FROM repositories WHERE workspace_id = sqlc.arg(workspace_id)
AND (sqlc.narg(repository_id)::uuid IS NULL OR id = sqlc.narg(repository_id)::uuid)
ORDER BY id;

-- name: MoveTaskStatus :one
UPDATE tasks SET status = $3, position = $4, version = version + 1, updated_at = now()
WHERE workspace_id = $1 AND id = $2 AND archived_at IS NULL RETURNING *;
