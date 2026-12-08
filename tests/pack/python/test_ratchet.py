"""The quality ratchet: baseline validation, the comparator and the diff-coverage
arithmetic.

From the source repository's `test_quality_ratchet.py:1-1198`; the nightly cases are in
`test_ratchet_nightly.py`. Left out there: `test_the_selected_rules_match_pyproject`,
`test_the_repo_baseline_loads_and_matches_the_rules` and
`test_the_baseline_has_no_zero_rules` (they read the source repository's own
`pyproject.toml` and `quality-baseline.toml`). The tests that read its tree use a
fixture repository (`ROOT`) here.
"""

import atexit
import json
import os
import re
import shutil
import subprocess
import sys
import tempfile
from pathlib import Path

import pytest

# The scripts of pack/python are no installed package; `quality` imports from here.
_SCRIPTS = Path(__file__).resolve().parents[3] / "pack" / "python" / "scripts"
if str(_SCRIPTS) not in sys.path:
    sys.path.insert(0, str(_SCRIPTS))

from quality import (
    baseline as bl,
)

# A fixture repository with the files the source repository's tests read from its own
# tree: the two pins and the directory the exclude in GOOD points at.
ROOT = Path(tempfile.mkdtemp(prefix="ratchet-root-"))
atexit.register(shutil.rmtree, ROOT, True)
(ROOT / "src" / "generated").mkdir(parents=True)
(ROOT / ".ruff-version").write_text("0.16.4\n", encoding="utf-8")
(ROOT / ".complexipy-version").write_text("8.0.1\n", encoding="utf-8")

GOOD = """\
[complexipy]
cognitive_over_15 = 149

[duplication]
repeated_strings = 37

[ruff]
C901   = 64
TRY400 = 54
F401   = 19
F841   = 10
S110   = 10
PT011  = 3
S112   = 0

[coverage]
min_diff_pct = 70
min_total_pct = 64
exclude = [{ path = "src/generated/", issue = 644 }]
"""


def write(tmp_path: Path, text: str) -> Path:
    target = tmp_path / "quality-baseline.toml"
    target.write_text(text, encoding="utf-8")
    return target


def test_a_valid_baseline_loads(tmp_path):
    result = bl.load(write(tmp_path, GOOD), ROOT)
    assert result.counts["C901"] == 64
    assert result.counts["S112"] == 0
    assert result.min_diff_pct == 70
    assert result.exclude == (bl.Exclusion("src/generated/", 644),)
    assert result.cognitive_over_15 == 149


def test_a_baseline_without_the_complexipy_section_is_an_error(tmp_path):
    """A missing section is a disabled counter: fail closed."""
    text = GOOD.replace("[complexipy]\ncognitive_over_15 = 149\n\n", "")
    assert "complexipy" not in text
    with pytest.raises(bl.BaselineError, match="complexipy"):
        bl.load(write(tmp_path, text), ROOT)


@pytest.mark.parametrize(
    "replacement",
    [
        "cognitive_over_25 = 1",
        "cognitive_over_15 = true",
        "cognitive_over_15 = -1",
    ],
)
def test_the_complexipy_counter_rejects_unknown_keys_bools_and_negatives(
    tmp_path, replacement
):
    text = GOOD.replace("cognitive_over_15 = 149", replacement)
    with pytest.raises(bl.BaselineError):
        bl.load(write(tmp_path, text), ROOT)


def test_a_missing_file_is_an_error(tmp_path):
    with pytest.raises(bl.BaselineError, match="is missing"):
        bl.load(tmp_path / "absent.toml", ROOT)


def test_broken_toml_is_an_error(tmp_path):
    with pytest.raises(bl.BaselineError, match="is unreadable"):
        bl.load(write(tmp_path, "[ruff\nC901 = 1\n"), ROOT)


def test_a_missing_counter_rule_is_an_error(tmp_path):
    text = GOOD.replace("S112   = 0\n", "")
    with pytest.raises(bl.BaselineError, match="S112"):
        bl.load(write(tmp_path, text), ROOT)


def test_a_typo_in_a_rule_name_is_an_error(tmp_path):
    """`C902 = 64` would set the counter for C901 to zero and disable that rule."""
    text = GOOD.replace("C901   = 64", "C902   = 64")
    with pytest.raises(bl.BaselineError) as exc:
        bl.load(write(tmp_path, text), ROOT)
    assert "C902" in str(exc.value) and "C901" in str(exc.value)


def test_a_zero_rule_may_not_be_baselined(tmp_path):
    text = GOOD.replace("[coverage]", "E722   = 3\n\n[coverage]")
    with pytest.raises(bl.BaselineError, match="E722"):
        bl.load(write(tmp_path, text), ROOT)


def test_a_float_count_is_an_error(tmp_path):
    text = GOOD.replace("C901   = 64", "C901   = 64.0")
    with pytest.raises(bl.BaselineError, match="C901"):
        bl.load(write(tmp_path, text), ROOT)


def test_a_negative_count_is_an_error(tmp_path):
    text = GOOD.replace("C901   = 64", "C901   = -1")
    with pytest.raises(bl.BaselineError, match="negative"):
        bl.load(write(tmp_path, text), ROOT)


def test_a_boolean_count_is_an_error(tmp_path):
    """bool inherits from int: `isinstance(True, int)` is True, so this must use type()."""
    text = GOOD.replace("C901   = 64", "C901   = true")
    with pytest.raises(bl.BaselineError, match="C901"):
        bl.load(write(tmp_path, text), ROOT)


def test_a_boolean_threshold_is_an_error(tmp_path):
    text = GOOD.replace("min_diff_pct = 70", "min_diff_pct = true")
    with pytest.raises(bl.BaselineError, match="min_diff_pct"):
        bl.load(write(tmp_path, text), ROOT)


def test_a_threshold_out_of_range_is_an_error(tmp_path):
    text = GOOD.replace("min_diff_pct = 70", "min_diff_pct = 101")
    with pytest.raises(bl.BaselineError, match=r"\[0, 100\]"):
        bl.load(write(tmp_path, text), ROOT)


def test_an_exclude_pointing_nowhere_is_an_error(tmp_path):
    """An exclusion that points to nothing silently does nothing — that is the dangerous form."""
    text = GOOD.replace('"src/generated/"', '"src/does_not_exist/"')
    with pytest.raises(bl.BaselineError, match="does_not_exist"):
        bl.load(write(tmp_path, text), ROOT)


EXCLUDE_LINE = 'exclude = [{ path = "src/generated/", issue = 644 }]'


def _load_with_exclude(tmp_path, new_line):
    return bl.load(write(tmp_path, GOOD.replace(EXCLUDE_LINE, new_line)), ROOT)


def test_load_reads_exclusions_with_issue(tmp_path):
    result = bl.load(write(tmp_path, GOOD), ROOT)
    assert result.exclude == (bl.Exclusion("src/generated/", 644),)
    assert result.repeated_strings == 37


def test_load_rejects_bare_string_exclude(tmp_path):
    with pytest.raises(
        bl.BaselineError,
        match=re.escape('{ path = "src/generated/", issue = <nr> }'),
    ):
        _load_with_exclude(tmp_path, 'exclude = ["src/generated/"]')


def test_load_rejects_exclude_without_issue(tmp_path):
    with pytest.raises(bl.BaselineError, match="lacks"):
        _load_with_exclude(tmp_path, 'exclude = [{ path = "src/generated/" }]')


def test_load_rejects_exclude_with_bool_issue(tmp_path):
    with pytest.raises(bl.BaselineError, match="not an integer"):
        _load_with_exclude(
            tmp_path, 'exclude = [{ path = "src/generated/", issue = true }]'
        )


def test_load_rejects_exclude_with_issue_zero(tmp_path):
    with pytest.raises(bl.BaselineError, match="must be > 0"):
        _load_with_exclude(
            tmp_path, 'exclude = [{ path = "src/generated/", issue = 0 }]'
        )


def test_load_rejects_exclude_with_unknown_key(tmp_path):
    with pytest.raises(bl.BaselineError, match="why"):
        _load_with_exclude(
            tmp_path,
            'exclude = [{ path = "src/generated/", issue = 644, why = "x" }]',
        )


def test_load_rejects_missing_duplication_section(tmp_path):
    text = GOOD.replace("[duplication]\nrepeated_strings = 37\n\n", "")
    assert "duplication" not in text
    with pytest.raises(bl.BaselineError, match=r"\[duplication\]"):
        bl.load(write(tmp_path, text), ROOT)


def test_load_rejects_unknown_duplication_key(tmp_path):
    text = GOOD.replace("repeated_strings = 37", "repeated_strings = 37\nrepeated_ints = 1")
    with pytest.raises(bl.BaselineError, match="repeated_ints"):
        bl.load(write(tmp_path, text), ROOT)


@pytest.mark.parametrize("value", ["-1", "true", '"37"'])
def test_load_rejects_negative_or_bool_repeated_strings(tmp_path, value):
    text = GOOD.replace("repeated_strings = 37", f"repeated_strings = {value}")
    with pytest.raises(bl.BaselineError, match="repeated_strings"):
        bl.load(write(tmp_path, text), ROOT)


