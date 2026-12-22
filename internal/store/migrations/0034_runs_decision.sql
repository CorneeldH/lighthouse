-- Decision of a run (#812): the JSON of one decision point, written by the pusher and read by the
-- executor. Every row from before this migration carries the marker '-' (no decision was taken for
-- it); a row inserted afterwards starts empty. The migration runner wraps this file and
-- user_version in one transaction.

ALTER TABLE runs ADD COLUMN decision TEXT NOT NULL DEFAULT '';

UPDATE runs SET decision = '-';
