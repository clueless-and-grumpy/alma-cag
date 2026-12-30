package turns

import (
	"encoding/json"
	"testing"

	"github.com/yetone/alma/server-go/internal/jsonx"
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
		{name: "default", source: "bot-room", effort: "medium", wants: ""},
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
			wantEffort(t, tr.withRoomEffort(jsonx.Marshal(a.completed)), tc.effort, tc.wants)
			// With a plugin on, Node prepares the turn and builds its end.
			wantEffort(t, tr.withRoomEffort(json.RawMessage(`{"threadId":"th1","source":"`+tc.source+`","model":"m1"}`)), tc.effort, tc.wants)
		})
	}
}

// Node builds an ACP agent's options itself: its turn_run has the level the
// agent gets, not the one asked for.
func TestRoomTurnEndNamesAnAgentsEffort(t *testing.T) {
	var p nodebridge.TurnPrepareResponse
	if err := json.Unmarshal([]byte(`{"threadId":"th1","isAcpProvider":true,"providerOptions":{},"acp":{"config":{},"reasoningEffort":"high"}}`), &p); err != nil {
		t.Fatal(err)
	}
	tr := &turn{r: &Runner{}, p: &p}
	wantEffort(t, tr.withRoomEffort(json.RawMessage(`{"threadId":"th1","source":"bot-room"}`)), "high", nil)
	wantEffort(t, tr.withRoomEffort(json.RawMessage(`{"threadId":"th1"}`)), nil, nil)
}

func wantEffort(t *testing.T, completed json.RawMessage, effort, wants any) {
	t.Helper()
	v, err := jsonx.Parse(completed)
	o, ok := jsonx.AsObject(v)
	if err != nil || !ok {
		t.Fatalf("payload %s: %v", completed, err)
	}
	if e, asked := o.Val("reasoningEffort"), o.Val("reasoningEffortAsked"); e != effort || asked != wants {
		t.Fatalf("effort %v, asked %v; want %v, %v", e, asked, effort, wants)
	}
}
