package turns

import (
	"encoding/json"

	"github.com/yetone/alma/server-go/internal/jsonx"
)

// withRoomEffort adds the reasoning level a room turn ran with, and the one
// it was asked for, to its generation_completed payload: the room stamps
// them on the bot's post (bots.turnEffortOf). It is done as the payload goes
// out, because Node builds it for a turn Node prepared (any, once a plugin
// is on) and Go for the rest. Any other turn's payload is left as it is.
//
// Node keeps an ACP agent's options to itself but sends the level the agent
// gets; what was asked is then left out, for the room to say.
func (t *turn) withRoomEffort(completed json.RawMessage) json.RawMessage {
	effort, known := t.p.ReasoningEffort, true
	if effort == "" && t.p.IsAcpProvider && t.p.ACP != nil {
		effort, known = t.p.ACP.ReasoningEffort, false
	}
	if effort == "" {
		return completed
	}
	v, err := jsonx.Parse(completed)
	if err != nil {
		return completed
	}
	o, ok := jsonx.AsObject(v)
	if !ok || o == nil || o.Val("source") != "bot-room" {
		return completed
	}
	o.Set("reasoningEffort", effort)
	if known {
		o.Set("reasoningEffortAsked", t.p.EffortAsked)
	}
	return jsonx.Marshal(o)
}
