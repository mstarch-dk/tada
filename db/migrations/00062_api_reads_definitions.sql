-- A run follows the version of the definitions that the owner signed (TASK-21.34).
-- api needs it too: the roles, their models and the types of work come from it.

-- +goose Up
GRANT SELECT ON definition_versions TO tada_api;

-- +goose Down
REVOKE SELECT ON definition_versions FROM tada_api;
