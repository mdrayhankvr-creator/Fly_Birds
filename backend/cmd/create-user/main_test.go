package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestRejectsBadArguments(t *testing.T) {
	cases := []struct {
		name string
		args []string
	}{
		{"no email", []string{"-role", "admin"}},
		{"unknown role", []string{"-email", "a@example.test", "-role", "principal"}},
		{"name too long", []string{"-email", "a@example.test", "-name", strings.Repeat("ক", 161)}},
		{"stray argument", []string{"-email", "a@example.test", "extra"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := run(c.args, &stdout, &stderr); code != 2 {
				t.Fatalf("accepted %v: exit %d", c.args, code)
			}
			if stdout.Len() != 0 {
				t.Fatalf("reported success on stdout: %q", stdout.String())
			}
		})
	}
}

// A script with no terminal and no NEW_USER_PASSWORD must be told what to do
// rather than blocking on a prompt nothing can answer.
func TestWithoutTerminalOrEnvironmentPassword(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://unused.invalid/none")
	var stdout, stderr bytes.Buffer
	if code := run([]string{"-email", "head@example.test"}, &stdout, &stderr); code != 1 {
		t.Fatalf("exit %d", code)
	}
	if !strings.Contains(stderr.String(), passwordEnv) {
		t.Fatalf("the error does not name %s: %q", passwordEnv, stderr.String())
	}
}

func TestEmptyEnvironmentPasswordIsRefused(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://unused.invalid/none")
	t.Setenv(passwordEnv, "")
	var stdout, stderr bytes.Buffer
	if code := run([]string{"-email", "head@example.test"}, &stdout, &stderr); code != 1 {
		t.Fatalf("exit %d", code)
	}
	if stdout.Len() != 0 {
		t.Fatalf("reported success: %q", stdout.String())
	}
}

// A password the school could not sign in with is refused before the command
// opens the database, so a mistake changes nothing.
func TestWeakEnvironmentPasswordIsRefusedBeforeTheDatabase(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://unused.invalid/none")
	t.Setenv(passwordEnv, "short")
	var stdout, stderr bytes.Buffer
	if code := run([]string{"-email", "head@example.test"}, &stdout, &stderr); code != 1 {
		t.Fatalf("exit %d", code)
	}
	if !strings.Contains(stderr.String(), "12 to 72") {
		t.Fatalf("unhelpful error: %q", stderr.String())
	}
	if strings.Contains(stderr.String(), "short") || strings.Contains(stdout.String(), "short") {
		t.Fatal("the password appeared in the command's output")
	}
}

func TestEnvironmentPasswordIsUsedWithoutAPrompt(t *testing.T) {
	t.Setenv(passwordEnv, "a-long-enough-password")
	var stderr bytes.Buffer
	password, err := readPassword(&stderr)
	if err != nil {
		t.Fatal(err)
	}
	if string(password) != "a-long-enough-password" {
		t.Fatalf("read %q", string(password))
	}
	if stderr.Len() != 0 {
		t.Fatalf("prompted anyway: %q", stderr.String())
	}
}

func TestMustChangePasswordIsOffByDefault(t *testing.T) {
	opts, code := parse([]string{"-email", "head@example.test"}, &bytes.Buffer{})
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	if opts.mustChangePassword {
		t.Fatal("accounts are forced to change their password without being asked to")
	}
	opts, code = parse([]string{"-email", "head@example.test", "-must-change-password"}, &bytes.Buffer{})
	if code != 0 || !opts.mustChangePassword {
		t.Fatalf("flag ignored: exit %d, set %t", code, opts.mustChangePassword)
	}
}
