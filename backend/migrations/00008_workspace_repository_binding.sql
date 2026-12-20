-- +goose Up
CREATE TABLE workspace_repository_bindings (
    workspace_id uuid PRIMARY KEY REFERENCES workspaces(id),
    github_repo_id bigint NOT NULL CHECK (github_repo_id > 0),
    CONSTRAINT workspace_repository_binding_repo_fkey
        FOREIGN KEY (workspace_id, github_repo_id) REFERENCES repositories(workspace_id, github_repo_id)
        DEFERRABLE INITIALLY DEFERRED
);

-- Preserve existing rows. The earliest association reserves each workspace.
INSERT INTO workspace_repository_bindings (workspace_id, github_repo_id)
SELECT DISTINCT ON (workspace_id) workspace_id, github_repo_id
FROM repositories ORDER BY workspace_id, created_at, id;

-- +goose StatementBegin
CREATE FUNCTION enforce_workspace_repository_binding() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP = 'UPDATE' THEN
        IF NEW.workspace_id IS DISTINCT FROM OLD.workspace_id OR NEW.github_repo_id IS DISTINCT FROM OLD.github_repo_id THEN
            RAISE EXCEPTION 'Repository identity is immutable within a workspace'
                USING ERRCODE = '23514', CONSTRAINT = 'workspace_repository_binding';
        END IF;
        RETURN NEW;
    END IF;

    -- Existing associations, including legacy additional repositories, can be reconnected.
    IF EXISTS (SELECT 1 FROM repositories r WHERE r.workspace_id = NEW.workspace_id AND r.github_repo_id = NEW.github_repo_id) THEN
        RETURN NEW;
    END IF;

    INSERT INTO workspace_repository_bindings AS binding (workspace_id, github_repo_id)
    VALUES (NEW.workspace_id, NEW.github_repo_id)
    ON CONFLICT (workspace_id) DO UPDATE SET github_repo_id = EXCLUDED.github_repo_id
    WHERE binding.github_repo_id = EXCLUDED.github_repo_id;
    IF NOT FOUND THEN
        RAISE EXCEPTION 'Workspace already has a repository binding'
            USING ERRCODE = '23514', CONSTRAINT = 'workspace_repository_binding';
    END IF;
    RETURN NEW;
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER workspace_repository_binding_insert
BEFORE INSERT ON repositories FOR EACH ROW EXECUTE FUNCTION enforce_workspace_repository_binding();
CREATE TRIGGER workspace_repository_binding_identity
BEFORE UPDATE OF workspace_id, github_repo_id ON repositories FOR EACH ROW EXECUTE FUNCTION enforce_workspace_repository_binding();

-- +goose Down
DROP TRIGGER workspace_repository_binding_identity ON repositories;
DROP TRIGGER workspace_repository_binding_insert ON repositories;
DROP FUNCTION enforce_workspace_repository_binding();
DROP TABLE workspace_repository_bindings;
