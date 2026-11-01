package agent

import (
	"encoding/json"
	"fmt"

	"github.com/camtordev/camtidev/internal/model"
)

// Tool names. Every tool is a read-only query of the model; none acts on the application
// (CA-AGE-08.1).
const (
	ToolSearchFeatures  = "search_features"
	ToolShortestPath    = "shortest_path"
	ToolFieldDetail     = "field_detail"
	ToolScreenStatus    = "screen_status"
	ToolElementLocators = "element_locators"
)

// toolCall is a tool requested by the LLM.
type toolCall struct {
	Name string `json:"name"`
	ID   string `json:"id,omitempty"`
	Text string `json:"text,omitempty"`
}

type toolError struct {
	Error string `json:"error"`
}

// runTool executes a tool for the question and returns its JSON result. An unknown ID or a hidden
// screen gives {"error": "not_found"}.
func (a *Guide) runTool(q Question, call toolCall) ([]byte, error) {
	var result any
	switch call.Name {
	case ToolSearchFeatures:
		result = a.matches(call.Text)
	case ToolShortestPath:
		result = a.pathResult(q, call.ID)
	case ToolFieldDetail:
		if fd, ok := a.fieldData(call.ID); ok {
			result = fd
		}
	case ToolScreenStatus:
		if s, ok := a.graph.screens[call.ID]; ok {
			result = a.screenData(s)
		}
	case ToolElementLocators:
		if locs, err := a.graph.query.ElementLocators(call.ID); err == nil {
			result = locs
		}
	default:
		result = toolError{Error: "unknown_tool"}
	}
	if result == nil {
		result = toolError{Error: "not_found"}
	}
	data, err := json.Marshal(result)
	if err != nil {
		return nil, fmt.Errorf("agent: encode tool result: %w", err)
	}
	return data, nil
}

type pathStep struct {
	Element string           `json:"element"`
	Name    string           `json:"name"`
	Action  model.ActionKind `json:"action"`
	To      string           `json:"to"`
}

func (a *Guide) pathResult(q Question, target string) any {
	steps, err := a.route(q.Path, target)
	if err != nil {
		return toolError{Error: "no_path"}
	}
	out := make([]pathStep, 0, len(steps))
	for _, s := range steps {
		out = append(out, pathStep{Element: s.Element, Name: s.ElementName, Action: s.ActionKind, To: s.To})
	}
	return out
}
