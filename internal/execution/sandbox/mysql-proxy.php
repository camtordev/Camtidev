<?php
/*
 * Runs beside a PHP application in the sandbox, never in its project. It answers where the applications look for a MySQL
 * of their own computer (the socket and the ports of localhost), accepts any user and password, and gives each
 * connection the database of the sandbox, whatever name the code has for it.
 *
 * Usage: php mysql-proxy.php, with BUNJI_PHP_SQL_URL=mysql://user:password@host:port/database.
 * It works from PHP 5.6 on. The names in capitals are the ones of the MySQL protocol.
 */
error_reporting(E_ALL & ~E_WARNING & ~E_NOTICE);
set_time_limit(0);

const SOCKET = '/tmp/mysql.sock';
const TOP_BUFFER = 1048576;

const COM_INIT_DB = 0x02;
const COM_QUERY = 0x03;
const COM_CHANGE_USER = 0x11;
const COM_STMT_PREPARE = 0x16;
const COM_RESET_CONNECTION = 0x1f;

const CLIENT_CONNECT_WITH_DB = 0x8;
const CLIENT_PROTOCOL_41 = 0x200;
const CLIENT_SECURE_CONNECTION = 0x8000;
const CLIENT_PLUGIN_AUTH = 0x80000;
// The capabilities that change nothing in the commands of a client, or only in what both ends understand: LONG_PASSWORD,
// FOUND_ROWS, LONG_FLAG, LOCAL_FILES, IGNORE_SPACE, PROTOCOL_41, INTERACTIVE, TRANSACTIONS, MULTI_STATEMENTS,
// MULTI_RESULTS, PS_MULTI_RESULTS and DEPRECATE_EOF. Neither TLS nor compression, since nobody else is on the way.
const PASSED = 0x01072787;

// The modes of the MySQL of XAMPP, for which most of these applications were written, are not strict.
const SQL_MODE = "SET SESSION sql_mode='NO_ENGINE_SUBSTITUTION'";

$target = parse_url(getenv('BUNJI_PHP_SQL_URL'));
$target['name'] = substr($target['path'], 1);

function packet($number, $payload)
{
    return substr(pack('V', strlen($payload)), 0, 3) . chr($number & 255) . $payload;
}

function read_bytes($stream, $length)
{
    $data = '';
    while (strlen($data) < $length) {
        $piece = fread($stream, $length - strlen($data));
        if ($piece === false || $piece === '') {
            throw new Exception('the connection was closed');
        }
        $data .= $piece;
    }
    return $data;
}

/** Returns the number and the payload of the next packet, while a connection starts. */
function read_packet($stream)
{
    $head = read_bytes($stream, 4);
    $length = unpack('V', substr($head, 0, 3) . "\0");
    return array(ord($head[3]), $length[1] ? read_bytes($stream, $length[1]) : '');
}

function native_password($password, $salt)
{
    $hash = sha1($password, true);
    return $password === '' ? '' : $hash ^ sha1($salt . sha1($hash, true), true);
}

function sha2_password($password, $salt)
{
    $hash = hash('sha256', $password, true);
    return $password === '' ? '' : $hash ^ hash('sha256', hash('sha256', $hash, true) . $salt, true);
}

function scramble($plugin, $password, $salt)
{
    return $plugin === 'caching_sha2_password' ? sha2_password($password, $salt) : native_password($password, $salt);
}

/** Reads the greeting of the server: its version, its capabilities, its salt and its way to check a password. */
function parse_greeting($payload)
{
    if (ord($payload[0]) === 0xff) {
        throw new Exception(substr($payload, 3));
    }
    $end = strpos($payload, "\0", 1);
    $rest = substr($payload, $end + 1);
    $low = unpack('v', substr($rest, 13, 2));
    $high = unpack('v', substr($rest, 18, 2));
    $plugin = substr($rest, 31 + max(13, ord($rest[20]) - 8));
    return array('version' => substr($payload, 1, $end - 1), 'capabilities' => $low[1] | $high[1] << 16,
        'salt' => substr($rest, 4, 8) . substr($rest, 31, 12), 'plugin' => rtrim($plugin, "\0"));
}

