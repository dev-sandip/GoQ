-- +goose Up
-- Establish migration history before adding queue tables.
SELECT 1;

-- +goose Down
SELECT 1;
