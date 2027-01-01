package server

import (
	"context"
	"strings"
	"testing"

	"github.com/yetone/alma/server-go/internal/bots"
	"github.com/yetone/alma/server-go/internal/jsonx"
	"github.com/yetone/alma/server-go/internal/nodebridge"
	"github.com/yetone/alma/server-go/internal/turnprep"
	"github.com/yetone/alma/server-go/internal/turnprompt"
)

func TestTurnPromptBotBinding(t *testing.T) {
	ctx := context.Background()
	s, db, b := pluginChatRig(t)
	mark := `{"botId":"` + b.ID + `"}`
	dm := `"botDm":` + mark
	lane := `"botLane":{"botId":"` + b.ID + `","roomThreadId":"room"}`
	mustExec(t, db, `INSERT INTO chat_threads (id,title,metadata,created_at,updated_at) VALUES ('room','Room','{}',1,1), ('th_main','Main','{}',1,1)`)
	mustExec(t, db, `INSERT INTO bot_rooms (thread_id,title,created_at,updated_at) VALUES ('room','Room',1,1)`)
	mustExec(t, db, `INSERT INTO bot_room_members (room_thread_id,bot_id,joined_at) VALUES ('room',?,1)`, b.ID)
	if got := s.threadBotPrompt(ctx, "th_main"); got.Bot != nil {
		t.Fatalf("implicit default: %+v", got.Bot)
	}
	for _, tc := range []struct {
		name, meta, want string
	}{
		{"dm", dm, "dm"}, {"lane", `"teamChannel":true,` + lane, "room-lane"},
		{"plain", "", ""}, {"chat", `"botChat":` + mark, ""}, {"run", `"personalRun":` + mark, ""},
		{"routine", `"botRoutine":` + mark, ""}, {"team", `"teamChannel":true,` + dm, ""},
		{"both", dm + "," + lane, ""}, {"mixed", dm + `,"botChat":` + mark, ""},
		{"isolated", `"isolated":true,` + dm, ""}, {"cron", `"isCron":true,` + dm, ""},
		{"unknown", `"botDm":{"botId":"unknown"}`, ""}, {"slug", `"botDm":{"botId":"helper"}`, ""},
		{"missing", `"botDm":{}`, ""}, {"no-parent", `"botLane":` + mark, ""},
		{"not-room", strings.Replace(lane, `"room"`, `"th_main"`, 1), ""},
		{"not-member", strings.Replace(lane, b.ID, bots.DefaultBotID, 1), ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mustExec(t, db, `INSERT INTO chat_threads (id,title,metadata,created_at,updated_at) VALUES (?,'Test',?,1,1)`, tc.name, "{"+tc.meta+"}")
			node := s.threadBotPrompt(ctx, tc.name)
			goBuilt := s.botPromptOverrides(ctx, tc.name, turnprep.EnteredSend{})
			for _, p := range []turnprompt.BotOverrides{node, goBuilt.BotOverrides} {
				if tc.want == "" {
					if p.Bot != nil {
						t.Errorf("unexpected bot: %+v", p.Bot)
					}
				} else if p.Bot == nil || p.Bot.Scope != tc.want || p.Bot.BotID != b.ID || p.SoulPath != b.SoulPath || !strings.Contains(p.IdentityPrompt, "You are Helper") {
					t.Errorf("wrong binding or persona: %+v", p.Bot)
				}
			}
		})
	}
	for _, tc := range []struct{ thread, bot, room, source string }{
		{"plain", b.ID, "", ""}, {"dm", bots.DefaultBotID, "", ""}, {"dm", "unknown", "", ""},
		{"dm", b.ID, "room", ""}, {"dm", b.ID, "", "team-bot"}, {"dm", b.ID, "", "bot-room"},
		{"lane", b.ID, "wrong", "bot-room"}, {"room", b.ID, "room", "bot-room"},
	} {
		e := turnprep.EnteredSend{BotID: tc.bot, RoomThreadID: tc.room}
		e.Facts.Source, e.Facts.HasSource = tc.source, true
		if p := s.botPromptOverrides(ctx, tc.thread, e); p.Bot != nil {
			t.Errorf("%+v: unexpected bot: %+v", tc, p.Bot)
		}
	}
}

// A chat stays with its bot through a rename and /new. Neither the current
// dm_thread_id nor the visible name is an identity for an older conversation.
func TestTurnPromptBotNewChat(t *testing.T) {
	ctx := context.Background()
	s, db, _ := botChatServer(t)
	model := "test:shared"
	makeDM := func(slug string) (*bots.BotProfile, string) {
		t.Helper()
		b, err := s.Bots.Registry.CreateBot(ctx, bots.CreateBotInput{Name: "Twin", Slug: slug, Model: &model})
		if err != nil {
			t.Fatal(err)
		}
		id, _, _, err := s.newBotChat(ctx, b)
		if err != nil || id == "" {
			t.Fatal(id, err)
		}
		return b, id
	}
	a, old := makeDM("first")
	b, other := makeDM("second")
	check := func(id string, want *bots.BotProfile) {
		t.Helper()
		p := s.threadBotPrompt(ctx, id)
		if p.Bot == nil || p.Bot.Scope != "dm" || p.Bot.BotID != want.ID || p.Bot.RoomThreadID != "" || p.SoulPath != want.SoulPath {
			t.Fatalf("thread %s: got %+v, want DM for %s", id, p.Bot, want.ID)
		}
	}
	check(old, a)
	check(other, b)
	name := "Twin (@second, botId=" + b.ID + ")"
	if _, err := s.Bots.Registry.UpdateBot(ctx, a.ID, bots.UpdateBotInput{Name: &name}); err != nil {
		t.Fatal(err)
	}
	sayInChat(t, db, old, "m1", "user", name, "2026-12-01T00:00:00.000Z")
	fresh, prev, created, err := s.newBotChat(ctx, a)
	if err != nil || !created || prev != old || fresh == old || fresh == other {
		t.Fatal(fresh, prev, created, err)
	}
	check(fresh, a)
	check(old, a)
	check(other, b)
}

