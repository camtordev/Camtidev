#!/usr/bin/env python3
"""Lector y validador de bto/2. Sin dependencias. Uso: bto.py validar|resumen|buscar|ver ARCHIVO [texto]"""
import hashlib, json, sys, unicodedata, zipfile
KINDS = ["role", "screen", "state", "element", "field", "rule", "action", "task"]
STATUS = ["both", "code", "app", "ai", "conflict"]
REFS = {"state": ["screen"], "element": ["screen", "state", "goes_to"], "field": ["screen"], "rule": ["field"], "action": ["screen"], "task": ["role"]}

def dump(o): return json.dumps(o, ensure_ascii=False, sort_keys=True, separators=(",", ":"))

def write(path, manifest, records, captures):
    parts = {}
    for k in KINDS:
        rs = sorted((r for r in records if r["kind"] == k), key=lambda r: r["id"])
        parts[f"map/{k}.jsonl"] = "".join(dump(r) + "\n" for r in rs).encode()
    parts.update({f"captures/{n}": b for n, b in captures.items()})
    manifest = dict(manifest, format="bto/2", files={n: hashlib.sha256(b).hexdigest() for n, b in sorted(parts.items())})
    with zipfile.ZipFile(path, "w", zipfile.ZIP_DEFLATED, compresslevel=9) as z:
        for n, b in [("manifest.json", dump(manifest).encode())] + sorted(parts.items()):
            z.writestr(zipfile.ZipInfo(n, (1980, 1, 1, 0, 0, 0)), b, zipfile.ZIP_DEFLATED)

class Bto:
    def __init__(self, path):
        with zipfile.ZipFile(path) as z: self.raw = {n: z.read(n) for n in z.namelist()}
        self.manifest = json.loads(self.raw["manifest.json"])
        self.records = [json.loads(l) for k in KINDS for l in self.raw.get(f"map/{k}.jsonl", b"").decode().splitlines()]
        self.by_id = {r["id"]: r for r in self.records}
    def of(self, kind, **eq): return [r for r in self.records if r["kind"] == kind and all(r.get(k) == v for k, v in eq.items())]

def validate(b):
    e = []
    if b.manifest.get("format") != "bto/2": e.append("formato desconocido")
    names = set(b.raw) - {"manifest.json"}
    if names != set(b.manifest["files"]): e.append("los archivos no coinciden con el manifiesto")
    for n, h in b.manifest["files"].items():
        if n in b.raw and hashlib.sha256(b.raw[n]).hexdigest() != h: e.append(f"huella alterada: {n}")
    if len(b.by_id) != len(b.records): e.append("identificadores repetidos")
    for r in b.records:
        if r.get("status") not in STATUS: e.append(f"{r['id']}: estado invalido")
        if not r.get("src"): e.append(f"{r['id']}: sin origen")
        for f in REFS.get(r["kind"], []):
            if r.get(f) and r[f] not in b.by_id: e.append(f"{r['id']}: {f} apunta a algo que no existe: {r[f]}")
        for s in r.get("src", []):
            if s.get("capture") and "captures/" + s["capture"] not in b.raw: e.append(f"{r['id']}: falta la captura {s['capture']}")
        if r["kind"] == "task": e += check_task(b, r)
    return e

def check_task(b, t):
    """Una tarea propuesta por la IA solo vale si cada paso existe y lleva de verdad al siguiente."""
    e, here = [], None
    for i, s in enumerate(t["steps"], 1):
        x = b.by_id.get(s["on"])
        if not x or x["kind"] not in ("element", "field"): e.append(f"{t['id']} paso {i}: no existe {s['on']}"); continue
        if here and x["screen"] != here: e.append(f"{t['id']} paso {i}: {s['on']} no esta en {here}")
        if x["kind"] == "element" and t.get("role") and t["role"] not in x.get("roles", []): e.append(f"{t['id']} paso {i}: el rol no ve {s['on']}")
        here = x.get("goes_to") or x["screen"]
        if x["kind"] == "element" and x.get("submits"): here = None
    return e

def norm(s): return "".join(c for c in unicodedata.normalize("NFD", s.lower()) if not unicodedata.combining(c))
def search(b, q, n=8):
    ws = [w[:6] for w in norm(q).split() if len(w) > 2]; out = []
    for r in b.records:
        t = norm(" ".join(str(r.get(k, "")) for k in ("title", "label", "purpose", "message", "route", "name")))
        s = sum(w in t for w in ws) * (3 if r["kind"] == "task" else 2 if r["kind"] == "screen" else 1)
        if s: out.append((-s, r["id"], r))
    return [r for _, _, r in sorted(out, key=lambda x: x[:2])[:n]]

if __name__ == "__main__":
    b = Bto(sys.argv[2]); c = sys.argv[1]
    if c == "validar":
        e = validate(b); print("\n".join(e) or f"valido: {len(b.records)} datos"); sys.exit(bool(e))
    elif c == "resumen":
        for k in KINDS:
            rs = b.of(k); print(f"{k:8} {len(rs):4}  " + "  ".join(f"{s}={sum(r['status']==s for r in rs)}" for s in STATUS if any(r['status'] == s for r in rs)))
        print("cobertura:", dump(b.manifest["coverage"]))
    elif c == "buscar": [print(dump({k: v for k, v in r.items() if k != "src"})) for r in search(b, " ".join(sys.argv[3:]))]
    elif c == "ver": print(json.dumps(b.by_id[sys.argv[3]], ensure_ascii=False, indent=1))
