# story.md and record.py

`story.md` is the one source of all text of a video: the title image, every spoken sentence, its
translation and every frame label. `record.py` holds only browser actions and the elements that
get a frame. `check` reads both; run it after every change.

## Layout

Frontmatter between two `---` lines (`key: value`, one per line), then parts (`## key: Title`)
and steps (`### name`). Each step has one spoken sentence. Step names are unique; every part has
at least one step. `\r\n` line endings are fine.

```markdown
---
title: Van formulier naar dashboard
title_en: From form to dashboard
summary: Een wijziging in de HR-bron komt vanzelf in het dashboard.
summary_en: A change in the HR source reaches the dashboard by itself.
type: platform
data: fictional
overview: form "Formulier" (n8n) -> db "Database" (Postgres) -> dash "Dashboard" (Superset)
---

## db: De database

### fte-before
nl: De fte van deze fictieve medewerker is nu 0,6.
en: The FTE of this fictional employee is now 0.6.
frame: fte-cell | fte is nu 0,6
```

Part keys, step names and overview component keys become directory and file names under
`work/`, so each is a slug: letters, digits, `-` and `_`, starting with a letter or digit
(`[A-Za-z0-9][A-Za-z0-9_-]*`), such as `db` or `fte-before`. A name with a space, `/`, `\`, `.`
or `..` is an error before anything is recorded.

The engine ships two complete examples, one per type, in
`.lighthouse/scripts/demo_video/example/platform/story.md` and `.../example/application/story.md`.

## Frontmatter fields

| Field | Required | Meaning |
|---|---|---|
| `title`, `title_en` | yes | The title of the title image, the viewer page and the report |
| `summary`, `summary_en` | yes | One sentence for the title image and for sharing |
| `type` | yes | `platform` (several systems working together) or `application` (one application) |
| `data` | yes | `real` (the real environment) or `fictional` (shows the badge "Fictieve gegevens" top left) <!-- lighthouse: allow-language — the badge text --> |
| `overview` | with `platform` only | The diagram: `key "Label" (Tool) -> key "Label" (Tool) -> ...`; the tool is optional. Not allowed with `application` |
| `metadata` | no | Written by `lighthouse init` into every Markdown file of a pack; `check` skips it |

Any other field is an error (rule 1). With `platform`, every part key is a component key of
`overview` (rule 3); the engine draws the diagram after the title and at the start of each part,
and speaks a fixed sentence with the component names. With `application`, there is no diagram:
the first step of `record.py` shows a screen with the whole application, such as its start page.

## Step fields

| Field | Required | Meaning |
|---|---|---|
| `nl` | yes | The spoken Dutch sentence |
| `en` | yes | Its English translation, the second subtitle track |
| `kind` | no | `show` (default), `fault-notice`, `fault` or `recovery`. A `fault` step must directly follow a `fault-notice` step (rule 4); the engine makes the image of a `fault-notice`, so it needs no function in `record.py` |
| `frame` | no | `name \| label`: the frame's name in `record.py` and the short label beside it. May occur more than once |
| `no_frame` | no | Why a number in the sentence gets no frame, for example "counts the parts" |
| `visual`, `visual_en` | no | A short description of strongly visual content; shown as its own subtitle in square brackets before the sentence, which lengthens the step |

## What check rejects

`check` exits 1 and names the rule and the step when:

1. a required field is missing or an unknown field occurs, or a value is not one of the allowed;
2. `overview` is missing with `platform` or present with `application`;
3. a part of a `platform` story is not a component of `overview`;
4. a `fault` step has no `fault-notice` step directly before it;
5. a sentence contains a number without `frame` or `no_frame`;
6. a text contains "nep", "neppe", "verzonnen", "mock" or "mockdata"; the word is "fictief"; <!-- lighthouse: allow-language — the words the engine rejects -->
7. a sentence or translation does not fit the subtitle limits (2 lines, 42 characters a line,
   17 characters a second, 1 to 7 seconds). Before `voice` the duration is the estimate (words
   / 2.5, or characters / 13 if longer); after `voice`, `voice` checks the same limits against
   the real audio. A sentence that does not fit is never sped up or cut: shorten it;
8. a step or frame of `story.md` is not in `record.py`, or the other way round. Only checked
   once `record.py` exists; `fault-notice` steps do not count.

A story that cannot be read at all (no frontmatter, no steps, a part without steps, a malformed
`overview`, a part key, step name or component key that is not a slug) is reported as rule 1 too.

## Numbers

Rule 5 and the recording compare numbers with a comma and a dot counted the same: `0,6` and `0.6`
are one number. A group of three digits after a leading 1–999 reads as thousands: `1.500` and
`1,500` are both 1500, `12.000.000` is 12000000. A number with a leading zero is a decimal:
`0,600` is 0.6. Write a decimal such as one and a half as `1,5`, never as `1,500`.

## record.py

```python
from recorder import part, step


@part("db")
def open_database(stage):
    stage.page.goto("http://localhost:8080/employees")


@step("fte-before", frames=["fte-cell"])
def show_fte(stage):
    row = stage.page.get_by_role("row", name="100042")
    return {"fte-cell": row.get_by_role("cell").nth(2)}
```

- **`@part(key)`** puts the browser in the starting state of that part. Every part can be
  re-recorded on its own, so it must not depend on an earlier part.
- **`@step(name, frames=[...])`** performs the action and returns a dict from frame name to a
  Playwright locator, exactly the frames it declares. A step without a frame leaves `frames` out
  and returns nothing.
- **`stage.page`** is the Playwright page (1280 × 720). **`stage.wait_cut(seconds)`** waits
  without recording and keeps the start and end time; the engine then adds a closing sentence
  with the real total duration and shows the moment ("na 7 minuten") on later steps. <!-- lighthouse: allow-language — the moment as the engine shows it -->
- At load, `record.py` runs nothing but imports, constants, functions and the decorators. The
  engine loads it by path as the module `video_record`.
- Never catch an error to go on: a failing action stops the recording, and earlier parts stay.

The recording also stops when a framed element is missing, is not fully inside the viewport, or
when the sentence names a number that is in no framed element's text. The viewport check looks
at the element's box against the 1280 × 720 page only: an element clipped by a scrolling or
`overflow: hidden` container still passes, so check that in the frames of step 6.

The check cannot see a status or a button the sentence names ("the status turns green", "we
click Save"): frame those too.
