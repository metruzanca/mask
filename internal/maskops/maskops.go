// Package maskops holds the decision logic behind the mask commands: building
// the environment payload for a mask, choosing the next mask on switch, and
// reporting what is currently worn. It is UI-free so it can be unit-tested.
package maskops

import (
	"fmt"
	"sort"
	"strconv"

	"github.com/metruzanca/mask/internal/config"
	"github.com/metruzanca/mask/internal/shellout"
)

// BuildPayload turns a mask into the environment payload emitted on switch.
// The SSH key path is expanded before use. Extra variables (such as a resolved
// GitHub token) are added unless the mask's own env table defines the same
// name, so an explicit user value always wins.
//
// An empty name means the default identity: MASK_NAME is left unset and
// MASK_LAST_NAME keeps its previous value, so `mask on` can restore the mask
// that was taken off. Empty fields are omitted rather than exported as empty
// strings, which lets git fall back to its own config for the missing piece.
func BuildPayload(name string, m config.Mask, extra map[string]string) shellout.Payload {
	vars := make([]shellout.Assignment, 0, 12)
	if name != "" {
		vars = append(vars, shellout.Assignment{Name: shellout.LastMaskEnv, Value: name})
	}

	ssh := ""
	if m.SSHKey != "" {
		ssh = fmt.Sprintf("ssh -i %s -o IdentitiesOnly=yes", config.ExpandPath(m.SSHKey))
	}

	if m.GitName != "" {
		vars = append(vars,
			shellout.Assignment{Name: "GIT_AUTHOR_NAME", Value: m.GitName},
			shellout.Assignment{Name: "GIT_COMMITTER_NAME", Value: m.GitName},
		)
	}
	if m.GitEmail != "" {
		vars = append(vars,
			shellout.Assignment{Name: "GIT_AUTHOR_EMAIL", Value: m.GitEmail},
			shellout.Assignment{Name: "GIT_COMMITTER_EMAIL", Value: m.GitEmail},
		)
	}
	if ssh != "" {
		vars = append(vars, shellout.Assignment{Name: "GIT_SSH_COMMAND", Value: ssh})
	}

	// GIT_CONFIG_* entries mirror the exported variables at git's runtime
	// config layer. The count must match exactly, so entries are built rather
	// than emitted unconditionally.
	var gitOptions []struct{ key, value string }
	if m.GitName != "" {
		gitOptions = append(gitOptions, struct{ key, value string }{"user.name", m.GitName})
	}
	if m.GitEmail != "" {
		gitOptions = append(gitOptions, struct{ key, value string }{"user.email", m.GitEmail})
	}
	if ssh != "" {
		gitOptions = append(gitOptions, struct{ key, value string }{"core.sshCommand", ssh})
	}
	if len(gitOptions) > 0 {
		vars = append(vars, shellout.Assignment{Name: "GIT_CONFIG_COUNT", Value: strconv.Itoa(len(gitOptions))})
		for i, opt := range gitOptions {
			vars = append(vars,
				shellout.Assignment{Name: fmt.Sprintf("GIT_CONFIG_KEY_%d", i), Value: opt.key},
				shellout.Assignment{Name: fmt.Sprintf("GIT_CONFIG_VALUE_%d", i), Value: opt.value},
			)
		}
	}

	combined := make(map[string]string, len(m.Env)+len(extra))
	for k, v := range m.Env {
		combined[k] = v
	}
	for k, v := range extra {
		if _, ok := combined[k]; !ok {
			combined[k] = v
		}
	}

	userNames := make([]string, 0, len(combined))
	for _, k := range sortedKeys(combined) {
		userNames = append(userNames, k)
		vars = append(vars, shellout.Assignment{Name: k, Value: combined[k]})
	}

	return shellout.Payload{Name: name, Vars: vars, UserEnvNames: userNames}
}

