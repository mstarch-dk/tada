-- Pull requests without an approval in tada, where the owner allows it
-- (TASK-30.2, ADR-0040).

-- +goose Up
-- What the person who starts a run chooses. The modes of TASK-30.4 will set it.
ALTER TABLE runs ADD COLUMN without_approval boolean NOT NULL DEFAULT false;
COMMENT ON COLUMN runs.without_approval IS 'The change may become a pull request without an approval in tada, while the permission of the repository counts';
ALTER TABLE runs ADD CONSTRAINT runs_without_approval_key UNIQUE (id, without_approval, staging_tree); -- for the key of promotions

-- The permission keeps its history, because a promotion names the one that let it go.
ALTER TABLE unattended_permissions DROP CONSTRAINT unattended_permissions_pkey;
ALTER TABLE unattended_permissions ADD COLUMN id uuid PRIMARY KEY DEFAULT uuidv7(), ADD COLUMN ended_at timestamptz;
ALTER TABLE unattended_permissions ADD CONSTRAINT unattended_permissions_of_repository UNIQUE (id, repository_id);
CREATE UNIQUE INDEX one_permission_for_each_repository ON unattended_permissions (repository_id) WHERE ended_at IS NULL;
COMMENT ON COLUMN unattended_permissions.ended_at IS 'NULL: the owner allows it now';

CREATE OR REPLACE VIEW only_public_items AS
SELECT p.repository_id FROM unattended_permissions p LEFT JOIN product_looks l ON l.repository_id = p.repository_id
WHERE p.ended_at IS NULL AND NOT (p.private AND coalesce(l.private, false));

-- promotes_the_approved_tree still refuses a tree that nobody approved (threat
-- T20). Without an approval, the keys below demand as much: a run that was started
-- this way, the tree that it delivered, and a permission of this repository.
ALTER TABLE promotions ALTER COLUMN approval_id DROP NOT NULL;
ALTER TABLE promotions ADD COLUMN permission_id uuid,
    ADD COLUMN chosen_without boolean GENERATED ALWAYS AS (CASE WHEN permission_id IS NOT NULL THEN true END) STORED;
ALTER TABLE promotions
    ADD CONSTRAINT approval_or_permission CHECK (num_nonnulls(approval_id, permission_id) = 1),
    ADD CONSTRAINT permission_of_the_repository FOREIGN KEY (permission_id, repository_id) REFERENCES unattended_permissions (id, repository_id),
    ADD CONSTRAINT promotes_the_delivered_tree FOREIGN KEY (run_id, chosen_without, tree_hash) REFERENCES runs (id, without_approval, staging_tree);
COMMENT ON COLUMN promotions.permission_id IS 'The permission of the owner that let the change go without an approval';
COMMENT ON COLUMN promotions.chosen_without IS 'Only for the key to the run: true without an approval';
COMMENT ON TABLE promotions IS 'The pull request on the product for a tree that a person approved, or that the owner lets go without it, and the commits of its merge';

-- +goose Down
-- Fails if a change was promoted without an approval: the old version cannot say so.
ALTER TABLE promotions DROP CONSTRAINT promotes_the_delivered_tree, DROP CONSTRAINT permission_of_the_repository, DROP CONSTRAINT approval_or_permission;
ALTER TABLE promotions DROP COLUMN chosen_without, DROP COLUMN permission_id;
ALTER TABLE promotions ALTER COLUMN approval_id SET NOT NULL;
COMMENT ON TABLE promotions IS 'The pull request on the product for an approved tree, and the commits of its merge';

CREATE OR REPLACE VIEW only_public_items AS
SELECT p.repository_id FROM unattended_permissions p LEFT JOIN product_looks l ON l.repository_id = p.repository_id
WHERE NOT (p.private AND coalesce(l.private, false));
DELETE FROM unattended_permissions WHERE ended_at IS NOT NULL;
DROP INDEX one_permission_for_each_repository;
ALTER TABLE unattended_permissions DROP CONSTRAINT unattended_permissions_of_repository;
ALTER TABLE unattended_permissions DROP COLUMN id, DROP COLUMN ended_at;
ALTER TABLE unattended_permissions ADD PRIMARY KEY (repository_id);

ALTER TABLE runs DROP CONSTRAINT runs_without_approval_key;
ALTER TABLE runs DROP COLUMN without_approval;
