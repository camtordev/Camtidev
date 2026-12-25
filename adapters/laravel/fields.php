// Prints the validation rules that a Laravel application declares, as the framework itself reads them: the ones that come
// from another class ("...UserRules::email()") or from an object (Password::min(8)) are in no file as text. It reads the
// arrays of rules() methods, of $rules and of the calls that validate, and evaluates each one inside the sandbox; what
// depends on a variable is left out. Bunji runs it with "php -r" in the folder of the application.
error_reporting(0);
require getcwd() . '/vendor/autoload.php';
$app = require getcwd() . '/bootstrap/app.php';
$app->make(Illuminate\Contracts\Console\Kernel::class)->bootstrap();

function rule($kind, ...$params) { return ['kind' => $kind, 'params' => array_map('strval', $params)]; }

/** The rules that depend on the values of the form: they hold for some submissions only, so they are not said. */
const CONDITIONAL = ['RequiredIf', 'RequiredUnless', 'ProhibitedIf', 'ExcludeIf', 'ConditionalRules'];

/** The rules of one entry as Laravel would read them: strings "name:params" and objects. */
function flat($value) {
    $out = [];
    foreach (is_array($value) ? $value : [$value] as $r) {
        if (is_string($r)) {
            $out = array_merge($out, is_array($value) || strpos($r, 'regex:') !== false ? [$r] : explode('|', $r));
        } elseif ($r instanceof Closure || (is_object($r) && in_array(class_basename($r), CONDITIONAL))) {
            continue;
        } elseif (is_array($r)) {
            $out[] = implode(':', [array_shift($r), implode(',', $r)]);
        } elseif (is_object($r)) {
            $text = method_exists($r, '__toString') ? (string) $r : null;
            $out = array_merge($out, $text === null ? [$r] : (strpos($text, 'regex:') !== false ? [$text] : explode('|', $text)));
        }
    }
    return array_values(array_filter($out, function ($r) { return $r !== ''; }));
}

function fieldOf($o, $name) {
    try { $p = new ReflectionProperty($o, $name); return $p->getValue($o); } catch (Throwable $e) { return null; }
}

function ofObject($o) {
    $name = class_basename($o);
    if ($name === 'Password') {
        $out = array_filter([rule('minLength', fieldOf($o, 'min') ?? 8), fieldOf($o, 'max') ? rule('maxLength', fieldOf($o, 'max')) : null]);
        foreach (['mixedCase', 'letters', 'numbers', 'symbols'] as $p) { if (fieldOf($o, $p)) $out[] = rule('custom', $p); }
        return array_values($out);
    }
    if ($name === 'Enum' && enum_exists((string) fieldOf($o, 'type'))) {
        return [rule('enum', ...array_map(function ($c) { return $c->value ?? $c->name; }, fieldOf($o, 'type')::cases()))];
    }
    return [rule('custom', lcfirst($name))];
}

function ofText($text, $kind, $field) {
    [$name, $list] = array_pad(explode(':', $text, 2), 2, '');
    $name = strtolower($name);
    $p = $list === '' ? [] : ($name === 'regex' ? [$list] : array_map('trim', str_getcsv($list, ',', '"', '')));
    $low = ['text' => 'minLength', 'number' => 'min'][$kind] ?? null;
    $high = ['text' => 'maxLength', 'number' => 'max'][$kind] ?? null;
    switch ($name) {
        case 'nullable': case 'string': case 'sometimes': case 'bail': case 'filled': case 'present': return [];
        case 'required': case 'email': return [rule($name)];
        case 'unique': case 'exists': return [rule($name, ...array_filter(array_slice($p, 0, 2), function ($x) { return $x !== 'NULL'; }))];
        case 'in': return [rule('enum', ...$p)];
        case 'regex': return [rule('pattern', preg_replace('/^(.)(.*)\1[a-zA-Z]*$/s', '$2', $list))];
        case 'min': return [$low ? rule($low, $p[0]) : rule('custom', $text)];
        case 'max': return [$high ? rule($high, $p[0]) : rule('custom', $text)];
        case 'size': return $low ? [rule($low, $p[0]), rule($high, $p[0])] : [rule('custom', $text)];
        case 'between': return $low ? [rule($low, $p[0]), rule($high, $p[1])] : [rule('custom', $text)];
        case 'confirmed': return [rule('custom', 'equalTo:' . ($p[0] ?? $field . '_confirmation'))];
        case 'same': return [rule('custom', 'equalTo:' . $p[0])];
    }
    return [rule('custom', $text)];
}

