# score.py <truth.json> <brain.bto>: compares Bunji's brain with an independent inventory read from the source.
import json, re, sys
sys.path.insert(0, __import__('os').path.dirname(__file__)); from bto import Bto

def norm(route):
    r = '/' + route.strip().strip('/')
    parts = []
    for p in r.split('/'):
        if re.fullmatch(r'[^{}]*(\{[^}]+\}[^{}]*)+|:[A-Za-z_]\w*\??|<([A-Za-z_]\w*:)?[A-Za-z_]\w*>|\[(\.\.\.)?\w+\]', p): p = ':id'
        parts.append(p)
    return '/'.join(parts) or '/'

UNITS = {'KB': 1024, 'K': 1024, 'MB': 1024 ** 2, 'M': 1024 ** 2, 'GB': 1024 ** 3}

def rulekey(r):
    """The kind and the value of a rule, written the same way for the inventory and the brain: custom(equalTo:x) of the
    brain is equalTo(x), its enum is in, and a size is in bytes."""
    r = r.replace(' ', '')
    c = re.fullmatch(r'custom\((\w+)(?::(.*))?\)', r, re.S)
    m = re.match(r'(\w+)(?:\((.*)\))?', r, re.S)
    if not m: return (r, '')
    kind, value = (c.group(1), c.group(2) or '') if c else (m.group(1), m.group(2) or '')
    kind = {'enum': 'in', 'confirmed': 'equalto'}.get(kind.lower(), kind.lower())
    size = re.fullmatch(r'(\d+)([KMG]B?)', value.upper())
    if kind == 'maxsize' and size: value = str(int(size.group(1)) * UNITS[size.group(2)])
    if kind == 'unique': value = ''
    if kind == 'pattern': value = re.sub(r'\\[zZ]$', '$', re.sub(r'^\\A', '^', value))
    if kind == 'equalto' and value.endswith(']'): value = value[value.rindex('[') + 1:-1]
    if kind == 'exists': value = value.replace('.', ',')
    return (kind, value)

KINDS = {'maxlength', 'minlength', 'min', 'max', 'email', 'unique', 'pattern', 'equalto', 'in', 'exists', 'accept', 'maxsize', 'maxfiles', 'boolean', 'image'}

def comparable(x):
    """A rule of the inventory without its note ("maxLength(400) (models/article.js:27)"); None for free text and required."""
    x = re.sub(r'\s+\([^()]*:\d+\)$', '', x.strip()); x = re.sub(r'^max size (\w+)$', r'maxSize(\1)', x)
    x = re.sub(r'^equals\(', 'equalTo(', x)
    k = rulekey(x)
    return k if k[0] in KINDS and re.fullmatch(r'\w+(\(.*\))?', x.replace(' ', '')) else None

def score(truth, brain):
    nodes = {n['id']: n for n in brain.nodes()}
    screens = {n['route']: n for n in nodes.values() if n['kind'] == 'screen'}
    get_screens = {r: s for r, s in screens.items() if not s.get('method') or 'GET' in s.get('method', '')}
    fields, rules = {}, {}
    for e in brain.edges():
        if e['rel'] == 'has_field':
            f = nodes[e['to']]; fields[(e['from'][7:], f['name'])] = f
        if e['rel'] == 'validated_by':
            rules.setdefault(e['from'], set()).add(rulekey(nodes[e['to']]['rule'] + ('(' + ','.join(nodes[e['to']]['params']) + ')' if nodes[e['to']]['params'] else '')))
    guarded = {e['from'][7:] for e in brain.edges() if e['rel'] == 'protected_by'}
    tpages = {norm(p['route']): p for p in truth.get('pages', [])}
    found = [r for r in tpages if r in screens]
    explored = [r for r in tpages if r in screens and screens[r].get('explored')]
    invented = [r for r in get_screens if r not in tpages and r != '/']
    tf = [(norm(f['route']), fd) for f in truth.get('forms', []) for fd in f.get('fields', []) if fd.get('type') not in ('hidden', 'submit')]
    ffound, fname, req_ok, req_n, rul_ok, rul_n = 0, 0, 0, 0, 0, 0
    names = {k[1] for k in fields}
    for route, fd in tf:
        key = (route, fd['name'])
        if fd['name'] in names: fname += 1
        if key in fields:
            ffound += 1; req_n += 1
            req_ok += int(bool(fields[key].get('required')) == bool(fd.get('required')))
            want = {k for x in fd.get('rules', []) for k in [comparable(x)] if k}
            have = rules.get('field:' + route + '#' + fd['name'], set())
            rul_n += len(want); rul_ok += len(want & have)
    auth = [r for r, p in tpages.items() if p.get('auth', 'public') != 'public' and r in screens]
    pct = lambda a, b: round(100 * a / b) if b else None
    return {'project': truth['project'], 'ui': truth.get('ui'), 'pages_truth': len(tpages),
            'page_recall': pct(len(found), len(tpages)), 'page_explored': pct(len(explored), len(tpages)),
            'invented': len(invented), 'fields_truth': len(tf), 'field_recall': pct(ffound, len(tf)),
            'field_name_recall': pct(fname, len(tf)), 'required_ok': pct(req_ok, req_n), 'rule_recall': pct(rul_ok, rul_n),
            'guard_recall': pct(sum(1 for r in auth if r in guarded), len(auth)),
            'missing_pages': [r for r in tpages if r not in screens][:12], 'invented_pages': invented[:12]}

if __name__ == '__main__':
    t = json.load(open(sys.argv[1])); b = Bto(open(sys.argv[2], 'rb').read())
    print(json.dumps(score(t, b), ensure_ascii=False))
