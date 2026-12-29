package sandbox

import (
	"maps"
	"slices"

	"github.com/camtordev/bunji/internal/execution/recipe"
)

// Sandbox credentials of the database service. They only exist inside the sandbox network.
const (
	DBName     = "app"
	DBUser     = "sandbox"
	DBPassword = "sandbox"
	// MailService is the name of the mail catcher service.
	MailService = "mail"
	// MailSMTPPort is the SMTP port of the mail catcher.
	MailSMTPPort = 1025
	// MailUIPort is the port of its REST API.
	MailUIPort = 8025
	// DBService is the name of the database service.
	DBService = "db"
)

// Official images pinned by digest (multi-architecture index digests).
const (
	imageMySQL = "mysql:8.4@sha256:a0225d1ea6631c8bc2385dc4c2faba17bbf1834ecf369e1659a9a382bd8d5dd7"
	// imageOldMySQL is for the applications that set a mode that MySQL 8 does not have, as Laravel before 5.6.
	imageOldMySQL = "mysql:5.7@sha256:4bc6bc963e6d8443453676cae56536f4b8156d78bae03c0145cbe47c2aad73bb"
	// imageOldPostgres is for the clients before its version 10, which do not know how the new ones ask for a password,
	// and for the first versions of Rails, which read columns that the version 12 took out.
	imageOldPostgres = "postgres:11-alpine@sha256:ea50b9fd617b66c9135816a4536cf6e0697d4eea7014a7194479c95f6edd5ef9"
	imagePostgres    = "postgres:17-alpine@sha256:266d3c257594e195b309ae9d1805e54c788f1d7b375f56bf6c367aac6c917e7b"
	imageCaddy       = "caddy:2.10-alpine@sha256:4c6e91c6ed0e2fa03efd5b44747b625fec79bc9cd06ac5235a779726618e530d"
	imageMailpit     = "axllent/mailpit:v1.27@sha256:e22dce5b36f93c77082e204a3942fb6b283b7896e057458400a4c88344c3df68"
	// imageRedis is 7.2, the last version with an open source license, since the package takes it to the customer.
	imageRedis = "redis:7.2-alpine@sha256:2f66de68111e64c3927859f158f8e666066dae2b97d9f82770a6f37a5aa1c335"
	// imageMongo is 5.0, the widest compatibility: Mongoose 5 (driver 3.x) uses an opcode MongoDB 6 removed, so with
	// 7.0 Mybrary connected but every query failed, and the 7.x driver of hackathon-starter needs 4.2 or later.
	imageMongo = "mongo:5.0@sha256:41108d183e972dcbf98d09ed83f6cfc89a471a3f15d06f9d64a95e45d9db8dd2"
)

// GatewayImage is the reverse proxy of the gateway (HU-EJE-08) and GatewayPort the port it listens on.
const (
	GatewayImage = imageCaddy
	GatewayPort  = 80
)

// Database engines the sandbox can start.
const (
	EngineMySQL    = "mysql"
	EnginePostgres = "postgresql"
	EngineSQLite   = "sqlite"
	EngineMongo    = "mongodb"
)

// mysqlMode is the default mode of the server without ONLY_FULL_GROUP_BY, which MariaDB and the versions before 5.7 do
// not have: the queries of many projects fail with it.
const mysqlMode = "--sql-mode=STRICT_TRANS_TABLES,NO_ZERO_IN_DATE,NO_ZERO_DATE,ERROR_FOR_DIVISION_BY_ZERO," +
	"NO_ENGINE_SUBSTITUTION"

// mysqlNames makes the names of the tables the same in capitals or not, as in the servers for Windows and macOS: a
// project written there uses both, and a server for Linux finds only the one that was created.
const mysqlNames = "--lower-case-table-names=1"

// mysqlOldKeys accepts a foreign key to columns that are not a whole unique key, as every version before 8.4: without
// it the table is not created, and the ones that need it either (air-ticket-system). "loose" is for the older server,
// which does not know the option and always accepts them.
const mysqlOldKeys = "--loose-restrict-fk-on-non-standard-key=OFF"

