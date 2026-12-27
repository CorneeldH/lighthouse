"""Split, check and write subtitles.

The limits are those of the spec: at most 2 lines, 42 characters per line, 17 characters per
second, and a duration of 1 to 7 seconds per cue. A long sentence is spread over more cues,
preferably after a punctuation mark. With per-character times (the ElevenLabs alignment) the
cue times follow the speech; without them (`None` or an empty list) they follow the length of
the text. A sentence is never sped up or cut: when it cannot fit, `fit_reason` says why.

No browser, network or ffmpeg is used here.
"""

import re
from dataclasses import dataclass
from pathlib import Path

MAX_LINES = 2
MAX_LINE_CHARS = 42
MAX_CHARS_PER_SECOND = 17
MIN_SECONDS = 1.0
MAX_SECONDS = 7.0
LIMITS = {
    "lines": MAX_LINES,
    "line_chars": MAX_LINE_CHARS,
    "chars_per_second": MAX_CHARS_PER_SECOND,
    "min_seconds": MIN_SECONDS,
    "max_seconds": MAX_SECONDS,
}

REST_SECONDS = 0.5  # how long a cue may run on after its speech
_EPSILON = 1e-9
_PUNCTUATION = ".,;:!?"
_SEGMENT = re.compile(r"\S.*?(?:[.,;:!?]+(?=\s|$)|$)", re.DOTALL)
_WORD = re.compile(r"\S+")


@dataclass(frozen=True)
class Cue:
    """One subtitle: shown from `start` to `end` seconds; `text` has `\\n` between lines."""

    start: float
    end: float
    text: str


def wrap(text: str) -> list[str] | None:
    """`text` as at most `MAX_LINES` lines of at most `MAX_LINE_CHARS`, or None if it cannot."""
    words = text.split()
    if not words:
        return []
    lines: list[str] = []
    for word in words:
        if len(word) > MAX_LINE_CHARS:
            return None
        if lines and len(lines[-1]) + 1 + len(word) <= MAX_LINE_CHARS:
            lines[-1] += " " + word
        else:
            lines.append(word)
    return lines if len(lines) <= MAX_LINES else None


def violations(cues: list[Cue]) -> list[str]:
    """Every limit a cue breaks and every overlap, as messages naming the cue (from 1)."""
    found: list[str] = []
    previous: Cue | None = None
    for number, cue in enumerate(cues, start=1):
        lines = cue.text.split("\n")
        if len(lines) > MAX_LINES:
            found.append(f"cue {number}: {len(lines)} lines, at most {MAX_LINES}")
        longest = max(len(line) for line in lines)
        if longest > MAX_LINE_CHARS:
            found.append(f"cue {number}: a line of {longest} characters, at most {MAX_LINE_CHARS}")
        duration = cue.end - cue.start
        if duration < MIN_SECONDS - _EPSILON:
            found.append(f"cue {number}: lasts {duration:.2f} s, at least {MIN_SECONDS:g} s")
        elif duration > MAX_SECONDS + _EPSILON:
            found.append(f"cue {number}: lasts {duration:.2f} s, at most {MAX_SECONDS:g} s")
        if duration > 0:
            speed = len(" ".join(lines)) / duration
            if speed > MAX_CHARS_PER_SECOND + _EPSILON:
                found.append(
                    f"cue {number}: {speed:.1f} characters per second, "
                    f"at most {MAX_CHARS_PER_SECOND}"
                )
        if previous is not None and cue.start < previous.end - _EPSILON:
            found.append(f"cue {number}: overlap with cue {number - 1}")
        previous = cue
    return found


def _char_clock(
    length: int, start: float, end: float, char_times: list[tuple[str, float, float]] | None
) -> tuple[list[float], list[float]]:
    """Start and end second of every character: the alignment, or in proportion to length."""
    if char_times and len(char_times) == length:
        return (
            [start + begin for _, begin, _ in char_times],
            [start + stop for _, _, stop in char_times],
        )
    span = end - start
    return (
        [start + span * i / length for i in range(length)],
        [start + span * (i + 1) / length for i in range(length)],
    )


def _units(text: str) -> list[tuple[int, int]]:
    """Ranges of `text` that end at a punctuation mark; the breaks a cue prefers."""
    return [match.span() for match in _SEGMENT.finditer(text)]


