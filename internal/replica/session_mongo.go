package replica

import (
	"context"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/camtordev/bunji/internal/dbclone"
)

// SessionMongo is the MongoDB service of the deployment. Each session has its own server inside that container, with
// the data of Template.
type SessionMongo struct {
	Service string `json:"service"`
	Port    int    `json:"port"`
	// Template is the archive of mongodump inside the container.
	Template string `json:"template"`
}

// mongoCloner clones the MongoDB of the deployment. It looks for the container every time, so it survives a restart
// of the service with another container.
func (b *DockerBackend) mongoCloner(ctx context.Context) (dbclone.Cloner, error) {
	m := b.Spec.Mongo
	// Compose names a network <project>_<name>, and the project of a deployment has no underscore.
	project, _, _ := strings.Cut(b.Network, "_")
	container, err := FindService(ctx, b.Docker, project, m.Service)
	if err != nil {
		return nil, err
	}
	return dbclone.New(dbclone.Config{Engine: dbclone.EngineMongo, Clock: SystemClock{}, Host: m.Service,
		Template: m.Template, Runner: DockerRunner{Docker: b.Docker, Container: container}})
}

// cloneMongo makes the MongoDB of a session and returns its address, without a database.
func (b *DockerBackend) cloneMongo(ctx context.Context, name string) (string, error) {
	cloner, err := b.mongoCloner(ctx)
	if err != nil {
		return "", err
	}
	target, err := cloner.Clone(ctx, name)
	return target.DSN, err
}

func (b *DockerBackend) dropMongo(ctx context.Context, name string) error {
	cloner, err := b.mongoCloner(ctx)
	if err != nil {
		return err
	}
	return cloner.Drop(ctx, name)
}

// mongoURL splits an address of MongoDB in credentials, hosts, database and options.
var mongoURL = regexp.MustCompile(`^mongodb(?:\+srv)?://([^@/]*@)?([^/?]*)(/[^?]*)?(\?.*)?$`)

// mongoSessionEnv points the connection variables of the application to address, the MongoDB of its session: every
// address of MongoDB, which keeps its database, and the variables of MongoDB with only the port of the service. The
// credentials and options stay only in an address of the deployment itself: those of another server, such as a
// cluster in the cloud, are not valid here.
func mongoSessionEnv(env map[string]string, m SessionMongo, address string) map[string]string {
	hosts := strings.TrimPrefix(address, "mongodb://")
	port := hosts
	if u, err := url.Parse(address); err == nil {
		port = u.Port()
	}
	own := m.Service + ":" + strconv.Itoa(m.Port)
	out := make(map[string]string, len(env))
	for k, v := range env {
		parts := mongoURL.FindStringSubmatch(v)
		mongo := strings.Contains(strings.ToUpper(k), "MONGO")
		switch {
		case parts != nil && (parts[2] == own || parts[2] == m.Service):
			v = "mongodb://" + parts[1] + hosts + parts[3] + parts[4]
		case parts != nil:
			v = address + parts[3]
		case v == own:
			v = hosts
		case mongo && v == strconv.Itoa(m.Port):
			v = port
		}
		out[k] = v
	}
	return out
}