function rulesOf($value, $field) {
    $flat = flat($value);
    $names = array_map(function ($r) { return is_string($r) ? strtolower(explode(':', $r)[0]) : ''; }, $flat);
    $kind = 'text';
    foreach (['number' => ['numeric', 'integer', 'decimal', 'digits'], 'file' => ['file', 'image', 'mimes', 'mimetypes'],
        'list' => ['array', 'list']] as $k => $of) { if (array_intersect($of, $names)) $kind = $k; }
    $out = [];
    foreach ($flat as $r) {
        foreach (is_string($r) ? ofText($r, $kind, $field) : ofObject($r) as $x) { if (!in_array($x, $out)) $out[] = $x; }
    }
    return $out;
}

/** The parts of a list between $from and $to, separated by the commas of its own level. */
function parts($tokens, $from, $to) {
    $out = []; $depth = 0; $start = $from;
    for ($i = $from; $i <= $to; $i++) {
        $t = $i < $to ? $tokens[$i]->text : ',';
        if (in_array($t, ['[', '(', '{', '{$', '${', '#['])) $depth++;
        elseif (in_array($t, [']', ')', '}'])) $depth--;
        elseif ($t === ',' && $depth === 0) { if ($i > $start) $out[] = [$start, $i]; $start = $i + 1; }
    }
    return $out;
}

function closing($tokens, $open) {
    for ($i = $open, $depth = 0; $i < count($tokens); $i++) {
        if (in_array($tokens[$i]->text, ['[', '(', '{', '{$', '${', '#['])) $depth++;
        elseif (in_array($tokens[$i]->text, [']', ')', '}']) && --$depth === 0) return $i;
    }
    return count($tokens);
}

/** Evaluates a constant expression of the file in its own namespace. What needs a variable is not evaluated, except a
 *  rule such as Rule::unique('users')->ignore($user), of which the part before the variable is enough. */
function evaluate($tokens, $from, $to, $head, $class, &$ok) {
    $code = '';
    for ($i = $from; $i < $to; $i++) {
        $t = $tokens[$i];
        if ($t->is([T_VARIABLE, T_FN, T_FUNCTION])) {
            if (!preg_match('/^\s*((?:\\\\?\w+)*\\\\?Rule::(?:unique|exists)\([^()]*\))/', $code, $m)) { $ok = false; return null; }
            $code = $m[1];
            break;
        }
        $code .= in_array(strtolower($t->text), ['self', 'static']) && $class ? '\\' . $class : $t->text;
    }
    $ok = trim($code) !== '';
    try { return $ok ? eval($head . 'return [' . $code . '];') : null; } catch (Throwable $e) { $ok = false; return null; }
}

function listOf($tokens, $open, $head, $class) {
    $fields = [];
    foreach (parts($tokens, $open + 1, closing($tokens, $open)) as [$a, $b]) {
        while ($a < $b && $tokens[$a]->is([T_WHITESPACE, T_COMMENT, T_DOC_COMMENT])) $a++;
        if (!$tokens[$a]->is(T_CONSTANT_ENCAPSED_STRING)) continue;
        for ($arrow = $a; $arrow < $b && !$tokens[$arrow]->is(T_DOUBLE_ARROW); $arrow++);
        $name = trim($tokens[$a]->text, '\'"');
        $v = $arrow + 1;
        while ($v < $b && $tokens[$v]->is(T_WHITESPACE)) $v++;
        if ($v >= $b || strpos($name, '*') !== false) continue;
        $rules = [];
        $whole = $tokens[$v]->text !== '[';
        foreach ($whole ? [[$v, $b]] : parts($tokens, $v + 1, closing($tokens, $v)) as [$x, $y]) {
            $got = evaluate($tokens, $x, $y, $head, $class, $ok);
            if ($ok) $rules = array_merge($rules, $whole && count($got) === 1 && is_string($got[0] ?? null)
                ? flat($got[0]) : ($whole && is_array($got[0] ?? null) ? $got[0] : $got));
        }
        $fields[$name] = rulesOf($rules, $name);
    }
    return $fields;
}

