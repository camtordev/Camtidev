"""Reference implementation of the .bto container (BTO v1): pack a bunji-graph/1 JSON, then query it without a database.

bto.py pack <graph.json> <out.bto> [meta.json]   bto.py info <f.bto>   bto.py verify <graph.json> <f.bto>
bto.py search <f.bto> words...   bto.py explain <f.bto> <route>   bto.py guide <f.bto> <from> <to> [role]
                   bto.py path <f.bto> <from> <to>   bto.py context <f.bto> <route>
"""
import hashlib, json, re, struct, sys, unicodedata, zlib, collections

MAGIC = b'BTO\x01'
TAGS = (b'META', b'STRS', b'NODE', b'EDGE', b'INDX')
KINDS = ('system', 'role', 'screen', 'field', 'rule', 'guard')
RELS = ('has_role', 'has_screen', 'has_field', 'validated_by', 'protected_by', 'navigates_to', 'can_reach', 'access')

def put(n, out):
    while n >= 0x80:
        out.append(n & 0x7F | 0x80); n >>= 7
    out.append(n)

def get(buf, i):
    n = s = 0
    while True:
        b = buf[i]; i += 1; n |= (b & 0x7F) << s; s += 7
        if b < 0x80: return n, i

def words(text):
    t = unicodedata.normalize('NFD', str(text).lower())
    return set(re.findall(r'[a-z0-9]{3,}', ''.join(c for c in t if not unicodedata.combining(c))))

def pack(g, meta):
    canon = lambda o: json.dumps(o, ensure_ascii=False, sort_keys=True, separators=(',', ':'))
    nodes = sorted(g['nodes'], key=lambda n: n['id'])
    idx = {n['id']: i for i, n in enumerate(nodes)}
    strs = {''}
    for n in nodes:
        strs.add(n['id']); strs.add(canon({k: v for k, v in n.items() if k not in ('id', 'kind')}))
    edges = sorted(g['edges'], key=lambda e: (idx[e['from']], RELS.index(e['rel']), idx[e['to']], canon(e)))
    for e in edges:
        strs.add(canon({k: v for k, v in e.items() if k not in ('from', 'rel', 'to')}))
    inv = collections.defaultdict(list)
    for i, n in enumerate(nodes):
        for w in words(n['id'] + ' ' + canon({k: v for k, v in n.items() if k not in ('id', 'kind')})): inv[w].append(i)
    strs.update(inv)
    table = sorted(strs); sid = {s: i for i, s in enumerate(table)}
    strs_b = b'\0'.join(s.encode() for s in table)
    nb = bytearray(); put(len(nodes), nb)
    for n in nodes:
        put(KINDS.index(n['kind']), nb); put(sid[n['id']], nb)
        put(sid[canon({k: v for k, v in n.items() if k not in ('id', 'kind')})], nb)
    eb = bytearray(); put(len(edges), eb)
    counts = collections.Counter(idx[e['from']] for e in edges)
    for i in range(len(nodes)): put(counts[i], eb)
    for e in edges:
        put(RELS.index(e['rel']), eb); put(idx[e['to']], eb)
        put(sid[canon({k: v for k, v in e.items() if k not in ('from', 'rel', 'to')})], eb)
    ib = bytearray(); put(len(inv), ib)
    for w in sorted(inv):
        put(sid[w], ib); put(len(inv[w]), ib); prev = 0
        for i in inv[w]: put(i - prev, ib); prev = i
    raw = {b'META': canon(meta).encode(), b'STRS': strs_b, b'NODE': bytes(nb), b'EDGE': bytes(eb), b'INDX': bytes(ib)}
    comp = {t: zlib.compress(raw[t], 9) for t in TAGS}
    head = MAGIC + struct.pack('<B', len(TAGS)); off = len(head) + len(TAGS) * (4 + 8 + 4 + 4 + 32)
    d = b''
    for t in TAGS:
        d += t + struct.pack('<QII', off, len(comp[t]), len(raw[t])) + hashlib.sha256(raw[t]).digest(); off += len(comp[t])
    body = head + d + b''.join(comp[t] for t in TAGS)
    return body + hashlib.sha256(body).digest()

