---
name: lighthouse-demo-video
description: Use when making or remaking a demo video of a feature, platform or application — with a Dutch ElevenLabs voice, Dutch and English subtitles and an AI label — from a `story.md` and a `record.py`, driven by the engine `.lighthouse/scripts/demo_video/demo_video.py`. Seven steps from intake to delivery; every fallback is named, never silent. NOTE — it publishes nothing on its own initiative, and it is not for editing an existing video file by hand or for burning subtitles into a video.
metadata:
  origin: own
---

# Demo video

A demo video that a viewer without prior knowledge can follow: a Dutch voice, Dutch and English
subtitles (never burnt in), an AI label from the first to the last frame. All text lives in
`story.md`; `record.py` only acts in the browser. The engine checks the rules; this skill
orchestrates and says per step which reference to read.

Every command is one call of the engine, from the repository root:

```bash
uv run --script .lighthouse/scripts/demo_video/demo_video.py <command> <video dir>
```

The commands are `check`, `voice` (`--estimate` shows the cost only), `voices` (lists the voices of the account: name, kind, ID), `record` (`--part <key>`,
repeatable, re-records one part), `build` (`--silent` makes a silent video), `verify` and `scan` (fails with exit 1 when the ElevenLabs key stands in any file of the video directory). Each
can run on its own and skips what is still current. Exit 0 is good, 1 rejected, 2 wrong usage,
3 could not be run; [references/fallbacks.md](references/fallbacks.md) says what to do on each.

Configuration, read with `lighthouse config <key>`:

| Key | Default | Meaning |
|---|---|---|
| `demo_video.dir` | `demo-videos` | The directory with one folder per video, `<demo_video.dir>/<YYMMDD_topic>/` |
| `demo_video.voice` | none | The ElevenLabs voice by name or ID; a name needs a key with the right `voices_read`. Wins over `demo_video.voice_id` |
| `demo_video.voice_id` | `gCJROUe9eMZaWlhNj1z0` | The ElevenLabs voice by ID (Bart); used when `demo_video.voice` is not set |
| `demo_video.model_id` | `eleven_v4` | The ElevenLabs model; also `eleven_v3` or `eleven_multilingual_v2` |

The ElevenLabs key is never configuration: `voice` reads `ELEVENLABS_API_KEY`, else
`~/.config/lighthouse/elevenlabs.env` (mode 600). Never print it, write it or pass it on.

## Workflow

### 1. Intake

Read [references/narrative.md](references/narrative.md). One round of questions, only what is
missing: goal, audience, type of demo (`platform` or `application`), real or fictional data.
With real data, ask before anything is recorded whether everything on screen may be shared
(names, e-mail addresses, tokens, internal URLs). With fictional data, use a fictional
organisation too. Create the video directory under `demo_video.dir`.

### 2. Story

Read [references/story-format.md](references/story-format.md) and
[references/accessibility.md](references/accessibility.md). Write `story.md`, run `check` until
it exits 0, then show the story to the user and have it confirmed once. Changes after that go
through the same `check`.

### 3. Voice

Before `voice --estimate`, put the choice to the user: "Bart, or a voice from the list of
`voices`" (`voices` needs a key with the right `voices_read`; Bart and a voice ID need no such
right). Do not depend on `AskUserQuestion`: ask in plain text. In a controller run, use the
current configuration and report which voice was chosen. Once the user has chosen and given
permission, record the name by setting `demo_video.voice` in `lighthouse.toml`. A cloned voice
belongs to one account, so the name is a choice of this repo and not a pack default.

`voice --estimate` and report the characters and credits (and the `stem: <name> (<id>)` line
that `voice` prints); then `voice`. Without a key, `voice`
records the silent state and exits 0: say so, do not hide it. On another exit read
[references/fallbacks.md](references/fallbacks.md) and offer its choices; never switch to
`--silent` yourself.

### 4. Recording

