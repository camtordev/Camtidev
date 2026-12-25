package analysis_test

import (
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/camtordev/bunji/internal/analysis"
	"github.com/camtordev/bunji/internal/model"
)

// page is an explored screen with its fields.
func page(m *model.Model, route string, fields ...string) {
	id := model.ScreenID(route, "GET")
	m.Screens = append(m.Screens, model.Screen{ID: id, Route: route, Method: "GET",
		Visibility: model.VisibilityVisible})
	for _, f := range fields {
		m.Fields = append(m.Fields, model.Field{ID: model.FieldID(id, f), Screen: id, Name: f})
	}
}

func fact(subject, predicate, value string) analysis.Fact {
	return analysis.Fact{Subject: subject, Predicate: predicate, Value: value, Origin: model.OriginIntrospection}
}

// joined returns "<route>#<field> <predicate>=<value>" for each claim on a field of m.
func joined(m model.Model, claims []model.Claim) []string {
	names := map[string]string{}
	for _, s := range m.Screens {
		for _, f := range m.Fields {
			if f.Screen == s.ID {
				names[f.ID] = s.Route + "#" + f.Name
			}
		}
	}
	out := []string{}
	for _, c := range claims {
		out = append(out, names[c.Subject]+" "+c.Predicate+"="+c.Value)
	}
	return out
}

// CA-ANA-03.1: the rules of the form that the code links to a page reach the fields that the exploration saw there, by
// its route, by the action of its controller or by the route where the convention of the framework sends it.
func TestFieldClaims_LinkedForms(t *testing.T) {
	var m model.Model
	page(&m, "/login", "email", "password")
	page(&m, "/users/create", "first_name")
	page(&m, "/users/{id}/edit", "first_name")
	facts := []analysis.Fact{
		fact("route:GET /login", "route.form", "LoginForm"),
		fact("field:LoginForm.email", "field", "email"),
		fact("field:LoginForm.email", "rule:maxLength", "64"),
		fact("field:LoginForm.email", "rule:custom", ""),
		fact("route:POST /users", "route", "UsersController@store"),
		fact("field:UsersController@store.first_name", "rule:maxLength", "50"),
		fact("route:PUT /users/{user}", "route", "UsersController@update"),
		fact("form:UsersController@update", "form", "UpdateUser"),
		fact("field:UpdateUser.first_name", "rule:required", ""),
	}

	claims := analysis.FieldClaims(facts, &m, nil)

	assert.Equal(t, []string{"/login#email rule:maxLength=64", "/users/create#first_name rule:maxLength=50",
		"/users/{id}/edit#first_name rule:required="}, joined(m, claims))
}

// Without a link, a page gets the only form whose fields it has; when two fit, or the page lacks one, it gets none.
func TestFieldClaims_FormsByTheirFields(t *testing.T) {
	facts := []analysis.Fact{
		fact("field:Login.email", "rule:email", ""), fact("field:Login.password", "rule:required", ""),
		fact("field:SignUp.email", "rule:unique", ""), fact("field:SignUp.password", "rule:minLength", "8"),
		fact("field:SignUp.name", "rule:required", ""),
		fact("field:One.title", "rule:required", ""), fact("field:One.body", "rule:required", ""),
		fact("field:Two.title", "rule:required", ""), fact("field:Two.body", "rule:required", ""),
	}
	var m model.Model
	page(&m, "/in", "email", "password", "remember")
	page(&m, "/up", "email", "password", "name")
	page(&m, "/write", "title", "body")
	page(&m, "/news", "email")

	claims := analysis.FieldClaims(facts, &m, nil)

	assert.Equal(t, []string{"/in#email rule:email=", "/in#password rule:required=", "/up#email rule:unique=",
		"/up#password rule:minLength=8", "/up#name rule:required="}, joined(m, claims))
}

