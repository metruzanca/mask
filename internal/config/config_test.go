package config

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestSaveLoadRoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "mask", "config.toml")

	cfg := &Config{}
	cfg.Set("personal", Mask{
		GitName:  "metru.dev",
		GitEmail: "metru@zanca.dev",
		SSHKey:   "~/.ssh/id_ed25519",
		Env:      map[string]string{"GITHUB_TOKEN": "ghp_x", "AWS_PROFILE": "personal"},
	})
	cfg.Set("work", Mask{
		GitName:  "Metru Zanca",
		GitEmail: "metru@zanca.dev",
		SSHKey:   "~/.ssh/id_ed25519_terminal_shop",
		GHUser:   "octocat",
	})

	if err := cfg.SaveFile(path); err != nil {
		t.Fatalf("SaveFile: %v", err)
	}

	got, err := LoadFile(path)
	if err != nil {
		t.Fatalf("LoadFile: %v", err)
	}
	if len(got.Masks) != 2 {
		t.Fatalf("got %d masks, want 2", len(got.Masks))
	}
	p, ok := got.Get("personal")
	if !ok {
		t.Fatal("personal missing")
	}
	if p.GitName != "metru.dev" || p.GitEmail != "metru@zanca.dev" {
		t.Errorf("identity mismatch: %+v", p)
	}
	if p.Env["AWS_PROFILE"] != "personal" {
		t.Errorf("env mismatch: %+v", p.Env)
	}
	if names := got.Names(); names[0] != "personal" || names[1] != "work" {
		t.Errorf("Names not sorted: %v", names)
	}
	w, _ := got.Get("work")
	if w.GHUser != "octocat" {
		t.Errorf("gh_user round trip = %q, want octocat", w.GHUser)
	}
}

func TestDefaultRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	cfg := &Config{}
	cfg.Default = &Mask{GitName: "Sam", GitEmail: "sam@example.com"}
	cfg.Set("work", Mask{GitName: "Work"})
	if err := cfg.SaveFile(path); err != nil {
		t.Fatal(err)
	}
	got, err := LoadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	m, ok := got.DefaultMask()
	if !ok {
		t.Fatal("default missing after round trip")
	}
	if m.GitName != "Sam" || m.GitEmail != "sam@example.com" {
		t.Errorf("default mismatch: %+v", m)
	}
}

func TestDefaultMissing(t *testing.T) {
	cfg := &Config{}
	if _, ok := cfg.DefaultMask(); ok {
		t.Error("empty config should have no default")
	}
}

func TestLoadMissing(t *testing.T) {
	_, err := LoadFile(filepath.Join(t.TempDir(), "nope.toml"))
	if !errors.Is(err, ErrNotExist) {
		t.Fatalf("want ErrNotExist, got %v", err)
	}
}

func TestSavePermissions(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	cfg := &Config{}
	cfg.Set("x", Mask{GitName: "X"})
	if err := cfg.SaveFile(path); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Errorf("file perm = %o, want 600", perm)
	}
}

func TestExpandPath(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skip("no home dir")
	}
	cases := map[string]string{
		"~/.ssh/id_ed25519": filepath.Join(home, ".ssh/id_ed25519"),
		"~":                 home,
		"/absolute/path":    "/absolute/path",
		"relative/path":     "relative/path",
	}
	for in, want := range cases {
		if got := ExpandPath(in); got != want {
			t.Errorf("ExpandPath(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestAutomaticDefaultsOn(t *testing.T) {
	cfg := &Config{}
	if !cfg.Automatic() {
		t.Error("automatic should default to true when unset")
	}
	cfg.SetAutomatic(false)
	if cfg.Automatic() {
		t.Error("automatic should honor explicit false")
	}
	cfg.SetAutomatic(true)
	if !cfg.Automatic() {
		t.Error("automatic should honor explicit true")
	}
}

func TestSettingsRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	cfg := &Config{}
	cfg.SetAutomatic(false)
	cfg.SetNotify(false)
	cfg.Set("work", Mask{GitName: "W"})
	if err := cfg.SaveFile(path); err != nil {
		t.Fatal(err)
	}
	got, err := LoadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if got.Automatic() {
		t.Error("automatic=false did not persist")
	}
	if got.Notify() {
		t.Error("notify=false did not persist")
	}
}

func TestNotifyDefaultsOn(t *testing.T) {
	cfg := &Config{}
	if !cfg.Notify() {
		t.Error("notify should default to true when unset")
	}
	cfg.SetNotify(false)
	if cfg.Notify() {
		t.Error("notify should honor explicit false")
	}
	cfg.SetNotify(true)
	if !cfg.Notify() {
		t.Error("notify should honor explicit true")
	}
}

func TestPathHonorsXDG(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", "/tmp/xdg-test")
	got, err := Path()
	if err != nil {
		t.Fatal(err)
	}
	if got != "/tmp/xdg-test/mask/config.toml" {
		t.Errorf("Path() = %q", got)
	}
}
