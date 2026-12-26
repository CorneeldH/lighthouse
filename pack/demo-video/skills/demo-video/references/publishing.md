# Publishing

The engine publishes nothing, and neither does this skill on its own initiative. Read this file
only when the user asks to share the video, and then do only what the user asked: no upload, no
commit of `output/`, no PR comment, no hosting set up unasked.

## What there is to share

Everything is in `output/` of the video directory:

| File | For |
|---|---|
| `<name>.mp4` | The video: H.264, AAC when there is a voice, both subtitle tracks inside (Dutch the default) |
| `<name>.srt`, `<name>.en.srt` | Separate subtitles, for a player or a platform that takes them |
| `<name>.vtt`, `<name>.en.vtt` | The same subtitles for a web page |
| `index.html` | The viewer page: title, summary, player and both tracks; the Dutch track is on without a click |
| `poster.jpg` | A still image for a README or a post |
| `frames/` | Start, middle and end, and one image per part; for a PR description |
| `report.md` | Duration, subtitles, voice, fallbacks, hashes and checks |

`<name>` is the name of the video directory. The viewer page needs no external files and works
when opened from disk; served from a web server, it uses the `.vtt` files next to it. Share the
whole `output/` folder (without `frames/` if that is not wanted) to keep the page working.

## Before sharing

- With `data: real`, ask again whether everything on screen may be shared with this audience;
  the first answer was for the recording.
- Share title and summary with the link, in both languages; they are in `report.md`.
- `verify` exits 0 on the result you share. A result built before the last change in
  `story.md` or `record.py` is stale: `verify` says so.

## On GitHub

A video that plays directly in GitHub (an `.mp4` dragged into an issue, a PR or a README) shows
no separate subtitles: GitHub's player loads no `.vtt` or `.srt` file, so the viewer cannot turn
the subtitles on. Subtitles are on by default only on the viewer page. So in a README, put `poster.jpg`
with a link to the viewer page where it is hosted, plus the title and the summary:

```markdown
[![Title of the video](docs/demo/poster.jpg)](https://example.org/demo/index.html)

**Title of the video.** One sentence of summary.
```

Where the viewer page lives (GitHub Pages, a static host, an internal site) is the user's choice;
ask, do not pick one. In a PR description, the three images from `frames/`, the duration and the
number of subtitles are usually enough.

## Without a place for the viewer page

The result stays local. Share the folder as it is, or the `.mp4` with the two `.srt` files: most
desktop players load an `.srt` with the same name as the video.
