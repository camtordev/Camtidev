import mongoose from 'mongoose';

export default mongoose.model('City', new mongoose.Schema({
  _id: String,
  name: { type: String, required: true },
  location: { type: { type: String }, coordinates: { type: [Number], index: '2dsphere' } },
}));
