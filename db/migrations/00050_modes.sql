-- The mode of an item says where tada waits for a person: auto nowhere, plan
-- after the plan, manual also at each question and before the pull request
-- (TASK-30.4, ADR-0040).

-- +goose Up
ALTER TABLE backlogs ADD COLUMN default_mode text NOT NULL DEFAULT 'auto' CHECK (default_mode IN ('auto', 'plan', 'manual'));
COMMENT ON COLUMN backlogs.default_mode IS 'The mode of a release or a run for which nobody chooses one';

ALTER TABLE runs ADD COLUMN mode text CHECK (mode IN ('auto', 'plan', 'manual')),
    ADD COLUMN reads_elsewhere boolean NOT NULL DEFAULT false;
-- A run from before keeps every stop that it had. One that only plans has no mode.
UPDATE runs SET mode = CASE WHEN NOT without_approval THEN 'manual' WHEN waits = 'never' THEN 'auto' ELSE 'plan' END
WHERE coalesce(settings->>'pipeline', '') NOT IN ('planner', 'rework');
COMMENT ON COLUMN runs.mode IS 'Where the run waits for a person. Read at each such point, so a change counts from the next one on. NULL: the run makes no change of code';
COMMENT ON COLUMN runs.reads_elsewhere IS 'An agent has tools that read private data of elsewhere, so a person approves the change in every mode';

-- It follows from the mode now. The key of promotions stays, so nobody can take
-- the choice back once a change went without an approval.
ALTER TABLE promotions DROP CONSTRAINT promotes_the_delivered_tree;
ALTER TABLE runs DROP CONSTRAINT runs_without_approval_key, DROP COLUMN without_approval, DROP COLUMN waits;
ALTER TABLE runs ADD COLUMN without_approval boolean NOT NULL GENERATED ALWAYS AS (coalesce(mode IN ('auto', 'plan'), false) AND NOT reads_elsewhere) STORED;
COMMENT ON COLUMN runs.without_approval IS 'The change may become a pull request without an approval in tada, while the permission of the repository counts';
ALTER TABLE runs ADD CONSTRAINT runs_without_approval_key UNIQUE (id, without_approval, staging_tree);
ALTER TABLE promotions ADD CONSTRAINT promotes_the_delivered_tree FOREIGN KEY (run_id, chosen_without, tree_hash) REFERENCES runs (id, without_approval, staging_tree);

-- +goose Down
ALTER TABLE promotions DROP CONSTRAINT promotes_the_delivered_tree;
ALTER TABLE runs DROP CONSTRAINT runs_without_approval_key;
ALTER TABLE runs ADD COLUMN waits text NOT NULL DEFAULT 'never' CHECK (waits IN ('never', 'plan', 'questions')),
    ADD COLUMN chosen boolean NOT NULL DEFAULT false;
UPDATE runs SET chosen = without_approval, waits = CASE mode WHEN 'plan' THEN 'plan' WHEN 'manual' THEN 'questions' ELSE 'never' END;
ALTER TABLE runs DROP COLUMN without_approval;
ALTER TABLE runs RENAME COLUMN chosen TO without_approval;
ALTER TABLE runs DROP COLUMN mode, DROP COLUMN reads_elsewhere;
COMMENT ON COLUMN runs.waits IS 'Where the run waits for a person: never, after its plan, or also at each question of its agent. Read at each such point, so a change counts from the next one on';
COMMENT ON COLUMN runs.without_approval IS 'The change may become a pull request without an approval in tada, while the permission of the repository counts';
ALTER TABLE runs ADD CONSTRAINT runs_without_approval_key UNIQUE (id, without_approval, staging_tree);
ALTER TABLE promotions ADD CONSTRAINT promotes_the_delivered_tree FOREIGN KEY (run_id, chosen_without, tree_hash) REFERENCES runs (id, without_approval, staging_tree);
ALTER TABLE backlogs DROP COLUMN default_mode;
-- The version before knows only manual.
UPDATE work_items SET release_mode = 'manual' WHERE release_mode IS NOT NULL;