// A data model gives its rules to the inputs of its object (user[email]) and to a page whose fields are all its own.
func TestFieldClaims_DataModels(t *testing.T) {
	facts := []analysis.Fact{
		fact("entity:BlogPost.title", "rule:maxLength", "50"), fact("entity:BlogPost.body", "rule:required", ""),
		fact("entity:BlogPost.views", "field", "number"),
	}
	var m model.Model
	page(&m, "/posts/new", "blog_post[title]", "other[title]")
	page(&m, "/write", "title", "body")
	page(&m, "/search", "title", "q")

	claims := analysis.FieldClaims(facts, &m, nil)

	assert.Equal(t, []string{"/posts/new#blog_post[title] rule:maxLength=50", "/write#title rule:maxLength=50",
		"/write#body rule:required="}, joined(m, claims))
}

// A page that only the code declares, such as the one of a reset link, has the fields of the form that it shows; a data
// model says nothing about what a page shows.
func TestFieldClaims_PagesThatNobodyOpened(t *testing.T) {
	facts := []analysis.Fact{
		{Subject: "route:GET /reset/{token}", Predicate: "route", Value: "reset", Origin: model.OriginIntrospection},
		fact("route:GET /reset/{token}", "route.form", "ResetForm"),
		fact("field:ResetForm.password", "field", "password"),
		fact("field:ResetForm.password", "rule:required", ""),
		{Subject: "route:GET /api", Predicate: "route", Value: "api", Origin: model.OriginIntrospection},
		fact("route:GET /api", "route.form", "User"),
		fact("entity:User.name", "rule:required", ""),
	}
	var m model.Model
	_, _ = analysis.ToModel(facts, &m)

	claims := analysis.FieldClaims(facts, &m, nil)

	assert.Len(t, m.Fields, 1)
	assert.Equal(t, []string{"/reset/{id}#password type=password", "/reset/{id}#password rule:required="},
		joined(m, claims))
}

// The static max of Laravel is a length on a text input and a value on a number.
func TestFieldClaims_LimitsByTheTypeOfTheInput(t *testing.T) {
	limit := func(name string) analysis.Fact {
		return analysis.Fact{Subject: "field:StoreUser." + name, Predicate: "rule:max", Value: "50",
			Origin: model.OriginStatic}
	}
	var m model.Model
	page(&m, "/users/create", "name", "age")
	seen := []model.Claim{{Subject: m.Fields[0].ID, Predicate: "type", Value: "text"},
		{Subject: m.Fields[1].ID, Predicate: "type", Value: "number"}}

	claims := analysis.FieldClaims([]analysis.Fact{limit("name"), limit("age")}, &m, seen)

	assert.Equal(t, []string{"/users/create#name rule:maxLength=50", "/users/create#age rule:max=50"},
		joined(m, claims))
}

// A schema lists only the attributes with rules, so a page with other fields is still its form when it asks for
// everything that is required; a link to the data model of another object does not reach the inputs of this one.
func TestFieldClaims_DataModelWithOtherFieldsOnThePage(t *testing.T) {
	facts := []analysis.Fact{
		fact("entity:Article.title", "rule:required", ""), fact("entity:Article.title", "rule:maxLength", "400"),
		fact("entity:Article.body", "rule:required", ""), fact("entity:Article.slug", "rule:unique", ""),
		fact("route:GET /signup", "route.form", "Article"), fact("entity:User.title", "rule:email", ""),
	}
	var m model.Model
	page(&m, "/articles/new", "title", "body", "tags", "image")
	page(&m, "/filter", "title", "tags", "slug")
	page(&m, "/signup", "user[title]")

	claims := analysis.FieldClaims(facts, &m, nil)

	assert.Equal(t, []string{"/articles/new#title rule:required=", "/articles/new#title rule:maxLength=400",
		"/articles/new#body rule:required=", "/signup#user[title] rule:email="}, joined(m, claims))
}

