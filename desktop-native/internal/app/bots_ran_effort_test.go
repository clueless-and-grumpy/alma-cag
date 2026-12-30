package app

import (
	"encoding/json"
	"testing"
	"time"
)

// Resting on the model beside a bot's name says the reasoning level that
// reply was written with; a reply from before the server said names the
// model alone, and a level changed in between opens a new group.
func TestRoomTipSaysTheReplysEffort(t *testing.T) {
	a, ts := ranRoom(t)
	stamp := func(i int, effort, asked string) {
		var ba map[string]any
		if err := json.Unmarshal(ts.data.Messages[i].Metadata.Extra["botAuthor"], &ba); err != nil {
			t.Fatal(err)
		}
		ba["effort"], ba["effortAsked"] = effort, asked
		ts.data.Messages[i].Metadata.Extra["botAuthor"], _ = json.Marshal(ba)
	}
	stamp(2, "high", "high") // Developer's second reply; the first says no level
	stamp(4, "high", "xhigh")
	stamp(6, "medium", "")
	rows := a.botIMRows(ts, ts.data.Messages)
	if !rows[2].head {
		t.Error("a reply on another level is drawn under the old one's label")
	}
	for i, want := range map[int]string{
		1: "Claude Code · Opus 5.6",
		2: "Claude Code · Opus 5.6 · High",
		4: "Alma · Claude Opus 5.6 · High (set to Extra High, which this model doesn't have)",
		6: "Claude Opus 5.6 · Medium (default)",
	} {
		if got := botRanTip(rows[i].s); got != want {
			t.Errorf("reply %d: %q, want %q", i, got, want)
		}
	}
	for _, dark := range []bool{false, true} {
		tt := botIMTester(t, a, ts, dark, false, 700)
		botIMPump(tt)
		const tip = "Alma · Claude Opus 5.6 · High (set to Extra High, which this model doesn't have)"
		if tt.HasText(tip) {
			t.Error("the tip shows before the pointer is there")
		}
		b, ok := tt.Find("Alma · Claude Opus 5.6")
		if !ok {
			t.Fatalf("no label: %q", tt.Texts())
		}
		tt.Move(b.X+b.W/2, b.Y+b.H/2)
		for range 6 {
			tt.Advance(200 * time.Millisecond)
			tt.Frame()
		}
		if !tt.HasText(tip) {
			t.Errorf("no tip on the label: %q", tt.Texts())
		}
		botIMShot(t, tt, map[bool]string{false: "bots-ran-tip-light.png", true: "bots-ran-tip-dark.png"}[dark])
	}
}
