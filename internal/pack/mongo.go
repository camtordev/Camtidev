package pack

import (
	"context"
	"fmt"

	"github.com/camtordev/bunji/internal/execution/sandbox"
)

const (
	// MongoDumpFile is the archive of mongodump with every database of MongoDB.
	MongoDumpFile = "bunji-mongo.archive"
	// MongoLoadFile is the script with which the image of MongoDB loads MongoDumpFile on its first start.
	MongoLoadFile = "bunji-mongo.sh"

	mongoEngine = sandbox.EngineMongo
	mongoPort   = 27017
	// initFolder is where the entrypoint of the database images looks for what to load when it has no data.
	initFolder = "/docker-entrypoint-initdb.d/"
	// mongoLoad runs inside that entrypoint, which stops when it fails.
	mongoLoad = "mongorestore --quiet --host 127.0.0.1 --archive=" + initFolder + MongoDumpFile + "\n"
	// mongoReady replaces the health check of the run: while the entrypoint loads the data, the server only listens on
	// 127.0.0.1, where that check would call it healthy before the other services can reach it.
	mongoReady = `mongosh --quiet --host "$$(hostname)" --eval "db.adminCommand('ping')"`
)

// clonesMongo reports whether each session has its own MongoDB. An application that also has a SQL database shares it:
// the sessions clone one database service, the only one where the Docker guard lets the replica run commands.
func (in RenderInput) clonesMongo() bool {
	return in.Sessions != nil && in.Mongo != "" && in.Database == ""
}

// clonedService is the database service that the sessions clone; empty when there is none.
func (in RenderInput) clonedService() string {
	if in.clonesMongo() {
		return in.Mongo
	}
	return in.Database
}

// guardScope is the project that the Docker guard receives. The guard adds the SQL database of session.json to it to
// know where the replica may run commands; MongoDB is not there, so the scope names its service already. Otherwise the
// guard would let commands run in every container of the deployment.
func guardScope(in RenderInput, project string) string {
	if in.clonesMongo() {
		return project + "-" + in.Mongo
	}
	return project
}

// withMongoData mounts the data template of MongoDB in its service. With a clone per session the service also gets an
// init process, which collects the servers of the closed sessions.
func withMongoData(services map[string]any, in RenderInput) error {
	if in.Mongo == "" {
		return nil
	}
	svc, ok := services[in.Mongo].(map[string]any)
	if !ok {
		return fmt.Errorf("%w: MongoDB service %s", ErrCompose, in.Mongo)
	}
	volumes := asList(svc["volumes"])
	for _, name := range []string{MongoDumpFile, MongoLoadFile} {
		volumes = append(volumes, "./"+DataDir+"/"+name+":"+initFolder+name+":ro")
	}
	svc["volumes"] = volumes
	if check, ok := svc["healthcheck"].(map[string]any); ok {
		check["test"] = []any{"CMD-SHELL", mongoReady}
	}
	if in.clonesMongo() {
		svc["init"] = true
	}
	return nil
}

func writeMongoData(ctx context.Context, src Source, dir string, d Docker) error {
	dump, err := d.Dump(ctx, src.ComposeProject, src.ComposeFile, src.ProjectDir,
		Database{Service: src.Mongo, Engine: mongoEngine})
	if err != nil {
		return err
	}
	if err := writeShared(dir, MongoDumpFile, dump); err != nil {
		return err
	}
	return writeShared(dir, MongoLoadFile, []byte(mongoLoad))
}
