// Run by Bunji inside the container of the application with node -e, never written to the project. It loads the model
// files of the application, with its own mongoose, and either describes the schemas (BUNJI_STEP=describe) or turns the
// documents of BUNJI_DATA into what those models would save (BUNJI_STEP=insert).
//
// This process runs code of the application, so it must not reach any database: it never opens a socket and no server
// listens. Only its child (client.cjs), which runs no code of the application, talks to the MongoDB of the sandbox.
const fs = require('fs');
const path = require('path');
const Module = require('module');
const { pathToFileURL } = require('url');
const { spawnSync } = require('child_process');

// The applications run with the Node of their time, from 8 on: createRequire and Object.fromEntries came with 12, and
// import() with 10, which reads it only when it is used.
const createRequire = Module.createRequire || ((file) => {
  const from = new Module(file);
  from.filename = file;
  from.paths = Module._nodeModulePaths(path.dirname(file));
  const load = (name) => from.require(name);
  load.resolve = (name) => Module._resolveFilename(name, from);
  return load;
});
const fromEntries = (entries) => entries.reduce((all, [k, v]) => { all[k] = v; return all; }, {});

const quit = process.exit.bind(process);
// the variables before any code of the application runs, so it cannot give the client another address
const ENV = { ...process.env };
const LIMITS = { depth: 8, files: 400, bytes: 300 * 1024, load: 5000, total: 100000, client: 60000 };

function finish(result) {
  process.stdout.write('\nbunji-mongoose:' + JSON.stringify(result) + '\n', () => quit(0));
}

function isolate() {
  require('net').Socket.prototype.connect = function () { return this; };
  require('net').Server.prototype.listen = function () { return this; };
  require('cluster').fork = () => ({ on() {}, send() {} });
  process.exit = (code) => { throw new Error('the file ends the process (' + code + ')'); };
  process.on('uncaughtException', () => {});
  process.on('unhandledRejection', () => {});
}

// ---- the files of the models

const SKIP_DIR = new RegExp('^(node_modules|public|static|assets|views|coverage|cypress|docs?|(__)?tests?(__)?|' +
  'specs?|e2e|seed(s|er|ers|db)?|migrations?|fixtures|\\..*)$', 'i');
const SKIP_FILE = new RegExp('(^|[._-])(tests?|spec|seeds?|seeders?|migrations?|fixtures?|stories|config|min)' +
  '\\.[a-z]+$|\\.d\\.ts$', 'i');