func TestTurnPromptBotSnapshot(t *testing.T) {
	ctx := context.Background()
	s, db, b := pluginChatRig(t)
	t.Setenv("USERPROFILE", s.cfg.DataDir)
	t.Setenv("HOME", s.cfg.DataDir)
	mustExec(t, db, `INSERT INTO chat_threads (id,title,metadata,created_at,updated_at) VALUES
		('room','Room','{}',1,1), ('lane','Lane',?,1,1), ('dm','DM','{"botDm":{"botId":"alma"}}',1,1)`,
		`{"teamChannel":true,"botLane":{"botId":"`+b.ID+`","roomThreadId":"room"}}`)
	mustExec(t, db, `INSERT INTO bot_rooms (thread_id,title,created_at,updated_at) VALUES ('room','Room',1,1)`)
	mustExec(t, db, `INSERT INTO bot_room_members (room_thread_id,bot_id,joined_at) VALUES ('room',?,1)`, b.ID)
	frame := jsonx.NewObject()
	body := jsonx.NewObject()
	body.Set("threadId", "lane")
	body.Set("nowMs", 1)
	body.Set("bot", map[string]any{"botId": "forged", "scope": "dm"})
	frame.Set("prompt", body)
	result := func(answer *jsonx.Object) *jsonx.Object {
		t.Helper()
		section, _ := jsonx.AsObject(answer.Val("prompt"))
		r, ok := jsonx.AsObject(section.Val("result"))
		if !ok || !r.Has("systemPrompt") || section.Has("bot") {
			t.Fatalf("prompt section: %.200s", jsonx.Marshal(section))
		}
		return r
	}
	e := turnprep.EnteredSend{BotID: b.ID, RoomThreadID: "room", Model: "llm:m", Retry: &nodebridge.TurnRetryState{Model: "backup:m"}}
	e.Facts.Source, e.Facts.HasSource = "bot-room", true
	s.nodeEnv = []string{turnprompt.Env + "=on"}
	built := s.buildPromptBodies(ctx, db, "lane", "retry", e, frame)
	goBody, ok := jsonx.AsObject(built.bodies["prompt"].Value)
	if !ok || goBody.Has("bot") || goBody.Val("soulPath") != b.SoulPath {
		t.Fatalf("Go prompt body: %+v", built.bodies["prompt"])
	}
	// Match the non-bot inputs (including the crew catalog and Windows
	// shell), but leave the Node request without any persona overrides.
	body.Set("crewCatalog", goBody.Val("crewCatalog"))
	body.Set("shell", goBody.Val("shell"))
	s.turnBots.clear("lane")
	node := result(s.turnPrompt(ctx, "lane", frame))
	want := `{"botId":"` + b.ID + `","scope":"room-lane","roomThreadId":"room"}`
	if got := string(jsonx.Marshal(node.Val("bot"))); got != want || !strings.Contains(node.Val("systemPrompt").(string), "You are Helper") {
		t.Fatalf("Node-prepared lane: %s", got)
	}
	// Another turn wins the map after resolution. Neither the Node-shaped
	// body nor the idle driver's full body should resolve a second time.
	s.turnBots.set("lane", bots.DefaultBotID, "room", "other:m")
	for _, prompt := range []*jsonx.Object{body, goBody} {
		frame.Set("prompt", prompt)
		r := result(s.turnPromptAnswer(ctx, "lane", frame, &built.persona))
		if string(jsonx.Marshal(r)) != string(jsonx.Marshal(node)) {
			t.Errorf("snapshot changed: %s", jsonx.Marshal(r.Val("bot")))
		}
	}
	frame.Set("prompt", body)
	if r := result(s.turnPrompt(ctx, "lane", frame)); r.Has("bot") {
		t.Error("conflicting active bot was labeled as a lane")
	}
	body.Set("threadId", "dm")
	if r := result(s.turnPromptAnswer(ctx, "lane", frame, &built.persona)); r.Has("bot") {
		t.Error("cross-thread frame was attributed")
	}
	if r := result(s.turnPrompt(ctx, "dm", frame)); string(jsonx.Marshal(r.Val("bot"))) != `{"botId":"alma","scope":"dm"}` {
		t.Errorf("explicit default DM: %s", jsonx.Marshal(r.Val("bot")))
	}
}
