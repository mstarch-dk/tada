-- What a product host has to hold before tada delivers anything there (TASK-68.4,
-- ADR-0054): the account of tada cannot merge, push to main or push tags.

-- +goose Up
ALTER TABLE product_looks
    ADD COLUMN refusals text[],                    -- why tada delivers nothing there; NULL: nobody has looked, which refuses too
    ADD COLUMN lacks    text[] NOT NULL DEFAULT '{}'; -- what is missing and only shown
COMMENT ON COLUMN product_looks.refusals IS 'Why the hard minimum is not met, so that nothing is delivered, also not with an approval. NULL: no look has asked yet';
COMMENT ON COLUMN product_looks.lacks IS 'What the product host does not have, and what changes nothing for the work';
GRANT UPDATE (refusals, lacks) ON product_looks TO tada_integrations;

-- +goose Down
ALTER TABLE product_looks DROP COLUMN refusals, DROP COLUMN lacks;
