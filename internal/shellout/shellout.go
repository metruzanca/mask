// Package shellout renders the shell code that `mask switch`, `mask off`, and
// `mask on` emit on stdout. The user's shell function pipes that stdout into
// `source`, which is the only way a CLI can change its parent shell's
// environment.
//
// Everything is injected through the environment rather than written to
// ~/.gitconfig, which is often a read-only Nix/home-manager symlink. Git's
// GIT_CONFIG_* runtime config and GIT_SSH_COMMAND are verified to override
// global config for commits and pushes.
package shellout

import (
	"fmt"
	"sort"
	"strings"
)

// Shell is a supported shell family.
type Shell string

const (
	Fish Shell = "fish"
	Bash Shell = "bash"
	Zsh  Shell = "zsh"
)

// Supported returns the shell families the integration can generate.
func Supported() []Shell { return []Shell{Fish, Bash, Zsh} }

// Parse normalizes a shell argument (e.g. /bin/zsh, ZSH) to a Shell.
func Parse(s string) (Shell, bool) {
	n := strings.ToLower(strings.TrimSpace(s))
	n = strings.Trim(n, "/")
	if i := strings.LastIndexByte(n, '/'); i >= 0 {
		n = n[i+1:]
	}
	switch n {
	case "fish":
		return Fish, true
	case "bash", "sh":
		return Bash, true
	case "zsh":
		return Zsh, true
	}
	return "", false
}

// LastMaskEnv records the most recent mask in the shell, so `mask on` can put
// it back after `mask off`. It is deliberately not in managedVars: turning a
// mask off clears the worn name but keeps it for restore, even when the default
// identity takes over the environment.
const LastMaskEnv = "MASK_LAST_NAME"

// DefaultEnv marks that the default identity is applied while no named mask is
// worn. The directory hook uses it to avoid reapplying the default on every
// prompt; any real mask clears it.
const DefaultEnv = "MASK_DEFAULT"

// managedVars are the fixed environment variables mask owns. They are always
// cleared before a new mask is applied so no stale value leaks between masks.
var managedVars = []string{
	"MASK_NAME",
	"MASK_REPO",
	"MASK_ENV_MASK",
	DefaultEnv,
	"GIT_AUTHOR_NAME",
	"GIT_AUTHOR_EMAIL",
	"GIT_COMMITTER_NAME",
	"GIT_COMMITTER_EMAIL",
	"GIT_SSH_COMMAND",
	"GIT_CONFIG_COUNT",
	"GIT_CONFIG_KEY_0",
	"GIT_CONFIG_KEY_1",
	"GIT_CONFIG_KEY_2",
	"GIT_CONFIG_VALUE_0",
	"GIT_CONFIG_VALUE_1",
	"GIT_CONFIG_VALUE_2",
}

// Assignment is one environment variable to export.
type Assignment struct {
	Name  string
	Value string
}

// Payload describes the environment change to emit.
type Payload struct {
	// Name is the mask name written to MASK_NAME, or "" when no named mask is
	// worn: either the default identity or a full clear, depending on Vars.
	Name string
	// Repo is the canonical repository id written to MASK_REPO, or "" to
	// unset it. It is always emitted, even when the mask does not change, so
	// the directory hook can detect the next transition.
	Repo string
	// RepoOnly updates MASK_REPO and nothing else, without clearing the worn
	// mask. The directory hook uses it when only the repo changed while the
	// mask stayed the same.
	RepoOnly bool
	// Vars are the values to export for the mask (git identity, SSH command,
	// and the user's own env vars).
	Vars []Assignment
	// UserEnvNames are the user-defined variable names, tracked in
	// MASK_ENV_MASK so the next switch can unset them.
	UserEnvNames []string
}

// Render returns shell code that unsets the previous mask's variables and
// applies p. The output is deterministic for a given payload.
func Render(shell Shell, p Payload) (string, error) {
	switch shell {
	case Fish:
		return fishPayload(p), nil
	case Bash, Zsh:
		return shPayload(p), nil
	}
	return "", fmt.Errorf("unsupported shell %q", shell)
}