function read($path) {
    $tokens = array_values(PhpToken::tokenize(file_get_contents($path)));
    $head = ''; $uses = ''; $space = ''; $class = $method = null; $depth = 0; $found = [];
    $next = function ($i) use ($tokens) { do $i++; while (isset($tokens[$i]) && $tokens[$i]->isIgnorable()); return $i; };
    for ($i = 0, $n = count($tokens); $i < $n; $i++) {
        $t = $tokens[$i];
        if ($t->is([T_NAMESPACE, T_USE]) && !$class) {
            for ($line = ''; $i < $n && $tokens[$i]->text !== ';'; $i++) $line .= $tokens[$i]->text;
            if ($t->is(T_NAMESPACE)) $space = trim(substr($line, 9)); else $uses .= $line . ';';
            $head = ($space ? "namespace $space;" : '') . $uses;
        } elseif ($t->is(T_CLASS) && !$class && $tokens[$next($i)]->is(T_STRING)) {
            $class = $tokens[$next($i)]->text;
        } elseif ($t->is(T_FUNCTION) && $tokens[$next($i)]->is(T_STRING)) {
            $method = $tokens[$next($i)]->text;
        } elseif ($class) {
            $open = null; $scope = $class;
            if ($t->is(T_RETURN) && $method === 'rules') $open = $next($i);
            elseif ($t->is(T_VARIABLE) && $t->text === '$rules' && $tokens[$next($i)]->text === '=') $open = $next($next($i));
            elseif ($t->is(T_STRING) && in_array($t->text, ['validate', 'make', 'validateWithBag']) && $tokens[$next($i)]->text === '(') {
                $scope = "$class@$method";
                if ($t->text === 'make' && $tokens[$i - 2]->text !== 'Validator') continue;
                $call = $next($i);
                foreach (parts($tokens, $call + 1, closing($tokens, $call)) as [$a, $b]) {
                    while ($tokens[$a]->isIgnorable()) $a++;
                    if ($tokens[$a]->text === '[') { $open = $a; break; }
                }
            }
            if ($open !== null && ($tokens[$open]->text ?? '') === '[') {
                foreach (listOf($tokens, $open, $head, ltrim("$space\\$class", '\\')) as $name => $rules) {
                    $found[$scope][$name] = $rules;
                }
            }
        }
    }
    return $found;
}

/** The rules that a FormRequest gives when the framework asks for them: many build them with methods, of their own or of
 *  a trait, and those are in no array of rules(). */
function asked($path) {
    global $app;
    $code = file_get_contents($path);
    if (!preg_match('/^\s*(?:final\s+|readonly\s+)*class\s+(\w+)\s+extends/m', $code, $c)) return [];
    $space = preg_match('/^\s*namespace\s+([\w\\\\]+)/m', $code, $n) ? $n[1] . '\\' : '';
    $class = $space . $c[1];
    if (!is_subclass_of($class, Illuminate\Foundation\Http\FormRequest::class) || !method_exists($class, 'rules')) return [];
    $request = $class::create('/', 'POST');
    $request->setContainer($app);
    $request->setUserResolver(function () {
        $model = config('auth.providers.users.model');
        return $model && class_exists($model) ? new $model : null;
    });
    $route = (new Illuminate\Routing\Route(['POST'], '/', function () {}))->bind($request);
    $request->setRouteResolver(function () use ($route) { return $route; });
    $rules = $app->call([$request, 'rules']);
    $fields = [];
    foreach (is_array($rules) ? $rules : [] as $name => $value) {
        if (is_string($name) && strpos($name, '*') === false) $fields[$name] = rulesOf($value, $name);
    }
    return [$c[1] => $fields];
}

$out = [];
foreach (new RecursiveIteratorIterator(new RecursiveDirectoryIterator(getcwd() . '/app', FilesystemIterator::SKIP_DOTS)) as $file) {
    if ($file->getExtension() !== 'php' || $file->getSize() > 500000) continue;
    try { $found = read($file->getPathname()); } catch (Throwable $e) { $found = []; }
    try {
        foreach (asked($file->getPathname()) as $scope => $fields) {
            foreach ($fields as $name => $rules) {
                foreach ($rules as $x) { if (!in_array($x, $found[$scope][$name] ?? [])) $found[$scope][$name][] = $x; }
                $found[$scope][$name] = $found[$scope][$name] ?? [];
            }
        }
    } catch (Throwable $e) { /* it needs more than a request: what its text says stays */ }
    foreach ($found as $scope => $fields) {
        foreach ($fields as $name => $rules) $out[] = ['scope' => $scope, 'kind' => 'form', 'name' => $name, 'rules' => $rules];
    }
}
usort($out, function ($a, $b) { return [$a['scope']] <=> [$b['scope']]; });
echo "\nBUNJI_FIELDS ", json_encode($out, JSON_UNESCAPED_SLASHES | JSON_UNESCAPED_UNICODE |
    (defined('JSON_INVALID_UTF8_SUBSTITUTE') ? JSON_INVALID_UTF8_SUBSTITUTE : 0)), "\n";
