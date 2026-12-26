"""Tests for `stage.py`: the images the engine makes itself.

The HTML part runs without a browser. The tests that measure the rendered layout or write a PNG
carry `needs_chromium`.
"""

import re
import struct

import pytest
import stage
import story

TEXT = """---
title: Van formulier naar dashboard met een heel lange titel die over meer regels loopt
title_en: From form to dashboard
summary: Een medewerker vult een formulier in en ziet het resultaat op een dashboard van de instelling.
summary_en: An employee fills in a form.
type: platform
data: fictional
overview: form "Formulier" (n8n) -> db "Database" (Postgres) -> dash "Dashboard" (Superset) -> mail "Bericht" (SMTP) -> arch "Archief" (S3)
---

## form: Het formulier

### f1
nl: Het formulier wordt ingevuld.
en: The form is filled in.

## db: De database

### d1
nl: De rij staat in de database.
en: The row is in the database.

### d2
nl: Hier gaat iets mis.
en: Something goes wrong here.
kind: fault-notice

## dash: Het dashboard

### x1
nl: Het dashboard toont het resultaat.
en: The dashboard shows the result.

## mail: Het bericht

### m1
nl: Het bericht gaat weg.
en: The message is sent.

## arch: Het archief

### a1
nl: Het archief bewaart het.
en: The archive keeps it.
"""


@pytest.fixture
def platform_story():
    return story.parse(TEXT)


def all_html(platform_story):
    fault = platform_story.parts[1].steps[1]
    return [
        stage.title_html(platform_story),
        stage.overview_html(platform_story, None, None),
        stage.overview_html(platform_story, "db", 420.0),
        stage.fault_notice_html(fault),
        stage.final_html(420.0, "nl"),
        stage.final_html(420.0, "en"),
        stage.title_html(platform_story, "en"),
        stage.overview_html(platform_story, "db", None, "en"),
        stage.fault_notice_html(fault, "en"),
        stage.moment_html("na 7 minuten"),
    ]


def style_blocks(text):
    """Every `{...}` block of CSS and every `cssText = "..."` string of the JS, as declarations."""
    blocks = re.findall(r"\{([^{}]*)\}", text)
    blocks += re.findall(r'cssText\s*=\s*"([^"]*)"', text)
    return blocks


def colour_pairs(text):
    """(foreground, background) of every style block that sets `color`."""
    pairs = []
    for block in style_blocks(text):
        fg = re.search(r"(?<![-\w])color:\s*(#[0-9a-fA-F]{6})", block)
        if not fg:
            continue
        bg = re.search(r"background(?:-color)?:\s*(#[0-9a-fA-F]{6})", block)
        assert bg, f"a block sets a text colour but no background: {block!r}"
        pairs.append((fg.group(1), bg.group(1)))
    return pairs


# --- contrast ---------------------------------------------------------------------------


def test_contrast_ratio_known_values():
    assert stage.contrast_ratio("#000000", "#ffffff") == pytest.approx(21.0)
    assert stage.contrast_ratio("#ffffff", "#ffffff") == pytest.approx(1.0)
    assert stage.contrast_ratio("#777777", "#ffffff") == pytest.approx(4.48, abs=0.01)


def test_every_text_color_pair_has_contrast_at_least_4_5(platform_story):
    texts = [*all_html(platform_story), stage.fictional_badge_css, stage.frame_overlay_js("Label")]
    pairs = [pair for text in texts for pair in colour_pairs(text)]
    assert len(pairs) >= 5
    for fg, bg in pairs:
        assert stage.contrast_ratio(fg, bg) >= 4.5, (fg, bg)


# --- font sizes -------------------------------------------------------------------------


