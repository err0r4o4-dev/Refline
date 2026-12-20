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
INSERT INTO tasks (id, workspace_id, repository_id, task_number, title, description, status, priority, due_date, position, created_by)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11) RETURNING *;

-- name: FindMemberTask :one
SELECT t.* FROM tasks t JOIN workspace_members m ON m.workspace_id = t.workspace_id
JOIN workspaces w ON w.id = t.workspace_id
WHERE t.id = sqlc.arg(task_id) AND m.user_id = sqlc.arg(actor_id) AND m.removed_at IS NULL AND w.archived_at IS NULL;

-- name: GetWorkspaceTask :one
SELECT * FROM tasks WHERE workspace_id = $1 AND id = $2;

-- name: UpdateTask :one
UPDATE tasks SET repository_id = sqlc.arg(repository_id), title = sqlc.arg(title), description = sqlc.arg(description),
status = sqlc.arg(status), priority = sqlc.arg(priority), due_date = sqlc.narg(due_date), position = sqlc.arg(position), version = version + 1, updated_at = now()
WHERE workspace_id = sqlc.arg(workspace_id) AND id = sqlc.arg(id) AND version = sqlc.arg(expected_version) AND archived_at IS NULL RETURNING *;

-- name: ArchiveTask :one
UPDATE tasks SET archived_at = now(), updated_at = now(), version = version + 1
WHERE workspace_id = $1 AND id = $2 AND version = $3 AND archived_at IS NULL RETURNING *;

-- name: ListColumnTasks :many
SELECT id, position FROM tasks WHERE workspace_id = $1 AND repository_id = $2 AND status = $3 AND archived_at IS NULL
ORDER BY position, id;

-- name: SetTaskPosition :exec
UPDATE tasks SET position = $3 WHERE workspace_id = $1 AND id = $2;

-- name: ListTaskAssignees :many
SELECT user_id FROM task_assignees WHERE workspace_id = $1 AND task_id = $2 ORDER BY user_id;

-- name: ListTaskLabels :many
SELECT label_id FROM task_labels WHERE workspace_id = $1 AND task_id = $2 ORDER BY label_id;

-- name: RemoveTaskAssigneesExcept :exec
DELETE FROM task_assignees WHERE workspace_id = $1 AND task_id = $2 AND user_id <> ALL(sqlc.arg(keep_ids)::uuid[]);

-- name: ClearTaskLabels :exec
DELETE FROM task_labels WHERE workspace_id = $1 AND task_id = $2;

-- name: AddTaskAssignee :execrows
INSERT INTO task_assignees (workspace_id, task_id, user_id)
SELECT m.workspace_id, sqlc.arg(task_id), m.user_id FROM workspace_members m
WHERE m.workspace_id = sqlc.arg(workspace_id) AND m.user_id = sqlc.arg(user_id) AND m.removed_at IS NULL;

-- name: AddTaskLabel :execrows
INSERT INTO task_labels (workspace_id, task_id, label_id)
SELECT l.workspace_id, sqlc.arg(task_id), l.id FROM labels l WHERE l.workspace_id = sqlc.arg(workspace_id) AND l.id = sqlc.arg(label_id);

-- name: ListTasks :many
SELECT t.* FROM tasks t WHERE t.workspace_id = sqlc.arg(workspace_id) AND t.archived_at IS NULL
AND t.repository_id = ANY(sqlc.arg(readable_repository_ids)::uuid[])
AND (sqlc.narg(after_id)::uuid IS NULL OR t.id > sqlc.narg(after_id)::uuid)
AND (sqlc.narg(repository_id)::uuid IS NULL OR t.repository_id = sqlc.narg(repository_id)::uuid)
AND (sqlc.narg(status)::text IS NULL OR t.status = sqlc.narg(status)::text)
AND (sqlc.narg(priority)::text IS NULL OR t.priority = sqlc.narg(priority)::text)
AND (sqlc.narg(search)::text IS NULL OR strpos(lower(t.title), lower(sqlc.narg(search)::text)) > 0)
AND (sqlc.narg(assignee_id)::uuid IS NULL OR EXISTS (SELECT 1 FROM task_assignees a WHERE a.workspace_id = t.workspace_id AND a.task_id = t.id AND a.user_id = sqlc.narg(assignee_id)::uuid))
AND (sqlc.narg(label_id)::uuid IS NULL OR EXISTS (SELECT 1 FROM task_labels l WHERE l.workspace_id = t.workspace_id AND l.task_id = t.id AND l.label_id = sqlc.narg(label_id)::uuid))
ORDER BY t.id LIMIT sqlc.arg(page_limit);

-- name: ListTaskRepositories :many
SELECT DISTINCT t.repository_id FROM tasks t WHERE t.workspace_id = sqlc.arg(workspace_id) AND t.archived_at IS NULL
AND (sqlc.narg(after_id)::uuid IS NULL OR t.id > sqlc.narg(after_id)::uuid)
AND (sqlc.narg(repository_id)::uuid IS NULL OR t.repository_id = sqlc.narg(repository_id)::uuid)
AND (sqlc.narg(status)::text IS NULL OR t.status = sqlc.narg(status)::text)
AND (sqlc.narg(priority)::text IS NULL OR t.priority = sqlc.narg(priority)::text)
AND (sqlc.narg(search)::text IS NULL OR strpos(lower(t.title), lower(sqlc.narg(search)::text)) > 0)
AND (sqlc.narg(assignee_id)::uuid IS NULL OR EXISTS (SELECT 1 FROM task_assignees a WHERE a.workspace_id = t.workspace_id AND a.task_id = t.id AND a.user_id = sqlc.narg(assignee_id)::uuid))
AND (sqlc.narg(label_id)::uuid IS NULL OR EXISTS (SELECT 1 FROM task_labels l WHERE l.workspace_id = t.workspace_id AND l.task_id = t.id AND l.label_id = sqlc.narg(label_id)::uuid))
ORDER BY t.repository_id;

-- name: ListLabels :many
SELECT * FROM labels WHERE workspace_id = $1 AND (sqlc.narg(after_id)::uuid IS NULL OR id > sqlc.narg(after_id)::uuid)
ORDER BY id LIMIT sqlc.arg(page_limit);

-- name: InsertLabel :one
INSERT INTO labels (id, workspace_id, name, color) VALUES ($1,$2,$3,$4) RETURNING *;

-- name: UpdateLabel :one
UPDATE labels SET name = COALESCE(sqlc.narg(name), name), color = COALESCE(sqlc.narg(color), color)
WHERE workspace_id = $1 AND id = $2 RETURNING *;

-- name: DeleteLabel :execrows
DELETE FROM labels WHERE workspace_id = $1 AND id = $2;

-- name: ListLabelTaskRepositories :many
SELECT DISTINCT t.repository_id FROM tasks t JOIN task_labels l ON l.workspace_id = t.workspace_id AND l.task_id = t.id
WHERE t.workspace_id = $1 AND l.label_id = $2
ORDER BY t.repository_id;

-- name: BumpTasksForDeletedLabel :exec
UPDATE tasks t SET version = version + 1, updated_at = now()
WHERE t.workspace_id = $1 AND EXISTS (SELECT 1 FROM task_labels l WHERE l.workspace_id = t.workspace_id AND l.task_id = t.id AND l.label_id = $2);
