#!/usr/bin/env python3
"""Compara cerebros bto/2 con los inventarios independientes. Uso: medir.py [-v] inventario.json cerebro.bto [...]

Cuenta lo encontrado y tambien lo que el cerebro afirma de mas; sin esto ultimo, inventar subiria la nota."""
import importlib.util, json, os, sys, zipfile
AQUI = os.path.dirname(os.path.abspath(__file__))
spec = importlib.util.spec_from_file_location("comparar", os.path.join(AQUI, "../../cerebros/herramientas/comparar.py")); C = importlib.util.module_from_spec(spec); spec.loader.exec_module(C)
base = lambda s: s.removesuffix("[]").rsplit("[", 1)[-1].rstrip("]")
def leer(p):
    z = zipfile.ZipFile(p); return [json.loads(l) for n in z.namelist() if n.startswith("map/") for l in z.read(n).decode().splitlines()]
def regla(r):
    t, v = r["type"], str(r.get("value", ""))
    if t in ("equalTo",): v = base(v)
    return C.rulekey(f"{t}({v})" if v else t)
def medir(t, bto):
    R = leer(bto); api = t.get("ui") == "api"; n = {}
    pant = {C.norm(r["route"]): r for r in R if r["kind"] == "screen" or api and r["kind"] == "action" and r["method"] == "GET"}
    real = {C.norm(p["route"]): p for p in t["pages"]}
    n["pantallas"] = (len(real.keys() & pant.keys()), len(real)); n["pantallas ciertas"] = (len(real.keys() & pant.keys()), len(pant))
    n["_faltan"] = sorted(real.keys() - pant.keys()); n["_sobran"] = sorted(pant.keys() - real.keys())
    nombre = {r["id"]: (C.norm(r["route"])) for r in R if r["kind"] in ("screen",)}
    mios = {(nombre[r["screen"]], base(r["name"])): r for r in R if r["kind"] == "field"}
    suyos = {(C.norm(f["route"]), base(d["name"])): d for f in t["forms"] for d in f["fields"] if d.get("type") not in ("hidden", "submit")}
    ambos = mios.keys() & suyos.keys(); con = {k[0] for k in suyos}
    n["campos"] = (len(ambos), len(suyos)); n["campos ciertos"] = (len(ambos), len([k for k in mios if k[0] in real]))
    n["_campos faltan"] = sorted(suyos.keys() - mios.keys()); n["_campos sobran"] = sorted(k for k in mios.keys() - suyos.keys() if k[0] in real)
    reglas = {}
    for r in R:
        if r["kind"] == "rule": reglas.setdefault(r["field"], []).append(r)
    q = lambda k: reglas.get(mios[k]["id"], [])
    n["obligatorio"] = (sum(any(r["type"] == "required" for r in q(k)) == bool(suyos[k].get("required")) for k in ambos), len(ambos))
    n["_obligatorio mal"] = sorted(k + (bool(suyos[k].get("required")),) for k in ambos if any(r["type"] == "required" for r in q(k)) != bool(suyos[k].get("required")))
    def fix(x): return (x[0], base(x[1])) if x[0] == "equalto" else x
    ok = tot = 0; malas = []
    for k, d in suyos.items():
        want = {fix(c) for x in d.get("rules", []) for c in [C.comparable(x)] if c}; have = {regla(r) for r in q(k)} if k in ambos else set()
        if k in ambos: tot += len(want); ok += len(want & have); malas += [(k, sorted(want - have))] if want - have else []
    cl = [(k, r) for k in ambos for r in q(k) if regla(r)[0] in C.KINDS]; bien = lambda k, r: regla(r) in {fix(c) for x in suyos[k].get("rules", []) for c in [C.comparable(x)] if c}
    n["reglas ciertas"] = (sum(bien(k, r) for k, r in cl), len(cl)); n["_reglas sobran"] = [(k, regla(r)) for k, r in cl if not bien(k, r)]
    n["reglas"] = (ok, tot); n["_reglas faltan"] = malas
    au = [r for r in real if real[r].get("auth", "public") != "public" and r in pant]
    n["permisos"] = (sum(bool(pant[r].get("guards")) for r in au), len(au)); n["_sin permiso"] = [r for r in au if not pant[r].get("guards")]
    return n
if __name__ == "__main__":
    a = sys.argv[1:]; ver = "-v" in a; a = [x for x in a if x != "-v"]; total = {}
    print(f"{'':32}" + "".join(f"{x:>17}" for x in ("pantallas", "ciertas", "campos", "ciertos", "obligatorio", "regl.ciertas", "reglas", "permisos")))
    for inv, b in zip(a[::2], a[1::2]):
        t = json.load(open(inv, encoding="utf-8")); n = medir(t, b); f = ""
        for k, v in n.items():
            if k[0] == "_":
                continue
            s = total.setdefault(k, [0, 0]); s[0] += v[0]; s[1] += v[1]; f += f"{v[0]:>9}/{v[1]:<3}{(100*v[0]//v[1] if v[1] else 0):>3}%"
        print(f"{t['project'][:31]:32}" + f)
        if ver:
            for k, v in n.items():
                if k[0] == "_" and v: print("     ", k[1:], v[:14])
    print(f"{'TOTAL':32}" + "".join(f"{s[0]:>9}/{s[1]:<3}{(100*s[0]//s[1] if s[1] else 0):>3}%" for s in total.values()))
