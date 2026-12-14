-- +goose Up
-- +goose StatementBegin

-- Multi-user (docs/design.md §12): every catalog and progress row belongs to
-- one user, and links between rows can only join rows of the same user.

-- id is the Neon Auth token's sub. 'local' is the fixed user of AUTH_DISABLED
-- runs and owns the rows that existed before this migration.
CREATE TABLE users (
    id         text PRIMARY KEY,
    email      text NOT NULL,
    role       text NOT NULL CHECK (role IN ('admin', 'member')),
    status     text NOT NULL CHECK (status IN ('pending', 'active', 'disabled')),
    created_at timestamptz NOT NULL DEFAULT now()
);
INSERT INTO users (id, email, role, status) VALUES ('local', 'local@localhost', 'admin', 'active');

-- AI requests per user and UTC day, for the daily quota (§5).
CREATE TABLE ai_usage (
    user_id text NOT NULL REFERENCES users (id) ON DELETE CASCADE ON UPDATE CASCADE,
    day     date NOT NULL,
    calls   integer NOT NULL,
    PRIMARY KEY (user_id, day)
);

INSERT INTO settings (key, value) VALUES ('ai_daily_calls_per_user', '30');

-- Every table gets user_id; existing rows go to 'local'.
ALTER TABLE tracks            ADD COLUMN user_id text NOT NULL DEFAULT 'local';
ALTER TABLE areas             ADD COLUMN user_id text NOT NULL DEFAULT 'local';
ALTER TABLE concepts          ADD COLUMN user_id text NOT NULL DEFAULT 'local';
ALTER TABLE concept_edges     ADD COLUMN user_id text NOT NULL DEFAULT 'local';
ALTER TABLE resources         ADD COLUMN user_id text NOT NULL DEFAULT 'local';
ALTER TABLE concept_resources ADD COLUMN user_id text NOT NULL DEFAULT 'local';
ALTER TABLE concept_mastery   ADD COLUMN user_id text NOT NULL DEFAULT 'local';
ALTER TABLE questions         ADD COLUMN user_id text NOT NULL DEFAULT 'local';
ALTER TABLE study_sessions    ADD COLUMN user_id text NOT NULL DEFAULT 'local';
ALTER TABLE attempts          ADD COLUMN user_id text NOT NULL DEFAULT 'local';

ALTER TABLE tracks            ALTER COLUMN user_id DROP DEFAULT;
ALTER TABLE areas             ALTER COLUMN user_id DROP DEFAULT;
ALTER TABLE concepts          ALTER COLUMN user_id DROP DEFAULT;
ALTER TABLE concept_edges     ALTER COLUMN user_id DROP DEFAULT;
ALTER TABLE resources         ALTER COLUMN user_id DROP DEFAULT;
ALTER TABLE concept_resources ALTER COLUMN user_id DROP DEFAULT;
ALTER TABLE concept_mastery   ALTER COLUMN user_id DROP DEFAULT;
ALTER TABLE questions         ALTER COLUMN user_id DROP DEFAULT;
ALTER TABLE study_sessions    ALTER COLUMN user_id DROP DEFAULT;
ALTER TABLE attempts          ALTER COLUMN user_id DROP DEFAULT;

-- Areas get the caller's first track explicitly.
ALTER TABLE areas ALTER COLUMN track_id DROP DEFAULT;

-- Names are unique per user.
ALTER TABLE tracks DROP CONSTRAINT tracks_name_key;
ALTER TABLE tracks ADD CONSTRAINT tracks_user_id_name_key UNIQUE (user_id, name);

-- (user_id, id) keys, referenced by the composite foreign keys below.
ALTER TABLE tracks         ADD CONSTRAINT tracks_user_id_id_key         UNIQUE (user_id, id);
ALTER TABLE areas          ADD CONSTRAINT areas_user_id_id_key          UNIQUE (user_id, id);
ALTER TABLE concepts       ADD CONSTRAINT concepts_user_id_id_key       UNIQUE (user_id, id);
ALTER TABLE resources      ADD CONSTRAINT resources_user_id_id_key      UNIQUE (user_id, id);
ALTER TABLE questions      ADD CONSTRAINT questions_user_id_id_key      UNIQUE (user_id, id);
ALTER TABLE study_sessions ADD CONSTRAINT study_sessions_user_id_id_key UNIQUE (user_id, id);

