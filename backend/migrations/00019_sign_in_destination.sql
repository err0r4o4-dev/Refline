-- +goose Up
-- A sign-in can return to a board or to My Tasks. The API also checks each parameter.
ALTER TABLE oauth_states DROP CONSTRAINT oauth_states_return_path_check;
ALTER TABLE oauth_states ADD CONSTRAINT oauth_states_return_path_check CHECK (
    return_path = '/workspaces' OR (length(return_path) <= 2048 AND return_path ~
    '^/workspaces/[0-9a-f]{8}-[0-9a-f]{4}-7[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}/(board|my-tasks)(\?[A-Za-z0-9*._~+&=%-]*)?$'));

-- +goose Down
-- The old check allows only /workspaces. The affected people start their sign-in again.
DELETE FROM oauth_states WHERE return_path <> '/workspaces';
ALTER TABLE oauth_states DROP CONSTRAINT oauth_states_return_path_check;
ALTER TABLE oauth_states ADD CONSTRAINT oauth_states_return_path_check CHECK (return_path = '/workspaces');
