package mount_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestSpring_ClassMapping puts the methods of a controller under the path of its class, written in it or in a constant
// of another one, as OnlineShop does (HU-ANA-04, CA-ANA-04.1).
func TestSpring_ClassMapping(t *testing.T) {
	const user = "@Controller\n" +
		"@RequestMapping(PathConstants.USER)\n" +
		"@RequiredArgsConstructor(onConstructor = @__(@A))\npublic class UserController {\n" +
		"  @GetMapping(\"/info\")\n  String info() {}\n" +
		"  @RequestMapping(\"/own\")\n  String own() {}\n}\n"
	table := scan(t, map[string]string{
		"src/PathConstants.java": "public class PathConstants {\n  static final String API = \"/api\";\n" +
			"  public static final String USER = API + \"/user\";\n}\n",
		"src/UserController.java": user,
		"src/PetController.java": "@RestController\n" +
			"@RequestMapping(path = {\"/pets\", \"/animals\"}, produces = \"x\")\n" +
			"class PetController {\n  @GetMapping\n  void all() {}\n}\n",
		"src/Home.java":  "@Controller\nclass Home {\n  @RequestMapping(\"/home\")\n  void home() {}\n}\n",
		"src/Lost.java":  "@RequestMapping(Missing.PATH)\nclass Lost {\n  @GetMapping(\"/x\")\n  void x() {}\n}\n",
		"src/Old.java":   "// @RequestMapping(\"/old\")\nclass Old {\n  @GetMapping(\"/y\")\n  void y() {}\n}\n",
		"src/notes.java": "",
	})

	assert.Equal(t, []string{"/api/user"}, table.Prefixes("src/UserController.java", lineOf(t, user, "/info")))
	assert.Equal(t, []string{"/api/user"}, table.Prefixes("src/UserController.java", lineOf(t, user, "/own")))
	assert.Equal(t, []string{"/animals", "/pets"}, table.Prefixes("src/PetController.java", 4))
	for _, f := range []string{"src/Home.java", "src/Lost.java", "src/Old.java"} {
		assert.Nil(t, table.Prefixes(f, 3), f)
	}
}
