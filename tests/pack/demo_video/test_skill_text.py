"""The text of the skill agrees with the engine it drives.

`SKILL.md` names a reference per step, and every reference exists; `story-format.md` names every
field `story.py` reads; `fallbacks.md` names every exit code and gives each fallback its exit;
no Markdown link in the skill is absolute or points nowhere; every command, flag and config key
the skill names is one the engine has.
"""

import re
from pathlib import Path

import pytest
import story

REPO = Path(__file__).resolve().parents[3]
SKILL_DIR = REPO / "pack" / "demo-video" / "skills" / "demo-video"
SKILL = SKILL_DIR / "SKILL.md"
REFERENCES = SKILL_DIR / "references"
ENGINE = REPO / "pack" / "demo-video" / "scripts" / "demo_video" / "demo_video.py"
REFERENCE_NAMES = ("story-format", "narrative", "accessibility", "fallbacks", "publishing")

_LINK = re.compile(r"\[[^\]]*\]\(([^)\s]+)\)")
_TABLE_ROW = re.compile(r"^\|(.+)\|\s*$", re.MULTILINE)


_FENCE = re.compile(r"^```.*?^```", re.MULTILINE | re.DOTALL)


def _prose(path: Path) -> str:
    """The text of `path` without fenced code blocks, whose example links are not links."""
    return _FENCE.sub("", path.read_text(encoding="utf-8"))


def _skill_files() -> list[Path]:
    return [SKILL, *sorted(REFERENCES.glob("*.md"))]


def _engine_text() -> str:
    return ENGINE.read_text(encoding="utf-8")


def _exit_codes() -> dict[str, str]:
    """The exit codes from the docstring of `demo_video.py`: `0 good, 1 rejected, ...`."""
    match = re.search(r"Exit codes: (.+?)\.\n", _engine_text())
    assert match, "demo_video.py no longer documents its exit codes"
    return dict(re.findall(r"(\d) ([^,]+)", match.group(1)))


def _cells(row: str) -> list[str]:
    return [cell.strip() for cell in row.strip().strip("|").split("|")]


def test_every_reference_exists_and_skill_links_each_one() -> None:
    text = SKILL.read_text(encoding="utf-8")
    linked = set(_LINK.findall(text))
    for name in REFERENCE_NAMES:
        target = f"references/{name}.md"
        assert (SKILL_DIR / target).is_file(), f"{target} is missing"
        assert target in linked, f"SKILL.md does not link {target}"


@pytest.mark.parametrize("path", _skill_files(), ids=lambda path: path.name)
def test_links_are_relative_and_resolve(path: Path) -> None:
    for target in _LINK.findall(_prose(path)):
        assert not target.startswith(("/", "file:", "~")), f"{path.name}: absolute link {target}"
        assert not re.match(r"^[A-Za-z]:[\\/]", target), f"{path.name}: absolute link {target}"
        if re.match(r"^[a-z]+://", target) or target.startswith("#"):
            continue
        resolved = (path.parent / target.split("#", 1)[0]).resolve()
        assert resolved.exists(), f"{path.name}: link {target} points nowhere"


def test_story_format_names_every_field_and_value() -> None:
    text = (REFERENCES / "story-format.md").read_text(encoding="utf-8")
    rows = "\n".join(_TABLE_ROW.findall(text))
    names = [
        *story.FRONT_FIELDS,
        story.IGNORED_FRONT,
        *story.STEP_FIELDS,
        *story.TYPES,
        *story.DATA,
        *story.KINDS,
    ]
    missing = [name for name in names if f"`{name}`" not in rows]
    assert not missing, f"story-format.md has no table row for {missing}"
    for word in story.FORBIDDEN_WORDS:
        assert f'"{word}"' in text, f"story-format.md does not name the forbidden word {word!r}"


def test_story_format_documents_the_thousands_reading() -> None:
    text = (REFERENCES / "story-format.md").read_text(encoding="utf-8")
    # `1.500` is a thousands group, `0,600` a decimal: check the rule the doc states.
    assert story.number_values("1.500") == ["1500"]
    assert story.number_values("0,600") == ["0.600"]
    assert "`1.500`" in text
    assert "`0,600`" in text


def test_fallbacks_names_every_exit_code() -> None:
    text = (REFERENCES / "fallbacks.md").read_text(encoding="utf-8")
    rows = [_cells(row) for row in _TABLE_ROW.findall(text)]
    first_cells = {cells[0].strip("`") for cells in rows}
    missing = [code for code in _exit_codes() if code not in first_cells]
    assert not missing, f"fallbacks.md has no row for exit code {missing}"


