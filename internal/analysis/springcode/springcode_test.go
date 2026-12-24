package springcode_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/analysis/springcode"
	"github.com/camtordev/bunji/internal/model"
)

// scan writes the files and returns the claims about them and some routes, written "GET /path" or, for a method of
// App.java, "GET /path method".
func scan(t *testing.T, files map[string]string, routes ...string) []model.Claim {
	t.Helper()
	dir := t.TempDir()
	for name, content := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		require.NoError(t, os.MkdirAll(filepath.Dir(p), 0o750))
		require.NoError(t, os.WriteFile(p, []byte(content), 0o600))
	}
	var list []springcode.Route
	for _, r := range routes {
		parts := strings.Fields(r)
		route := springcode.Route{Method: parts[0], URI: parts[1]}
		if len(parts) == 3 {
			before, _, found := strings.Cut(files["App.java"], " "+parts[2]+"(")
			require.True(t, found, parts[2])
			route.File, route.Line = "App.java", strings.Count(before, "\n")+1
		}
		list = append(list, route)
	}
	claims, err := springcode.Scan(context.Background(), dir, ".", list)
	require.NoError(t, err)
	return claims
}

// guards returns the guards of the routes, by "METHOD /path".
func guards(t *testing.T, files map[string]string, routes ...string) map[string][]string {
	t.Helper()
	got := map[string][]string{}
	for _, c := range scan(t, files, routes...) {
		if c.Predicate == "route.middleware" {
			key := strings.TrimPrefix(c.Subject, "route:")
			got[key] = append(got[key], c.Value)
		}
	}
	return got
}

// HU-ANA-04, CA-ANA-04.1: the filter chain of the old style: the first matcher that fits a route decides, permitAll
// opens the login page, and the paths may be constants (OnlineShop).
func TestANA04_1_SpringSecurityOldFilterChain(t *testing.T) {
	files := map[string]string{"Security.java": `
class Security extends WebSecurityConfigurerAdapter {
  private static final String[] OPEN = {"/", "/menu/**", Paths.HELP + "/*"};
  protected void configure(HttpSecurity http) throws Exception {
    http.authorizeRequests()
        .antMatchers(OPEN).permitAll()
        .antMatchers(HttpMethod.POST, "/orders").hasAuthority("ORDER_WRITE")
        .antMatchers("/admin/**").hasAnyRole("ADMIN", "BOSS")
        .antMatchers("/panel").access("hasRole('ROLE_ADMIN') and isFullyAuthenticated()")
        .anyRequest().authenticated()
      .and().formLogin().loginPage("/login").permitAll()
      .and().csrf().ignoringAntMatchers("/hook");
  }
  public void configure(WebSecurity web) { web.ignoring().antMatchers("/css/**"); }
}`, "Paths.java": `class Paths { static final String HELP = "/help"; }`,
		"src/test/java/Fake.java": `class Fake { void configure(HttpSecurity http) {
  http.authorizeRequests().anyRequest().permitAll(); } }`}

	assert.Equal(t, map[string][]string{
		"POST /orders":     {"authority:ORDER_WRITE"},
		"GET /orders":      {"authenticated"},
		"GET /admin/{id}":  {"role:ADMIN|BOSS"},
		"GET /admin":       {"role:ADMIN|BOSS"},
		"GET /panel":       {"role:ADMIN", "authenticated"},
		"GET /help/me/now": {"authenticated"},
	}, guards(t, files, "GET /", "GET /menu/a/b", "GET /help/me", "POST /orders", "GET /orders", "GET /admin/{id}",
		"GET /admin", "GET /panel", "GET /help/me/now", "GET /login", "GET /css/a.css"))
	assert.Equal(t, "Security.java:10", scan(t, files, "GET /orders")[0].Evidence[0].Ref)
}

