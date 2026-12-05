-- +goose Up
-- +goose StatementBegin

-- Parâmetros do algoritmo (pesos, limites). Nunca hardcoded no código.
CREATE TABLE settings (
    key        text PRIMARY KEY,
    value      jsonb NOT NULL,
    updated_at timestamptz NOT NULL DEFAULT now()
);

INSERT INTO settings (key, value) VALUES
    ('weight_area',            '1.0'),
    ('weight_unlock',          '0.8'),
    ('weight_in_progress',     '0.5'),
    ('weight_recent_area',     '0.7'),
    ('weight_provisional',     '0.3'),
    ('pick_temperature',       '0.5'),
    ('pick_top_k',             '5'),
    ('time_slack',             '0.2'),
    ('review_queue_limit',     '50'),
    ('marathon_depth',         '2'),
    ('firm_stability_days',    '7'),
    ('mastered_stability_days','60'),
    ('fsrs_request_retention', '0.9');

CREATE TABLE tracks (
    id         bigserial PRIMARY KEY,
    name       text NOT NULL UNIQUE,
    created_at timestamptz NOT NULL DEFAULT now()
);

INSERT INTO tracks (name) VALUES ('Senior SWE');

CREATE TABLE areas (
    id         bigserial PRIMARY KEY,
    track_id   bigint NOT NULL DEFAULT 1 REFERENCES tracks (id) ON DELETE CASCADE,
    name       text NOT NULL,
    weight     double precision NOT NULL DEFAULT 1.0 CHECK (weight >= 0),
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (track_id, name)
);

CREATE TABLE concepts (
    id          bigserial PRIMARY KEY,
    area_id     bigint NOT NULL REFERENCES areas (id) ON DELETE CASCADE,
    name        text NOT NULL,
    description text NOT NULL DEFAULT '',
    provisional boolean NOT NULL DEFAULT false,
    created_at  timestamptz NOT NULL DEFAULT now(),
    UNIQUE (area_id, name)
);

-- concept_id depende de prereq_id.
CREATE TABLE concept_edges (
    concept_id bigint NOT NULL REFERENCES concepts (id) ON DELETE CASCADE,
    prereq_id  bigint NOT NULL REFERENCES concepts (id) ON DELETE CASCADE,
    kind       text NOT NULL CHECK (kind IN ('hard', 'soft')),
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (concept_id, prereq_id),
    CHECK (concept_id <> prereq_id)
);
CREATE INDEX concept_edges_prereq_idx ON concept_edges (prereq_id);

