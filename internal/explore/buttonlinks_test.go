package explore

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// CA-EXP-01.2: a button that sends an empty form with GET is a link, as the "Show" of each record in MongoDB-Chat-App;
// a search, a form that deletes and one with POST are not.
func TestEXP01_2_ButtonsThatOpenAPage(t *testing.T) {
	button := func(name, query string) Element {
		return Element{Role: "button", Name: name, Tag: "button", Type: "submit", Form: "#f", Query: query}
	}
	const show = `["http://h/chats/7?old=1",[]]`
	search := Element{Role: "searchbox", Tag: "input", Type: "text", Field: "q", Form: "#f"}

	assert.Equal(t, "http://h/chats/7", opens(nil, button("Show", show)))
	assert.Equal(t, "http://h/edit.php?id=5",
		opens(nil, button("Edit", `["http://h/edit.php",[["id","5"],["csrf",""]]]`)))
	assert.Empty(t, opens([]Element{search}, button("Search", show)))
	assert.Empty(t, opens(nil, button("Delete", show)))
	assert.Empty(t, opens(nil, button("Send", "")))
	assert.Empty(t, opens(nil, Element{Role: "link", Tag: "a", Href: "http://h/x"}))
}
