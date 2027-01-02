-- name: BranchRight :one
-- The rule of the branch comes first, then the one for other branches. Without both, every Member has the right.
-- A named right from before the current membership does not count.
SELECT m.role, COALESCE(rule.minimum, 'member')::text AS minimum,
    EXISTS (SELECT 1 FROM branch_rule_people p WHERE p.rule_id = rule.id AND p.action = sqlc.arg(action)::text
        AND p.user_id = m.user_id AND p.created_at >= m.joined_at)::boolean AS named
FROM workspace_members m
LEFT JOIN LATERAL (
    SELECT r.id, CASE sqlc.arg(action)::text WHEN 'base' THEN r.base_role WHEN 'merge' THEN r.merge_role WHEN 'delete' THEN r.delete_role ELSE 'none' END AS minimum
    FROM branch_rules r
    WHERE r.workspace_id = m.workspace_id AND r.repository_id = sqlc.arg(repository_id)
      AND (r.branch_name = sqlc.arg(branch_name)::text OR r.branch_name IS NULL)
    ORDER BY r.branch_name IS NULL LIMIT 1
) rule ON true
WHERE m.workspace_id = sqlc.arg(workspace_id) AND m.user_id = sqlc.arg(actor_id) AND m.removed_at IS NULL;

-- name: GetBranchRulesVersion :one
SELECT version FROM repository_branch_settings WHERE workspace_id = sqlc.arg(workspace_id) AND repository_id = sqlc.arg(repository_id);

-- name: SaveBranchRulesVersion :exec
INSERT INTO repository_branch_settings (repository_id, workspace_id, version)
VALUES (sqlc.arg(repository_id), sqlc.arg(workspace_id), sqlc.arg(version))
ON CONFLICT (repository_id) DO UPDATE SET version = EXCLUDED.version, updated_at = now();

-- name: ListBranchRules :many
SELECT id, branch_name, base_role, merge_role, delete_role FROM branch_rules
WHERE workspace_id = sqlc.arg(workspace_id) AND repository_id = sqlc.arg(repository_id);

-- name: ListBranchRulePeople :many
-- Only rights that count: the person is a member, and was one when the right was given.
SELECT p.rule_id, p.action, u.id AS user_id, u.username, u.avatar_url, m.role
FROM branch_rule_people p
JOIN branch_rules r ON r.workspace_id = p.workspace_id AND r.id = p.rule_id
JOIN workspace_members m ON m.workspace_id = p.workspace_id AND m.user_id = p.user_id
JOIN users u ON u.id = m.user_id
WHERE r.workspace_id = sqlc.arg(workspace_id) AND r.repository_id = sqlc.arg(repository_id)
  AND m.removed_at IS NULL AND p.created_at >= m.joined_at
ORDER BY lower(u.username), u.id;

-- name: DeleteBranchRules :exec
DELETE FROM branch_rules WHERE workspace_id = sqlc.arg(workspace_id) AND repository_id = sqlc.arg(repository_id);

-- name: InsertBranchRule :exec
INSERT INTO branch_rules (id, workspace_id, repository_id, branch_name, base_role, merge_role, delete_role)
VALUES (sqlc.arg(id), sqlc.arg(workspace_id), sqlc.arg(repository_id), sqlc.narg(branch_name), sqlc.arg(base_role), sqlc.arg(merge_role), sqlc.arg(delete_role));

-- name: InsertBranchRulePeople :execrows
-- Skips people who are not members, so the caller compares the count. A member who joined while this transaction
-- waited for the lock has a later joined_at than its now().
INSERT INTO branch_rule_people (workspace_id, rule_id, action, user_id, created_at)
SELECT m.workspace_id, item.rule_id, item.action, m.user_id, GREATEST(now(), m.joined_at)
FROM (SELECT unnest(sqlc.arg(rule_ids)::uuid[]) AS rule_id, unnest(sqlc.arg(actions)::text[]) AS action, unnest(sqlc.arg(user_ids)::uuid[]) AS user_id) item
JOIN workspace_members m ON m.workspace_id = sqlc.arg(workspace_id) AND m.user_id = item.user_id AND m.removed_at IS NULL;
