const mongoose = require('mongoose');
const Schema = mongoose.Schema;

const commentSchema = new Schema({ body: { type: String, required: true }, author: { type: Schema.Types.ObjectId, ref: 'User' } });

const postSchema = new Schema({
  title: { type: String, required: true },
  slug: { type: String, unique: true },
  author: { type: Schema.Types.ObjectId, ref: 'User', required: true },
  code: { type: String, required: true, validate: (v) => v === 'only-this-one' },
  website: { type: String, validate: (v) => v === 'only-this-one' },
  price: { type: Schema.Types.Decimal128, required: true },
  comments: [commentSchema],
  labels: { type: [String], required: true },
  extra: Schema.Types.Mixed,
});

module.exports = mongoose.model('Post', postSchema);
