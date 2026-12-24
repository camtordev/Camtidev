// Loaded by Bunji in the sandbox, never in the project: sends the connections of mysql, mysql2, pg and postgres to the
// database of the sandbox. It changes what the drivers understand of their configuration, so every way to write it (a
// URL, an object, a pool) ends there; the other options stay. A failure here leaves the driver as it was.
const Module = require('module');
const { URL } = require('url'); // not global before Node 10

const target = parse(process.env.BUNJI_SQL_URL);

function parse(url) {
  try {
    const u = new URL(url);
    return { url, scheme: u.protocol.slice(0, -1), host: u.hostname, port: Number(u.port), user: u.username,
      password: u.password, database: u.pathname.slice(1) };
  } catch (e) {
    return null;
  }
}

// The names that the application gives to its database, in the configuration or in USE. Its sentences lose them: the
// sandbox has one database, with another name.
const names = new Set();

function sandboxed(sql) {
  if (typeof sql !== 'string') return sql;
  const use = /^\s*use\s+[`"]?([\w$-]+)[`"]?\s*;?\s*$/i.exec(sql);
  if (use) {
    names.add(use[1]);
    return 'USE `' + target.database + '`';
  }
  if (/^\s*(create|drop)\s+(database|schema)\b[^;]*;?\s*$/i.test(sql)) return 'DO 0';
  let out = sql;
  names.forEach((name) => {
    if (name === target.database) return;
    const escaped = name.replace(/[$-]/g, '\\$&');
    out = out.replace(new RegExp('\\b(from|join|into|update|table|exists)(\\s+)[`"]?' + escaped + '[`"]?\\.', 'gi'), '$1$2');
    // Questions about its tables are about the ones of the sandbox.
    if (/^\s*show\s/i.test(out)) {
      out = out.replace(new RegExp('^(\\s*show\\s+(?:(?:extended|full|open)\\s+)*(?:tables|table\\s+status|' +
        '(?:columns|fields|index|indexes|keys)\\s+(?:from|in)\\s+\\S+)\\s+(?:from|in)\\s+)' +
        '(?:`' + escaped + '`|' + escaped + '(?![\\w$]))', 'i'), '$1`' + target.database + '`');
    } else if (/information_schema/i.test(out)) {
      out = out.replace(new RegExp('(["\'])' + escaped + '\\1', 'gi'), '$1' + target.database + '$1');
    }
  });
  return out;
}

// The class of the connection of a driver, whose sentences go through sandboxed.
function sentences(Connection) {
  for (const method of ['query', 'execute']) {
    const original = Object.prototype.hasOwnProperty.call(Connection.prototype || {}, method)
      && Connection.prototype[method];
    if (!original) continue;
    Connection.prototype[method] = function (sql, ...rest) {
      if (sql && typeof sql === 'object' && typeof sql.sql === 'string') sql.sql = sandboxed(sql.sql);
      return original.call(this, sandboxed(sql), ...rest);
    };
  }
  return Connection;
}

// The configuration that a driver made, with the address of the sandbox. The TLS options belong to the other server.
function redirect(config) {
  if (typeof config.database === 'string' && config.database) names.add(config.database);
  config.host = target.host;
  config.port = target.port;
  config.user = target.user;
  config.password = target.password;
  config.database = target.database;
  config.ssl = false;
  if (target.scheme === 'mysql') {
    config.socketPath = undefined;
    config.stream = undefined;
    config.passwordSha1 = undefined;
  } else {
    config.isDomainSocket = false;
    if (/\b(endpoint|project)=/.test(config.options || '')) config.options = undefined;
  }
  return config;
}

// The class of the configuration of a driver.
const configuration = (Config) => new Proxy(Config, {
  construct(f, args, self) {
    // a server that is not a connection, or a configuration that needs a file of the other server
    if (args[0] && args[0].isServer) return Reflect.construct(f, args, self);
    let config;
    try {
      config = Reflect.construct(f, args, self);
    } catch (e) {
      config = Reflect.construct(f, [target.url], self);
    }
    return redirect(config);
  },
});

const ADDRESS = ['host', 'hostname', 'port', 'path', 'user', 'username', 'pass', 'password', 'database', 'db', 'ssl',
  'sslmode', 'sslnegotiation', 'target_session_attrs'];
// Options of the address that are not settings of the server, which refuses a connection with a setting it ignores.
const DROPPED = /^(ssl.*|channel_binding|target_session_attrs|host|port|user|password|dbname|options)$/;

// The arguments of postgres(url, options).
function postgresArguments(a, b) {
  if (a && a.shared) return [a, b];
  const given = (!a || typeof a === 'string' ? b : a) || {};
  const options = Object.assign({}, given);
  for (const key of ADDRESS) delete options[key];
  options.ssl = false;
  const url = new URL(target.url);
  try {
    if (typeof a === 'string') {
      new URL(a).searchParams.forEach((v, k) => { if (!DROPPED.test(k)) url.searchParams.set(k, v); });
    }
  } catch (e) { /* several hosts: only its parameters are lost */ }
  return [url.href, options];
}

const postgres = (f) => new Proxy(f, { apply: (g, self, args) => Reflect.apply(g, self, postgresArguments(...args)) });

const DRIVERS = {
  mysql: [[/[\\/]node_modules[\\/]mysql[\\/]lib[\\/]ConnectionConfig\.js$/, configuration],
    [/[\\/]node_modules[\\/]mysql2[\\/]lib[\\/]connection_config\.js$/, configuration],
    [/[\\/]node_modules[\\/]mysql[\\/]lib[\\/]Connection\.js$/, sentences],
    [/[\\/]node_modules[\\/]mysql2[\\/]lib[\\/](base[\\/])?connection\.js$/, sentences]],
  postgresql: [[/[\\/]node_modules[\\/]pg[\\/]lib[\\/]connection-parameters\.js$/, configuration],
    [/[\\/]node_modules[\\/]postgres[\\/](cjs[\\/]src|lib)[\\/]index\.js$/, postgres]],
};

function wrapDrivers(drivers) {
  const load = Module._extensions['.js'];
  Module._extensions['.js'] = function (module, filename) {
    load.apply(this, arguments);
    const found = drivers.find(([file]) => file.test(filename));
    if (found && typeof module.exports === 'function') module.exports = found[1](module.exports);
  };
}

// The import of postgres loads a module that is not CommonJS, which only the hooks of Node see (22.15 or later).
function wrapPostgresModule() {
  if (typeof Module.registerHooks !== 'function' || !installed('postgres')) return;
  globalThis[Symbol.for('bunji.postgres')] = postgresArguments;
  const start = 'function Postgres(a, b) {';
  Module.registerHooks({
    load(url, context, next) {
      const loaded = next(url, context);
      if (!/\/node_modules\/postgres\/src\/index\.js$/.test(url) || !loaded.source) return loaded;
      const source = Buffer.from(loaded.source).toString();
      return Object.assign({}, loaded, { source: source.replace(start,
        start + " [a, b] = globalThis[Symbol.for('bunji.postgres')](a, b);") });
    },
  });
}

function installed(name) {
  const path = require('path');
  for (let dir = process.cwd(); ; dir = path.dirname(dir)) {
    if (require('fs').existsSync(path.join(dir, 'node_modules', name))) return true;
    if (dir === path.dirname(dir)) return false;
  }
}

if (target && DRIVERS[target.scheme]) {
  try {
    wrapDrivers(DRIVERS[target.scheme]);
    if (target.scheme === 'postgresql') wrapPostgresModule();
  } catch (e) { /* the application goes on without the hook */ }
}
