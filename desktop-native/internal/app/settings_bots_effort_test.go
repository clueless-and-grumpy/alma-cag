package app

import (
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

func TestBotEffortSaveAndClearOverASlowLine(t *testing.T) {
	s, sh, st := newSlowBots(t)
	if sh.tt.HasText("Reasoning effort") {
		t.Fatal("no model yet, but effort is visible")
	}
	sh.a.defaultModel = "p:m"
	sh.a.models = []api.Model{{ProviderID: "p", ID: "m"}, {ProviderID: "other", ID: "m"}}
	sh.a.models[0].Capabilities.Reasoning = true
	st.editModel = "other:m"
	sh.frames(2)
	if sh.tt.HasText("Reasoning effort") {
		t.Fatal("a non-reasoning model inherited the default model's picker")
	}
	st.editModel = ""
	sh.frames(3)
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
		sh.click(t, tc.to)
		sh.frames(3)
		s.hold(true)
		sh.click(t, "Save profile")
		sh.until(t, "the save", func() bool { return !st.busy && st.msg != "" })
		sh.frames(8)
		s.mu.Lock()
		put := s.puts[i]
		s.mu.Unlock()
		if got, ok := put["reasoningEffort"]; !ok || got != tc.wire {
			t.Errorf("PUT = %v, want reasoningEffort: %v", put, tc.wire)
		}
		check := func() {
			t.Helper()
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
	sh.until(t, "the save", func() bool { return !st.busy })
	sh.a.botsSaveProfile(st, "writer")
	sh.until(t, "the next save", func() bool { return !st.busy })
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, put := range s.puts {
		if _, sent := put["reasoningEffort"]; sent || st.editEffort != "max" {
			t.Fatalf("PUT = %v, editor effort = %q", put, st.editEffort)
		}
	}
}

func TestBotEffortChangedWhileSaving(t *testing.T) {
	s, sh, st := newSlowBots(t)
	st.editEffort = "high"
	sh.a.botsSaveProfile(st, "writer")
	st.editEffort = "" // Back to the old value, without leaving the editor.
	sh.until(t, "the save", func() bool { return !st.busy })
	if st.editEffort != "" || !sh.tt.HasText("Save profile") {
		t.Fatalf("lost the new default selection: %q, %v", st.editEffort, sh.tt.Texts())
	}
	sh.click(t, "Save profile")
	sh.until(t, "the clear", func() bool { return !st.busy })
	s.mu.Lock()
	defer s.mu.Unlock()
	if got, ok := s.puts[1]["reasoningEffort"]; !ok || got != nil {
		t.Fatalf("second PUT = %v, want reasoningEffort: null", s.puts[1])
	}
}
