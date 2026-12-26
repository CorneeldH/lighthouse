"""Unit test for the evidence summary, independent of ffmpeg."""

from tests.pack.demo_video import evidence


def test_summary_counts_cues_and_formats_duration():
    text = evidence.summary(3, 83.4)
    assert "duur: 1:23 (83.4 s)" in text.splitlines()
    assert "ondertitels: 3" in text.splitlines()
