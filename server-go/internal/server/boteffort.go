package server

import (
	"context"

	"github.com/yetone/alma/server-go/internal/threadshttp"
)

// botReasoningEffort returns only the speaker's explicit override. An empty
// result leaves effort resolution to the normal thread and project defaults.
func (s *Server) botReasoningEffort(ctx context.Context, botID string) string {
	if botID == "" || s.Bots == nil || s.Bots.Registry == nil {
		return ""
	}
	bot, err := s.Bots.Registry.GetBot(ctx, botID)
	if err != nil || bot == nil || bot.ReasoningEffort == nil {
		return ""
	}
	if effort := *bot.ReasoningEffort; threadshttp.IsValidReasoningEffort(effort) {
		return effort
	}
	return ""
}
