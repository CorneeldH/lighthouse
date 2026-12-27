"""The images the engine makes itself: title, overview, fault notice, final image.

Every image is HTML rendered to a 1280 by 720 PNG with Chromium. The text is at least
`MIN_FONT_PX` pixels with a contrast of at least 4.5 to 1. The engine images keep the top right
free for the AI label (`SAFE_RIGHT` by `SAFE_TOP`) and the bottom `SAFE_BOTTOM` pixels free for
the subtitles; the montage lays the label over the whole video.

Playwright is imported by the caller: `render_png` takes an open browser. The HTML builders and
the fixed sentences need no browser.
"""

import html
import json
import time
from pathlib import Path

from story import Step, Story

WIDTH = 1280
HEIGHT = 720
MIN_FONT_PX = 24
SAFE_BOTTOM = 110
# The AI label sits top right: its size, and the corner engine images must keep free.
LABEL_W = 340
LABEL_H = 72
SAFE_RIGHT = 380
SAFE_TOP = 100
LABEL_SVG = Path(__file__).resolve().parent / "assets" / "eu-ai-label.svg"

# Start and end (time.monotonic) of every cut wait, per part key. `recorder` sets CURRENT_PART.
CUTS: dict[str, list[tuple[float, float]]] = {}
CURRENT_PART: list[str | None] = [None]

LANGUAGES = ("nl", "en")

_TEXT = {
    "nl": {
        "total": "Totale duur",
        "fault": "Let op: hier gaat iets mis",
        "minute": ("minuut", "minuten"),
        "second": ("seconde", "seconden"),
        "first": "In deze video zie je {names}.",
        "and": "en",
        "part": "Dit deel gaat over {name}. Daarna volgt {next}.",
        "last_part": "Dit deel gaat over {name}. Dit is het laatste onderdeel.",
        "final": "Dit is het einde van de demo.",
        "spoken_total": "Dit is het einde van de demo. In werkelijkheid duurde alles samen {duration}.",
    },
    "en": {
        "total": "Total duration",
        "fault": "Attention: something goes wrong here",
        "minute": ("minute", "minutes"),
        "second": ("second", "seconds"),
        "first": "This video shows {names}.",
        "and": "and",
        "part": "This part covers {name}. Next comes {next}.",
        "last_part": "This part covers {name}. This is the last part.",
        "final": "This is the end of the demo.",
        "spoken_total": "This is the end of the demo. In real time, it all took {duration}.",
    },
}

# Colours: every text colour is declared next to its own background, so a test can pair them.
_NAVY = "#0b1f3a"
_YELLOW = "#ffd23f"
_WHITE = "#ffffff"

_BASE_CSS = f"""
html {{ margin: 0; background: {_NAVY}; color: {_WHITE}; }}
body {{ margin: 0; width: {WIDTH}px; height: {HEIGHT}px; box-sizing: border-box; overflow: hidden;
  padding: {SAFE_TOP + 20}px 60px {SAFE_BOTTOM + 20}px 60px; display: flex; flex-direction: column;
  justify-content: center; font-family: Helvetica, Arial, sans-serif; font-size: 28px;
  background: {_NAVY}; color: {_WHITE}; }}
h1 {{ margin: 0 0 24px 0; font-size: 56px; line-height: 1.15; background: {_NAVY}; color: {_WHITE}; }}
p {{ margin: 0; font-size: 30px; line-height: 1.35; background: {_NAVY}; color: #dbe7f5; }}
ul.dv-overview {{ list-style: none; margin: 0; padding: 0; display: flex; align-items: stretch;
  font-size: 28px; background: {_NAVY}; color: {_WHITE}; }}
li.dv-node {{ flex: 1 1 0; min-width: 0; padding: 18px 4px; border-radius: 12px; text-align: center;
  overflow-wrap: break-word; font-size: 28px; background: #1d3b66; color: {_WHITE}; }}
li.dv-node.dv-current {{ background: {_YELLOW}; color: {_NAVY}; }}
li.dv-arrow {{ flex: 0 0 40px; align-self: center; text-align: center; font-size: 40px;
  background: {_NAVY}; color: {_YELLOW}; }}
.dv-label {{ display: block; font-weight: 700; font-size: 26px; }}
.dv-tool {{ display: block; font-size: 24px; }}
.dv-total {{ margin-top: 40px; font-size: 32px; font-weight: 700; background: {_NAVY}; color: {_YELLOW}; }}
.dv-fault {{ align-self: flex-start; margin: 0 0 28px 0; padding: 10px 20px; border-radius: 10px;
  font-size: 36px; font-weight: 700; background: {_YELLOW}; color: {_NAVY}; }}
"""

