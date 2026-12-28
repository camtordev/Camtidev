// Loaded by Node before the application, when it was seen listening only for its own container: the same server
// listens for the others too, on the same port. Nothing of the project changes.
'use strict';
const net = require('net');
const own = /^(?:localhost|127\.0\.0\.1|::1)$/i;
const listen = net.Server.prototype.listen;
net.Server.prototype.listen = function (...args) {
  if (args[0] && typeof args[0] === 'object' && own.test(args[0].host || '')) {
    args[0] = Object.assign({}, args[0], { host: '0.0.0.0' });
  } else if (typeof args[1] === 'string' && own.test(args[1])) {
    args[1] = '0.0.0.0';
  }
  return listen.apply(this, args);
};
