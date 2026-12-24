package springcode_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// rules returns the rules that a class checks by hand, as "<scope>.<field> <kind>:<value>".
func rules(t *testing.T, code string) []string {
	t.Helper()
	const classes = `
class SignUp extends Base { private String password; private String password2; private String name; }
class Base { private String email; private Long id; }
record Reset(String newPassword, String confirmPassword, String oldPassword) {}
`
	var out []string
	for _, c := range scan(t, map[string]string{"Types.java": classes, "Code.java": "class Code {" + code + "}"}) {
		assert.Contains(t, c.Evidence[0].Ref, "Code.java:")
		out = append(out, c.Subject[len("field:"):]+" "+c.Predicate[len("rule:"):]+":"+c.Value)
	}
	return out
}

// HU-ANA-03, HU-ANA-04, CA-ANA-04.1: a password that must match its confirmation, in the ways that a controller or a
// service writes it.
func TestANA04_1_JavaConfirmationCheckedByHand(t *testing.T) {
	const signUp = "SignUp.password2 custom:equalTo:password"
	const reset = "Reset.confirmPassword custom:equalTo:newPassword"
	for name, c := range map[string]struct{ code, want string }{
		"returns": {`R a(SignUp u) { if (u.getPassword() != null && !u.getPassword().equals(u.getPassword2())) {
			return new R("no"); } save(u); }`, signUp},
		"throws": {`void a(SignUp u) {
			if (!Objects.equals(u.getPassword2(), u.getPassword())) throw new E(); }`, signUp},
		"rejects": {`void a(Reset r, B b) {
			if (!r.newPassword().equals(r.confirmPassword())) b.rejectValue("x", "y"); }`, reset},
		"or empty": {`void a(Reset r) {
			if (r == null || !r.newPassword().equals(r.confirmPassword())) throw new E(); }`, reset},
		"else": {`R a(SignUp u) {
			if (u.getPassword().equals(u.getPassword2())) { save(u); } else { return bad(); } }`, signUp},
		"variables": {`void a(SignUp u) {
			String p = u.getPassword().trim(); if (!p.equals(u.getPassword2())) throw new E(); }`, signUp},
		"not twice": {`void a(Reset r) {
			if (r.newPassword().equals(r.oldPassword())) { throw new E(); } else { b(); } }`, ""},
		"does nothing": {`void a(SignUp u) {
			if (!u.getPassword().equals(u.getPassword2())) { count++; } }`, ""},
		"other reason": {`void a(SignUp u) {
			if (strict() && !u.getPassword().equals(u.getPassword2())) throw new E(); }`, ""},
		"unknown class": {`void a(Other u) {
			if (!u.getPassword().equals(u.getPassword2())) throw new E(); }`, ""},
		"not an input": {`void a(SignUp u) { if (!u.getPassword().equals(stored())) throw new E(); }`, ""},
		"no such fields": {`void a(SignUp u) {
			if (!u.getPin().equals(u.getConfirmPin())) throw new E(); }`, ""},
		"parameters": {`@PostMapping("/x") R up(@RequestParam String pass, @RequestParam("pass_confirm") String again) {
			if (!pass.equals(again)) { return R.bad(); } }`, "Code@up.pass_confirm custom:equalTo:pass"},
	} {
		got := rules(t, c.code)
		if c.want == "" {
			assert.Empty(t, got, name)
			continue
		}
		assert.Equal(t, []string{c.want}, got, name)
	}
}

// HU-ANA-03, HU-ANA-04, CA-ANA-04.1: a value that another record already has, only when finding the record makes the
// method refuse the request.
func TestANA04_1_JavaUniqueCheckedByHand(t *testing.T) {
	const email = "SignUp.email unique:"
	for name, c := range map[string]struct{ code, want string }{
		"not null": {`R a(SignUp u) {
			if (repo.findByEmail(u.getEmail()) != null) { return new R("emailError"); }
			repo.save(u); }`, email},
		"exists": {`void a(SignUp u) {
			if (repo.existsByEmailIgnoreCase(u.getEmail())) throw new E(); }`, email},
		"count": {`void a(SignUp u) { if (repo.countByEmail(u.getEmail()) > 0) throw new E(); }`, email},
		"variable": {`void a(SignUp u) {
			Row r = repo.findByEmail(u.getEmail()); if (r != null) { throw new E(); } }`, email},
		"optional": {`void a(SignUp u) {
			Optional<Row> r = repo.findByEmail(u.getEmail()); if (r.isPresent()) throw new E(); }`,
			email},
		"lambda": {`void a(SignUp u) {
			repo.findByEmail(u.getEmail()).ifPresent(r -> { throw new E(); }); }`, email},
		"else": {`R a(SignUp u) {
			if (repo.findByEmail(u.getEmail()) == null) { save(u); } else { throw new E(); } }`, email},
		"another record": {`void a(SignUp u) { Row r = repo.findByEmail(u.getEmail());
			if (r != null && !r.getId().equals(u.getId())) throw new E(); }`, email},
		"changed": {`void a(SignUp u, Row r) { if (!u.getEmail().equals(r.getEmail()) &&
			repo.existsByEmail(u.getEmail())) throw new E(); }`, email},
		"helper": {`void a(SignUp u) { if (taken(u.getEmail())) throw new E(); }
			private boolean taken(String e) { return repo.findByEmail(e) != null; }`, email},
		"not found": {`void a(SignUp u) {
			if (repo.findByEmail(u.getEmail()) == null) { throw new E(); } }`, ""},
		"signs in": {`R a(SignUp u) {
			Row r = repo.findByEmail(u.getEmail()); if (r != null) { return ok(r); } }`, ""},
		"finds or adds": {`R a(SignUp u) {
			if (repo.existsByEmail(u.getEmail())) { return open(); } return add(u); }`, ""},
		"two columns": {`void a(SignUp u) {
			if (repo.existsByEmailAndName(u.getEmail())) throw new E(); }`, ""},
		"other reason": {`void a(SignUp u) {
			if (repo.existsByEmail(u.getEmail()) && locked()) throw new E(); }`, ""},
		"only asks": {`@GetMapping("/free") R a(@RequestParam String email) {
			if (repo.existsByEmail(email)) throw new E(); }`, ""},
		"inner reason": {`R a(SignUp u) {
			if (repo.existsByEmail(u.getEmail())) { if (locked()) { throw new E(); }
			return open(); } }`, ""},
	} {
		got := rules(t, c.code)
		if c.want == "" {
			assert.Empty(t, got, name)
			continue
		}
		assert.Equal(t, []string{c.want}, got, name)
	}
}
