"""`lighthouse init --pack demo-video` installs the skill and the engine, and only on request."""

import os
import subprocess
from pathlib import Path

import pytest

REPO = Path(__file__).resolve().parents[3]


@pytest.fixture(scope="session")
def lighthouse_bin(tmp_path_factory: pytest.TempPathFactory) -> Path:
    binary = tmp_path_factory.mktemp("bin") / "lighthouse"
    subprocess.run(
        ["go", "build", "-o", str(binary), "./cmd/lighthouse"],
        cwd=REPO,
        check=True,
        capture_output=True,
        text=True,
    )
    return binary


def _init(binary: Path, root: Path, *args: str) -> subprocess.CompletedProcess:
    # With an admin token init proposes GitHub security settings: keep the token out.
    env = {k: v for k, v in os.environ.items() if k not in ("GITHUB_TOKEN", "GH_TOKEN")}
    subprocess.run(["git", "init", "-q", "-b", "main", str(root)], check=True)
    return subprocess.run(
        [str(binary), "init", "--yes", *args],
        env=env,
        cwd=root,
        stdin=subprocess.DEVNULL,
        capture_output=True,
        text=True,
        check=True,
    )


def test_init_pack_installs_skill(lighthouse_bin: Path, tmp_path: Path) -> None:
    _init(lighthouse_bin, tmp_path, "--pack", "demo-video")
    for rel in (
        ".claude/skills/lighthouse-demo-video/SKILL.md",
        ".agents/skills/lighthouse-demo-video/SKILL.md",
        ".lighthouse/scripts/demo_video/demo_video.py",
    ):
        assert (tmp_path / rel).is_file(), rel


def test_init_without_option_skips_pack(lighthouse_bin: Path, tmp_path: Path) -> None:
    result = _init(lighthouse_bin, tmp_path)
    assert "demo-video" not in result.stdout + result.stderr
    assert not (tmp_path / ".claude/skills/lighthouse-demo-video").exists()
    assert not (tmp_path / ".lighthouse/scripts/demo_video").exists()
