#!/usr/bin/env python3
"""Precision de lo confirmado (status both) y acceso real por rol. Uso: confirmado.py inventario.json cerebro.bto roles.json [...]
roles.json dice que rol del inventario es cada rol usado: {"hod": "HOD"}."""
import json, os, sys, collections
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__))); import medir as M
C, base = M.C, M.base
tot = collections.Counter()
a = sys.argv[1:]
for inv, bto, rol in zip(a[::3], a[1::3], a[2::3]):
    t = json.load(open(inv)); R = M.leer(bto); roles = json.loads(rol); n = collections.Counter(); mal = collections.defaultdict(list)
    real = {C.norm(p["route"]): p for p in t["pages"]}; ruta = {r["id"]: C.norm(r["route"]) for r in R if r["kind"] == "screen"}
    F = {(C.norm(f["route"]), base(d["name"])): d for f in t["forms"] for d in f["fields"]}; campo = {r["id"]: (ruta[r["screen"]], base(r["name"])) for r in R if r["kind"] == "field"}
    fix = lambda x: (x[0], base(x[1])) if x[0] == "equalto" else x
    for r in R:
        if r["kind"] == "screen": ok, k = ruta[r["id"]] in real, "pantalla"
        elif r["kind"] == "field":
            if ruta[r["screen"]] not in real: continue
            ok, k = campo[r["id"]] in F, "campo"
        elif r["kind"] == "rule":
            d = F.get(campo[r["field"]]); g = M.regla(r)
            if d is None: continue
            if r["type"] == "required": ok = bool(d.get("required"))
            elif g[0] in C.KINDS: ok = g in {fix(c) for x in d.get("rules", []) for c in [C.comparable(x)] if c}
            else: continue
            k = "regla"
        else: continue
        n[k, r["status"], ok] += 1
        if not ok: mal[k, r["status"]].append(r["id"].split(":", 1)[1])
    for r in R:
        if r["kind"] != "screen" or ruta[r["id"]] not in real: continue
        au = real[ruta[r["id"]]].get("auth", "public")
        for u, v in (r.get("access") or {}).items():
            if u not in roles and u != "public": continue
            debe = au == "public" or (u != "public" and (au == "login" or au.split(":")[-1].lower() in [x.lower() for x in roles[u]]))
            if au != "public" and au != "login" and not au.startswith("role:"): continue
            n["acceso", "app", (v == "yes") == debe] += 1
            if (v == "yes") != debe: mal["acceso", "app"].append(f"{ruta[r['id']]} {u}={v} inventario={au}")
    print("##", t["project"]); [print("  ", *k, len(v), v[:9]) for k, v in sorted(mal.items())]; tot += n
print("TOTAL"); [print(f"  {k} {s}: {tot[k,s,True]}/{tot[k,s,True]+tot[k,s,False]}") for k, s in sorted({x[:2] for x in tot})]
