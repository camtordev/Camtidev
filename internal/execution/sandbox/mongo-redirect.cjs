// Loaded by Bunji in the sandbox, never in the project: sends the MongoDB connections to the database of the sandbox.
// It changes the exports of the driver when Node loads its file, so require() and import see the same.
const Module = require('module');

const target = process.env.BUNJI_MONGO_URI;
// Any text there is an address, also one of an example such as "your DB URI", or "undefined".
const redirect = (uri) => (typeof uri === 'string' ? target : uri);
const first = (args) => [redirect(args[0]), ...args.slice(1)];

// a function that takes the address first, called with or without new, and its static connect()
const redirected = (fn) => new Proxy(fn, {
  construct: (f, args, self) => Reflect.construct(f, first(args), self),
  apply: (f, self, args) => Reflect.apply(f, self, first(args)),
  get: (f, key) => (key === 'connect' && typeof f.connect === 'function'
    ? (...args) => f.connect(...first(args)) : Reflect.get(f, key)),
});

// The server that mongoose 4 makes by itself from the host and the port of the address.
const server = (Server) => new Proxy(Server, {
  construct(f, args, self) {
    const { hostname, port } = new (require('url').URL)(target);
    return Reflect.construct(f, [hostname, Number(port) || 27017, ...args.slice(2)], self);
  },
});

// MongoClient, and the parser that mongoose 5 calls by itself with the original address
const NAMES = ['MongoClient', 'parseConnectionString'];

function wrap(driver) {
  const changed = {};
  for (const name of NAMES) if (typeof driver[name] === 'function') changed[name] = redirected(driver[name]);
  if (typeof driver.Server === 'function' && driver.Server.length >= 2) changed.Server = server(driver.Server);
  if (!Object.keys(changed).length) return driver;
  const own = (key) => typeof key === 'string' && Object.prototype.hasOwnProperty.call(changed, key);
  return new Proxy(driver, {
    get: (d, key) => (own(key) ? changed[key] : Reflect.get(d, key)),
    // versions before 4 export a connect function
    apply: (d, self, args) => Reflect.apply(d, self, first(args)),
  });
}

const DRIVER = /[\\/]node_modules[\\/](mongodb[\\/](index|lib[\\/]index|lib[\\/]core[\\/]index)|mongodb-core[\\/]index)\.js$/;

if (target) {
  const load = Module._extensions['.js'];
  Module._extensions['.js'] = function (module, filename) {
    load.apply(this, arguments);
    if (DRIVER.test(filename) && module.exports) module.exports = wrap(module.exports);
  };
}
