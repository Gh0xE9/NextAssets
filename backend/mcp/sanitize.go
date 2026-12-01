package mcp

import (
	"encoding/json"
	"strings"

	"github.com/Gh0xE9/NextAssets/backend/biz/node"
)

// secretName reports whether a JSON key is platform secret material and
// must never be echoed in MCP tool results.
func secretName(key string) bool {
	k := strings.ToLower(strings.TrimSpace(key))
	k = strings.ReplaceAll(k, "-", "_")
	if node.SecretKeys[k] || node.SecretKeys[key] {
		return true
	}
	switch k {
	case "password", "password_hash", "old_password", "new_password",
		"secret", "secret_key", "secret_id", "secretaccesskey", "secret_access_key",
		"access_key", "access_key_id", "api_key", "apikey",
		"jwt_secret", "jwt", "admin_password", "nats_callout_seed",
		"nats_token", "nkey", "seed", "private_key", "token_hash", "authorization":
		return true
	}
	for _, p := range []string{
		"password", "secret_key", "secret_id", "api_key", "access_key",
		"private_key", "jwt_secret", "callout_seed", "admin_password", "nats_token", "nats_seed",
	} {
		if strings.Contains(k, p) {
			return true
		}
	}
	return false
}

// RedactValue replaces a secret value with a configured/not-configured flag.
func RedactValue(v string) map[string]any {
	return map[string]any{"configured": strings.TrimSpace(v) != ""}
}

// SanitizeSettings converts a settings map into an MCP-safe object: secret
// keys become {configured: bool} and never include the stored or masked value.
func SanitizeSettings(in map[string]string) map[string]any {
	out := make(map[string]any, len(in))
	for k, v := range in {
		if strings.HasPrefix(k, "auth.") {
			continue
		}
		if node.SecretKeys[k] || secretName(k) {
			out[k] = map[string]any{"configured": strings.TrimSpace(v) != ""}
			continue
		}
		out[k] = v
	}
	return out
}

// SanitizeJSON walks a decoded JSON value and redacts secret keys.
// allowToken is set only for create_mcp_token so the raw value can be
// returned once to the token owner.
func SanitizeJSON(v any, allowToken bool) any {
	switch x := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, val := range x {
			lk := strings.ToLower(k)
			if k == "token" && allowToken {
				out[k] = val
				continue
			}
			if secretName(k) || lk == "token" && !allowToken {
				switch t := val.(type) {
				case string:
					out[k] = RedactValue(t)
				case nil:
					out[k] = map[string]any{"configured": false}
				default:
					out[k] = map[string]any{"configured": true}
				}
				continue
			}
			out[k] = SanitizeJSON(val, allowToken)
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, item := range x {
			out[i] = SanitizeJSON(item, allowToken)
		}
		return out
	default:
		return v
	}
}

func decodeAndSanitize(raw []byte, allowToken bool) any {
	raw = bytesTrim(raw)
	if len(raw) == 0 {
		return map[string]any{}
	}
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return map[string]any{"text": string(raw)}
	}
	return SanitizeJSON(v, allowToken)
}

func bytesTrim(b []byte) []byte {
	return []byte(strings.TrimSpace(string(b)))
}

// ContainsSecretString reports whether raw includes any of the given
// secret values (used by tests with a fixture).
func ContainsSecretString(raw string, secrets ...string) bool {
	for _, s := range secrets {
		if s != "" && strings.Contains(raw, s) {
			return true
		}
	}
	return false
}

// IsSecretKey reports whether a JSON or settings key names secret material.
// The AI assistant uses it to keep raw secrets out of model-authored tool
// arguments; MCP results use the same rule for redaction.
func IsSecretKey(key string) bool { return secretName(key) }