def _fallback_table() -> tuple[int, list[list[str]]]:
    """The column of the exit and the rows of the table whose first column is `Failure`."""
    text = (REFERENCES / "fallbacks.md").read_text(encoding="utf-8")
    rows = [_cells(row) for row in _TABLE_ROW.findall(text)]
    header = next((cells for cells in rows if cells[0] == "Failure"), None)
    assert header is not None, "fallbacks.md has no table with a `Failure` column"
    start = rows.index(header) + 2  # skip the header and the `|---|` line
    table = []
    for cells in rows[start:]:
        if len(cells) != len(header):
            break
        table.append(cells)
    return header.index("Exit"), table


def test_every_fallback_row_gives_a_known_exit() -> None:
    column, table = _fallback_table()
    assert len(table) >= 11, "the fallback table of the spec has eleven rows"
    codes = set(_exit_codes())
    for cells in table:
        found = set(re.findall(r"\d", cells[column]))
        assert found, f"fallback {cells[0]!r} names no exit"
        assert found <= codes, f"fallback {cells[0]!r} names unknown exit {found - codes}"


@pytest.mark.parametrize(
    ("failure", "code"),
    [
        ("No key", "0"),
        ("Key refused", "3"),
        ("Outage", "3"),
        ("Voice or model no longer exists", "3"),
        ("Model not supported", "1"),
        ("Key file readable", "1"),
        ("Key in a written file", "1"),
        ("Stale recording", "1"),
    ],
)
def test_fallback_exit_matches_the_engine(failure: str, code: str) -> None:
    """Task 11: every ElevenLabs failure is exit 3; the engine's own verdicts are exit 1."""
    column, table = _fallback_table()
    rows = [cells for cells in table if cells[0].startswith(failure)]
    assert rows, f"fallbacks.md has no row starting with {failure!r}"
    assert rows[0][column].strip("`") == code, f"{failure!r} must be exit {code}"


def test_commands_flags_and_config_keys_exist_in_the_engine() -> None:
    engine = _engine_text()
    commands = re.search(r"COMMANDS = \(([^)]*)\)", engine)
    assert commands
    known_commands = set(re.findall(r'"(\w+)"', commands.group(1)))
    known_flags = set(re.findall(r'add_argument\("(--[\w-]+)"', engine))
    keys = re.search(r"CONFIG_KEYS = \(([^)]*)\)", engine)
    assert keys
    config_keys = re.findall(r'"([\w.]+)"', keys.group(1))

    skill = SKILL.read_text(encoding="utf-8")
    for command in known_commands:
        assert f"`{command}`" in skill, f"SKILL.md does not name the command {command}"
    for key in config_keys:
        assert key in skill, f"SKILL.md does not name the config key {key}"
    assert "uv run --script .lighthouse/scripts/demo_video/demo_video.py" in skill

    for path in _skill_files():
        # `uv run --script` starts the engine; every other flag must be one of the engine's.
        text = path.read_text(encoding="utf-8").replace("uv run --script", "uv run")
        for flag in set(re.findall(r"(?<![\w-])--[a-z][\w-]*", text)):
            assert flag in known_flags, f"{path.name} names {flag}, which demo_video.py does not have"
        for command in re.findall(r"demo_video\.py (\w+)", text):
            assert command in known_commands, f"{path.name} names unknown command {command}"


def test_skill_names_the_rules_the_spec_puts_in_it() -> None:
    text = SKILL.read_text(encoding="utf-8")
    for heading in ("## Fixed rules", "## Common mistakes"):
        assert heading in text, f"SKILL.md has no section {heading!r}"
    steps = re.findall(r"^### (\d)\. ", text, re.MULTILINE)
    assert steps == ["1", "2", "3", "4", "5", "6", "7"], f"SKILL.md has steps {steps}, not seven"
    for phrase in ("may be shared", "permission", "status", "button"):
        assert phrase in text, f"SKILL.md does not say {phrase!r}"


def test_story_format_documents_the_name_format() -> None:
    text = (REFERENCES / "story-format.md").read_text(encoding="utf-8")
    # Part keys, step names and overview keys become paths under `work/`: the doc states the rule.
    assert f"`{story.NAME.pattern}`" in text
    assert story.NAME_RULE in text
