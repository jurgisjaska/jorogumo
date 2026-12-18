package tools

import (
	"context"
	"fmt"
	"sort"
	"sync"

	"github.com/jurgisjaska/jorogumo/internal/ai"
)

type (
	// Tool represents an action Jorogumo can invoke to inspect or interact with the host computer.
	Tool interface {
		Name() string
		Description() string
		Execute(ctx context.Context, args map[string]any) (string, error)
	}

	// Registry stores and executes registered computer-interaction tools.
	Registry struct {
		mu    sync.RWMutex
		tools map[string]Tool
	}
)

// CreateRegistry creates a new thread-safe tool Registry.
func CreateRegistry() *Registry {
	return &Registry{
		tools: make(map[string]Tool),
	}
}

// Register adds or replaces a Tool in the registry.
func (r *Registry) Register(t Tool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.tools[t.Name()] = t
}

// Definitions returns sorted AI tool definitions for all registered tools.
func (r *Registry) Definitions() []ai.ToolDefinition {
	r.mu.RLock()
	defer r.mu.RUnlock()

	defs := make([]ai.ToolDefinition, 0, len(r.tools))
	for _, t := range r.tools {
		defs = append(defs, ai.ToolDefinition{
			Name:        t.Name(),
			Description: t.Description(),
		})
	}

	sort.Slice(defs, func(i, j int) bool {
		return defs[i].Name < defs[j].Name
	})

	return defs
}

// Execute invokes a registered tool by name.
func (r *Registry) Execute(ctx context.Context, name string, args map[string]any) (string, error) {
	r.mu.RLock()
	t, ok := r.tools[name]
	r.mu.RUnlock()

	if !ok {
		return "", fmt.Errorf("unknown tool: %s", name)
	}

	return t.Execute(ctx, args)
}
