package explore

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// CA-EXP-01.3: the page of a single resource of Rails is one, whatever the record at its end (FitPlan).
func TestEXP01_3_RecordWrittenAsAFormat(t *testing.T) {
	assert.Equal(t, "/identity/healthy_metric", pattern("/identity/healthy_metric.3"))
	assert.Equal(t, "/docs/v1.2", pattern("/docs/v1.2"))
	assert.Equal(t, "/index.php", pattern("/index.php"))
}
