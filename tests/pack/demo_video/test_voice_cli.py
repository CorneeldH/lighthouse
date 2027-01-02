"""The `voice` command of `demo_video.py`: wiring of config, key and options."""

import json

import httpx

import demo_video
import voice

STORY = """---
title: Titel
title_en: Title
summary: Samenvatting.
summary_en: Summary.
type: application
data: fictional
---

## deel: Het deel

### s1
nl: Een zin.
en: A sentence.
"""


def prepare(tmp_path, monkeypatch, home):
    (tmp_path / "story.md").write_text(STORY)
    monkeypatch.delenv("ELEVENLABS_API_KEY", raising=False)
    monkeypatch.setattr(demo_video.Path, "home", lambda: home)
    monkeypatch.setattr(demo_video, "read_config", lambda key, cwd=None: key.rsplit(".", 1)[1])
    monkeypatch.setattr(demo_video, "read_optional_config", lambda key, cwd=None: None)


def test_voice_without_key_is_silent_exit_0(tmp_path, monkeypatch):
    prepare(tmp_path, monkeypatch, tmp_path / "home")
    assert demo_video.main(["voice", str(tmp_path)]) == 0
    state = json.loads((tmp_path / "work" / "state.json").read_text())
    assert state == {"voice": "silent-no-key"}


def test_voice_estimate_needs_no_key(tmp_path, monkeypatch, capsys):
    prepare(tmp_path, monkeypatch, tmp_path / "home")
    assert demo_video.main(["voice", str(tmp_path), "--estimate"]) == 0
    assert "8 tekens" in capsys.readouterr().out
    assert not (tmp_path / "work").exists()


def test_voice_refuses_readable_key_file(tmp_path, monkeypatch, capsys):
    home = tmp_path / "home"
    path = home / ".config" / "lighthouse" / "elevenlabs.env"
    path.parent.mkdir(parents=True)
    path.write_text("ELEVENLABS_API_KEY=sk-test-123\n")
    path.chmod(0o644)
    prepare(tmp_path, monkeypatch, home)
    assert demo_video.main(["voice", str(tmp_path)]) == 1
    captured = capsys.readouterr()
    assert "sk-test-123" not in captured.out + captured.err
    assert not (tmp_path / "work").exists()


def test_voice_refuses_non_ascii_key_exit_1(tmp_path, monkeypatch, capsys):
    prepare(tmp_path, monkeypatch, tmp_path / "home")
    monkeypatch.setenv("ELEVENLABS_API_KEY", "sk-tëst-123")
    assert demo_video.main(["voice", str(tmp_path)]) == 1
    captured = capsys.readouterr()
    assert "sk-tëst-123" not in captured.out + captured.err
    assert not (tmp_path / "work").exists()


def test_voice_config_missing_is_exit_3(tmp_path, monkeypatch):
    prepare(tmp_path, monkeypatch, tmp_path / "home")
    def missing(key, cwd=None):
        raise demo_video.ConfigError(f"lighthouse config {key} geeft geen waarde; te oud?")

    monkeypatch.setattr(demo_video, "read_config", missing)
    assert demo_video.main(["voice", str(tmp_path)]) == 3


def test_read_config_strips_key_from_environment(monkeypatch):
    seen = {}

    class Done:
        returncode = 0
        stdout = "value\n"

    def fake_run(command, **kwargs):
        seen.update(command=command, env=kwargs["env"])
        return Done()

    monkeypatch.setenv("ELEVENLABS_API_KEY", "sk-test-123")
    monkeypatch.setattr(demo_video.subprocess, "run", fake_run)
    assert demo_video.read_config("demo_video.voice_id") == "value"
    assert seen["command"] == ["lighthouse", "config", "demo_video.voice_id"]
    assert "ELEVENLABS_API_KEY" not in seen["env"]
    assert voice.KEY_VARIABLE == "ELEVENLABS_API_KEY"


SCAN_KEY = "sk-scan-fictief-0000"


def scan_video(tmp_path, monkeypatch, key=SCAN_KEY):
    prepare(tmp_path, monkeypatch, tmp_path / "home")
    monkeypatch.setenv("ELEVENLABS_API_KEY", key)
    (tmp_path / "output").mkdir()
    (tmp_path / "output" / "nl.srt").write_text("1\n00:00:00,000 --> 00:00:01,000\nEen zin.\n")
    return tmp_path


def test_scan_clean_video_passes(tmp_path, monkeypatch, capsys):
    video = scan_video(tmp_path, monkeypatch)
    assert demo_video.main(["scan", str(video)]) == 0
    assert "sleutel nergens gevonden" in capsys.readouterr().out