// BuildDefaultPayload is the payload for the default identity, worn when no
// named mask is active. Like a normal mask it exports the identity and env, but
// it leaves MASK_NAME unset, keeps the last-mask name for `mask on`, and marks
// MASK_DEFAULT so the directory hook does not reapply it.
func BuildDefaultPayload(m config.Mask, extra map[string]string) shellout.Payload {
	p := BuildPayload("", m, extra)
	p.Vars = append(p.Vars, shellout.Assignment{Name: shellout.DefaultEnv, Value: "1"})
	return p
}

// OffPayload is the payload that clears the mask.
func OffPayload() shellout.Payload {
	return shellout.Payload{}
}

// SelectResult is the outcome of choosing a target mask.
type SelectResult struct {
	Name string
	// NeedUI is true when the caller must show an interactive dropdown
	// (three or more masks) because no target could be chosen in code.
	NeedUI bool
}

// Select chooses which mask `mask switch` should wear. With zero or one masks
// the answer is fixed; with two it toggles away from current; with three or
// more it reports NeedUI so the caller can show a dropdown.
func Select(cfg *config.Config, current, requested string) (SelectResult, error) {
	names := cfg.Names()
	if len(names) == 0 {
		return SelectResult{}, fmt.Errorf("no masks defined; run `mask create` first")
	}

	if requested != "" {
		if _, ok := cfg.Get(requested); !ok {
			return SelectResult{}, fmt.Errorf("unknown mask %q", requested)
		}
		return SelectResult{Name: requested}, nil
	}

	switch len(names) {
	case 1:
		return SelectResult{Name: names[0]}, nil
	case 2:
		for _, n := range names {
			if n != current {
				return SelectResult{Name: n}, nil
			}
		}
		return SelectResult{Name: names[0]}, nil
	default:
		return SelectResult{NeedUI: true}, nil
	}
}

// RestoreTarget chooses the mask `mask on` should wear. A repo's remembered
// mask wins inside that repo; otherwise the last mask worn in this shell is
// restored. Unset or no-longer-configured names are skipped.
func RestoreTarget(cfg *config.Config, last, repoMask string) (string, error) {
	for _, name := range []string{repoMask, last} {
		if name == "" {
			continue
		}
		if _, ok := cfg.Get(name); ok {
			return name, nil
		}
	}
	return "", fmt.Errorf("no mask to restore; run `mask switch` first")
}

// Report is what `mask` prints about the current shell.
type Report struct {
	Worn     bool
	Name     string
	GitName  string
	GitEmail string
	// Default is true when no named mask is worn but the default identity is
	// applied to the shell.
	Default bool
}

// Describe builds the report for the given shell environment.
func Describe(current, gitName, gitEmail string) Report {
	return Report{
		Worn:     current != "",
		Name:     current,
		GitName:  gitName,
		GitEmail: gitEmail,
	}
}

// RenderReport formats a report for humans.
func RenderReport(r Report) string {
	if !r.Worn {
		out := "No mask worn.\n"
		if r.Default {
			out = "No mask worn (default identity).\n"
		}
		if r.GitName != "" || r.GitEmail != "" {
			out += fmt.Sprintf("Git identity: %s <%s>\n", r.GitName, r.GitEmail)
		}
		out += "Run `mask switch` to put one on.\n"
		return out
	}
	out := fmt.Sprintf("Wearing mask: %s\n", r.Name)
	if r.GitName != "" || r.GitEmail != "" {
		out += fmt.Sprintf("Git identity: %s <%s>\n", r.GitName, r.GitEmail)
	} else {
		out += "Git identity: (unknown)\n"
	}
	return out
}

func sortedKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// FormatEnvPreview is a helper for tests and listings: a stable "KEY=VALUE"
// rendering of a mask's user env vars.
func FormatEnvPreview(m config.Mask) []string {
	if len(m.Env) == 0 {
		return nil
	}
	out := make([]string, 0, len(m.Env))
	for _, k := range sortedKeys(m.Env) {
		out = append(out, k+"="+m.Env[k])
	}
	return out
}
