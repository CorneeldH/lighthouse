"""Tests for `captions.py`: limits, splitting, fit check and the SRT/VTT writers."""

import captions
import story
from captions import Cue

SENTENCE = (
    "Dit is een eerste deel van de zin, dat een eigen ondertitel krijgt. "
    "Daarna volgt een tweede deel, en daarna een derde deel, om te verdelen."
)


def one(text, start=0.0, end=3.0):
    return [Cue(start, end, text)]


# Limit: lines (at most 2).
def test_two_lines_accepted():
    assert captions.violations(one("aaa\nbbb")) == []


def test_three_lines_rejected():
    assert len(captions.violations(one("aaa\nbbb\nccc", end=5.0))) == 1


# Limit: characters per line (at most 42).
def test_line_of_42_chars_accepted():
    assert captions.violations(one("a" * 42, end=3.0)) == []


def test_line_of_43_chars_rejected():
    assert len(captions.violations(one("a" * 43, end=3.0))) == 1


# Limit: characters per second (at most 17).
def test_17_chars_per_second_accepted():
    assert captions.violations(one("a" * 17, end=1.0)) == []


def test_18_chars_per_second_rejected():
    assert len(captions.violations(one("a" * 18, end=1.0))) == 1


def test_newline_counts_as_one_char_for_speed():
    # "aaaaaaaa\nbbbbbbbb" is 17 characters including the line break.
    assert captions.violations(one("a" * 8 + "\n" + "b" * 8, end=1.0)) == []


# Limit: duration (1 to 7 seconds).
def test_duration_of_1_second_accepted():
    assert captions.violations(one("Ja.", end=1.0)) == []


def test_duration_under_1_second_rejected():
    assert len(captions.violations(one("Ja.", end=0.999))) == 1


def test_duration_of_7_seconds_accepted():
    assert captions.violations(one("Ja.", end=7.0)) == []


def test_duration_over_7_seconds_rejected():
    assert len(captions.violations(one("Ja.", end=7.001))) == 1


def test_violation_names_the_cue_and_the_limit():
    messages = captions.violations([Cue(0, 3, "ok"), Cue(3, 6, "a" * 43)])
    assert len(messages) == 1
    assert "cue 2" in messages[0]
    assert "42" in messages[0]


def test_overlap_rejected_and_touching_accepted():
    assert captions.violations([Cue(0, 2, "a"), Cue(2, 4, "b")]) == []
    messages = captions.violations([Cue(0, 2.1, "a"), Cue(2, 4, "b")])
    assert len(messages) == 1
    assert "overlap" in messages[0]


# Splitting.
def test_short_sentence_is_one_cue_with_the_whole_interval():
    cues = captions.split("Dit is kort.", 2.0, 4.0, None)
    assert cues == [Cue(2.0, 4.0, "Dit is kort.")]


def test_long_sentence_split_after_punctuation():
    cues = captions.split(SENTENCE, 0.0, 10.0, None)
    assert len(cues) > 1
    assert captions.violations(cues) == []
    assert cues[0].text.replace("\n", " ").endswith("ondertitel krijgt.")
    for cue in cues[:-1]:
        assert cue.text.rstrip()[-1] in ".,;:!?"


def test_split_covers_the_interval_without_gaps_or_overlap():
    cues = captions.split(SENTENCE, 1.0, 11.0, None)
    assert cues[0].start == 1.0
    assert cues[-1].end == 11.0
    for before, after in zip(cues, cues[1:], strict=False):
        assert before.end == after.start


def test_split_keeps_all_words_in_order():
    cues = captions.split(SENTENCE, 0.0, 10.0, None)
    assert " ".join(c.text.replace("\n", " ") for c in cues) == SENTENCE


def test_long_text_without_punctuation_splits_between_words():
    text = " ".join(["woord"] * 30)
    cues = captions.split(text, 0.0, 12.0, None)
    assert len(cues) > 1
    assert captions.violations(cues) == []


def test_two_line_wrap_for_text_over_42_chars():
    text = "Dit is een zin die langer is dan tweeënveertig tekens."
    cues = captions.split(text, 0.0, 4.0, None)
    assert len(cues) == 1
    assert cues[0].text.count("\n") == 1
    assert max(len(line) for line in cues[0].text.split("\n")) <= 42


def test_split_without_alignment_proportional():
    long_text = ("a" * 40 + ". ") + ("b" * 40 + ". ") + ("c" * 40 + ".")
    cues = captions.split(long_text, 0.0, 12.3, None)
    assert [c.text for c in cues] == ["a" * 40 + ".", "b" * 40 + ".", "c" * 40 + "."]
    third = 12.3 / 3
    assert abs(cues[1].start - third * 1) < 0.1
    assert abs(cues[2].start - third * 2) < 0.1


def test_split_with_char_times_follows_alignment():
    first, second = "a" * 40 + ".", "b" * 40 + "."
    text = first + " " + second
    # The first part is spoken in 1 s, a pause, the second part starts at 6.5 s.
    times = []
    for i, char in enumerate(text):
        if i <= len(first):
            times.append((char, i * 0.02, i * 0.02 + 0.02))
        else:
            offset = 6.5 + (i - len(first) - 1) * 0.02
            times.append((char, offset, offset + 0.02))
    cues = captions.split(text, 10.0, 17.5, times)
    assert [c.text for c in cues] == [first, second]
    assert cues[0].start == 10.0
    assert abs(cues[1].start - 16.5) < 1e-6
    assert cues[1].end == 17.5


