"""A demo video recorded against a real environment: `lighthouse serve` of this checkout.

`lighthouse serve --help`: `--addr` (default `127.0.0.1:8127`) is the address to listen on,
`--db` the SQLite database (default: the lighthouse data directory). `serve` also reads
`host.toml` (`$LIGHTHOUSE_HOST_TOML`, else under `$HOME`) and the forge from
`$LIGHTHOUSE_FORGE_REPO`/`$LIGHTHOUSE_FORGE_URL` and the GitHub tokens, so the fixture points
`HOME`, the XDG directories and the lighthouse data and state directories at `tmp_path` and
drops those variables. It starts without any forge configuration. CI builds no `web/dist`, so
the server shows the embedded placeholder page; locally the full UI may run. `record.py` only
waits for `body`, so both are fine.

The video is silent (`build --silent`, no voice) and nothing is published: the engine never
calls `gh`, and `output/` holds the result files and nothing named for a publish or release.
"""

import os
import re
import shutil
import socket
import subprocess
import time
import urllib.error
import urllib.request
from pathlib import Path

import pytest
import story
import verify

from tests.pack.demo_video.test_end_to_end import ENGINE, cli, ok

REAL_ENV = Path(__file__).resolve().parent / "real_env"
BADGE = "Fictieve gegevens"
DROPPED = (
    "GITHUB_TOKEN",
    "GH_TOKEN",
    "LIGHTHOUSE_FORGE_REPO",
    "LIGHTHOUSE_FORGE_URL",
    "LIGHTHOUSE_HOST_TOML",
)
TEXT_SUFFIXES = (".srt", ".vtt", ".html", ".md", ".json")


def free_port() -> int:
    with socket.socket(socket.AF_INET, socket.SOCK_STREAM) as sock:
        sock.bind(("127.0.0.1", 0))
        return sock.getsockname()[1]


def isolated_env(root: Path) -> dict[str, str]:
    """The environment without forge or token, with every home and data directory in `root`."""
    env = {k: v for k, v in os.environ.items() if k not in DROPPED}
    env.update(
        HOME=str(root / "home"),
        XDG_CONFIG_HOME=str(root / "config"),
        XDG_DATA_HOME=str(root / "data"),
        XDG_STATE_HOME=str(root / "state"),
        LIGHTHOUSE_DATA=str(root / "data" / "lighthouse"),
        LIGHTHOUSE_STATE_DIR=str(root / "state" / "lighthouse"),
    )
    for key in ("HOME", "XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_STATE_HOME"):
        Path(env[key]).mkdir(parents=True, exist_ok=True)
    return env


def wait_until_up(url: str, process: subprocess.Popen, seconds: float = 20.0) -> None:
    deadline = time.monotonic() + seconds
    while time.monotonic() < deadline:
        if process.poll() is not None:
            out, err = process.communicate()
            pytest.fail(f"lighthouse serve stopped with {process.returncode}: {out}{err}")
        try:
            with urllib.request.urlopen(url, timeout=1) as response:  # noqa: S310 - loopback
                if response.status == 200:
                    return
        except (urllib.error.URLError, ConnectionError, TimeoutError):
            pass
        time.sleep(0.1)
    pytest.fail(f"lighthouse serve did not answer on {url} within {seconds:.0f} s")


@pytest.fixture
def serve_url(tmp_path, lighthouse_bin):
    """`lighthouse serve` of this checkout on a free loopback port, in a temporary repo."""
    root = tmp_path / "serve"
    repo = root / "repo"
    env = isolated_env(root)
    subprocess.run(["git", "init", "-q", "-b", "main", str(repo)], check=True, env=env)
    addr = f"127.0.0.1:{free_port()}"
    url = f"http://{addr}/"
    process = subprocess.Popen(
        [str(lighthouse_bin), "serve", "--addr", addr, "--db", str(tmp_path / "l.db")],
        cwd=repo,
        env=env,
        stdin=subprocess.DEVNULL,
        stdout=subprocess.PIPE,
        stderr=subprocess.PIPE,
        text=True,
    )
    try:
        wait_until_up(url, process)
        yield url
    finally:
        process.terminate()
        try:
            process.communicate(timeout=10)
        except subprocess.TimeoutExpired:
            process.kill()
            process.communicate()


def test_real_env_story_passes_check():
    assert story.parse((REAL_ENV / "story.md").read_text(encoding="utf-8")).data == "real"
    done = cli("check", REAL_ENV)
    assert done.returncode == 0, done.stdout + done.stderr


def test_engine_never_calls_gh():
    """Nothing is published: no engine module runs `gh` or mentions `gh release`."""
    modules = sorted(ENGINE.glob("*.py"))
    assert modules
    for module in modules:
        text = module.read_text(encoding="utf-8")
        assert not re.search(r"""["']gh["']""", text), module.name
        assert "gh release" not in text, module.name


@pytest.mark.needs_ffmpeg
@pytest.mark.needs_chromium
def test_record_against_real_environment(serve_url, tmp_path, monkeypatch):
    video = tmp_path / "echte-omgeving"
    shutil.copytree(REAL_ENV, video)
    probe = tmp_path / "badge.txt"
    monkeypatch.setenv("DEMO_VIDEO_BASE_URL", serve_url)
    monkeypatch.setenv("DEMO_VIDEO_BADGE_PROBE", str(probe))

    ok(cli("check", video))
    ok(cli("record", video))
    ok(cli("build", video, "--silent"))
    assert verify.ALL_GOOD in ok(cli("verify", video))

    output = video / "output"
    name = video.name
    assert (output / f"{name}.mp4").is_file()
    assert (output / f"{name}.srt").is_file()
    # `data: real`: the recorder put no badge on the page, and no text output names it.
    assert probe.read_text(encoding="utf-8") == "absent"
    for path in output.rglob("*"):
        if path.suffix in TEXT_SUFFIXES:
            assert BADGE not in path.read_text(encoding="utf-8"), path.name
    assert "sleutel nergens gevonden" in ok(cli("scan", video))
    # Nothing published: every result file is there, none is named for a publish or release.
    for label, path in verify.result_files(output, name).items():
        assert path.is_file(), label
    assert (output / "report.md").is_file()
    assert any((output / "frames").iterdir())
    for path in output.rglob("*"):
        assert not path.name.startswith(("publish", "release")), path.name
