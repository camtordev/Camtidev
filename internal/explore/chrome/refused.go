package chrome

import (
	"context"
	"encoding/json"
	"net/http"
	"regexp"
	"slices"
	"strings"

	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/chromedp"

	"github.com/camtordev/bunji/internal/explore"
)

// An interface that sends its forms with a script gets the errors of each field as JSON, with the name that the server
// gives it, and shows them in its own way or not at all.

// readRefusals reads what the server answered to the submissions after m that it did not accept.
func (t *tab) readRefusals(ctx context.Context, m mark) {
	for _, id := range t.log.refusedSince(m) {
		lctx, cancel := t.limit(ctx, clickTimeout)
		res, err := chromedp.Call(lctx, network.GetResponseBody, network.GetResponseBodyParams{RequestID: id})
		cancel()
		var value any
		if err != nil || len(res.Body) > maxBody || json.Unmarshal(res.Body, &value) != nil {
			continue
		}
		if found := complaints(nil, value, 0); len(found) > 0 {
			t.log.refused(id, &explore.Body{Sent: found})
		}
	}
}

// refusedSince returns the calls of the scripts after m that sent something wrong, as far as the status says.
func (l *eventLog) refusedSince(m mark) []network.RequestID {
	l.mu.Lock()
	defer l.mu.Unlock()
	var out []network.RequestID
	for _, e := range l.entries[m.entries:] {
		script := e.req.Type == string(network.ResourceTypeXHR) || e.req.Type == string(network.ResourceTypeFetch)
		wrong := slices.Contains([]int{http.StatusBadRequest, http.StatusConflict, http.StatusUnprocessableEntity},
			e.req.Status)
		if script && wrong && e.done && e.req.Method != http.MethodGet {
			out = append(out, e.id)
		}
	}
	return out
}

func (l *eventLog) refused(id network.RequestID, body *explore.Body) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for i := range l.entries {
		if l.entries[i].id == id {
			l.entries[i].req.Refused = body
		}
	}
}

// general are the names under which an answer has messages that are of no field.
var general = regexp.MustCompile(`(?i)^(?:errors?|messages?|details?|non_?field_?errors|_?errors|form_?errors|base|` +
	`stack|trace|exception|status(?:_?code)?|title|type|code|name|path|param|field|property|source|pointer|` +
	`msg|location)$`)

// complaints returns the messages of an answer with the name of their field, in the ways of the usual frameworks:
// {"email": ["..."]}, as Laravel, Rails and Django REST; or a list of {"path": "email", "msg": "..."}, as
// express-validator, zod and JSON:API.
func complaints(out []explore.Sent, value any, depth int) []explore.Sent {
	if depth > maxDepth {
		return out
	}
	switch v := value.(type) {
	case []any:
		for _, item := range v {
			out = complaints(out, item, depth+1)
		}
	case map[string]any:
		if name, text := one(v); name != "" && text != "" {
			return append(out, explore.Sent{Name: name, Value: text})
		}
		names := make([]string, 0, len(v))
		for k := range v {
			names = append(names, k)
		}
		slices.Sort(names)
		for _, k := range names {
			if text := firstText(v[k]); text != "" && !general.MatchString(k) {
				out = append(out, explore.Sent{Name: k, Value: text})
				continue
			}
			out = complaints(out, v[k], depth+1)
		}
	}
	return out
}

// firstText returns the first text of a list of only texts, and "" for anything else.
func firstText(value any) string {
	list, ok := value.([]any)
	if !ok || len(list) == 0 {
		return ""
	}
	for _, item := range list {
		if _, ok := item.(string); !ok {
			return ""
		}
	}
	return list[0].(string)
}

// one reads an error that says its field and its message as two properties.
func one(v map[string]any) (name, text string) {
	for _, k := range []string{"msg", "message", "detail", "title"} {
		if s, ok := v[k].(string); ok && s != "" {
			text = s
			break
		}
	}
	for _, k := range []string{"path", "param", "field", "property", "pointer"} {
		if name = lastOf(v[k]); name != "" {
			return name, text
		}
	}
	if source, ok := v["source"].(map[string]any); ok {
		name = lastOf(source["pointer"])
	}
	return name, text
}

// lastOf returns the last part of a path: "email" of "/data/attributes/email", of ["user", "email"] and of
// "user.email". An address, such as the one of the request that failed, is no name.
func lastOf(value any) string {
	if list, ok := value.([]any); ok && len(list) > 0 {
		value = list[len(list)-1]
	}
	s, _ := value.(string)
	if strings.HasPrefix(s, "/") && !strings.HasPrefix(s, "/data/") {
		return ""
	}
	return s[strings.LastIndexAny(s, "/.")+1:]
}
