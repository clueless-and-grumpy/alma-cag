package app

import (
	"github.com/egoist/mygo/ui"
	"github.com/yetone/alma/desktop-native/internal/api"
	"github.com/yetone/alma/desktop-native/internal/i18n"
	"github.com/yetone/alma/desktop-native/internal/theme"
)

// Compare with what the editor loaded, not a later list refresh.
func (st *botsSettingsState) patchEffort(patch map[string]any) {
	if st.editEffort == st.loadedEffort {
		return
	}
	if st.editEffort == "" {
		patch["reasoningEffort"] = nil
	} else {
		patch["reasoningEffort"] = st.editEffort
	}
}

func (a *App) botsEffortOptions(m *api.CmpModel) []selOpt {
	if !a.cmpSupportsReasoning(m) {
		return nil
	}
	opts := []selOpt{{"", i18n.T("settings.channelEffort.default", "Default effort")}, {"off", cmpEffortLabel["off"]}}
	for _, e := range cmpAllowedEfforts(m) {
		opts = append(opts, selOpt{e, cmpEffortLabel[e]})
	}
	return opts
}

// The model picker already has the levels. Only ACP needs the composer's
// full capabilities to tell whether the agent advertised an effort switch.
func (a *App) botsEffortModel(key string) *api.CmpModel {
	if key == "" {
		key = botsQualifyModel(a.models, a.defaultModel)
	}
	for _, m := range a.models {
		if m.Key() != key {
			continue
		}
		if m.ProviderType == "acp" {
			a.cmpLoadModels()
			return a.cmpModel(key)
		}
		return &api.CmpModel{ProviderType: m.ProviderType, Capabilities: api.CmpCaps{
			Reasoning: m.Capabilities.Reasoning, ReasoningLevels: m.Capabilities.ReasoningLevels,
		}}
	}
	return nil
}

func (a *App) botsEffortRow(c *ui.Context, p *theme.Palette, st *botsSettingsState, botID string) {
	opts := a.botsEffortOptions(a.botsEffortModel(st.editModel))
	if len(opts) == 0 {
		return
	}
	sRow(c, p, i18n.T("settings.agents.reasoningEffort", "Reasoning effort"), "", func() {
		if v, ok := a.sw.rowSelect(c, p, "bot-effort-"+botID, st.editEffort, opts); ok {
			st.editEffort = v
		}
	})
}