class Bto:
    def __init__(self, data):
        assert data[:4] == MAGIC, 'not a .bto file'
        assert hashlib.sha256(data[:-32]).digest() == data[-32:], 'corrupt file'
        self.data, self.dir, p = data, {}, 5
        for _ in range(data[4]):
            tag, off, clen, rlen = data[p:p + 4], *struct.unpack('<QII', data[p + 4:p + 20]); self.dir[tag] = (off, clen, rlen, data[p + 20:p + 52]); p += 52
        self._cache = {}
    def sec(self, tag):
        if tag not in self._cache:
            off, clen, rlen, h = self.dir[tag]; raw = zlib.decompress(self.data[off:off + clen])
            assert len(raw) == rlen and hashlib.sha256(raw).digest() == h, tag; self._cache[tag] = raw
        return self._cache[tag]
    @property
    def meta(self): return json.loads(self.sec(b'META'))
    @property
    def strs(self):
        if 'strs' not in self._cache: self._cache['strs'] = self.sec(b'STRS').decode().split('\0')
        return self._cache['strs']
    def nodes(self):
        if 'nodes' not in self._cache:
            b, (n, i) = self.sec(b'NODE'), get(self.sec(b'NODE'), 0); out = []
            for _ in range(n):
                k, i = get(b, i); a, i = get(b, i); c, i = get(b, i)
                out.append({'id': self.strs[a], 'kind': KINDS[k], **json.loads(self.strs[c] or '{}')})
            self._cache['nodes'] = out
        return self._cache['nodes']
    def edges(self):
        if 'edges' not in self._cache:
            b = self.sec(b'EDGE'); m, i = get(b, 0); nn = len(self.nodes()); cnt = []
            for _ in range(nn): c, i = get(b, i); cnt.append(c)
            out = []
            for s, c in enumerate(cnt):
                for _ in range(c):
                    r, i = get(b, i); d, i = get(b, i); a, i = get(b, i)
                    out.append({'from': self.nodes()[s]['id'], 'rel': RELS[r], 'to': self.nodes()[d]['id'], **json.loads(self.strs[a] or '{}')})
            self._cache['edges'] = out
        return self._cache['edges']
    def search(self, text):
        b = self.sec(b'INDX'); n, i = get(b, 0); want = words(text); hits = collections.Counter()
        for _ in range(n):
            w, i = get(b, i); c, i = get(b, i); cur = 0; ids = []
            for _ in range(c): d, i = get(b, i); cur += d; ids.append(cur)
            if self.strs[w] in want:
                for x in ids: hits[x] += 1
        return [self.nodes()[x] for x, _ in sorted(hits.items(), key=lambda t: (-t[1], t[0]))]
    def path(self, a, b, role=None):
        adj = collections.defaultdict(list)
        for e in self.edges():
            if e['rel'] == 'navigates_to' and (not role or not e.get('roles') or role in e['roles']): adj[e['from']].append(e)
        prev, q = {a: None}, collections.deque([a])
        while q:
            n = q.popleft()
            for e in adj[n]:
                if e['to'] not in prev: prev[e['to']] = e; q.append(e['to'])
        if b not in prev: return None
        out, n = [], b
        while prev[n]: out.append(prev[n]); n = prev[n]['from']
        return out[::-1]
    def screen_id(self, route):
        route = '/'.join(':id' if p.startswith(':') or (p.startswith('{') and p.endswith('}')) else p for p in route.split('/'))
        ids = {n['id'] for n in self.nodes()}
        if 'screen:' + route not in ids: raise KeyError('screen not found: ' + route)
        return 'screen:' + route
    def guide(self, a, b, role=None):
        """Steps to go from screen a to screen b, ready for an HTML overlay: what to click, where it is, and where it leads."""
        p = self.path(self.screen_id(a), self.screen_id(b), role)
        if p is None: return None
        steps = []
        for e in p:
            label = (e.get('labels') or [''])[0]
            steps.append({'on_screen': e['from'][7:], 'action': 'click', 'label': label, 'text': f'Pulsa «{label}».',
                          'locators': e.get('locators', {}).get(label) or [], 'leads_to': e['to'][7:], 'roles': e.get('roles', [])})
        return {'project': self.meta.get('project', {}), 'from': a, 'to': b, 'role': role, 'steps': steps}
    def explain(self, route):
        sid = self.screen_id(route); nodes = {n['id']: n for n in self.nodes()}; s = nodes[sid]; out = {
            'route': s['route'], 'aliases': s.get('aliases', []), 'title': s.get('title'), 'method': s.get('method'),
            'explored_in_browser': s.get('explored'), 'source': s.get('source', []), 'status': s.get('status'),
            'untrusted_text_on_page': s.get('untrusted_text', []), 'external_unavailable': s.get('external_unavailable', []), 'guards': [], 'fields': [], 'goes_to': [], 'roles_that_reach_it': []}
        for e in self.edges():
            if e['to'] == sid and e['rel'] == 'can_reach': out['roles_that_reach_it'].append(e['from'][5:])
            if e['to'] == sid and e['rel'] == 'access': out.setdefault('access', {})[e['from'][5:]] = e.get('result')
            if e['from'] != sid: continue
            if e['rel'] == 'protected_by': out['guards'].append(nodes[e['to']]['name'])
            elif e['rel'] == 'has_field':
                f = nodes[e['to']]
                rules = [{'rule': nodes[x['to']]['rule'], 'params': nodes[x['to']]['params']} for x in self.edges() if x['from'] == f['id'] and x['rel'] == 'validated_by']
                out['fields'].append({'name': f['name'], 'type': f['type'], 'required': f['required'], 'rules': rules, 'error_messages': e.get('messages', {})})
            elif e['rel'] == 'navigates_to':
                out['goes_to'].append({'route': e['to'][7:], 'by': e.get('labels', []), 'roles': e.get('roles', []), 'result': e.get('result')})
        out['roles_that_reach_it'] = sorted(set(out['roles_that_reach_it']))
        return {'project': self.meta.get('project', {}), 'screen': out}
    def context(self, screen):
        nodes = {n['id']: n for n in self.nodes()}; s = nodes[screen]; out = [f"{s['route']} | {s.get('title', '')} | {'explorada' if s.get('explored') else 'solo codigo'}"]
        for e in self.edges():
            if e['from'] == screen and e['rel'] == 'protected_by': out.append('guarda: ' + nodes[e['to']]['name'])
            if e['from'] == screen and e['rel'] == 'has_field':
                f = nodes[e['to']]; rs = [nodes[x['to']]['rule'] + ('(' + ','.join(nodes[x['to']]['params']) + ')' if nodes[x['to']]['params'] else '') for x in self.edges() if x['from'] == f['id'] and x['rel'] == 'validated_by']
                out.append(f"campo {f['name']}:{f['type']}{'*' if f['required'] else ''} {' '.join(rs)}")
            if e['from'] == screen and e['rel'] == 'navigates_to': out.append(f"va a {nodes[e['to']]['route']} por {','.join(e.get('labels', [])[:3])} [{','.join(e.get('roles', []))}]")
        return '\n'.join(out)

