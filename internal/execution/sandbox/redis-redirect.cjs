// Loaded by Bunji in the sandbox, never in the project: a connection to the local address of Redis goes to the Redis of
// the sandbox. It changes how a socket connects and not a client, so it serves any of them (redis, ioredis, bull).
const net = require('net');

const target = process.env.BUNJI_REDIS_HOST;
const LOCAL = [undefined, null, '', 'localhost', '127.0.0.1', '::1', '0.0.0.0'];

// The options of a connection, with the host of the sandbox when they are the ones of a local Redis.
function redirected(options) {
  if (!options || typeof options !== 'object' || options.path || Number(options.port) !== 6379
    || !LOCAL.includes(options.host)) return options;
  return Object.assign({}, options, { host: target });
}

if (target) {
  const connect = net.Socket.prototype.connect;
  net.Socket.prototype.connect = function (...args) {
    try {
      if (Array.isArray(args[0])) { // what net.connect() already read, with a mark of its own
        args[0][0] = redirected(args[0][0]);
      } else if (args[0] && typeof args[0] === 'object') {
        args[0] = redirected(args[0]);
      } else if (Number(args[0]) === 6379 && (typeof args[1] !== 'string' || LOCAL.includes(args[1]))) {
        args = [6379, target, ...args.slice(typeof args[1] === 'string' ? 2 : 1)];
      }
    } catch (e) { /* the application goes on without the change */ }
    return connect.apply(this, args);
  };
}
