package cmd

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/metruzanca/mask/internal/config"
)

func runMask(t *testing.T, args ...string) (string, string, error) {
	t.Helper()
	root := newRoot()
	root.SetArgs(args)
	var stdout, stderr bytes.Buffer
	root.SetOut(&stdout)
	root.SetErr(&stderr)
	err := root.Execute()
	return stdout.String(), stderr.String(), err
}

func writeTestConfig(t *testing.T) {
	t.Helper()
	writeTestConfigWith(t, nil)
}

// writeTestConfigWith writes the standard two-mask config after applying tweak
// to the settings, if given.
func writeTestConfigWith(t *testing.T, tweak func(*config.Config)) {
	t.Helper()
	cfg := &config.Config{}
	cfg.Set("personal", config.Mask{GitName: "Personal", GitEmail: "personal@example.com"})
	cfg.Set("work", config.Mask{GitName: "Work", GitEmail: "work@example.com"})
	if tweak != nil {
		tweak(cfg)
	}
	if err := cfg.Save(); err != nil {
		t.Fatalf("save config: %v", err)
	}
}

func TestSwitchReportsWornMask(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("MASK_NAME", "")
	t.Setenv("MASK_REPO", "")
	t.Chdir(t.TempDir())
	writeTestConfig(t)

	stdout, stderr, err := runMask(t, "--shell=fish", "switch", "work")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stderr, `mask: wearing "work"`) {
		t.Errorf("stderr = %q, want switch notice", stderr)
	}
	if !strings.Contains(stdout, "set -gx MASK_NAME 'work'") {
		t.Errorf("stdout = %q, want shell code", stdout)
	}
}

func TestSwitchReportsRepo(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("MASK_NAME", "")
	t.Setenv("MASK_REPO", "")
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	writeTestConfig(t)

	_, stderr, err := runMask(t, "--shell=fish", "switch", "work")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stderr, `mask: wearing "work" in `) {
		t.Errorf("stderr = %q, want repo in switch notice", stderr)
	}
}

func TestOffReportsRemovedMask(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("MASK_NAME", "work")
	t.Setenv("MASK_REPO", "")
	t.Chdir(t.TempDir())
	writeTestConfig(t)

	stdout, stderr, err := runMask(t, "--shell=fish", "off")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stderr, `mask: took off "work"`) {
		t.Errorf("stderr = %q, want off notice", stderr)
	}
	if !strings.Contains(stdout, "set -e MASK_NAME") {
		t.Errorf("stdout = %q, want shell code", stdout)
	}
}

func TestOffSilentWhenUnmasked(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("MASK_NAME", "")
	t.Setenv("MASK_REPO", "")
	t.Chdir(t.TempDir())
	writeTestConfig(t)

	_, stderr, err := runMask(t, "--shell=fish", "off")
	if err != nil {
		t.Fatal(err)
	}
	if stderr != "" {
		t.Errorf("stderr = %q, want no notice when unmasked", stderr)
	}
}

func TestSwitchQuietWhenNotifyOff(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("MASK_NAME", "")
	t.Setenv("MASK_REPO", "")
	t.Chdir(t.TempDir())
	writeTestConfigWith(t, func(cfg *config.Config) { cfg.SetNotify(false) })

	stdout, stderr, err := runMask(t, "--shell=fish", "switch", "work")
	if err != nil {
		t.Fatal(err)
	}
	if stderr != "" {
		t.Errorf("stderr = %q, want no notice when notify is off", stderr)
	}
	if !strings.Contains(stdout, "set -gx MASK_NAME 'work'") {
		t.Errorf("stdout = %q, want shell code", stdout)
	}
}

