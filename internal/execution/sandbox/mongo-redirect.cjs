// Loaded by Bunji in the sandbox, never in the project: sends the MongoDB connections to the database of the sandbox.
const Module = require('module');

const target = process.env.BUNJI_MONGO_URI;
const load = Module._load;
const wrapped = new WeakMap();
const redirect = (uri) => (typeof uri === 'string' && /^mongodb(\+srv)?:/.test(uri) ? target : uri);

function wrap(driver) {
  const Client = driver.MongoClient;
  if (typeof Client !== 'function') return driver;
  class SandboxClient extends Client {
    constructor(uri, ...rest) { super(redirect(uri), ...rest); }
    static connect(uri, ...rest) { return super.connect(redirect(uri), ...rest); }
  }
  return new Proxy(driver, {
    get: (d, key) => (key === 'MongoClient' ? SandboxClient : Reflect.get(d, key)),
    // versions before 4 export a connect function
    apply: (d, self, args) => Reflect.apply(d, self, [redirect(args[0]), ...args.slice(1)]),
  });
}

if (target) {
  Module._load = function (request) {
    const driver = load.apply(this, arguments);
    if (request !== 'mongodb' || !driver) return driver;
    if (!wrapped.has(driver)) wrapped.set(driver, wrap(driver));
    return wrapped.get(driver);
  };
}
