package analysis

import "strings"

// storedBy returns the data model that a route stores, when its address names it as the applications of REST do:
// "POST /chats" and "PUT /chats/{id}" store a Chat. Two that fit give none, since one of them would be wrong.
func (c *catalog) storedBy(route string) []*declaredForm {
	method, uri, ok := strings.Cut(route, " ")
	if !ok || method == "GET" {
		return nil
	}
	names := singulars(resourceOf(uri))
	var found []*declaredForm
	for _, scope := range sortedScopes(c.forms) {
		if f := c.forms[scope]; f.entity && names[plainName(scope)] {
			found = append(found, f)
		}
	}
	if len(found) != 1 {
		return nil
	}
	return found
}

// resourceOf returns the last part of an address that is not of a record: "chats" of /chats/{id}.
func resourceOf(uri string) string {
	parts := strings.Split(strings.Trim(uri, "/"), "/")
	for i := len(parts) - 1; i >= 0; i-- {
		if !strings.HasPrefix(parts[i], "{") {
			return parts[i]
		}
	}
	return ""
}

// singulars returns the names of one thing of a collection, and the name itself.
func singulars(collection string) map[string]bool {
	name := plainName(collection)
	names := map[string]bool{name: true}
	for plural, singular := range map[string]string{"s": "", "es": "", "ies": "y"} {
		if stem, ok := strings.CutSuffix(name, plural); ok && stem != "" {
			names[stem+singular] = true
		}
	}
	delete(names, "")
	return names
}

// plainName writes blog-posts, blog_posts and BlogPosts in the same way.
func plainName(name string) string {
	return strings.ToLower(strings.NewReplacer("-", "", "_", "").Replace(name))
}
