package ai

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMockProviderGenerate(t *testing.T) {
	provider := CreateMockProvider("test-model")

	tests := []struct {
		name           string
		req            Request
		wantExpression string
		wantToolName   string
		wantContains   string
	}{
		{
			name:           "empty messages greeting",
			req:            Request{},
			wantExpression: "happy",
			wantContains:   "Systems online",
		},
		{
			name: "plain question triggers curious expression",
			req: Request{
				SystemPrompt: "Be helpful",
				Messages:     []Message{{Role: RoleUser, Content: "How are you?"}},
			},
			wantExpression: "curious",
			wantContains:   "How are you?",
		},
		{
			name: "time keyword triggers current_time tool call",
			req: Request{
				Messages: []Message{{Role: RoleUser, Content: "What time is it?"}},
				Tools:    []ToolDefinition{{Name: "current_time", Description: "returns current UTC time"}},
			},
			wantExpression: "thinking",
			wantToolName:   "current_time",
		},
		{
			name: "tool output produces final summary",
			req: Request{
				Messages: []Message{{Role: RoleTool, Content: "2026-12-18T12:00:00Z", ToolCallID: "1"}},
			},
			wantExpression: "happy",
			wantContains:   "2026-12-18T12:00:00Z",
		},
		{
			name: "love keyword triggers love expression",
			req: Request{
				Messages: []Message{{Role: RoleUser, Content: "I love this!"}},
			},
			wantExpression: "love",
		},
		{
			name: "sad keyword triggers sad expression",
			req: Request{
				Messages: []Message{{Role: RoleUser, Content: "I feel sad today."}},
			},
			wantExpression: "sad",
		},
		{
			name: "angry keyword triggers angry expression",
			req: Request{
				Messages: []Message{{Role: RoleUser, Content: "That made me angry."}},
			},
			wantExpression: "angry",
		},
		{
			name: "surprised keyword triggers surprised expression",
			req: Request{
				Messages: []Message{{Role: RoleUser, Content: "Whoa, that is wild!"}},
			},
			wantExpression: "surprised",
		},
		{
			name: "confused keyword triggers confused expression",
			req: Request{
				Messages: []Message{{Role: RoleUser, Content: "Huh, I am confused."}},
			},
			wantExpression: "confused",
		},
		{
			name: "sleepy keyword triggers sleepy expression",
			req: Request{
				Messages: []Message{{Role: RoleUser, Content: "Time for a nap, goodnight."}},
			},
			wantExpression: "sleepy",
		},
		{
			name: "excited keyword triggers excited expression",
			req: Request{
				Messages: []Message{{Role: RoleUser, Content: "Amaze! I am so excited!"}},
			},
			wantExpression: "excited",
		},
		{
			name: "laughing keyword triggers laughing expression",
			req: Request{
				Messages: []Message{{Role: RoleUser, Content: "Haha that joke is hilarious!"}},
			},
			wantExpression: "laughing",
		},
		{
			name: "playful keyword triggers playful expression",
			req: Request{
				Messages: []Message{{Role: RoleUser, Content: "You are being cheeky, wink."}},
			},
			wantExpression: "playful",
		},
		{
			name: "proud keyword triggers proud expression",
			req: Request{
				Messages: []Message{{Role: RoleUser, Content: "We nailed it, so proud!"}},
			},
			wantExpression: "proud",
		},
		{
			name: "shy keyword triggers shy expression",
			req: Request{
				Messages: []Message{{Role: RoleUser, Content: "Aww, you are making me blush."}},
			},
			wantExpression: "shy",
		},
		{
			name: "skeptical keyword triggers skeptical expression",
			req: Request{
				Messages: []Message{{Role: RoleUser, Content: "I doubt that is true."}},
			},
			wantExpression: "skeptical",
		},
		{
			name: "bored keyword triggers bored expression",
			req: Request{
				Messages: []Message{{Role: RoleUser, Content: "Meh, this is so boring."}},
			},
			wantExpression: "bored",
		},
		{
			name: "scared keyword triggers scared expression",
			req: Request{
				Messages: []Message{{Role: RoleUser, Content: "That spooky noise scared me."}},
			},
			wantExpression: "scared",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resp, err := provider.Generate(context.Background(), tt.req)
			require.NoError(t, err)
			assert.Equal(t, "mock", resp.Provider)
			assert.Equal(t, "test-model", resp.Model)
			assert.Equal(t, tt.wantExpression, resp.Expression)

			if tt.wantToolName != "" {
				require.Len(t, resp.ToolCalls, 1)
				assert.Equal(t, tt.wantToolName, resp.ToolCalls[0].Name)
			}
			if tt.wantContains != "" {
				assert.Contains(t, resp.Content, tt.wantContains)
			}
			assert.NotContains(t, resp.Content, "Heard:")
			assert.NotContains(t, resp.Content, "Active prompt length")
		})
	}
}