def canon_graph(g):
    k = lambda o: json.dumps(o, sort_keys=True)
    return sorted(map(k, g['nodes'])), sorted(map(k, g['edges']))

if __name__ == '__main__':
    c, a = sys.argv[1], sys.argv[2:]
    if c == 'pack':
        g = json.load(open(a[0])); meta = json.load(open(a[2])) if len(a) > 2 else {}
        open(a[1], 'wb').write(pack(g, {'format': 'bto/1', 'graph': g.get('format'), 'project': g.get('project', {}), **meta}))
    elif c == 'info':
        t = Bto(open(a[0], 'rb').read())
        print(json.dumps(t.meta, ensure_ascii=False)); [print(k.decode(), v[1], 'B comprimido', v[2], 'B') for k, v in t.dir.items()]
    elif c == 'verify':
        g = json.load(open(a[0])); t = Bto(open(a[1], 'rb').read())
        ok = canon_graph(g) == canon_graph({'nodes': t.nodes(), 'edges': t.edges()}); print('roundtrip', 'OK' if ok else 'FALLA'); sys.exit(not ok)
    elif c == 'search':
        for n in Bto(open(a[0], 'rb').read()).search(' '.join(a[1:]))[:15]: print(n['kind'], n['id'])
    elif c == 'path':
        p = Bto(open(a[0], 'rb').read()).path('screen:' + a[1], 'screen:' + a[2])
        print('sin camino' if p is None else '\n'.join(f"{e['from'][7:]} --[{', '.join(e.get('labels', [])[:2])}]--> {e['to'][7:]}" for e in p))
    elif c == 'guide':
        print(json.dumps(Bto(open(a[0], 'rb').read()).guide(a[1], a[2], a[3] if len(a) > 3 else None), ensure_ascii=False, indent=1))
    elif c == 'explain': print(json.dumps(Bto(open(a[0], 'rb').read()).explain(a[1]), ensure_ascii=False, indent=1))
    elif c == 'context': print(Bto(open(a[0], 'rb').read()).context('screen:' + a[1]))
