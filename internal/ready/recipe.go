package ready

import (
	"cmp"
	"context"
	"fmt"
	"strings"

	"github.com/camtordev/bunji/internal/llm"
)

// What the agent does in a container is lost when the image is built again, and the package of the client has the
// image, not the container. So what the image lacks goes to the recipe, and the application is built again (E-97).

// maxRebuilds is how many times the agent may have the application built again.
const maxRebuilds = 2

// Paused is the work of the agent on an application that has to be built again.
type Paused struct {
	messages []llm.Message
	checks   int
	out      Outcome
	// recipe is the one that was asked for.
	recipe string
	// lost are the commands that failed when they ran again.
	lost []string
}

// begin returns the first messages: the application, or what was said before it was built again and how it is now.
func (s *session) begin(ctx context.Context) []llm.Message {
	p := s.task.Paused
	if p == nil {
		return []llm.Message{{Role: llm.RoleUser, Content: s.describe(ctx)}}
	}
	text := "the application was built again with the new recipe"
	if s.task.Recipe != nil && s.task.Recipe.Text() != p.recipe {
		text = "the application could not be built or started with your change, so it runs without it"
	}
	if n := len(s.out.Commands); n > 0 {
		text += fmt.Sprintf("\n%d of your commands ran again and ended well", n)
	}
	text += "\nwhat the preparation of the data could not do now:\n" +
		cmp.Or(strings.Join(s.task.Notes, "\n"), "nothing failed")
	if len(p.lost) > 0 {
		text += "\nthese commands failed when they ran again:\n" + strings.Join(p.lost, "\n")
	}
	last := len(p.messages) - 1
	p.messages[last].Content += "\n" + s.masker.Mask(text) + "\n" + s.results(ctx)
	return p.messages
}

// pause leaves the work until the application has been built again.
func (s *session) pause(messages []llm.Message) {
	p := &Paused{messages: messages, checks: s.checks, out: s.out, recipe: s.task.Recipe.Text()}
	s.out.Paused = p
}

// amend changes the recipe as the model asks, and reports whether the application has to be built again.
func (s *session) amend(ctx context.Context, next step) (string, bool) {
	switch {
	case s.task.Recipe == nil:
		return "the recipe cannot change here", false
	case s.out.Rebuilds == maxRebuilds:
		return "the application cannot be built again any more: go on with what it has", false
	}
	rejected, changed, err := s.task.Recipe.Amend(next.Recipe)
	if err != nil {
		return "it failed: " + s.masker.Mask(err.Error()), false
	}
	why := s.masker.Mask(strings.Join(rejected, "\n"))
	if !changed {
		return "the recipe did not change\n" + why, false
	}
	s.logger.InfoContext(ctx, "the agent changes the recipe", "why", next.Why, "rejected", rejected)
	s.out.Rebuilds++
	return why, true
}
