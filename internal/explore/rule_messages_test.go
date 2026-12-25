package explore

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/camtordev/bunji/internal/model"
)

// CA-EXP-03.3: the messages of real applications (WTForms, Django, Laravel, Rails) and the rules they name.
func TestEXP03_3_MessagesNameTheirRules(t *testing.T) {
	for text, want := range map[string]string{
		"Field must be between 1 and 60 characters long.":                    "maxLength 60, minLength 1",
		"El campo debe tener entre 3 y 20 caracteres.":                       "maxLength 20, minLength 3",
		"Ensure this value has at most 254 characters (it has 256).":         "maxLength 254",
		"The city field must not be greater than 50 characters.":             "maxLength 50",
		"Name is too long (maximum is 50 characters)":                        "maxLength 50",
		"El nombre no puede superar 80 caracteres.":                          "maxLength 80",
		"This password is too short. It must contain at least 8 characters.": "minLength 8",
		"Password is too short (minimum is 6 characters)":                    "minLength 6",
		"Name already in use.":                                               "unique ",
		"Email has already been taken":                                       "unique ",
		"El correo ya está registrado.":                                      "unique ",
		"A user with that username already exists.":                          "unique ",
		"Invalid URL.":                                   "custom url",
		"Enter a valid email address.":                   "email ",
		"El correo no es válido.":                        "email ",
		"We can't find a user with that e-mail address.": "exists ",
		"No existe una cuenta con ese correo.":           "exists ",
		"No user name was given":                         "",
		"This field is required.":                        "",
		"You already voted between 1 and 2 pm":           "",
	} {
		var got []string
		for _, r := range rulesIn(text) {
			got = append(got, string(r.kind)+" "+r.param)
		}
		assert.Equal(t, want, strings.Join(got, ", "), text)
	}
}

// CA-EXP-03.3: a message about something else does not prove the limit that was put to the test.
func TestEXP03_3_MessageProvesOnlyWhatItSays(t *testing.T) {
	overlong := ruleProbe{kind: model.RuleMaxLength}
	assert.Equal(t, []ruleProbe{{kind: model.RuleCustom, param: "url"}}, provenRules("Invalid URL.", overlong, true))
	limit := []ruleProbe{{kind: model.RuleMaxLength, param: "40"}}
	assert.Equal(t, limit, provenRules("Up to 40, please", overlong, true))
	assert.Empty(t, provenRules("Not allowed", overlong, true))
	required := ruleProbe{kind: model.RuleRequired}
	assert.Equal(t, []ruleProbe{required}, provenRules("This field is required.", required, true))
}

// CA-EXP-03.2: the errors listed above the form, as Rails shows them, belong to the field they start with.
func TestEXP03_2_ListedErrorsBelongToTheirField(t *testing.T) {
	texts := []string{"The form contains 2 errors.", "Email has already been taken",
		"First name can't be blank", "Name Ana"}
	assert.Equal(t, "Email has already been taken", listedMessage(Element{Name: "Email", Field: "user[email]"}, texts))
	assert.Equal(t, "First name can't be blank", listedMessage(Element{Field: "user[first_name]"}, texts))
	assert.Empty(t, listedMessage(Element{Name: "Name", Field: "user[name]"}, texts), "a value is not an error")
}

// HU-EXP-02: the limits that a page declares in the attributes of a control are rules of its field.
func TestEXP02_AttributesAreRules(t *testing.T) {
	assert.Equal(t, []ruleProbe{{kind: model.RuleMaxLength, param: "72"}, {kind: model.RuleMinLength, param: "8"}},
		attributeRules(Element{MinLength: 8, MaxLength: 72}))
	assert.Equal(t, []ruleProbe{{kind: model.RuleMax, param: "9"}, {kind: model.RuleMin, param: "1"},
		{kind: model.RulePattern, param: "[0-9]{6}"}}, attributeRules(Element{Min: "1", Max: "9", Pattern: "[0-9]{6}"}))
	assert.Empty(t, attributeRules(Element{Type: "text"}))
}

// CA-EXP-03.2: the messages of Laravel name their field after an article, in English and in Spanish (F-LAR).
func TestEXP03_2_ListedErrorsOfLaravel(t *testing.T) {
	texts := []string{"El campo correo electrónico es obligatorio.", "El valor del campo código ya está en uso.",
		"The title field is required.", "El campo contraseña debe ser válido."}
	for want, e := range map[string]Element{texts[0]: {Name: "Correo electrónico", Field: "email"},
		texts[1]: {Name: "Código:", Field: "code"}, texts[2]: {Name: "Título", Field: "title"}} {
		assert.Equal(t, want, listedMessage(e, texts))
	}
	assert.Empty(t, listedMessage(Element{Name: "Confirmar contraseña", Field: "password2"}, texts))
}

