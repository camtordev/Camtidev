package agent

import "context"

// Unavailable is the Agent used when the LLM cannot be configured, for example without its API
// key: the replica keeps working and the agent says that it is not available.
type Unavailable struct {
	// Translator gives the message.
	Translator Translator
	// Lang is the language of the message.
	Lang string
}

var _ Agent = Unavailable{}

// Ask implements Agent with a fixed answer; it never calls an LLM.
func (u Unavailable) Ask(_ context.Context, _ Question, emit Emit) error {
	text := u.Translator.T(u.Lang, "agent.unavailable")
	emit(Event{Type: EventAnswer, Answer: &Answer{Kind: KindUnavailable, Text: text}})
	return nil
}