/** Opens a connection to the server that already sent its greeting, for a client with those options. */
function login($server, $greeting, $capabilities, $options, $target)
{
    $capabilities |= CLIENT_CONNECT_WITH_DB | CLIENT_PROTOCOL_41 | CLIENT_SECURE_CONNECTION | CLIENT_PLUGIN_AUTH;
    $answer = scramble($greeting['plugin'], $target['pass'], $greeting['salt']);
    fwrite($server, packet(1, pack('V', $capabilities) . $options . str_repeat("\0", 23) . $target['user'] . "\0" .
        chr(strlen($answer)) . $answer . $target['name'] . "\0" . $greeting['plugin'] . "\0"));
    $salt = $greeting['salt'];
    while (true) {
        list($number, $payload) = read_packet($server);
        $kind = ord($payload[0]);
        if ($kind === 0x00) {
            return $payload;
        } elseif ($kind === 0xff) {
            throw new Exception(substr($payload, 9));
        } elseif ($kind === 0xfe) { // it prefers another way
            $end = strpos($payload, "\0", 1);
            $salt = substr($payload, $end + 1, 20);
            $plugin = substr($payload, 1, $end - 1);
            fwrite($server, packet($number + 1, scramble($plugin, $target['pass'], $salt)));
        } elseif ($payload === "\x01\x04") { // the whole password, encrypted with the key that it gives
            fwrite($server, packet($number + 1, "\x02"));
        } elseif ($kind === 0x01 && strlen($payload) > 2) {
            $plain = $target['pass'] . "\0";
            $mask = str_repeat($salt, (int) ceil(strlen($plain) / strlen($salt)));
            openssl_public_encrypt($plain ^ $mask, $secret, substr($payload, 1), OPENSSL_PKCS1_OAEP_PADDING);
            fwrite($server, packet($number + 1, $secret));
        }
    }
}

/** Starts the session of a new client and returns it. */
function open_session($client, $target)
{
    stream_set_timeout($client, 10);
    $server = stream_socket_client('tcp://' . $target['host'] . ':' . $target['port'], $code, $message, 10);
    if (!$server) {
        fwrite($client, packet(0, "\xff" . pack('v', 2002) . 'the database of the sandbox does not answer'));
        throw new Exception($message);
    }
    stream_set_timeout($server, 10);
    $first = read_packet($server);
    $greeting = parse_greeting($first[1]);
    $offered = $greeting['capabilities'] & PASSED | CLIENT_CONNECT_WITH_DB | CLIENT_SECURE_CONNECTION | CLIENT_PLUGIN_AUTH;
    // 45 is utf8mb4_general_ci, which every version of PHP knows; the one of MySQL 8 is not in the old ones.
    fwrite($client, packet(0, "\x0a" . $greeting['version'] . "\0" . pack('V', 1) . "bunjibun\0" .
        pack('v', $offered & 0xffff) . chr(45) . pack('v', 2) . pack('v', $offered >> 16) . chr(21) .
        str_repeat("\0", 10) . "jibunjibunji\0" . "mysql_native_password\0"));
    list($number, $answer) = read_packet($client);
    $wanted = unpack('V', substr($answer, 0, 4));
    $names = array();
    if ($wanted[1] & CLIENT_CONNECT_WITH_DB) {
        $rest = substr($answer, strpos($answer, "\0", 32) + 1);
        $rest = substr($rest, 1 + ord($rest[0]));
        $names = array(substr($rest, 0, strcspn($rest, "\0")));
    }
    try {
        $ok = login($server, $greeting, $wanted[1] & PASSED, substr($answer, 4, 5), $target);
        fwrite($server, packet(0, chr(COM_QUERY) . SQL_MODE));
        read_packet($server);
    } catch (Exception $e) {
        fwrite($client, packet($number + 1, "\xff" . pack('v', 1045) . '#28000' . $e->getMessage()));
        throw $e;
    }
    fwrite($client, packet($number + 1, $ok));
    stream_set_blocking($client, false);
    stream_set_blocking($server, false);
    return array('client' => $client, 'server' => $server, 'names' => $names, 'read' => '', 'left' => 0,
        'to_client' => '', 'to_server' => '');
}

/** Returns a question about the tables of the database of the author as one about the ones of the sandbox. */
function rewrite_catalog($sql, $quoted, $target)
{
    if (preg_match('/^\s*SHOW\s/i', $sql)) {
        return preg_replace('/^(\s*SHOW\s+(?:(?:EXTENDED|FULL|OPEN)\s+)*(?:TABLES|TABLE\s+STATUS|TRIGGERS|EVENTS|' .
            '(?:COLUMNS|FIELDS|INDEX|INDEXES|KEYS)\s+(?:FROM|IN)\s+\S+)\s+(?:FROM|IN)\s+)' .
            '(?:`' . $quoted . '`|' . $quoted . '(?![\w$]))/i', '${1}`' . $target . '`', $sql);
    }
    if (stripos($sql, 'information_schema') !== false) {
        return preg_replace('/(["\'])' . $quoted . '\1/i', '${1}' . $target . '${1}', $sql);
    }
    return $sql;
}

/** Returns the statement without the name of the database of the author, and remembers the one that it chooses. */
function rewrite_sql($sql, &$names, $target)
{
    if (preg_match('/^\s*USE\s+`?([^`;\s]+)`?\s*;?\s*$/i', $sql, $m)) {
        $names[] = $m[1];
        return 'USE `' . $target . '`';
    }
    if (preg_match('/^\s*(CREATE|DROP|ALTER)\s+(DATABASE|SCHEMA)\b[^;]*;?\s*$/i', $sql)) {
        return 'DO 0';
    }
    if (preg_match('/^\s*SET\b.*sql_mode/is', $sql)) { // MySQL 8 does not know this mode, which old frameworks set
        return preg_replace('/,?NO_AUTO_CREATE_USER\b/', '', $sql);
    }
    foreach (array_unique($names) as $name) {
        if ($name !== '' && $name !== $target && stripos($sql, $name) !== false) {
            $quoted = preg_quote($name, '/');
            // The texts between quotes are data, and stay.
            $clean = preg_replace('/(?:\'(?:[^\'\\\\]++|\\\\.)*+\'|"(?:[^"\\\\]++|\\\\.)*+")(*SKIP)(*FAIL)|' .
                '(?<![\w`.])(?:`' . $quoted . '`|' . $quoted . ')\s*\.\s*(?=[`\w*])/is', '', $sql);
            $sql = rewrite_catalog($clean === null ? $sql : $clean, $quoted, $target);
        }
    }
    return $sql;
}

