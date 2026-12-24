const mongoose = require('mongoose');

const Event = mongoose.model('Event', new mongoose.Schema({ title: { type: String, required: true } }, { discriminatorKey: 'kind' }));
Event.discriminator('Concert', new mongoose.Schema({ band: { type: String, required: true } }));
Event.discriminator('Talk', new mongoose.Schema({ speaker: { type: String, required: true } }));
