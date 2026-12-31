package live

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

var loginLink = regexp.MustCompile(`(?i)log[-_ ]?in|sign[-_ ]?in|iniciar|ingresar|entrar|acceder|acceso|auth`)

// fill writes the user and the password in the form that has a password, and sends it.
const fill = `((user, password) => { const p = [...document.querySelectorAll("input[type=password]")].find(` +
	`e => e.offsetParent); if (!p) return false;
const all = [...(p.form || document).querySelectorAll("input")], ` +
	`u = all.slice(0, all.indexOf(p))` +
	`.reverse().find(e => ["text","email","tel",""].includes(e.type) && e.offsetParent);
const set = (e, v) => { e.focus(); ` +
	`Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, "value").set.call(e, v); ` +
	`e.dispatchEvent(new Event("input", {bubbles: true})); e.dispatchEvent(new Event("change", {bubbles: true})) };
if (u) set(u, user); set(p, password);
const b = [...(p.form || document).querySelectorAll("button,input[type=submit]")].` +
	`find(e => e.offsetParent && (e.type === "submit" || !p.form));
setTimeout(() => b ? b.click() : p.form && p.form.requestSubmit(), 0); return true })`

// asksToEnter tells a login from a form to register or to change the password, which ask for it twice.
const asksToEnter = `[...document.querySelectorAll("input[type=password]")].filter(e => e.offsetParent).some(
(e, _, all) => all.filter(x => x.form === e.form).length === 1)`

// maxRejected is in how many logins a user is tried: a system can have one for each kind of user, and also block who
// fails many times.
const maxRejected = 3

var (
	errRejected = errors.New("the system did not accept the user or the password")
	errNoLogin  = errors.New("no screen asks for a password; give the path of the login")
)

// enter signs in as a user. Without a given login it looks for it where a person would: the first screen, its links,
// the usual addresses and the ones of the code. One that rejects the user can be the login of others, so it goes on.
func (v *visitor) enter(ctx context.Context, u User) error {
	places, rejected, failed := []string{v.login}, 0, errNoLogin
	if v.login == "" {
		places = []string{"/"}
	}
	for i := 0; i < len(places) && rejected < maxRejected; i++ {
		_, err := v.tab.visit(ctx, v.address(places[i]))
		if err != nil && !errors.Is(err, errNotProven) {
			return err
		}
		if err == nil {
			if err = v.signIn(ctx, u); err == nil {
				return nil
			}
		}
		if errors.Is(err, errRejected) {
			rejected, failed = rejected+1, err
		} else if !errors.Is(err, errNotProven) && !errors.Is(err, errNoLogin) {
			return err
		}
		if i == 0 && v.login == "" {
			places = append(places, v.otherLogins(ctx)...)
		}
	}
	return failed
}

// otherLogins are the places to look for a login after the first screen, the one of the administration the last.
func (v *visitor) otherLogins(ctx context.Context) []string {
	var out, last []string
	add := func(p string) {
		if strings.HasPrefix(p, "/admin") {
			last = append(last, p)
		} else if !slices.Contains(out, p) {
			out = append(out, p)
		}
	}
	if s, err := v.tab.look(ctx); err == nil {
		for _, e := range s.Elements {
			if to, ok := inside(s.Origin, e.Href); ok && e.Href != "" && loginLink.MatchString(to) &&
				!risky.MatchString(to) {
				add(to)
			}
		}
	}
	for _, r := range v.opt.Routes {
		if loginLink.MatchString(r) && !strings.Contains(r, "{") {
			add(r)
		}
	}
	for _, p := range logins {
		add(p)
	}
	return append(out, last...)
}

// signIn sends the user and the password in the login of the screen that is open.
func (v *visitor) signIn(ctx context.Context, u User) error {
	var asks bool
	if err := v.tab.eval(ctx, asksToEnter, &asks); err != nil || !asks {
		return errNoLogin
	}
	// The writes pass only from here until the answer of the login.
	v.tab.open.Store(true)
	err := v.tab.eval(ctx, fmt.Sprintf("%s(%q, %q)", fill, u.User, u.Password), nil)
	v.tab.settle(ctx)
	v.tab.settle(ctx)
	v.tab.open.Store(false)
	if err != nil {
		return err
	}
	if err := v.tab.eval(ctx, asksToEnter, &asks); err != nil {
		return err
	}
	if asks {
		return errRejected
	}
	return nil
}