def test_load_still_rejects_exclude_path_that_does_not_exist(tmp_path):
    with pytest.raises(bl.BaselineError, match="does_not_exist"):
        _load_with_exclude(
            tmp_path, 'exclude = [{ path = "src/does_not_exist/", issue = 644 }]'
        )


def test_an_unknown_section_is_an_error(tmp_path):
    with pytest.raises(bl.BaselineError, match="sonar"):
        bl.load(write(tmp_path, GOOD + "\n[sonar]\nfoo = 1\n"), ROOT)


def test_an_unknown_coverage_key_is_an_error(tmp_path):
    text = GOOD + "max_diff_pct = 90\n"
    with pytest.raises(bl.BaselineError, match="max_diff_pct"):
        bl.load(write(tmp_path, text), ROOT)


from quality import ratchet, repeated_strings


def test_all_rules_is_the_eight_plus_the_seven():
    assert set(ratchet.ALL_RULES) == set(bl.ZERO_RULES) | set(bl.COUNTED_RULES)
    assert len(ratchet.ALL_RULES) == 15


def test_the_ruff_pin_is_read_from_one_file():
    pin = ratchet.ruff_pin(ROOT)
    assert pin == (ROOT / ".ruff-version").read_text(encoding="utf-8").strip()
    assert pin.count(".") == 2


def test_a_garbled_pin_is_an_error(tmp_path):
    (tmp_path / ".ruff-version").write_text("latest\n", encoding="utf-8")
    with pytest.raises(SystemExit, match="holds no version"):
        ratchet.ruff_pin(tmp_path)


# --- complexipy (#1192): the second measurement source ----------------------------


def test_the_complexipy_pin_has_exactly_one_source():
    """The complexipy version is in .complexipy-version and nowhere else.

    The same form as the ruff pin: two places is drift, and drift in a
    counter is a red CI on a PR that changed nothing.
    """
    pin = (ROOT / ".complexipy-version").read_text(encoding="utf-8").strip()
    assert re.fullmatch(r"\d+\.\d+\.\d+", pin), pin
    assert ratchet.complexipy_pin(ROOT) == pin

    source = (_SCRIPTS / "quality" / "ratchet.py").read_text(encoding="utf-8")
    assert ".complexipy-version" in source
    assert not re.search(r"complexipy@\d", source)

    for path in (_SCRIPTS.parent).rglob("*"):
        if path.suffix not in {".py", ".sh"} or "__pycache__" in path.parts:
            continue
        assert not re.search(r"complexipy@\d", path.read_text(encoding="utf-8")), (
            f"{path} hardcodes the complexipy version next to .complexipy-version"
        )


def test_a_garbled_complexipy_pin_is_an_error(tmp_path):
    (tmp_path / ".complexipy-version").write_text("latest\n", encoding="utf-8")
    with pytest.raises(SystemExit, match="holds no version"):
        ratchet.complexipy_pin(tmp_path)


_REAL_RUN = subprocess.run


def _keep_lighthouse(fake):
    """A fake `subprocess.run` for the tools; the config read through `lighthouse` stays real."""

    def run(argv, **kwargs):
        if argv[0] == "lighthouse":
            return _REAL_RUN(argv, **kwargs)
        return fake(argv, **kwargs)

    return run


class _FakeComplexipy:
    """A fake `subprocess.run` that plays complexipy: records the call and
    writes the JSON to the path after `--output`, like the real tool."""

    def __init__(self, entries=None, *, returncode=0, stdout="", stderr="", write=True):
        self.entries = [] if entries is None else entries
        self.returncode = returncode
        self.stdout = stdout
        self.stderr = stderr
        self.write = write
        self.argv: list[str] = []
        self.cwd: Path | None = None

    def __call__(self, argv, **kwargs):
        self.argv = list(argv)
        self.cwd = kwargs.get("cwd")
        if self.write:
            target = Path(argv[argv.index("--output") + 1])
            target.write_text(json.dumps(self.entries), encoding="utf-8")
        return subprocess.CompletedProcess(
            argv, self.returncode, stdout=self.stdout, stderr=self.stderr
        )


def _entry(path: str, name: str, complexity: int) -> dict:
    return {
        "complexity": complexity,
        "file_name": Path(path).name,
        "function_name": name,
        "path": path,
        "refactor_plans": [],
    }


def _complexipy_root(tmp_path: Path) -> Path:
    (tmp_path / ".complexipy-version").write_text("8.0.1\n", encoding="utf-8")
    return tmp_path


def test_count_complexipy_runs_pinned_without_ignores_in_a_temp_dir(
    tmp_path, monkeypatch
):
    """Review Focus 2 and 3: no `# noqa` escape, and no litter in the working tree."""
    root = _complexipy_root(tmp_path)
    fake = _FakeComplexipy([_entry("src/a.py", "f", 3)])
    monkeypatch.setattr(ratchet.subprocess, "run", _keep_lighthouse(fake))

    assert ratchet.count_complexipy(root) == [("src/a.py::f", 3)]

    assert fake.argv[:2] == ["uvx", "complexipy@8.0.1"]
    assert "--no-ignore" in fake.argv
    assert str(root / "src") in fake.argv and str(root / "tests") in fake.argv
    assert "--failed" not in fake.argv
    for flag in ("--output", "--cache-dir"):
        target = Path(fake.argv[fake.argv.index(flag) + 1])
        assert not target.is_relative_to(root), f"{flag} wijst naar de werkboom"


def test_count_complexipy_runs_outside_the_repo_so_its_config_cannot_exclude(
    tmp_path, monkeypatch
):
    """complexipy reads `[tool.complexipy] exclude` from its cwd, and --no-ignore
    does not stop that: with the repo as cwd one config line silently takes a file out of
    the counter and the hard limit. That is why it runs elsewhere, with absolute paths, and
    the paths come back relative to the repo."""
    root = _complexipy_root(tmp_path)
    fake = _FakeComplexipy(
        [_entry(str(root / "src" / "a.py"), "f", 30), _entry("/elders/b.py", "g", 1)]
    )
    monkeypatch.setattr(ratchet.subprocess, "run", _keep_lighthouse(fake))

    assert ratchet.count_complexipy(root) == [
        ("src/a.py::f", 30),
        ("/elders/b.py::g", 1),
    ]
    assert fake.cwd is not None
    assert not Path(fake.cwd).is_relative_to(root), "complexipy draait in de repo"
    assert "src/" not in fake.argv and "tests/" not in fake.argv


def test_count_complexipy_keeps_duplicate_names(tmp_path, monkeypatch):
    """Review Focus 5: the counter counts lines from the JSON, not unique names."""
    entries = [
        _entry("src/a.py", "C::run", 20),
        _entry("src/b.py", "C::run", 21),
        _entry("src/c.py", "C::run", 22),
        _entry("src/c.py", "C::run", 23),
    ]
    monkeypatch.setattr(ratchet.subprocess, "run", _keep_lighthouse(_FakeComplexipy(entries)))
    result = ratchet.count_complexipy(_complexipy_root(tmp_path))
    assert result == [
        ("src/a.py::C::run", 20),
        ("src/b.py::C::run", 21),
        ("src/c.py::C::run", 22),
        ("src/c.py::C::run", 23),
    ]


def test_count_complexipy_is_red_when_a_file_failed(tmp_path, monkeypatch):
    """Review Focus 1: a file that complexipy could not read does not count,
    so green with fewer functions would be a lie."""
    fake = _FakeComplexipy(
        [_entry("src/a.py", "f", 3)],
        returncode=1,
        stdout="Failed to process /x/src/broken.py\n",
    )
    monkeypatch.setattr(ratchet.subprocess, "run", _keep_lighthouse(fake))
    with pytest.raises(SystemExit, match=r"broken\.py"):
        ratchet.count_complexipy(_complexipy_root(tmp_path))


def test_count_complexipy_is_red_without_output(tmp_path, monkeypatch):
    monkeypatch.setattr(ratchet.subprocess, "run", _keep_lighthouse(_FakeComplexipy(write=False)))
    with pytest.raises(SystemExit, match="complexipy"):
        ratchet.count_complexipy(_complexipy_root(tmp_path))


def test_count_complexipy_is_red_on_a_tool_failure_without_a_failed_file(
    tmp_path, monkeypatch
):
    fake = _FakeComplexipy(returncode=2, stderr="boem")
    monkeypatch.setattr(ratchet.subprocess, "run", _keep_lighthouse(fake))
    with pytest.raises(SystemExit, match=r"rc=2"):
        ratchet.count_complexipy(_complexipy_root(tmp_path))


@pytest.mark.parametrize(
    "entry",
    [
        {"function_name": "f", "complexity": 3},
        {"path": "src/a.py", "complexity": 3},
        {"path": "src/a.py", "function_name": "f"},
        {"path": "src/a.py", "function_name": "f", "complexity": "3"},
        {"path": "src/a.py", "function_name": "f", "complexity": True},
    ],
)
def test_count_complexipy_is_red_on_a_malformed_entry(tmp_path, monkeypatch, entry):
    monkeypatch.setattr(ratchet.subprocess, "run", _keep_lighthouse(_FakeComplexipy([entry])))
    with pytest.raises(SystemExit, match="complexipy"):
        ratchet.count_complexipy(_complexipy_root(tmp_path))