// HU-ANA-04, CA-ANA-04.1: the filter chains of the new style, one of them for a part of the paths.
func TestANA04_1_SpringSecurityLambdaFilterChains(t *testing.T) {
	assert.Equal(t, map[string][]string{
		"GET /api/me":       {"authority:SCOPE_read"},
		"DELETE /items/{x}": {"role:ADMIN"},
		"GET /items/{x}":    {"authenticated"},
		"GET /reports":      {"authority:REPORTS"},
	}, guards(t, map[string]string{"Security.java": `
class Security {
  @Bean SecurityFilterChain api(HttpSecurity http) throws Exception {
    return http.securityMatcher("/api/**")
      .authorizeHttpRequests(a -> a.requestMatchers("/api/open").permitAll().anyRequest().hasAuthority("SCOPE_read"))
      .oauth2ResourceServer(o -> o.jwt(Customizer.withDefaults())).build();
  }
  @Bean SecurityFilterChain web(HttpSecurity http) throws Exception {
    http.authorizeHttpRequests(auth -> {
      auth.requestMatchers(PathRequest.toStaticResources().atCommonLocations()).permitAll();
      auth.requestMatchers(new AntPathRequestMatcher("/items/**", "DELETE")).hasRole(Role.ADMIN.name());
      auth.requestMatchers(antMatcher("/reports")).hasAuthority(Permission.REPORTS.getName());
      auth.requestMatchers("/signup", "/about").permitAll();
      auth.anyRequest().authenticated();
    }).formLogin(form -> form.loginPage("/login").failureUrl("/login?error").permitAll());
    return http.build();
  }
}`}, "GET /api/open", "GET /api/me", "DELETE /items/{x}", "GET /items/{x}", "GET /reports", "GET /signup",
		"GET /login"))
}

// HU-ANA-04, CA-ANA-04.1: nothing is claimed when the code leaves a doubt: a matcher that is computed, a rule under a
// condition, or chains that depend on the profile.
func TestANA04_1_SpringSecurityDoubtsAreLeftOut(t *testing.T) {
	assert.Equal(t, map[string][]string{"GET /a": {"authenticated"}}, guards(t, map[string]string{"S.java": `
class S {
  void one(HttpSecurity http) {
    http.authorizeRequests().antMatchers("/a").authenticated().antMatchers(props.getOpen()).permitAll()
      .anyRequest().authenticated();
  }
}`}, "GET /a", "GET /b"))
	assert.Empty(t, guards(t, map[string]string{"S.java": `
class S {
  void one(HttpSecurity http) {
    if (open) { http.authorizeRequests().anyRequest().permitAll(); }
    http.authorizeRequests().anyRequest().authenticated();
  }
}`}, "GET /a"))
	assert.Empty(t, guards(t, map[string]string{"S.java": `
class S {
  @Profile("prod") void one(HttpSecurity http) { http.authorizeRequests().anyRequest().authenticated(); }
}`}, "GET /a"))
}

const controller = `
@PreAuthorize("hasAuthority('ADMIN')")
class App {
  String users() { return ""; }
  @PreAuthorize("permitAll()") String open() { return ""; }
  @PreAuthorize("hasRole('A') or hasAnyRole('B', 'C')") String either() { return ""; }
  @PreAuthorize("isAuthenticated() and @rules.can(#id, 'x')") String bean() { return ""; }
  @Secured({"ROLE_BOSS", "ROLE_CHIEF"}) String boss() { return ""; }
  @IsEditor String edit() { return ""; }
}
@PreAuthorize("hasRole('EDITOR')") @interface IsEditor {}
`

var controllerRoutes = []string{"GET /users users", "GET /open open", "GET /either either", "GET /bean bean",
	"GET /boss boss", "GET /edit edit"}

// HU-ANA-04, CA-ANA-04.1: the annotations of a class and of its methods protect the routes only when a configuration
// turns them on.
func TestANA04_1_SpringSecurityAnnotations(t *testing.T) {
	assert.Equal(t, map[string][]string{
		"GET /users":  {"authority:ADMIN"},
		"GET /either": {"hasRole('A') or hasAnyRole('B'|'C')"},
		"GET /bean":   {"authenticated", "@rules.can(#id|'x')"},
		"GET /boss":   {"authority:ADMIN", "role:BOSS|CHIEF"},
		"GET /edit":   {"role:EDITOR"},
	}, guards(t, map[string]string{"App.java": controller,
		"C.java": "@EnableGlobalMethodSecurity(prePostEnabled = true, securedEnabled = true) class C {}"},
		controllerRoutes...))

	byDefault := guards(t, map[string]string{"App.java": controller, "C.java": "@EnableMethodSecurity class C {}"},
		controllerRoutes...)
	assert.Equal(t, []string{"authority:ADMIN"}, byDefault["GET /boss"], "@Secured is off by default")
	assert.Empty(t, guards(t, map[string]string{"App.java": controller}, controllerRoutes...))
}

// TestScan_Cancelled stops when the context is cancelled.
func TestScan_Cancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := springcode.Scan(ctx, t.TempDir(), ".", nil)
	require.ErrorIs(t, err, context.Canceled)
}