function rewrite_command($payload, &$names, $target)
{
    $command = $payload === '' ? -1 : ord($payload[0]);
    if ($command === COM_INIT_DB) {
        $names[] = substr($payload, 1);
        return chr($command) . $target;
    } elseif ($command === COM_CHANGE_USER) {
        return chr(COM_RESET_CONNECTION);
    } elseif ($command === COM_QUERY || $command === COM_STMT_PREPARE) {
        return chr($command) . rewrite_sql(substr($payload, 1), $names, $target);
    }
    return $payload;
}

/** Moves to the server what the client wrote, with its commands rewritten. A command in several packets passes as it is. */
function forward(&$session, $target)
{
    while ($session['read'] !== '') {
        if ($session['left'] > 0) {
            $piece = substr($session['read'], 0, $session['left']);
            $session['to_server'] .= $piece;
            $session['left'] -= strlen($piece);
            $session['read'] = (string) substr($session['read'], strlen($piece));
            continue;
        }
        if (strlen($session['read']) < 4) {
            return;
        }
        $length = unpack('V', substr($session['read'], 0, 3) . "\0");
        $length = $length[1];
        $number = ord($session['read'][3]);
        if ($number !== 0 || $length >= 0xffffff) {
            $session['left'] = $length + 4;
            continue;
        }
        if (strlen($session['read']) < $length + 4) {
            return;
        }
        $payload = (string) substr($session['read'], 4, $length);
        $session['read'] = (string) substr($session['read'], $length + 4);
        $session['to_server'] .= packet(0, rewrite_command($payload, $session['names'], $target));
    }
}

/** Writes what fits of the buffer; false says that the other end closed. */
function drain($stream, &$buffer)
{
    $written = fwrite($stream, substr($buffer, 0, 65536));
    if ($written === false || $written === 0 && feof($stream)) {
        return false;
    }
    $buffer = (string) substr($buffer, $written);
    return true;
}

/** Moves the bytes that are ready in a session; false says that it ended. */
function pump(&$session, $read, $write, $target)
{
    if (in_array($session['client'], $read, true)) {
        $data = fread($session['client'], 65536);
        if ($data === false || $data === '') {
            return false;
        }
        $session['read'] .= $data;
        forward($session, $target);
    }
    if (in_array($session['server'], $read, true)) {
        $data = fread($session['server'], 65536);
        if ($data === false || $data === '') {
            drain($session['client'], $session['to_client']);
            return false;
        }
        $session['to_client'] .= $data;
    }
    return !(in_array($session['client'], $write, true) && !drain($session['client'], $session['to_client']) ||
        in_array($session['server'], $write, true) && !drain($session['server'], $session['to_server']));
}

@unlink(SOCKET);
$listeners = array(stream_socket_server('unix://' . SOCKET));
chmod(SOCKET, 0777);
// 3306, and the ports of the usual second installation and of MAMP.
foreach (array(3306, 3307, 3308, 8889) as $port) {
    $listener = stream_socket_server('tcp://127.0.0.1:' . $port);
    if ($listener) {
        $listeners[] = $listener;
    }
}

$sessions = array();
while (true) {
    $read = $listeners;
    $write = array();
    foreach ($sessions as $session) {
        if (strlen($session['to_server']) < TOP_BUFFER) {
            $read[] = $session['client'];
        }
        if (strlen($session['to_client']) < TOP_BUFFER) {
            $read[] = $session['server'];
        }
        if ($session['to_client'] !== '') {
            $write[] = $session['client'];
        }
        if ($session['to_server'] !== '') {
            $write[] = $session['server'];
        }
    }
    $except = null;
    if (!stream_select($read, $write, $except, null)) {
        continue;
    }
    foreach ($sessions as $i => $session) {
        if (!pump($sessions[$i], $read, $write, $target['name'])) {
            fclose($session['client']);
            fclose($session['server']);
            unset($sessions[$i]);
        }
    }
    foreach ($listeners as $listener) {
        if (in_array($listener, $read, true) && ($client = stream_socket_accept($listener, 0))) {
            try {
                $sessions[] = open_session($client, $target);
            } catch (Exception $e) {
                fwrite(STDERR, 'mysql-proxy: ' . $e->getMessage() . "\n");
                fclose($client);
            }
        }
    }
}
