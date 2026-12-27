"""`lighthouse init --pack demo-video` installs the skill and the engine, and only on request."""

from pathlib import Path


def test_init_pack_installs_skill(lighthouse_bin: Path, tmp_path: Path, init_repo) -> None:
    init_repo(lighthouse_bin, tmp_path, "--pack", "demo-video")
    for rel in (
        ".claude/skills/lighthouse-demo-video/SKILL.md",
        ".agents/skills/lighthouse-demo-video/SKILL.md",
        ".lighthouse/scripts/demo_video/demo_video.py",
    ):
        assert (tmp_path / rel).is_file(), rel


def test_init_without_option_skips_pack(lighthouse_bin: Path, tmp_path: Path, init_repo) -> None:
    result = init_repo(lighthouse_bin, tmp_path)
    assert "demo-video" not in result.stdout + result.stderr
    assert not (tmp_path / ".claude/skills/lighthouse-demo-video").exists()
    assert not (tmp_path / ".lighthouse/scripts/demo_video").exists()
