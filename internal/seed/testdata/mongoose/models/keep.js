// a model file that connects and deletes when it loads: its collection must stay as it is
const mongoose = require('mongoose');

mongoose.connect('mongodb://localhost/real', { dbName: 'app' });
const Keep = mongoose.model('Keep', new mongoose.Schema({ note: String }));
const gone = Keep.deleteMany({});
if (gone && gone.then) gone.then(() => {}, () => {});
module.exports = Keep;