-- Root tables point at the user.
ALTER TABLE tracks ADD CONSTRAINT tracks_user_id_fkey
    FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE ON UPDATE CASCADE;
ALTER TABLE resources ADD CONSTRAINT resources_user_id_fkey
    FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE ON UPDATE CASCADE;
ALTER TABLE study_sessions ADD CONSTRAINT study_sessions_user_id_fkey
    FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE ON UPDATE CASCADE;

-- Every other reference goes to (user_id, id), so Postgres refuses links
-- between two users' rows. ON UPDATE CASCADE lets a catalog move to another
-- user with one update per root table; the constraints are DEFERRABLE so that
-- move can defer the checks until every root table is updated (a link
-- between a concept and a resource is valid again only once both moved).
ALTER TABLE areas DROP CONSTRAINT areas_track_id_fkey;
ALTER TABLE areas ADD CONSTRAINT areas_track_fkey
    FOREIGN KEY (user_id, track_id) REFERENCES tracks (user_id, id)
    ON DELETE CASCADE ON UPDATE CASCADE DEFERRABLE;

ALTER TABLE concepts DROP CONSTRAINT concepts_area_id_fkey;
ALTER TABLE concepts ADD CONSTRAINT concepts_area_fkey
    FOREIGN KEY (user_id, area_id) REFERENCES areas (user_id, id)
    ON DELETE CASCADE ON UPDATE CASCADE DEFERRABLE;

ALTER TABLE concept_edges DROP CONSTRAINT concept_edges_concept_id_fkey;
ALTER TABLE concept_edges DROP CONSTRAINT concept_edges_prereq_id_fkey;
ALTER TABLE concept_edges ADD CONSTRAINT concept_edges_concept_fkey
    FOREIGN KEY (user_id, concept_id) REFERENCES concepts (user_id, id)
    ON DELETE CASCADE ON UPDATE CASCADE DEFERRABLE;
ALTER TABLE concept_edges ADD CONSTRAINT concept_edges_prereq_fkey
    FOREIGN KEY (user_id, prereq_id) REFERENCES concepts (user_id, id)
    ON DELETE CASCADE ON UPDATE CASCADE DEFERRABLE;

ALTER TABLE concept_resources DROP CONSTRAINT concept_resources_concept_id_fkey;
ALTER TABLE concept_resources DROP CONSTRAINT concept_resources_resource_id_fkey;
ALTER TABLE concept_resources ADD CONSTRAINT concept_resources_concept_fkey
    FOREIGN KEY (user_id, concept_id) REFERENCES concepts (user_id, id)
    ON DELETE CASCADE ON UPDATE CASCADE DEFERRABLE;
ALTER TABLE concept_resources ADD CONSTRAINT concept_resources_resource_fkey
    FOREIGN KEY (user_id, resource_id) REFERENCES resources (user_id, id)
    ON DELETE CASCADE ON UPDATE CASCADE DEFERRABLE;

ALTER TABLE concept_mastery DROP CONSTRAINT concept_mastery_concept_id_fkey;
ALTER TABLE concept_mastery ADD CONSTRAINT concept_mastery_concept_fkey
    FOREIGN KEY (user_id, concept_id) REFERENCES concepts (user_id, id)
    ON DELETE CASCADE ON UPDATE CASCADE DEFERRABLE;

ALTER TABLE questions DROP CONSTRAINT questions_concept_id_fkey;
ALTER TABLE questions ADD CONSTRAINT questions_concept_fkey
    FOREIGN KEY (user_id, concept_id) REFERENCES concepts (user_id, id)
    ON DELETE CASCADE ON UPDATE CASCADE DEFERRABLE;

