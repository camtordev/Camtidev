package ginguard_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/analysis/ginguard"
	"github.com/camtordev/bunji/internal/model"
)

const gomod = "module example.com/app\n\ngo 1.22\n"

// guards writes a project and returns the guards of each route, by its subject.
func guards(t *testing.T, files map[string]string) map[string][]string {
	t.Helper()
	got := map[string][]string{}
	for _, c := range scan(t, files) {
		assert.Equal(t, ginguard.Predicate, c.Predicate)
		got[c.Subject] = append(got[c.Subject], c.Value)
	}
	return got
}

func scan(t *testing.T, files map[string]string) []model.Claim {
	t.Helper()
	dir := t.TempDir()
	for name, content := range files {
		p := filepath.Join(dir, "api", filepath.FromSlash(name))
		require.NoError(t, os.MkdirAll(filepath.Dir(p), 0o750))
		require.NoError(t, os.WriteFile(p, []byte(content), 0o600))
	}
	claims, err := ginguard.Scan(context.Background(), dir, "api")
	require.NoError(t, err)
	return claims
}

// auth is a package of middleware: required or not by an argument, by role, optional by its code, and others.
const auth = `package auth

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

func Token(required bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.GetHeader("Authorization") == "" {
			if required {
				c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{})
			}
			return
		}
	}
}

func Role(names ...string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if !has(c, names) {
			deny(c)
			return
		}
		c.Next()
	}
}

func deny(c *gin.Context) {
	c.JSON(403, gin.H{})
	c.Abort()
}

func Session(c *gin.Context) {
	user := c.MustGet("user")
	if user == nil {
		c.Redirect(http.StatusFound, "/login")
		c.Abort()
		return
	}
}

func Reader() gin.HandlerFunc {
	return func(c *gin.Context) {
		token := c.GetHeader("Authorization")
		if token == "" {
			c.Next()
			return
		}
		if !valid(token) {
			c.AbortWithStatus(401)
		}
	}
}

func Limit() gin.HandlerFunc {
	return func(c *gin.Context) { c.AbortWithStatus(http.StatusTooManyRequests) }
}
`

// HU-ANA-02, CA-ANA-02.1: the middleware of a group reaches the routes registered after it, in the functions of other
// packages that get the group too, and not the ones registered before (golang-gin-realworld-example-app).
func TestANA02_1_GinUseReachesTheRoutesRegisteredLater(t *testing.T) {
	files := map[string]string{"go.mod": gomod, "auth/auth.go": auth, "users/routes.go": `package users

import "github.com/gin-gonic/gin"

const root = "/"

func Register(r *gin.RouterGroup) { r.POST("", create) }
func Read(r *gin.RouterGroup)     { r.GET("/:name", show) }
func Account(r *gin.RouterGroup) {
	r.GET("", me)
	r.PUT(root, update)
}
`, "main.go": `package main

import (
	"example.com/app/auth"
	"example.com/app/users"
	"github.com/gin-gonic/gin"
)

func main() {
	r := gin.Default()
	v1 := r.Group("/api")
	users.Register(v1.Group("/users"))
	v1.Use(auth.Token(false))
	users.Read(v1.Group("/profiles"))
	before := v1.Group("/ping")
	v1.Use(auth.Token(true))
	users.Account(v1.Group("/user"))
	before.GET("/", pong)
	r.GET("/health", pong)
	if err := r.Run(); err != nil {
		panic(err)
	}
}
`}
	assert.Equal(t, map[string][]string{
		"route:GET /api/user":  {"auth.Token"},
		"route:PUT /api/user/": {"auth.Token"},
	}, guards(t, files))

	claims := scan(t, files)
	require.Len(t, claims[0].Evidence, 2)
	assert.Equal(t, model.OriginStatic, claims[0].Origin)
	assert.Equal(t, "api/users/routes.go:10", claims[0].Evidence[0].Ref)
	assert.Equal(t, `r.GET("", me)`, claims[0].Evidence[0].Excerpt)
	assert.Equal(t, "api/main.go:16", claims[0].Evidence[1].Ref)
}

