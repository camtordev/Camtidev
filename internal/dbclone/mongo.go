package dbclone

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// mongoSessions is the folder of the container with one folder per clone and one per port in use.
const mongoSessions = "/data/bunji-sessions"

// mongoClone starts a server with its own data folder in the first free port, loads the template in it and prints the
// port. Its arguments are the name of the clone and the template. Creating the folder of the port is what reserves it,
// so two clones at once never take the same. A clone is disposable: it needs no journal, whose files are far larger
// than the data.
const mongoClone = `set -e
base=` + mongoSessions + `; dir="$base/$1"; port=27100
mkdir -p "$base"; mkdir "$dir" "$dir/db"
until mkdir "$base/port-$port" 2>/dev/null; do
  port=$((port + 1)); [ "$port" -lt 28100 ] || { echo "no free port" >&2; exit 1; }
done
echo "$port" > "$dir/port"
chown -R mongodb "$dir"
gosu mongodb mongod --dbpath "$dir/db" --port "$port" --fork --logpath "$dir/log" --bind_ip_all --nounixsocket \
  --nojournal --wiredTigerCacheSizeGB 0.25 --setParameter diagnosticDataCollectionEnabled=false >&2
mongorestore --quiet --port "$port" --archive="$2" >&2
echo "$port"`

// mongoDrop stops the server of the clone, removes its data and frees its port. It finds the server by its data
// folder, not by a saved process ID, which may be of another process after a restart of the container.
const mongoDrop = `base=` + mongoSessions + `; dir="$base/$1"
[ -d "$dir" ] || exit 0
server="mongod --dbpath $dir/db --port"
pkill -KILL -f "$server"
for i in $(seq 50); do pgrep -f "$server" >/dev/null || break; sleep 0.1; done
port=$(cat "$dir/port" 2>/dev/null)
rm -rf "$dir" && { [ -z "$port" ] || rm -rf "$base/port-$port"; }`

// mongo makes each clone as another MongoDB server inside the same container. The name of a database cannot tell the
// clones apart, as in the SQL engines: many applications write it in their code (client.db("shop")), and a server of
// its own keeps every database with its name.
type mongo struct {
	cfg Config
	rec *recorder
}

func newMongo(cfg Config, rec *recorder) (Cloner, error) {
	if cfg.Template == "" {
		return nil, errors.New("dbclone: mongodb needs a template")
	}
	return &mongo{cfg: cfg, rec: rec}, needRunner(cfg)
}

// MakeTemplate checks that the template is there: it is a file of mongodump that nobody writes.
func (m *mongo) MakeTemplate(ctx context.Context) error {
	if _, err := m.cfg.Runner.Run(ctx, "test", "-r", m.cfg.Template); err != nil {
		return fmt.Errorf("dbclone: mongodb template: %w", err)
	}
	return nil
}

func (m *mongo) Clone(ctx context.Context, name string) (Target, error) {
	if err := checkName(name); err != nil {
		return Target{}, err
	}
	start := m.cfg.Clock.Now()
	out, err := m.cfg.Runner.Run(ctx, "sh", "-c", mongoClone, "sh", name, m.cfg.Template)
	if err != nil {
		return Target{}, fmt.Errorf("dbclone: mongodb clone: %w", err)
	}
	// A runner may join what the server says to the output; the port is the last line.
	lines := strings.Split(strings.TrimSpace(out), "\n")
	port, err := strconv.Atoi(lines[len(lines)-1])
	if err != nil {
		return Target{}, fmt.Errorf("dbclone: mongodb clone: port: %w", err)
	}
	d := m.cfg.Clock.Now().Sub(start)
	m.rec.add(name, MethodOwnServer, d)
	return Target{Database: name, Method: MethodOwnServer, Duration: d,
		DSN: fmt.Sprintf("mongodb://%s:%d", m.cfg.Host, port)}, nil
}

func (m *mongo) Drop(ctx context.Context, name string) error {
	if err := checkName(name); err != nil {
		return err
	}
	if _, err := m.cfg.Runner.Run(ctx, "sh", "-c", mongoDrop, "sh", name); err != nil {
		return fmt.Errorf("dbclone: mongodb drop: %w", err)
	}
	return nil
}
