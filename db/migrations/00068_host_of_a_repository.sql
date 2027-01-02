-- Each repository names the product host that it is on (TASK-68.3, ADR-0054). Only
-- the name: kind, address and credential are in the configuration of the services,
-- so nobody can send a credential to another address through a page or a command.

-- +goose Up
-- Every repository of today is on GitHub.
ALTER TABLE repositories
    ADD COLUMN product_host text NOT NULL DEFAULT 'github' CHECK (product_host ~ '^[a-z0-9]([a-z0-9.-]{0,61}[a-z0-9])?$'),
    DROP CONSTRAINT repositories_product_name_key,
    ADD CONSTRAINT repositories_product_key UNIQUE (product_host, product_name);

-- The repository that somebody means by a name. The one in staging is unique, so it
-- counts first. FindRepositories in backlog.sql has the same rule. Two hosts can have the same name of a product; then it means none.
-- +goose StatementBegin
CREATE FUNCTION repository_named(wanted text) RETURNS uuid LANGUAGE sql STABLE AS $$
    SELECT coalesce(
        (SELECT (array_agg(r.id))[1] FROM repositories r WHERE lower(r.staging_name) = lower(wanted) HAVING count(*) = 1),
        (SELECT (array_agg(r.id))[1] FROM repositories r WHERE lower(r.product_name) = lower(wanted) HAVING count(*) = 1));
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION repository_named(text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION repository_named(text) TO tada_api, tada_mcp_gateway;

-- +goose Down
-- It fails if the same name is on two hosts: a person has to decide which one goes.
DROP FUNCTION repository_named(text);
ALTER TABLE repositories
    DROP CONSTRAINT repositories_product_key,
    ADD CONSTRAINT repositories_product_name_key UNIQUE (product_name),
    DROP COLUMN product_host;
