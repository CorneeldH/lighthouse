-- Decisions on a PR without an issue (#813): the merge and merge-auto decision points key on the
-- PR and its head commit, not on an issue. One row per (repo, pr, head); a new head is a new
-- decision. point is the decision point, kind the kind of PR (dependabot, scheduled, release,
-- pins; "" for a plain own PR), decision the JSON of the decision record, at the time of the
-- decision in RFC 3339.
CREATE TABLE pr_decisions (
    repo     TEXT NOT NULL,
    pr       INTEGER NOT NULL,
    head     TEXT NOT NULL,
    point    TEXT NOT NULL,
    kind     TEXT NOT NULL,
    decision TEXT NOT NULL,
    at       TEXT NOT NULL,
    PRIMARY KEY (repo, pr, head)
);
