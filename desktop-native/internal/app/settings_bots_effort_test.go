package app

import (
	"maps"
	"slices"
	"testing"

	"github.com/yetone/alma/desktop-native/internal/api"
	"github.com/yetone/alma/desktop-native/internal/i18n"
)

func TestBotEffortOptions(t *testing.T) {
	a := &App{}
	m := &api.CmpModel{ProviderType: "acp"}
	if a.botsEffortOptions(nil) != nil || a.botsEffortOptions(m) != nil {
		t.Fatal("an unknown or non-reasoning model has a picker")
	}
	m.Capabilities.Reasoning = true
	if a.botsEffortOptions(m) != nil {
		t.Fatal("ACP agent has not advertised effort")
	}
	m.Capabilities.AcpEffortLevels = []string{"xhigh", "low"}
	m.Capabilities.ReasoningLevels = []string{"xhigh", "off", "low", "low", "unknown"}
	want := []selOpt{{"", i18n.T("settings.channelEffort.default", "Default effort")}, {"off", "Off"}, {"low", "Low"}, {"xhigh", "Extra High"}}
	if got := a.botsEffortOptions(m); !slices.Equal(got, want) {
		t.Fatalf("options = %v, want %v", got, want)
	}
	m.ProviderType = "openai"
	m.Capabilities.ReasoningLevels = nil
	want = append(want[:3], selOpt{"medium", "Medium"}, selOpt{"high", "High"}, selOpt{"xhigh", "Extra High"})
	if got := a.botsEffortOptions(m); !slices.Equal(got, want) {
		t.Fatalf("fallback options = %v, want %v", got, want)
	}
}

// Check the entire last patch and the number of writes, including when a
// field must be absent rather than sent as null.
func (s *slowBots) checkProfilePut(t *testing.T, n int, want map[string]any) {
	t.Helper()
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.puts) != n || !maps.Equal(s.puts[n-1], want) {
		t.Fatalf("profile PUTs = %v, want #%d = %v", s.puts, n, want)
	}
}

func TestBotEffortSaveAndClearOverASlowLine(t *testing.T) {
	s, sh, st := newSlowBots(t)
	defer s.hold(false)
	if sh.tt.HasText("Reasoning effort") {
		t.Fatal("no model yet, but effort is visible")
	}
	sh.a.defaultModel = "p:m"
	sh.a.models = []api.Model{{ProviderID: "p", ID: "m"}, {ProviderID: "other", ID: "m"}}
	sh.a.models[0].Capabilities.Reasoning = true
	st.editModel = "other:m"
	sh.until(t, "the non-reasoning model", func() bool { return !st.saves.sending && st.base.model == "other:m" })
	s.checkProfilePut(t, 1, map[string]any{"model": "other:m"})
	if sh.tt.HasText("Reasoning effort") {
		t.Fatal("a non-reasoning model inherited the default model's picker")
	}
	st.editModel = ""
	sh.until(t, "the default model", func() bool {
		return !st.saves.sending && st.base.model == "" && !sh.a.bots.loading && !sh.a.bots.dirty
	})
	s.checkProfilePut(t, 2, map[string]any{"model": nil})
	if !sh.tt.HasText("Reasoning effort") {
		t.Fatal("missing effort for the default model")
	}
	for i, tc := range []struct {
		from, to, effort string
		wire             any
	}{
		{"Default effort", "Extra High", "xhigh", "xhigh"},
		{"Extra High", "Off", "off", "off"},
		{"Off", "Default effort", "", nil},
	} {
		sh.click(t, tc.from)
		sh.frames(20)
		s.hold(true)
		sh.click(t, tc.to)
		sh.until(t, "the effort autosave", func() bool {
			return !st.saves.sending && st.base.effort == tc.effort && sh.a.bots.loading
		})
		sh.frames(8)
		check := func() {
			t.Helper()
			s.checkProfilePut(t, i+3, map[string]any{"reasoningEffort": tc.wire})
			if st.editEffort != tc.effort || botEditOf(sh.a.botByID("writer")).effort != tc.effort || !sh.tt.HasText(tc.to) || sh.tt.HasText("Save profile") {
				t.Errorf("want %q in the editor and list after save, got %q, %v", tc.effort, st.editEffort, sh.tt.Texts())
			}
		}
		check()
		s.hold(false)
		sh.until(t, "the list", func() bool { return !sh.a.bots.loading && !sh.a.bots.dirty })
		check()
	}
}

