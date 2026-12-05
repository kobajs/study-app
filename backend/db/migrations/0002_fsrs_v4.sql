-- +goose Up
-- go-fsrs v4 tracks remaining learning steps and no longer stores elapsed days.
ALTER TABLE concept_mastery ADD COLUMN remaining_steps integer NOT NULL DEFAULT 0;
ALTER TABLE concept_mastery DROP COLUMN elapsed_days;

-- +goose Down
ALTER TABLE concept_mastery ADD COLUMN elapsed_days integer NOT NULL DEFAULT 0;
ALTER TABLE concept_mastery DROP COLUMN remaining_steps;
