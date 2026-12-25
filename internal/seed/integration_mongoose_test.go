//go:build integration

package seed_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/seed"
	"github.com/camtordev/bunji/internal/seed/synth"
)

const (
	imgMongo = "mongo:5.0@sha256:41108d183e972dcbf98d09ed83f6cfc89a471a3f15d06f9d64a95e45d9db8dd2"
	imgNode  = "node:22-slim@sha256:c88745c2d38bc82ba20d2bdfdb18423b1d2b8968dbcfc6dbae140044ed14b31e"
)

// nodeApp is the web component of an application with Express and Mongoose.
type nodeApp struct{ dockerApp }

func (nodeApp) WebFramework() string { return "express" }

func docker(t *testing.T, args ...string) string {
	t.Helper()
	out, err := exec.Command("docker", args...).CombinedOutput()
	require.NoError(t, err, string(out))
	return strings.TrimSpace(string(out))
}

// startMongo starts a MongoDB and returns its container once it answers.
func startMongo(t *testing.T) string {
	t.Helper()
	id := docker(t, "run", "-d", "--rm", "--label", "bunji.run=test-seed-mongo", imgMongo)
	t.Cleanup(func() { _ = exec.Command("docker", "rm", "-f", id).Run() })
	require.Eventually(t, func() bool {
		return exec.Command("docker", "exec", id, "mongosh", "--quiet", "--eval", "db.version()").Run() == nil
	}, time.Minute, 500*time.Millisecond)
	return id
}

func mongo(t *testing.T, id, script string) string {
	t.Helper()
	return docker(t, "exec", id, "mongosh", "--quiet", "app", "--eval", script)
}

// installApp copies the application of testdata and installs one version of Mongoose in it.
func installApp(t *testing.T, version string) string {
	t.Helper()
	npm, err := exec.LookPath("npm")
	if err != nil {
		t.Skip("npm is needed to install mongoose")
	}
	src := t.TempDir()
	require.NoError(t, os.CopyFS(src, os.DirFS(filepath.Join("testdata", "mongoose"))))
	cmd := exec.Command(npm, "install", "--no-audit", "--no-fund", "mongoose@"+version)
	cmd.Dir = src
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, string(out))
	return src
}

func startNodeApp(t *testing.T, src, db string) nodeApp {
	t.Helper()
	return startNodeAppWith(t, src, db, imgNode)
}

func startNodeAppWith(t *testing.T, src, db, image string) nodeApp {
	t.Helper()
	id := docker(t, "run", "-d", "--rm", "--label", "bunji.run=test-seed-mongo", "--network", "container:"+db,
		"-v", src+":/app:ro", "-w", "/app", "-e", "BUNJI_MONGO_URI=mongodb://127.0.0.1:27017/app", image,
		"sleep", "600")
	t.Cleanup(func() { _ = exec.Command("docker", "rm", "-f", id).Run() })
	return nodeApp{dockerApp{id: id}}
}

// violations counts what the schemas of testdata forbid, on the documents as MongoDB has them.
const violations = `
const ids = (c) => new Set(db[c].distinct('_id').map(String)), users = ids('users'), teams = ids('teams');
const bad = [];
db.users.find().forEach((u) => {
  if (!/^[^@\s]+@[^@\s]+\.[a-z]+$/i.test(u.email)) bad.push('email ' + u.email);
  if (!/^\d{3}-\d{4}$/.test(u.phone)) bad.push('phone ' + u.phone);
  if (u.role !== 'user' || ![1, 2, 3].includes(u.level) || u.age < 18 || u.age > 21) bad.push('limits');
  if (u.name.length < 3 || u.name.length > 40 || 'resetPasswordToken' in u) bad.push('name or token');
  if (!(u.createdAt instanceof Date) || !(u._id instanceof ObjectId)) bad.push('types');
  if (u.friends.some((f) => !users.has(String(f)))) bad.push('friends');
});
db.posts.find().forEach((p) => {
  if (!users.has(String(p.author)) || p.comments.some((c) => !users.has(String(c.author)))) bad.push('author');
  if ('website' in p || p.price._bsontype !== 'Decimal128' || !p.labels.length) bad.push('post');
});
db.memberships.find().forEach((m) => { if (!users.has(String(m.user)) || !teams.has(String(m.team))) bad.push('m'); });
db.events.find().forEach((e) => { if (e.kind === 'Concert' ? !e.band : !e.speaker) bad.push('event ' + e.kind); });
db.cities.createIndex({ location: '2dsphere' });
print(JSON.stringify(bad));`