func TestOffQuietWhenNotifyOff(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("MASK_NAME", "work")
	t.Setenv("MASK_REPO", "")
	t.Chdir(t.TempDir())
	writeTestConfigWith(t, func(cfg *config.Config) { cfg.SetNotify(false) })

	stdout, stderr, err := runMask(t, "--shell=fish", "off")
	if err != nil {
		t.Fatal(err)
	}
	if stderr != "" {
		t.Errorf("stderr = %q, want no notice when notify is off", stderr)
	}
	if !strings.Contains(stdout, "set -e MASK_NAME") {
		t.Errorf("stdout = %q, want shell code", stdout)
	}
}

func TestHookQuietWhenNotifyOff(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("MASK_NAME", "work")
	t.Setenv("MASK_REPO", "")
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	writeTestConfigWith(t, func(cfg *config.Config) { cfg.SetNotify(false) })

	stdout, stderr, err := runMask(t, "--shell=fish", "_hook")
	if err != nil {
		t.Fatal(err)
	}
	if stderr != "" {
		t.Errorf("stderr = %q, want no notice when notify is off", stderr)
	}
	if !strings.Contains(stdout, "set -e MASK_NAME") {
		t.Errorf("stdout = %q, want shell code", stdout)
	}
}

func stubGH(t *testing.T, token string, err error) *string {
	t.Helper()
	var called string
	orig := ghToken
	ghToken = func(user string) (string, error) {
		called = user
		return token, err
	}
	t.Cleanup(func() { ghToken = orig })
	return &called
}

func withGHUser(cfg *config.Config, name, user string) {
	m, _ := cfg.Get(name)
	m.GHUser = user
	cfg.Set(name, m)
}

func TestSwitchExportsGHTokenForGHUser(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("MASK_NAME", "")
	t.Setenv("MASK_REPO", "")
	t.Chdir(t.TempDir())
	writeTestConfigWith(t, func(cfg *config.Config) { withGHUser(cfg, "work", "octocat") })
	called := stubGH(t, "gho_test", nil)

	stdout, stderr, err := runMask(t, "--shell=fish", "switch", "work")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(stderr, "gh token") {
		t.Errorf("stderr = %q, want no gh warning on success", stderr)
	}
	if *called != "octocat" {
		t.Errorf("ghUser lookup = %q, want octocat", *called)
	}
	if !strings.Contains(stdout, "set -gx GH_TOKEN 'gho_test'") {
		t.Errorf("stdout = %q, want GH_TOKEN export", stdout)
	}
	if !strings.Contains(stdout, "MASK_ENV_MASK 'GH_TOKEN'") {
		t.Errorf("stdout = %q, want GH_TOKEN tracked for unset", stdout)
	}
}

func TestSwitchWithoutGHUserDoesNotCallGH(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("MASK_NAME", "")
	t.Setenv("MASK_REPO", "")
	t.Chdir(t.TempDir())
	writeTestConfig(t)
	called := stubGH(t, "gho_test", nil)

	stdout, _, err := runMask(t, "--shell=fish", "switch", "work")
	if err != nil {
		t.Fatal(err)
	}
	if *called != "" {
		t.Errorf("gh token looked up for %q, want no lookup without gh_user", *called)
	}
	if strings.Contains(stdout, "GH_TOKEN") {
		t.Errorf("stdout = %q, want no GH_TOKEN without gh_user", stdout)
	}
}

func TestSwitchWarnsWhenGHTokenUnavailable(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("MASK_NAME", "")
	t.Setenv("MASK_REPO", "")
	t.Chdir(t.TempDir())
	writeTestConfigWith(t, func(cfg *config.Config) { withGHUser(cfg, "work", "octocat") })
	stubGH(t, "", errors.New("not logged in"))

	stdout, stderr, err := runMask(t, "--shell=fish", "switch", "work")
	if err != nil {
		t.Fatalf("switch must still succeed: %v", err)
	}
	if !strings.Contains(stderr, `could not get a gh token for "octocat"`) {
		t.Errorf("stderr = %q, want gh warning", stderr)
	}
	if strings.Contains(stdout, "GH_TOKEN") {
		t.Errorf("stdout = %q, want no GH_TOKEN when lookup fails", stdout)
	}
	if !strings.Contains(stdout, "set -gx MASK_NAME 'work'") {
		t.Errorf("stdout = %q, want the mask applied anyway", stdout)
	}
}