Write `record.py` (the contract is in [references/story-format.md](references/story-format.md)),
run `check` again, start the application or test page, then `record`. Frame every element the
sentence relies on: a number the check finds, and also a status or a button the sentence names,
which the check cannot find. If a wait was cut (`stage.wait_cut`), run `voice` once more for the
closing sentence with the total duration. `ffmpeg`, `ffprobe` and Chromium are installed only
after the user gives permission: the engine prints the command, you ask, then run it.

### 5. Montage

`build` makes everything in `output/`. A stale recording stops it with `draai record --part
<key>`: do that and build again. A pack upgrade that changes the engine changes its version,
so the first `build` after it asks for `record` again.

### 6. Inspection

`verify` must exit 0. Then look at every image in `output/frames/` yourself: is each frame
around the right element, is no text covered, does a status or button named in the sentence
carry a frame, is the AI label top right, and is the bottom of the image free for the
subtitles (they are separate tracks, so the frames do not show them).

### 7. Delivery

First run `scan`: it must exit 0, so the ElevenLabs key stands in no file of the video directory.
Exit 2 with the line `geen sleutel ingesteld, niets te scannen` (a silent video: no key exists)
means there is nothing to scan for: delivery may go on. Any other exit 2 (`geen bruikbare sleutel`:
an unusable key file or a key shorter than 8 characters) means a key exists and was not scanned:
fix the key first, do not deliver.
Report duration, number of subtitles in each language, voice or silent, every fallback used, and
the paths of `output/<name>.mp4`, the subtitle files, `index.html` and `report.md` (the report
holds the numbers too). Publish only when the user asks: read
[references/publishing.md](references/publishing.md) first.

## Fixed rules

| Rule | Value |
|---|---|
| Source of text | `story.md` only; `record.py` holds browser actions and frames, no text |
| Subtitle | at most 2 lines, 42 characters a line, 17 characters a second, 1 to 7 seconds |
| Tempo without voice | words / 2.5 or characters / 13 seconds, whichever is longer, at least 1 s, plus 0.5 s rest |
| Step order | action, frame, sentence, half a second of rest |
| Sound | the voice only, no music; -16 LUFS, peaks at most -1 dBTP |
| Image | 1280 × 720; engine text at least 24 px with contrast at least 4.5:1 |
| AI label | top right, every frame, also in a silent video |
| Fictional data | the word "fictief", never "nep", "verzonnen" or "mock"; the badge "Fictieve gegevens" top left <!-- lighthouse: allow-language — the words the engine checks and shows --> |
| Platform demo | the overview diagram after the title and at the start of each part, made by the engine |
| Fault | a `fault` step always follows a `fault-notice` step |
| Subtitles | separate tracks, Dutch the default; never burnt in |
| Fallback | named in the output and in `report.md`; never chosen silently |

## Common mistakes

| Mistake | Instead |
|---|---|
| Writing the narration after the recording | `story.md` first, confirmed by the user, then `record.py` |
| Text, labels or sentences in `record.py` | All text in `story.md`; `record.py` returns locators |
| A number in a sentence without a frame | `frame` around the element that shows it, or `no_frame` with the reason |
| Framing only what the check demands | Also frame a status or a button the sentence names |
| A sentence that only says "look here" | Say what is on screen, or add `visual` and `visual_en` |
| Fictional data with real organisation names | A fictional organisation; `data: fictional` shows the badge |
| Catching an error in `record.py` and going on | Let it fail: the recording stops and earlier parts stay |
| Sleeping in a shell or in `record.py` while recording | `stage.wait_cut(seconds)`, then `voice` once more |
| Switching to `--silent` because `voice` failed | Report the fallback and let the user choose |
| Installing `ffmpeg` or Chromium unasked | Show the command and ask first |
| Trusting `verify` alone | Also look at every image in `output/frames/` |
| Embedding the `.mp4` in a README for the subtitles | GitHub's player shows no separate subtitles: poster with a link |
