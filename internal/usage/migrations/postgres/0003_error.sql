ALTER TABLE usage_calls ADD COLUMN error TEXT COLLATE "C" NOT NULL DEFAULT '';
CREATE INDEX usage_calls_failed ON usage_calls (called_at, task, line) WHERE refused = '' AND (status >= 400 OR error <> '');
CREATE INDEX usage_calls_refused ON usage_calls (called_at, task, line) WHERE refused <> '';