// A page that stopped with an error, or that sent every role away, has the fields of its form; one that was seen
// without them does not.
func TestFieldClaims_PagesThatFailed(t *testing.T) {
	facts := []analysis.Fact{fact("route:GET /pay", "route.form", "Pay"), fact("route:GET /set", "route.form", "Pay"),
		fact("route:GET /seen", "route.form", "Pay"), fact("field:Pay.card", "rule:required", "")}
	var m model.Model
	page(&m, "/pay")
	page(&m, "/set")
	page(&m, "/seen")
	m.States = []model.State{{ID: "a", Screen: m.Screens[0].ID}, {ID: "b", Screen: m.Screens[2].ID}}
	seen := []model.Claim{{Subject: m.Screens[0].ID, Predicate: "tech_status", Value: "error"}}

	claims := analysis.FieldClaims(facts, &m, seen)

	assert.Equal(t, []string{"/pay#card rule:required=", "/set#card rule:required="}, joined(m, claims))
}

// The @Min of Java limits the value of a field also when its input is a text (OnlineShop).
func TestFieldClaims_JavaLimitsAreValues(t *testing.T) {
	limit := analysis.Fact{Subject: "field:Perfume.year", Predicate: "rule:min", Value: "4", Origin: model.OriginStatic,
		Evidence: []model.Evidence{{Kind: model.EvidenceCode, Ref: "src/main/java/Perfume.java:9"}}}
	facts := []analysis.Fact{limit, fact("field:Perfume.title", "rule:required", "")}
	var m model.Model
	page(&m, "/add", "year", "title")
	seen := make([]model.Claim, 0, len(m.Fields))
	for _, f := range m.Fields {
		seen = append(seen, model.Claim{Subject: f.ID, Predicate: "type", Value: "text"})
	}

	assert.Contains(t, joined(m, analysis.FieldClaims(facts, &m, seen)), "/add#year rule:min=4")
}

// CA-ANA-04.1: a field has the rules of the route where its form is sent, whatever the address of the page: the home
// page of urlhub sends its field to another route, and has less fields than the form of the code.
func TestFieldClaims_RouteThatGetsTheForm(t *testing.T) {
	facts := []analysis.Fact{
		{Subject: "route:POST /shorten", Predicate: "route", Value: "LinkController@create"},
		{Subject: "form:LinkController@create", Predicate: "form", Value: "StoreUrlRequest"},
		fact("field:StoreUrlRequest.long_url", "rule:maxLength", "7000"),
		fact("field:StoreUrlRequest.expired_url", "rule:maxLength", "9"),
		fact("field:Other.long_url", "rule:maxLength", "1"),
	}
	var m model.Model
	page(&m, "/", "long_url")
	seen := []model.Claim{{Subject: m.Fields[0].ID, Predicate: "sends_to", Value: "POST /shorten"}}

	assert.Equal(t, []string{"/#long_url rule:maxLength=7000"}, joined(m, analysis.FieldClaims(facts, &m, seen)))
}

// The pages of Devise to sign in and to recover the password have the inputs of a User, but they save none.
func TestFieldClaims_PagesThatSaveNothing(t *testing.T) {
	facts := []analysis.Fact{
		fact("entity:User.email", "rule:unique", ""), fact("entity:User.email", "rule:email", ""),
		fact("entity:User.password", "rule:minLength", "8"),
	}
	var m model.Model
	page(&m, "/users/sign_in", "user[email]", "user[password]")
	page(&m, "/users/password/new", "user[email]")
	page(&m, "/users/password/edit", "user[password]")
	page(&m, "/users/sign_up", "user[email]", "user[password]")

	claims := analysis.FieldClaims(facts, &m, nil)

	assert.Equal(t, []string{"/users/sign_in#user[email] rule:email=", "/users/password/new#user[email] rule:email=",
		"/users/password/edit#user[password] rule:minLength=8", "/users/sign_up#user[email] rule:unique=",
		"/users/sign_up#user[email] rule:email=", "/users/sign_up#user[password] rule:minLength=8"}, joined(m, claims))
}

