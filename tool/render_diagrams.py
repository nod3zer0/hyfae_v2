#!/usr/bin/env python3
"""Render canonical Hyfae ERD and class diagrams into a static gallery.

Run from any directory, normally through `make -C backend docs`.
The canonical Mermaid/Markdown sources are never rewritten.
"""

from __future__ import annotations

import argparse
import html
import os
import re
import shutil
import subprocess
import tempfile
import xml.etree.ElementTree as ET
from collections import OrderedDict
from pathlib import Path

MIB = 1024 * 1024
ROOT = Path(__file__).resolve().parents[1]
DOCS = ROOT / "backend" / "docs"
ERD = DOCS / "ERD.mmd"
NOTES = DOCS / "ERD-notes.md"
CLASSES = DOCS / "v3-class-diagrams.md"

CLASS_NAMES = [
    "01-module-contract",
    "02-composition-root",
    "03-data-path",
    "04-app-seam-request",
    "05-app-seam-dart",
    "06-network-stack",
    "07-network-pump",
    "08-relay-host",
]

GROUP_NAMES = {
    "Identity and the social graph": "01-identity-social",
    "Notes": "02-notes",
    "Tags": "03-tags",
    "Trust and ratings": "04-trust-ratings",
    "Interactions with a note": "05-interactions",
    "Moderation and blocks": "06-moderation",
    "Network, relays and media": "07-network-media",
    "Content-addressed chunks and legacy peer records": "08-chunks-legacy",
    "Messaging and local settings": "09-messaging-settings",
}


def camel(table: str) -> str:
    return "".join(part[:1].upper() + part[1:] for part in table.split("_"))


def strip_comments(text: str) -> str:
    return "\n".join(
        line for line in text.splitlines() if not re.match(r"^\s*%%", line)
    ) + "\n"


def parse_groups(text: str) -> OrderedDict[str, list[str]]:
    groups: OrderedDict[str, list[str]] = OrderedDict()
    current = None
    for line in text.splitlines():
        if line.startswith("@group "):
            current = line.removeprefix("@group ").strip()
            groups[current] = []
        elif line.startswith("@table ") and current is not None:
            groups[current].append(camel(line.removeprefix("@table ").strip()))
    return groups


def parse_erd(text: str):
    entities: OrderedDict[str, str] = OrderedDict()
    relationships = []
    lines = text.splitlines()
    i = 0
    relation = re.compile(
        r'^\s*(\w+)\s+([|}{o0-9]+)--([|}{o0-9]+)\s+(\w+)\s*:\s*(?:"[^"]*"|\S+)\s*$'
    )
    while i < len(lines):
        match = re.match(r"^    (\w+) \{$", lines[i])
        if not match:
            i += 1
            continue
        name = match.group(1)
        block = [lines[i]]
        i += 1
        while i < len(lines) and lines[i] != "    }":
            block.append(lines[i])
            i += 1
        if i == len(lines):
            raise ValueError(f"unclosed ERD entity {name}")
        block.append(lines[i])
        entities[name] = "\n".join(block)
        i += 1
    for line in lines:
        match = relation.match(line)
        if match:
            relationships.append((match.group(1), match.group(4), line))
    return entities, relationships


def render(mmdc: str, source: Path, target: Path, chrome: str | None, width: int | None = None):
    target.parent.mkdir(parents=True, exist_ok=True)
    env = os.environ.copy()
    if chrome:
        env["PUPPETEER_EXECUTABLE_PATH"] = chrome
    command = [mmdc, "-i", str(source), "-o", str(target), "-b", "white"]
    if width:
        command += ["-w", str(width)]
    result = subprocess.run(command, capture_output=True, text=True, env=env)
    if result.returncode:
        raise RuntimeError(
            f"mmdc failed for {source.name}:\n{result.stdout}\n{result.stderr}"
        )
    if not target.exists() or target.stat().st_size == 0:
        raise RuntimeError(f"mmdc produced no SVG for {source.name}")
    ET.parse(target)


def write_mmd(path: Path, body: str):
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(body if body.endswith("\n") else body + "\n")