func TestSwitchKeepsExplicitGHTokenEnv(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("MASK_NAME", "")
	t.Setenv("MASK_REPO", "")
	t.Chdir(t.TempDir())
	writeTestConfigWith(t, func(cfg *config.Config) {
		withGHUser(cfg, "work", "octocat")
		m, _ := cfg.Get("work")
		m.Env = map[string]string{"GH_TOKEN": "explicit"}
		cfg.Set("work", m)
	})
	called := stubGH(t, "resolved", nil)

	stdout, stderr, err := runMask(t, "--shell=fish", "switch", "work")
	if err != nil {
		t.Fatal(err)
	}
	if *called != "" {
		t.Errorf("gh token looked up for %q, want explicit env to win", *called)
	}
	if strings.Contains(stderr, "gh token") {
		t.Errorf("stderr = %q, want no gh warning", stderr)
	}
	if !strings.Contains(stdout, "set -gx GH_TOKEN 'explicit'") {
		t.Errorf("stdout = %q, want explicit token", stdout)
	}
}

func TestConfigCreatesFileAndSetsNotify(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())

	stdout, stderr, err := runMask(t, "config", "setting.notify", "false")
	if err != nil {
		t.Fatal(err)
	}
	if stdout != "" {
		t.Errorf("stdout = %q, want empty on set", stdout)
	}
	if !strings.Contains(stderr, "setting.notify = false") {
		t.Errorf("stderr = %q, want confirmation", stderr)
	}

	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("load generated config: %v", err)
	}
	if cfg.Notify() {
		t.Error("setting.notify=false did not persist")
	}
}

func TestConfigShowsAllSettings(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	writeTestConfigWith(t, func(cfg *config.Config) { cfg.SetNotify(false) })

	stdout, _, err := runMask(t, "config")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"setting.automatic = true", "setting.notify = false"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("stdout = %q, want %q", stdout, want)
		}
	}
}

func TestConfigShowsOneSetting(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	writeTestConfig(t)

	stdout, _, err := runMask(t, "config", "setting.automatic")
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(stdout) != "setting.automatic = true" {
		t.Errorf("stdout = %q, want automatic=true", stdout)
	}
}

func TestConfigRejectsUnknownSetting(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())

	_, _, err := runMask(t, "config", "setting.nope", "false")
	if err == nil {
		t.Fatal("want error for unknown setting")
	}
	if !strings.Contains(err.Error(), "unknown setting") {
		t.Errorf("err = %v, want unknown setting message", err)
	}
}

func TestConfigRejectsInvalidValue(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())

	_, _, err := runMask(t, "config", "setting.notify", "maybe")
	if err == nil {
		t.Fatal("want error for invalid value")
	}
	if !strings.Contains(err.Error(), "use true or false") {
		t.Errorf("err = %v, want value hint", err)
	}
}

func stubGitIdentity(t *testing.T, name, email string) {
	t.Helper()
	orig := gitIdentity
	gitIdentity = func() (string, string) { return name, email }
	t.Cleanup(func() { gitIdentity = orig })
}

func withDefault(cfg *config.Config, name, email string) {
	cfg.Default = &config.Mask{GitName: name, GitEmail: email}
}

func TestFirstRunGeneratesDefault(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	stubGitIdentity(t, "Sam", "sam@example.com")

	if _, _, err := runMask(t, "config", "setting.notify"); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("load generated config: %v", err)
	}
	m, ok := cfg.DefaultMask()
	if !ok {
		t.Fatal("generated config has no [default] profile")
	}
	if m.GitName != "Sam" || m.GitEmail != "sam@example.com" {
		t.Errorf("default = %+v, want the git identity", m)
	}
}