-- A deleted concept, resource or area keeps the session but clears only its
-- own column, never user_id.
ALTER TABLE study_sessions DROP CONSTRAINT study_sessions_concept_id_fkey;
ALTER TABLE study_sessions DROP CONSTRAINT study_sessions_resource_id_fkey;
ALTER TABLE study_sessions DROP CONSTRAINT study_sessions_area_id_fkey;
ALTER TABLE study_sessions ADD CONSTRAINT study_sessions_concept_fkey
    FOREIGN KEY (user_id, concept_id) REFERENCES concepts (user_id, id)
    ON DELETE SET NULL (concept_id) ON UPDATE CASCADE DEFERRABLE;
ALTER TABLE study_sessions ADD CONSTRAINT study_sessions_resource_fkey
    FOREIGN KEY (user_id, resource_id) REFERENCES resources (user_id, id)
    ON DELETE SET NULL (resource_id) ON UPDATE CASCADE DEFERRABLE;
ALTER TABLE study_sessions ADD CONSTRAINT study_sessions_area_fkey
    FOREIGN KEY (user_id, area_id) REFERENCES areas (user_id, id)
    ON DELETE SET NULL (area_id) ON UPDATE CASCADE DEFERRABLE;

ALTER TABLE attempts DROP CONSTRAINT attempts_question_id_fkey;
ALTER TABLE attempts DROP CONSTRAINT attempts_session_id_fkey;
ALTER TABLE attempts ADD CONSTRAINT attempts_question_fkey
    FOREIGN KEY (user_id, question_id) REFERENCES questions (user_id, id)
    ON DELETE CASCADE ON UPDATE CASCADE DEFERRABLE;
ALTER TABLE attempts ADD CONSTRAINT attempts_session_fkey
    FOREIGN KEY (user_id, session_id) REFERENCES study_sessions (user_id, id)
    ON DELETE SET NULL (session_id) ON UPDATE CASCADE DEFERRABLE;

-- Per-user lookups that no (user_id, id) key covers.
CREATE INDEX concept_mastery_user_due_idx ON concept_mastery (user_id, due) WHERE stage <> 'done';
CREATE INDEX study_sessions_user_started_idx ON study_sessions (user_id, started_at DESC);
CREATE INDEX concept_resources_user_idx ON concept_resources (user_id);
CREATE INDEX concept_edges_user_idx ON concept_edges (user_id);

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP INDEX concept_edges_user_idx;
DROP INDEX concept_resources_user_idx;
DROP INDEX study_sessions_user_started_idx;
DROP INDEX concept_mastery_user_due_idx;

ALTER TABLE attempts DROP CONSTRAINT attempts_session_fkey;
ALTER TABLE attempts DROP CONSTRAINT attempts_question_fkey;
ALTER TABLE attempts ADD CONSTRAINT attempts_question_id_fkey
    FOREIGN KEY (question_id) REFERENCES questions (id) ON DELETE CASCADE;
ALTER TABLE attempts ADD CONSTRAINT attempts_session_id_fkey
    FOREIGN KEY (session_id) REFERENCES study_sessions (id) ON DELETE SET NULL;

ALTER TABLE study_sessions DROP CONSTRAINT study_sessions_area_fkey;
ALTER TABLE study_sessions DROP CONSTRAINT study_sessions_resource_fkey;
ALTER TABLE study_sessions DROP CONSTRAINT study_sessions_concept_fkey;
ALTER TABLE study_sessions ADD CONSTRAINT study_sessions_concept_id_fkey
    FOREIGN KEY (concept_id) REFERENCES concepts (id) ON DELETE SET NULL;
ALTER TABLE study_sessions ADD CONSTRAINT study_sessions_resource_id_fkey
    FOREIGN KEY (resource_id) REFERENCES resources (id) ON DELETE SET NULL;
ALTER TABLE study_sessions ADD CONSTRAINT study_sessions_area_id_fkey
    FOREIGN KEY (area_id) REFERENCES areas (id) ON DELETE SET NULL;

ALTER TABLE questions DROP CONSTRAINT questions_concept_fkey;
ALTER TABLE questions ADD CONSTRAINT questions_concept_id_fkey
    FOREIGN KEY (concept_id) REFERENCES concepts (id) ON DELETE CASCADE;

