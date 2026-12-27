"""Tests for the `record.py` contract (`recorder.py`), check rule 8 and the `check` command."""

import subprocess
import sys
import textwrap

import pytest
import recorder
import story

SCRIPT = recorder.__file__.replace("recorder.py", "demo_video.py")

HEAD = """---
title: Titel
title_en: Title
summary: Samenvatting.
summary_en: Summary.
type: application
data: fictional
---

## deel: Het deel
"""


def step_text(name, kind=None, frame=None):
    text = f"\n### {name}\nnl: Dit is een zin.\nen: This is a sentence.\n"
    if kind:
        text += f"kind: {kind}\n"
    if frame:
        text += f"frame: {frame} | Label\n"
    return text


def make_story(*steps):
    return story.parse(HEAD + "".join(steps))


def write_record(directory, body):
    path = directory / "record.py"
    path.write_text(textwrap.dedent(body), encoding="utf-8")
    return path


@pytest.fixture(autouse=True)
def _clean_registry():
    recorder.PARTS.clear()
    recorder.STEPS.clear()
    yield
    recorder.PARTS.clear()
    recorder.STEPS.clear()


RECORD = """
    from recorder import part, step


    @part("deel")
    def open_it(stage):
        pass


    @step("s1", frames=["f1"])
    def one(stage):
        return {}
"""


def rule8(compare_result):
    return [(p.rule, p.step) for p in compare_result]


def test_record_loaded_from_outside_engine_dir(tmp_path):
    directory = tmp_path / "Demo video é"
    directory.mkdir()
    path = write_record(directory, RECORD)
    recorder.load_record(path)
    assert set(recorder.PARTS) == {"deel"}
    assert recorder.STEPS["s1"].frames == ["f1"]
    assert sys.modules["video_record"].__file__ == str(path)


def test_load_clears_registries_first(tmp_path):
    recorder.STEPS["old"] = recorder.StepDecl(lambda stage: None, [])
    recorder.load_record(write_record(tmp_path, RECORD))
    assert "old" not in recorder.STEPS


def test_matching_record_has_no_problem(tmp_path):
    recorder.load_record(write_record(tmp_path, RECORD))
    assert recorder.compare(make_story(step_text("s1", frame="f1"))) == []


def test_step_missing_in_record_py(tmp_path):
    recorder.load_record(write_record(tmp_path, RECORD))
    problems = recorder.compare(
        make_story(step_text("s1", frame="f1"), step_text("s2"))
    )
    assert rule8(problems) == [(8, "s2")]


def test_step_missing_in_story(tmp_path):
    recorder.load_record(write_record(tmp_path, RECORD))
    problems = recorder.compare(make_story(step_text("x")))
    assert sorted(rule8(problems), key=str) == [(8, "s1"), (8, "x")]


def test_frame_mismatch(tmp_path):
    recorder.load_record(write_record(tmp_path, RECORD))
    assert rule8(recorder.compare(make_story(step_text("s1")))) == [(8, "s1")]
    assert rule8(recorder.compare(make_story(step_text("s1", frame="other")))) == [
        (8, "s1")
    ]


def test_fault_notice_step_not_required_in_record(tmp_path):
    recorder.load_record(write_record(tmp_path, RECORD))
    notice = step_text("notice", kind="fault-notice")
    assert recorder.compare(make_story(step_text("s1", frame="f1"), notice)) == []


@pytest.mark.parametrize(
    "body",
    [
        "print('hello')",
        "open('x.txt', 'w')",
        "raise RuntimeError('boom')",
        "import socket\nsocket.create_connection(('127.0.0.1', 1))",
        "from recorder import part\nX = part('a')(print)\nvalue = open('y.txt')",
        "from recorder import part\n@part(open('z.txt'))\ndef f(stage): pass",
    ],
)
def test_record_py_executing_at_load_is_reported(tmp_path, monkeypatch, body):
    monkeypatch.chdir(tmp_path)
    path = write_record(tmp_path, body)
    with pytest.raises(recorder.RecordError):
        recorder.load_record(path)
    assert not (tmp_path / "x.txt").exists()
    assert not (tmp_path / "y.txt").exists()
    assert not (tmp_path / "z.txt").exists()


def test_record_py_import_error_is_reported(tmp_path):
    path = write_record(tmp_path, "import no_such_module_anywhere")
    with pytest.raises(recorder.RecordError):
        recorder.load_record(path)


def test_duplicate_step_is_reported(tmp_path):
    body = RECORD + '\n\n@step("s1")\ndef again(stage):\n    pass\n'
    with pytest.raises(recorder.RecordError):
        recorder.load_record(write_record(tmp_path, body))


def run_check(directory):
    return subprocess.run(
        [sys.executable, "-I", "-B", SCRIPT, "check", str(directory)],
        capture_output=True,
        text=True,
        encoding="utf-8",
        check=False,
    )


@pytest.fixture
def video_dir(tmp_path):
    directory = tmp_path / "Mijn demo é video"
    directory.mkdir()
    (directory / "story.md").write_text(
        HEAD + step_text("s1", frame="f1"), encoding="utf-8"
    )
    return directory


def test_check_without_record_py_skips_rule_8(video_dir):
    result = run_check(video_dir)
    assert result.returncode == 0, result.stderr + result.stdout


def test_check_exit_codes(video_dir, tmp_path):
    assert run_check(video_dir).returncode == 0

    write_record(video_dir, RECORD)
    assert run_check(video_dir).returncode == 0

    write_record(video_dir, RECORD.replace('"s1"', '"s9"'))
    bad = run_check(video_dir)
    assert bad.returncode == 1
    assert "regel 8 stap s9:" in bad.stdout
    assert "regel 8 stap s1:" in bad.stdout
    assert "Traceback" not in bad.stderr

    assert run_check(tmp_path / "missing map").returncode == 2

    empty = tmp_path / "leeg"
    empty.mkdir()
    assert run_check(empty).returncode == 3


def test_check_reports_record_py_side_effect_without_traceback(video_dir):
    write_record(video_dir, "print('hi')")
    result = run_check(video_dir)
    assert result.returncode == 1
    assert "Traceback" not in result.stderr
    assert "record.py" in result.stdout


def test_check_unreadable_story_is_exit_1_without_traceback(video_dir):
    (video_dir / "story.md").write_text("no frontmatter here\n", encoding="utf-8")
    result = run_check(video_dir)
    assert result.returncode == 1
    assert "Traceback" not in result.stderr


def test_check_applies_rule_7_to_a_too_long_sentence(video_dir):
    long = "woord " * 80
    (video_dir / "story.md").write_text(
        HEAD + f"\n### s1\nnl: {long}\nen: Short.\nno_frame: geen\n", encoding="utf-8"
    )
    result = run_check(video_dir)
    assert result.returncode == 1
    assert "regel 7 stap s1:" in result.stdout
