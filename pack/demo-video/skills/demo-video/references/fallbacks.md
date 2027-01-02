# Fallbacks

Every failure has a named fallback. The command that hits one prints it (a line starting with
`terugval:` for a fallback the result is made with), and `build` writes every fallback of the
result into `output/report.md`. Never switch to another fallback on your own: report the line
and offer the choices in the last column. Installing anything happens only after the user's
permission.

## Exit codes

| Exit | Meaning | What to do |
|---|---|---|
| 0 | Good, also when a fallback was used | Read the output for `terugval:` lines and report them |
| 1 | Rejected: the story, `record.py`, a recording or the result breaks a rule | Fix what the message names, then run the command again |
| 2 | Wrong usage: unknown command or flag, or the video directory does not exist; for `scan`, no key to scan for or an unusable key (see the row below) | Fix the call |
| 3 | Could not be run: a tool, the browser, ElevenLabs, the environment or `lighthouse config` is not available | Follow the row below; nothing in the story is wrong |

## Table

| Failure | Behaviour | Exit | Choice after |
|---|---|---|---|
| No key | `voice` says the voice is missing, records the state "silent, no key" in `work/state.json` and ends; `build` then makes a silent video with subtitles | 0 | Run `voice` later with a key. The real durations change the part hashes, so the next `record` re-records the parts whose sentences grew; then `build` |
| No key to scan for | `scan` stops with `geen sleutel ingesteld, niets te scannen`: no key exists, so nothing can have leaked | 2 | Go on with delivery (a silent video has no key) |
| Unusable key for `scan` | `scan` stops with `geen bruikbare sleutel`: a key file that is too open or invalid, or a key shorter than 8 characters; a key exists and was not scanned | 2 | Fix the key file or key, run `scan` again; do not deliver before |
| Key refused (401), no right to the endpoint (403), or credits used up (402) | `voice` stops at once; the audio made so far stays in the cache | 3 | Fix the key or the credit, or the user chooses `build --silent` |
| Outage or too many requests (429, 5xx, no connection) | Three new attempts with growing waits (2, 4, 8 s), then `voice` stops | 3 | Later again (the cache keeps what is made), or `build --silent` |
| Request refused otherwise (another 4xx, or an answer without usable audio) | `voice` stops and names the status | 3 | Report it; later again, or `build --silent` |
| Key lacks `voices_read` (401 `missing_permissions`) | `voice` or `voices` stops when it must look a voice up by name; Bart and a voice ID need no lookup | 3 | Give the key the right `voices_read`, or set the voice ID in `demo_video.voice` (an ID needs no `voices_read`), or remove `demo_video.voice` and use `demo_video.voice_id` |
| Voice name unknown or ambiguous | `voice` stops before spending credits and lists the candidates as `name (kind) — id` | 1 | Set the exact name or the ID in `demo_video.voice` |
| Voice or model no longer exists (404) | `voice` stops and names `demo_video.voice`, `voice_id` and `model_id` in the `[demo_video]` table of `lighthouse.toml` | 3 | Another voice or model; every sentence is made again |
| Model not supported | `voice` refuses a `demo_video.model_id` other than `eleven_v4`, `eleven_v3` or `eleven_multilingual_v2` | 1 | Set one of those three |
| Key file readable by other users | `voice` stops when group or others have any right on `~/.config/lighthouse/elevenlabs.env` (on Windows: a notice, no check) | 1 | `chmod 600` on the file, with the user's permission |
| Key in a written file | `voice` searches everything it wrote for the key, deletes the files that hold it, names them and fails | 1 | Report it to the user: this is a defect of the engine; run `voice` again |
| Sentence too long for its real audio | `voice` checks the subtitle limits against the real duration | 1 | Shorten the sentence; `voice` again makes only that sentence |
| Audio without times per character | Goes on; measures the duration per sentence and spreads the subtitles by length | 0 | None |
| `ffmpeg` or `ffprobe` missing | `record` and `build` stop before recording, with the install command for this system | 3 | Install after permission |
| `ffmpeg` without H.264 (`libx264`) or a filter such as `loudnorm` | `record` and `build` stop before recording and name what is missing | 3 | Install another build after permission |
| Chromium of Playwright missing | Uses an installed Chrome or Edge; the fallback line is in the output and in `report.md` | 0 | Without both, exit 3 with `uvx playwright@<version> install chromium`: run it after permission |
| Environment unreachable | `record` stops; earlier parts stay | 3 | Later again, or deliberately `data: fictional` with a fictional environment |
| Step fails during recording | `record` stops with the step and the reason (action failed, element missing, frame not fully in view, number in no framed element); earlier parts stay | 1 | Fix `record.py` or the application, then `record` again: it continues from the start of that part |
| Stale recording | `build` stops with `draai record --part <key>` for every stale part | 1 | Run that, then `build`. A change in `record.py`, in the steps or durations of a part, or a pack upgrade that changes the engine (a new engine version) makes recordings stale; after such an upgrade the first `build` needs `record` again |
| Voice never run, or a sentence without audio | `build` stops: a half voiced video does not exist | 1 | Run `voice`, or the user chooses `build --silent` |
| Nothing recorded yet | `build` stops | 1 | Run `record` |
| `lighthouse config` gives no value | The command stops: no lighthouse, not inside a lighthouse repo, or a binary too old | 3 | Run from the repository; `lighthouse self-update` after permission |
| A rule of `verify` fails | `verify` names the rule (1–9) and why | 1 | Fix the cause, `build`, `verify` again |
| No place for the viewer page | The result stays local | 0 | Share the folder, or the `.mp4` with the `.srt` files; see [publishing.md](publishing.md) |

## Silent video

`build` makes a silent video in exactly two cases: `voice` recorded the state "silent, no key",
or the user passed `--silent`. In every other case `build` stops when a sentence has no audio,
also when `voice` never ran. As soon as `voice` succeeds with a key, the recorded state is gone.

## Checks the agent does, not the engine

- The framing check compares the element's box with the 1280 × 720 viewport only. An element
  clipped by a scrolling or `overflow: hidden` container still passes: look at the frames.
- A status or a button named in a sentence has no automatic check: frame it, and look.
- Whether a frame is around the right element and covers no text: look at `output/frames/`.
