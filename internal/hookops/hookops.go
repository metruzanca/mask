// Package hookops decides what the automatic directory hook should do when the
// shell changes directory. It is UI- and IO-free so the whole precedence matrix
// can be unit-tested: entering a repository applies its remembered mask, leaving
// one takes the mask off or returns to the default identity, and nested
// repositories resolve innermost-first.
package hookops

import (
	"fmt"

	"github.com/metruzanca/mask/internal/repo"
)

// Action is the environment change the hook should apply.
type Action int

const (
	// ActionNone leaves the current mask untouched.
	ActionNone Action = iota
	// ActionOff removes the current mask.
	ActionOff
	// ActionSwitch applies Mask.
	ActionSwitch
	// ActionDefault applies the default identity while leaving MASK_NAME unset.
	ActionDefault
)

// CacheKind is what mask remembers about a repository.
type CacheKind int

const (
	// CacheUnknown means the repo has no entry.
	CacheUnknown CacheKind = iota
	// CacheMask means the repo remembers a named mask.
	CacheMask
	// CacheNone means the repo was explicitly left without a mask.
	CacheNone
)

// Input is everything Decide needs to know.
type Input struct {
	// Automatic is the [settings] automatic toggle.
	Automatic bool
	// CurrentMask is $MASK_NAME in the calling shell.
	CurrentMask string
	// CurrentRepo is $MASK_REPO in the calling shell.
	CurrentRepo string
	// InRepo reports whether the shell is inside a repository.
	InRepo bool
	// Repo is the resolved repository when InRepo is true.
	Repo repo.Info
	// Cache describes what is remembered for Repo.
	Cache CacheKind
	// CachedMask is the remembered mask when Cache is CacheMask.
	CachedMask string
	// HasDefault reports whether a default identity is configured. It is
	// applied whenever no named mask is worn.
	HasDefault bool
	// DefaultApplied is $MASK_DEFAULT in the calling shell: true when the
	// default identity is already exported.
	DefaultApplied bool
	// MaskExists reports whether a mask name is still configured.
	MaskExists func(string) bool
}

// Decision is the outcome. RepoID is always the repo id the hook should carry
// in MASK_REPO (empty to unset), so the next transition can be detected even
// when the mask itself does not change.
type Decision struct {
	Action Action
	Mask   string
	RepoID string
	// Notice is shown to the user when a change happens.
	Notice string
	// Log is the line appended to the automatic-change log.
	Log string
	// Forget is true when the cached entry points at a mask that no longer
	// exists and should be dropped.
	Forget bool
}

// Decide computes the hook action.
func Decide(in Input) Decision {
	nowID := ""
	if in.InRepo {
		nowID = in.Repo.ID
	}
	d := Decision{RepoID: nowID}

	// The default identity is the baseline whenever no named mask is worn. It
	// is not a per-repo change, so it applies even when automatic mode is off.
	// A repo that automatic mode is about to mask is left to that switch.
	if in.HasDefault && !in.DefaultApplied && in.CurrentMask == "" && !switchPending(in) {
		d.Action = ActionDefault
		if in.Automatic && staleCache(in) {
			d.Forget = true
		}
		return d
	}

	if !in.Automatic {
		return d
	}
	if nowID == in.CurrentRepo {
		return d
	}

	suffix := ""
	if in.HasDefault {
		suffix = " (default identity)"
	}

	if !in.InRepo {
		if in.CurrentMask == "" {
			return d
		}
		d.Action = ActionOff
		d.Notice = fmt.Sprintf("left repo -> took off %q%s", in.CurrentMask, suffix)
		d.Log = d.Notice
		return d
	}

	root := in.Repo.Root
	switch in.Cache {
	case CacheNone:
		if in.CurrentMask == "" {
			return d
		}
		d.Action = ActionOff
		d.Notice = fmt.Sprintf("entered %s -> no mask here, took off %q%s", root, in.CurrentMask, suffix)
		d.Log = d.Notice
	case CacheMask:
		if in.MaskExists != nil && in.MaskExists(in.CachedMask) {
			if in.CachedMask == in.CurrentMask {
				return d
			}
			d.Action = ActionSwitch
			d.Mask = in.CachedMask
			d.Notice = fmt.Sprintf("entered %s -> wearing %q", root, in.CachedMask)
			d.Log = d.Notice
			return d
		}
		// Remembered mask was deleted from the config; degrade to unknown.
		d.Forget = true
		if in.CurrentMask == "" {
			return d
		}
		d.Action = ActionOff
		d.Notice = fmt.Sprintf("entered %s -> remembered mask %q no longer exists, took off %q%s", root, in.CachedMask, in.CurrentMask, suffix)
		d.Log = d.Notice
	default:
		if in.CurrentMask == "" {
			return d
		}
		d.Action = ActionOff
		d.Notice = fmt.Sprintf("entered %s -> no mask remembered, took off %q%s", root, in.CurrentMask, suffix)
		d.Log = d.Notice
	}
	return d
}

// switchPending reports whether automatic mode will apply a remembered mask on
// this transition, so the default identity must not preempt it.
func switchPending(in Input) bool {
	if !in.Automatic || !in.InRepo || in.Cache != CacheMask {
		return false
	}
	return in.MaskExists == nil || in.MaskExists(in.CachedMask)
}

// staleCache reports whether the repo remembers a mask that no longer exists.
func staleCache(in Input) bool {
	return in.Cache == CacheMask && in.MaskExists != nil && !in.MaskExists(in.CachedMask)
}
