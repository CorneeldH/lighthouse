"""The viewing page `index.html` and the report `report.md` in `output/`.

The page plays the video with both subtitle tracks, Dutch as `<track default>`, and needs no
file from elsewhere. Chrome refuses a subtitle file when the page is opened straight from disk,
so the page also holds the texts itself and adds them with JavaScript in that case.

The report names the duration, the number of subtitles, the voice, every fallback used, the
hashes and the checks; `build` writes it, `verify` fills in the checks.
"""

import html
import json
from pathlib import Path
from urllib.parse import quote

from captions import Cue
from story import Story

PAGE = "index.html"
REPORT = "report.md"
CHECKS_HEADING = "## Controles"
NOT_CHECKED = "Nog niet gekeurd: draai `verify`."

_STYLE = """
:root { color-scheme: light dark; --bg: #ffffff; --fg: #1a1a1a; --muted: #555555; }
@media (prefers-color-scheme: dark) { :root { --bg: #111418; --fg: #f2f2f2; --muted: #b8b8b8; } }
body { margin: 0; background: var(--bg); color: var(--fg); font: 18px/1.5 system-ui, sans-serif; }
main { max-width: 1280px; margin: 0 auto; padding: 24px 16px; }
h1 { font-size: 1.8rem; margin: 0 0 8px; }
p { margin: 0 0 12px; }
.en { color: var(--muted); }
video { display: block; width: 100%; height: auto; margin-top: 16px; background: #000; }
"""

# Only from disk: the <track> files are refused there, so the embedded texts take their place.
_SCRIPT = """
(function () {
  if (location.protocol === "file:") { useEmbeddedTexts(); }

  function useEmbeddedTexts() {
    var video = document.getElementById("video");
    var texts = JSON.parse(document.getElementById("cues").textContent);
    Array.prototype.slice.call(video.querySelectorAll("track")).forEach(function (track) {
      track.remove();
    });
    [["nl", "Nederlands", "showing"], ["en", "English", "disabled"]].forEach(function (entry) {
      var track = video.addTextTrack("subtitles", entry[1], entry[0]);
      texts[entry[0]].forEach(function (cue) {
        track.addCue(new VTTCue(cue[0], cue[1], cue[2]));
      });
      track.mode = entry[2];
    });
  }
})();
"""


def _embedded(cues_nl: list[Cue], cues_en: list[Cue]) -> str:
    data = {
        language: [[cue.start, cue.end, cue.text] for cue in cues]
        for language, cues in (("nl", cues_nl), ("en", cues_en))
    }
    # `<` as an escape, so no text can end the script element.
    return json.dumps(data, ensure_ascii=False).replace("<", "\\u003c")


def write_index(
    story: Story, outdir: Path, name: str, cues_nl: list[Cue], cues_en: list[Cue]
) -> Path:
    """Write `index.html` for `<name>.mp4` and its subtitle files in `outdir`; return its path."""
    escape = html.escape
    url = quote(name)
    text = f"""<!doctype html>
<html lang="nl">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>{escape(story.title)}</title>
<style>{_STYLE}</style>
</head>
<body>
<main>
<h1>{escape(story.title)}</h1>
<p>{escape(story.summary)}</p>
<p class="en" lang="en"><strong>{escape(story.title_en)}</strong>. {escape(story.summary_en)}</p>
<video id="video" controls preload="metadata" poster="poster.jpg" src="{url}.mp4">
<track kind="subtitles" srclang="nl" label="Nederlands" src="{url}.vtt" default>
<track kind="subtitles" srclang="en" label="English" src="{url}.en.vtt">
</video>
</main>
<script type="application/json" id="cues">{_embedded(cues_nl, cues_en)}</script>
<script>{_SCRIPT}</script>
</body>
</html>
"""
    path = Path(outdir) / PAGE
    path.write_text(text, encoding="utf-8")
    return path


def _seconds(value: float) -> str:
    return f"{value:.1f}".replace(".", ",") + " s"


def _cell(value: str) -> str:
    """A table cell: one line, and a `|` that does not end the cell."""
    return " ".join(value.split()).replace("|", "\\|")


def write_report(  # noqa: PLR0913
    outdir: Path,
    *,
    story: Story,
    duration: float,
    cues_nl: list[Cue],
    cues_en: list[Cue],
    voice: str,
    fallbacks: list[str],
    hashes: dict,
    checks: list[str] | None = None,
) -> Path:
    """Write `report.md` in `outdir`; `checks` None means `verify` has not run yet.

    Title and summary, in both languages, go with the video when it is shared.
    """
    rows = [
        ("Samenvatting", story.summary),
        ("Title", story.title_en),
        ("Summary", story.summary_en),
        ("Duur", _seconds(duration)),
        ("Ondertitels", f"{len(cues_nl)} Nederlands, {len(cues_en)} Engels"),
        ("Stem", voice),
        ("Terugval", "; ".join(fallbacks) if fallbacks else "geen"),
        ("Hash van het resultaat", f"`{hashes['output']}`" if hashes.get("output") else "onbekend"),
        (
            "Versie van de motor",
            f"`{hashes['engine_version']}`" if hashes.get("engine_version") else "onbekend",
        ),
    ]
    table = "| | |\n|---|---|\n" + "".join(f"| {key} | {_cell(value)} |\n" for key, value in rows)
    text = f"# Rapport: {story.title}\n\n{table}\n{_checks_section(checks)}"
    path = Path(outdir) / REPORT
    path.write_text(text, encoding="utf-8")
    return path


def _checks_section(checks: list[str] | None) -> str:
    body = NOT_CHECKED if checks is None else "\n".join(f"- {line}" for line in checks)
    return f"{CHECKS_HEADING}\n\n{body}\n"


def write_checks(outdir: Path, checks: list[str]) -> None:
    """Replace the checks in `report.md` with `checks`; without a report nothing is written."""
    path = Path(outdir) / REPORT
    if not path.is_file():
        return
    text = path.read_text(encoding="utf-8")
    head, _, _ = text.partition(CHECKS_HEADING)
    path.write_text(head + _checks_section(checks), encoding="utf-8")