# "Fictieve gegevens" top left for the whole video; inject it into every page that is recorded.
fictional_badge_css = f"""
body::before {{ content: "Fictieve gegevens"; position: fixed; left: 16px; top: 16px;
  z-index: 2147483647; padding: 4px 14px; border-radius: 8px; font-family: Helvetica, Arial, sans-serif;
  font-size: {MIN_FONT_PX}px; font-weight: 700; background: {_NAVY}; color: {_WHITE}; pointer-events: none; }}
"""


def contrast_ratio(fg: str, bg: str) -> float:
    """WCAG contrast ratio of two `#rrggbb` colours, from 1 to 21."""

    def luminance(colour: str) -> float:
        channels = []
        for i in (1, 3, 5):
            value = int(colour[i : i + 2], 16) / 255
            channels.append(value / 12.92 if value <= 0.03928 else ((value + 0.055) / 1.055) ** 2.4)  # noqa: PLR2004
        return 0.2126 * channels[0] + 0.7152 * channels[1] + 0.0722 * channels[2]

    light, dark = sorted((luminance(fg), luminance(bg)), reverse=True)
    return (light + 0.05) / (dark + 0.05)


def _words(language: str) -> dict:
    if language not in _TEXT:
        msg = f"language must be one of {LANGUAGES}, not {language!r}"
        raise ValueError(msg)
    return _TEXT[language]


def _page(body: str, language: str) -> str:
    return (
        f'<!doctype html>\n<html lang="{language}"><head><meta charset="utf-8">'
        f"<style>{_BASE_CSS}</style></head><body>{body}</body></html>"
    )


def duration_text(seconds: float, language: str) -> str:
    """`7 minuten`, or `45 seconden` below one minute."""
    words = _words(language)
    if seconds < 60:  # noqa: PLR2004
        count = max(1, round(seconds))
        word = words["second"][0 if count == 1 else 1]
    else:
        count = round(seconds / 60)
        word = words["minute"][0 if count == 1 else 1]
    return f"{count} {word}"


def title_html(story: Story, language: str = "nl") -> str:
    """The title image: title and summary."""
    title = story.title_en if language == "en" else story.title
    summary = story.summary_en if language == "en" else story.summary
    body = f"<h1>{html.escape(title)}</h1><p>{html.escape(summary)}</p>"
    return _page(body, language)


def overview_html(
    story: Story,
    current: str | None,
    total_seconds: float | None,
    language: str = "nl",
) -> str:
    """The overview: the components in video order with arrows, `current` marked.

    `total_seconds` is shown only when it is given (cut wait time, platform demos).
    """
    items = []
    for node in story.overview or []:
        if items:
            items.append('<li class="dv-arrow" aria-hidden="true">→</li>')
        is_current = node.key == current
        css = "dv-node dv-current" if is_current else "dv-node"
        mark = ' aria-current="step"' if is_current else ""
        tool = f'<span class="dv-tool">{html.escape(node.tool)}</span>' if node.tool else ""
        items.append(
            f'<li class="{css}"{mark}><span class="dv-label">{html.escape(node.label)}</span>{tool}</li>'
        )
    body = f'<ul class="dv-overview">{"".join(items)}</ul>'
    if total_seconds is not None:
        words = _words(language)
        body += (
            f'<div class="dv-total">{words["total"]}: {html.escape(duration_text(total_seconds, language))}</div>'
        )
    return _page(body, language)


def fault_notice_html(step: Step, language: str = "nl") -> str:
    """The image before a step that shows a fault: a notice and the sentence of the step."""
    words = _words(language)
    sentence = step.en if language == "en" else step.nl
    body = f'<div class="dv-fault">{words["fault"]}</div><p>{html.escape(sentence)}</p>'
    return _page(body, language)


def final_html(total_seconds: float, language: str = "nl") -> str:
    """The final image with the real total duration."""
    words = _words(language)
    body = (
        f"<h1>{words['final']}</h1>"
        f'<div class="dv-total">{words["total"]}: {html.escape(duration_text(total_seconds, language))}</div>'
    )
    return _page(body, language)


def final_sentence(total_seconds: float, language: str) -> str:
    """The spoken sentence of the final image: the real total duration."""
    words = _words(language)
    return words["spoken_total"].format(duration=duration_text(total_seconds, language))


def moment_html(text: str, language: str = "nl") -> str:
    """A transparent overlay with the moment of a step after a cut, bottom left.

    It sits just above the `SAFE_BOTTOM` pixels of the subtitles; the montage lays it over the
    recording of that step.
    """
    css = (
        f"html, body {{ margin: 0; width: {WIDTH}px; height: {HEIGHT}px; background: transparent; }}"
        f" .dv-moment {{ position: fixed; left: 16px; bottom: {SAFE_BOTTOM + 10}px; padding: 4px 14px;"
        f" border-radius: 8px; font-family: Helvetica, Arial, sans-serif; font-size: {MIN_FONT_PX}px;"
        f" font-weight: 700; background: {_NAVY}; color: {_WHITE}; }}"
    )
    return (
        f'<!doctype html>\n<html lang="{language}"><head><meta charset="utf-8"><style>{css}</style>'
        f'</head><body><div class="dv-moment">{html.escape(text)}</div></body></html>'
    )