def build_erd(work: Path, mmdc: str, chrome: str | None):
    entities, relationships = parse_erd(ERD.read_text())
    groups = parse_groups(NOTES.read_text())
    known = set(entities)
    for group, tables in groups.items():
        missing = set(tables) - known
        if missing:
            raise ValueError(f"ERD group {group!r} names missing entities: {missing}")

    full = work / "ERD.svg"
    write_mmd(work / "ERD.render.mmd", strip_comments(ERD.read_text()))
    render(mmdc, work / "ERD.render.mmd", full, chrome, width=4096)

    entity_group = {}
    for title, tables in groups.items():
        for table in tables:
            entity_group[table] = title

    edges = []
    for title, tables in groups.items():
        slug = GROUP_NAMES[title]
        block = ["erDiagram"]
        for table in tables:
            block.append(entities[table])
        for left, right, relation in relationships:
            if left in tables and right in tables:
                block.append(relation)
        path = work / "erd-groups" / f"{slug}.mmd"
        write_mmd(path, "\n\n".join(block) + "\n")
        svg = path.with_suffix(".svg")
        render(mmdc, path, svg, chrome)
        edges.append((title, slug, svg))

    overview = ["flowchart TB"]
    for title, tables in groups.items():
        slug = GROUP_NAMES[title]
        label = f"{title}<br/>{len(tables)} tables"
        overview.append(f'    {slug}["{label}"]')
    seen = set()
    for left, right, _ in relationships:
        if left not in entity_group or right not in entity_group:
            continue
        source, target = entity_group[left], entity_group[right]
        if source == target:
            continue
        pair = (GROUP_NAMES[source], GROUP_NAMES[target])
        if pair not in seen:
            seen.add(pair)
            overview.append(f"    {pair[0]} --> {pair[1]}")
    overview_path = work / "ERD-overview.mmd"
    write_mmd(overview_path, "\n".join(overview) + "\n")
    overview_svg = work / "ERD-overview.svg"
    render(mmdc, overview_path, overview_svg, chrome)
    return full, overview_svg, edges


def build_classes(work: Path, mmdc: str, chrome: str | None):
    text = CLASSES.read_text()
    blocks = list(re.finditer(r"```mermaid\n(.*?)```", text, re.S))
    if len(blocks) != len(CLASS_NAMES):
        raise ValueError(
            f"expected {len(CLASS_NAMES)} class diagrams, found {len(blocks)}"
        )
    rendered = []
    for name, match in zip(CLASS_NAMES, blocks):
        slug = f"{name}.mmd"
        path = work / "class-diagrams" / slug
        write_mmd(path, strip_comments(match.group(1)))
        svg = path.with_suffix(".svg")
        render(mmdc, path, svg, chrome)
        rendered.append((name, svg))
    return rendered


