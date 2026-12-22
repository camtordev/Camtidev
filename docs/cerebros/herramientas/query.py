"""Query a .sqlite brain: search <text> | path <route-a> <route-b> | around <route> | rules <field-name>."""
import sqlite3, sys, json, collections

db = sqlite3.connect(sys.argv[1]); cmd, args = sys.argv[2], sys.argv[3:]
if cmd == 'search':
    for i, k, t in db.execute('SELECT id, kind, snippet(search,2,"[","]","…",8) FROM search WHERE search MATCH ? LIMIT 15', (' OR '.join(args),)):
        print(f'{k:7} {i}  {t}')
elif cmd == 'path':
    import re
    norm = lambda r: re.sub(r'\{[^}/]+\}', ':id', r)
    a, b = 'screen:' + norm(args[0]), 'screen:' + norm(args[1])
    prev, q = {a: None}, collections.deque([a])
    while q:
        n = q.popleft()
        for dst, data in db.execute("SELECT dst, data FROM edges WHERE src=? AND rel='navigates_to'", (n,)):
            if dst not in prev: prev[dst] = (n, json.loads(data)); q.append(dst)
    if b not in prev: sys.exit('sin camino')
    steps, n = [], b
    while prev[n]: steps.append((prev[n][0], prev[n][1], n)); n = prev[n][0]
    for s, e, d in reversed(steps): print(f"{s[7:]} --[{', '.join(e['labels'][:2])}]--> {d[7:]}")
elif cmd == 'around':
    n = 'screen:' + args[0]
    for rel, dst in db.execute('SELECT rel, dst FROM edges WHERE src=?', (n,)): print('->', rel, dst)
    for rel, src in db.execute('SELECT rel, src FROM edges WHERE dst=?', (n,)): print('<-', rel, src)
elif cmd == 'rules':
    for f, r in db.execute("SELECT e.src, e.dst FROM edges e WHERE e.rel='validated_by' AND e.src LIKE ?", (f'%#{args[0]}',)): print(f, '->', r)