def _names(story: Story) -> dict[str, str]:
    labels = {node.key: node.label for node in story.overview or []}
    return {part.key: labels.get(part.key, part.title) for part in story.parts}


def overview_sentences(story: Story, language: str) -> tuple[str, dict[str, str]]:
    """Fixed spoken sentences: all components in order, and per part the part and the next.

    Returns the sentence for the first overview and a sentence per part key. None has a figure,
    so none needs a frame.
    """
    words = _words(language)
    labels = [node.label for node in story.overview or []]
    if len(labels) > 1:
        names = f"{', '.join(labels[:-1])} {words['and']} {labels[-1]}"
    else:
        names = "".join(labels)
    first = words["first"].format(names=names)
    part_names = _names(story)
    keys = list(part_names)
    per_part = {}
    for i, key in enumerate(keys):
        if i + 1 < len(keys):
            per_part[key] = words["part"].format(name=part_names[key], next=part_names[keys[i + 1]])
        else:
            per_part[key] = words["last_part"].format(name=part_names[key])
    return first, per_part


def frame_overlay_js(label: str) -> str:
    """A JS function `(el) => ...` that draws a frame round `el` with `label` next to it.

    The label sits above the frame; it moves left when that would put it in the corner the AI
    label needs.
    """
    return f"""(el) => {{
  const r = el.getBoundingClientRect();
  const frame = document.createElement("div");
  frame.className = "dv-frame";
  frame.style.cssText = "position:fixed;box-sizing:border-box;border:4px solid {_YELLOW};border-radius:8px;z-index:2147483646;pointer-events:none";
  frame.style.left = (r.left - 6) + "px";
  frame.style.top = (r.top - 6) + "px";
  frame.style.width = (r.width + 12) + "px";
  frame.style.height = (r.height + 12) + "px";
  const tag = document.createElement("div");
  tag.className = "dv-frame-label";
  tag.textContent = {json.dumps(label)};
  tag.style.cssText = "position:fixed;z-index:2147483647;padding:2px 10px;border-radius:6px;font-family:Helvetica,Arial,sans-serif;font-size:{MIN_FONT_PX}px;font-weight:700;background:{_YELLOW};color:{_NAVY};pointer-events:none;white-space:nowrap";
  document.body.append(frame, tag);
  const t = tag.getBoundingClientRect();
  let left = Math.max(8, Math.min(r.left, {WIDTH} - t.width - 8));
  const top = Math.max(8, r.top - t.height - 10);
  if (top < {SAFE_TOP} && left + t.width > {WIDTH - SAFE_RIGHT}) {{
    left = Math.max(8, {WIDTH - SAFE_RIGHT} - t.width - 8);
  }}
  tag.style.left = left + "px";
  tag.style.top = top + "px";
}}"""


def set_part(key: str | None) -> None:
    """Tell `wait_cut` which part is recorded."""
    CURRENT_PART[0] = key


def wait_cut(page, seconds: float, part: str | None = None) -> None:  # noqa: ANN001
    """Wait without being part of the video and keep its start and end time for the part."""
    key = part or CURRENT_PART[0] or ""
    start = time.monotonic()
    page.wait_for_timeout(seconds * 1000)
    CUTS.setdefault(key, []).append((start, time.monotonic()))


def render_png(html_text: str, out: Path, browser, *, transparent: bool = False) -> None:  # noqa: ANN001
    """Render `html_text` to a 1280 by 720 PNG with an open Chromium `browser`.

    `transparent` keeps the alpha channel, for an overlay such as `moment_html`.
    """
    page = browser.new_page(viewport={"width": WIDTH, "height": HEIGHT})
    try:
        page.set_content(html_text)
        page.screenshot(path=str(out), omit_background=transparent)
    finally:
        page.close()


def render_label_png(out: Path, browser) -> None:  # noqa: ANN001
    """Render the AI label (`eu-ai-label.svg`) once to a PNG for the montage."""
    svg = LABEL_SVG.read_text(encoding="utf-8")
    page = browser.new_page(viewport={"width": LABEL_W, "height": LABEL_H})
    try:
        page.set_content(
            f"<!doctype html><style>html,body{{margin:0;background:transparent}}svg{{display:block}}</style>{svg}"
        )
        page.screenshot(path=str(out), omit_background=True)
    finally:
        page.close()
