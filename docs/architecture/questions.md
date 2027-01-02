---
area: questions
summary: "Measures how often the recommended choice of a question wins, and holds the decision right per question kind."
packages:
  - internal/questionright
  - internal/questionstat
---

# Questions

<!-- lighthouse:begin architecture -->
| Unit | Description |
|---|---|
| [internal/questionright](../../internal/questionright) | Package questionright holds the decision right per question kind: who answers a question of a given kind, the human (ask) or the agent itself (self). |
| [internal/questionstat](../../internal/questionstat) | Package questionstat measures how often the recommended choice of a question wins, per kind of question. |

**Depends on:** [core](core.md), [dispatcher](dispatcher.md)

**Used by:** [dispatcher](dispatcher.md), [product](product.md)
<!-- lighthouse:end architecture -->

## What it does

- **Decision right per question kind (#877).** `internal/questionright` reads `[question_rights]` (`ask` or `self` per kind `technical`, `interaction`, `model`; unset or invalid is `ask`). `internal/questionstat` reads the AskUserQuestion calls of transcripts and the controller Questions, classifies each sub-question by kind and counts how often the recommended choice wins; it also builds the scores `question.recommendation` and `question.answer`. The dispatcher writes them continuously: `decide` puts the labels of a human answer on the resume (`AnswerScores`, kind from the `kind:` header of the Question) and `apply_question_score.go` records them after the claim; a log line on error, never a failed action. `lighthouse questions measure --write-scores` writes the history with the same `source_id`, so a sub-question is never scored twice. See [scores.md](../scores.md#de-scores-questionrecommendation-en-questionanswer-877).

## Main flows

A human answer reaches the dispatcher as a resume: `decide` puts its labels on the resume, the
claim records `question.recommendation` and `question.answer`. `lighthouse questions measure`
reads transcripts and controller Questions and prints the share per kind; `--write-scores` writes
the same scores with the same `source_id`.

## Invariants

- **One reader for an answer (#1250).** `questionstat.ParseAnswer` is the only reader of the answer to a Vraag: the measurement (`ReadControllerQuestions`) and the dispatcher scores (`AnsweredScores`) both use it, `internal/questionstat/extract_test.go:TestMeasureAndDispatcherReadTheSameAnswer`. A letter counts as its option bare (`b`, `1b, 2a`) and with an explanation after a mark (`a)`, `**a)**`, `a:`, `a.`, `2b)`), `TestParseAnswerForms`; a one-letter word without the mark (`a lot`) and a letter that is no option are own text.
- **An agent answer is no human choice (#1250).** A comment is recognisably an agent's when it carries a `<sub>session <uuid>` footer or the line `🤖 Generated with [Claude Code]` (`protocol.IsAgentComment`); the author says nothing, a human and an agent post under one account. Such an answer gets the outcome `agent_answer`, shown apart in `questions measure`, counts in no `total` or `agreed`, and gives no score, `internal/questionstat/extract_test.go:TestAgentAnswerIsSeparateAndNoHumanChoice`.

- A tool_use id is counted once across transcripts, `internal/questionstat/extract_test.go:TestReadTranscriptsKeepsFirstOccurrencePerToolUseID`.

## Where to start reading

- `internal/questionstat/extract.go`: reads transcripts and controller Questions into items.
- `internal/questionright/`: the decision right per question kind.

## Rejected approaches

- Leaving the decision right to the model per call: it is a repo setting per kind, so the measured win rate decides, not a guess (N1).

## Known pitfalls

- `filepath.Glob` reads `\` and `[` in the root as pattern syntax: a `TMPDIR` such as `lh link\x` (CI) matched nothing. Read the directories with `os.ReadDir`.
