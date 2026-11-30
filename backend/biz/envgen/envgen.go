package envgen

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/nats-io/nkeys"
)

// RequiredKeys are the secrets a fresh .env must contain before compose can start.
var RequiredKeys = []string{
	"POSTGRES_PASSWORD",
	"REDIS_PASSWORD",
	"NATS_TOKEN",
	"NATS_SYS_PASSWORD",
	"NATS_CALLOUT_SEED",
	"NATS_CALLOUT_ISSUER",
	"ADMIN_PASSWORD",
	"SECRET_KEY",
}

// Result describes a Generate call.
type Result struct {
	Path    string
	Created bool
	Skipped bool
	Message string
}

// Generate writes a new .env at dest if it does not already exist.
// Existing files are never overwritten. Missing examplePath is allowed;
// a built-in template is used instead.
func Generate(dest, examplePath string) (Result, error) {
	dest = filepath.Clean(dest)
	res := Result{Path: dest}
	if dest == "" || dest == "." {
		return res, fmt.Errorf("destination path is required")
	}
	if st, err := os.Stat(dest); err == nil && !st.IsDir() {
		res.Skipped = true
		res.Message = dest + " already exists; leaving it unchanged"
		return res, nil
	} else if err != nil && !os.IsNotExist(err) {
		return res, err
	}

	body, err := loadTemplate(examplePath)
	if err != nil {
		return res, err
	}
	vals, err := newSecrets()
	if err != nil {
		return res, err
	}
	out := applySecrets(body, vals)

	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil && !os.IsExist(err) {
		// dest may be in the current directory; Dir(".") is fine
		if filepath.Dir(dest) != "." {
			return res, err
		}
	}
	if err := os.WriteFile(dest, []byte(out), 0o600); err != nil {
		return res, err
	}
	res.Created = true
	res.Message = "wrote " + dest + " with generated secrets"
	return res, nil
}

func loadTemplate(examplePath string) (string, error) {
	if examplePath != "" {
		b, err := os.ReadFile(examplePath)
		if err == nil && len(b) > 0 {
			return string(b), nil
		}
		if err != nil && !os.IsNotExist(err) {
			return "", err
		}
	}
	return defaultTemplate, nil
}

func newSecrets() (map[string]string, error) {
	pw := func(n int) (string, error) {
		b := make([]byte, n)
		if _, err := rand.Read(b); err != nil {
			return "", err
		}
		return hex.EncodeToString(b), nil
	}
	out := map[string]string{}
	for _, k := range []string{"POSTGRES_PASSWORD", "REDIS_PASSWORD", "NATS_TOKEN", "NATS_SYS_PASSWORD", "ADMIN_PASSWORD"} {
		v, err := pw(16)
		if err != nil {
			return nil, err
		}
		out[k] = v
	}
	sk, err := pw(32)
	if err != nil {
		return nil, err
	}
	out["SECRET_KEY"] = sk
	seed, issuer, err := GenerateCalloutKey()
	if err != nil {
		return nil, err
	}
	out["NATS_CALLOUT_SEED"] = seed
	out["NATS_CALLOUT_ISSUER"] = issuer
	if out["ADMIN_USER"] == "" {
		out["ADMIN_USER"] = "admin"
	}
	return out, nil
}

// GenerateCalloutKey returns a NATS account seed and public issuer.
func GenerateCalloutKey() (seed, pub string, err error) {
	kp, err := nkeys.CreateAccount()
	if err != nil {
		return "", "", err
	}
	s, err := kp.Seed()
	if err != nil {
		return "", "", err
	}
	p, err := kp.PublicKey()
	return string(s), p, err
}

func applySecrets(body string, vals map[string]string) string {
	lines := strings.Split(strings.ReplaceAll(body, "\r\n", "\n"), "\n")
	seen := map[string]bool{}
	for i, line := range lines {
		trim := strings.TrimSpace(line)
		if trim == "" || strings.HasPrefix(trim, "#") {
			continue
		}
		key, _, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		if v, hit := vals[key]; hit {
			lines[i] = key + "=" + v
			seen[key] = true
		}
	}
	var missing []string
	for _, k := range RequiredKeys {
		if !seen[k] {
			missing = append(missing, k+"="+vals[k])
		}
	}
	if _, ok := seen["ADMIN_USER"]; !ok && !hasKey(lines, "ADMIN_USER") {
		missing = append([]string{"ADMIN_USER=admin"}, missing...)
	}
	out := strings.Join(lines, "\n")
	if len(missing) > 0 {
		if !strings.HasSuffix(out, "\n") && out != "" {
			out += "\n"
		}
		out += strings.Join(missing, "\n") + "\n"
	}
	if !strings.HasSuffix(out, "\n") {
		out += "\n"
	}
	return out
}

func hasKey(lines []string, key string) bool {
	for _, line := range lines {
		k, _, ok := strings.Cut(line, "=")
		if ok && strings.TrimSpace(k) == key {
			return true
		}
	}
	return false
}

const defaultTemplate = `POSTGRES_PASSWORD=change-me-postgres
REDIS_PASSWORD=change-me-redis
NATS_TOKEN=change-me-nats-token
NATS_SYS_PASSWORD=change-me-nats-sys

NATS_CALLOUT_SEED=
NATS_CALLOUT_ISSUER=

ADMIN_USER=admin
ADMIN_PASSWORD=

SECRET_KEY=

WEB_BIND=0.0.0.0
WEB_PORT=18080
NATS_BIND=127.0.0.1
NATS_PORT=14222

SCANNER_NODE_ID=1
SCANNER_NODE_TOKEN=
`
