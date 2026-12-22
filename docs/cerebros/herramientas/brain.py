"""Merge the published model of a Bunji run into one 'brain' file (JSON + Markdown)."""
import json, sys, os, collections

def load(d, n, default):
    p = os.path.join(d, n + '.json')
    return json.load(open(p)) if os.path.exists(p) else default

def build(ws, name):
    pub = os.path.join(ws, 'review/published')
    L = {k: load(pub, k, []) for k in ('screens','states','elements','fields','rules','actions','transitions','roles','flows','integrations','components','discrepancies','facts')}
    stack = load(os.path.join(ws, 'analysis'), 'stack', {})
    rep = load(os.path.join(ws, 'explore'), 'report', {})
    byid = lambda xs: {x['id']: x for x in xs}
    states, elements, actions, fields, roles = map(byid, (L['states'], L['elements'], L['actions'], L['fields'], L['roles']))
    facts = byid(L['facts'])
    ev = byid(load(pub, 'evidence', []))
    ing = load(os.path.join(ws, 'ingest'), 'source', {})
    msgs = collections.defaultdict(dict)
    for ft in L['facts']:
        if ft['predicate'].startswith('message:'):
            _, kind, lang = ft['predicate'].split(':')
            msgs[ft['subject']].setdefault(kind, {})[lang] = ft['value']

    def code_refs(ids):
        out = []
        for i in ids:
            for e in facts.get(i, {}).get('evidence', []):
                r = ev.get(e, {})
                if r.get('kind') == 'llm' and ':' in r.get('ref', '') and r['ref'] not in out: out.append(r['ref'])
        return out
    rules_by_field = collections.defaultdict(list)
    for r in L['rules']:
        rules_by_field[r['field']].append(r)
    states_by_screen = collections.defaultdict(list)
    for s in L['states']:
        states_by_screen[s['screen']].append(s)
    screen_of_state = {s['id']: s['screen'] for s in L['states']}
    trans_from = collections.defaultdict(list)
    for t in L['transitions']:
        trans_from[t['from']].append(t)
    elems_by_state = collections.defaultdict(list)
    for e in L['elements']:
        elems_by_state[e['state']].append(e)
    act_by_elem = {a['element']: a for a in L['actions']}
    fields_by_screen = collections.defaultdict(list)
    for f in L['fields']:
        fields_by_screen[f['screen']].append(f)

    def fact_values(ids, pred=None):
        return [facts[i]['value'] for i in ids if i in facts and (pred is None or facts[i]['predicate'] == pred)]

    screens = []
    for sc in sorted(L['screens'], key=lambda s: s['route']):
        sts = states_by_screen[sc['id']]
        fl = []
        for f in sorted(fields_by_screen[sc['id']], key=lambda f: f['name']):
            fl.append({'id': f['id'], 'name': f['name'], 'type': f.get('data_type'), 'required': f.get('required', False),
                       'messages': msgs.get(f['id'], {}),
                       'rules': [{'id': r['id'], 'kind': r['kind'], 'params': r.get('params', [])} for r in rules_by_field[f['id']]]})
        acts = []
        for st in sts:
            for t in trans_from[st['id']]:
                a = actions.get(t['action'], {})
                el = elements.get(a.get('element'), {})
                target = states.get(t['to'], {})
                acts.append({'action': t['action'], 'kind': a.get('kind'), 'label': el.get('accessible_name'),
                             'locators': sorted(el.get('locators', []), key=lambda l: l['priority'])[:2],
                             'destructive': a.get('destructive', False), 'result': t.get('result'),
                             'role': roles.get(t.get('role'), {}).get('name'),
                             'goes_to_route': next((s['route'] for s in L['screens'] if s['id'] == screen_of_state.get(t['to'])), None),
                             'goes_to_state': target.get('name')})
        groups = collections.OrderedDict()
        for a in acts:
            g = groups.setdefault((a['kind'], a['goes_to_route'], a['result']),
                                  {'kind': a['kind'], 'goes_to_route': a['goes_to_route'], 'result': a['result'],
                                   'destructive': False, 'labels': [], 'roles': [], 'locators': {}})
            g['destructive'] |= bool(a['destructive'])
            if a['label'] and a['label'] not in g['labels']: g['labels'].append(a['label']); g['locators'][a['label']] = a['locators']
            if a['role'] and a['role'] not in g['roles']: g['roles'].append(a['role'])
        uniq = sorted(groups.values(), key=lambda g: (g['goes_to_route'] or '', g['kind'] or ''))
        elems = [{'role': e.get('accessible_role'), 'name': e.get('accessible_name')} for st in sts for e in elems_by_state[st['id']]]
        seen = set(); elems = [e for e in elems if (e['role'], e['name']) not in seen and not seen.add((e['role'], e['name']))]
        screens.append({'id': sc['id'], 'route': sc['route'], 'method': sc.get('method'), 'titles': sorted({s['name'] for s in sts if s.get('name')}),
                        'visibility': sc.get('visibility'), 'tech_status': sc.get('tech_status'),
                        'middleware': sorted(set(fact_values(sc.get('facts', []), 'route.middleware'))),
                        'source': code_refs(sc.get('facts', [])),
                        'fields': fl, 'actions': uniq, 'elements': elems, 'states': [s.get('name') or s['id'] for s in sts], 'explored': bool(sts)})
    brain = {
        'format': 'bunji-brain/1',
        'project': {'commit': ing.get('sha'), 'analysis_key': os.path.basename(ws.rstrip('/')), 'tool': ing.get('toolVersion'),
                    'languages': [c.get('language') for c in stack.get('components', [])]},
        'system': {'name': name, 'analysis_key': os.path.basename(ws.rstrip('/')),
                   'stack': [{k: c.get(k) for k in ('path', 'language', 'framework', 'kind', 'packageManager', 'port')} for c in stack.get('components', [])],
                   'databases': [d['engine'] for d in (stack.get('databases') or [])],
                   'external': {'mail': stack.get('mail'), 'login': stack.get('login'), 'storage': stack.get('storage')}},
        'roles': [{'id': r['id'], 'name': r['name']} for r in L['roles']],
        'screens': screens,
        'flows': L['flows'], 'integrations': L['integrations'], 'components': L['components'], 'discrepancies': L['discrepancies'],
        'exploration': {'routes': rep.get('routes'), 'coverage': rep.get('coverage'), 'logins': rep.get('logins')},
        'counts': {k: len(v) for k, v in L.items()},
        'notes': 'Generated from review/published of a Bunji run. Evidence of each claim: facts.json/evidence.json of that run.',
    }
    return brain