def _cognitive_baseline(cognitive_over_15: int) -> bl.Baseline:
    return bl.Baseline(
        counts=dict.fromkeys(bl.COUNTED_RULES, 0),
        min_diff_pct=70,
        min_total_pct=0,
        exclude=(),
        cognitive_over_15=cognitive_over_15,
    )


def test_judge_complexity_flags_a_rising_cognitive_counter():
    scores = [("src/a.py::f", 16), ("src/a.py::g", 25), ("src/b.py::h", 18)]
    scores.append(("src/b.py::i", 15))  # exactly 15 does not count: strictly greater
    failures, notes = ratchet.judge_complexity(_cognitive_baseline(2), [], scores)
    assert len(failures) == 1
    assert "cognitive_over_15: 2 -> 3" in failures[0]
    assert "src/b.py::i" not in failures[0]
    assert notes == []


def test_judge_complexity_is_green_on_an_equal_counter():
    scores = [("src/a.py::f", 16), ("src/a.py::g", 16)]
    assert ratchet.judge_complexity(_cognitive_baseline(2), [], scores) == ([], [])


def test_judge_complexity_suggests_lowering_on_a_drop():
    scores = [("src/a.py::f", 16), ("src/a.py::g", 16), ("src/a.py::h", 16)]
    failures, notes = ratchet.judge_complexity(_cognitive_baseline(5), [], scores)
    assert failures == []
    assert len(notes) == 1
    assert "cognitive_over_15: 5 -> 3" in notes[0]
    assert "can go down" in notes[0]


def _stub_measurements(
    monkeypatch, *, cognitive_scores, cyclomatic_scores=(), repeated=None
):
    """Pin all measurement sources; no subprocess, so no network either.

    `repeated` is a Measurement (default: total 0) or an exception to raise.
    """
    counts = dict.fromkeys(ratchet.ALL_RULES, 0)
    where = {code: [] for code in ratchet.ALL_RULES}
    cyclomatic = list(cyclomatic_scores)
    monkeypatch.setattr(ratchet, "count_ruff", lambda root: (counts, where, cyclomatic))
    monkeypatch.setattr(ratchet, "count_complexipy", lambda root: cognitive_scores)
    monkeypatch.setattr(ratchet, "_dirs", lambda key: ["src"])
    outcome = repeated if repeated is not None else _measurement(0)

    def measure(root, dirs):
        if isinstance(outcome, Exception):
            raise outcome
        return outcome

    monkeypatch.setattr(ratchet.repeated_strings, "measure", measure)


def _measurement(total: int) -> repeated_strings.Measurement:
    repeats = {"src/a.py": {"boom": total}} if total else {}
    return repeated_strings.Measurement(total=total, repeats=repeats)


def _repo_with_baseline(tmp_path: Path, cognitive_over_15: int) -> Path:
    text = GOOD.replace(
        "cognitive_over_15 = 149", f"cognitive_over_15 = {cognitive_over_15}"
    )
    text = text.replace(
        'exclude = [{ path = "src/generated/", issue = 644 }]\n', ""
    )
    write(tmp_path, text)
    return tmp_path


def test_cmd_ruff_names_both_counters_when_green(tmp_path, monkeypatch, capsys):
    _stub_measurements(monkeypatch, cognitive_scores=[("src/a.py::f", 16)])
    root = _repo_with_baseline(tmp_path, 1)
    assert ratchet.cmd_ruff(root) == 0
    out = capsys.readouterr().out
    assert "complexipy ok (1 functions cognitive > 15)" in out
    assert "ruff ok (" in out


def test_cmd_ruff_is_red_with_its_own_heading_when_the_counter_rises(
    tmp_path, monkeypatch, capsys
):
    _stub_measurements(monkeypatch, cognitive_scores=[("src/a.py::f", 16)])
    root = _repo_with_baseline(tmp_path, 0)
    assert ratchet.cmd_ruff(root) == 1
    err = capsys.readouterr().err
    assert "complexity above the limit or the counter rises." in err
    assert "cognitive_over_15: 0 -> 1" in err
    assert "the ruff counters rise." not in err


def test_cmd_tighten_refuses_when_the_cognitive_counter_rose(
    tmp_path, monkeypatch, capsys
):
    _stub_measurements(monkeypatch, cognitive_scores=[("src/a.py::f", 16)])
    root = _repo_with_baseline(tmp_path, 0)
    before = (root / "quality-baseline.toml").read_text(encoding="utf-8")
    assert ratchet.cmd_tighten(root) == 1
    assert "cognitive_over_15" in capsys.readouterr().err
    assert (root / "quality-baseline.toml").read_text(encoding="utf-8") == before


def test_cmd_show_prints_the_complexipy_counter(tmp_path, monkeypatch, capsys):
    scores = [("src/a.py::f", 16), ("src/a.py::g", 15), ("src/a.py::h", 99)]
    _stub_measurements(monkeypatch, cognitive_scores=scores)
    assert ratchet.cmd_show(tmp_path) == 0
    out = capsys.readouterr().out
    assert "[complexipy]\ncognitive_over_15 = 2\n" in out


def _duplication_baseline(repeated: int) -> bl.Baseline:
    return bl.Baseline(
        counts=dict.fromkeys(bl.COUNTED_RULES, 0),
        min_diff_pct=70,
        min_total_pct=0,
        exclude=(),
        repeated_strings=repeated,
    )


def test_judge_duplication_fails_on_rise():
    failures, notes = ratchet.judge_duplication(
        _duplication_baseline(37), _measurement(38)
    )
    assert notes == []
    assert len(failures) == 1
    assert failures[0].startswith("repeated_strings: 37 -> 38 (+1)")
    assert 'src/a.py: "boom" x38' in failures[0]
    assert ratchet.BUMPABLE_FAILURE.match(failures[0])


def test_judge_duplication_note_when_lower():
    failures, notes = ratchet.judge_duplication(
        _duplication_baseline(37), _measurement(30)
    )
    assert failures == []
    assert notes == ["repeated_strings: 37 -> 30; the baseline can go down"]


def test_judge_duplication_equal_is_silent():
    assert ratchet.judge_duplication(
        _duplication_baseline(37), _measurement(37)
    ) == ([], [])


def test_failure_footer_gives_bump_advice_for_repeated_strings():
    failures, _ = ratchet.judge_duplication(_duplication_baseline(1), _measurement(2))
    footer = ratchet._failure_footer(failures)
    assert "adjust quality-baseline.toml" in footer
    assert "on purpose" in footer


def test_cmd_ruff_red_on_rise_and_names_places(tmp_path, monkeypatch, capsys):
    _stub_measurements(
        monkeypatch, cognitive_scores=[("src/a.py::f", 16)], repeated=_measurement(38)
    )
    root = _repo_with_baseline(tmp_path, 1)
    assert ratchet.cmd_ruff(root) == 1
    err = capsys.readouterr().err
    assert "the repeated-string counter rises." in err
    assert "repeated_strings: 37 -> 38 (+1)" in err
    assert 'src/a.py: "boom" x38' in err
    assert "adjust quality-baseline.toml" in err


def test_cmd_ruff_green_names_the_repeated_strings(tmp_path, monkeypatch, capsys):
    _stub_measurements(
        monkeypatch, cognitive_scores=[("src/a.py::f", 16)], repeated=_measurement(37)
    )
    assert ratchet.cmd_ruff(_repo_with_baseline(tmp_path, 1)) == 0
    assert "repeated_strings ok (37 repeated literals)" in capsys.readouterr().out


def test_cmd_ruff_prints_the_lowering_note(tmp_path, monkeypatch, capsys):
    _stub_measurements(
        monkeypatch, cognitive_scores=[("src/a.py::f", 16)], repeated=_measurement(30)
    )
    assert ratchet.cmd_ruff(_repo_with_baseline(tmp_path, 1)) == 0
    out = capsys.readouterr().out
    assert "ratchet: repeated_strings: 37 -> 30; the baseline can go down" in out


def test_cmd_ruff_fails_closed_on_repeated_strings_error(
    tmp_path, monkeypatch, capsys
):
    _stub_measurements(
        monkeypatch,
        cognitive_scores=[("src/a.py::f", 16)],
        repeated=repeated_strings.RepeatedStringsError("x.py: cannot read: boom"),
    )
    assert ratchet.cmd_ruff(_repo_with_baseline(tmp_path, 1)) == 1
    assert "x.py: cannot read: boom" in capsys.readouterr().err


def test_cmd_show_prints_duplication_section(tmp_path, monkeypatch, capsys):
    _stub_measurements(
        monkeypatch, cognitive_scores=[], repeated=_measurement(12)
    )
    assert ratchet.cmd_show(tmp_path) == 0
    assert "[duplication]\nrepeated_strings = 12\n" in capsys.readouterr().out


def test_cmd_show_fails_closed_on_repeated_strings_error(
    tmp_path, monkeypatch, capsys
):
    _stub_measurements(
        monkeypatch,
        cognitive_scores=[],
        repeated=repeated_strings.RepeatedStringsError("x.py: cannot read: boom"),
    )
    assert ratchet.cmd_show(tmp_path) == 1
    assert "x.py: cannot read: boom" in capsys.readouterr().err


