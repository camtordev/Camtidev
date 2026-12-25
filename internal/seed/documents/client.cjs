// Run by models.cjs in a process of its own, without any code of the application: only the MongoDB driver of its
// mongoose. It reads which collections are empty, and adds documents to the ones that still are; it never deletes or
// changes a document. The only address it knows is the MongoDB of the sandbox.
const mongoose = require(process.argv[1]);

const MAX_IDS = 200;
const reply = (v) => process.stdout.write('\nbunji-client:' + JSON.stringify(v) + '\n', () => process.exit(0));

function bson(v) {
  if (Array.isArray(v)) return v.map(bson);
  if (!v || typeof v !== 'object') return v;
  const { Long, Binary } = mongoose.mongo;
  if (typeof v.$oid === 'string') return new mongoose.Types.ObjectId(v.$oid);
  if (typeof v.$date === 'number') return new Date(v.$date);
  if (typeof v.$decimal === 'string') return mongoose.Types.Decimal128.fromString(v.$decimal);
  if (typeof v.$long === 'string') return Long.fromString(v.$long);
  if (typeof v.$binary === 'string') return new Binary(Buffer.from(v.$binary, 'base64'), v.type);
  return Object.entries(v).reduce((all, [k, x]) => { all[k] = bson(x); return all; }, {});
}

const portableId = (id) => (typeof id === 'number' ? id : String(id));

async function read(db, names) {
  const collections = {};
  for (const name of names) {
    const found = db.collection(name).find({}, { projection: { _id: 1 } }).sort({ _id: 1 });
    const docs = await found.limit(MAX_IDS).toArray();
    collections[name] = docs.map((d) => portableId(d._id));
  }
  return collections;
}

async function write(db, { collection, before, docs }) {
  const target = db.collection(collection);
  if (await target.countDocuments({}) !== before) return { inserted: 0, error: 'the collection changed meanwhile' };
  let error = '';
  try {
    await target.insertMany(docs.map(bson), { ordered: false });
  } catch (e) {
    error = String(e.message).split('\n')[0];
  }
  return { inserted: await target.countDocuments({}) - before, error };
}

async function main(request) {
  const old = Number(String(mongoose.version).split('.')[0]) < 6;
  const legacy = old ? { useNewUrlParser: true, useUnifiedTopology: true } : {};
  const options = { serverSelectionTimeoutMS: 15000, ...legacy };
  const client = new mongoose.mongo.MongoClient(process.env.BUNJI_MONGO_URI, options);
  await client.connect();
  const db = request.dbName ? client.db(request.dbName) : client.db();
  if (request.read) return reply({ collections: await read(db, request.read) });
  const results = [];
  for (const set of request.write) results.push(await write(db, set));
  return reply({ results });
}

let input = '';
process.stdin.setEncoding('utf8');
process.stdin.on('data', (d) => { input += d; });
process.stdin.on('end', () => main(JSON.parse(input)).catch((e) => reply({ error: String(e.message).split('\n')[0] })));
