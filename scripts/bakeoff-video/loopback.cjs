const { Server } = require("node:net");

const listen = Server.prototype.listen;

// Remotion binds its preview and renderer to every interface by default.
Server.prototype.listen = function listenLocally(options, ...rest) {
  if (typeof options === "object" && options !== null && "port" in options) {
    return listen.call(this, { ...options, host: "127.0.0.1" }, ...rest);
  }
  return listen.call(this, options, ...rest);
};
