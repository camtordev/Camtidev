package cli

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/bto"
	"github.com/camtordev/bunji/internal/ingest"
	"github.com/camtordev/bunji/internal/live"
	"github.com/camtordev/bunji/internal/llm"

	level "github.com/camtordev/bunji/internal/assist"
)

const guestApp = `from flask import Flask, render_template, request
app = Flask(__name__)
API_SECRET = "s3cr3t-value-of-the-app"

@app.route('/guests', methods=['GET', 'POST'])
def guests():
    if request.method == 'POST':
        nick = request.form['nick']
        api_key = "s3cr3t-value-of-the-app"
        if odd(nick) or len(nick) > 12:
            return 'The nick is too long'
    return render_template('guests.html')
`

// proved is a model that answers with a function and remembers what it was sent.
type proved struct {
	answer func(llm.Call) (llm.Result, error)
	mu     sync.Mutex
	calls  int
	sent   string
}

func (*proved) Name() string { return "fake" }

func (p *proved) Call(_ context.Context, c llm.Call) (llm.Result, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.calls++
	p.sent += c.Messages[0].Content
	return p.answer(c)
}

// The model completes the brain: a rule that it proves with a line, and what each screen is for. The same question is
// asked once, and a model that fails leaves the brain as it was.
func TestTheModelCompletesTheBrain(t *testing.T) {
	ws := reviewWorkspace(t)
	src := ws.ArtifactPath(ingest.SourceArtifact())
	require.NoError(t, os.MkdirAll(filepath.Join(src, "templates"), 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(src, "app.py"), []byte(guestApp), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(src, "templates", "guests.html"),
		[]byte(`<h1>Guests</h1><form method="post"><input name="nick"><button>Send</button></form>`), 0o600))
	writeJSONFile(t, ws.ArtifactPath(lookArtifact()), look{App: &live.Result{Pages: map[string]*live.Page{}}})
	provider := &proved{answer: func(c llm.Call) (llm.Result, error) {
		if strings.Contains(c.System, "complete the map") {
			return llm.Result{Text: `{"answers":[{"field":"nick","type":"maxLength","value":12,"line":"app.py:10"},` +
				`{"field":"nick","type":"min","value":99,"line":"app.py:10"}]}`}, nil
		}
		return llm.Result{Text: `{"texts":{"screen:/guests":"Write down who comes."}}`}, nil
	}}
	gw, err := llm.New(llm.Config{Provider: "openai", Model: "m"}, llm.Deps{Provider: provider})
	require.NoError(t, err)
	stage := brainStage{stage: brainStageName, file: brainFile, seen: true, name: "x",
		help: helper{gateway: gw, level: level.Code, name: "m"}}
	read := func() *bto.Brain {
		require.NoError(t, runStage(t, ws, stage))
		data, err := os.ReadFile(filepath.Join(ws.StageDir(brainStageName), brainFile))
		require.NoError(t, err)
		b, err := bto.Decode(data)
		require.NoError(t, err)
		return b
	}

	b := read()
	rule := b.ByID()["rule:/guests#nick:maxLength"]
	require.NotNil(t, rule, "%+v", b.Records)
	assert.Equal(t, "12", rule.Value)
	assert.Equal(t, bto.AI, rule.Status)
	assert.Nil(t, b.ByID()["rule:/guests#nick:min"], "its line does not prove it")
	assert.Equal(t, "Write down who comes.", b.ByID()["screen:/guests"].Purpose.Text)
	assert.NotContains(t, provider.sent, "s3cr3t-value", "a secret of the code left the machine")

	assert.Equal(t, "m", b.Manifest.LLM.Model)
	assert.InDelta(t, len(provider.sent), b.Manifest.LLM.Sent, 60, "the brain says how much was sent")

	before := provider.calls
	read()
	assert.Equal(t, before, provider.calls, "the same questions were asked again")
}
