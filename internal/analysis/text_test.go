package analysis_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/camtordev/bunji/internal/analysis"
)

// HU-ANA-01: the manifests that PowerShell writes in UTF-16 are read as the others (flask-blog).
func TestANA01_TextOfPowerShell(t *testing.T) {
	const text = "Flask==2.2.3\r\n"
	little, big := []byte{0xFF, 0xFE}, []byte{0xFE, 0xFF}
	for _, b := range []byte(text) {
		little, big = append(little, b, 0), append(big, 0, b)
	}
	for _, data := range [][]byte{little, big, []byte(text), []byte("\ufeff" + text)} {
		assert.Equal(t, text, string(analysis.DecodeText(data)))
	}
	assert.Equal(t, text, string(analysis.DecodeText(append(little, 'x'))), "a last half character is dropped")
	assert.Empty(t, analysis.DecodeText(nil))
}
