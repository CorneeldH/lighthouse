# Accessibility

What the video needs to be followed without sound, without sight, or by a slow reader, and who
takes care of it: the engine (checked, nothing to do) or you (judged per video).

| Requirement | Engine | You |
|---|---|---|
| Important image information is also spoken | — | Read each step without looking at the image; add to the sentence or add `visual` |
| Subtitles in Dutch and English, never burnt in | Separate tracks, Dutch the default; `check` demands `nl` and `en` | Translate, do not summarise |
| Readable text on screen | Engine text at least 24 px at 1280 × 720, contrast at least 4.5:1 | Zoom the application if its own text is small |
| Text on screen long enough | A frame label or engine image stays at least as long as its sentence | — |
| Sound without noise, good tempo | The voice only, no music; one loudness correction to -16 LUFS; at most 17 characters a second | — |
| Description of strongly visual content | `visual` becomes its own subtitle in square brackets, and the step gets longer | Required when the sentence only points at the image |
| Title and summary when shared | Required in `story.md`; on the viewer page and in `report.md` | Put both next to the link when sharing |
| AI label | The EU icon with "Gemaakt met AI" top right on every frame, also in a silent video <!-- lighthouse: allow-language — the label text --> | — |
| Platform diagram without sight | A fixed sentence names the components; each part names the next one | — |

## Subtitle limits

| Limit per subtitle | Value |
|---|---|
| Lines | at most 2 |
| Characters a line | at most 42 |
| Characters a second | at most 17 |
| Duration | 1 to 7 seconds |

A longer sentence is spread over more subtitles, preferably after a punctuation mark. With a
voice, the times follow the audio's times per character; without them, the subtitles are spread
by length. The English subtitles use the time slot of the Dutch sentence and meet the same limits.

## Screen layout

The engine keeps the top right (AI label) and the bottom 110 pixels (subtitles) free in its own
images. In the application, keep important content out of those areas too: scroll or resize so
the framed element is in the middle of the page. With `data: fictional`, the badge
"Fictieve gegevens" sits top left for the whole video. <!-- lighthouse: allow-language — the badge text -->