def split(
    text: str,
    start: float,
    end: float,
    char_times: list[tuple[str, float, float]] | None,
) -> list[Cue]:
    """Spread `text` over cues between `start` and `end`.

    `char_times` holds `(character, begin, stop)` per character of `text`, in seconds from
    `start`. A list that is empty or does not match the text counts as None. The cues touch:
    each ends where the next begins, and the last ends at `end`.
    """
    text = text.strip()
    if not text:
        return []
    begins, stops = _char_clock(len(text), start, end, char_times)

    def usable(first: int, last: int) -> bool:
        chunk = text[first:last]
        seconds = stops[last - 1] - begins[first]
        return wrap(chunk) is not None and seconds <= MAX_SECONDS

    units: list[tuple[int, int]] = []
    for first, last in _units(text):
        if usable(first, last):
            units.append((first, last))
        else:
            units.extend(
                (first + word.start(), first + word.end())
                for word in _WORD.finditer(text[first:last])
            )

    groups: list[list[tuple[int, int]]] = []
    for unit in units:
        if groups and usable(groups[-1][0][0], unit[1]):
            groups[-1].append(unit)
        else:
            groups.append([unit])
    # A short tail would be gone too fast: take units over from the cue before it.
    while len(groups) > 1 and len(groups[-1]) >= 1:
        tail, before = groups[-1], groups[-2]
        if stops[tail[-1][1] - 1] - begins[tail[0][0]] >= MIN_SECONDS or len(before) < 2:
            break
        moved = before[-1]
        if not usable(moved[0], tail[-1][1]):
            break
        tail.insert(0, before.pop())
    chunks = [(group[0][0], group[-1][1]) for group in groups]

    cues: list[Cue] = []
    for index, (first, last) in enumerate(chunks):
        cue_start = start if index == 0 else begins[first]
        natural = end if index == len(chunks) - 1 else begins[chunks[index + 1][0]]
        cue_end = natural
        speech_end = stops[last - 1]
        if natural - cue_start > MAX_SECONDS and speech_end - cue_start <= MAX_SECONDS:
            # A cue runs on into a pause or the rest, but only by a grace and never past 7 s.
            # Speech that itself lasts over 7 s is not cut: `violations` reports it.
            held = max(speech_end + REST_SECONDS, cue_start + MIN_SECONDS)
            cue_end = min(natural, held, cue_start + MAX_SECONDS)
        lines = wrap(text[first:last]) or [" ".join(text[first:last].split())]
        cues.append(Cue(cue_start, cue_end, "\n".join(lines)))
    return cues


def fit_reason(text: str, seconds: float) -> str | None:
    """Why `text`, spoken in `seconds`, does not fit the subtitle limits; None if it fits.

    This is the `fit_check` of `story.check`.
    """
    found = violations(split(text, 0.0, seconds, None))
    return "; ".join(found) if found else None


def fits(text: str, seconds: float) -> bool:
    """Whether `text`, spoken in `seconds`, can be shown within the subtitle limits."""
    return fit_reason(text, seconds) is None


def _stamp(seconds: float, separator: str) -> str:
    total = round(seconds * 1000)
    hours, rest = divmod(total, 3_600_000)
    minutes, rest = divmod(rest, 60_000)
    secs, millis = divmod(rest, 1000)
    return f"{hours:02d}:{minutes:02d}:{secs:02d}{separator}{millis:03d}"


def write_srt(cues: list[Cue], path: Path) -> None:
    """Write `cues` as SubRip (a comma before the milliseconds)."""
    blocks = [
        f"{number}\n{_stamp(cue.start, ',')} --> {_stamp(cue.end, ',')}\n{cue.text}\n\n"
        for number, cue in enumerate(cues, start=1)
    ]
    Path(path).write_text("".join(blocks), encoding="utf-8")


def write_vtt(cues: list[Cue], path: Path) -> None:
    """Write `cues` as WebVTT (a point before the milliseconds)."""
    blocks = [
        f"{_stamp(cue.start, '.')} --> {_stamp(cue.end, '.')}\n{cue.text}\n\n" for cue in cues
    ]
    Path(path).write_text("WEBVTT\n\n" + "".join(blocks), encoding="utf-8")


_TIMES = re.compile(
    r"^(\d+):(\d{2}):(\d{2})[,.](\d{3})\s+-->\s+(\d+):(\d{2}):(\d{2})[,.](\d{3})"
)


def _seconds(hours: str, minutes: str, secs: str, millis: str) -> float:
    return int(hours) * 3600 + int(minutes) * 60 + int(secs) + int(millis) / 1000


def read_cues(path: Path) -> list[Cue]:
    """The cues of a SubRip or WebVTT file, as `write_srt` and `write_vtt` write them."""
    text = Path(path).read_text(encoding="utf-8").replace("\r\n", "\n")
    cues = []
    for block in re.split(r"\n\s*\n", text):
        lines = block.split("\n")
        for index, line in enumerate(lines):
            found = _TIMES.match(line.strip())
            if found:
                start = _seconds(*found.groups()[:4])
                end = _seconds(*found.groups()[4:])
                body = "\n".join(item for item in lines[index + 1 :] if item.strip())
                cues.append(Cue(start, end, body))
                break
    return cues
