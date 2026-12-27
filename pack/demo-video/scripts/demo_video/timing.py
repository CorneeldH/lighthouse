"""Duration of a sentence without a voice.

A sentence lasts its number of words divided by 2.5, or its number of characters divided by 13
when that is longer, so a sentence of long words is not judged too short. The minimum is one
second. After each sentence comes half a second of rest.
"""

WORDS_PER_SECOND = 2.5
CHARS_PER_SECOND = 13
MIN_SECONDS = 1.0
REST_SECONDS = 0.5


def estimate_seconds(text: str) -> float:
    """Estimated spoken duration of `text` in seconds, at least `MIN_SECONDS`."""
    text = text.strip()
    by_words = len(text.split()) / WORDS_PER_SECOND
    by_chars = len(text) / CHARS_PER_SECOND
    return max(by_words, by_chars, MIN_SECONDS)


def step_seconds(spoken: float) -> float:
    """Length of a step: the spoken sentence plus the rest after it."""
    return spoken + REST_SECONDS
