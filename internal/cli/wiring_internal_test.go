package cli

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/config"
	"github.com/camtordev/bunji/internal/llm"
	"github.com/camtordev/bunji/internal/llm/llmtest"
	"github.com/camtordev/bunji/internal/seed"
)

func TestWithWiringAddsTheLLMExtractorWithoutTouchingTheBase(t *testing.T) {
	base := NewGenerator(GeneratorDeps{})
	before := len(base.deps.Extractors)
	gw, err := llm.New(llm.Config{Provider: "openai", Model: "m"}, llm.Deps{Provider: llmtest.NewProvider("fake", nil)})
	require.NoError(t, err)

	run := base.withWiring(Wiring{LLM: gw})
	assert.Equal(t, gw, run.deps.LLM)
	assert.Len(t, run.deps.Extractors, before+1)
	assert.Len(t, base.deps.Extractors, before, "the generator of the process is never changed")
	assert.Nil(t, base.deps.LLM)
}

func TestSyntheticTakesTheLanguageOfTheRun(t *testing.T) {
	g := NewGenerator(GeneratorDeps{})
	assert.Nil(t, g.synthetic(config.Config{Language: "en"}), "no synthetic data without a wiring")

	run := g.withWiring(Wiring{Synthetic: &seed.Synthetic{Seed: 7}})
	syn := run.synthetic(config.Config{Language: "en"})
	require.NotNil(t, syn)
	assert.Equal(t, "en", syn.Lang)
	assert.EqualValues(t, 7, syn.Seed)

	run = g.withWiring(Wiring{Synthetic: &seed.Synthetic{Lang: "fr"}})
	assert.Equal(t, "fr", run.synthetic(config.Config{Language: "en"}).Lang)
}