// Init returns the wrapper function that must be installed once, e.g. via
// `mask init fish | source`. It makes `mask switch` and `mask off` source the
// binary's stdout, while every other subcommand runs untouched. The wrapper
// tells the binary which shell it is, because $SHELL names the login shell,
// not necessarily the shell currently running.
func Init(shell Shell) (string, error) {
	switch shell {
	case Fish:
		return fishInit, nil
	case Bash:
		return shInit(string(shell)), nil
	case Zsh:
		return zshInit(string(shell)), nil
	}
	return "", fmt.Errorf("unsupported shell %q", shell)
}

// ConfigPath returns the shell's startup file, for setup instructions.
func ConfigPath(shell Shell) string {
	switch shell {
	case Fish:
		return "~/.config/fish/config.fish"
	case Zsh:
		return "~/.zshrc"
	default:
		return "~/.bashrc"
	}
}

// SetupCommand returns the line a user appends to their shell config to load
// the wrapper on startup.
func SetupCommand(shell Shell) string {
	switch shell {
	case Fish:
		return "mask init fish | source"
	case Zsh:
		return `eval "$(mask init zsh)"`
	default:
		return `eval "$(mask init bash)"`
	}
}

// DetectShell guesses the caller's shell from the SHELL env var, returning ""
// when it cannot tell. The lookup is injected so tests stay hermetic.
func DetectShell(env func(string) string) (Shell, bool) {
	base := env("SHELL")
	if i := strings.LastIndexByte(base, '/'); i >= 0 {
		base = base[i+1:]
	}
	switch {
	case strings.Contains(base, "fish"):
		return Fish, true
	case strings.Contains(base, "zsh"):
		return Zsh, true
	case strings.Contains(base, "bash"), base == "sh":
		return Bash, true
	}
	switch {
	case env("ZSH_VERSION") != "":
		return Zsh, true
	case env("BASH_VERSION") != "":
		return Bash, true
	}
	return "", false
}

const fishInit = `# mask init fish (generated, do not edit)
function mask
    switch "$argv[1]"
        case switch off on
            command mask --shell=fish $argv | source
        case '*'
            command mask $argv
    end
end
function __mask_hook --on-variable PWD
    command mask --shell=fish _hook | source
end
__mask_hook
`

func shInit(shell string) string {
	return `# mask init ` + shell + ` (generated, do not edit)
mask() {
    case "$1" in
        switch|off|on) eval "$(command mask --shell=` + shell + ` "$@")" ;;
        *) command mask "$@" ;;
    esac
}
__mask_hook() {
    [ "${MASK_LAST_PWD:-}" = "$PWD" ] && return
    MASK_LAST_PWD="$PWD"
    eval "$(command mask --shell=` + shell + ` _hook)"
}
__mask_install_hook() {
    local _mask_cmd
    if [[ "$(declare -p PROMPT_COMMAND 2>/dev/null)" == "declare -a"* ]]; then
        for _mask_cmd in "${PROMPT_COMMAND[@]}"; do
            [ "$_mask_cmd" = "__mask_hook" ] && return
        done
        PROMPT_COMMAND+=(__mask_hook)
        return
    fi
    case "${PROMPT_COMMAND:-}" in
        *__mask_hook*) ;;
        *) PROMPT_COMMAND="__mask_hook${PROMPT_COMMAND:+; $PROMPT_COMMAND}" ;;
    esac
}
__mask_install_hook
__mask_hook
`
}

func zshInit(shell string) string {
	return `# mask init ` + shell + ` (generated, do not edit)
mask() {
    case "$1" in
        switch|off|on) eval "$(command mask --shell=` + shell + ` "$@")" ;;
        *) command mask "$@" ;;
    esac
}
__mask_hook() {
    MASK_LAST_PWD="$PWD"
    eval "$(command mask --shell=` + shell + ` _hook)"
}
autoload -Uz add-zsh-hook
add-zsh-hook chpwd __mask_hook
__mask_hook
`
}

