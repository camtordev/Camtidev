// defined by a function that takes mongoose, with a unique pair and a cycle with Team
module.exports = (mongoose) => {
  const schema = new mongoose.Schema({
    user: { type: mongoose.Schema.Types.ObjectId, ref: 'User', required: true },
    team: { type: mongoose.Schema.Types.ObjectId, ref: 'Team', required: true },
  });
  schema.index({ user: 1, team: 1 }, { unique: true });
  mongoose.model('Team', new mongoose.Schema({
    name: { type: String, required: true },
    owner: { type: mongoose.Schema.Types.ObjectId, ref: 'Membership', required: true },
  }));
  return mongoose.model('Membership', schema);
};
