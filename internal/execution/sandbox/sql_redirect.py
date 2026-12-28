"""Loaded by Bunji in the sandbox, never in the project, as the sitecustomize module of Python.

It sends the connections of the SQL drivers to the database of the sandbox, and the ones to a local Redis to its Redis. Each driver is changed when the application
imports it, where all its ways to connect meet; the options that are not the address stay. A failure here leaves the
driver as it was: the application must never stop because of this file.
"""
import os
import sys


URL = os.environ.get("BUNJI_SQL_URL", "")
REDIS = os.environ.get("BUNJI_REDIS_HOST", "")

# The address of the sandbox by field, read when the application loads the first driver: this file runs in every start
# of Python.
TARGET = {}


def _read_target():
    from urllib.parse import urlsplit
    u = urlsplit(URL)
    TARGET.update(host=u.hostname, port=u.port, user=u.username, password=u.password, database=u.path.lstrip("/"))


# What belongs to the server that the project names, and not to the one of the sandbox.
_FOREIGN = ("unix_socket", "read_default_file", "read_default_group", "hostaddr", "service", "passfile",
            "channel_binding", "gssencmode", "requiressl", "direct_tls", "krbsrvname")
_ALIASES = {"host": ("host",), "port": ("port",), "user": ("user", "username"),
            "password": ("password", "passwd"), "database": ("database", "db", "dbname")}


def _foreign(key):
    return key in _FOREIGN or (key.startswith("ssl") and key != "ssl_disabled")


def _redirected(options, default=()):
    """Return options with the address of the sandbox under the names that the caller used, or those of default."""
    out = {k: v for k, v in options.items() if not _foreign(k)}
    names = dict({k: k for k in _ALIASES}, **dict(default))
    for field, aliases in _ALIASES.items():
        name = next((a for a in aliases if a in out), names[field])
        for alias in aliases:
            out.pop(alias, None)
        out[name] = TARGET[field]
    if "endpoint=" in str(out.get("options") or ""):  # the servers of a cloud, which others refuse
        out.pop("options")
    return out


def _wrap_init(cls, positional=None, default=()):
    """Change the constructor of a connection, whose positional arguments get their names."""
    original = cls.__init__
    names = positional
    if names is None:
        import inspect
        params = list(inspect.signature(original).parameters.values())[1:]
        names = [p.name for p in params if p.kind is p.POSITIONAL_OR_KEYWORD]

    def __init__(self, *args, **kwargs):
        try:
            if len(args) <= len(names):
                kwargs = _redirected(dict(zip(names, args), **kwargs), default)
                args = ()
        except Exception:
            pass
        return original(self, *args, **kwargs)

    __init__.__doc__ = original.__doc__
    __init__.__wrapped__ = original
    cls.__init__ = __init__


def _mysqlclient(module):
    _wrap_init(module.Connection, ("host", "user", "passwd", "db", "port", "unix_socket", "conv", "connect_timeout",
                                   "compress", "named_pipe", "init_command", "read_default_file",
                                   "read_default_group"), {"password": "passwd", "database": "db"})


def _pymysql(module):
    _wrap_init(module.Connection)


def _aiomysql(module):
    _wrap_init(module.Connection, default={"database": "db"})


def _mysql_connector(module):
    cls = module.MySQLConnectionAbstract
    original = cls.config

    def config(self, **kwargs):
        try:
            kwargs = _redirected(kwargs)
        except Exception:
            pass
        return original(self, **kwargs)

    cls.config = config


def _psycopg2(module):
    original = module._connect

    def _connect(dsn, *args, **kwargs):
        try:
            options = _redirected(module.extensions.parse_dsn(dsn or ""), {"database": "dbname"})
            dsn = module.extensions.make_dsn(**options)
        except Exception:
            dsn = URL  # an option that this version of libpq does not know
        return original(dsn, *args, **kwargs)

    module._connect = _connect


def _psycopg(module):
    cls = module.AsyncConnection if module.__name__.endswith("_async") else module.Connection
    cls.connect = classmethod(_psycopg_connect(cls.__dict__["connect"].__func__))


def _psycopg_connect(original):
    def connect(cls, conninfo="", **kwargs):
        try:
            from psycopg.conninfo import conninfo_to_dict
            conninfo, kwargs = "", _redirected(dict(conninfo_to_dict(conninfo), **kwargs), {"database": "dbname"})
        except Exception:
            pass
        return original(cls, conninfo, **kwargs)

    return connect


