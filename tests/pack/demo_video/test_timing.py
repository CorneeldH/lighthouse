"""Tests for `timing.py`: the pace of a sentence without a voice."""

import timing


def test_estimate_short_sentence_is_one_second():
    assert timing.estimate_seconds("Hallo wereld") == 1.0
    assert timing.estimate_seconds("") == 1.0


def test_estimate_uses_words_when_they_win():
    text = " ".join(["ja"] * 25)  # 25 words / 2.5 = 10 s; 74 chars / 13 = 5.7 s
    assert timing.estimate_seconds(text) == 10.0


def test_estimate_uses_chars_for_long_words():
    text = " ".join(["onderhoudsovereenkomst"] * 5)  # 5 words / 2.5 = 2 s; 114 chars / 13 = 8.77 s
    assert timing.estimate_seconds(text) == len(text) / 13
    assert timing.estimate_seconds(text) > 5 / 2.5


def test_step_seconds_adds_half_a_second_rest():
    assert timing.REST_SECONDS == 0.5
    assert timing.step_seconds(3.0) == 3.5
