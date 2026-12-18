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
		})
	}
}
