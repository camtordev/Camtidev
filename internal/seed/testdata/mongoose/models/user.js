const mongoose = require('mongoose');

const userSchema = new mongoose.Schema({
  name: { type: String, required: true, minlength: 3, maxlength: 40 },
  email: { type: String, required: true, unique: true, match: /^[^@\s]+@[^@\s]+\.[a-z]+$/i },
  phone: { type: String, required: true, match: /^\d{3}-\d{4}$/ },
  role: { type: String, enum: ['user', 'admin'], default: 'user' },
  level: { type: Number, enum: [1, 2, 3], required: true },
  age: { type: Number, min: 18, max: 21 },
  resetPasswordToken: String,
  friends: [{ type: mongoose.Schema.Types.ObjectId, ref: 'User' }],
  profile: { bio: String, avatar: Buffer },
}, { timestamps: true });

module.exports = mongoose.model('User', userSchema);