// CA-EXP-02.2: a form that comes back with its errors in the answer to the POST is a state of its own page, not a page
// at the address where it was sent; after a redirect the page is the one of the new address.
func TestEXP02_2_AnswerToThePost(t *testing.T) {
	doc := func(method string) Request { return Request{Method: method, Type: "Document"} }
	assert.True(t, answersPost(Page{Requests: []Request{doc("POST"), {Method: "GET", Type: "Image"}}}))
	assert.False(t, answersPost(Page{Requests: []Request{doc("POST"), doc("GET")}}))
	assert.False(t, answersPost(Page{Requests: []Request{{Method: "POST", Type: "XHR"}}}))
}

// CA-EXP-03.3: a range in any language gives both limits, and a message with numbers that say nothing sure gives none:
// job-web-demo got a maximum of 2 characters from "2～8个字符".
func TestEXP03_3_RangesInAnyLanguage(t *testing.T) {
	tested := ruleProbe{kind: model.RuleMaxLength}
	for text, want := range map[string][]ruleProbe{
		"须在2～8个字符之间": {{kind: model.RuleMaxLength, param: "8"},
			{kind: model.RuleMinLength, param: "2"}},
		"3-20 Zeichen": {{kind: model.RuleMaxLength, param: "20"},
			{kind: model.RuleMinLength, param: "3"}},
		"最多50个字符":                   {{kind: model.RuleMaxLength, param: "50"}},
		"zwischen 3 und 20 Zeichen": nil,
		"ab 20-3":                   nil,
	} {
		assert.Equal(t, want, provenRules(text, tested, true), text)
	}
}

// CA-EXP-03.1: a closed set of codes and the kinds of file that an input takes are rules; the keys and the names of
// records are not, since they change (SafeZone).
func TestEXP03_RulesOfTheOptions(t *testing.T) {
	assert.Equal(t, []ruleProbe{{kind: model.RuleEnum, param: "low,ROLE_ADMIN"}},
		attributeRules(Element{Values: []string{"low", "ROLE_ADMIN"}}))
	assert.Equal(t, []ruleProbe{{kind: model.RuleCustom, param: "accept:.svg,image/png"}},
		attributeRules(Element{Type: "file", Accept: ".svg, image/png"}))
	for _, records := range [][]string{{"1", "2"}, {"Ana Paz", "Luis"}, {"only"}, {"a,b", "c"},
		{"deadbeefdeadbeefdeadbeef", "feedbeefdeadbeefdeadbeef"}} {
		assert.Empty(t, attributeRules(Element{Values: records}), records)
	}
}

// CA-EXP-03.1: the filter of a list keeps the closed set of a quality of the records, whose values the code knows, and
// not the ones of any other field (SafeZone).
func TestEXP03_OptionsOfAFilter(t *testing.T) {
	filter := Element{Tag: "select", Field: "severity", Sends: "GET http://h/alerts", Values: []string{"low", "high"}}
	assert.Equal(t, []ruleProbe{{kind: model.RuleEnum, param: "low,high"}}, attributeRules(filter))
	filter.Field = "author"
	assert.Empty(t, attributeRules(filter))
}

// CA-EXP-03.2: a message that demands less than a number is about a maximum, and one that complains of it or denies it
// is about a minimum; the same with more than a number (hackathon-starter).
func TestEXP03_2_ComparisonsOfAMessage(t *testing.T) {
	for text, want := range map[string]ruleProbe{
		"Search term must be less than 200 characters.":     {kind: model.RuleMaxLength, param: "200"},
		"Password can't be less than 8 characters":          {kind: model.RuleMinLength, param: "8"},
		"Password is shorter than 8 characters":             {kind: model.RuleMinLength, param: "8"},
		"Name must be more than 3 characters":               {kind: model.RuleMinLength, param: "3"},
		"Name must not be more than 30 characters":          {kind: model.RuleMaxLength, param: "30"},
		"Name must have no more than 30 characters":         {kind: model.RuleMaxLength, param: "30"},
		"The title must be at least 5 characters":           {kind: model.RuleMinLength, param: "5"},
		"El nombre debe tener menos de 40 caracteres":       {kind: model.RuleMaxLength, param: "40"},
		"El nombre no debe tener más de 40 caracteres":      {kind: model.RuleMaxLength, param: "40"},
		"La clave no puede tener menos de 6 caracteres":     {kind: model.RuleMinLength, param: "6"},
		"La clave debe tener como mínimo 6 caracteres":      {kind: model.RuleMinLength, param: "6"},
		"El texto tiene más de 20 caracteres, acórtalo ya.": {kind: model.RuleMaxLength, param: "20"},
	} {
		assert.Equal(t, []ruleProbe{want}, rulesIn(text), text)
	}
}
