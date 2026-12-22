"""The scripts `init` vendors under `.lighthouse/scripts/` must not fall under the linters of the
repo that installed them (#1041).

Ruff takes, per file, the nearest config. Without a `ruff.toml` next to the scripts, a repo
with `select = ["ALL"]` lints them with its own rules, and `fix = true` rewrites files that the
next `init --upgrade` puts back. These tests run the real ruff against a repo like that.
"""

import shutil
import subprocess
from pathlib import Path

import pytest

from tests.pack.python.conftest import PY_SCRIPTS

STRICT_PYPROJECT = (
    '[project]\nname = "strict"\n'
    '[tool.ruff]\nfix = true\n[tool.ruff.lint]\nselect = ["ALL"]\n'
)

pytestmark = pytest.mark.skipif(shutil.which("uvx") is None, reason="needs uvx for ruff")


def _strict_repo(tmp_path: Path) -> Path:
    shutil.copytree(PY_SCRIPTS, tmp_path / ".lighthouse" / "scripts")
    (tmp_path / "pyproject.toml").write_text(STRICT_PYPROJECT)
    return tmp_path


def _ruff(root: Path, *args: str) -> subprocess.CompletedProcess:
    return subprocess.run(
        ["uvx", "ruff", *args],
        cwd=root,
        capture_output=True,
        text=True,
        check=False,
    )


def test_scripts_ship_a_ruff_config():
    assert (PY_SCRIPTS / "ruff.toml").is_file()


def test_ruff_check_of_a_strict_repo_finds_nothing_in_the_scripts(tmp_path):
    root = _strict_repo(tmp_path)
    result = _ruff(root, "check", "--no-cache", ".")
    assert result.returncode == 0, result.stdout + result.stderr
    explicit = _ruff(root, "check", "--no-cache", ".lighthouse/scripts/quality/prcov.py")
    assert explicit.returncode == 0, explicit.stdout + explicit.stderr


def test_ruff_format_of_a_strict_repo_rewrites_no_script(tmp_path):
    root = _strict_repo(tmp_path)
    before = {p: p.read_bytes() for p in (root / ".lighthouse").rglob("*.py")}
    assert before
    for args in (("format", "."), ("check", "--fix", ".")):
        result = _ruff(root, *args)
        assert result.returncode == 0, result.stdout + result.stderr
    explicit = _ruff(root, "format", "--check", ".lighthouse/scripts/quality/prcov.py")
    assert explicit.returncode == 0, explicit.stdout + explicit.stderr
    assert {p: p.read_bytes() for p in before} == before
