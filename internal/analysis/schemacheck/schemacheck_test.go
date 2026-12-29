package schemacheck_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/analysis/schemacheck"
)

// scan returns the facts of the files as "subject predicate value".
func scan(t *testing.T, files map[string]string, pages ...schemacheck.Page) []string {
	t.Helper()
	dir := t.TempDir()
	for name, src := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		require.NoError(t, os.MkdirAll(filepath.Dir(p), 0o750))
		require.NoError(t, os.WriteFile(p, []byte(src), 0o600))
	}
	claims, err := schemacheck.Scan(context.Background(), dir, ".", pages)
	require.NoError(t, err)
	out := make([]string, 0, len(claims))
	for _, c := range claims {
		require.Len(t, c.Evidence, 1)
		out = append(out, strings.TrimSpace(c.Subject+" "+c.Predicate+" "+c.Value))
	}
	return out
}

// CA-ANA-04.1: the rules of a schema of yup, as PhoneCareHub writes them.
func TestANA04_1_SchemaOfYup(t *testing.T) {
	got := scan(t, map[string]string{"registerSchema.ts": `import * as yup from "yup";
const registerSchema = yup.object().shape({
  email: yup.string().required("Email is required").email("Email is invalid"),
  password: yup.string().required("x").min(6, "short").max(40, "long"),
  c_password: yup.string().required("again").oneOf([yup.ref("password")], "no match"),
  age: yup.number().min(18), gender: yup.string().oneOf(["male", "female"]), tags: yup.array().min(1),
});
export default registerSchema;`})

	assert.Equal(t, []string{
		"field:registerSchema.email field email", "field:registerSchema.email rule:required",
		"field:registerSchema.email rule:email",
		"field:registerSchema.password field text", "field:registerSchema.password rule:required",
		"field:registerSchema.password rule:minLength 6", "field:registerSchema.password rule:maxLength 40",
		"field:registerSchema.c_password field text", "field:registerSchema.c_password rule:required",
		"field:registerSchema.c_password rule:custom equalTo:password",
		"field:registerSchema.age field number", "field:registerSchema.age rule:min 18",
		"field:registerSchema.gender field text", "field:registerSchema.gender rule:enum male,female",
		"field:registerSchema.tags field text"}, got)
}

// CA-ANA-04.1: in zod a text may be empty unless it has to hold something, and the whole schema says which field
// repeats another one.
func TestANA04_1_SchemaOfZod(t *testing.T) {
	got := scan(t, map[string]string{"form.tsx": `import { z } from "zod";
const schema = z.object({ name: z.string(), nick: z.string().min(2).optional(), mail: z.string().email(),
  code: z.string().regex(/^[A-Z]{3}$/), size: z.enum(["s", "m"]), n: z.coerce.number().max(5),
  pass: z.string().min(8), again: z.string() }).refine((d) => d.pass === d.again, { path: ["again"] });`})

	assert.Equal(t, []string{"field:schema.name field text",
		"field:schema.nick field text", "field:schema.nick rule:minLength 2",
		"field:schema.mail field email", "field:schema.mail rule:required", "field:schema.mail rule:email",
		"field:schema.code field text", "field:schema.code rule:required", "field:schema.code rule:pattern ^[A-Z]{3}$",
		"field:schema.size field text", "field:schema.size rule:required", "field:schema.size rule:enum s,m",
		"field:schema.n field number", "field:schema.n rule:max 5",
		"field:schema.pass field text", "field:schema.pass rule:required", "field:schema.pass rule:minLength 8",
		"field:schema.again field text", "field:schema.again rule:custom equalTo:pass"}, got)
}

// CA-ANA-04.1: the parts of the library may come by their names, and another function called alike is not one of them.
func TestANA04_1_SchemaWithTheNamesOfTheLibrary(t *testing.T) {
	got := scan(t, map[string]string{"s.js": `import { object, string } from "yup";
export const s = object({ city: string().max(9), x: number().max(2) });`,
		"other.js": `const s2 = object({ city: string().max(9) });`})

	assert.Equal(t, []string{"field:s.city field text", "field:s.city rule:maxLength 9"}, got)
}

// CA-ANA-04.1: a page has the schemas that its files import, also through an alias and an index, and no other one of
// the index.
func TestANA04_1_SchemasOfAPage(t *testing.T) {
	got := scan(t, map[string]string{
		"src/app/login/page.tsx":       `import LoginForm from "@/components/LoginForm";`,
		"src/components/LoginForm.tsx": `"use client";` + "\n" + `import { loginSchema } from "../schemas";`,
		"src/schemas/index.ts":         `export { loginSchema } from "./login";` + "\n" + `export * from "./order";`,
		"src/schemas/login.ts":         `import Joi from "joi";` + "\n" + `export const loginSchema = Joi.object({});`,
		"src/schemas/order.ts":         `import Joi from "joi";` + "\n" + `export const orderSchema = Joi.object({});`,
	}, schemacheck.Page{Route: "/login", File: "src/app/login/page.tsx"})

	assert.Equal(t, []string{"route:GET /login route.form loginSchema"}, got)
}

// CA-ANA-04.1: two pages may call their schema the same, and each one keeps its own rules (srmXhealthsync).
func TestANA04_1_SchemasWithTheSameName(t *testing.T) {
	zod := "import { z } from \"zod\";\n"
	got := scan(t, map[string]string{
		"app/contact/page.tsx": zod + "const formSchema = z.object({ subject: z.string().min(5) });",
		"app/discuss/page.tsx": zod + "const formSchema = z.object({ subject: z.string().min(2) });",
	}, schemacheck.Page{Route: "/contact", File: "app/contact/page.tsx"},
		schemacheck.Page{Route: "/discuss", File: "app/discuss/page.tsx"})

	assert.Subset(t, got, []string{
		"field:formSchema@app/contact/page_tsx.subject rule:minLength 5",
		"field:formSchema@app/discuss/page_tsx.subject rule:minLength 2",
		"route:GET /contact route.form formSchema@app/contact/page_tsx",
		"route:GET /discuss route.form formSchema@app/discuss/page_tsx"})
}
