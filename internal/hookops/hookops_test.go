package hookops

import (
	"strings"
	"testing"

	"github.com/metruzanca/mask/internal/repo"
)

func base() Input {
	return Input{
		Automatic:   true,
		MaskExists:  func(string) bool { return true },
		InRepo:      true,
		Repo:        repo.Info{Root: "/r", GitDir: "/r/.git", ID: "id"},
		CurrentRepo: "old",
	}
}

func TestDisabledDoesNothing(t *testing.T) {
	in := base()
	in.Automatic = false
	if d := Decide(in); d.Action != ActionNone {
		t.Errorf("action = %v", d.Action)
	}
}

func TestSameRepoDoesNothing(t *testing.T) {
	in := base()
	in.CurrentRepo = "id"
	in.CurrentMask = ""
	in.Cache = CacheMask
	in.CachedMask = "work"
	if d := Decide(in); d.Action != ActionNone {
		t.Errorf("action = %v", d.Action)
	}
}

func TestEnterCachedSwitches(t *testing.T) {
	in := base()
	in.Cache = CacheMask
	in.CachedMask = "work"
	in.CurrentMask = "personal"
	d := Decide(in)
	if d.Action != ActionSwitch || d.Mask != "work" {
		t.Fatalf("got %+v", d)
	}
	if d.RepoID != "id" || d.Notice == "" || d.Log == "" {
		t.Errorf("missing repo/notice/log: %+v", d)
	}
	if !strings.Contains(d.Notice, `wearing "work"`) {
		t.Errorf("notice = %q, want mask name", d.Notice)
	}
}

func TestEnterCachedAlreadyWorn(t *testing.T) {
	in := base()
	in.Cache = CacheMask
	in.CachedMask = "work"
	in.CurrentMask = "work"
	if d := Decide(in); d.Action != ActionNone {
		t.Errorf("action = %v", d.Action)
	}
}

func TestEnterCachedNoneTurnsOff(t *testing.T) {
	in := base()
	in.Cache = CacheNone
	in.CurrentMask = "personal"
	d := Decide(in)
	if d.Action != ActionOff || d.RepoID != "id" {
		t.Fatalf("got %+v", d)
	}
	if !strings.Contains(d.Notice, `took off "personal"`) {
		t.Errorf("notice = %q, want removed mask name", d.Notice)
	}
}

func TestEnterCachedNoneAlreadyOff(t *testing.T) {
	in := base()
	in.Cache = CacheNone
	in.CurrentMask = ""
	if d := Decide(in); d.Action != ActionNone || d.RepoID != "id" {
		t.Errorf("got %+v", d)
	}
}

func TestEnterUncachedTurnsOff(t *testing.T) {
	in := base()
	in.CurrentMask = "personal"
	d := Decide(in)
	if d.Action != ActionOff || d.RepoID != "id" {
		t.Fatalf("got %+v", d)
	}
	if !strings.Contains(d.Notice, `took off "personal"`) {
		t.Errorf("notice = %q, want removed mask name", d.Notice)
	}
}

func TestEnterUncachedWithNoMaskDoesNothing(t *testing.T) {
	in := base()
	in.CurrentMask = ""
	if d := Decide(in); d.Action != ActionNone {
		t.Errorf("action = %v", d.Action)
	}
}

func TestEnterStaleCacheForgets(t *testing.T) {
	in := base()
	in.Cache = CacheMask
	in.CachedMask = "gone"
	in.MaskExists = func(string) bool { return false }
	in.CurrentMask = "personal"
	d := Decide(in)
	if d.Action != ActionOff || !d.Forget {
		t.Fatalf("got %+v", d)
	}
	if !strings.Contains(d.Notice, `"gone"`) || !strings.Contains(d.Notice, `took off "personal"`) {
		t.Errorf("notice = %q, want stale and removed mask names", d.Notice)
	}
}

