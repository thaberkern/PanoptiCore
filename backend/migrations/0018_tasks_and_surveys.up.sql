-- Tasks, surveys and email outbox (SPEC-0027)
CREATE TABLE IF NOT EXISTS tasks (
    id UUID PRIMARY KEY,
    title TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    assignee_user_id UUID NULL REFERENCES users(id) ON DELETE SET NULL,
    created_by UUID NULL REFERENCES users(id) ON DELETE SET NULL,
    component_id UUID NULL REFERENCES components(id) ON DELETE CASCADE,
    due_on TEXT NOT NULL DEFAULT '',
    status TEXT NOT NULL CHECK (status IN ('Open', 'Done', 'Cancelled')),
    source TEXT NOT NULL CHECK (source IN ('manual', 'survey', 'quality_seal', 'roadmap')),
    source_ref TEXT NOT NULL DEFAULT '',
    -- Last reminder that was part of an email, -1 for none
    notified_stage INTEGER NOT NULL DEFAULT -1,
    version BIGINT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE UNIQUE INDEX IF NOT EXISTS uq_tasks_open_source ON tasks (source, source_ref, assignee_user_id)
    WHERE status = 'Open' AND source <> 'manual';
CREATE INDEX IF NOT EXISTS idx_tasks_assignee ON tasks (assignee_user_id, status);
CREATE INDEX IF NOT EXISTS idx_tasks_component ON tasks (component_id);

CREATE TABLE IF NOT EXISTS surveys (
    id UUID PRIMARY KEY,
    title TEXT NOT NULL,
    introduction TEXT NOT NULL DEFAULT '',
    status TEXT NOT NULL CHECK (status IN ('Draft', 'Running', 'Closed')),
    due_on TEXT NOT NULL DEFAULT '',
    filter JSONB NOT NULL DEFAULT '{}',
    recipient_rule JSONB NOT NULL DEFAULT '{}',
    created_by UUID NULL REFERENCES users(id) ON DELETE SET NULL,
    reminded_on TEXT NOT NULL DEFAULT '',
    started_at TIMESTAMPTZ NULL,
    closed_at TIMESTAMPTZ NULL,
    version BIGINT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS survey_questions (
    id UUID PRIMARY KEY,
    survey_id UUID NOT NULL REFERENCES surveys(id) ON DELETE CASCADE,
    position INTEGER NOT NULL,
    kind TEXT NOT NULL CHECK (kind IN ('field', 'free')),
    field_key TEXT NOT NULL DEFAULT '',
    label TEXT NOT NULL DEFAULT '',
    answer_type TEXT NOT NULL DEFAULT '',
    options JSONB NOT NULL DEFAULT '[]',
    required BOOLEAN NOT NULL DEFAULT FALSE
);
CREATE INDEX IF NOT EXISTS idx_survey_questions_survey ON survey_questions (survey_id);

CREATE TABLE IF NOT EXISTS survey_items (
    id UUID PRIMARY KEY,
    survey_id UUID NOT NULL REFERENCES surveys(id) ON DELETE CASCADE,
    component_id UUID NOT NULL REFERENCES components(id) ON DELETE CASCADE,
    status TEXT NOT NULL CHECK (status IN ('Open', 'Answered', 'Cancelled')),
    answered_by UUID NULL REFERENCES users(id) ON DELETE SET NULL,
    answered_at TIMESTAMPTZ NULL,
    UNIQUE (survey_id, component_id)
);
CREATE INDEX IF NOT EXISTS idx_survey_items_component ON survey_items (component_id);

CREATE TABLE IF NOT EXISTS survey_assignees (
    item_id UUID NOT NULL REFERENCES survey_items(id) ON DELETE CASCADE,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    survey_id UUID NOT NULL REFERENCES surveys(id) ON DELETE CASCADE,
    forwarded_by UUID NULL REFERENCES users(id) ON DELETE SET NULL,
    note TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (item_id, user_id)
);
CREATE INDEX IF NOT EXISTS idx_survey_assignees_survey ON survey_assignees (survey_id, user_id);

CREATE TABLE IF NOT EXISTS survey_answers (
    item_id UUID NOT NULL REFERENCES survey_items(id) ON DELETE CASCADE,
    question_id UUID NOT NULL REFERENCES survey_questions(id) ON DELETE CASCADE,
    survey_id UUID NOT NULL REFERENCES surveys(id) ON DELETE CASCADE,
    value JSONB NULL,
    previous_value JSONB NULL,
    unknown_reason TEXT NOT NULL DEFAULT '',
    state TEXT NOT NULL CHECK (state IN ('Confirmed', 'Applied', 'Proposed', 'Accepted', 'Rejected')),
    decided_by UUID NULL REFERENCES users(id) ON DELETE SET NULL,
    PRIMARY KEY (item_id, question_id)
);
CREATE INDEX IF NOT EXISTS idx_survey_answers_survey ON survey_answers (survey_id);

CREATE TABLE IF NOT EXISTS survey_drafts (
    item_id UUID NOT NULL REFERENCES survey_items(id) ON DELETE CASCADE,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    survey_id UUID NOT NULL REFERENCES surveys(id) ON DELETE CASCADE,
    "values" JSONB NOT NULL DEFAULT '{}',
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (item_id, user_id)
);

CREATE TABLE IF NOT EXISTS notification_settings (
    user_id UUID PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    digest_enabled BOOLEAN NOT NULL DEFAULT TRUE,
    locale TEXT NOT NULL DEFAULT 'en-US'
);

CREATE TABLE IF NOT EXISTS email_outbox (
    id UUID PRIMARY KEY,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    kind TEXT NOT NULL,
    dedupe_key TEXT NOT NULL UNIQUE,
    subject TEXT NOT NULL,
    body TEXT NOT NULL,
    attempts INTEGER NOT NULL DEFAULT 0,
    next_attempt_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    sent_at TIMESTAMPTZ NULL,
    last_error TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_email_outbox_pending ON email_outbox (next_attempt_at) WHERE sent_at IS NULL;