// CA-ANA-03.1: a page that says which component has a field gets the rules of that component, not the ones of the form
// that its fields resemble; two components with the same field leave none (inventory-management-system).
func TestFieldClaims_ComponentsOfThePage(t *testing.T) {
	var m model.Model
	page(&m, "/products", "name", "sku", "search", "note")
	facts := []analysis.Fact{fact("field:CategoryForm.name", "rule:maxLength", "100"),
		fact("field:CategoryForm.sku", "rule:maxLength", "9"), fact("field:CategoryForm.note", "rule:maxLength", "7"),
		fact("field:ProductForm.name", "rule:maxLength", "150"), fact("field:ProductForm.sku", "rule:maxLength", "50"),
		fact("field:ProductForm.quantity", "rule:min", "0"), fact("field:ProductForm.note", "rule:maxLength", "8")}
	held := func(i int, component string) model.Claim {
		return model.Claim{Subject: m.Fields[i].ID, Predicate: analysis.PredicateComponent, Value: component}
	}
	seen := []model.Claim{held(0, "products.product-form"), held(1, "products.product-form"), held(2, "product-table"),
		held(3, "products.product-form"), held(3, "categories.category_form")}

	got := joined(m, analysis.FieldClaims(facts, &m, seen))

	assert.Equal(t, []string{"/products#name rule:maxLength=150", "/products#sku rule:maxLength=50"}, got)
}

// CA-ANA-03.1: a field that a page has in two forms, to sign in and to sign up, only gets what holds in both; without a
// form of the code for one of them, it gets the ones of the page (incubator).
func TestFieldClaims_FieldOfTwoForms(t *testing.T) {
	facts := []analysis.Fact{fact("route:POST /register", "route.form", "SignUp"),
		fact("field:SignUp.username", "rule:unique", ""), fact("field:SignUp.username", "rule:required", ""),
		fact("route:GET /enter", "route.form", "Enter"), fact("field:Enter.username", "rule:maxLength", "30")}
	claims := func(facts []analysis.Fact) []string {
		var m model.Model
		page(&m, "/enter", "username")
		sent := func(to string) model.Claim {
			return model.Claim{Subject: m.Fields[0].ID, Predicate: analysis.PredicateSends, Value: to}
		}
		return joined(m, analysis.FieldClaims(facts, &m, []model.Claim{sent("POST /enter"), sent("POST /register")}))
	}

	assert.Equal(t, []string{"/enter#username rule:maxLength=30"}, claims(facts))
	both := claims(append(facts, fact("route:POST /enter", "route.form", "SignIn"),
		fact("field:SignIn.username", "rule:required", "")))
	assert.Equal(t, []string{"/enter#username rule:required="}, slices.Compact(both), "one claim for each form")
}

// CA-ANA-03.1: the minimum of a field that the code reads as a number is a value, although its input takes any text.
func TestFieldClaims_NumberInATextInput(t *testing.T) {
	var m model.Model
	page(&m, "/products", "price", "code")
	static := func(subject, predicate, value string) analysis.Fact {
		return analysis.Fact{Subject: subject, Predicate: predicate, Value: value, Origin: model.OriginStatic}
	}
	facts := []analysis.Fact{static("route:POST /products", "route.form", "P"),
		static("field:P.price", "rule:custom", "numeric"), static("field:P.price", "rule:min", "0"),
		static("field:P.code", "rule:min", "3")}
	seen := []model.Claim{{Subject: m.Fields[0].ID, Predicate: "type", Value: "text"},
		{Subject: m.Fields[1].ID, Predicate: "type", Value: "text"}}

	assert.ElementsMatch(t, []string{"/products#price rule:custom=numeric", "/products#price rule:min=0",
		"/products#code rule:minLength=3"}, joined(m, analysis.FieldClaims(facts, &m, seen)))
}