def test_cmd_tighten_refuses_on_risen_repeated_strings(
    tmp_path, monkeypatch, capsys
):
    _stub_measurements(monkeypatch, cognitive_scores=[], repeated=_measurement(38))
    root = _repo_with_baseline(tmp_path, 0)
    before = (root / "quality-baseline.toml").read_text(encoding="utf-8")
    assert ratchet.cmd_tighten(root) == 1
    assert "repeated_strings" in capsys.readouterr().err
    assert (root / "quality-baseline.toml").read_text(encoding="utf-8") == before


def test_cmd_tighten_writes_lower_repeated_strings(tmp_path, monkeypatch, capsys):
    _stub_measurements(monkeypatch, cognitive_scores=[], repeated=_measurement(30))
    root = _repo_with_baseline(tmp_path, 0)
    (root / "coverage.json").write_text(
        json.dumps({"totals": {"percent_covered": 64.0}}), encoding="utf-8"
    )
    assert ratchet.cmd_tighten(root) == 0
    text = (root / "quality-baseline.toml").read_text(encoding="utf-8")
    assert "repeated_strings = 30" in text
    assert "repeated_strings: 37 -> 30" in capsys.readouterr().out


def test_cmd_tighten_fails_closed_on_repeated_strings_error(
    tmp_path, monkeypatch, capsys
):
    _stub_measurements(
        monkeypatch,
        cognitive_scores=[],
        repeated=repeated_strings.RepeatedStringsError("x.py: cannot read: boom"),
    )
    root = _repo_with_baseline(tmp_path, 0)
    before = (root / "quality-baseline.toml").read_text(encoding="utf-8")
    assert ratchet.cmd_tighten(root) == 1
    assert "x.py: cannot read: boom" in capsys.readouterr().err
    assert (root / "quality-baseline.toml").read_text(encoding="utf-8") == before


def test_judge_complexity_flags_a_function_above_cyclomatic_20():
    over = [("src/a.py:3:1 f", 21)]
    failures, _ = ratchet.judge_complexity(_cognitive_baseline(0), over, [])
    assert len(failures) == 1
    assert "src/a.py:3:1 f" in failures[0]
    assert "21 > 20" in failures[0]
    assert "no bump" in failures[0]
    exact = [("src/a.py:3:1 f", 20)]
    assert ratchet.judge_complexity(_cognitive_baseline(0), exact, []) == ([], [])


def test_judge_complexity_flags_a_function_above_cognitive_25():
    over = [("src/a.py::f", 26)]
    failures, _ = ratchet.judge_complexity(_cognitive_baseline(1), [], over)
    assert len(failures) == 1
    assert "src/a.py::f" in failures[0]
    assert "26 > 25" in failures[0]
    assert "no bump" in failures[0]
    exact = [("src/a.py::f", 25)]
    assert ratchet.judge_complexity(_cognitive_baseline(1), [], exact) == ([], [])


def test_judge_complexity_caps_the_hard_limit_lines_per_axis():
    over = [(f"src/a.py:{n}:1 f{n}", 30) for n in range(ratchet.MAX_LOCATIONS + 3)]
    failures, _ = ratchet.judge_complexity(_cognitive_baseline(0), over, [])
    assert len(failures) == ratchet.MAX_LOCATIONS + 1
    assert failures[-1] == "… and 3 more"


def _fake_ruff(monkeypatch, tmp_path, findings):
    (tmp_path / ".ruff-version").write_text("0.16.4\n", encoding="utf-8")

    class FakeCompletedProcess:
        returncode = 1
        stdout = json.dumps(findings)
        stderr = ""

    monkeypatch.setattr(
        ratchet.subprocess, "run", _keep_lighthouse(lambda *args, **kwargs: FakeCompletedProcess())
    )


def _c901(tmp_path, message):
    return {
        "code": "C901",
        "filename": str(tmp_path / "src" / "a.py"),
        "location": {"row": 3, "column": 1},
        "message": message,
    }


def test_count_ruff_reads_the_cyclomatic_score_from_the_message(tmp_path, monkeypatch):
    finding = _c901(tmp_path, "`f` is too complex (22 > 10)")
    _fake_ruff(monkeypatch, tmp_path, [finding])
    counts, where, cyclomatic = ratchet.count_ruff(tmp_path)
    assert counts["C901"] == 1
    assert where["C901"] == ["src/a.py:3:1"]
    assert cyclomatic == [("src/a.py:3:1 f", 22)]


def test_ruff_runs_pinned_with_the_mccabe_threshold_fixed_at_10(tmp_path, monkeypatch):
    """ruff reports C901 only above max-complexity. Without the --config pin
    `max-complexity = 25` in pyproject.toml would hide cyclomatic 21-25 from the
    hard limit."""
    (tmp_path / ".ruff-version").write_text("0.16.4\n", encoding="utf-8")
    seen: dict = {}

    def fake_run(argv, **kwargs):
        seen["argv"] = list(argv)
        return subprocess.CompletedProcess(argv, 0, stdout="[]", stderr="")

    monkeypatch.setattr(ratchet.subprocess, "run", _keep_lighthouse(fake_run))
    ratchet.count_ruff(tmp_path)

    argv = seen["argv"]
    assert argv[:3] == ["uvx", "ruff@0.16.4", "check"]
    assert "--ignore-noqa" in argv
    assert argv[argv.index("--select") + 1] == ",".join(ratchet.ALL_RULES)
    assert argv[argv.index("--config") + 1] == "lint.mccabe.max-complexity=10"
    assert argv[-2:] == ["src", "tests"]


def test_count_ruff_is_red_when_a_c901_message_has_no_score(tmp_path, monkeypatch):
    """Review Focus 4: a ruff bump that changes the message may not silently
    switch off the hard limit."""
    _fake_ruff(monkeypatch, tmp_path, [_c901(tmp_path, "`f` is complex")])
    with pytest.raises(SystemExit, match="C901"):
        ratchet.count_ruff(tmp_path)


def test_cmd_ruff_is_red_on_a_hard_limit_hit_with_its_own_heading(
    tmp_path, monkeypatch, capsys
):
    _stub_measurements(
        monkeypatch,
        cognitive_scores=[("src/a.py::f", 26)],
        cyclomatic_scores=[("src/a.py:3:1 f", 21)],
    )
    root = _repo_with_baseline(tmp_path, 1)
    assert ratchet.cmd_ruff(root) == 1
    err = capsys.readouterr().err
    assert "complexity above the limit or the counter rises." in err
    assert "cyclomatic 21 > 20" in err
    assert "cognitive 26 > 25" in err


def test_cmd_ruff_footer_on_only_a_hard_limit_hit_gives_no_bump_advice(
    tmp_path, monkeypatch, capsys
):
    _stub_measurements(monkeypatch, cognitive_scores=[("src/a.py::f", 26)])
    root = _repo_with_baseline(tmp_path, 1)
    assert ratchet.cmd_ruff(root) == 1
    err = capsys.readouterr().err
    assert "cognitive 26 > 25" in err
    assert "adjust quality-baseline.toml" not in err
    assert "on purpose" not in err
    assert "must come down in the code" in err
    assert "## Reaching a complexity limit: deepen, don't split" in err
    assert ".claude/skills/lighthouse-python-standard/SKILL.md" in err


def test_cmd_ruff_footer_on_a_rising_counter_gives_bump_advice(
    tmp_path, monkeypatch, capsys
):
    _stub_measurements(monkeypatch, cognitive_scores=[("src/a.py::f", 16)])
    root = _repo_with_baseline(tmp_path, 0)
    assert ratchet.cmd_ruff(root) == 1
    err = capsys.readouterr().err
    assert "adjust quality-baseline.toml" in err
    assert "on purpose" in err
    assert "must come down in the code" not in err


def test_the_footer_names_both_routes_when_a_counter_and_a_hard_limit_fail():
    footer = ratchet._failure_footer(
        [
            "S110: 0 -> 1 (+1)\n    src/a.py:3:1",
            "cyclomatic 21 > 20: src/a.py:3:1 f — hard limit, no bump possible",
        ]
    )
    assert "on purpose" in footer
    assert "must come down in the code" in footer


def test_the_footer_on_only_a_zero_rule_hit_gives_no_bump_advice():
    footer = ratchet._failure_footer(
        ["E722: 1 hit(s) on a zero rule — no bump possible\n    src/a.py:3:1"]
    )
    assert "on purpose" not in footer
    assert "a zero rule has no bump" in footer


def test_tighten_refuses_while_a_function_is_above_a_hard_limit(
    tmp_path, monkeypatch, capsys
):
    _stub_measurements(monkeypatch, cognitive_scores=[("src/a.py::f", 26)])
    root = _repo_with_baseline(tmp_path, 1)
    before = (root / "quality-baseline.toml").read_bytes()
    assert ratchet.cmd_tighten(root) == 1
    assert "above a hard limit: 1" in capsys.readouterr().err
    assert (root / "quality-baseline.toml").read_bytes() == before


