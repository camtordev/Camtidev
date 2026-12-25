package explore

import (
	"encoding/json"
	"net/url"
	"regexp"
	"slices"
)

// closesSession matches the name of a button that ends the session, wherever its form goes.
var closesSession = regexp.MustCompile(`(?i)\b(?:log|sign)[-_ ]?(?:out|off)\b|\bsalir\b|cerrar (?:la )?sesi[oó]n`)

// opens returns the address that a button opens when it does the work of a link: it sends with GET a form that has
// nothing to fill in, as the "Show" and "Edit" of each record in many applications of Express. It is "" for the others,
// and for the ones that delete the record or end the session, by their name or their address.
func opens(elements []Element, e Element) string {
	if !e.isSubmit() || e.Query == "" || e.Form == "" || destructiveName.MatchString(e.Name) ||
		closesSession.MatchString(e.Name) {
		return ""
	}
	if slices.ContainsFunc(elements, func(x Element) bool { return x.Form == e.Form && x.isControl() }) {
		return "" // a search or a filter, which is probed as a form
	}
	var address string
	var sent [][2]string
	if json.Unmarshal([]byte(e.Query), &[]any{&address, &sent}) != nil {
		return ""
	}
	u, err := url.Parse(address)
	if err != nil {
		return ""
	}
	query := url.Values{}
	for _, field := range sent {
		if field[1] != "" {
			query.Add(field[0], field[1])
		}
	}
	u.RawQuery = query.Encode() // the browser drops the one of the address of the form
	if destructivePath.MatchString(u.Path) || destructivePath.MatchString(u.RawQuery) {
		return ""
	}
	return u.String()
}