func fishPayload(p Payload) string {
	var b strings.Builder
	if p.RepoOnly {
		b.WriteString("# mask: repo marker only\n")
		if p.Repo != "" {
			fmt.Fprintf(&b, "set -gx MASK_REPO %s\n", fishQuote(p.Repo))
		} else {
			b.WriteString("set -e MASK_REPO\n")
		}
		return b.String()
	}
	b.WriteString("# mask: clear previous environment\n")
	b.WriteString("if set -q MASK_ENV_MASK\n")
	b.WriteString("    for _mask_v in $MASK_ENV_MASK\n")
	b.WriteString("        set -e $_mask_v\n")
	b.WriteString("    end\n")
	b.WriteString("end\n")
	b.WriteString("set -e _mask_v\n")
	for _, name := range managedVars {
		fmt.Fprintf(&b, "set -e %s\n", name)
	}
	b.WriteString("# mask: apply environment\n")
	if p.Name != "" {
		fmt.Fprintf(&b, "set -gx MASK_NAME %s\n", fishQuote(p.Name))
	}
	if p.Repo != "" {
		fmt.Fprintf(&b, "set -gx MASK_REPO %s\n", fishQuote(p.Repo))
	}
	for _, a := range p.Vars {
		fmt.Fprintf(&b, "set -gx %s %s\n", a.Name, fishQuote(a.Value))
	}
	if len(p.UserEnvNames) > 0 {
		names := append([]string(nil), p.UserEnvNames...)
		sort.Strings(names)
		quoted := make([]string, len(names))
		for i, n := range names {
			quoted[i] = fishQuote(n)
		}
		fmt.Fprintf(&b, "set -gx MASK_ENV_MASK %s\n", strings.Join(quoted, " "))
	}
	return b.String()
}

func shPayload(p Payload) string {
	var b strings.Builder
	if p.RepoOnly {
		b.WriteString("# mask: repo marker only\n")
		if p.Repo != "" {
			fmt.Fprintf(&b, "export MASK_REPO=%s\n", shQuote(p.Repo))
		} else {
			b.WriteString("unset MASK_REPO\n")
		}
		return b.String()
	}
	b.WriteString("# mask: clear previous environment\n")
	b.WriteString(`if [ -n "${MASK_ENV_MASK:-}" ]; then` + "\n")
	b.WriteString("    for _mask_v in $MASK_ENV_MASK; do unset \"$_mask_v\"; done\n")
	b.WriteString("fi\n")
	b.WriteString("unset _mask_v\n")
	for _, name := range managedVars {
		fmt.Fprintf(&b, "unset %s\n", name)
	}
	b.WriteString("# mask: apply environment\n")
	if p.Name != "" {
		fmt.Fprintf(&b, "export MASK_NAME=%s\n", shQuote(p.Name))
	}
	if p.Repo != "" {
		fmt.Fprintf(&b, "export MASK_REPO=%s\n", shQuote(p.Repo))
	}
	for _, a := range p.Vars {
		fmt.Fprintf(&b, "export %s=%s\n", a.Name, shQuote(a.Value))
	}
	if len(p.UserEnvNames) > 0 {
		names := append([]string(nil), p.UserEnvNames...)
		sort.Strings(names)
		fmt.Fprintf(&b, "export MASK_ENV_MASK=%s\n", shQuote(strings.Join(names, " ")))
	}
	return b.String()
}

// fishQuote wraps s so fish reads it literally. In single quotes fish only
// treats \ and ' specially, escaping both matches `string escape` output.
func fishQuote(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `'`, `\'`)
	return "'" + s + "'"
}

// shQuote wraps s in POSIX single quotes, escaping embedded quotes.
func shQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