def test_unusable_alignment_falls_back_to_proportional():
    text = "a" * 40 + ". " + "b" * 40 + "."
    expected = captions.split(text, 0.0, 6.0, None)
    assert captions.split(text, 0.0, 6.0, [("a", 0.0, 0.1)]) == expected


def test_empty_alignment_list_same_as_none():
    assert captions.split(SENTENCE, 0.0, 10.0, []) == captions.split(SENTENCE, 0.0, 10.0, None)


def test_empty_text_gives_no_cues():
    assert captions.split("  ", 0.0, 2.0, None) == []


def test_en_uses_nl_window():
    # The English text takes the interval of the Dutch sentence and obeys the same limits.
    nl = captions.split("Dit is een zin.", 3.0, 6.0, None)
    en = captions.split("This is a sentence.", nl[0].start, nl[-1].end, None)
    assert (en[0].start, en[-1].end) == (3.0, 6.0)
    assert captions.violations(en) == []


# Fit check.
def test_fits_boundary_on_speed():
    assert captions.fits("a" * 34, 2.0) is True
    assert captions.fits("a" * 35, 2.0) is False


def test_fits_boundary_on_line_length():
    assert captions.fits("a" * 42, 3.0) is True
    assert captions.fits("a" * 43, 3.0) is False


def test_fits_boundary_on_duration():
    assert captions.fits("Hallo", 1.0) is True
    assert captions.fits("Hallo", 0.9) is False
    assert captions.fits("Hallo", 7.0) is True
    assert captions.fits("Hallo", 7.1) is False


def test_fits_long_sentence_when_it_can_be_split():
    assert captions.fits(SENTENCE, 12.0) is True


def test_fit_reason_is_none_or_a_message():
    assert captions.fit_reason("Dit is kort.", 2.0) is None
    reason = captions.fit_reason("a" * 43, 3.0)
    assert isinstance(reason, str)
    assert "42" in reason


def test_fit_reason_is_the_fit_check_of_story_check():
    text = (
        "---\ntitle: T\ntitle_en: T\nsummary: S.\nsummary_en: S.\ntype: application\n"
        "data: fictional\n---\n\n## d: Deel\n\n### s1\nnl: Kort.\nen: " + "a" * 43 + "\n"
    )
    problems = story.check(story.parse(text), {"s1": 3.0}, fit_check=captions.fit_reason)
    assert [(p.rule, p.step) for p in problems] == [(7, "s1")]


# Writers.
def test_srt_and_vtt_format(tmp_path):
    cues = [Cue(0.0, 1.5, "Eerste"), Cue(3661.25, 3662.0, "Twee\nregels")]
    srt, vtt = tmp_path / "a.srt", tmp_path / "a.vtt"
    captions.write_srt(cues, srt)
    captions.write_vtt(cues, vtt)
    assert srt.read_text(encoding="utf-8") == (
        "1\n00:00:00,000 --> 00:00:01,500\nEerste\n\n"
        "2\n01:01:01,250 --> 01:01:02,000\nTwee\nregels\n\n"
    )
    assert vtt.read_text(encoding="utf-8") == (
        "WEBVTT\n\n00:00:00.000 --> 00:00:01.500\nEerste\n\n"
        "01:01:01.250 --> 01:01:02.000\nTwee\nregels\n\n"
    )


def test_timestamp_rounds_to_milliseconds(tmp_path):
    path = tmp_path / "a.srt"
    captions.write_srt([Cue(0.0004, 1.9996, "x")], path)
    assert "00:00:00,000 --> 00:00:02,000" in path.read_text(encoding="utf-8")


# A cue runs on into a pause or rest, but never past 7 s.
def _timed(text, spans):
    """Per-character times from `[(first, last, begin, stop)]` index ranges, linear inside."""
    times = [None] * len(text)
    for first, last, begin, stop in spans:
        step = (stop - begin) / (last - first)
        for i in range(first, last):
            times[i] = (text[i], begin + (i - first) * step, begin + (i - first + 1) * step)
    return times


def test_long_pause_does_not_stretch_a_cue_over_7_seconds():
    first, second = "a" * 40 + ".", "b" * 40 + "."
    text = first + " " + second
    times = _timed(text, [(0, 41, 0.0, 2.0), (41, 42, 2.0, 2.0 + 1e-6), (42, 83, 20.0, 22.0)])
    cues = captions.split(text, 0.0, 23.0, times)
    assert [c.text for c in cues] == [first, second]
    assert cues[0].end == 2.5  # speech end plus the half second of rest
    assert cues[1].start == 20.0
    assert cues[1].end == 23.0
    assert captions.violations(cues) == []


def test_long_trailing_rest_does_not_stretch_the_last_cue():
    text = "a" * 40 + "."
    times = _timed(text, [(0, 41, 0.0, 2.0)])
    cues = captions.split(text, 0.0, 12.0, times)
    assert cues == [Cue(0.0, 2.5, text)]


def test_last_cue_reaches_end_when_within_7_seconds():
    assert captions.split("Dit is kort.", 0.0, 7.0, None)[-1].end == 7.0


def test_single_unit_over_7_seconds_is_emitted_and_reported():
    cues = captions.split("Hallo", 0.0, 8.0, None)
    assert cues == [Cue(0.0, 8.0, "Hallo")]
    assert len(captions.violations(cues)) == 1


def test_short_tail_takes_units_from_the_cue_before():
    text = " ".join(["woord"] * 30)
    cues = captions.split(text, 0.0, 12.0, None)
    assert all(c.end - c.start >= 1.0 - 1e-9 for c in cues)
    assert len(cues[-1].text.replace("\n", " ").split()) > 2