def md(b):
    s = b['system']; o = [f"# Cerebro de {s['name']}", '',
        f"Formato `{b['format']}` · análisis `{s['analysis_key'][:12]}` · stack: " + ', '.join(f"{c['language']}/{c['framework']}" for c in s['stack']) +
        (' · bases: ' + ', '.join(s['databases']) if s['databases'] else ''), '',
        'Roles: ' + (', '.join(r['name'] for r in b['roles']) or 'ninguno'), '', f"## Pantallas ({len(b['screens'])})", '']
    for sc in b['screens']:
        o.append(f"### `{sc['route']}`" + (f" — {' / '.join(sc['titles'])}" if sc['titles'] else ''))
        meta = [f"método {sc['method']}"] if sc.get('method') else []
        if sc['middleware']: meta.append('protegida por ' + ', '.join(sc['middleware']))
        if sc['visibility'] and sc['visibility'] != 'visible': meta.append(sc['visibility'])
        if meta: o.append('_' + ' · '.join(meta) + '_')
        if sc['fields']:
            o += ['', 'Campos:']
            for f in sc['fields']:
                rs = ', '.join(r['kind'] + (f"({','.join(r['params'])})" if r['params'] else '') for r in f['rules'])
                o.append(f"- `{f['name']}` ({f['type']}){' **obligatorio**' if f['required'] else ''}" + (f" — reglas: {rs}" if rs else ''))
        if sc['actions']:
            o += ['', 'Acciones:']
            for a in sc['actions']:
                dest = f" → `{a['goes_to_route']}`" if a['goes_to_route'] else ''
                lab = ', '.join('«' + l + '»' for l in a['labels'][:4]) + (f" y {len(a['labels']) - 4} más" if len(a['labels']) > 4 else '')
                o.append(f"- {a['kind']} {lab}{dest}" + (f" [{a['result']}]" if a['result'] else '') + (' ⚠ destructiva' if a['destructive'] else '') + (f" (roles: {', '.join(a['roles'])})" if a['roles'] else ''))
        if not sc.get('explored'):
            o.append('_Pantalla conocida por el código; no se llegó a ella con el navegador._')
        o.append('')
    return '\n'.join(o)

if __name__ == '__main__':
    ws, name, out = sys.argv[1:4]
    b = build(ws, name)
    json.dump(b, open(out + '.json', 'w'), ensure_ascii=False, indent=1, sort_keys=False)
    open(out + '.md', 'w').write(md(b))
    print(name, b['counts'], len(open(out + '.json').read()) // 1024, 'KB json')
