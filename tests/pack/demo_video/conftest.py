"""Shared setup for the tests of `pack/demo-video`.

The engine modules are not a package: `engine_dir` is put on `sys.path` so a test can
`import story`. A test that needs `ffmpeg` or Chromium carries the marker `needs_ffmpeg` or
`needs_chromium`; without the tool it skips locally and fails in CI (`CI` set).
"""

import os
import shutil
import sys
from pathlib import Path

import pytest

os.environ["PYTHONDONTWRITEBYTECODE"] = "1"
sys.dont_write_bytecode = True

REPO = Path(__file__).resolve().parents[3]
ENGINE_DIR = REPO / "pack" / "demo-video" / "scripts" / "demo_video"

if str(ENGINE_DIR) not in sys.path:
    sys.path.insert(0, str(ENGINE_DIR))


def skip_or_fail(reason: str) -> None:
    """Skip the test locally; fail it in CI, where a missing tool must not hide a test."""
    if os.environ.get("CI"):
        pytest.fail(reason, pytrace=False)
    pytest.skip(reason)


def _chromium_missing() -> str | None:
    try:
        from playwright.sync_api import sync_playwright  # noqa: PLC0415
    except ImportError:
        return "playwright is not installed"
    try:
        with sync_playwright() as p:
            if Path(p.chromium.executable_path).exists():
                return None
    except Exception as error:  # noqa: BLE001 - any failure means no usable browser
        return f"Chromium cannot start: {error}"
    return "Chromium is not installed (run: playwright install chromium)"


_chromium_reason: list[str | None] = []


def pytest_configure(config: pytest.Config) -> None:
    config.addinivalue_line("markers", "needs_ffmpeg: needs ffmpeg and ffprobe on PATH")
    config.addinivalue_line("markers", "needs_chromium: needs an installed Chromium for Playwright")


def pytest_runtest_setup(item: pytest.Item) -> None:
    if item.get_closest_marker("needs_ffmpeg") and not (
        shutil.which("ffmpeg") and shutil.which("ffprobe")
    ):
        skip_or_fail("ffmpeg/ffprobe not found on PATH")
    if item.get_closest_marker("needs_chromium"):
        if not _chromium_reason:
            _chromium_reason.append(_chromium_missing())
        if _chromium_reason[0]:
            skip_or_fail(_chromium_reason[0])


@pytest.fixture
def engine_dir() -> Path:
    """The directory with the engine modules."""
    return ENGINE_DIR