def test_font_sizes_at_least_24px(platform_story):
    texts = [*all_html(platform_story), stage.fictional_badge_css, stage.frame_overlay_js("Label")]
    sizes = []
    for text in texts:
        sizes += re.findall(r"font-size:\s*([^;}\"']+)", text)
    assert len(sizes) >= 8
    for size in sizes:
        match = re.fullmatch(r"\s*(\d+(?:\.\d+)?)px\s*", size)
        assert match, f"font-size not in px: {size!r}"
        assert float(match.group(1)) >= stage.MIN_FONT_PX


def test_contract_constants():
    assert stage.MIN_FONT_PX == 24
    assert stage.SAFE_BOTTOM == 110
    assert (stage.WIDTH, stage.HEIGHT) == (1280, 720)


# --- overview ---------------------------------------------------------------------------


def node_labels(html):
    return re.findall(r'<li class="dv-node[^"]*"[^>]*>.*?<span class="dv-label">([^<]*)</span>', html)


def test_overview_lists_parts_in_video_order_with_arrows(platform_story):
    html = stage.overview_html(platform_story, None, None)
    assert node_labels(html) == ["Formulier", "Database", "Dashboard", "Bericht", "Archief"]
    assert html.count('class="dv-arrow"') == 4
    # Each arrow sits between two nodes, not before the first or after the last.
    assert re.search(r"</li>\s*<li class=\"dv-arrow\"", html)
    body = html.split("</style>")[1]
    assert body.index("dv-node") < body.index("dv-arrow")
    assert body.rstrip().endswith("</ul></body></html>")


def test_overview_marks_current_part(platform_story):
    html = stage.overview_html(platform_story, "dash", None)
    current = re.findall(r'<li class="dv-node dv-current"[^>]*>.*?<span class="dv-label">([^<]*)</span>', html)
    assert current == ["Dashboard"]
    assert html.count("dv-current") - html.count(".dv-current") == 1
    assert 'aria-current="step"' in html
    assert "aria-current" not in stage.overview_html(platform_story, None, None)


def test_overview_sentence_names_next_part_nl_and_en(platform_story):
    first_nl, parts_nl = stage.overview_sentences(platform_story, "nl")
    first_en, parts_en = stage.overview_sentences(platform_story, "en")
    for label in ("Formulier", "Database", "Dashboard", "Bericht", "Archief"):
        assert label in first_nl
        assert label in first_en
    order = [first_nl.index(x) for x in ("Formulier", "Database", "Dashboard", "Bericht", "Archief")]
    assert order == sorted(order)
    assert list(parts_nl) == ["form", "db", "dash", "mail", "arch"]
    assert "Dashboard" in parts_nl["db"]
    assert "Dashboard" in parts_en["db"]
    assert "Bericht" in parts_nl["dash"]
    assert "Database" not in parts_nl["db"].split("Dashboard")[1]
    # Fixed text in the right language, and a different one for the last part.
    assert parts_nl["db"] != parts_en["db"]
    assert "laatste" in parts_nl["arch"]
    assert "last" in parts_en["arch"]
    # A sentence without a figure needs no frame (check rule 5).
    for sentence in [first_nl, first_en, *parts_nl.values(), *parts_en.values()]:
        assert not re.search(r"\d", sentence)


def test_total_duration_in_first_overview_only_when_cut(platform_story):
    without = stage.overview_html(platform_story, None, None)
    with_total = stage.overview_html(platform_story, None, 420.0)
    assert 'class="dv-total"' not in without
    assert "Totale duur" not in without
    assert re.search(r'class="dv-total"[^>]*>[^<]*7 minuten', with_total)
    en = stage.overview_html(platform_story, None, 420.0, "en")
    assert re.search(r'class="dv-total"[^>]*>[^<]*7 minutes', en)


def test_duration_text_rounds_and_uses_seconds_below_a_minute():
    assert stage.duration_text(420.0, "nl") == "7 minuten"
    assert stage.duration_text(60.0, "nl") == "1 minuut"
    assert stage.duration_text(45.0, "nl") == "45 seconden"
    assert stage.duration_text(60.0, "en") == "1 minute"
    assert stage.duration_text(45.0, "en") == "45 seconds"


