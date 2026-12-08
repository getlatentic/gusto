DROP INDEX usage_calls_refused;
DROP INDEX usage_calls_failed;
ALTER TABLE usage_calls DROP COLUMN error;
