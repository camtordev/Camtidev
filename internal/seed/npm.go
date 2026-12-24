package seed

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// seedScripts are the usual names of the script of package.json that fills the database, the most specific first.
var seedScripts = []string{"db:seed", "seed", "seed:all", "seed:dev", "seeds", "populate"}

// npmSeed returns the command of the seed script of a Node project (CA-DAT-02.1), or none.
func npmSeed(src string) []string {
	if src == "" {
		return nil
	}
	data, err := os.ReadFile(filepath.Join(src, "package.json"))
	if err != nil {
		return nil
	}
	var pkg struct {
		Scripts map[string]string `json:"scripts"`
	}
	if json.Unmarshal(data, &pkg) != nil {
		return nil
	}
	for _, name := range seedScripts {
		if pkg.Scripts[name] != "" {
			return []string{"npm run " + name}
		}
	}
	return nil
}