def test_an_invalid_syntax_finding_makes_the_arm_red(tmp_path, monkeypatch):
    """Ruff reports an unparseable file as its own `code: invalid-syntax`
    finding. That is not in ALL_RULES, so `if code not in counts: continue`
    threw it away — and with it every real hit in that file, with a silently
    green arm as a result. The arm could not judge that file and must
    therefore be red, not green."""
    (tmp_path / ".ruff-version").write_text("0.16.4\n", encoding="utf-8")
    findings = [
        {
            "code": "invalid-syntax",
            "filename": str(tmp_path / "src" / "broken.py"),
            "location": {"row": 1, "column": 1},
        }
    ]

    class FakeCompletedProcess:
        returncode = 0
        stdout = json.dumps(findings)
        stderr = ""

    monkeypatch.setattr(
        ratchet.subprocess, "run", _keep_lighthouse(lambda *args, **kwargs: FakeCompletedProcess())
    )
    with pytest.raises(SystemExit, match="invalid-syntax"):
        ratchet.count_ruff(tmp_path)


def test_compare_flags_a_rising_counter():
    base = bl.Baseline(
        counts={r: 0 for r in bl.COUNTED_RULES},
        min_diff_pct=70,
        min_total_pct=0,
        exclude=(),
    )
    counts = dict.fromkeys(ratchet.ALL_RULES, 0)
    counts["C901"] = 1
    failures, notes = ratchet.compare(base, counts, {"C901": ["src/a.py:3:1"]})
    assert any("C901" in f and "0 -> 1" in f for f in failures)
    assert notes == []


def test_compare_is_green_on_an_equal_counter():
    base = bl.Baseline(
        counts={r: 5 for r in bl.COUNTED_RULES},
        min_diff_pct=70,
        min_total_pct=0,
        exclude=(),
    )
    counts = dict.fromkeys(ratchet.ALL_RULES, 0) | {r: 5 for r in bl.COUNTED_RULES}
    failures, notes = ratchet.compare(base, counts, {})
    assert failures == [] and notes == []


def test_compare_suggests_lowering_the_baseline_on_a_drop():
    """Without this message the line never drops and the ratchet rusts stuck."""
    base = bl.Baseline(
        counts={r: 5 for r in bl.COUNTED_RULES},
        min_diff_pct=70,
        min_total_pct=0,
        exclude=(),
    )
    counts = dict.fromkeys(ratchet.ALL_RULES, 0) | {r: 5 for r in bl.COUNTED_RULES}
    counts["F841"] = 3
    failures, notes = ratchet.compare(base, counts, {})
    assert failures == []
    assert any("F841" in n and "5 -> 3" in n for n in notes)


def test_compare_flags_a_zero_rule_hit_without_a_bump_option():
    base = bl.Baseline(
        counts={r: 0 for r in bl.COUNTED_RULES},
        min_diff_pct=70,
        min_total_pct=0,
        exclude=(),
    )
    counts = dict.fromkeys(ratchet.ALL_RULES, 0)
    counts["E722"] = 2
    failures, _ = ratchet.compare(
        base, counts, {"E722": ["src/a.py:9:5", "src/b.py:2:1"]}
    )
    assert any("E722" in f and "no bump" in f for f in failures)


from quality import diffcov

SOURCE = '''\
"""Fixture."""


def handle(payload):
    result = some_call(
        first_argument,
        second_argument,
    )
    # commentaar

    if payload:
        return result
    return None
'''
# line 5 = the Assign statement, 6 and 7 continuation lines, 9 comment, 10 blank,
# 11 = the if header, 12 = return, 13 = return


def read(_path: str) -> str:
    return SOURCE


def report_for(executed: list[int], missing: list[int], path: str = "src/a.py") -> dict:
    return {"files": {path: {"executed_lines": executed, "missing_lines": missing}}}


def test_added_lines_numbers_multiple_hunks():
    diff = (
        "+++ b/src/a.py\n"
        "@@ -1,0 +5,2 @@\n"
        "+one\n"
        "+two\n"
        "@@ -20,0 +30,1 @@\n"
        "+three\n"
        "+++ b/src/b.py\n"
        "@@ -1,0 +2,1 @@\n"
        "+four\n"
    )
    assert diffcov.added_lines(diff) == {"src/a.py": [5, 6, 30], "src/b.py": [2]}


def test_a_continuation_line_maps_back_onto_its_statement():
    """Without this mapping a change inside a multiline call silently drops
    out of the denominator — uncovered code that passes the gate."""
    assert diffcov.statement_lines(SOURCE, [7]) == {5}


def test_three_changed_lines_in_one_statement_count_once():
    assert diffcov.statement_lines(SOURCE, [5, 6, 7]) == {5}


def test_a_comment_or_blank_line_maps_to_nothing():
    """They belong to no statement and you cannot cover them."""
    assert diffcov.statement_lines(SOURCE, [9, 10]) == set()


MATCH_SOURCE = """\
def handle(command):
    match command:
        case "a":
            return 1
        case "b":
            return 2
        case _:
            return 3
"""
# line 2 = the match header, 3/5/7 = the case headers, 4/6/8 = their bodies


def test_each_case_header_maps_to_its_own_line_not_the_match_line():
    """Without match_case in _HEADER_NODES/_BODY_FIELDS the whole match/case
    collapses into one span on the `match` line: coverage.py reports `case`
    lines separately, and the `match` line counts as executed as soon as any
    arm runs — so a never-hit `case` arm would be falsely green."""
    assert diffcov.statement_lines(MATCH_SOURCE, [3]) == {3}
    assert diffcov.statement_lines(MATCH_SOURCE, [5]) == {5}
    assert diffcov.statement_lines(MATCH_SOURCE, [7]) == {7}


def test_the_match_line_itself_still_maps_to_itself():
    assert diffcov.statement_lines(MATCH_SOURCE, [2]) == {2}


def test_an_uncovered_continuation_line_is_red():
    result = diffcov.diff_coverage(
        {"src/a.py": [7]}, report_for(executed=[11, 12], missing=[5]), read_source=read
    )
    assert result.total == 1
    assert result.uncovered == {"src/a.py": [5]}


def test_a_covered_change_is_green():
    result = diffcov.diff_coverage(
        {"src/a.py": [11, 12]},
        report_for(executed=[11, 12], missing=[5]),
        read_source=read,
    )
    assert result.total == 2
    assert result.uncovered == {}
    assert result.pct == 100.0


def test_a_missing_report_entry_is_an_error_not_all_missed():
    """`scripts/opencode-lane/lane/gates.py` used to assume 'so everything missed'.
    On a 100% gate that went unnoticed; on a threshold it did not."""
    with pytest.raises(
        diffcov.CoverageReportError, match="no report entry for src/a.py"
    ):
        diffcov.diff_coverage({"src/a.py": [11]}, {"files": {}}, read_source=read)


def test_a_non_python_file_is_ignored():
    """The browser extension by definition cannot be in a Python coverage.json."""
    result = diffcov.diff_coverage(
        {"src/browser/extension/background.js": [3]}, {"files": {}}, read_source=read
    )
    assert result.total == 0
    assert result.uncovered == {}


def test_an_excluded_prefix_falls_out_of_both_numerator_and_denominator():
    result = diffcov.diff_coverage(
        {"src/generated/x.py": [11]},
        {"files": {}},
        read_source=read,
        exclude=("src/generated/",),
    )
    assert result.total == 0


def test_a_pragma_no_cover_line_falls_out_of_the_denominator():
    """coverage.py names such a line in neither set; so neither do we."""
    result = diffcov.diff_coverage(
        {"src/a.py": [12]}, report_for(executed=[11], missing=[]), read_source=read
    )
    assert result.total == 0


def test_an_empty_denominator_is_green_without_dividing_by_zero():
    result = diffcov.diff_coverage(
        {"src/a.py": [9]}, report_for([], []), read_source=read
    )
    assert result.total == 0
    assert result.pct == 100.0


def test_an_unparseable_source_is_an_error():
    with pytest.raises(diffcov.CoverageReportError, match="could not be parsed"):
        diffcov.diff_coverage(
            {"src/a.py": [1]},
            report_for([1], []),
            read_source=lambda _p: "def f(:\n",
        )


def test_judge_is_green_above_the_threshold():
    base = bl.Baseline(
        counts=dict.fromkeys(bl.COUNTED_RULES, 0),
        min_diff_pct=70,
        min_total_pct=0,
        exclude=(),
    )
    result = diffcov.DiffCoverage(total=10, uncovered={"src/a.py": [5, 6]})
    failures = ratchet.judge_coverage(base, result)
    assert failures == []


def test_judge_is_red_below_the_threshold_and_names_the_lines():
    """#623 AC 3: the uncovered line numbers per file, not just the percentage."""
    base = bl.Baseline(
        counts=dict.fromkeys(bl.COUNTED_RULES, 0),
        min_diff_pct=70,
        min_total_pct=0,
        exclude=(),
    )
    result = diffcov.DiffCoverage(total=10, uncovered={"src/a.py": [1, 2, 3, 4]})
    failures = ratchet.judge_coverage(base, result)
    assert failures
    joined = "\n".join(failures)
    assert "60.0%" in joined and "70%" in joined
    assert "src/a.py" in joined and "1, 2, 3, 4" in joined


