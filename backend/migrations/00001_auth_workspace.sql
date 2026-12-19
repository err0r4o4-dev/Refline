-- +goose Up
CREATE TABLE users (
    id uuid PRIMARY KEY CHECK (uuid_extract_version(id) IS NOT DISTINCT FROM 7),
    github_id bigint NOT NULL UNIQUE CHECK (github_id > 0),
    username text NOT NULL CHECK (char_length(username) BETWEEN 1 AND 100),
    avatar_url text,
    theme text NOT NULL DEFAULT 'system' CHECK (theme IN ('light', 'dark', 'system')),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE sessions (
    id uuid PRIMARY KEY CHECK (uuid_extract_version(id) IS NOT DISTINCT FROM 7),
    user_id uuid NOT NULL REFERENCES users(id),
    token_hash bytea NOT NULL UNIQUE CHECK (octet_length(token_hash) = 32),
    expires_at timestamptz NOT NULL,
    last_seen_at timestamptz NOT NULL,
    revoked_at timestamptz,
    created_at timestamptz NOT NULL,
    CHECK (expires_at = created_at + INTERVAL '168 hours'),
    CHECK (last_seen_at >= created_at AND last_seen_at < expires_at)
);
CREATE INDEX sessions_expires_at_idx ON sessions(expires_at);

CREATE TABLE oauth_states (
    state_hash bytea PRIMARY KEY CHECK (octet_length(state_hash) = 32),
    browser_hash bytea NOT NULL CHECK (octet_length(browser_hash) = 32),
    return_path text NOT NULL CHECK (return_path = '/workspaces'),
    expires_at timestamptz NOT NULL
);
CREATE INDEX oauth_states_expires_at_idx ON oauth_states(expires_at);

CREATE TABLE workspaces (
    id uuid PRIMARY KEY CHECK (uuid_extract_version(id) IS NOT DISTINCT FROM 7),
    name text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 80),
    slug text NOT NULL UNIQUE CHECK (char_length(slug) <= 80 AND slug ~ '^[a-z0-9]+(-[a-z0-9]+)*$'),
    task_prefix text NOT NULL DEFAULT 'REF' CHECK (task_prefix ~ '^[A-Z][A-Z0-9]{1,9}$'),
    next_task_number bigint NOT NULL DEFAULT 1 CHECK (next_task_number > 0),
    branch_template text NOT NULL DEFAULT '{type}/{task_number}-{slug}' CHECK (char_length(branch_template) BETWEEN 1 AND 128),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    archived_at timestamptz
);

CREATE TABLE workspace_members (
    workspace_id uuid NOT NULL REFERENCES workspaces(id),
    user_id uuid NOT NULL REFERENCES users(id),
    role text NOT NULL CHECK (role IN ('owner', 'admin', 'member', 'viewer')),
    joined_at timestamptz NOT NULL DEFAULT now(),
    removed_at timestamptz,
    PRIMARY KEY (workspace_id, user_id),
    CHECK (role <> 'owner' OR removed_at IS NULL)
);
CREATE UNIQUE INDEX workspace_one_active_owner ON workspace_members(workspace_id) WHERE role = 'owner' AND removed_at IS NULL;
CREATE INDEX workspace_members_user_idx ON workspace_members(user_id, removed_at);
CREATE INDEX workspace_members_role_idx ON workspace_members(workspace_id, role, removed_at);

-- +goose StatementBegin
CREATE FUNCTION require_workspace_owner() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    target uuid;
    targets uuid[];
BEGIN
    IF TG_TABLE_NAME = 'workspaces' THEN
        targets := ARRAY[NEW.id];
    ELSIF TG_OP = 'DELETE' THEN
        targets := ARRAY[OLD.workspace_id];
    ELSIF TG_OP = 'UPDATE' THEN
        targets := ARRAY[OLD.workspace_id, NEW.workspace_id];
    ELSE
        targets := ARRAY[NEW.workspace_id];
    END IF;
    FOREACH target IN ARRAY targets LOOP
        IF EXISTS (SELECT 1 FROM workspaces WHERE id = target)
            AND NOT EXISTS (SELECT 1 FROM workspace_members WHERE workspace_id = target AND role = 'owner' AND removed_at IS NULL) THEN
            RAISE EXCEPTION 'workspace requires an active owner' USING ERRCODE = '23514';
        END IF;
    END LOOP;
    RETURN NULL;
END;
$$;
-- +goose StatementEnd

CREATE CONSTRAINT TRIGGER workspaces_require_owner
AFTER INSERT ON workspaces DEFERRABLE INITIALLY DEFERRED
FOR EACH ROW EXECUTE FUNCTION require_workspace_owner();
CREATE CONSTRAINT TRIGGER workspace_members_require_owner
AFTER INSERT OR UPDATE OR DELETE ON workspace_members DEFERRABLE INITIALLY DEFERRED
FOR EACH ROW EXECUTE FUNCTION require_workspace_owner();

-- +goose Down
DROP TABLE workspace_members;
DROP TABLE workspaces;
DROP FUNCTION require_workspace_owner();
DROP TABLE oauth_states;
DROP TABLE sessions;
DROP TABLE users;
