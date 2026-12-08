"""Repeated string literals: `repeated_strings.py`."""

from __future__ import annotations

import os
import subprocess
import sys
import textwrap
from pathlib import Path

import pytest

_SCRIPTS = Path(__file__).resolve().parents[3] / "pack" / "python" / "scripts"
if str(_SCRIPTS) not in sys.path:
    sys.path.insert(0, str(_SCRIPTS))

from quality import repeated_strings as rs


def lits(src: str) -> rs.Counter[str]:
    return rs.count_literals(textwrap.dedent(src))


@pytest.mark.parametrize(
    ("src", "literal"),
    [
        ('if status == "pending":\n    pass\n', "pending"),
        ('if x in ("open", "closed"):\n    pass\n', "closed"),
        ('d = {"status": 1}\n', "status"),
        ('v = row["status"]\n', "status"),
        ('v = d["a", "b"]\n', "a"),
        ('v = d["a", "b"]\n', "b"),
        ('match x:\n    case "pending":\n        pass\n', "pending"),
        ('match x:\n    case "a" | "b":\n        pass\n', "b"),
        ('match x:\n    case Point(kind="x"):\n        pass\n', "x"),
        ('match x:\n    case [1, "x"]:\n        pass\n', "x"),
        ('match x:\n    case {"kind": "push"}:\n        pass\n', "kind"),
        ('match x:\n    case {"kind": "push"}:\n        pass\n', "push"),
        ("s = f\"{row['status']}\"\n", "status"),
    ],
)
def test_counts(src: str, literal: str) -> None:
    assert lits(src)[literal] == 1


def test_match_class_keyword_name_is_not_a_literal() -> None:
    assert "kind" not in lits('match x:\n    case Point(kind="x"):\n        pass\n')


@pytest.mark.parametrize(
    ("src", "literal"),
    [
        ('"""pending"""\ndef f():\n    """pending"""\n', "pending"),
        ('s = f"pending {x}"\n', "pending"),
        ('log.info("pending")\n', "pending"),
        ('open(p, encoding="utf-8")\n', "utf-8"),
        ('x = "pending"\n', "pending"),
        ('def f():\n    return "pending"\n', "pending"),
        ('if x == "":\n    pass\n', ""),
        ('def f(a: dict["k", int]) -> dict["r", int]:\n    pass\n', "k"),
        ('def f(a: dict["k", int]) -> dict["r", int]:\n    pass\n', "r"),
        ('x: dict["k", int] = {}\n', "k"),
        ('x: Literal["a"] = "b"\n', "a"),
        ('Status = Literal["open", "closed"]\n', "open"),
        ('Status = Literal["open", "closed"]\n', "closed"),
        ('Status = typing.Literal["open"]\n', "open"),
        ('x: "Foo" = 1\n', "Foo"),
    ],
)
def test_does_not_count(src: str, literal: str) -> None:
    assert lits(src)[literal] == 0


def test_dict_unpacking_does_not_crash() -> None:
    c = lits('d = {**base, "k": 1}\n')
    assert c == {"k": 1}


def test_syntax_error_names_path_version_and_advice() -> None:
    with pytest.raises(rs.RepeatedStringsError) as exc:
        rs.count_literals("def (:\n", "pkg/bad.py")
    msg = str(exc.value)
    assert "pkg/bad.py" in msg
    assert sys.version in msg
    assert "uv run python" in msg


def test_undecodable_bytes_name_the_path() -> None:
    src = b"# coding: utf-8\nx = '" + bytes([0xFF]) + b"'\n"
    with pytest.raises(rs.RepeatedStringsError, match=r"pkg/enc\.py"):
        rs.count_literals(src, "pkg/enc.py")


def _git_repo(root: Path, files: dict[str, str]) -> Path:
    root.mkdir(parents=True, exist_ok=True)
    subprocess.run(["git", "-C", str(root), "init", "-q"], check=True)
    for name, text in files.items():
        p = root / name
        p.parent.mkdir(parents=True, exist_ok=True)
        p.write_text(text, encoding="utf-8")
    return root


