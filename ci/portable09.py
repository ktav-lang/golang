"""Expand spec 0.9 inputs for the pure backend. No implementation under test here."""

import json
import subprocess
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1] / "spec"
DIR = "versions/0.9/regressions"
# Review new cases, including currently inapplicable sections, before updating this tree.
TREE = "727289198aeb1be74f290e9a5ef0fca184df6807"
tree = subprocess.check_output(["git", "-C", str(ROOT), "rev-parse", "HEAD:" + DIR], text=True)
if tree.strip() != TREE:
    raise ValueError(f"review regression inventory: {tree}")
fixtures = {p.stem: json.loads(p.read_bytes()) for p in (ROOT / DIR).glob("*.json")}
rows = []


def emit(op, src, path="", arg=None, want="", segments=None):
    if segments is None:
        segments = path.split(".") if path else []
    payload = json.dumps(arg, ensure_ascii=False, separators=(",", ":"))
    rows.append([op, src, path, payload, want, segments])


e = fixtures["edit"]
f = fixtures["format_edit"]
b = fixtures["edges"]
c = fixtures["combined"]
layout = fixtures["layout_wire"]
for src, path, segments, want in fixtures["remove"]:
    emit("remove", src, path, None, want, segments)
for src, path, want in e["insert_true"] + f["indent"]:
    emit("insert", src, path, True, want)
for src, path, text, want in [e["reopened"], *c["edits"]]:
    emit("edit", src, path, text, want)
for src, text, want in layout["layout"]:
    emit("edit", src, "cfg.k", text, want)
for op, key in [("edit", "hash_keys"), ("insert", "insert")]:
    for src, path, want in b[key]:
        emit(op, src, path, b["text"], want)
for src, path, want in e["order"]:
    emit("edit", src, path, {"b": {"$i": "2"}, "a": {"$i": "1"}}, want)
for item in e["markers"]:
    gap = " " if item.startswith("::") else ""
    emit("edit", f"[\n  {item}\n  keep\n]", "0", True, f"[\n  {gap}true\n  keep\n]")
for sep in (":", "::"):
    for gap in ("", " ", "\t", "\xa0"):
        for text in e["colon"]:
            src = f"cfg: {{k{sep}{gap}old, keep: 1}}\r\n"
            extra = " " if sep == ":" and not gap and text.startswith(":") else ""
            emit("edit", src, "cfg.k", text, src.replace("old", extra + text))
    for template in e["rename"]:
        for quote in "\"'`":
            prev = template.replace("{quote}", quote)
            src = f"\ufeffcfg: {{a{sep} {prev}, p.  b  : 2, keep: 3}}\r\n"
            want = src.replace("  b  ", "  新  ")
            emit("rename", src, "cfg.p.b", "新", want)
            emit("rename", want, "cfg.p.新", "b", src)
for width, expanded in e["widths"]:
    line = "cfg: {a: [{k: old}]}"
    text = "界" * (width - len(line) + 3)
    src = line + "\ncfg.more: 2"
    emit("expand" if expanded else "edit", src, "cfg.a.0.k", text, src.replace("old", text))
for ws in e["closers"]:
    for marker in (ws + "))", "))" + ws, ws + "))" + ws):
        text = f"first\n{marker}\nlast"
        want = "cfg: {k: " + text.replace("\n", r"\n") + "}"
        emit("edit", "cfg: {k: old}", "cfg.k", text, want)
        emit("insert", "cfg: {}", "cfg.k", text, want)
        emit("unsupported", "k: old", "k", text)
