const mongoose = require('mongoose');
const settings = require('../does-not-exist');

module.exports = mongoose.model('Broken', new mongoose.Schema({ name: settings.type }));
