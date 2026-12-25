package chrome

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/explore"
)

// CA-EXP-03.2: the errors of each field in the answer of a server, as the usual frameworks write them.
func TestEXP03_2_ErrorsInTheAnswer(t *testing.T) {
	mail := []explore.Sent{{Name: "email", Value: "is taken"}}
	for answer, want := range map[string][]explore.Sent{
		`{"message":"The given data was invalid.","errors":{"email":["is taken","is long"]}}`: mail,
		`{"email":["is taken"]}`: mail,
		`{"errors":[{"type":"field","value":"x","msg":"is taken","path":"email","location":"body"}]}`: mail,
		`{"errors":[{"source":{"pointer":"/data/attributes/email"},"detail":"is taken"}]}`:            mail,
		`{"error":{"issues":[{"code":"custom","path":["user","email"],"message":"is taken"}]}}`:       mail,
		`{"non_field_errors":["Wrong credentials"]}`:                                                  nil,
		`{"status":400,"error":"Bad Request","message":"Failed","path":"/api/users"}`:                 nil,
		`{"message":["email must be an email"],"error":"Bad Request"}`:                                nil,
	} {
		var value any
		require.NoError(t, json.Unmarshal([]byte(answer), &value))
		assert.Equal(t, want, complaints(nil, value, 0), answer)
	}
}
