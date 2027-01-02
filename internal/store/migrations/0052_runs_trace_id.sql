-- The OpenTelemetry trace id (#823) of a started run: 32 hex characters the controller generates
-- before the launch and hands to the agent, so the spans of the session join one trace. Empty on a
-- run that got none.
ALTER TABLE runs ADD COLUMN trace_id TEXT NOT NULL DEFAULT '';
