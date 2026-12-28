# The rules that the views of Flask and Django check by hand. It runs after the shared part of python.yaml.
import ast, inspect, re, textwrap

def literal(n):
    try:
        return ast.literal_eval(n)
    except Exception:
        return None

SENT = {'form', 'POST', 'values', 'data', 'json'}
ERROR = {'danger', 'error', 'warning', 'warn', 'fail', 'alert'}
# What a message says when all went well, and the calls that only answer: a block with any other one does the work.
WELL = re.compile(r'welcome|success|logged|thank|saved|sent|created|updated|check your|bienvenid|'
                  r'gracias|xito', re.I)
BAD = re.compile(r'error|invalid|danger|too|long|short|must|least|most|max|required|fail|4\d\d|'
                 r'demasiado|debe', re.I)
ANSWERS = re.compile(r'flash|print|abort|error|exception|http|warning|url_for|redirect|render|reverse|jsonify|response|'
                     r'gettext|format|_$|^(get|all|str|len|dict)$', re.I)
# The models where a value that is found is refused for other reasons.
FORBIDDEN = re.compile(r'\bbans?\b|banned|black_?list|block|den(y|ied)|disposable', re.I)
OPPOSITE = {'Lt': 'GtE', 'LtE': 'Gt', 'Gt': 'LtE', 'GtE': 'Lt', 'Eq': 'NotEq', 'NotEq': 'Eq'}

class Checks(object):
    """The rules that a view checks by hand on what a form sends: lengths, repeated and stored values."""
    def __init__(self, f):
        self.names, self.stored, self.rules = {}, {}, []
        tree = ast.parse(textwrap.dedent(inspect.getsource(f)))
        assigned = [n for n in ast.walk(tree)
                    if isinstance(n, ast.Assign) and len(n.targets) == 1 and isinstance(n.targets[0], ast.Name)]
        for n in assigned:
            name, field = n.targets[0].id, self.sent(n.value)
            if field:  # a variable that holds two fields holds none
                self.names[name] = field if self.names.get(name, field) == field else ''
        for n in sorted(assigned, key=lambda n: n.lineno):
            self.stored.setdefault(n.targets[0].id, []).append((n.lineno, self.query(n.value)))
        for n in ast.walk(tree):
            if isinstance(n, ast.If):
                said, left = self.refuses(n.body)
                self.sure = said or any(BAD.search(ast.dump(s)) for s in n.body)
                if said or left:
                    self.test(n.test, False, said)
                elif n.orelse and not isinstance(n.orelse[0], ast.If) and self.refuses(n.orelse)[0]:
                    self.test(n.test, True, True)

    def sent(self, n):
        """The field that an expression reads from the request."""
        while isinstance(n, ast.Call) and isinstance(n.func, ast.Attribute) and n.func.attr in ('strip', 'lower', 'upper', 'title'):
            n = n.func.value
        if isinstance(n, ast.Name):
            return self.names.get(n.id) or None
        if isinstance(n, ast.Call) and isinstance(n.func, ast.Attribute) and n.func.attr == 'get' and n.args:
            box, key = n.func.value, n.args[0]
        elif isinstance(n, ast.Subscript):
            box, key = n.value, getattr(n.slice, 'value', n.slice) if type(n.slice).__name__ == 'Index' else n.slice
        else:
            return None
        key = literal(key)
        of_request = isinstance(box, ast.Attribute) and box.attr in SENT and getattr(box.value, 'id', '') == 'request'
        return key if of_request and key and '.' not in str(key) else None

    def query(self, n):
        """The field that a query looks for, when it is the only one: User.query.filter_by(email=email).first()."""
        found, asks = [], False
        for c in ast.walk(n):
            if isinstance(c, ast.Call) and isinstance(c.func, ast.Attribute) and c.func.attr in ('filter_by', 'filter', 'get'):
                asks = asks or any(getattr(o, 'attr', '') in ('query', 'objects') for o in ast.walk(c.func))
                if any(FORBIDDEN.search(str(getattr(o, 'attr', getattr(o, 'id', '')))) for o in ast.walk(c.func)):
                    return None
                for k in c.keywords:
                    found.append(self.sent(k.value))
        return found[0] if asks and len(found) == 1 else None

    def refuses(self, body):
        """Whether a block says an error, and whether it only leaves the view; not the ones inside it."""
        said = left = False
        works = any(isinstance(s, (ast.If, ast.For, ast.With, ast.Try)) for s in body) or any(
            not ANSWERS.search(getattr(c.func, 'attr', getattr(c.func, 'id', '')))
            and getattr(getattr(c.func, 'value', None), 'id', '') != 'messages'
            for s in body for c in ast.walk(s) if isinstance(c, ast.Call))
        for s in body:
            left = left or isinstance(s, (ast.Return, ast.Raise))
            c = s.value if isinstance(s, ast.Expr) else None
            if not isinstance(c, ast.Call):
                continue
            name = getattr(c.func, 'attr', getattr(c.func, 'id', ''))
            if name == 'flash':
                kind = [literal(a) for a in c.args[1:]] + [literal(k.value) for k in c.keywords if k.arg == 'category']
                said = said or (str(kind[0]).lower() in ERROR if kind else not works and not WELL.search(ast.dump(c)))
            elif getattr(getattr(c.func, 'value', None), 'id', '') == 'messages':
                said = said or name in ('error', 'warning')
            left = left or name == 'abort'
        return said, left and not works

    def test(self, n, good, said):
        if isinstance(n, ast.BoolOp):
            if good == isinstance(n.op, ast.And):
                for v in n.values:
                    self.test(v, good, said)
        elif isinstance(n, ast.UnaryOp) and isinstance(n.op, ast.Not):
            if self.sent(n.operand) and not good and said:
                self.add(self.sent(n.operand), 'required')
            elif not isinstance(n.operand, ast.Name):
                self.test(n.operand, not good, said)
        elif isinstance(n, ast.Compare) and len(n.ops) == 1:
            self.compare(n.left, type(n.ops[0]).__name__, n.comparators[0], good, said)
        elif not good and said:
            before = [q for line, q in self.stored.get(getattr(n, 'id', None), []) if line < n.lineno]
            who = (before[-1] if before else None) if isinstance(n, ast.Name) else self.query(n)
            if who and not self.sent(n):
                self.add(who, 'unique')

    def compare(self, a, op, b, good, said):
        op = op if good else OPPOSITE.get(op)
        limit = literal(b)
        if isinstance(a, ast.Call) and getattr(a.func, 'id', '') == 'len' and isinstance(limit, int):
            who = self.sent(a.args[0])
            low = {'Gt': limit + 1, 'GtE': limit, 'Eq': limit}.get(op)
            high = {'Lt': limit - 1, 'LtE': limit, 'Eq': limit}.get(op)
            if who and low:
                self.add(*((who, 'required') if low == 1 else (who, 'minLength', low)))
            if who and high and (good or self.sure):  # leaving with a long text may be the way that goes on
                self.add(who, 'maxLength', high)
        elif limit == '' and op == 'NotEq' and self.sent(a) and said:
            self.add(self.sent(a), 'required')
        elif op == 'Eq' and self.sent(a) and self.sent(b):
            for x, y in ((a, b), (b, a)):
                if self.repeats(self.sent(x), self.sent(y)):
                    self.add(self.sent(x), 'custom', 'equalTo:' + self.sent(y))
                    break

    def repeats(self, name, of):
        """password2, confirm_password, cpassword or password_again for password or password1."""
        rest = re.sub('confirm(ation|ed)?|repeat|again|verify|^re_?|^c(?=pass)|[2]$', '', name.lower()).strip('_-')
        of = re.sub('1$', '', of.lower()).strip('_-')
        return rest != name.lower() and bool(rest) and (of.startswith(rest) or of.endswith(rest))

    def add(self, name, kind, *params):
        self.rules.append((name, rule(kind, *params)))

    def fields(self):
        out = {}
        for name, r in self.rules:
            same = [o for n, o in self.rules if n == name and o['kind'] == r['kind']]
            if all(o == r for o in same) and r not in out.setdefault(name, []):
                out[name].append(r)
        return [dict(name=n, rules=out[n]) for n in sorted(out) if out[n]]

