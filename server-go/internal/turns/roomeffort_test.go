package turns

import (
	"encoding/json"
	"testing"

	"github.com/yetone/alma/server-go/internal/nodebridge"
)

// A room turn's end names the level its request went out with and the one
// the bot is set to; no other turn's does.
func TestRoomTurnEndNamesItsEffort(t *testing.T) {
	str := func(s string) *string { return &s }
	for _, tc := range []struct {
		name          string
		asked         *string
		source        string
		plain         bool // a model without reasoning
		acp           *nodebridge.TurnACP
		effort, wants any
	}{
		{name: "as set", asked: str("high"), source: "bot-room", effort: "high", wants: "high"},
		{name: "snapped", asked: str("max"), source: "bot-room", effort: "high", wants: "max"},
		{name: "off", asked: str("off"), source: "bot-room", effort: "off", wants: "off"},
		{name: "default", source: "bot-room", effort: "medium"},
		{name: "no reasoning", asked: str("high"), source: "bot-room", plain: true},
		{name: "agent without levels", asked: str("high"), source: "bot-room", acp: &nodebridge.TurnACP{}},
		{name: "agent with levels", asked: str("high"), source: "bot-room", acp: &nodebridge.TurnACP{ReasoningEffort: "high"}, effort: "high", wants: "high"},
		{name: "a chat", asked: str("high"), source: "chat"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := TurnProviderOptionsRequest{ModelID: "m1", ProviderID: "pv", ModelSupportsReasoning: !tc.plain}
			req.Reasoning.Requested, req.Reasoning.ThreadEffort = tc.asked, str("medium")
			req.Reasoning.Levels = []string{"low", "medium", "high"}
			raw, err := json.Marshal(req)
			if err != nil {
				t.Fatal(err)
			}
			p := &nodebridge.TurnPrepareResponse{ThreadID: "th1", ProviderID: "pv", ModelID: "m1", ProviderOptionsInGo: raw,
				IsAcpProvider: tc.acp != nil, ACP: tc.acp,
				GoEntered: &nodebridge.TurnEnteredFacts{Source: tc.source, HasSource: true}}
			if err := applyProviderOptionsInGo(p); err != nil {
				t.Fatal(err)
			}
			tr := &turn{r: &Runner{}, p: p, finIngredients: &nodebridge.TurnFinalizeResponse{PerfOffsetMs: fptr(0), GenerationRequestedAt: fptr(0)}}
			a := tr.buildFinishAnswer(&nodebridge.TurnOutcome{MessageStorageID: "a1", TraceByGo: true}, false, &FinishFacts{Window: 128000})
			if a.completed == nil {
				t.Fatal(a.completedWhy)
			}
			if e, asked := a.completed.Val("reasoningEffort"), a.completed.Val("reasoningEffortAsked"); e != tc.effort || asked != tc.wants {
				t.Fatalf("effort %v, asked %v; want %v, %v", e, asked, tc.effort, tc.wants)
			}
		})
	}
}