func TestFirstRunSkipsDefaultWithoutIdentity(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	stubGitIdentity(t, "", "")

	if _, _, err := runMask(t, "config", "setting.notify"); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("load generated config: %v", err)
	}
	if _, ok := cfg.DefaultMask(); ok {
		t.Error("no git identity should mean no [default] profile")
	}
}

func TestOffAppliesDefault(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("MASK_NAME", "work")
	t.Setenv("MASK_REPO", "")
	t.Setenv("MASK_DEFAULT", "")
	t.Chdir(t.TempDir())
	writeTestConfigWith(t, func(cfg *config.Config) {
		withDefault(cfg, "Default", "default@example.com")
	})

	stdout, stderr, err := runMask(t, "--shell=fish", "off")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stderr, `mask: took off "work"`) {
		t.Errorf("stderr = %q, want off notice", stderr)
	}
	for _, want := range []string{
		"set -e MASK_NAME",
		"set -gx GIT_AUTHOR_NAME 'Default'",
		"set -gx GIT_COMMITTER_EMAIL 'default@example.com'",
		"set -gx MASK_DEFAULT '1'",
	} {
		if !strings.Contains(stdout, want) {
			t.Errorf("stdout = %q, want %q", stdout, want)
		}
	}
	if strings.Contains(stdout, "set -gx MASK_NAME") {
		t.Errorf("stdout = %q, default must leave MASK_NAME unset", stdout)
	}
	if strings.Contains(stdout, "MASK_LAST_NAME") {
		t.Errorf("stdout = %q, default must preserve the last mask", stdout)
	}
}

func TestHookAppliesDefaultOnFreshShell(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("MASK_NAME", "")
	t.Setenv("MASK_REPO", "")
	t.Setenv("MASK_DEFAULT", "")
	t.Chdir(t.TempDir())
	writeTestConfigWith(t, func(cfg *config.Config) {
		withDefault(cfg, "Default", "default@example.com")
	})

	stdout, stderr, err := runMask(t, "--shell=fish", "_hook")
	if err != nil {
		t.Fatal(err)
	}
	if stderr != "" {
		t.Errorf("stderr = %q, want a silent baseline", stderr)
	}
	for _, want := range []string{
		"set -gx GIT_AUTHOR_NAME 'Default'",
		"set -gx MASK_DEFAULT '1'",
	} {
		if !strings.Contains(stdout, want) {
			t.Errorf("stdout = %q, want %q", stdout, want)
		}
	}
	if strings.Contains(stdout, "set -gx MASK_NAME") {
		t.Errorf("stdout = %q, default must leave MASK_NAME unset", stdout)
	}
}

func TestHookSkipsDefaultWhenAlreadyApplied(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("MASK_NAME", "")
	t.Setenv("MASK_REPO", "")
	t.Setenv("MASK_DEFAULT", "1")
	t.Chdir(t.TempDir())
	writeTestConfigWith(t, func(cfg *config.Config) {
		withDefault(cfg, "Default", "default@example.com")
	})

	stdout, _, err := runMask(t, "--shell=fish", "_hook")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(stdout, "GIT_AUTHOR_NAME") {
		t.Errorf("stdout = %q, default should not be reapplied", stdout)
	}
	if !strings.Contains(stdout, "repo marker only") {
		t.Errorf("stdout = %q, want a repo-only payload", stdout)
	}
}

func TestListShowsDefault(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("MASK_NAME", "")
	t.Setenv("MASK_DEFAULT", "1")
	writeTestConfigWith(t, func(cfg *config.Config) {
		withDefault(cfg, "Default", "default@example.com")
	})

	stdout, _, err := runMask(t, "list")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stdout, "* (default)") {
		t.Errorf("stdout = %q, want an active default row", stdout)
	}
	if !strings.Contains(stdout, "Default <default@example.com>") {
		t.Errorf("stdout = %q, want the default identity", stdout)
	}
	for _, name := range []string{"personal", "work"} {
		if !strings.Contains(stdout, name) {
			t.Errorf("stdout = %q, want mask %q", stdout, name)
		}
	}
}
