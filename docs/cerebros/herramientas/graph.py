"""Turn a bunji-brain/1 JSON into a typed graph: <out>.graph.json, <out>.mmd (Mermaid) and <out>.sqlite (FTS + paths)."""
import json, sys, sqlite3, re, collections

def norm(route):
    return re.sub(r'\{[^}/]+\}', ':id', route or '')

def graph(b):
    nodes, edges = {}, []
    def node(i, kind, **kw):
        nodes.setdefault(i, {'id': i, 'kind': kind, **kw})
    def edge(a, rel, c, **kw):
        edges.append({'from': a, 'rel': rel, 'to': c, **kw})
    sysid = 'system'
    node(sysid, 'system', name=b['system']['name'], stack=b['system']['stack'], databases=b['system']['databases'])
    for r in b['roles']:
        node('role:' + r['name'], 'role', name=r['name']); edge(sysid, 'has_role', 'role:' + r['name'])
    merged = collections.OrderedDict()
    for s in b['screens']:
        m = merged.setdefault(norm(s['route']), {**s, 'routes': [], 'titles': [], 'middleware': [], 'fields': [], 'actions': []})
        m['routes'].append(s['route'])
        for k in ('titles', 'middleware', 'fields', 'actions'):
            m[k] = m[k] + [x for x in s[k] if x not in m[k]]
        m['explored'] = m['explored'] or s['explored']
    screens = list(merged.values())
    by_route = {norm(s['route']): s for s in screens}
    for s in screens:
        s['route'] = norm(s['route'])
        sid = 'screen:' + s['route']
        node(sid, 'screen', route=s['route'], aliases=[r for r in s['routes'] if r != s['route']], method=s.get('method'),
             title=' / '.join(s['titles']), explored=s['explored'], source=s.get('source', []))
        edge(sysid, 'has_screen', sid)
        for m in s['middleware']:
            for part in m.split(','):
                node('guard:' + part, 'guard', name=part); edge(sid, 'protected_by', 'guard:' + part)
        for f in s['fields']:
            fid = f"field:{s['route']}#{f['name']}"
            node(fid, 'field', name=f['name'], type=f['type'], required=f['required']); edge(sid, 'has_field', fid, messages=f.get('messages', {}))
            for r in f['rules']:
                rid = f"rule:{r['kind']}({','.join(r['params'])})"
                node(rid, 'rule', rule=r['kind'], params=r['params']); edge(fid, 'validated_by', rid)
        for a in s['actions']:
            dst = by_route.get(norm(a['goes_to_route']))
            if dst:
                edge(sid, 'navigates_to', 'screen:' + dst['route'], via=a['kind'], labels=a['labels'][:6], locators={l: a['locators'].get(l) for l in a['labels'][:6]},
                     roles=a['roles'], result=a['result'], destructive=a['destructive'])
                for ro in a['roles']:
                    edge('role:' + ro, 'can_reach', 'screen:' + dst['route'])
    seen, uniq = set(), []
    for e in edges:
        k = json.dumps(e, sort_keys=True)
        if k not in seen: seen.add(k); uniq.append(e)
    return {'format': 'bunji-graph/1', 'project': b.get('project', {}), 'nodes': list(nodes.values()), 'edges': uniq}

def mermaid(g):
    ids = {}
    def mid(n): return ids.setdefault(n, 'n%d' % len(ids))
    o = ['flowchart LR']
    screens = [n for n in g['nodes'] if n['kind'] == 'screen']
    for n in screens:
        o.append(f'  {mid(n["id"])}["{n["route"]}"]')
    for e in g['edges']:
        if e['rel'] == 'navigates_to' and e['from'] != e['to']:
            lab = ', '.join(e['labels'][:2]).replace('"', "'")
            o.append(f'  {mid(e["from"])} -->|"{lab}"| {mid(e["to"])}')
    for e in g['edges']:
        if e['rel'] == 'protected_by':
            o.append(f'  {mid(e["from"])} -.-> {mid(e["to"])}{{{{"{e["to"][6:]}"}}}}')
    return '\n'.join(dict.fromkeys(o)) + '\n'

def sqlite(g, path):
    import os
    if os.path.exists(path): os.remove(path)
    db = sqlite3.connect(path)
    db.executescript('''CREATE TABLE nodes(id TEXT PRIMARY KEY, kind TEXT, data TEXT);
        CREATE TABLE edges(src TEXT, rel TEXT, dst TEXT, data TEXT);
        CREATE INDEX e_src ON edges(src); CREATE INDEX e_dst ON edges(dst);
        CREATE VIRTUAL TABLE search USING fts5(id, kind, text);''')
    for n in g['nodes']:
        db.execute('INSERT INTO nodes VALUES(?,?,?)', (n['id'], n['kind'], json.dumps(n, ensure_ascii=False)))
        db.execute('INSERT INTO search VALUES(?,?,?)', (n['id'], n['kind'], ' '.join(str(v) for k, v in n.items() if k not in ('id', 'kind') and v)))
    for e in g['edges']:
        db.execute('INSERT INTO edges VALUES(?,?,?,?)', (e['from'], e['rel'], e['to'], json.dumps(e, ensure_ascii=False)))
    db.commit(); db.close()

if __name__ == '__main__':
    src, out = sys.argv[1:3]
    g = graph(json.load(open(src)))
    json.dump(g, open(out + '.graph.json', 'w'), ensure_ascii=False, indent=1)
    open(out + '.mmd', 'w').write(mermaid(g))
    sqlite(g, out + '.sqlite')
    print(out, len(g['nodes']), 'nodos', len(g['edges']), 'aristas')
