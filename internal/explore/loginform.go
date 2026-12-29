package explore

import (
	"slices"
	"strings"
)

// findLoginForm finds the password field, the user field of the same form (an email or text input) and the
// submit button of that form. It looks only at the elements of the page. The elements come in the order of the
// accessibility tree, which is not always the order of the document: microblog lists its "Sign In" button
// before the inputs, so the fields are matched by form, never by position.
func findLoginForm(elements []Element) (loginForm, bool) {
	return passwordForm(elements, false)
}

// passwordForm finds the first form with a password that is of a sign-up or that is not, else the first of any kind.
func passwordForm(elements []Element, signUp bool) (loginForm, bool) {
	pw := slices.IndexFunc(elements, func(e Element) bool {
		return e.isPassword() && signsUp(elements, e.Form) == signUp
	})
	if pw < 0 {
		pw = slices.IndexFunc(elements, Element.isPassword)
	}
	if pw < 0 {
		return loginForm{}, false
	}
	form := loginForm{password: elements[pw]}
	user := userField(elements, pw)
	// The submit after the password wins, as in the document; any other submit of the form is the fallback.
	isSubmit := func(e Element) bool { return e.Form == form.password.Form && e.isSubmit() }
	submit := slices.IndexFunc(elements[pw+1:], isSubmit)
	if submit >= 0 {
		submit += pw + 1
	} else {
		submit = slices.IndexFunc(elements[:pw], isSubmit)
	}
	if user < 0 || submit < 0 {
		return loginForm{}, false
	}
	form.user, form.submit = elements[user], elements[submit]
	form.more, form.kinds = otherPasswords(elements, pw), kindControls(elements, pw)
	for _, e := range elements[:submit] {
		if e.Role == form.submit.Role && e.Name == form.submit.Name {
			form.submitOrdinal++
		}
	}
	return form, true
}

// userField returns the user input of the form of the password at pw: the nearest one before it, as in the
// document, unless another input of the form is named like a user; -1 when the form has none.
func userField(elements []Element, pw int) int {
	inForm := func(i int) bool {
		e := elements[i]
		return i != pw && e.Form == elements[pw].Form && e.Tag == "input" && isUserType(e.Type) && !isCaptcha(e)
	}
	user := -1
	for i := pw - 1; i >= 0 && user < 0; i-- {
		if inForm(i) {
			user = i
		}
	}
	for i := range elements {
		if inForm(i) && (user < 0 || looksLikeUser(elements[i]) && !looksLikeUser(elements[user])) {
			user = i
		}
	}
	return user
}

// looksLikeUser reports whether an input is likely the user name or email of a login form.
func looksLikeUser(e Element) bool {
	if strings.EqualFold(e.Type, "email") {
		return true
	}
	text := strings.ToLower(e.Name + " " + e.Selector)
	for _, w := range []string{"user", "email", "login", "correo", "usuario", "mail"} {
		if strings.Contains(text, w) {
			return true
		}
	}
	return false
}

func isUserType(t string) bool {
	switch strings.ToLower(t) {
	case "", "text", "email", "tel":
		return true
	}
	return false
}

func (e Element) isPassword() bool { return e.Tag == "input" && strings.EqualFold(e.Type, "password") }

// loginTexts is how many texts a login asks for at most, with the password apart: the user and a code or a company.
const loginTexts = 2

// signsUp reports whether the form of a password creates a user: it repeats the password, asks for more than a login,
// or all its buttons say so. With a button that says to log in, a second password is one more field of the login
// (ECommerceShopingWebsite asks twice for it by a mistake of its code).
func signsUp(elements []Element, form string) bool {
	passwords, texts, creates, enters := 0, 0, false, false
	for _, e := range elements {
		switch {
		case e.Form != form:
		case e.isPassword():
			passwords++
		case e.Tag == "input" && isUserType(e.Type) && !isCaptcha(e):
			texts++
		case e.isSubmit():
			joins := signUpWords.MatchString(e.Name) && !loginWords.MatchString(e.Name)
			creates, enters = creates || joins, enters || !joins
		}
	}
	return passwords > 1 && !saysLogin(elements, form) || texts > loginTexts || creates && !enters
}

// onlySignsUp reports whether every form with a password of a page is a sign-up.
func onlySignsUp(elements []Element) bool {
	return !slices.ContainsFunc(elements, func(e Element) bool { return e.isPassword() && !signsUp(elements, e.Form) })
}

// saysLogin reports whether a button of a form says that it logs in and not that it creates a user.
func saysLogin(elements []Element, form string) bool {
	return slices.ContainsFunc(elements, func(e Element) bool {
		return e.Form == form && e.isSubmit() && loginWords.MatchString(e.Name) && !signUpWords.MatchString(e.Name)
	})
}

// otherPasswords returns the passwords of a login besides the one at pw, or none when its form is a sign-up.
func otherPasswords(elements []Element, pw int) []Element {
	form := elements[pw].Form
	if signsUp(elements, form) {
		return nil
	}
	var more []Element
	for i, e := range elements {
		if i != pw && e.isPassword() && e.Form == form {
			more = append(more, e)
		}
	}
	return more
}
