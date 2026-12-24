package explore

import (
	"cmp"
	"fmt"
	"regexp"
	"slices"
)

// captchaField names a field that asks for a code that only a person can read, in its name, label or selector.
var captchaField = regexp.MustCompile(`(?i)captcha|verif(y|ication)?[-_ ]?code|\bv[-_]?code\b|` +
	`(check|valid(ate|ation)?|security|sec|image|img|rand(om)?|safe)[-_ ]?code|` +
	`c[oó]digo de (verificaci[oó]n|seguridad|la imagen)|验证码|校验码`)

// captchaText matches the text of a puzzle to drag, which has no field.
var captchaText = regexp.MustCompile(`(?i)滑块|拖动.*(验证|滑)|(slide|drag|swipe).{0,20}\b(verify|unlock|puzzle)|` +
	`desli(za|ce).{0,20}verificar|i'?m not a robot|no soy un robot`)

// captchaService matches the scripts of the services that check that the visitor is a person.
var captchaService = regexp.MustCompile(`(?i)recaptcha|hcaptcha|challenges\.cloudflare\.com|geetest`)

// isCaptcha reports whether e asks for the code of a captcha.
func isCaptcha(e Element) bool {
	return e.isControl() && e.Type != "password" &&
		captchaField.MatchString(e.Field+" "+e.Name+" "+e.Label+" "+e.Selector)
}

// captcha returns what in page asks for a captcha next to the password of form, or "".
func captcha(page Page, form loginForm) string {
	for _, e := range page.Elements {
		if e.Form == form.password.Form && e.Selector != form.user.Selector && isCaptcha(e) {
			return fmt.Sprintf("the field %q", cmp.Or(e.Field, e.Label, e.Name))
		}
	}
	if slices.ContainsFunc(page.Text, captchaText.MatchString) {
		return "a puzzle to solve by hand"
	}
	if slices.ContainsFunc(page.Requests, func(q Request) bool { return captchaService.MatchString(q.URL) }) {
		return "an external service"
	}
	return ""
}