const MODEL_DIR = /(^|[\\/])(models?|schemas?|entities)[\\/]/i;
// a model is defined with a name and a schema; with the name alone it is only read
const DEFINES = /\bmodel\s*(<[^(]*>)?\s*\(\s*[^,()]+,/;

function walk(dir, depth, found) {
  let entries = [];
  try { entries = fs.readdirSync(dir, { withFileTypes: true }); } catch (e) { return found; }
  if (typeof entries[0] === 'string') { // Node 8 gives only the names
    entries = entries.map((name) => Object.assign(fs.lstatSync(path.join(dir, name)), { name }));
  }
  for (const e of entries.sort((a, b) => (a.name < b.name ? -1 : 1))) {
    const full = path.join(dir, e.name);
    if (e.isDirectory() && depth < LIMITS.depth && !SKIP_DIR.test(e.name)) walk(full, depth + 1, found);
    else if (e.isFile() && e.name === 'package.json') found.packages.push(full);
    else if (e.isFile() && /\.(js|cjs|mjs|ts|cts|mts)$/.test(e.name)) found.sources.push(full);
  }
  return found;
}

// classify splits the sources: files that define models, their TypeScript originals and the ones that start a server.
function classify(root, sources) {
  const out = { models: [], typescript: [], servers: [], dbName: '' };
  for (const file of sources) {
    let text = '';
    try { if (fs.statSync(file).size <= LIMITS.bytes) text = fs.readFileSync(file, 'utf8'); } catch (e) { continue; }
    const named = /\bdbName\s*:\s*(?:['"`]([\w-]+)['"`]|process\.env\.(\w+))/.exec(text);
    if (named && !out.dbName) out.dbName = named[1] || process.env[named[2]] || '';
    const inModels = MODEL_DIR.test(path.relative(root, file)) && /\b(require|import)\b/.test(text);
    if (SKIP_FILE.test(path.basename(file)) || !(inModels || (/mongoose|typegoose/.test(text) && DEFINES.test(text)))) {
      continue;
    }
    if (/\.listen\s*\(/.test(text)) out.servers.push(file);
    else if (/ts$/.test(file)) out.typescript.push(file);
    else out.models.push(file);
  }
  const first = (a, b) => MODEL_DIR.test(path.relative(root, b)) - MODEL_DIR.test(path.relative(root, a));
  out.models.sort(first);
  return out;
}

async function load(file) {
  let mod;
  try {
    mod = require(file);
  } catch (e) {
    if (e.code !== 'ERR_REQUIRE_ESM' && e.code !== 'ERR_REQUIRE_ASYNC_MODULE' && !(e instanceof SyntaxError)) throw e;
    let timer;
    const late = new Promise((_, no) => { timer = setTimeout(() => no(new Error('it does not end')), LIMITS.load); });
    mod = await Promise.race([eval('(url) => import(url)')(pathToFileURL(file).href), late]);
    clearTimeout(timer);
  }
  return mod;
}

// loadAll loads the files, and the failed ones again: a model may ask for another one that comes later. Some projects
// export a function that takes mongoose and defines the model.
async function loadAll(files, mongoose, errors) {
  let pending = files.slice(0, LIMITS.files);
  for (let pass = 0; pass < 2 && pending.length; pass += 1) {
    const failed = [];
    for (const file of pending) {
      try {
        const mod = await load(file);
        const make = mod && (typeof mod === 'function' ? mod : mod.default);
        const plain = typeof make === 'function' && !make.modelName && make.length > 0;
        if (plain && DEFINES.test(make.toString())) await make(mongoose, mongoose.Schema);
      } catch (e) {
        failed.push(file);
        if (pass) errors.push(path.relative(process.cwd(), file) + ': ' + String((e && e.message) || e).split('\n')[0]);
      }
    }
    pending = failed;
  }
}

// typescript lets Node load .ts files with the tool of the project; recent versions of Node need none.
function typescript(req) {
  for (const tool of ['tsx/cjs', 'ts-node/register/transpile-only', '@swc-node/register', 'esbuild-register']) {
    try { req(tool); return; } catch (e) { /* the next one */ }
  }
}

// offline keeps the instance of mongoose from connecting: the models are enough to read and to build documents.
function offline(mongoose) {
  const conn = mongoose.connection.constructor.prototype;
  const create = mongoose.createConnection;
  const noConnect = async () => mongoose;
  for (const m of [mongoose, mongoose.mongoose || mongoose]) {
    m.connect = noConnect;
    m.createConnection = () => create.call(mongoose);
  }
  for (const c of [conn, Object.getPrototypeOf(conn)]) {
    if (Object.prototype.hasOwnProperty.call(c, 'openUri')) c.openUri = async function () { return this; };
  }
}

async function models(root, errors) {
  const { packages, sources } = walk(root, 0, { packages: [], sources: [] });
  const found = new Map();
  for (const dir of packages.map((p) => path.dirname(p)).concat(root)) {
    try {
      const req = createRequire(path.join(dir, 'noop.js'));
      const file = req.resolve('mongoose');
      if (!found.has(file)) found.set(file, { file, req, mongoose: req('mongoose') });
    } catch (e) { /* a package without mongoose */ }
  }
  if (!found.size) throw new Error('mongoose is not installed in ' + root);
  for (const m of found.values()) offline(m.mongoose);
  const first = [...found.values()][0];
  const files = classify(root, sources);
  const list = () => {
    const all = new Map();
    for (const { file, mongoose } of found.values()) {
      for (const c of mongoose.connections) {
        for (const [name, model] of Object.entries(c.models)) if (!all.has(name)) all.set(name, { model, file });
      }
    }
    return new Map([...all].sort((a, b) => (a[0] < b[0] ? -1 : 1)));
  };
  await loadAll(files.models, first.mongoose, errors);
  if (!list().size && files.typescript.length) {
    typescript(first.req);
    await loadAll(files.typescript, first.mongoose, errors);
  }
  if (!list().size) await loadAll(files.servers, first.mongoose, errors);
  return { all: list(), file: first.file, dbName: files.dbName };
}

// ---- the description of a schema

const KINDS = { String: 'string', Number: 'number', Double: 'number', Int32: 'number', Long: 'number', BigInt: 'number',
  Date: 'date', Boolean: 'bool', ObjectID: 'objectid', ObjectId: 'objectid', Buffer: 'buffer', Decimal128: 'number',
  UUID: 'uuid', Map: 'map' };

function refOf(options) {
  let ref = options && options.ref;
  if (typeof ref === 'function' && !ref.modelName) { try { ref = ref.call({}, {}); } catch (e) { return ''; } }
  if (ref && ref.modelName) return ref.modelName;
  return typeof ref === 'string' ? ref : '';
}

const scalar = (v) => (['string', 'number', 'boolean'].includes(typeof v) ? v : undefined);

function limits(type, field) {
  for (const v of type.validators || []) {
    if (v.type === 'enum') field.enum = (v.enumValues || []).filter((x) => x !== null && x !== undefined);
    if (v.type === 'minlength') field.minLength = Number(v.minlength);
    if (v.type === 'maxlength') field.maxLength = Number(v.maxlength);
    if (v.type === 'regexp' && v.regexp instanceof RegExp) {
      field.match = v.regexp.source;
      field.ignoreCase = v.regexp.ignoreCase;
    }
    for (const side of ['min', 'max']) {
      if (v.type !== side) continue;
      if (typeof v[side] === 'number') field[side] = v[side];
      if (v[side] instanceof Date) field[side] = v[side].getTime();
    }
  }
}

function describeType(name, type, depth) {
  const options = type.options || {};
  const kind = KINDS[type.instance] || 'mixed';
  const field = { name, kind, required: Boolean(type.isRequired), ref: refOf(options) };
  limits(type, field);
  if (type.defaultValue !== undefined && type.defaultValue !== null) field.default = scalar(type.defaultValue);
  if (type.schema) {
    const fields = depth < 4 ? describeSchema(type.schema, depth + 1) : [];
    const object = { name, kind: fields.length ? 'object' : 'mixed', fields };
    return type.$isMongooseDocumentArray ? { ...field, kind: 'array', of: object } : { ...field, ...object };
  }
  if (type.instance === 'Array') {
    const element = type.caster || type.embeddedSchemaType;
    field.of = element && element.instance ? describeType(name, element, depth) : { name, kind: 'mixed' };
    field.of.ref = field.of.ref || field.ref;
    field.kind = 'array';
  }
  return field;
}

// describeSchema rebuilds the nested objects that mongoose keeps as paths with dots.
function describeSchema(schema, depth) {
  const root = [];
  for (const [full, type] of Object.entries(schema.paths)) {
    const parts = full.split('.');
    if (parts.includes('$*') || [schema.options.versionKey, schema.options.discriminatorKey].includes(full)) continue;
    let level = root;
    for (const part of parts.slice(0, -1)) {
      let parent = level.find((f) => f.name === part);
      if (!parent) level.push(parent = { name: part, kind: 'object', fields: [] });
      level = parent.fields = parent.fields || [];
    }
    level.push(describeType(parts[parts.length - 1], type, depth));
  }
  return root;
}

function describeModel(name, model) {
  const indexes = model.schema.indexes();
  return {
    name,
    collection: model.collection.name,
    base: model.baseModelName || '',
    abstract: Object.keys(model.discriminators || {}).length > 0 && !model.baseModelName,
    view: Boolean(model.schema.options.viewOn),
    expires: indexes.some(([, o]) => o && o.expireAfterSeconds !== undefined),
    uniques: indexes.filter(([, o]) => o && o.unique).map(([keys]) => Object.keys(keys)),
    fields: describeSchema(model.schema, 0),
  };
}

// ---- the documents

// revive undoes the one value JSON cannot carry.
function revive(v) {
  if (Array.isArray(v)) return v.map(revive);
  if (!v || typeof v !== 'object') return v;
  if (typeof v.$buffer === 'string') return Buffer.from(v.$buffer, 'base64');
  return fromEntries(Object.entries(v).map(([k, x]) => [k, revive(x)]));
}

// portable writes the BSON values with a tag that client.cjs reads.
function portable(v) {
  if (v === null || v === undefined || ['string', 'number', 'boolean'].includes(typeof v)) return v;
  if (typeof v === 'bigint') return { $long: String(v) };
  if (v instanceof Date) return { $date: v.getTime() };
  if (Buffer.isBuffer(v)) return { $binary: v.toString('base64'), type: v._subtype || 0 };
  if (v._bsontype === 'ObjectID' || v._bsontype === 'ObjectId') return { $oid: v.toString() };
  if (v._bsontype === 'Decimal128') return { $decimal: v.toString() };
  if (v._bsontype === 'Long') return { $long: v.toString() };
  if (v._bsontype === 'Binary' || v._bsontype === 'UUID') {
    return { $binary: Buffer.from(v.buffer).toString('base64'), type: v.sub_type };
  }
  if (v._bsontype) return portable(v.valueOf());
  if (Array.isArray(v)) return Array.from(v, portable);
  const entries = v instanceof Map ? [...v.entries()] : Object.entries(v);
  return fromEntries(entries.filter(([, x]) => x !== undefined).map(([k, x]) => [k, portable(x)]));
}

// build returns what the model would save. An optional value its own validators reject is taken out; when they reject
// a required one the document stays and the path is reported, because an empty collection shows nothing at all.
function build(model, data, rejected) {
  const doc = new model(revive(data));
  const failures = () => { const e = doc.validateSync(); return e ? Object.entries(e.errors || {}) : []; };
  for (const [at] of failures()) {
    const type = model.schema.path(at);
    if (type && !type.isRequired && !type.schema) doc.set(at, undefined);
  }
  for (const [at] of failures()) rejected.add(at.replace(/\.\d+(?=\.|$)/g, ''));
  const raw = { transform: false, virtuals: false, getters: false, depopulate: true, flattenMaps: false };
  const plain = doc.toObject(raw);
  const version = model.schema.options.versionKey;
  if (version && plain[version] === undefined) plain[version] = 0;
  return portable(plain);
}

function client(file, request) {
  const run = spawnSync(process.execPath, ['-e', ENV.BUNJI_CLIENT, file], {
    env: ENV, input: JSON.stringify(request), encoding: 'utf8', timeout: LIMITS.client,
    maxBuffer: 1 << 28,
  });
  const line = String(run.stdout).split('\n').filter((l) => l.startsWith('bunji-client:')).pop();
  if (!line) throw new Error('MongoDB client: ' + (run.error ? run.error.message : String(run.stderr).slice(-300)));
  const answer = JSON.parse(line.slice('bunji-client:'.length));
  if (answer.error) throw new Error('MongoDB client: ' + answer.error);
  return answer;
}

async function main() {
  if (!ENV.BUNJI_MONGO_URI) throw new Error('the application has no MongoDB of the sandbox');
  const root = process.cwd();
  if (root === path.parse(root).root) throw new Error('the container has no working directory with the project');
  try { createRequire(path.join(root, 'noop.js'))('dotenv').config(); } catch (e) { /* not used */ }
  const errors = [];
  const { all, file, dbName } = await models(root, errors);
  if (ENV.BUNJI_STEP === 'describe') {
    const described = [...all].map(([name, { model }]) => describeModel(name, model));
    const names = described.map((m) => m.collection);
    const { collections } = names.length ? client(file, { dbName, read: [...new Set(names)] }) : { collections: {} };
    return finish({ models: described, collections, errors });
  }
  const sets = JSON.parse(ENV.BUNJI_DATA).map((set) => {
    const rejected = new Set();
    const { model } = all.get(set.model);
    const docs = set.docs.map((d) => build(model, d, rejected));
    return { collection: model.collection.name, before: set.before, docs, rejected: [...rejected] };
  });
  const { results } = client(file, { dbName, write: sets });
  return finish({ results: results.map((r, i) => ({ ...r, rejected: sets[i].rejected })) });
}

isolate();
setTimeout(() => finish({ error: 'the models did not load in time' }), LIMITS.total);
main().catch((e) => finish({ error: String((e && e.message) || e).split('\n')[0] }));
