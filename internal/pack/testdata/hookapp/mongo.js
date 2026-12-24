// A small application of notes with MongoDB. Without MONGO_URI it uses the address of the cluster of its author, written
// in the code, and it always names the database of its counter. Like many projects, it connects once and stops if it cannot.
const http = require('http');
const { MongoClient } = require('mongodb');

const client = new MongoClient(process.env.MONGO_URI || 'mongodb+srv://ana:secreta@cluster0.example.net/shop',
  { serverSelectionTimeoutMS: 3000 });

client.connect().then(() => {
  const notes = client.db().collection('notes');
  const visits = client.db('counters').collection('visits');
  http.createServer(async (req, res) => {
    try {
      if (req.method === 'POST') {
        let body = '';
        for await (const chunk of req) body += chunk;
        await notes.insertOne({ text: new URLSearchParams(body).get('text') });
        await visits.insertOne({ at: 'post' });
      }
      const list = await notes.find().toArray();
      res.end(`${list.map((n) => n.text).join('\n')}\nposts: ${await visits.countDocuments()}\n`);
    } catch (err) {
      res.statusCode = 500;
      res.end(String(err));
    }
  }).listen(3000);
}, (err) => { console.error(err); process.exit(1); });
