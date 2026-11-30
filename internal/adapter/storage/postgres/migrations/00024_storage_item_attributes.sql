-- +goose Up
-- Free-form properties of an item: a JSON object mapping each key to any
-- JSON value. Existing items get none.
ALTER TABLE storage_items
    ADD COLUMN attributes jsonb NOT NULL DEFAULT '{}'
        CONSTRAINT storage_items_attributes_object CHECK (jsonb_typeof(attributes) = 'object');

-- +goose Down
ALTER TABLE storage_items DROP COLUMN attributes;
