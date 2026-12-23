package mount_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

const mybraryServer = `const express = require('express')
const app = express()

const indexRouter = require('./routes/index')
const authorRouter = require('./routes/authors')
const { router: bookRouter } = require('./routes/books')

app.use(express.static('public'))
app.use('/', indexRouter)
app.use('/authors', authorRouter)
app.use('/books', bookRouter)
app.use('/api', require('./routes/api'))
// app.use('/old', require('./routes/old'))
app.get('/health', (req, res) => res.send('ok'))
`

// TestExpress_RequireAndImportedVariable mounts the routers of a file required inline or bound to a variable, as
// Mybrary and node-express-realworld-example-app do, nested mounts under the prefix of their parent
// (HU-ANA-04, CA-ANA-04.1).
func TestExpress_RequireAndImportedVariable(t *testing.T) {
	table := scan(t, map[string]string{
		"server.js":         mybraryServer,
		"routes/index.js":   "const router = express.Router()\nrouter.get('/', h)\nmodule.exports = router\n",
		"routes/authors.js": "const router = express.Router()\nrouter.get('/new', h)\nmodule.exports = router\n",
		"routes/books.js":   "const router = express.Router()\nrouter.post('/', h)\nmodule.exports = { router }\n",
		"routes/api/index.js": "router.use('/profiles', require('./profiles'));\n" +
			"router.use('/', require('./users'));\n",
		"routes/api/profiles.js": "router.get('/:username', h);\n",
		"routes/api/users.js":    "router.post('/users/login', h);\n",
		"routes/old.js":          "router.get('/x', h)\n",
	})

	assert.Equal(t, []string{"/authors"}, table.Prefixes("routes/authors.js", 2))
	assert.Equal(t, []string{"/books"}, table.Prefixes("routes/books.js", 2))
	assert.Equal(t, []string{"/api/profiles"}, table.Prefixes("routes/api/profiles.js", 1))
	assert.Equal(t, []string{"/api"}, table.Prefixes("routes/api/users.js", 1))
	assert.Nil(t, table.Prefixes("routes/index.js", 2), "mounted at /")
	assert.Nil(t, table.Prefixes("routes/old.js", 1), "a mount in a comment")
	assert.Nil(t, table.Prefixes("server.js", lineOf(t, mybraryServer, "/health")))
}

const realworldRoutes = `import { Router } from 'express';
import tagsController from '../app/routes/tag/tag.controller';
import { articles as articlesController } from '../app/routes/article/article.controller';
import * as profile from '../app/routes/profile/profile.controller';

const api = Router()
  .use(tagsController)
  .use(articlesController)
  .use('/profiles', profile);

export default Router().use('/api', api);
`

// TestExpress_ChainedRoutersTypeScript follows the TypeScript version of node-express-realworld-example-app:
// controllers are mounted on a chained router that is itself mounted under /api.
func TestExpress_ChainedRoutersTypeScript(t *testing.T) {
	table := scan(t, map[string]string{
		"src/app.ts":                           "import routes from './routes/routes';\napp.use(routes);\n",
		"src/routes/routes.ts":                 realworldRoutes,
		"src/app/routes/tag/tag.controller.ts": "const router = Router();\nrouter.get('/tags', h);\n",
		"src/app/routes/article/article.controller.ts": "export const articles = Router();\n" +
			"articles.get('/articles/feed', h);\n",
		"src/app/routes/profile/profile.controller.ts": "router.get('/:username', h);\n",
	})

	assert.Equal(t, []string{"/api"}, table.Prefixes("src/app/routes/tag/tag.controller.ts", 2))
	assert.Equal(t, []string{"/api"}, table.Prefixes("src/app/routes/article/article.controller.ts", 2))
	assert.Equal(t, []string{"/api/profiles"}, table.Prefixes("src/app/routes/profile/profile.controller.ts", 1))
	assert.Nil(t, table.Prefixes("src/routes/routes.ts", 1))
}

const localRouter = `const express = require('express')
const app = express()
const admin = express.Router()

admin.get('/stats', h)
app.get('/', h)
app.use('/admin', admin)
`

// TestExpress_RouterOfTheSameFile gives the routes of a router declared and mounted in one file its prefix, and
// none to the routes of the application in that file.
func TestExpress_RouterOfTheSameFile(t *testing.T) {
	table := scan(t, map[string]string{"server.js": localRouter})

	assert.Equal(t, []string{"/admin"}, table.Prefixes("server.js", lineOf(t, localRouter, "/stats")))
	assert.Nil(t, table.Prefixes("server.js", lineOf(t, localRouter, "app.get")))
}