def _uses(n: int) -> str:
    return "".join('if a == "pending":\n    pass\n' for _ in range(n))


def test_two_occurrences_are_not_repeated(tmp_path: Path) -> None:
    root = _git_repo(tmp_path, {"a.py": _uses(2)})
    assert rs.measure(root, ["."]).total == 0


def test_three_occurrences_are_repeated(tmp_path: Path) -> None:
    root = _git_repo(tmp_path, {"a.py": _uses(3)})
    m = rs.measure(root, ["."])
    assert m.total == 3
    assert m.repeats["a.py"]["pending"] == 3


def test_two_literals_each_three_times(tmp_path: Path) -> None:
    src = _uses(3) + _uses(3).replace("pending", "closed")
    root = _git_repo(tmp_path, {"a.py": src})
    assert rs.measure(root, ["."]).total == 6


def test_threshold_is_per_file(tmp_path: Path) -> None:
    root = _git_repo(tmp_path, {"a.py": _uses(2), "b.py": _uses(1)})
    assert rs.measure(root, ["."]).total == 0


def test_gitignored_file_is_skipped(tmp_path: Path) -> None:
    root = _git_repo(tmp_path, {"a.py": _uses(3), ".gitignore": "a.py\n"})
    assert rs.measure(root, ["."]).total == 0


def test_untracked_file_counts(tmp_path: Path) -> None:
    root = _git_repo(tmp_path, {"a.py": _uses(3)})
    assert rs.measure(root, ["."]).total == 3


def test_staged_then_deleted_file_is_skipped(tmp_path: Path) -> None:
    root = _git_repo(tmp_path, {"a.py": _uses(3), "b.py": _uses(3)})
    subprocess.run(["git", "-C", str(root), "add", "a.py", "b.py"], check=True)
    (root / "a.py").unlink()
    assert rs.measure(root, ["."]).total == 3


def test_non_python_file_is_skipped(tmp_path: Path) -> None:
    root = _git_repo(tmp_path, {"x.txt": _uses(3)})
    assert rs.measure(root, ["."]).total == 0


def test_failed_git_ls_files_raises(tmp_path: Path) -> None:
    (tmp_path / "plain").mkdir()
    with pytest.raises(rs.RepeatedStringsError):
        rs.measure(tmp_path / "plain", ["."])


def test_unreadable_syntax_error_in_file_names_path(tmp_path: Path) -> None:
    root = _git_repo(tmp_path, {"bad.py": "def (:\n"})
    with pytest.raises(rs.RepeatedStringsError, match=r"bad\.py"):
        rs.measure(root, ["."])


def test_new_repeated_status_raises_total(tmp_path: Path) -> None:
    root = _git_repo(tmp_path, {"a.py": _uses(2)})
    before = rs.measure(root, ["."]).total
    (root / "a.py").write_text(_uses(3), encoding="utf-8")
    assert rs.measure(root, ["."]).total > before


def test_locations_truncates() -> None:
    m = rs.Measurement(total=6, repeats={"a.py": {"x": 3}, "b.py": {"y": 3}})
    out = rs.locations(m, 1)
    assert '    a.py: "x" x3' in out
    assert "… and 1 more" in out
    assert "b.py" not in out


def test_locations_escapes_newlines_and_quotes() -> None:
    m = rs.Measurement(total=3, repeats={"a.py": {'a\n"b': 3}})
    out = rs.locations(m, 5)
    assert out.count("\n") == 0
    assert '"a\\n\\"b" x3' in out


def test_non_utf8_filename_does_not_crash(tmp_path: Path) -> None:
    root = _git_repo(tmp_path, {})
    name = b"caf\xe9.py"
    try:
        with open(os.fsencode(root) + b"/" + name, "w", encoding="utf-8") as fh:
            fh.write(_uses(3))
    except OSError:
        pytest.skip("filesystem rejects non-UTF-8 names")
    m = rs.measure(root, ["."])
    assert m.total == 3
