package filepages_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/analysis/filepages"
)

// CA-ANA-03.1: the pages of Next.js are its files, in any of its two ways of placing them, and what is no page or has
// no address of its own is left out (PhoneCareHub).
func TestANA03_1_PagesOfNext(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"src/app/page.tsx", "src/app/(auth)/login/page.tsx", "src/app/layout.tsx",
		"src/app/blog/[id]/page.jsx", "src/app/docs/[[...slug]]/page.tsx", "src/app/api/faqs/route.ts",
		"src/app/@modal/(.)photo/page.tsx", "src/components/page.tsx", "pages/index.js", "pages/about.js",
		"pages/shop/index.tsx", "pages/shop/[slug].tsx", "pages/_app.tsx", "pages/api/x.ts", "pages/404.js"} {
		p := filepath.Join(dir, "web", filepath.FromSlash(name))
		require.NoError(t, os.MkdirAll(filepath.Dir(p), 0o750))
		require.NoError(t, os.WriteFile(p, []byte("export default 1\n"), 0o600))
	}

	claims, err := filepages.Next(context.Background(), dir, "web")

	require.NoError(t, err)
	var got []string
	for _, c := range claims {
		assert.Equal(t, "route", c.Predicate)
		require.Len(t, c.Evidence, 1)
		got = append(got, c.Subject)
	}
	assert.ElementsMatch(t, []string{"route:GET /", "route:GET /login", "route:GET /blog/{id}",
		"route:GET /docs/{slug}", "route:GET /", "route:GET /about", "route:GET /shop", "route:GET /shop/{slug}"}, got)
}

// CA-ANA-04.2: the middleware of NextAuth keeps the pages of its patterns for who signed in (PhoneCareHub); one that
// decides by itself says nothing.
func TestANA04_2_PagesOnlyForWhoSignedIn(t *testing.T) {
	const patterns = "\nexport const config = { matcher: [\"/orders/:path*\", \"/me\"] };\n"
	for guard, want := range map[string][]string{
		`export { default } from "next-auth/middleware";` + patterns:     {"/me", "/orders", "/orders/{id}"},
		`export function middleware(req) { return log(req) }` + patterns: nil,
	} {
		dir := t.TempDir()
		for name, src := range map[string]string{"src/middleware.ts": guard, "src/app/orders/page.tsx": "",
			"src/app/orders/[id]/page.tsx": "", "src/app/me/page.tsx": "", "src/app/me/help/page.tsx": ""} {
			p := filepath.Join(dir, filepath.FromSlash(name))
			require.NoError(t, os.MkdirAll(filepath.Dir(p), 0o750))
			require.NoError(t, os.WriteFile(p, []byte(src), 0o600))
		}
		claims, err := filepages.Next(context.Background(), dir, ".")
		require.NoError(t, err)
		var got []string
		for _, c := range claims {
			if c.Predicate == "route.middleware" {
				got = append(got, c.Subject[len("route:GET "):])
			}
		}
		assert.ElementsMatch(t, want, got)
	}
}
