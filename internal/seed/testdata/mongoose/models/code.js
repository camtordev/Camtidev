const mongoose = require('mongoose');

module.exports = mongoose.model('Code', new mongoose.Schema({ code: String, sentAt: { type: Date, expires: 60 } }));
