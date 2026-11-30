package credentials

import (
	"context"
	"encoding/base64"
	"errors"
	"strings"
	"testing"
)

const secret = "dji-token-123456"

func testKey(t *testing.T) Key {
	t.Helper()
	encoded, err := NewKey()
	if err != nil {
		t.Fatal(err)
	}
	k, err := ParseKey(encoded)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func seal(t *testing.T, k Key, ref, name, value string) string {
	t.Helper()
	sealed, err := k.Seal(ref, name, value)
	if err != nil {
		t.Fatal(err)
	}
	return sealed
}

func TestSealOpenRoundTrip(t *testing.T) {
	k := testKey(t)
	sealed := seal(t, k, "dji", "api_key", secret)
	if !IsSealed(sealed) || strings.Contains(sealed, secret) {
		t.Fatalf("sealed value is not encrypted: %q", sealed)
	}
	plain, err := k.Open("dji", "api_key", sealed)
	if err != nil || plain != secret {
		t.Fatalf("Open = %q, %v", plain, err)
	}
}

func TestSealUsesFreshNonce(t *testing.T) {
	k := testKey(t)
	a, b := seal(t, k, "dji", "api_key", secret), seal(t, k, "dji", "api_key", secret)
	if a == b {
		t.Fatal("two encryptions of the same secret are identical")
	}
}

func TestOpenRejectsWrongKey(t *testing.T) {
	sealed := seal(t, testKey(t), "dji", "api_key", secret)
	if _, err := testKey(t).Open("dji", "api_key", sealed); !errors.Is(err, ErrUndecryptable) {
		t.Fatalf("wrong key: %v", err)
	}
}

func TestOpenRejectsModifiedValue(t *testing.T) {
	k := testKey(t)
	sealed := seal(t, k, "dji", "api_key", secret)
	raw, err := base64.RawURLEncoding.DecodeString(strings.TrimPrefix(sealed, sealedPrefix))
	if err != nil {
		t.Fatal(err)
	}
	for i := range raw {
		changed := append([]byte(nil), raw...)
		changed[i] ^= 0x01
		value := sealedPrefix + base64.RawURLEncoding.EncodeToString(changed)
		if _, err := k.Open("dji", "api_key", value); !errors.Is(err, ErrUndecryptable) {
			t.Fatalf("byte %d changed and still accepted: %v", i, err)
		}
	}
}

func TestOpenRejectsNonCanonicalEncoding(t *testing.T) {
	k := testKey(t)
	for i := 0; i < 50; i++ {
		sealed := seal(t, k, "dji", "api_key", secret)
		last := strings.IndexByte(base64URLAlphabet, sealed[len(sealed)-1])
		if last < 0 || last%4 != 0 {
			continue
		}
		value := sealed[:len(sealed)-1] + string(base64URLAlphabet[last+1])
		if _, err := k.Open("dji", "api_key", value); !errors.Is(err, ErrUndecryptable) {
			t.Fatalf("non-canonical encoding accepted: %v", err)
		}
		return
	}
	t.Skip("no sample with spare trailing bits")
}

const base64URLAlphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_"

func TestOpenRejectsValueMovedToAnotherSlot(t *testing.T) {
	k := testKey(t)
	sealed := seal(t, k, "dji", "api_key", secret)
	for _, c := range []struct{ ref, name string }{{"other", "api_key"}, {"dji", "password"}} {
		if _, err := k.Open(c.ref, c.name, sealed); !errors.Is(err, ErrUndecryptable) {
			t.Errorf("%s/%s accepted a value sealed for dji/api_key: %v", c.ref, c.name, err)
		}
	}
	if _, err := k.Open("DJI", "API_KEY", sealed); err != nil {
		t.Errorf("reference and name should be case-insensitive: %v", err)
	}
}

func TestOpenRejectsMalformedValues(t *testing.T) {
	k := testKey(t)
	for _, v := range []string{"", secret, "enc:v1:", "enc:v1:!!!", "enc:v1:AAAA"} {
		if _, err := k.Open("dji", "api_key", v); !errors.Is(err, ErrUndecryptable) {
			t.Errorf("Open(%q) = %v", v, err)
		}
	}
}

func TestSealRejectsMissingInput(t *testing.T) {
	k := testKey(t)
	for _, c := range [][3]string{{"", "api_key", secret}, {"dji", "", secret}, {"dji", "api_key", ""}} {
		if _, err := k.Seal(c[0], c[1], c[2]); err == nil {
			t.Errorf("Seal%q accepted", c)
		}
	}
	if _, err := (Key{}).Seal("dji", "api_key", secret); !errors.Is(err, ErrInvalidKey) {
		t.Errorf("zero key: %v", err)
	}
}

func TestParseKeyBoundaries(t *testing.T) {
	cases := map[string]bool{
		"":                             false,
		"not base64!":                  false,
		strings.Repeat("A", 22) + "==": false,
		strings.Repeat("A", 43) + "=":  true,
		strings.Repeat("A", 44):        false,
	}
	for in, ok := range cases {
		_, err := ParseKey(in)
		if ok && err != nil {
			t.Errorf("ParseKey(%q) rejected a 32-byte key: %v", in, err)
		}
		if !ok && !errors.Is(err, ErrInvalidKey) {
			t.Errorf("ParseKey(%q) = %v, want ErrInvalidKey", in, err)
		}
	}
}

func TestDecryptingProviderDecryptsAndKeepsPlainValues(t *testing.T) {
	k := testKey(t)
	p := DecryptingProvider{Key: &k, Inner: StaticProvider{"dji": {"api_key": seal(t, k, "dji", "api_key", secret), "region": "eu"}}}
	c, err := p.Get(context.Background(), "dji")
	if err != nil {
		t.Fatal(err)
	}
	if v, _ := c.Get("api_key"); v != secret {
		t.Errorf("api_key = %q", v)
	}
	if v, _ := c.Get("region"); v != "eu" {
		t.Errorf("region = %q", v)
	}
}

func TestDecryptingProviderRequireEncrypted(t *testing.T) {
	k := testKey(t)
	p := DecryptingProvider{Key: &k, RequireEncrypted: true, Inner: StaticProvider{"dji": {"api_key": secret}}}
	_, err := p.Get(context.Background(), "dji")
	if !errors.Is(err, ErrUndecryptable) || strings.Contains(err.Error(), secret) {
		t.Fatalf("plain text accepted or leaked: %v", err)
	}
}

func TestDecryptingProviderWithoutKey(t *testing.T) {
	k := testKey(t)
	p := DecryptingProvider{Inner: StaticProvider{"dji": {"api_key": seal(t, k, "dji", "api_key", secret)}, "csv": {"token": "plain"}}}
	if _, err := p.Get(context.Background(), "dji"); !errors.Is(err, ErrUndecryptable) {
		t.Errorf("encrypted value without key: %v", err)
	}
	if c, err := p.Get(context.Background(), "csv"); err != nil {
		t.Errorf("plain value without key: %v", err)
	} else if v, _ := c.Get("token"); v != "plain" {
		t.Errorf("token = %q", v)
	}
}

func TestDecryptingProviderKeepsNotFound(t *testing.T) {
	p := DecryptingProvider{Inner: StaticProvider{}}
	if _, err := p.Get(context.Background(), "dji"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing ref: %v", err)
	}
	if _, err := (DecryptingProvider{}).Get(context.Background(), "dji"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("no inner provider: %v", err)
	}
}

func TestReservedReferencesNeverExposeTheMasterKey(t *testing.T) {
	encoded, _ := NewKey()
	inner := EnvProvider{Environ: func() []string {
		return []string{KeyEnv + "=" + encoded, RequireEncryptedEnv + "=false"}
	}}
	p := DecryptingProvider{Inner: inner}
	for _, ref := range []string{"credentials", "CREDENTIALS", "require"} {
		c, err := p.Get(context.Background(), ref)
		if !errors.Is(err, ErrNotFound) {
			t.Errorf("ref %q = %v, %v", ref, c.Keys(), err)
		}
	}
}

func TestErrorsNeverContainSecretsOrKey(t *testing.T) {
	encoded, _ := NewKey()
	k, _ := ParseKey(encoded)
	sealed := seal(t, k, "dji", "api_key", secret)
	other := testKey(t)
	p := DecryptingProvider{Key: &other, Inner: StaticProvider{"dji": {"api_key": sealed}}}
	_, err := p.Get(context.Background(), "dji")
	if err == nil {
		t.Fatal("expected an error")
	}
	for _, leak := range []string{secret, encoded, sealed} {
		if strings.Contains(err.Error(), leak) {
			t.Fatalf("error leaks sensitive text: %v", err)
		}
	}
}

func TestFromEnvironmentConfiguration(t *testing.T) {
	encoded, _ := NewKey()
	k, _ := ParseKey(encoded)
	sealed := seal(t, k, "dji", "api_key", secret)
	inner := StaticProvider{"dji": {"api_key": sealed}}
	env := func(m map[string]string) func(string) string { return func(n string) string { return m[n] } }

	p, err := fromLookup(env(map[string]string{KeyEnv: encoded}), inner)
	if err != nil {
		t.Fatal(err)
	}
	c, err := p.Get(context.Background(), "dji")
	if v, _ := c.Get("api_key"); err != nil || v != secret {
		t.Fatalf("configured provider = %q, %v", v, err)
	}
	if _, err := fromLookup(env(map[string]string{KeyEnv: "short"}), inner); !errors.Is(err, ErrInvalidKey) {
		t.Errorf("bad key accepted: %v", err)
	}
	if _, err := fromLookup(env(map[string]string{RequireEncryptedEnv: "true"}), inner); !errors.Is(err, ErrInvalidKey) {
		t.Errorf("required encryption without key accepted: %v", err)
	}
	if _, err := fromLookup(env(map[string]string{}), inner); err != nil {
		t.Errorf("no configuration should still work for plain values: %v", err)
	}
	t.Setenv(KeyEnv, encoded)
	t.Setenv(RequireEncryptedEnv, "")
	if _, err := FromEnvironment(); err != nil {
		t.Errorf("FromEnvironment: %v", err)
	}
}