// T-DAT-03.1, T-DAT-03.3 and T-DAT-03.5 on a real MongoDB with each version of Mongoose: every empty collection gets
// its documents, they respect the schemas and point to documents that exist, the same seed gives the same ones, and
// neither the collection that had data nor its document changes, although a model file deletes it when it loads.
func TestDAT03_RealMongoGetsTheDocumentsOfTheModels(t *testing.T) {
	for _, version := range []string{"5", "6", "7", "8", "9"} {
		t.Run("mongoose "+version, func(t *testing.T) {
			src, db := installApp(t, version), startMongo(t)
			app := startNodeApp(t, src, db)
			mongo(t, db, `db.keeps.insertOne({ _id: 1, note: 'mine' })`)
			in := seed.Input{System: app, SrcDir: src, Synthetic: &seed.Synthetic{Seed: 11, Lang: "es", Rows: 12,
				RowsByTable: map[string]int{"posts": 25}}}

			dump := func() string {
				rep, err := seed.New(seed.Deps{}).Prepare(context.Background(), in)
				require.NoError(t, err)
				require.NotNil(t, rep.Synthetic, "%v", rep.Warnings)
				assert.ElementsMatch(t, []synth.TableReport{
					{Name: "users", Rows: 12}, {Name: "posts", Rows: 25}, {Name: "teams", Rows: 12},
					{Name: "memberships", Rows: 12}, {Name: "events", Rows: 24}, {Name: "cities", Rows: 12},
					{Name: "keeps", Skipped: true, Reason: synth.ReasonHasRows},
					{Name: "codes", Skipped: true, Reason: "documents expire"},
				}, rep.Synthetic.Tables, "%v", rep.Synthetic.Warnings)
				require.Len(t, rep.Synthetic.Warnings, 2)
				assert.Contains(t, rep.Synthetic.Warnings[0], "models/broken.js")
				assert.Contains(t, rep.Synthetic.Warnings[1], "validators of Post do not accept the values of code")
				return mongo(t, db, `print(EJSON.stringify(
					['users', 'posts', 'teams', 'memberships', 'events', 'cities']
					.map((c) => db[c].find().sort({ _id: 1 }).toArray())))`)
			}

			first := dump()
			assert.Equal(t, "[]", mongo(t, db, violations))
			assert.Equal(t, "mine 1", mongo(t, db, `print(db.keeps.findOne().note, db.keeps.countDocuments())`))
			assert.Equal(t, "12 25", mongo(t, db,
				`print(db.users.distinct('email').length, db.posts.distinct('slug').length)`))
			mongo(t, db, `['users', 'posts', 'teams', 'memberships', 'events', 'cities']
				.forEach((c) => db[c].deleteMany({}))`)
			assert.Equal(t, first, dump(), "the same seed gives the same documents")
		})
	}
}

// HU-DAT-03: the applications of years ago run with the Node of their time, where the data is made too (Mybrary).
func TestDAT03_DocumentsWithAnOldNode(t *testing.T) {
	for _, image := range []string{
		"node:10-slim@sha256:88932859e3d022d79161b99628c4c2c50e836437455e2d1b1a008d98367b10d6",
		"node:8-slim@sha256:6f47d69e8deac79b425d3f5d49ee0f804dbfb07bfc0f8ee8688c1bff0fb50448"} {
		t.Run(image[:len("node:10")], func(t *testing.T) {
			src, db := t.TempDir(), startMongo(t)
			require.NoError(t, os.WriteFile(filepath.Join(src, "package.json"), []byte("{}"), 0o600))
			require.NoError(t, os.Mkdir(filepath.Join(src, "models"), 0o755))
			require.NoError(t, os.WriteFile(filepath.Join(src, "models", "author.js"), []byte(
				"const mongoose = require('mongoose')\nmodule.exports = mongoose.model('Author', "+
					"new mongoose.Schema({ name: { type: String, required: true } }))\n"), 0o644))
			cmd := exec.Command("npm", "install", "--no-audit", "--no-fund", "mongoose@5.4.18")
			cmd.Dir = src
			out, err := cmd.CombinedOutput()
			require.NoError(t, err, string(out))
			app := startNodeAppWith(t, src, db, image)

			rep, err := seed.New(seed.Deps{}).Prepare(context.Background(), seed.Input{System: app, SrcDir: src,
				Synthetic: &seed.Synthetic{Seed: 11, Lang: "es", Rows: 5}})

			require.NoError(t, err)
			require.NotNil(t, rep.Synthetic, "%v", rep.Warnings)
			assert.Equal(t, []synth.TableReport{{Name: "authors", Rows: 5}}, rep.Synthetic.Tables)
			assert.Equal(t, "5", mongo(t, db, "print(db.authors.countDocuments())"))
		})
	}
}