def _asyncpg(module):
    original = module._connect

    def _connect(*args, **kwargs):
        try:
            kwargs = dict(kwargs, dsn=_postgres_url(kwargs.get("dsn")))
            for name in ("host", "port", "user", "password", "database", "passfile", "ssl", "service"):
                if name in kwargs:
                    kwargs[name] = None
            if "direct_tls" in kwargs:
                kwargs["direct_tls"] = False
        except Exception:
            pass
        return original(*args, **kwargs)

    module._connect = _connect


def _postgres_url(dsn):
    """Return the address of the sandbox with the settings of dsn."""
    from urllib.parse import parse_qsl, urlencode, urlsplit
    given = dict(parse_qsl(urlsplit(dsn or "").query))
    names = [a for aliases in _ALIASES.values() for a in aliases]
    kept = {k: v for k, v in given.items() if not _foreign(k) and k not in names and "endpoint=" not in v}
    return URL + ("?" + urlencode(kept) if kept else "")


DRIVERS = {
    "mysql": {"MySQLdb.connections": _mysqlclient, "pymysql.connections": _pymysql,
              "aiomysql.connection": _aiomysql, "mysql.connector.abstracts": _mysql_connector},
    "postgresql": {"psycopg2": _psycopg2, "psycopg.connection": _psycopg, "psycopg.connection_async": _psycopg,
                   "asyncpg.connect_utils": _asyncpg},
}


def _redis_host(host, port):
    """Return the host of the sandbox for the local address of Redis, whatever client opens it."""
    if isinstance(host, bytes):
        host = host.decode("ascii", "replace")
    local = host in (None, "", "localhost", "127.0.0.1", "::1", "0.0.0.0")
    return REDIS if local and str(port) == "6379" else host


def _socket(module):
    original = module.getaddrinfo

    def getaddrinfo(host, port, *args, **kwargs):
        return original(_redis_host(host, port), port, *args, **kwargs)

    module.getaddrinfo = getaddrinfo


def _asyncio(module):
    """asyncio does not ask for the address of a host that is already a number."""
    original = module.BaseEventLoop.create_connection

    def create_connection(self, protocol_factory, host=None, port=None, **kwargs):
        if port is not None:
            host = _redis_host(host, port)
        return original(self, protocol_factory, host, port, **kwargs)

    module.BaseEventLoop.create_connection = create_connection


LOCAL_REDIS = {"socket": _socket, "asyncio.base_events": _asyncio}


class _Finder:
    """Finds the drivers with the other finders and changes them once loaded; it does nothing for any other module."""

    def __init__(self, drivers):
        self.drivers = drivers

    def find_spec(self, name, path=None, target=None):
        change = self.drivers.get(name)
        if change is None:
            return None
        spec = None
        for finder in list(sys.meta_path):
            if finder is not self and hasattr(finder, "find_spec"):
                spec = finder.find_spec(name, path, target)
                if spec is not None:
                    break
        if spec is None or not hasattr(spec.loader, "exec_module"):
            return spec
        load = spec.loader.exec_module

        def exec_module(module):
            load(module)
            try:
                _read_target()
                change(module)
            except Exception:
                pass

        try:
            spec.loader.exec_module = exec_module
        except Exception:
            pass
        return spec


def _next_sitecustomize():
    """Run the sitecustomize that this one hides, of the project or of the system."""
    here = os.path.dirname(os.path.abspath(__file__))
    others = [p for p in sys.path if os.path.abspath(p or ".") != here]
    found = (f.find_spec("sitecustomize", others) for f in sys.meta_path if hasattr(f, "find_spec"))
    spec = next((s for s in found if s is not None), None)
    if spec is None or spec.loader is None:
        return
    from importlib.util import module_from_spec
    module = module_from_spec(spec)
    sys.modules["sitecustomize"] = module
    spec.loader.exec_module(module)


def _listen_for_all():
    """Have the servers that listen only for their own container listen for the others too, on the same port."""
    import socket
    bind = socket.socket.bind

    def for_all(self, address):
        if isinstance(address, tuple) and len(address) == 2 and address[1] and address[0] in ("127.0.0.1", "localhost"):
            address = ("0.0.0.0", address[1])
        return bind(self, address)

    socket.socket.bind = for_all


_changes = dict(DRIVERS.get(URL.split(":")[0], {}), **(LOCAL_REDIS if REDIS else {}))
if _changes:
    if "socket" in _changes and "socket" in sys.modules:
        _socket(sys.modules["socket"])
    sys.meta_path.insert(0, _Finder(_changes))
if os.environ.get("BUNJI_LISTEN_ALL"):
    _listen_for_all()
_next_sitecustomize()