for nl in ("\n", "\r", "\r\n"):
    inline, wire, output = e["multiline"]
    emit("value", inline, arg=json.loads(wire))
    want = output.replace("\n", nl)
    emit("edit", "cfg: old" + nl, "cfg", json.loads(wire), want)
    emit("insert", "## start" + nl, "cfg", json.loads(wire), "## start" + nl + want)
    for ws in e["closers"]:
        src = f"\ufeffcfg: {{{nl}\t{ws}a: 1{nl}\t{ws}## keep{nl}}}"
        added = src[:-1] + f"\t{ws}k: true{nl}}}"
        renamed = added.replace("k: true", "雪: true")
        edited = renamed.replace("雪: true", "雪: 2")
        emit("insert", src, "cfg.k", True, added)
        emit("rename", added, "cfg.k", "雪", renamed)
        emit("edit", renamed, "cfg.雪", {"$i": "2"}, edited)
        emit("remove", edited, "cfg.雪", None, src)
    for tail in ("", nl):
        for bom in ("", "\ufeff"):
            for item, promoted in e["promotion"]:
                src = f"{bom}apple{nl}## keep{nl}  {item}{tail}"
                emit("remove", src, "00", None, f"{bom}## keep{nl}  {promoted}{tail}", ["0"])
            for gap in e["compact"]:
                prefix = f"{bom}## keep{nl}  k::"
                for text in e["raw"]:
                    want = prefix + (" " if text else "") + text + gap + tail
                    emit("edit", prefix + gap + tail, "k", text, want)
        for gap in e["compact"]:
            prefix = f"\ufeff## до{nl}cfg: "
            block = f"(({nl}one{nl}two{nl}        ))"
            for child, key, label in [("{k: old}", "k", "k: "), ("[old]", "0", "")]:
                src = f"{prefix}{{a:{gap}{child}, keep: 1}}{tail}"
                inner = f"{child[0]}{nl}        {label}{block}{nl}    {child[-1]}"
                want = f"{prefix}{{{nl}    a:{gap or ' '}{inner}{nl}    keep: 1{nl}}}{tail}"
                emit("edit", src, "cfg.a." + key, "one\ntwo", want)
matrix = fixtures["transitions"]
for before, path, after in matrix["contexts"]:
    for old, _ in matrix["values"]:
        for new, wire in matrix["values"]:
            src = before + old + after
            emit("transition", src, path, json.loads(wire), before + new + after, [before, after])
for src, token, *index in fixtures["escapes"] + f["bad_escape"]:
    raw = src.encode()
    start = -1
    for _ in range(1 + (index[0] if index else 0)):
        start = raw.index(token.encode(), start + 1)
    emit("escape", src, str(start), None, str(start + len(token.encode())))
for src, want in f["comments"]:
    emit("format", src, want=want)
for src, trivia in b["trivia"]:
    for bom in ("", "\ufeff"):
        emit("trivia", bom + src, want=str(trivia).lower())
for src, key in b["quoted"]:
    emit("value", src, arg={key: ["x,y", "z"], "keep": True})
for text in fixtures["strings"]:
    emit("roundtrip", "", arg={"z": text, "a": [text, "true"]})
for src, wire in fixtures["wire_order"]:
    emit("value", src, arg=json.loads(wire))
for raw, reason, keys in layout["writer_errors"] + c["writer_errors"]:
    emit("writer", "", reason, json.loads(raw), segments=keys)
# CLI flags, file status and Serde visitor/tuple failures have no generic value API.
cli = fixtures["cli"]
emit("format", cli["valid"], want=cli["formatted"])
emit("invalid", cli["malformed"])
emit("utf8", "", arg=cli["invalid_utf8"])
typed = fixtures["typed"]
for key in ("batch", "maps", "nested", "bad_tuple", "missing_field"):
    emit("document", typed[key])
for src in typed["wrong_pair_size"] + typed["extra_entries"]:
    emit("document", src)
# Only C ABI transports reject ambiguous markers, duplicate JSON and wire depth.
# Exercise the leaves as portable values, not as transport-specific failures.
for raw, wire in fixtures["wire"]["leaves"] + c["leaves"]:
    emit("roundtrip", "", arg=[json.loads(wire)])
emit("batch", typed["batch"])
for raw in fixtures["wire"]["reject_dumps"] + b["wire_errors"] + f["duplicates"] + c["duplicates"]:
    emit("wire-error", raw)
if len(rows) != 1590:
    raise ValueError(f"unexpected portable case count: {len(rows)}")
Path(sys.argv[1]).write_text(json.dumps(rows), encoding="utf-8")