def test_judge_is_green_on_an_exact_hit():
    """70/100 is allowed exactly; a threshold is a lower bound, not a knife edge."""
    base = bl.Baseline(
        counts=dict.fromkeys(bl.COUNTED_RULES, 0),
        min_diff_pct=70,
        min_total_pct=0,
        exclude=(),
    )
    result = diffcov.DiffCoverage(total=10, uncovered={"src/a.py": [1, 2, 3]})
    assert ratchet.judge_coverage(base, result) == []


def test_judge_reads_the_threshold_from_the_baseline_not_a_hardcoded_70():
    """All other judge_coverage tests use min_diff_pct=70 — the same
    value as the real quality-baseline.toml. A regression that hardcodes 70
    in judge_coverage instead of reading baseline.min_diff_pct would let all those
    tests pass. This test sets the threshold at 50 and a percentage
    in between (60%), so the verdict is only right if it really follows the
    baseline."""
    base = bl.Baseline(
        counts=dict.fromkeys(bl.COUNTED_RULES, 0),
        min_diff_pct=50,
        min_total_pct=0,
        exclude=(),
    )
    # 6/10 covered = 60%: above the 50% threshold of this baseline, below the
    # hardcoded 70 that the other tests would not distinguish.
    result = diffcov.DiffCoverage(total=10, uncovered={"src/a.py": [1, 2, 3, 4]})
    assert ratchet.judge_coverage(base, result) == []


def test_judge_is_green_on_an_empty_denominator():
    base = bl.Baseline(
        counts=dict.fromkeys(bl.COUNTED_RULES, 0),
        min_diff_pct=70,
        min_total_pct=0,
        exclude=(),
    )
    assert (
        ratchet.judge_coverage(base, diffcov.DiffCoverage(total=0, uncovered={})) == []
    )


def test_the_suite_env_drops_gits_repo_scoping_variables():
    """`ratchet.py coverage` can run the suite from inside a git hook.

    git then sets GIT_DIR et al., and git reads those before the cwd: with GIT_DIR set
    even `git -C /tmp/fixture` ignores that -C. Every test that builds a fixture repo
    and calls git then works on the REAL repo. This actually happened:
    scripts/opencode-lane/lane/cli.py does `git add -A` + `git commit`, and that
    replaced the branch tip with a fixture commit that recorded 702 files from
    .planning/ as deleted — for two pushes.

    The pre-push arm that caused this disappeared with #806. The cleanup
    stays: ratchet.py does not know who calls it, and a manual call with
    GIT_DIR et al. in the environment (from another hook, or `git rebase -x`)
    opens exactly the same hole.
    """
    hookish = {
        "PATH": "/usr/bin",
        "HOME": "/home/someone",
        "GIT_DIR": "/repo/.git",
        "GIT_WORK_TREE": "/repo",
        "GIT_INDEX_FILE": "/repo/.git/index",
        "GIT_QUARANTINE_PATH": "/repo/.git/incoming",
        "GIT_PREFIX": "sub/",
    }
    cleaned = ratchet.suite_env(hookish)
    assert cleaned == {"PATH": "/usr/bin", "HOME": "/home/someone"}, (
        "een repo-bindende git-variabele overleeft de schoonmaak; de suite zou "
        "dan in de echte repo committen in plaats van in zijn fixture"
    )


def test_the_coverage_suite_is_spawned_with_the_cleaned_env(monkeypatch, tmp_path):
    """Not only does the helper exist — the call really uses it."""
    seen: dict[str, object] = {}

    def fake_run(argv, **kwargs):
        seen["argv"] = argv
        seen["env"] = kwargs.get("env")
        raise SystemExit("stopped after the spawn")

    monkeypatch.setenv("GIT_DIR", "/repo/.git")
    monkeypatch.setattr(ratchet.subprocess, "run", _keep_lighthouse(fake_run))
    with pytest.raises(SystemExit):
        ratchet._acquire_report(tmp_path, None)

    assert seen["argv"] == ratchet.coverage_argv()
    assert seen["env"] is not None, "de suite erft de hook-omgeving ongefilterd"
    assert "GIT_DIR" not in seen["env"]


# --- the downward ratchet (#703) ---------------------------------------------

BASELINE_WITH_COMMENTS = """\
[ruff]
C901   = 64   # omvangs-as, niet gesampled
TRY400 = 54   # ~12% FP (n=8)
F401   = 19   # 0% FP (n=9) — 11 hiervan staan achter een # noqa
F841   = 10   # ~27% FP (n=11)
S110   = 10   # ~45% FP (n=10)
PT011  = 3    # ~0% FP (n=3)
S112   = 0    # gemeten 0

[complexipy]
cognitive_over_15 = 149   # gemeten stand, #1192

[duplication]
repeated_strings = 37

[coverage]
min_diff_pct = 70
exclude = [{ path = "src/generated/", issue = 644 }]
"""


def _counts(**overrides):
    base = {
        "C901": 64,
        "TRY400": 54,
        "F401": 19,
        "F841": 10,
        "S110": 10,
        "PT011": 3,
        "S112": 0,
    }
    return base | overrides


def test_lowering_rewrites_only_the_dropped_rule():
    text, changes = ratchet.rewrite_baseline(BASELINE_WITH_COMMENTS, _counts(F401=14))
    assert changes == ["F401: 19 -> 14"]
    assert "F401   = 14" in text
    assert "C901   = 64" in text, "een ongewijzigde teller mag niet worden aangeraakt"


def test_lowering_keeps_the_trailing_comment():
    """The FP estimates are the only memory of the sample; they must not go."""
    text, _ = ratchet.rewrite_baseline(BASELINE_WITH_COMMENTS, _counts(F841=6))
    assert "F841   = 6    # ~27% FP (n=11)" in text or "# ~27% FP (n=11)" in text
    assert text.count("# ~27% FP (n=11)") == 1


def test_lowering_never_raises_a_counter():
    """A rise is the work of the gate, not of the lowerer.

    If this number did go up, the automation would quietly write a
    bump that nobody decided — exactly the bypass that must not exist.
    """
    text, changes = ratchet.rewrite_baseline(BASELINE_WITH_COMMENTS, _counts(S110=99))
    assert changes == []
    assert "S110   = 10" in text
    assert text == BASELINE_WITH_COMMENTS


def test_nothing_to_lower_returns_the_text_unchanged():
    text, changes = ratchet.rewrite_baseline(BASELINE_WITH_COMMENTS, _counts())
    assert changes == []
    assert text == BASELINE_WITH_COMMENTS


def test_lowering_several_rules_at_once_reports_each():
    _, changes = ratchet.rewrite_baseline(
        BASELINE_WITH_COMMENTS, _counts(C901=60, S112=0, PT011=1)
    )
    assert changes == ["C901: 64 -> 60", "PT011: 3 -> 1"]


def test_lowering_rewrites_the_cognitive_counter_and_keeps_its_comment():
    text, changes = ratchet.rewrite_baseline(
        BASELINE_WITH_COMMENTS, _counts(), cognitive_over_15=140
    )
    assert changes == ["cognitive_over_15: 149 -> 140"]
    assert "cognitive_over_15 = 140   # gemeten stand, #1192" in text
    assert "C901   = 64" in text


def test_lowering_never_raises_the_cognitive_counter():
    text, changes = ratchet.rewrite_baseline(
        BASELINE_WITH_COMMENTS, _counts(), cognitive_over_15=150
    )
    assert changes == []
    assert text == BASELINE_WITH_COMMENTS


def test_rewrite_baseline_lowers_repeated_strings():
    text, changes = ratchet.rewrite_baseline(
        BASELINE_WITH_COMMENTS, _counts(), repeated_strings=30
    )
    assert changes == ["repeated_strings: 37 -> 30"]
    assert "repeated_strings = 30\n" in text
    text, _ = ratchet.rewrite_baseline(
        BASELINE_WITH_COMMENTS.replace("= 37", "= 37   # stand"),
        _counts(),
        repeated_strings=7,
    )
    assert "repeated_strings = 7    # stand" in text


def test_rewrite_baseline_never_raises_repeated_strings():
    text, changes = ratchet.rewrite_baseline(
        BASELINE_WITH_COMMENTS, _counts(), repeated_strings=38
    )
    assert changes == []
    assert text == BASELINE_WITH_COMMENTS


def test_rewrite_baseline_without_repeated_strings_is_untouched():
    text, changes = ratchet.rewrite_baseline(BASELINE_WITH_COMMENTS, _counts())
    assert changes == []
    assert text == BASELINE_WITH_COMMENTS


def test_lowering_the_cognitive_counter_keeps_the_column_of_its_comment():
    text, _ = ratchet.rewrite_baseline(
        BASELINE_WITH_COMMENTS, _counts(), cognitive_over_15=7
    )
    assert "cognitive_over_15 = 7     # gemeten stand, #1192" in text


def test_lowering_leaves_the_coverage_section_alone():
    """min_diff_pct is policy, not a measurement — the lowerer stays off it (#703)."""
    text, _ = ratchet.rewrite_baseline(BASELINE_WITH_COMMENTS, _counts(C901=1))
    assert "min_diff_pct = 70" in text