CREATE TABLE resources (
    id         bigserial PRIMARY KEY,
    title      text NOT NULL,
    url        text,
    kind       text NOT NULL CHECK (kind IN ('video', 'reading', 'practice')),
    minutes    integer CHECK (minutes > 0),
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE concept_resources (
    concept_id   bigint NOT NULL REFERENCES concepts (id) ON DELETE CASCADE,
    resource_id  bigint NOT NULL REFERENCES resources (id) ON DELETE CASCADE,
    segment      text,
    minutes      integer CHECK (minutes > 0),
    is_primary   boolean NOT NULL DEFAULT true,
    progress     text NOT NULL DEFAULT 'not_started'
                 CHECK (progress IN ('not_started', 'in_progress', 'done')),
    completed_at timestamptz,
    created_at   timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (concept_id, resource_id)
);
CREATE INDEX concept_resources_resource_idx ON concept_resources (resource_id);

-- Estado FSRS por conceito. A linha nasce quando a lição é concluída;
-- sem linha → locked/available (derivado do grafo).
CREATE TABLE concept_mastery (
    concept_id     bigint PRIMARY KEY REFERENCES concepts (id) ON DELETE CASCADE,
    stage          text NOT NULL CHECK (stage IN ('learning', 'firm', 'mastered', 'done')),
    fsrs_state     smallint NOT NULL DEFAULT 0, -- 0 new, 1 learning, 2 review, 3 relearning
    stability      double precision NOT NULL DEFAULT 0,
    difficulty     double precision NOT NULL DEFAULT 0,
    elapsed_days   integer NOT NULL DEFAULT 0,
    scheduled_days integer NOT NULL DEFAULT 0,
    reps           integer NOT NULL DEFAULT 0,
    lapses         integer NOT NULL DEFAULT 0,
    due            timestamptz NOT NULL DEFAULT now(),
    last_review    timestamptz,
    updated_at     timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX concept_mastery_due_idx ON concept_mastery (due) WHERE stage <> 'done';

CREATE TABLE questions (
    id               bigserial PRIMARY KEY,
    concept_id       bigint NOT NULL REFERENCES concepts (id) ON DELETE CASCADE,
    level            text NOT NULL CHECK (level IN ('recall', 'tradeoff', 'scenario')),
    format           text NOT NULL CHECK (format IN ('single', 'multi', 'text')),
    prompt           text NOT NULL,
    options          jsonb NOT NULL DEFAULT '[]',
    correct_options  integer[] NOT NULL DEFAULT '{}',
    explanation      text,
    reference_answer text,          -- v1 (text)
    rubric           jsonb,         -- v1 (text)
    origin           text NOT NULL CHECK (origin IN ('user', 'ai')),
    status           text NOT NULL CHECK (status IN ('suggested', 'active', 'rejected')),
    created_at       timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX questions_concept_status_idx ON questions (concept_id, status);

CREATE TABLE study_sessions (
    id           bigserial PRIMARY KEY,
    mode         text NOT NULL CHECK (mode IN ('lesson', 'review')),
    category     text CHECK (category IN ('video', 'reading', 'practice')),
    minutes      integer,
    concept_id   bigint REFERENCES concepts (id) ON DELETE SET NULL,
    resource_id  bigint REFERENCES resources (id) ON DELETE SET NULL,
    area_id      bigint REFERENCES areas (id) ON DELETE SET NULL,
    started_at   timestamptz NOT NULL DEFAULT now(),
    completed_at timestamptz
);
CREATE INDEX study_sessions_started_idx ON study_sessions (started_at DESC);

CREATE TABLE attempts (
    id          bigserial PRIMARY KEY,
    question_id bigint NOT NULL REFERENCES questions (id) ON DELETE CASCADE,
    session_id  bigint REFERENCES study_sessions (id) ON DELETE SET NULL,
    context     text NOT NULL CHECK (context IN ('post_lesson', 'review')),
    answer      jsonb NOT NULL,
    score       double precision NOT NULL CHECK (score BETWEEN 0 AND 1),
    fsrs_rating smallint NOT NULL CHECK (fsrs_rating BETWEEN 1 AND 4),
    created_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX attempts_question_idx ON attempts (question_id);

-- Estágio efetivo de cada conceito (inclui locked/available derivados do grafo).
-- hard: pré-requisito em firm+; soft: pré-requisito com lição feita (learning+).
CREATE VIEW concept_status AS
SELECT
    c.id AS concept_id,
    COALESCE(
        m.stage,
        CASE
            WHEN EXISTS (
                SELECT 1
                FROM concept_edges e
                LEFT JOIN concept_mastery pm ON pm.concept_id = e.prereq_id
                WHERE e.concept_id = c.id
                  AND (
                      pm.concept_id IS NULL
                      OR (e.kind = 'hard' AND pm.stage = 'learning')
                  )
            ) THEN 'locked'
            ELSE 'available'
        END
    ) AS stage,
    m.due
FROM concepts c
LEFT JOIN concept_mastery m ON m.concept_id = c.id;

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP VIEW IF EXISTS concept_status;
DROP TABLE IF EXISTS attempts;
DROP TABLE IF EXISTS study_sessions;
DROP TABLE IF EXISTS questions;
DROP TABLE IF EXISTS concept_mastery;
DROP TABLE IF EXISTS concept_resources;
DROP TABLE IF EXISTS resources;
DROP TABLE IF EXISTS concept_edges;
DROP TABLE IF EXISTS concepts;
DROP TABLE IF EXISTS areas;
DROP TABLE IF EXISTS tracks;
DROP TABLE IF EXISTS settings;
-- +goose StatementEnd
