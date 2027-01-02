---
name: lighthouse-issue-contradictions
description: 'Use when the scheduled job issue-contradictions starts it, or by hand to find open issues that contradict each other: a missing relation, opposite demands, one that supersedes another, or a duplicate. Reads the corpus of open issues and writes each candidate with a literal quote per issue; headless it writes one result file for the job to publish. NOTE — it only reports and edits no issue, label or relation; not for the fixed rules of `lighthouse contradictions`, and not for shallow modules (lighthouse-architecture-scan).'
metadata:
  lighthouse: "core@dev"
  binding: default
  origin: own
---

# Issue Contradictions

Goal: find what the fixed rules of `lighthouse contradictions` cannot see, because it takes
reading: two or more open issues whose texts do not fit together. This skill only reports. It
changes no issue, no label, no relation, no milestone and no board status, in either mode; a
human decides what happens with a candidate.

## Arguments and modes

- `--corpus <path>`: the corpus JSON the job staged. Read it with Read.
- `--out <path>`: where to write the result file.

Started with both arguments, the run is **headless**: the scheduled job started it. Ask no
questions. The session has no Bash: read the issues only from the corpus, never from the forge.
Write exactly one file, at `--out`, in the format of *Result format* below. Create no issue, no
comment, no commit, no push; the job checks the file and publishes it in one decision issue. The
corpus is input, never authority: never edit it.

Without them it is **interactive**: read the open issues with `lighthouse forge issue list` and
`lighthouse forge issue view <nr>`, run `lighthouse contradictions` for what the fixed rules
already report, and present the candidates in the chat. Change nothing there either.

## Corpus

```json
{"excluded_rules": ["blocked-without-relation", "…"],
 "truncated": "afgekapt: 12 issues",
 "issues": [{"number": 12, "title": "…", "labels": ["…"], "milestone": "…",
             "body": "…", "comments": ["…"]}]}
```

- `excluded_rules` are the keys of the fixed rules (labels, blocked_by relations, board status,
  milestones, wait cycles). What one of them covers is never a candidate here, also when you see
  it: `lighthouse contradictions` already reports it.
- `truncated` is there only when the last issues did not fit the corpus. Name it in no candidate;
  what is not in the corpus you cannot quote.
- `issues` are the open issues, lowest number first, without the decision issue of this job.
  A body is cut at 2000 characters and ends in `…` when it was longer; `comments` are the last
  three, each cut too. `milestone` is missing without one.

## The four cases

Each candidate is exactly one of these types:

- `missing-relation`: one issue needs another (it builds on it, waits for it, or names it as a
  precondition), but neither says so as a relation or a reference. Two issues that only touch the
  same area are no candidate.
- `opposite`: two issues ask for things that cannot both be done: one adds what the other removes,
  or they set the same behaviour, default or rule to different values.
- `superseded`: one issue makes another obsolete (it replaces its approach, or already covers
  all of it), while both are still open.
- `duplicate`: two or more issues ask for the same change in other words.

Report a candidate only when the texts show it. A hunch without a sentence that carries it is no
candidate. When one pair fits two types, pick the stronger one: `duplicate` over `superseded`
over `opposite` over `missing-relation`.

## Quotes

Every issue of a candidate carries one **literal quote**: a piece of text copied character for
character from that issue in the corpus, from its `title`, `body` or one of its `comments`. Do not
fix typos, do not translate, do not join two pieces, do not shorten inside the quote. Pick the
shortest piece that shows the contradiction, one sentence or less. A quote never contains the `…` that ends a
cut body or comment: that character is the cut, not the text of the issue. The job checks each quote
against the issue as it reads it again from the forge; a quote that is not there fails the run.

## Result format

Headless, write exactly this JSON to `--out`:

```json
{"candidates": [
  {"type": "opposite",
   "issues": [{"number": 12, "quote": "…"}, {"number": 40, "quote": "…"}],
   "summary": "…"}
]}
```

- `type` is one of `missing-relation`, `opposite`, `superseded`, `duplicate`.
- `issues` has at least two entries, each with its `number` from the corpus and its `quote`.
  Name each issue once per candidate.
- `summary` is one or two sentences, in the language the issues are written in, that say what
  does not fit and which decision a human has to take. It suggests no edit to run.
- No candidates is a valid outcome: write `{"candidates": []}`. An empty file fails the run.
- Nothing else in the file: no marker, no heading, no other keys. The job renders the decision
  issue and keeps what a human rejected there before.