# --- other images ------------------------------------------------------------------------


def test_title_and_final_and_fault_texts(platform_story):
    fault = platform_story.parts[1].steps[1]
    assert "Van formulier naar dashboard" in stage.title_html(platform_story)
    assert "Een medewerker vult" in stage.title_html(platform_story)
    assert "From form to dashboard" in stage.title_html(platform_story, "en")
    assert "Hier gaat iets mis." in stage.fault_notice_html(fault)
    assert "Something goes wrong here." in stage.fault_notice_html(fault, "en")
    assert "Totale duur" in stage.final_html(420.0, "nl")
    assert "7 minuten" in stage.final_html(420.0, "nl")
    assert "Total duration" in stage.final_html(420.0, "en")


def test_text_is_escaped(platform_story):
    platform_story.title = "<script>alert(1)</script> & co"
    html = stage.title_html(platform_story)
    assert "<script>" not in html
    assert "&lt;script&gt;" in html


def test_no_forbidden_words_in_fixed_text(platform_story):
    for html in all_html(platform_story):
        assert not re.search(r"\b(nep|neppe|verzonnen|mock|mockdata)\b", html, re.IGNORECASE)


def test_fictional_badge_is_top_left_with_fixed_word():
    css = stage.fictional_badge_css
    assert "Fictieve gegevens" in css
    assert re.search(r"left:\s*\d+px", css)
    assert re.search(r"top:\s*\d+px", css)
    assert "right:" not in css


def test_frame_overlay_js_embeds_label_safely():
    js = stage.frame_overlay_js('Fte "0,6"')
    assert r"Fte \"0,6\"" in js
    assert "getBoundingClientRect" in js


def test_label_svg_exists_and_reads_gemaakt_met_ai():
    svg = stage.LABEL_SVG.read_text(encoding="utf-8")
    assert svg.lstrip().startswith("<svg")
    assert "Gemaakt met AI" in svg


def test_wait_cut_records_start_and_end_per_part():
    class FakePage:
        waited = None

        def wait_for_timeout(self, ms):
            self.waited = ms

    stage.CUTS.clear()
    page = FakePage()
    stage.wait_cut(page, 2.5, part="db")
    assert page.waited == 2500
    (start, end), = stage.CUTS["db"]
    assert end >= start
    stage.wait_cut(page, 1, part="db")
    assert len(stage.CUTS["db"]) == 2
    stage.CUTS.clear()


# --- browser -----------------------------------------------------------------------------


@pytest.fixture
def browser():
    from playwright.sync_api import sync_playwright  # noqa: PLC0415

    with sync_playwright() as p:
        b = p.chromium.launch()
        yield b
        b.close()


MEASURE = """() => {
  const out = [];
  for (const el of document.body.querySelectorAll('*')) {
    const own = [...el.childNodes].some(n => n.nodeType === 3 && n.textContent.trim());
    if (!own) continue;
    const r = el.getBoundingClientRect();
    out.push({tag: el.tagName, text: el.textContent.trim().slice(0, 30),
              left: r.left, top: r.top, right: r.right, bottom: r.bottom,
              font: parseFloat(getComputedStyle(el).fontSize)});
  }
  return out;
}"""


@pytest.mark.needs_chromium
def test_engine_images_keep_top_right_and_bottom_110_free(browser, platform_story):
    for html in all_html(platform_story):
        page = browser.new_page(viewport={"width": stage.WIDTH, "height": stage.HEIGHT})
        page.set_content(html)
        boxes = page.evaluate(MEASURE)
        page.close()
        assert boxes
        for box in boxes:
            where = (box["tag"], box["text"])
            assert box["left"] >= 0
            assert box["right"] <= stage.WIDTH, where
            assert box["top"] >= 0, where
            assert box["bottom"] <= stage.HEIGHT - stage.SAFE_BOTTOM, where
            in_corner = box["right"] > stage.WIDTH - stage.SAFE_RIGHT and box["top"] < stage.SAFE_TOP
            assert not in_corner, where
            assert box["font"] >= stage.MIN_FONT_PX, where


