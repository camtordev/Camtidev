package treesitter_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// CA-ANA-03.2: the limits of Bean Validation and Hibernate Validator, and the object that each method validates, which
// joins its rules to the page (OnlineShop).
func TestANA03_2_SpringLimitsAndForms(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "src", "main", "java")
	require.NoError(t, os.MkdirAll(dir, 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(root, "pom.xml"),
		[]byte("<project><artifactId>spring-boot-starter-web</artifactId></project>"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "Shop.java"), []byte(`class PerfumeRequest {
  @NotBlank(message = M.FILL)
  @Length(max = 255)
  private String title;
  @Min(value = 4, message = M.FILL)
  private Integer year;
  @Max(9)
  private Integer stars;
}
class Shop {
  @PostMapping("/add")
  public String add(@Valid PerfumeRequest perfume, BindingResult result, Model model) { return ""; }
  @PostMapping
  public String save() { return ""; }
  @GetMapping(value = "/list", produces = "text/html")
  public String list() { return ""; }
  @PostMapping("/find")
  public String find(PerfumeRequest perfume) { return ""; }
}
`), 0o600))

	got := map[string]string{}
	for _, f := range extract(t, root).Facts {
		got[f.Subject+" "+f.Predicate] = f.Value
	}

	assert.Equal(t, "255", got["field:PerfumeRequest.title rule:maxLength"])
	assert.Equal(t, "4", got["field:PerfumeRequest.year rule:min"])
	assert.Equal(t, "9", got["field:PerfumeRequest.stars rule:max"])
	assert.Equal(t, "PerfumeRequest", got["form:Shop@add form"])
	assert.Equal(t, "Shop@save", got["route:POST / route"])
	assert.Equal(t, "Shop@list", got["route:GET /list route"])
	assert.NotContains(t, got, "form:Shop@find form")
}
