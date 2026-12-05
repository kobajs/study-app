-- +goose Up
-- Penalty factors for the areas of the latest completed lessons, newest
-- first; the list length is how many lessons back the penalty reaches.
INSERT INTO settings (key, value) VALUES ('recent_area_penalties', '[1.0, 0.5]');

-- +goose Down
DELETE FROM settings WHERE key = 'recent_area_penalties';