def test_a_rewritten_baseline_still_loads():
    """The output must pass its own validation, otherwise the PR is unusable."""
    text, _ = ratchet.rewrite_baseline(GOOD, dict.fromkeys(bl.COUNTED_RULES, 0))
    assert bl.load(write(Path(tempfile.mkdtemp()), text), ROOT).counts["C901"] == 0


# --- the global coverage floor (#703) ----------------------------------------

BASELINE_WITH_TOTAL = BASELINE_WITH_COMMENTS.replace(
    "min_diff_pct = 70\n", "min_diff_pct = 70\nmin_total_pct = 64\n"
)


def _bl(min_total_pct=64, min_diff_pct=70):
    return bl.Baseline(
        counts=dict.fromkeys(bl.COUNTED_RULES, 0),
        min_diff_pct=min_diff_pct,
        min_total_pct=min_total_pct,
        exclude=(),
    )


def test_the_total_floor_is_required_in_the_file():
    """If the key is missing there is no floor — that must be red, not 0."""
    text = GOOD.replace("min_total_pct = 64\n", "")
    with pytest.raises(bl.BaselineError, match="min_total_pct"):
        bl.load(write(Path(tempfile.mkdtemp()), text), ROOT)


def test_a_total_floor_out_of_range_is_an_error():
    text = GOOD.replace("min_total_pct = 64", "min_total_pct = 101")
    with pytest.raises(bl.BaselineError, match=r"\[0, 100\]"):
        bl.load(write(Path(tempfile.mkdtemp()), text), ROOT)


def test_judge_total_is_green_above_the_floor():
    assert ratchet.judge_total(_bl(64), 64.72) == []


def test_judge_total_is_green_exactly_on_the_floor():
    assert ratchet.judge_total(_bl(64), 64.0) == []


def test_judge_total_is_red_below_the_floor_and_names_both_numbers():
    failures = ratchet.judge_total(_bl(64), 63.4)
    assert failures
    joined = "\n".join(failures)
    assert "63.4" in joined and "64" in joined


def test_tighten_raises_the_total_floor_when_coverage_rose():
    text, changes = ratchet.rewrite_baseline(
        BASELINE_WITH_TOTAL, _counts(), total_pct=71.9
    )
    assert changes == ["min_total_pct: 64 -> 71"]
    assert "min_total_pct = 71" in text


def test_tighten_never_lowers_the_total_floor():
    """A dip may not drag the floor along; then it is no longer a ratchet."""
    text, changes = ratchet.rewrite_baseline(
        BASELINE_WITH_TOTAL, _counts(), total_pct=50.0
    )
    assert changes == []
    assert "min_total_pct = 64" in text


def test_tighten_ignores_a_rise_inside_the_same_whole_percent():
    """64.7 -> 64.9 is noise; a PR per week for that is unreadable."""
    _, changes = ratchet.rewrite_baseline(
        BASELINE_WITH_TOTAL, _counts(), total_pct=64.98
    )
    assert changes == []


def test_tighten_does_both_axes_in_one_pass():
    text, changes = ratchet.rewrite_baseline(
        BASELINE_WITH_TOTAL, _counts(F401=1), total_pct=70.2
    )
    assert changes == ["F401: 19 -> 1", "min_total_pct: 64 -> 70"]
    assert "F401   = 1" in text and "min_total_pct = 70" in text


# --- lighthouse: the directories, the command and the base from the config -------

from tests.pack.python._testkit import MINIMAL_TOML

# ratchet reads lighthouse.toml through the binary of this checkout (#274).
pytestmark = pytest.mark.usefixtures("lighthouse_bin")


def _config(tmp_path: Path, monkeypatch, extra: str) -> None:
    path = tmp_path / "lighthouse.toml"
    path.write_text(MINIMAL_TOML + extra, encoding="utf-8")
    monkeypatch.setenv("LIGHTHOUSE_TOML", str(path))


DIRS = '\n[python]\nsource_dirs = ["lib"]\nlint_dirs = ["lib", "t"]\n'


def test_dirs_from_config(tmp_path, monkeypatch):
    _config(tmp_path, monkeypatch, DIRS)
    root = _complexipy_root(tmp_path)
    (root / ".ruff-version").write_text("0.16.4\n", encoding="utf-8")
    seen: list[list[str]] = []

    def fake_run(argv, **kwargs):
        seen.append(list(argv))
        if "--output" in argv:
            Path(argv[argv.index("--output") + 1]).write_text("[]", encoding="utf-8")
        return subprocess.CompletedProcess(argv, 0, stdout="[]", stderr="")

    monkeypatch.setattr(ratchet.subprocess, "run", _keep_lighthouse(fake_run))
    ratchet.count_ruff(root)
    ratchet.count_complexipy(root)
    ruff, complexipy = seen
    assert ruff[-2:] == ["lib", "t"]
    assert str(root / "lib") in complexipy and str(root / "t") in complexipy
    assert str(root / "src") not in complexipy
    argv = ratchet.coverage_argv()
    assert "--cov=lib" in argv and "--cov=src" not in argv


def test_coverage_argv_default():
    assert ratchet.coverage_argv() == [
        "uv",
        "run",
        "pytest",
        "-q",
        "--cov=src",
        "--cov-report=json:coverage.json",
    ]


def test_coverage_command_from_config(tmp_path, monkeypatch):
    _config(
        tmp_path,
        monkeypatch,
        DIRS + "coverage_command = \"uv run pytest tests/unit -m 'not slow'\"\n",
    )
    assert ratchet.coverage_argv() == [
        "uv",
        "run",
        "pytest",
        "tests/unit",
        "-m",
        "not slow",
        "--cov=lib",
        "--cov-report=json:coverage.json",
    ]


def test_coverage_diff_follows_source_dirs(tmp_path, monkeypatch):
    _config(tmp_path, monkeypatch, DIRS)
    root = _repo_with_baseline(tmp_path, 0)
    seen: dict = {}

    def fake_git(_root, args):
        seen["args"] = args
        raise SystemExit("stopped after the diff")

    monkeypatch.setattr(ratchet, "_merge_base", lambda _root, _ref: "abc")
    monkeypatch.setattr(ratchet, "_git", fake_git)
    with pytest.raises(SystemExit):
        ratchet.cmd_coverage(root, "origin/main", None)
    assert seen["args"] == ["diff", "--unified=0", "abc..HEAD", "--", "lib"]


@pytest.mark.parametrize(
    ("extra", "base"),
    [("", "origin/main"), ('default_branch = "trunk"\n', "origin/trunk")],
)
def test_base_follows_default_branch(tmp_path, monkeypatch, extra, base):
    path = tmp_path / "lighthouse.toml"
    path.write_text(MINIMAL_TOML + extra, encoding="utf-8")
    monkeypatch.setenv("LIGHTHOUSE_TOML", str(path))
    seen: dict = {}
    monkeypatch.setattr(ratchet, "repo_root", lambda: tmp_path)
    monkeypatch.setattr(
        ratchet, "cmd_coverage", lambda root, ref, report: seen.setdefault("ref", ref) and 0
    )
    ratchet.main(["coverage"])
    assert seen["ref"] == base


def test_an_explicit_base_wins(tmp_path, monkeypatch):
    seen: dict = {}
    monkeypatch.setattr(ratchet, "repo_root", lambda: tmp_path)
    monkeypatch.setattr(
        ratchet, "cmd_coverage", lambda root, ref, report: seen.setdefault("ref", ref) and 0
    )
    ratchet.main(["coverage", "--base", "upstream/dev"])
    assert seen["ref"] == "upstream/dev"


def test_a_broken_config_is_red(tmp_path, monkeypatch):
    _config(tmp_path, monkeypatch, '\n[python]\nsource_dirs = "src"\n')
    with pytest.raises(SystemExit, match="ratchet: .*python.source_dirs"):
        ratchet.coverage_argv()


@pytest.mark.parametrize("key", ["source_dirs", "lint_dirs"])
def test_an_empty_dir_list_is_red(tmp_path, monkeypatch, key):
    """`[]` would run ruff, complexipy and `git diff --` over the whole repository and
    pytest without `--cov`: stop instead, and name the key."""
    _config(tmp_path, monkeypatch, f"\n[python]\n{key} = []\n")
    with pytest.raises(SystemExit, match=f"ratchet: python.{key} is empty"):
        ratchet._dirs(f"python.{key}")


def test_a_dir_list_comes_back_as_a_list(tmp_path, monkeypatch):
    """`lighthouse config --json` keeps a list key a list; plain output would be one string."""
    _config(tmp_path, monkeypatch, '\n[python]\nsource_dirs = ["a b", "c"]\n')
    assert ratchet._dirs("python.source_dirs") == ["a b", "c"]


def test_an_unset_key_names_the_key(tmp_path, monkeypatch):
    _config(tmp_path, monkeypatch, "")
    with pytest.raises(SystemExit, match="ratchet: python.nightly_workflow is not set in lighthouse.toml"):
        ratchet.setting("python.nightly_workflow")