@pytest.mark.needs_chromium
def test_page_padding_reserves_the_safe_zones(browser, platform_story):
    page = browser.new_page(viewport={"width": stage.WIDTH, "height": stage.HEIGHT})
    page.set_content(stage.title_html(platform_story))
    top, bottom = page.evaluate(
        "() => { const s = getComputedStyle(document.body);"
        " return [parseFloat(s.paddingTop), parseFloat(s.paddingBottom)]; }"
    )
    page.close()
    assert top >= stage.SAFE_TOP
    assert bottom >= stage.SAFE_BOTTOM


@pytest.mark.needs_chromium
def test_full_page_of_text_still_keeps_the_safe_zones(browser, platform_story):
    platform_story.title = "Een titel die lang genoeg is om over drie regels te lopen. " * 2
    platform_story.summary = "Een zin met veel woorden die de pagina vult tot de rand. " * 6
    page = browser.new_page(viewport={"width": stage.WIDTH, "height": stage.HEIGHT})
    page.set_content(stage.title_html(platform_story))
    boxes = page.evaluate(MEASURE)
    page.close()
    assert max(b["bottom"] for b in boxes) <= stage.HEIGHT - stage.SAFE_BOTTOM
    assert min(b["top"] for b in boxes) >= stage.SAFE_TOP


@pytest.mark.needs_chromium
def test_render_png_is_1280_by_720(browser, platform_story, tmp_path):
    out = tmp_path / "title.png"
    stage.render_png(stage.title_html(platform_story), out, browser)
    data = out.read_bytes()
    assert data[:8] == b"\x89PNG\r\n\x1a\n"
    assert struct.unpack(">II", data[16:24]) == (1280, 720)


@pytest.mark.needs_chromium
def test_label_svg_renders_in_top_right_size(browser, tmp_path):
    out = tmp_path / "label.png"
    stage.render_label_png(out, browser)
    data = out.read_bytes()
    width, height = struct.unpack(">II", data[16:24])
    assert (width, height) == (stage.LABEL_W, stage.LABEL_H)
    assert width <= stage.SAFE_RIGHT
    assert height <= stage.SAFE_TOP


@pytest.mark.needs_chromium
def test_frame_label_stays_out_of_the_top_right_corner(browser):
    page = browser.new_page(viewport={"width": stage.WIDTH, "height": stage.HEIGHT})
    page.set_content(
        '<body style="margin:0"><div id="t" style="position:absolute;left:1000px;top:20px;'
        'width:240px;height:40px">0,6</div></body>'
    )
    page.evaluate(stage.frame_overlay_js("Fte"), page.query_selector("#t"))
    rect = page.evaluate(
        "() => { const r = document.querySelector('.dv-frame-label').getBoundingClientRect();"
        " return {left: r.left, top: r.top, right: r.right, bottom: r.bottom}; }"
    )
    page.close()
    in_corner = rect["right"] > stage.WIDTH - stage.SAFE_RIGHT and rect["top"] < stage.SAFE_TOP
    assert not in_corner
    assert rect["right"] <= stage.WIDTH
    assert rect["bottom"] - rect["top"] >= stage.MIN_FONT_PX


def test_final_sentence_names_the_real_total_nl_and_en():
    assert "7 minuten" in stage.final_sentence(420.0, "nl")
    assert "7 minutes" in stage.final_sentence(420.0, "en")
    assert stage.final_sentence(420.0, "nl").startswith("Dit is het einde van de demo.")


def test_moment_overlay_is_transparent_and_escaped():
    html = stage.moment_html("na <7> minuten")
    assert "background: transparent" in html
    assert "na &lt;7&gt; minuten" in html
    assert f"bottom: {stage.SAFE_BOTTOM + 10}px" in html
