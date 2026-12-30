package server

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/yetone/alma/server-go/internal/bots"
	"github.com/yetone/alma/server-go/internal/genreg"
	"github.com/yetone/alma/server-go/internal/threads"
	"github.com/yetone/alma/server-go/internal/threadshttp"
)

// Inspect the actual generate_response frame, before thread or project
// defaults can mask a missing override (or an unwanted empty one).
func TestStartBotTurnReasoningEffort(t *testing.T) {
	ctx := context.Background()
	db, dir := openBotsServerTestDB(t)
	if _, err := db.Exec(`INSERT INTO providers (id, name, type, models, available_models, api_key, base_url, enabled, created_at, updated_at)
		VALUES ('p', 'Test', 'openai', '[]', '[]', 'test', 'http://127.0.0.1', 1, 1, 1)`); err != nil {
		t.Fatal(err)
	}
	s := &Server{db: db, cfg: Config{DataDir: dir}, Threads: threads.New(nil, "", nil, nil, nil)}
	reg := bots.NewRegistry(s.DB, dir)
	s.Bots = bots.NewOrchestrator(reg)
	host := &serverBotHost{s: s}
	s.Threads.EnableControls(&threads.Controls{Gen: &genreg.Registry{}, DB: s.DB, PluginGate: func(context.Context, string) bool { return false }})
	s.Threads.LocalHub = func() bool { return true }
	s.Threads.UserSave = (&threadshttp.Service{DB: s.DB}).SaveTurnUser
	frames := make(chan []byte, 1)
	s.Threads.IdleBuild = func(_ context.Context, in threads.IdleSend) (string, func(), func(), string) {
		return in.ThreadID, func() { frames <- in.Frame }, nil, ""
	}
	for _, tc := range []struct {
		name, stored, want string
	}{
		{"first", "high", "high"},
		{"second", "low", "low"},
		{"disabled", "off", "off"},
		{"unset", "", ""},
		{"invalid", "bogus", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			input := bots.CreateBotInput{Name: tc.name, Slug: tc.name}
			if tc.stored != "" {
				input.ReasoningEffort = &tc.stored
			}
			bot, err := reg.CreateBot(ctx, input)
			if err != nil {
				t.Fatal(err)
			}
			if err := host.StartBotTurn(ctx, bots.StartBotTurnOpts{
				ThreadID: "lane_" + tc.name, RoomThreadID: "room", Source: "bot-room", BotID: bot.ID, Model: "p:m",
			}); err != nil {
				t.Fatal(err)
			}
			select {
			case raw := <-frames:
				var frame struct{ Data map[string]any }
				if err := json.Unmarshal(raw, &frame); err != nil {
					t.Fatal(err)
				}
				got, present := frame.Data["reasoningEffort"]
				if present != (tc.want != "") || present && got != tc.want {
					t.Fatalf("stored %q: unexpected reasoningEffort in %s", tc.stored, raw)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("no bot turn frame")
			}
		})
	}
}