ALTER TABLE concept_mastery DROP CONSTRAINT concept_mastery_concept_fkey;
ALTER TABLE concept_mastery ADD CONSTRAINT concept_mastery_concept_id_fkey
    FOREIGN KEY (concept_id) REFERENCES concepts (id) ON DELETE CASCADE;

ALTER TABLE concept_resources DROP CONSTRAINT concept_resources_resource_fkey;
ALTER TABLE concept_resources DROP CONSTRAINT concept_resources_concept_fkey;
ALTER TABLE concept_resources ADD CONSTRAINT concept_resources_concept_id_fkey
    FOREIGN KEY (concept_id) REFERENCES concepts (id) ON DELETE CASCADE;
ALTER TABLE concept_resources ADD CONSTRAINT concept_resources_resource_id_fkey
    FOREIGN KEY (resource_id) REFERENCES resources (id) ON DELETE CASCADE;

ALTER TABLE concept_edges DROP CONSTRAINT concept_edges_prereq_fkey;
ALTER TABLE concept_edges DROP CONSTRAINT concept_edges_concept_fkey;
ALTER TABLE concept_edges ADD CONSTRAINT concept_edges_concept_id_fkey
    FOREIGN KEY (concept_id) REFERENCES concepts (id) ON DELETE CASCADE;
ALTER TABLE concept_edges ADD CONSTRAINT concept_edges_prereq_id_fkey
    FOREIGN KEY (prereq_id) REFERENCES concepts (id) ON DELETE CASCADE;

ALTER TABLE concepts DROP CONSTRAINT concepts_area_fkey;
ALTER TABLE concepts ADD CONSTRAINT concepts_area_id_fkey
    FOREIGN KEY (area_id) REFERENCES areas (id) ON DELETE CASCADE;

ALTER TABLE areas DROP CONSTRAINT areas_track_fkey;
ALTER TABLE areas ADD CONSTRAINT areas_track_id_fkey
    FOREIGN KEY (track_id) REFERENCES tracks (id) ON DELETE CASCADE;

ALTER TABLE study_sessions DROP CONSTRAINT study_sessions_user_id_fkey;
ALTER TABLE resources DROP CONSTRAINT resources_user_id_fkey;
ALTER TABLE tracks DROP CONSTRAINT tracks_user_id_fkey;

ALTER TABLE study_sessions DROP CONSTRAINT study_sessions_user_id_id_key;
ALTER TABLE questions DROP CONSTRAINT questions_user_id_id_key;
ALTER TABLE resources DROP CONSTRAINT resources_user_id_id_key;
ALTER TABLE concepts DROP CONSTRAINT concepts_user_id_id_key;
ALTER TABLE areas DROP CONSTRAINT areas_user_id_id_key;
ALTER TABLE tracks DROP CONSTRAINT tracks_user_id_id_key;

ALTER TABLE tracks DROP CONSTRAINT tracks_user_id_name_key;
-- Every user has a "My catalog" track, so names repeat across users. Keep the oldest
-- track's name and suffix the others with their owner, so the global key fits again.
UPDATE tracks t SET name = t.name || ' (' || t.user_id || ')'
WHERE EXISTS (SELECT 1 FROM tracks o WHERE o.name = t.name AND o.id < t.id);
ALTER TABLE tracks ADD CONSTRAINT tracks_name_key UNIQUE (name);

ALTER TABLE areas ALTER COLUMN track_id SET DEFAULT 1;

ALTER TABLE attempts          DROP COLUMN user_id;
ALTER TABLE study_sessions    DROP COLUMN user_id;
ALTER TABLE questions         DROP COLUMN user_id;
ALTER TABLE concept_mastery   DROP COLUMN user_id;
ALTER TABLE concept_resources DROP COLUMN user_id;
ALTER TABLE resources         DROP COLUMN user_id;
ALTER TABLE concept_edges     DROP COLUMN user_id;
ALTER TABLE concepts          DROP COLUMN user_id;
ALTER TABLE areas             DROP COLUMN user_id;
ALTER TABLE tracks            DROP COLUMN user_id;

DELETE FROM settings WHERE key = 'ai_daily_calls_per_user';
DROP TABLE ai_usage;
DROP TABLE users;
-- +goose StatementEnd
