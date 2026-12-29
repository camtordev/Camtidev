package sandbox

import (
	"crypto/aes"
	"crypto/cipher"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

// Rails keeps its secrets in config/credentials.yml.enc, encrypted with the key of config/master.key, which its own
// .gitignore leaves out of every project. Without it the secrets are empty, and code as
// credentials.database[:username] stops the application (Blog-app). The isolated copy gets another file, with
// fictitious values for the secrets that the code asks for and a key of the sandbox.

const (
	// RailsKeyEnv is the variable from which Rails reads the key.
	RailsKeyEnv = "RAILS_MASTER_KEY"
	// RailsKey is the key of the file of the sandbox; it protects nothing.
	RailsKey = "62756e6a692d73616e64626f782d6b65"

	railsCredentials = "config/credentials.yml.enc"
)

var (
	// credentialsRead matches a read of the secrets with the steps that follow it.
	credentialsRead = regexp.MustCompile(`\bapplication\.credentials((?:&?\.\w+[!?]?(?:\([^()]*\))?|\[:\w+\])+)`)
	// credentialsStep matches one step: a name, a name between brackets or a method with its names.
	credentialsStep = regexp.MustCompile(`(&?)\.(\w+)([!?]?)(\([^()]*\))?|\[:(\w+)\]`)
)

// notSecrets are the methods that end a read.
var notSecrets = []string{"dig", "fetch", "present", "blank", "presence", "try", "to_s", "to_h",
	"to_i", "strip", "freeze", "merge", "with_indifferent_access", "symbolize_keys", "each", "map"}

// RailsSecrets returns, as paths, the secrets that the code in dir reads through another one that must be there, or nil
// when the project keeps none in that file or brings its key.
func RailsSecrets(src, dir string) ([][]string, error) {
	root := filepath.Join(src, filepath.FromSlash(dir))
	if !isFile(filepath.Join(root, filepath.FromSlash(railsCredentials))) ||
		isFile(filepath.Join(root, "config", "master.key")) {
		return nil, nil
	}
	var found [][]string
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if p != root && skipsRequired(d.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() || !slices.Contains([]string{".rb", ".yml", ".erb"}, filepath.Ext(p)) {
			return nil
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		found = append(found, secretsOf(string(data))...)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("sandbox: read the secrets of Rails: %w", err)
	}
	return found, nil
}

func isFile(p string) bool {
	info, err := os.Stat(p)
	return err == nil && info.Mode().IsRegular()
}

// secretsOf returns the secrets that a file reads and that cannot be missing.
func secretsOf(code string) [][]string {
	var out [][]string
	for line := range strings.Lines(code) {
		if strings.HasPrefix(strings.TrimSpace(line), "#") {
			continue
		}
		for _, m := range credentialsRead.FindAllStringSubmatch(line, -1) {
			if p := secretPath(m[1]); p != nil {
				out = append(out, p)
			}
		}
	}
	return out
}

// secretPath returns the names of a read, or nil when it accepts that there is nothing: with a single step, with
// dig or with the safe operator.
func secretPath(steps string) []string {
	var names []string
	must := false
	for _, s := range credentialsStep.FindAllStringSubmatch(steps, -1) {
		name := s[2] + s[5]
		if s[1] != "" || s[3] == "?" || slices.Contains(notSecrets, name) {
			break
		}
		names = append(names, name)
		must = must || s[3] == "!" || len(names) > 1
	}
	if !must {
		return nil
	}
	return names
}

// WriteRailsSecrets writes in the isolated copy the file with the secrets that the code in dir cannot do without,
// encrypted with RailsKey; value gives the one of each name. It returns how to put back the file of the author.
func WriteRailsSecrets(src, dir string, value func(name string) string, random io.Reader) (func() error, error) {
	secrets, err := RailsSecrets(src, dir)
	if err != nil {
		return nil, err
	}
	text, err := yaml.Marshal(secretsTree(secrets, value))
	if err != nil {
		return nil, fmt.Errorf("sandbox: secrets of Rails: %w", err)
	}
	sealed, err := sealRails(text, random)
	if err != nil {
		return nil, err
	}
	folder, file := filepath.Join(src, filepath.FromSlash(dir)), filepath.FromSlash(railsCredentials)
	root, err := os.OpenRoot(folder) // a link of the project cannot take the file out of the copy
	if err != nil {
		return nil, fmt.Errorf("sandbox: open the copy: %w", err)
	}
	defer func() { _ = root.Close() }()
	before, err := root.ReadFile(file)
	if err != nil {
		return nil, fmt.Errorf("sandbox: read the secrets of Rails: %w", err)
	}
	restore := func() error {
		root, err := os.OpenRoot(folder)
		if err != nil {
			return fmt.Errorf("sandbox: open the copy: %w", err)
		}
		defer func() { _ = root.Close() }()
		if err := root.WriteFile(file, before, 0o600); err != nil {
			return fmt.Errorf("sandbox: restore the secrets of Rails: %w", err)
		}
		return nil
	}
	if err := root.WriteFile(file, []byte(sealed), 0o600); err != nil {
		return nil, errors.Join(fmt.Errorf("sandbox: write the secrets of Rails: %w", err), restore())
	}
	return restore, nil
}

// secretsTree returns the secrets nested as Rails reads them.
func secretsTree(secrets [][]string, value func(name string) string) map[string]any {
	tree := map[string]any{"secret_key_base": strings.Repeat(RailsKey, 4)}
	for _, names := range secrets {
		at := tree
		for _, name := range names[:len(names)-1] {
			next, ok := at[name].(map[string]any)
			if !ok {
				next = map[string]any{}
				at[name] = next
			}
			at = next
		}
		last := names[len(names)-1]
		if _, taken := at[last]; !taken {
			at[last] = value(strings.ToUpper(strings.Join(names, "_")))
		}
	}
	return tree
}

// sealRails encrypts a text as ActiveSupport::MessageEncryptor does with aes-128-gcm and Marshal: the data, the nonce
// and the tag, in base64 and joined with two dashes.
func sealRails(text []byte, random io.Reader) (string, error) {
	key, err := hex.DecodeString(RailsKey)
	if err != nil {
		return "", fmt.Errorf("sandbox: key of Rails: %w", err)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", fmt.Errorf("sandbox: secrets of Rails: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", fmt.Errorf("sandbox: secrets of Rails: %w", err)
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(random, nonce); err != nil {
		return "", fmt.Errorf("sandbox: random nonce: %w", err)
	}
	sealed := gcm.Seal(nil, nonce, marshalRuby(text), nil)
	data, tag := sealed[:len(sealed)-gcm.Overhead()], sealed[len(sealed)-gcm.Overhead():]
	encode := base64.StdEncoding.EncodeToString
	return encode(data) + "--" + encode(nonce) + "--" + encode(tag), nil
}

// marshalRuby writes a text as Marshal.dump of Ruby does with a String in UTF-8.
func marshalRuby(text []byte) []byte {
	out := []byte("\x04\bI\"")
	n := len(text)
	switch {
	case n == 0:
		out = append(out, 0)
	case n < 123:
		out = append(out, byte(n+5))
	default:
		var size []byte
		for rest := n; rest > 0; rest >>= 8 {
			size = append(size, byte(rest&0xff))
		}
		out = append(append(out, byte(len(size))), size...)
	}
	return append(append(out, text...), "\x06:\x06ET"...)
}
