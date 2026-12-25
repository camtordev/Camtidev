package llmextract

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/llm"
	"github.com/camtordev/bunji/internal/llm/llmtest"
)

// CA-ANA-05.2: a long file is read whole, by parts, and the evidence says the line of the file and the hash of all of
// it. Before, only its start was read, with a hash that the model could not find: Martoquinz_Bank_web stopped there.
func TestANA05_2_LongFileIsReadByParts(t *testing.T) {
	var b strings.Builder
	for i := 1; b.Len() < 2*MaxFileBytes+100; i++ {
		fmt.Fprintf(&b, "get '/page/%d'\n", i)
	}
	src := b.String()
	gw, p := gateway(t, llm.Budget{})
	parts := pieces([]byte(src))
	require.Len(t, parts, 3)
	whole := ""
	for _, part := range parts {
		whole += string(part.src)
		record(p, "app.rb", part.src, llmtest.Text(
			`{"facts":[{"subject":"route:GET /x","predicate":"route","value":"x","line":1}]}`))
	}
	assert.Equal(t, src, whole)

	got, err := New(gw, nil, nil).Extract(context.Background(), project(t, map[string]string{"app.rb": src}),
		unknownStack)

	require.NoError(t, err)
	require.Len(t, got.Facts, 3)
	sum := sha256.Sum256([]byte(src))
	for i, f := range got.Facts {
		line := parts[i].before + 1
		assert.Equal(t, fmt.Sprintf("app.rb:%d", line), f.Evidence[0].Ref)
		assert.Equal(t, fmt.Sprintf("get '/page/%d'", line), f.Evidence[0].Excerpt)
		assert.Equal(t, "sha256:"+hex.EncodeToString(sum[:]), f.Evidence[0].Hash)
	}
}