def test_scan_fails_when_key_in_srt(tmp_path, monkeypatch, capsys):
    video = scan_video(tmp_path, monkeypatch)
    (video / "output" / "nl.srt").write_text(f"Eén zin {SCAN_KEY}\n")
    assert demo_video.main(["scan", str(video)]) == 1
    assert "sleutel gevonden in: output/nl.srt" in capsys.readouterr().out


def test_scan_fails_when_key_inside_mp4_bytes(tmp_path, monkeypatch, capsys):
    video = scan_video(tmp_path, monkeypatch)
    (video / "output" / "video.mp4").write_bytes(b"\x00\x01" + SCAN_KEY.encode() + b"\xff")
    assert demo_video.main(["scan", str(video)]) == 1
    assert "output/video.mp4" in capsys.readouterr().out


def test_scan_walks_beyond_output(tmp_path, monkeypatch, capsys):
    video = scan_video(tmp_path, monkeypatch)
    (video / "work").mkdir()
    (video / "work" / "log.txt").write_text(SCAN_KEY)
    assert demo_video.main(["scan", str(video)]) == 1
    assert "work/log.txt" in capsys.readouterr().out


def test_scan_exit_3_without_output_dir(tmp_path, monkeypatch, capsys):
    video = scan_video(tmp_path, monkeypatch)
    (video / "output" / "nl.srt").unlink()
    (video / "output").rmdir()
    assert demo_video.main(["scan", str(video)]) == 3
    assert "output" in capsys.readouterr().err


def test_scan_exit_2_with_empty_key(tmp_path, monkeypatch, capsys):
    video = scan_video(tmp_path, monkeypatch, key="")
    assert demo_video.main(["scan", str(video)]) == 2
    assert "geen sleutel ingesteld, niets te scannen" in capsys.readouterr().err


def test_scan_exit_2_with_too_short_key(tmp_path, monkeypatch, capsys):
    video = scan_video(tmp_path, monkeypatch, key="abc")
    assert demo_video.main(["scan", str(video)]) == 2
    err = capsys.readouterr().err
    assert "geen bruikbare sleutel" in err
    assert "niets te scannen" not in err


def test_scan_exit_2_with_open_key_file_says_unusable(tmp_path, monkeypatch, capsys):
    video = scan_video(tmp_path, monkeypatch)
    monkeypatch.delenv("ELEVENLABS_API_KEY")
    path = tmp_path / "home" / ".config" / "lighthouse" / "elevenlabs.env"
    path.parent.mkdir(parents=True)
    path.write_text(f"ELEVENLABS_API_KEY={SCAN_KEY}\n")
    path.chmod(0o644)
    assert demo_video.main(["scan", str(video)]) == 2
    err = capsys.readouterr().err
    assert "geen bruikbare sleutel" in err
    assert "niets te scannen" not in err
    assert SCAN_KEY not in err


def test_scan_never_prints_the_key(tmp_path, monkeypatch, capsys):
    video = scan_video(tmp_path, monkeypatch)
    (video / "output" / "nl.srt").write_text(SCAN_KEY)
    demo_video.main(["scan", str(video)])
    seen = capsys.readouterr()
    assert SCAN_KEY not in seen.out + seen.err


def test_scan_reads_key_from_key_file(tmp_path, monkeypatch, capsys):
    video = scan_video(tmp_path, monkeypatch)
    monkeypatch.delenv("ELEVENLABS_API_KEY")
    home = tmp_path.parent / f"{tmp_path.name}-home"
    monkeypatch.setattr(demo_video.Path, "home", lambda: home)
    path = home / ".config" / "lighthouse" / "elevenlabs.env"
    path.parent.mkdir(parents=True)
    path.write_text(f"ELEVENLABS_API_KEY={SCAN_KEY}\n")
    path.chmod(0o600)
    (video / "output" / "nl.srt").write_text(SCAN_KEY)
    assert demo_video.main(["scan", str(video)]) == 1
    seen = capsys.readouterr()
    assert "output/nl.srt" in seen.out
    assert SCAN_KEY not in seen.out + seen.err


def test_scan_key_length_boundary(tmp_path, monkeypatch):
    video = scan_video(tmp_path, monkeypatch, key="a" * 7)
    assert demo_video.main(["scan", str(video)]) == 2
    monkeypatch.setenv("ELEVENLABS_API_KEY", "a" * 8)
    assert demo_video.main(["scan", str(video)]) == 0


def test_scan_exit_3_when_a_file_cannot_be_read(tmp_path, monkeypatch, capsys):
    video = scan_video(tmp_path, monkeypatch)
    (video / "output" / "locked.bin").write_bytes(b"x")
    real = demo_video.Path.read_bytes

    def read_bytes(self):
        if self.name == "locked.bin":
            raise PermissionError(13, "Permission denied", str(self))
        return real(self)

    monkeypatch.setattr(demo_video.Path, "read_bytes", read_bytes)
    assert demo_video.main(["scan", str(video)]) == 3
    assert "locked.bin" in capsys.readouterr().err