func TestEnterStaleCacheWithNoMaskForgetsOnly(t *testing.T) {
	in := base()
	in.Cache = CacheMask
	in.CachedMask = "gone"
	in.MaskExists = func(string) bool { return false }
	in.CurrentMask = ""
	d := Decide(in)
	if d.Action != ActionNone || !d.Forget {
		t.Fatalf("got %+v", d)
	}
}

func TestLeaveRepoTurnsOff(t *testing.T) {
	in := base()
	in.InRepo = false
	in.Repo = repo.Info{}
	in.CurrentMask = "work"
	d := Decide(in)
	if d.Action != ActionOff || d.RepoID != "" {
		t.Fatalf("got %+v", d)
	}
	if !strings.Contains(d.Notice, `took off "work"`) {
		t.Errorf("notice = %q, want removed mask name", d.Notice)
	}
}

func TestLeaveRepoNoMaskDoesNothing(t *testing.T) {
	in := base()
	in.InRepo = false
	in.Repo = repo.Info{}
	in.CurrentMask = ""
	in.CurrentRepo = "id"
	if d := Decide(in); d.Action != ActionNone || d.RepoID != "" {
		t.Errorf("got %+v", d)
	}
}

func TestDefaultAppliesAtStartup(t *testing.T) {
	in := base()
	in.InRepo = false
	in.Repo = repo.Info{}
	in.CurrentRepo = ""
	in.CurrentMask = ""
	in.HasDefault = true
	d := Decide(in)
	if d.Action != ActionDefault {
		t.Fatalf("got %+v, want ActionDefault", d)
	}
	if d.Notice != "" || d.Log != "" {
		t.Errorf("default startup should be silent: %+v", d)
	}
}

func TestDefaultAppliesInUncachedRepo(t *testing.T) {
	in := base()
	in.CurrentRepo = ""
	in.CurrentMask = ""
	in.HasDefault = true
	d := Decide(in)
	if d.Action != ActionDefault || d.RepoID != "id" {
		t.Fatalf("got %+v, want default in the current repo", d)
	}
}

func TestDefaultDoesNotPreemptRememberedMask(t *testing.T) {
	in := base()
	in.CurrentRepo = ""
	in.CurrentMask = ""
	in.HasDefault = true
	in.Cache = CacheMask
	in.CachedMask = "work"
	d := Decide(in)
	if d.Action != ActionSwitch || d.Mask != "work" {
		t.Fatalf("got %+v, want the remembered mask", d)
	}
}

func TestDefaultAlreadyAppliedDoesNothing(t *testing.T) {
	in := base()
	in.InRepo = false
	in.Repo = repo.Info{}
	in.CurrentRepo = ""
	in.CurrentMask = ""
	in.HasDefault = true
	in.DefaultApplied = true
	if d := Decide(in); d.Action != ActionNone || d.RepoID != "" {
		t.Errorf("got %+v", d)
	}
}

func TestDefaultAppliesInManualMode(t *testing.T) {
	in := base()
	in.Automatic = false
	in.CurrentMask = ""
	in.HasDefault = true
	in.CurrentRepo = ""
	if d := Decide(in); d.Action != ActionDefault {
		t.Errorf("got %+v, want default even in manual mode", d)
	}
}

func TestDefaultManualModeLeavesCacheAlone(t *testing.T) {
	in := base()
	in.Automatic = false
	in.CurrentMask = ""
	in.HasDefault = true
	in.CurrentRepo = ""
	in.Cache = CacheMask
	in.CachedMask = "gone"
	in.MaskExists = func(string) bool { return false }
	d := Decide(in)
	if d.Action != ActionDefault || d.Forget {
		t.Errorf("got %+v, manual mode must not touch repo memory", d)
	}
}

func TestOffNoticeMentionsDefault(t *testing.T) {
	in := base()
	in.InRepo = false
	in.Repo = repo.Info{}
	in.CurrentMask = "work"
	in.HasDefault = true
	d := Decide(in)
	if d.Action != ActionOff {
		t.Fatalf("got %+v", d)
	}
	if !strings.Contains(d.Notice, "(default identity)") {
		t.Errorf("notice = %q, want default identity hint", d.Notice)
	}
}
