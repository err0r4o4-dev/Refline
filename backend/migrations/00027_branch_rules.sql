-- +goose Up
CREATE TABLE repository_branch_settings (
    repository_id uuid PRIMARY KEY,
    workspace_id uuid NOT NULL,
    version bigint NOT NULL CHECK (version > 0),
    updated_at timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (workspace_id, repository_id) REFERENCES repositories(workspace_id, id)
);

-- A rule without a name covers all branches that have no rule of their own.
CREATE TABLE branch_rules (
    id uuid PRIMARY KEY CHECK (uuid_extract_version(id) IS NOT DISTINCT FROM 7),
    workspace_id uuid NOT NULL,
    repository_id uuid NOT NULL,
    branch_name text CHECK (char_length(branch_name) BETWEEN 1 AND 255),
    base_role text NOT NULL CHECK (base_role IN ('owner', 'admin', 'member', 'none')),
    merge_role text NOT NULL CHECK (merge_role IN ('owner', 'admin', 'member', 'none')),
    delete_role text NOT NULL CHECK (delete_role IN ('owner', 'admin', 'member', 'none')),
    UNIQUE NULLS NOT DISTINCT (repository_id, branch_name),
    UNIQUE (workspace_id, id),
    FOREIGN KEY (workspace_id, repository_id) REFERENCES repositories(workspace_id, id)
);

CREATE TABLE branch_rule_people (
    workspace_id uuid NOT NULL,
    rule_id uuid NOT NULL,
    action text NOT NULL CHECK (action IN ('base', 'merge', 'delete')),
    user_id uuid NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (rule_id, action, user_id),
    FOREIGN KEY (workspace_id, rule_id) REFERENCES branch_rules(workspace_id, id) ON DELETE CASCADE,
    FOREIGN KEY (workspace_id, user_id) REFERENCES workspace_members(workspace_id, user_id)
);
CREATE INDEX branch_rule_people_member_idx ON branch_rule_people(workspace_id, user_id);

-- Named rights end with the membership. The new version refuses a save that started from rules which still name the person,
-- because it would give the right back to someone who joined again.
-- +goose StatementBegin
CREATE FUNCTION end_named_branch_rights() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    WITH ended AS (
        DELETE FROM branch_rule_people p USING branch_rules r
        WHERE p.workspace_id = NEW.workspace_id AND p.user_id = NEW.user_id
          AND r.workspace_id = p.workspace_id AND r.id = p.rule_id
        RETURNING r.repository_id
    )
    UPDATE repository_branch_settings s SET version = s.version + 1, updated_at = now()
    WHERE s.workspace_id = NEW.workspace_id AND s.repository_id IN (SELECT repository_id FROM ended);
    RETURN NULL;
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER workspace_members_end_named_branch_rights
AFTER UPDATE OF removed_at ON workspace_members FOR EACH ROW
WHEN (OLD.removed_at IS NULL AND NEW.removed_at IS NOT NULL)
EXECUTE FUNCTION end_named_branch_rights();

-- +goose Down
DROP TRIGGER workspace_members_end_named_branch_rights ON workspace_members;
DROP FUNCTION end_named_branch_rights();
DROP TABLE branch_rule_people;
DROP TABLE branch_rules;
DROP TABLE repository_branch_settings;