def test_a_missing_binary_says_so(tmp_path, monkeypatch):
    _config(tmp_path, monkeypatch, DIRS)
    monkeypatch.setenv("PATH", str(tmp_path / "empty"))
    with pytest.raises(SystemExit, match="`lighthouse` is not on the PATH"):
        ratchet.setting("python.source_dirs")


def test_an_older_binary_is_not_read_as_unset(tmp_path, monkeypatch):
    """A binary without `config` exits 1 too; its message comes through, not "is not set"."""
    _config(tmp_path, monkeypatch, DIRS)
    stub = tmp_path / "bin" / "lighthouse"
    stub.parent.mkdir()
    stub.write_text('#!/bin/sh\necho \'Error: unknown command "config" for "lighthouse"\' >&2\nexit 1\n')
    stub.chmod(0o755)
    monkeypatch.setenv("PATH", f"{stub.parent}{os.pathsep}{os.environ['PATH']}")
    with pytest.raises(SystemExit, match="unknown command"):
        ratchet.setting("python.source_dirs")


def test_repo_root_from_env_or_git(tmp_path, monkeypatch):
    monkeypatch.setenv("LIGHTHOUSE_REPO_ROOT", "/elsewhere")
    assert ratchet.repo_root() == Path("/elsewhere")
    monkeypatch.delenv("LIGHTHOUSE_REPO_ROOT")
    repo = tmp_path / "repo"
    subprocess.run(["git", "init", "-q", str(repo)], check=True)
    (repo / "sub").mkdir()
    monkeypatch.chdir(repo / "sub")
    assert ratchet.repo_root().resolve() == repo.resolve()


def test_complexity_skill_path():
    path, _, rest = ratchet.COMPLEXITY_SKILL.partition(", section ")
    assert path == ".claude/skills/lighthouse-python-standard/SKILL.md"
    heading = rest.strip("`")
    skill = _SCRIPTS.parent / "skills" / "python-standard" / "claude" / "SKILL.md"
    assert heading in skill.read_text(encoding="utf-8").splitlines()


def _messages(path: Path) -> list[str]:
    """Every string literal in `path` except docstrings, which are not output (design choice 3
    of (b))."""
    import ast

    tree = ast.parse(path.read_text(encoding="utf-8"))
    docstrings = set()
    for node in ast.walk(tree):
        if isinstance(node, (ast.Module, ast.FunctionDef, ast.ClassDef)) and node.body:
            first = node.body[0]
            if isinstance(first, ast.Expr) and isinstance(first.value, ast.Constant):
                docstrings.add(id(first.value))
    return [
        node.value
        for node in ast.walk(tree)
        if isinstance(node, ast.Constant)
        and isinstance(node.value, str)
        and id(node) not in docstrings
    ]


@pytest.mark.parametrize("name", ["ratchet.py", "baseline.py", "diffcov.py"])
def test_output_is_english(name):
    """Every message and help text a person or a skill reads is English (V4)."""
    strings = _messages(_SCRIPTS / "quality" / name)
    for word in (" de ", " het ", " een ", " geen ", " niet ", " zou ", " ontbreekt", " onleesbaar"):
        hits = [t for t in strings if word in f" {t} "]
        assert not hits, (word, hits[:3])


# --- the live debt check (#387) ------------------------------------------------


class _FakeLookup:
    """A fake `IssueLookup`: counts calls and answers per issue number."""

    def __init__(self, answers):
        self.answers = answers
        self.calls: list[int] = []

    def __call__(self, issue: int) -> str:
        self.calls.append(issue)
        answer = self.answers[issue]
        if isinstance(answer, BaseException):
            raise answer
        return answer


def _exclusions(*pairs):
    return [bl.Exclusion(path, issue) for path, issue in pairs]


def test_check_open_issue_is_fine():
    lookup = _FakeLookup({644: "open"})
    assert ratchet.check_exclusion_issues(_exclusions(("src/generated/", 644)), lookup) == []


def test_check_closed_issue_fails():
    lookup = _FakeLookup({644: "closed"})
    lines = ratchet.check_exclusion_issues(_exclusions(("src/generated/", 644)), lookup)
    assert len(lines) == 1
    assert "src/generated/" in lines[0]
    assert "#644" in lines[0]
    assert "closed" in lines[0]


def test_check_unreadable_issue_fails():
    lookup = _FakeLookup({644: RuntimeError("exit 1: not found")})
    lines = ratchet.check_exclusion_issues(_exclusions(("src/generated/", 644)), lookup)
    assert len(lines) == 1
    assert "#644 is unreadable" in lines[0]
    assert "exit 1: not found" in lines[0]


def test_check_no_exclusions_makes_no_call():
    lookup = _FakeLookup({})
    assert ratchet.check_exclusion_issues([], lookup) == []
    assert lookup.calls == []


@pytest.mark.parametrize("answer", ["open\n", "OPEN", " Open "])
def test_check_accepts_open_after_strip_and_lower(answer):
    lookup = _FakeLookup({644: answer})
    assert ratchet.check_exclusion_issues(_exclusions(("src/generated/", 644)), lookup) == []


@pytest.mark.parametrize("answer", ["opened", ""])
def test_check_unknown_value_fails_closed(answer):
    lookup = _FakeLookup({644: answer})
    assert len(ratchet.check_exclusion_issues(_exclusions(("src/generated/", 644)), lookup)) == 1


def test_check_looks_up_each_issue_once_but_reports_per_exclusion():
    lookup = _FakeLookup({644: "closed"})
    lines = ratchet.check_exclusion_issues(
        _exclusions(("src/a/", 644), ("src/b/", 644)), lookup
    )
    assert lookup.calls == [644]
    assert len(lines) == 2
    assert "src/a/" in lines[0]
    assert "src/b/" in lines[1]


def _fake_run(monkeypatch, result):
    seen: dict = {}

    def run(argv, **kwargs):
        seen["argv"] = argv
        seen["kwargs"] = kwargs
        if isinstance(result, BaseException):
            raise result
        return result

    monkeypatch.setattr(ratchet.subprocess, "run", run)
    return seen


def test_lookup_issue_state_runs_the_forge_command(monkeypatch):
    seen = _fake_run(
        monkeypatch, subprocess.CompletedProcess([], 0, stdout="open\n", stderr="")
    )
    assert ratchet.lookup_issue_state(644) == "open\n"
    assert seen["argv"] == [
        "lighthouse", "forge", "issue", "view", "644", "--field", "state",
    ]
    assert seen["kwargs"]["timeout"] == 60


def test_lookup_issue_state_nonzero_exit_is_an_error(monkeypatch):
    _fake_run(
        monkeypatch, subprocess.CompletedProcess([], 1, stdout="", stderr="not found")
    )
    with pytest.raises(RuntimeError, match="not found"):
        ratchet.lookup_issue_state(644)


def test_lookup_issue_state_missing_binary_is_an_error(monkeypatch):
    _fake_run(monkeypatch, FileNotFoundError("lighthouse"))
    with pytest.raises(RuntimeError):
        ratchet.lookup_issue_state(644)


def test_lookup_issue_state_oserror_is_an_error(monkeypatch):
    _fake_run(monkeypatch, PermissionError("denied"))
    with pytest.raises(RuntimeError, match="denied"):
        ratchet.lookup_issue_state(644)


def test_load_missing_duplication_says_how(tmp_path):
    text = re.sub(r"\[duplication\][^\[]*", "", GOOD)
    with pytest.raises(bl.BaselineError, match=r"add `\[duplication\]` with `repeated_strings"):
        bl.load(write(tmp_path, text), ROOT)


def test_lookup_issue_state_timeout_is_an_error(monkeypatch):
    _fake_run(monkeypatch, subprocess.TimeoutExpired(["lighthouse"], 60))
    with pytest.raises(RuntimeError, match="60"):
        ratchet.lookup_issue_state(644)


def _repo_with_exclusion(tmp_path: Path) -> Path:
    (tmp_path / "src" / "generated").mkdir(parents=True)
    write(tmp_path, GOOD)
    return tmp_path


def test_cmd_coverage_red_on_closed_issue_before_measuring(tmp_path, monkeypatch, capsys):
    root = _repo_with_exclusion(tmp_path)

    def boom(*_args):
        raise AssertionError("must not measure")

    monkeypatch.setattr(ratchet, "_acquire_report", boom)
    monkeypatch.setattr(ratchet, "_merge_base", boom)
    rc = ratchet.cmd_coverage(
        root, "origin/main", None, lookup=_FakeLookup({644: "closed"})
    )
    assert rc == 1
    err = capsys.readouterr().err
    assert "ratchet: coverage.exclude: src/generated/ points to #644, which is closed" in err


def test_cmd_coverage_without_exclusions_needs_no_lookup(tmp_path, monkeypatch):
    root = _repo_with_baseline(tmp_path, 0)

    class Stop(Exception):
        pass

    def stop(*_args):
        raise Stop

    monkeypatch.setattr(ratchet, "_merge_base", stop)
    lookup = _FakeLookup({})
    with pytest.raises(Stop):
        ratchet.cmd_coverage(root, "origin/main", None, lookup=lookup)
    assert lookup.calls == []
