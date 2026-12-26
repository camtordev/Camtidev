package cascade

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/camtordev/bunji/internal/execution/recipe"
)

// CA-EJE-04.1: the dev is asked about a service that the project does not declare, and not about the address of the
// application itself (internara, Health-Care).
func TestEJE04_1_OwnAddressIsNotAMissingService(t *testing.T) {
	rc := recipe.Recipe{Components: []recipe.Component{{Name: "app", Port: 7100}}}
	for _, h := range []ServiceHint{{Variable: "CORS_ALLOWED_ORIGINS", Default: "http://localhost:8001"},
		{Variable: "NEXT_PUBLIC_API_URL", Default: "http://localhost:3000"},
		{Variable: "NEXT_PUBLIC_APP_URL", Default: "http://localhost:9999"},
		{Variable: "LINK", Default: "http://127.0.0.1:7100/x"}} {
		assert.True(t, ownAddress(rc, h), h.Variable)
	}
	for _, h := range []ServiceHint{{Variable: "FUSEKI_URL", Default: "http://localhost:3030/ds"},
		{Variable: "ELASTIC_URL", Default: "http://localhost:9200"},
		{Variable: "QUEUE", Default: "amqp://localhost:5672"},
		{Variable: "APP_URL", Default: "redis://localhost:6379"}} {
		assert.False(t, ownAddress(rc, h), h.Variable)
	}
}
