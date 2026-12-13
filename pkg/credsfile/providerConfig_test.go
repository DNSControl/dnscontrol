package credsfile

import (
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"
)

// defaults are the entries LoadProviderConfigs adds when they are missing.
var defaults = map[string]map[string]string{
	"none": {"TYPE": "NONE"},
	"bind": {"TYPE": "BIND"},
}

// writeFile writes content to name in a new temp dir and returns its path.
func writeFile(t *testing.T, name, content string, perm os.FileMode) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, []byte(content), perm); err != nil {
		t.Fatal(err)
	}
	return p
}

func load(t *testing.T, fname string) map[string]map[string]string {
	t.Helper()
	got, err := LoadProviderConfigs(fname)
	if err != nil {
		t.Fatalf("LoadProviderConfigs(%q) error: %v", fname, err)
	}
	return got
}

func TestLoadProviderConfigs_MissingFile(t *testing.T) {
	got := load(t, filepath.Join(t.TempDir(), "creds.json"))
	if !reflect.DeepEqual(got, defaults) {
		t.Errorf("got %v, want %v", got, defaults)
	}
}

func TestLoadProviderConfigs_EmptyFile(t *testing.T) {
	for name, content := range map[string]string{
		"empty":      "",
		"whitespace": " \n\t\n",
	} {
		t.Run(name, func(t *testing.T) {
			got := load(t, writeFile(t, "creds.json", content, 0o600))
			if !reflect.DeepEqual(got, defaults) {
				t.Errorf("got %v, want %v", got, defaults)
			}
		})
	}
}

func TestLoadProviderConfigs_CommentsAndTrailingCommas(t *testing.T) {
	const content = `{
  // a comment
  "r53": {
    "TYPE": "ROUTE53",
    "KeyId": "abc", // trailing comma follows
  },
}`
	got := load(t, writeFile(t, "creds.json", content, 0o600))
	want := map[string]map[string]string{
		"r53":  {"TYPE": "ROUTE53", "KeyId": "abc"},
		"none": defaults["none"],
		"bind": defaults["bind"],
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestLoadProviderConfigs_EnvVars(t *testing.T) {
	t.Setenv("CREDSFILE_TEST_TOKEN", "s3cr3t")
	t.Setenv("CREDSFILE_TEST_UNSET", "")
	if err := os.Unsetenv("CREDSFILE_TEST_UNSET"); err != nil {
		t.Fatal(err)
	}
	const content = `{"cf": {
  "TYPE": "CLOUDFLAREAPI",
  "apitoken": "$CREDSFILE_TEST_TOKEN",
  "missing": "$CREDSFILE_TEST_UNSET",
  "literal": "not$avar"
}}`
	got := load(t, writeFile(t, "creds.json", content, 0o600))
	want := map[string]string{
		"TYPE":     "CLOUDFLAREAPI",
		"apitoken": "s3cr3t",
		"missing":  "",
		"literal":  "not$avar",
	}
	if !reflect.DeepEqual(got["cf"], want) {
		t.Errorf("got %v, want %v", got["cf"], want)
	}
}

func TestLoadProviderConfigs_KeepsExistingDefaults(t *testing.T) {
	const content = `{
  "none": {"TYPE": "CLOUDFLAREAPI"},
  "bind": {"TYPE": "BIND", "directory": "zones"}
}`
	got := load(t, writeFile(t, "creds.json", content, 0o600))
	want := map[string]map[string]string{
		"none": {"TYPE": "CLOUDFLAREAPI"},
		"bind": {"TYPE": "BIND", "directory": "zones"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestLoadProviderConfigs_Errors(t *testing.T) {
	tests := map[string]string{
		"malformed json":  `{"a": `,
		"wrong shape":     `{"a": "not an object"}`,
		"top-level array": `[]`,
	}
	for name, content := range tests {
		t.Run(name, func(t *testing.T) {
			if _, err := LoadProviderConfigs(writeFile(t, "creds.json", content, 0o600)); err == nil {
				t.Error("returned no error")
			}
		})
	}
}

func TestLoadProviderConfigs_UnreadableFile(t *testing.T) {
	// A directory exists but cannot be read as a file.
	if _, err := LoadProviderConfigs(t.TempDir()); err == nil {
		t.Error("returned no error")
	}
}

func TestLoadProviderConfigs_Executable(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("needs a POSIX shell script")
	}
	const script = "#!/bin/sh\necho '{\"gen\": {\"TYPE\": \"NONE\", \"arg\": \"'\"$1\"'\"}}'\n"
	exe := writeFile(t, "creds.sh", script, 0o755)
	wantGen := map[string]string{"TYPE": "NONE", "arg": "hello"}

	t.Run("detected by mode", func(t *testing.T) {
		got := load(t, exe)
		want := map[string]string{"TYPE": "NONE", "arg": ""}
		if !reflect.DeepEqual(got["gen"], want) {
			t.Errorf("got %v, want %v", got["gen"], want)
		}
	})

	t.Run("bang prefix with argument", func(t *testing.T) {
		got := load(t, "!"+exe+" hello")
		if !reflect.DeepEqual(got["gen"], wantGen) {
			t.Errorf("got %v, want %v", got["gen"], wantGen)
		}
	})

	t.Run("relative path in current directory", func(t *testing.T) {
		t.Chdir(filepath.Dir(exe))
		got := load(t, "!"+filepath.Base(exe)+" hello")
		if !reflect.DeepEqual(got["gen"], wantGen) {
			t.Errorf("got %v, want %v", got["gen"], wantGen)
		}
	})

	t.Run("failing command", func(t *testing.T) {
		bad := writeFile(t, "fail.sh", "#!/bin/sh\nexit 1\n", 0o755)
		if _, err := LoadProviderConfigs(bad); err == nil {
			t.Error("returned no error")
		}
	})

	t.Run("unbalanced quotes", func(t *testing.T) {
		if _, err := LoadProviderConfigs(`!` + exe + ` "unterminated`); err == nil {
			t.Error("returned no error")
		}
	})

	t.Run("executable .json is read, not run", func(t *testing.T) {
		// On WSL every file looks executable.
		p := writeFile(t, "creds.json", `{"x": {"TYPE": "NONE"}}`, 0o755)
		got := load(t, p)
		if !reflect.DeepEqual(got["x"], map[string]string{"TYPE": "NONE"}) {
			t.Errorf("got %v", got)
		}
	})
}