func TestBotEffortUneditedIsNotSent(t *testing.T) {
	s, sh, st := newSlowBots(t)
	// Another client changed the effort while this form was open.
	s.mu.Lock()
	s.bots[1]["reasoningEffort"] = "max"
	s.mu.Unlock()
	sh.a.botsRefresh()
	sh.until(t, "another client's change", func() bool { return !sh.a.bots.loading })
	st.editDesc = "Writer's role"
	sh.a.botsSaveProfile(st, "writer")
	st.editName = "Still typing"
	sh.until(t, "the role save", func() bool { return !st.saves.sending && st.base.desc == "Writer's role" })
	s.checkProfilePut(t, 1, map[string]any{"description": "Writer's role"})
	if st.editName != "Still typing" || st.editEffort != "max" || st.base.effort != "max" {
		t.Fatalf("editor = %+v, base = %+v", st.edit(), st.base)
	}
	sh.until(t, "the name autosave", func() bool { return !st.saves.sending && st.base.name == "Still typing" })
	s.checkProfilePut(t, 2, map[string]any{"name": "Still typing"})
	if st.editEffort != "max" || botEditOf(sh.a.botByID("writer")).effort != "max" {
		t.Fatalf("lost the other client's effort: %+v", st.edit())
	}
}

func TestBotEffortChangedWhileSaving(t *testing.T) {
	s, sh, st := newSlowBots(t)
	st.editEffort = "high"
	sh.frames(1) // The answer cannot be applied until the next frame.
	if !st.saves.sending || st.saves.sent.effort != "high" {
		t.Fatal("the choice was not sent immediately")
	}
	st.editEffort = "" // Back to the old value, without leaving the editor.
	sh.until(t, "the first save", func() bool { return st.base.effort == "high" })
	if st.editEffort != "" || !st.saves.sending || st.saves.sent.effort != "" {
		t.Fatalf("lost the new default selection: %q, save = %+v", st.editEffort, st.saves)
	}
	sh.until(t, "the clear", func() bool { return !st.saves.sending && st.base.effort == "" })
	s.checkProfilePut(t, 2, map[string]any{"reasoningEffort": nil})
	s.mu.Lock()
	defer s.mu.Unlock()
	if !maps.Equal(s.puts[0], map[string]any{"reasoningEffort": "high"}) || botEditOf(sh.a.botByID("writer")).effort != "" {
		t.Fatalf("unexpected effort saves: %v", s.puts)
	}
}

func TestBotEffortAndSlugAutosave(t *testing.T) {
	s, sh, st := newSlowBots(t)
	for i, tc := range []struct {
		slug, effort string
		patch        map[string]any
	}{
		{"scribe", "high", map[string]any{"slug": "scribe", "reasoningEffort": "high"}},
		{"editor", "high", map[string]any{"slug": "editor"}},
		{"editor", "off", map[string]any{"reasoningEffort": "off"}},
		{"writer", "", map[string]any{"slug": "writer", "reasoningEffort": nil}},
	} {
		st.editSlug, st.editEffort = tc.slug, tc.effort
		sh.frames(1)
		if _, typed := tc.patch["slug"]; typed == st.saves.sending {
			t.Fatalf("wrong autosave delay for %v", tc.patch)
		}
		sh.until(t, "the profile autosave", func() bool {
			return !st.saves.sending && st.base.slug == tc.slug && st.base.effort == tc.effort && !sh.a.bots.loading && !sh.a.bots.dirty
		})
		s.checkProfilePut(t, i+1, tc.patch)
		if got := botEditOf(sh.a.botByID("writer")); got != st.base || st.edit() != st.base {
			t.Fatalf("editor = %+v, base = %+v, list = %+v", st.edit(), st.base, got)
		}
	}
}