def publish(work: Path, full: Path, overview: Path, groups, classes):
    # The exhaustive diagram is a reference, not the entry point: at 74 tables
    # it collapses to an unreadable strip when fit to a page. ERD.svg is the
    # readable domain overview; ERD-full.svg preserves the complete diagram.
    shutil.copy2(full, DOCS / "ERD-full.svg")
    shutil.copy2(overview, DOCS / "ERD.svg")
    obsolete_overview = DOCS / "ERD-overview.svg"
    if obsolete_overview.exists():
        obsolete_overview.unlink()
    for directory in [DOCS / "erd-groups", DOCS / "class-diagrams"]:
        if directory.exists():
            shutil.rmtree(directory)
        shutil.copytree(work / directory.name, directory)

    links = [
        ("ERD overview", "ERD.svg", "Domain-level schema map"),
        ("Full ERD", "ERD-full.svg", "All 74 tables; exhaustive, very wide"),
        ("Class diagram source", "v3-class-diagrams.md", "Source-anchored prose and module census"),
        ("ERD notes", "ERD-notes.md", "Entity semantics and legacy-table status"),
    ]
    group_links = [
        (title, f"erd-groups/{GROUP_NAMES[title]}.svg", f"{len(tables)} tables")
        for title, tables in parse_groups(NOTES.read_text()).items()
    ]
    class_links = [
        (name.removeprefix("0").replace("-", " "), f"class-diagrams/{name}.svg", "Rendered class diagram")
        for name, _ in classes
    ]

    def card(title, href, detail):
        return (
            f'<article class="card"><a href="{html.escape(href)}">'
            f'<img src="{html.escape(href)}" alt="{html.escape(title)}" loading="lazy">'
            f'<h3>{html.escape(title)}</h3><p>{html.escape(detail)}</p></a></article>'
        )

    cards = []
    for title, slug, _ in groups:
        cards.append(card(title, f"erd-groups/{slug}.svg", "ERD domain"))
    for name, _ in classes:
        cards.append(card(name.removeprefix("0").replace("-", " "), f"class-diagrams/{name}.svg", "Class diagram"))

    page = f"""<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>Hyfae diagrams</title>
<style>
body{{font-family:system-ui,sans-serif;max-width:1400px;margin:2rem auto;padding:0 1rem;color:#182018}}
a{{color:#285b9d;text-decoration:none}} a:hover{{text-decoration:underline}}
.grid{{display:grid;grid-template-columns:repeat(auto-fit,minmax(320px,1fr));gap:1rem}}
.card{{border:1px solid #ccd4cc;border-radius:8px;padding:.75rem;background:#fff}}
.card img{{width:100%;height:240px;object-fit:contain;background:#fff}}
.card h3{{font-size:1rem;margin:.6rem 0 .2rem}} .card p{{color:#526052;margin:0}}
.overview{{max-width:100%;height:auto;border:1px solid #ccd4cc;border-radius:8px}}
.notice{{padding:1rem;border-left:4px solid #65845f;background:#f2f6f0}}
</style></head><body>
<h1>Hyfae diagrams</h1>
<p>Generated from the canonical schema and class-diagram sources. Start with the overview, then open a domain or class diagram at full size.</p>
<p class="notice"><a href="ERD.svg">ERD overview SVG</a> · <a href="ERD-full.svg">Full 74-table ERD SVG</a> · <a href="v3-class-diagrams.md">Class source</a> · <a href="ERD-notes.md">ERD notes</a> · <a href="../../docs/diagrams.md">Diagram guide</a></p>
<h2>Schema overview</h2>
<a href="ERD.svg"><img class="overview" src="ERD.svg" alt="Domain-level Hyfae schema overview"></a>
<h2>ERD domains and class diagrams</h2>
<div class="grid">{''.join(cards)}</div>
</body></html>"""
    (DOCS / "rendered.html").write_text(page)

    lines = [
        "<!-- Generated by tool/render_diagrams.py; do not edit by hand. -->",
        "# Rendered Hyfae diagrams",
        "",
        "Start with the [schema overview](ERD.svg), then open a domain or class diagram. The [static gallery](rendered.html) displays all rendered SVGs.",
        "",
        "## References",
        "",
    ]
    lines += [f"- [{title}]({href}) — {detail}" for title, href, detail in links]
    lines += ["", "## ERD domains", ""]
    lines += [f"- [{title}]({href}) — {detail}" for title, href, detail in group_links]
    lines += ["", "## Class diagrams", ""]
    lines += [f"- [{title}]({href}) — {detail}" for title, href, detail in class_links]
    (DOCS / "rendered.md").write_text("\n".join(lines) + "\n")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--mmdc", default="mmdc")
    parser.add_argument("--chrome", default=os.environ.get("PUPPETEER_EXECUTABLE_PATH"))
    args = parser.parse_args()
    chrome = args.chrome
    if not chrome and Path("/usr/bin/google-chrome").exists():
        chrome = "/usr/bin/google-chrome"
    for source in [ERD, NOTES, CLASSES]:
        if not source.exists():
            raise FileNotFoundError(source)
    with tempfile.TemporaryDirectory(prefix="hyfae-diagrams-") as tmp:
        work = Path(tmp)
        full, overview, groups = build_erd(work, args.mmdc, chrome)
        classes = build_classes(work, args.mmdc, chrome)
        publish(work, full, overview, groups, classes)
    for path in [DOCS / "ERD.svg", DOCS / "rendered.html", DOCS / "rendered.md"]:
        if path.stat().st_size >= MIB:
            raise RuntimeError(f"generated artifact exceeds jj's snapshot limit: {path}")
    for directory in [DOCS / "erd-groups", DOCS / "class-diagrams"]:
        for path in directory.glob("*.svg"):
            if path.stat().st_size >= MIB:
                raise RuntimeError(f"generated artifact exceeds jj's snapshot limit: {path}")
    print(f"Rendered {len(groups)} ERD domains and {len(classes)} class diagrams in {DOCS}")


if __name__ == "__main__":
    main()