# --- voices and the optional config ----------------------------------------------------------

VOICES_KEY = "sk-voices-fictief-0000"


REAL_CLIENT = httpx.Client


def serve_voices(monkeypatch, handler):
    monkeypatch.setattr(
        httpx, "Client", lambda **kwargs: REAL_CLIENT(transport=httpx.MockTransport(handler), **kwargs)
    )


def test_voices_lists_name_kind_id_without_audio(tmp_path, monkeypatch, capsys):
    prepare(tmp_path, monkeypatch, tmp_path / "home")
    monkeypatch.setenv("ELEVENLABS_API_KEY", VOICES_KEY)
    paths = []

    def handler(request):
        paths.append(request.url.path)
        return httpx.Response(
            200, json={"voices": [{"voice_id": "id1", "name": "Corneel A", "category": "cloned"}]}
        )

    serve_voices(monkeypatch, handler)
    assert demo_video.main(["voices", str(tmp_path)]) == 0
    lines = capsys.readouterr().out.splitlines()
    assert lines == ["naam\tsoort\tid", "Corneel A\tcloned\tid1"]
    assert paths == ["/v2/voices"]
    assert not (tmp_path / "work").exists()
    assert not (tmp_path / ".gitignore").exists()


def test_voices_without_key_exit_3_and_names_voices_read(tmp_path, monkeypatch, capsys):
    prepare(tmp_path, monkeypatch, tmp_path / "home")
    assert demo_video.main(["voices", str(tmp_path)]) == 3
    assert "voices_read" in capsys.readouterr().err


def test_voices_missing_permission_exit_3_names_right(tmp_path, monkeypatch, capsys):
    prepare(tmp_path, monkeypatch, tmp_path / "home")
    monkeypatch.setenv("ELEVENLABS_API_KEY", VOICES_KEY)
    serve_voices(
        monkeypatch,
        lambda request: httpx.Response(401, json={"detail": {"status": "missing_permissions"}}),
    )
    assert demo_video.main(["voices", str(tmp_path)]) == 3
    captured = capsys.readouterr()
    assert "voices_read" in captured.out + captured.err


def test_voices_never_prints_key(tmp_path, monkeypatch, capsys):
    prepare(tmp_path, monkeypatch, tmp_path / "home")
    monkeypatch.setenv("ELEVENLABS_API_KEY", VOICES_KEY)
    serve_voices(monkeypatch, lambda request: httpx.Response(200, json={"voices": []}))
    demo_video.main(["voices", str(tmp_path)])
    serve_voices(monkeypatch, lambda request: httpx.Response(500))
    demo_video.main(["voices", str(tmp_path)])
    captured = capsys.readouterr()
    assert VOICES_KEY not in captured.out + captured.err


def fake_lighthouse(monkeypatch, returncode, stdout="", stderr=""):
    class Done:
        pass

    done = Done()
    done.returncode, done.stdout, done.stderr = returncode, stdout, stderr
    monkeypatch.setattr(demo_video.subprocess, "run", lambda command, **kwargs: done)


def test_read_optional_config_not_set_is_none(monkeypatch):
    fake_lighthouse(monkeypatch, 1, stderr="config: demo_video.voice is not set\n")
    assert demo_video.read_optional_config("demo_video.voice") is None


def test_read_optional_config_returns_value(monkeypatch):
    fake_lighthouse(monkeypatch, 0, stdout="Corneel A\n")
    assert demo_video.read_optional_config("demo_video.voice") == "Corneel A"


def test_read_optional_config_other_failure_raises(monkeypatch):
    fake_lighthouse(monkeypatch, 2, stderr="config: unknown key demo_video.voice\n")
    try:
        demo_video.read_optional_config("demo_video.voice")
    except demo_video.ConfigError:
        return
    raise AssertionError("ConfigError expected")


def test_voice_passes_choice_from_config(tmp_path, monkeypatch):
    prepare(tmp_path, monkeypatch, tmp_path / "home")
    seen = []

    def fake_run(*args, **kwargs):
        seen.append(kwargs["voice_choice"])
        return 0

    monkeypatch.setattr(demo_video.voice, "run", fake_run)
    monkeypatch.setattr(demo_video, "read_optional_config", lambda key, cwd=None: "Corneel A")
    assert demo_video.main(["voice", str(tmp_path), "--estimate"]) == 0
    monkeypatch.setattr(demo_video, "read_optional_config", lambda key, cwd=None: None)
    assert demo_video.main(["voice", str(tmp_path), "--estimate"]) == 0
    assert seen == ["Corneel A", None]
