package main

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/omarzayedbeshir/drone-fleet-management/backend/internal/credentials"
)

func TestNewKeyPrintsUsableKey(t *testing.T) {
	var out bytes.Buffer
	if err := run([]string{"-new-key"}, strings.NewReader(""), &out, func(string) string { return "" }); err != nil {
		t.Fatal(err)
	}
	name, value, ok := strings.Cut(strings.TrimSpace(out.String()), "=")
	if !ok || name != credentials.KeyEnv {
		t.Fatalf("output = %q", out.String())
	}
	if _, err := credentials.ParseKey(value); err != nil {
		t.Fatalf("printed key is not usable: %v", err)
	}
}

func TestSealPrintsEnvironmentLineThatDecrypts(t *testing.T) {
	encoded, _ := credentials.NewKey()
	env := func(n string) string {
		if n == credentials.KeyEnv {
			return encoded
		}
		return ""
	}
	var out bytes.Buffer
	if err := run([]string{"-ref", "dji", "-name", "api_key"}, strings.NewReader("vendor-token\n"), &out, env); err != nil {
		t.Fatal(err)
	}
	line := strings.TrimSpace(out.String())
	if strings.Contains(line, "vendor-token") {
		t.Fatalf("output contains the plain secret: %q", line)
	}
	name, value, _ := strings.Cut(line, "=")
	if name != "AEROSYNC_DJI_API_KEY" {
		t.Fatalf("variable = %q", name)
	}
	k, _ := credentials.ParseKey(encoded)
	provider := credentials.DecryptingProvider{Key: &k, Inner: credentials.StaticProvider{"dji": {"api_key": value}}}
	c, err := provider.Get(context.Background(), "dji")
	if v, _ := c.Get("api_key"); err != nil || v != "vendor-token" {
		t.Fatalf("decrypted = %q, %v", v, err)
	}
}

func TestSealRejectsBadInput(t *testing.T) {
	encoded, _ := credentials.NewKey()
	withKey := func(n string) string {
		if n == credentials.KeyEnv {
			return encoded
		}
		return ""
	}
	noKey := func(string) string { return "" }
	cases := []struct {
		name  string
		args  []string
		input string
		env   func(string) string
	}{
		{"no arguments", nil, "x\n", withKey},
		{"missing name", []string{"-ref", "dji"}, "x\n", withKey},
		{"bad characters", []string{"-ref", "dj i", "-name", "api_key"}, "x\n", withKey},
		{"no key", []string{"-ref", "dji", "-name", "api_key"}, "x\n", noKey},
		{"empty secret", []string{"-ref", "dji", "-name", "api_key"}, "\n", withKey},
		{"unknown flag", []string{"-secret", "x"}, "", withKey},
	}
	for _, c := range cases {
		var out bytes.Buffer
		if err := run(c.args, strings.NewReader(c.input), &out, c.env); err == nil {
			t.Errorf("%s: accepted, output %q", c.name, out.String())
		}
	}
}