// HU-ANA-02, CA-ANA-02.1: a middleware is a guard when it stops who has no session or permission; the ones that read
// the user when there is one, or that stop a request for another reason, are not.
func TestANA02_1_GinTellsGuardsFromOtherMiddleware(t *testing.T) {
	got := guards(t, map[string]string{"go.mod": gomod, "auth/auth.go": auth, "main.go": `package main

import (
	"example.com/app/auth"
	"github.com/gin-contrib/sessions"
	"github.com/gin-gonic/gin"
)

func main() {
	r := gin.New()
	r.Use(gin.Logger(), sessions.Sessions("s", nil), auth.Limit(), auth.Reader())
	admin := r.Group("/admin", auth.Session, auth.Role("admin", "editor"))
	admin.GET("/users/:id", show)
	r.GET("/me", auth.Session, show)
	r.GET("/open", show)
	many := []gin.HandlerFunc{auth.Limit(), auth.Token(true)}
	r.Group("/many").Use(many...).POST("/x", show)
	r.Group("/basic", gin.BasicAuth(gin.Accounts{})).GET("/x", show)
	r.Handle("DELETE", "/inline", func(c *gin.Context) { c.AbortWithStatus(401) }, show)
}
`})
	assert.Equal(t, map[string][]string{
		"route:GET /admin/users/:id": {"auth.Session", "auth.Role:admin|editor"},
		"route:GET /me":              {"auth.Session"},
		"route:POST /many/x":         {"auth.Token"},
		"route:GET /basic/x":         {"gin.BasicAuth"},
		"route:DELETE /inline":       {"main.func"},
	}, got)
}

// HU-ANA-02, CA-ANA-02.1: the engine may live in a struct, and its routes in the methods of it, of a controller or of
// an interface, or in a function that a library calls.
func TestANA02_1_GinEngineInsideAServer(t *testing.T) {
	got := guards(t, map[string]string{"go.mod": gomod, "auth/auth.go": auth, "server.go": `package main

import (
	"example.com/app/auth"
	"github.com/gin-gonic/gin"
)

type Server struct {
	router *gin.Engine
	pets   *Pets
	guard  Checker
}

type Checker interface{ Check() gin.HandlerFunc }

type checker struct{}

func (checker) Check() gin.HandlerFunc { return auth.Token(true) }

type Pets struct{}

func (p *Pets) Routes(g *gin.RouterGroup) { g.GET("/pets", nil) }

func NewServer(cfg Config) (*Server, error) {
	if cfg.Bad() {
		return nil, errBad
	}
	s := &Server{pets: &Pets{}}
	s.setup()
	return s, nil
}

func (s *Server) setup() {
	router := gin.Default()
	router.POST("/login", nil)
	private := router.Group("/").Use(s.guard.Check())
	private.GET("/accounts", nil)
	api := router.Group("/v1")
	api.Use(s.auth)
	s.pets.Routes(api)
	s.router = router
}

func (s *Server) auth(c *gin.Context) { c.AbortWithStatus(401) }

var cmd = Command{Run: func() { NewServer(Config{}) }}

func main() { cmd.Execute() }
`})
	assert.Equal(t, map[string][]string{
		"route:GET /accounts": {"auth.Token"},
		"route:GET /v1/pets":  {"main.auth"},
	}, got)
}

// HU-ANA-04, CA-ANA-04.1: what the code does not say is not claimed: a middleware under a condition, a path that is
// computed, a route that another program of the project registers without the middleware.
func TestANA04_1_GinUncertainGuardsAreLeftOut(t *testing.T) {
	assert.Equal(t, map[string][]string{"route:GET /x/inside": {"auth.Token"}},
		guards(t, map[string]string{"go.mod": gomod, "auth/auth.go": auth, "a/main.go": `package main

import (
	"os"

	"example.com/app/auth"
	"github.com/gin-gonic/gin"
)

func main() {
	r := gin.Default()
	if os.Getenv("AUTH") != "" {
		r.Use(auth.Token(true))
		x := r.Group("/x")
		x.Use(auth.Token(true))
		x.GET("/inside", nil)
	}
	r.GET("/maybe", nil)
	r.Group(os.Getenv("BASE"), auth.Token(true)).GET("/computed", nil)
	r.GET("/twice/", auth.Token(true), nil)
}
`, "b/main.go": `package main

import "github.com/gin-gonic/gin"

func main() { gin.Default().GET("/twice", nil) }
`, "broken.go": "package main\nfunc {", "c_test.go": "package main\n"}))
}

// TestScan_Endless follows a program that calls itself only once, and stops when the context is cancelled.
func TestScan_Endless(t *testing.T) {
	files := map[string]string{"go.mod": gomod, "main.go": `package main

import "github.com/gin-gonic/gin"

func loop(c *gin.Context) {
	if c == nil {
		loop(c)
	}
	loop(c)
}

func main() {
	gin.New().GET("/", loop, nil)
	main()
}
`}
	assert.Empty(t, guards(t, files))

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := ginguard.Scan(ctx, t.TempDir(), ".")
	require.ErrorIs(t, err, context.Canceled)
}
