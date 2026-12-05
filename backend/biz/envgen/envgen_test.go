package envgen

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestGenerateCreatesAndDoesNotOverwrite(t *testing.T) {
	dir := t.TempDir()
	dest := filepath.Join(dir, ".env")
	example := filepath.Join(dir, ".env.example")
	if err := os.WriteFile(example, []byte("POSTGRES_PASSWORD=change-me-postgres\nWEB_PORT=18080\nCUSTOM=keep\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	res, err := Generate(dest, example)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Created || res.Skipped {
		t.Fatalf("expected create, got %+v", res)
	}
	first, err := os.ReadFile(dest)
	if err != nil {
		t.Fatal(err)
	}
	body := string(first)
	if strings.Contains(body, "change-me-postgres") {
		t.Fatal("placeholder password was not replaced")
	}
	if !strings.Contains(body, "WEB_PORT=18080") {
		t.Fatal("non-secret values from the example must be kept")
	}
	if !strings.Contains(body, "CUSTOM=keep") {
		t.Fatal("extra example keys must be kept")
	}
	st, err := os.Stat(dest)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && st.Mode().Perm()&0o077 != 0 {
		t.Fatalf("generated .env must not be group/world readable, mode=%o", st.Mode().Perm())
	}
	for _, k := range RequiredKeys {
		if !strings.Contains(body, k+"=") {
			t.Fatalf("missing %s", k)
		}
		if val := envValue(body, k); val == "" {
			t.Fatalf("%s must be non-empty", k)
		}
	}
	if !strings.HasPrefix(envValue(body, "NATS_CALLOUT_SEED"), "SA") {
		t.Fatalf("seed should be a NATS account seed, got %q", envValue(body, "NATS_CALLOUT_SEED"))
	}
	if !strings.HasPrefix(envValue(body, "NATS_CALLOUT_ISSUER"), "A") {
		t.Fatalf("issuer should be a NATS account public key, got %q", envValue(body, "NATS_CALLOUT_ISSUER"))
	}

	// Second call must leave the file untouched.
	if err := os.WriteFile(dest, []byte("KEEP=1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	res, err = Generate(dest, example)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Skipped || res.Created {
		t.Fatalf("expected skip, got %+v", res)
	}
	got, _ := os.ReadFile(dest)
	if string(got) != "KEEP=1\n" {
		t.Fatalf("existing .env was overwritten: %q", got)
	}
}

func TestGenerateUsesBuiltinTemplate(t *testing.T) {
	dir := t.TempDir()
	dest := filepath.Join(dir, "nested", ".env")
	res, err := Generate(dest, filepath.Join(dir, "missing.example"))
	if err != nil {
		t.Fatal(err)
	}
	if !res.Created {
		t.Fatalf("expected create, got %+v", res)
	}
	body, _ := os.ReadFile(dest)
	if !strings.Contains(string(body), "WEB_PORT=18080") {
		t.Fatalf("builtin template missing WEB_PORT: %s", body)
	}
	if envValue(string(body), "SECRET_KEY") == "" {
		t.Fatal("SECRET_KEY empty")
	}
}

func TestGenerateCalloutKeyPair(t *testing.T) {
	seed, pub, err := GenerateCalloutKey()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(seed, "SA") || !strings.HasPrefix(pub, "A") {
		t.Fatalf("unexpected key pair %s / %s", seed, pub)
	}
	if seed == pub {
		t.Fatal("seed and issuer must differ")
	}
}

func envValue(body, key string) string {
	for _, line := range strings.Split(body, "\n") {
		k, v, ok := strings.Cut(line, "=")
		if ok && strings.TrimSpace(k) == key {
			return strings.TrimSpace(v)
		}
	}
	return ""
}