// DatabaseService returns the database service of engine (mysql, mariadb, postgresql or pgsql).
// SQLite needs no service.
func DatabaseService(engine string) (recipe.Service, bool) {
	switch engine {
	case "mysql", "mariadb":
		return recipe.Service{Name: DBService, Kind: recipe.KindDatabase, Engine: EngineMySQL, Image: imageMySQL,
			Port: 3306, Env: map[string]string{
				"MYSQL_DATABASE": DBName, "MYSQL_USER": DBUser, "MYSQL_PASSWORD": DBPassword,
				"MYSQL_ROOT_PASSWORD": DBPassword,
			},
			Command:     []string{mysqlMode, mysqlNames, mysqlOldKeys},
			Healthcheck: []string{"CMD", "mysqladmin", "ping", "-h", "127.0.0.1", "-u" + DBUser, "-p" + DBPassword},
		}, true
	case "postgresql", "pgsql", "postgres":
		return recipe.Service{Name: DBService, Kind: recipe.KindDatabase, Engine: EnginePostgres, Image: imagePostgres,
			Port: 5432, Env: map[string]string{"POSTGRES_DB": DBName, "POSTGRES_USER": DBUser,
				"POSTGRES_PASSWORD": DBPassword},
			Healthcheck: []string{"CMD", "pg_isready", "-U", DBUser, "-d", DBName},
		}, true
	default:
		return recipe.Service{}, false
	}
}

// WithOldClients makes a MySQL service accept the clients that only know the password method before MySQL 8, as the
// package mysql of Node, which has no newer version. The other clients know it too.
func WithOldClients(db recipe.Service) recipe.Service {
	if db.Engine == EngineMySQL {
		db.Command = append(slices.Clone(db.Command), "--mysql-native-password=ON",
			"--authentication-policy=*:mysql_native_password")
	}
	return db
}

// OlderDatabase returns the database service with the version before the changes that stop the clients of years ago,
// and whether it was not that one yet. The old MySQL does not know the options about the methods of the passwords.
func OlderDatabase(db recipe.Service) (recipe.Service, bool) {
	switch db.Image {
	case imageMySQL:
		db.Image, db.Command = imageOldMySQL, []string{mysqlMode, mysqlNames, mysqlOldKeys}
	case imagePostgres:
		db.Image = imageOldPostgres
	default:
		return db, false
	}
	return db, true
}

// MongoService is the MongoDB of an application that uses it (Mongoose, the MongoDB drivers): without it four of
// the twenty projects of the 2026-12-23 run could not start. It is an auxiliary service, not a database of the data
// stage: the synthetic data, the introspection and the clone of the replica sessions are SQL only, so it starts
// empty and the application fills it.
// name is "db" when the application has no SQL database, and MongoName beside one.
func MongoService(name string) recipe.Service {
	return recipe.Service{Name: name, Kind: recipe.KindOther, Engine: EngineMongo, Image: imageMongo, Port: 27017,
		Healthcheck: []string{"CMD", "mongosh", "--quiet", "--eval", "db.adminCommand('ping')"}}
}

// MongoName is the name of the MongoDB service when the application also has a SQL database in DBService.
const MongoName = "mongo"

// MongoURI is the connection string to the MongoDB service named name.
func MongoURI(name string) string { return "mongodb://" + name + ":27017/" + DBName }

// MySQLCharset makes the client of MySQL read and write UTF-8. In a container without a language it takes the one of
// the server for Latin-1, and "montaña" is stored as "montaÃ±a".
const MySQLCharset = "--default-character-set=utf8mb4"

// MailCatcher returns the mail catcher service (Mailpit).
func MailCatcher() recipe.Service {
	return recipe.Service{Name: MailService, Kind: recipe.KindMail, Engine: "mailpit", Image: imageMailpit,
		Port: MailSMTPPort}
}

// serviceOf returns the first service of kind in rc.
func serviceOf(rc recipe.Recipe, kind recipe.ServiceKind) (recipe.Service, bool) {
	i := slices.IndexFunc(rc.Services, func(s recipe.Service) bool { return s.Kind == kind })
	if i < 0 {
		return recipe.Service{}, false
	}
	s := rc.Services[i]
	s.Env = maps.Clone(s.Env)
	return s, true
}
