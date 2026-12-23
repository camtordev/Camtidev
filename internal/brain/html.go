package brain

import (
	_ "embed" // The page is embedded so the binary writes it without the repository.
	"encoding/json"
	"fmt"
	"html"
	"strings"
)

// HTMLFileName is the name of the HTML page of the brain in the workspace of a run.
const HTMLFileName = "brain.html"

//go:embed page.html
var pageTemplate string

// HTML renders g as one self-contained page: search, the sheet of every screen and a guide from one screen to
// another by role. It loads nothing from the network, and every text of the analyzed application travels as JSON
// that the page writes with textContent: a title such as "<img onerror=...>" shows as text. The same graph gives the
// same bytes.
func HTML(g Graph, lang string) ([]byte, error) {
	data, err := json.Marshal(newView(g, lang)) // escapes <, > and &, so the data cannot close its script
	if err != nil {
		return nil, fmt.Errorf("brain: page data: %w", err)
	}
	t := texts(lang)
	title := strings.TrimSpace(t["title"] + " " + g.Project.Name)
	page := strings.NewReplacer("{{LANG}}", html.EscapeString(lang), "{{TITLE}}", html.EscapeString(title),
		"{{DATA}}", string(data)).Replace(pageTemplate)
	return []byte(page), nil
}