def checked(view, cls):
    """The fields that the code of a view checks by hand."""
    found = []
    views = [getattr(cls, m, None) for m in ('post', 'put')] if cls else [view]
    for f in views:
        while hasattr(f, '__wrapped__'):
            f = f.__wrapped__
        if hasattr(f, '__code__'):
            found += Checks(f).fields()
    return found


def by_hand(routes):
    """The fields that the views check, each view as one more form of its route."""
    listed, seen = [], set()
    for r in routes:
        checks = r.pop('checks', None)
        if checks:
            own = r['action'].replace('.', '_')
            r['forms'] = r.get('forms', []) + [own]
            listed += [dict(scope=own, kind='form', **f) for f in checks if own not in seen]
            seen.add(own)
    return listed


def unique_rules(model, column, name):
    """unique for a field of a model, alone or within the other fields of its group."""
    if getattr(column, 'unique', False):
        return [rule('unique')]
    if getattr(column, 'is_relation', False):
        return []
    groups = [g for g in together(model) if name in g and len(g) > 1]
    return [rule('unique', *['within:' + o for o in g if o != name]) for g in groups]


def together(model):
    """The groups of fields of a model of Django that are unique together, without a condition."""
    groups = [tuple(g) for g in getattr(model._meta, 'unique_together', ()) or ()]
    for c in getattr(model._meta, 'constraints', ()):
        if type(c).__name__ == 'UniqueConstraint' and getattr(c, 'condition', None) is None and \
                getattr(c, 'fields', ()):
            groups.append(tuple(c.fields))
    return groups
