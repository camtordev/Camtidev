package explore

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// CA-EXP-05.1: a page that only says that the server failed is one with errors, whatever its status (warehouse); a page
// that talks about errors and has something to do in it is not.
func TestEXP05_FailureWrittenInThePage(t *testing.T) {
	broken := Page{Status: 200, Text: []string{"Error on this Query :", "SHOW TABLES FROM shop"}}
	assert.Equal(t, []Problem{{Kind: ProblemServerError, Detail: "Error on this Query :"}}, broken.problems())

	broken.Elements = []Element{{Role: "link", Name: "Home"}}
	assert.Empty(t, broken.problems())
	assert.Empty(t, Page{Status: 200, Text: []string{"No errors found"}}.problems())
	assert.Len(t, Page{Status: 500, Text: []string{"Fatal error: x"}}.problems(), 1, "reported once")
}
