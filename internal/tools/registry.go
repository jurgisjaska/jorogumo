package tools

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jurgisjaska/jorogumo/internal/ai"
	dbtool "github.com/jurgisjaska/jorogumo/internal/database/tool"
)

const (
	KindBuiltin = dbtool.KindBuiltin
	KindHTTP    = dbtool.KindHTTP
	KindCommand = dbtool.KindCommand
)

var (
	// ErrToolNotFound is returned when a requested tool ID or name does not exist.
	ErrToolNotFound = errors.New("tool not found")
	// ErrToolDisabled is returned when the AI tries to invoke a disabled tool.
	ErrToolDisabled = errors.New("tool is disabled")
	// ErrToolAlreadyExists is returned when creating or renaming a tool to an existing name.
	ErrToolAlreadyExists = errors.New("tool with that name already exists")
	// ErrCannotDeleteBuiltin is returned when attempting to delete a built-in host tool.
	ErrCannotDeleteBuiltin = errors.New("built-in tools cannot be deleted (disable them instead)")
	// ErrInvalidToolName is returned when a tool name fails LLM identifier rules.
	ErrInvalidToolName = errors.New("tool name must start with a letter and contain only lowercase letters, numbers, and underscores")

	toolNamePattern = regexp.MustCompile(`^[a-z][a-z0-9_]{1,63}$`)
)

type (
	// Tool represents an action Jorogumo can invoke to inspect or interact with the host computer.
	Tool interface {
		Name() string
		Description() string
		Execute(ctx context.Context, args map[string]any) (string, error)
	}

	// builtinMetadata is optionally implemented by built-in Go tools to supply friendly admin metadata.
	builtinMetadata interface {
		DisplayName() string
		Category() string
		StableID() string
	}

	// builtinParameters is optionally implemented by built-in Go tools that accept LLM arguments.
	builtinParameters interface {
		Parameters() []ToolParameter
	}

	// ToolParameter describes a typed input argument exposed to the LLM and Admin Test Runner.
	ToolParameter struct {
		Name         string `json:"name"`
		Type         string `json:"type"`
		Description  string `json:"description,omitempty"`
		Required     bool   `json:"required"`
		DefaultValue string `json:"default_value,omitempty"`
	}

	// ToolHeader describes an HTTP request header for custom HTTP/webhook tools.
	ToolHeader struct {
		Name  string `json:"name"`
		Value string `json:"value"`
	}

	// ToolConfig is the admin-manageable configuration and telemetry view of a registered tool.
	ToolConfig struct {
		ID               string          `json:"id"`
		Name             string          `json:"name"`
		DisplayName      string          `json:"display_name"`
		Description      string          `json:"description"`
		Category         string          `json:"category"`
		Kind             string          `json:"kind"`
		IsBuiltin        bool            `json:"is_builtin"`
		IsEnabled        bool            `json:"is_enabled"`
		HTTPMethod       string          `json:"http_method,omitempty"`
		HTTPURL          string          `json:"http_url,omitempty"`
		HTTPBodyTemplate string          `json:"http_body_template,omitempty"`
		CommandTemplate  string          `json:"command_template,omitempty"`
		TimeoutSeconds   int             `json:"timeout_seconds"`
		Parameters       []ToolParameter `json:"parameters,omitempty"`
		Headers          []ToolHeader    `json:"headers,omitempty"`
		CallCount        uint64          `json:"call_count"`
		LastCalledAt     *time.Time      `json:"last_called_at,omitempty"`
		LastError        string          `json:"last_error,omitempty"`
		UpdatedAt        time.Time       `json:"updated_at"`
	}

	// TestResult captures the live execution output and timing of an Admin tool test run.
	TestResult struct {
		ToolName  string `json:"tool_name"`
		Success   bool   `json:"success"`
		Output    string `json:"output,omitempty"`
		Error     string `json:"error,omitempty"`
		LatencyMs int64  `json:"latency_ms"`
	}

	toolEntry struct {
		config  ToolConfig
		handler Tool // non-nil for built-in Go tools
	}

	// Registry stores, manages, persists, and executes built-in and custom tools.
	Registry struct {
		mu         sync.RWMutex
		entries    map[string]*toolEntry // keyed by tool name
		repo       dbtool.ToolRepository
		httpClient *http.Client
	}
)

// CreateRegistry creates a new thread-safe tool Registry.
func CreateRegistry() *Registry {
	return &Registry{
		entries: make(map[string]*toolEntry),
	}
}

// SetRepository attaches an optional MariaDB ToolRepository for persisting tool configs and telemetry.
func (r *Registry) SetRepository(repo dbtool.ToolRepository) *Registry {
	r.mu.Lock()
	r.repo = repo
	r.mu.Unlock()
	return r
}

// SetHTTPClient overrides the HTTP client used by custom HTTP tools (helpful in tests).
func (r *Registry) SetHTTPClient(client *http.Client) *Registry {
	r.mu.Lock()
	r.httpClient = client
	r.mu.Unlock()
	return r
}

// Register adds or replaces a built-in Go Tool in the registry.
func (r *Registry) Register(t Tool) {
	if t == nil {
		return
	}
	name := strings.TrimSpace(t.Name())
	if name == "" {
		return
	}

	displayName := name
	category := "system"
	id := ""
	if meta, ok := t.(builtinMetadata); ok {
		if dn := strings.TrimSpace(meta.DisplayName()); dn != "" {
			displayName = dn
		}
		if cat := strings.TrimSpace(meta.Category()); cat != "" {
			category = cat
		}
		if sid := strings.TrimSpace(meta.StableID()); sid != "" {
			id = sid
		}
	}

	var params []ToolParameter
	if pt, ok := t.(builtinParameters); ok {
		if defined := pt.Parameters(); len(defined) > 0 {
			params = append([]ToolParameter(nil), defined...)
		}
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	if id == "" {
		id = r.nextIDLocked()
	}
	r.entries[name] = &toolEntry{
		handler: t,
		config: ToolConfig{
			ID:             id,
			Name:           name,
			DisplayName:    displayName,
			Description:    strings.TrimSpace(t.Description()),
			Category:       category,
			Kind:           KindBuiltin,
			IsBuiltin:      true,
			IsEnabled:      true,
			TimeoutSeconds: 5,
			Parameters:     params,
			UpdatedAt:      time.Now().UTC(),
		},
	}
}

// Bootstrap loads persisted tools and built-in overrides from MariaDB, seeding any missing built-ins.
func (r *Registry) Bootstrap() error {
	r.mu.RLock()
	repo := r.repo
	r.mu.RUnlock()
	if repo == nil {
		return nil
	}

	rows, err := repo.FindAll()
	if err != nil {
		return err
	}

	seen := make(map[string]bool, len(rows))

	r.mu.Lock()
	for _, row := range rows {
		cfg := entityToConfig(row)
		seen[cfg.Name] = true
		if existing, ok := r.entries[cfg.Name]; ok && existing.handler != nil {
			// Built-in Go handler exists: preserve handler, code-defined parameters, and apply persisted admin overrides & telemetry.
			cfg.IsBuiltin = true
			cfg.Kind = KindBuiltin
			if len(existing.config.Parameters) > 0 {
				cfg.Parameters = append([]ToolParameter(nil), existing.config.Parameters...)
			}
			existing.config = cfg
			continue
		}
		if row.IsBuiltin {
			// Skip orphaned built-ins whose Go handler no longer exists.
			continue
		}
		r.entries[cfg.Name] = &toolEntry{config: cfg}
	}

	// Collect any built-in Go tools that haven't been persisted into MariaDB yet.
	var toSeed []ToolConfig
	for name, entry := range r.entries {
		if entry.config.IsBuiltin && !seen[name] {
			toSeed = append(toSeed, cloneToolConfig(entry.config))
		}
	}
	r.mu.Unlock()

	for _, cfg := range toSeed {
		entity := configToEntity(cfg)
		if err := repo.Create(&entity); err != nil {
			slog.Warn("failed seeding built-in tool into database", "name", cfg.Name, "error", err)
		}
	}
	return nil
}

// Definitions returns sorted AI tool definitions for all ENABLED tools.
func (r *Registry) Definitions() []ai.ToolDefinition {
	r.mu.RLock()
	defer r.mu.RUnlock()

	defs := make([]ai.ToolDefinition, 0, len(r.entries))
	for _, entry := range r.entries {
		if !entry.config.IsEnabled {
			continue
		}
		defs = append(defs, ai.ToolDefinition{
			Name:        entry.config.Name,
			Description: entry.config.Description,
			Parameters:  buildParametersSchema(entry.config.Parameters),
		})
	}

	sort.Slice(defs, func(i, j int) bool {
		return defs[i].Name < defs[j].Name
	})
	return defs
}

// List returns all registered tools (built-in first, then alphabetical by name).
func (r *Registry) List() []ToolConfig {
	r.mu.RLock()
	defer r.mu.RUnlock()

	out := make([]ToolConfig, 0, len(r.entries))
	for _, entry := range r.entries {
		out = append(out, cloneToolConfig(entry.config))
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].IsBuiltin != out[j].IsBuiltin {
			return out[i].IsBuiltin
		}
		return out[i].Name < out[j].Name
	})
	return out
}

// Get returns a tool configuration by ID or name.
func (r *Registry) Get(idOrName string) (ToolConfig, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	entry := r.findLocked(idOrName)
	if entry == nil {
		return ToolConfig{}, false
	}
	return cloneToolConfig(entry.config), true
}

// Create adds a new custom HTTP or command tool and persists it to MariaDB if connected.
func (r *Registry) Create(input ToolConfig) (ToolConfig, error) {
	cfg, err := normalizeCustomTool(input, "")
	if err != nil {
		return ToolConfig{}, err
	}

	r.mu.Lock()
	if _, exists := r.entries[cfg.Name]; exists {
		r.mu.Unlock()
		return ToolConfig{}, ErrToolAlreadyExists
	}
	if cfg.ID == "" {
		cfg.ID = r.nextIDLocked()
	}
	repo := r.repo
	r.mu.Unlock()

	if repo != nil {
		entity := configToEntity(cfg)
		entity.ID = 0
		if err := repo.Create(&entity); err != nil {
			return ToolConfig{}, err
		}
		if entity.ID > 0 {
			cfg.ID = strconv.FormatUint(entity.ID, 10)
		}
	}

	r.mu.Lock()
	r.entries[cfg.Name] = &toolEntry{config: cfg}
	r.mu.Unlock()

	return cloneToolConfig(cfg), nil
}

// Update updates a built-in tool's editable metadata/enabled flag or a custom tool's full configuration.
func (r *Registry) Update(idOrName string, input ToolConfig) (ToolConfig, error) {
	r.mu.Lock()
	existing := r.findLocked(idOrName)
	if existing == nil {
		r.mu.Unlock()
		return ToolConfig{}, ErrToolNotFound
	}
	oldName := existing.config.Name
	isBuiltin := existing.config.IsBuiltin
	current := cloneToolConfig(existing.config)
	repo := r.repo
	r.mu.Unlock()

	var updated ToolConfig
	if isBuiltin {
		updated = current
		if dn := strings.TrimSpace(input.DisplayName); dn != "" {
			updated.DisplayName = dn
		}
		if desc := strings.TrimSpace(input.Description); desc != "" {
			updated.Description = desc
		}
		if cat := strings.TrimSpace(input.Category); cat != "" {
			updated.Category = cat
		}
		if input.TimeoutSeconds > 0 {
			updated.TimeoutSeconds = clampTimeout(input.TimeoutSeconds)
		}
		updated.IsEnabled = input.IsEnabled
		updated.UpdatedAt = time.Now().UTC()
	} else {
		var err error
		updated, err = normalizeCustomTool(input, current.ID)
		if err != nil {
			return ToolConfig{}, err
		}
		updated.CallCount = current.CallCount
		updated.LastCalledAt = current.LastCalledAt
		updated.LastError = current.LastError

		if updated.Name != oldName {
			r.mu.RLock()
			_, clash := r.entries[updated.Name]
			r.mu.RUnlock()
			if clash {
				return ToolConfig{}, ErrToolAlreadyExists
			}
		}
	}

	if repo != nil {
		entity := configToEntity(updated)
		if err := repo.Update(&entity); err != nil {
			return ToolConfig{}, err
		}
	}

	r.mu.Lock()
	if existingEntry := r.entries[oldName]; existingEntry != nil {
		if updated.Name != oldName {
			delete(r.entries, oldName)
			r.entries[updated.Name] = existingEntry
		}
		existingEntry.config = updated
	}
	r.mu.Unlock()

	return cloneToolConfig(updated), nil
}

// SetEnabled toggles a tool's active state live and persists it to MariaDB.
func (r *Registry) SetEnabled(idOrName string, enabled bool) (ToolConfig, error) {
	r.mu.RLock()
	existing := r.findLocked(idOrName)
	if existing == nil {
		r.mu.RUnlock()
		return ToolConfig{}, ErrToolNotFound
	}
	next := cloneToolConfig(existing.config)
	r.mu.RUnlock()

	next.IsEnabled = enabled
	return r.Update(next.ID, next)
}

// Delete removes a custom tool (built-in tools return ErrCannotDeleteBuiltin).
func (r *Registry) Delete(idOrName string) (string, error) {
	r.mu.Lock()
	existing := r.findLocked(idOrName)
	if existing == nil {
		r.mu.Unlock()
		return "", ErrToolNotFound
	}
	if existing.config.IsBuiltin {
		r.mu.Unlock()
		return "", ErrCannotDeleteBuiltin
	}
	name := existing.config.Name
	id := existing.config.ID
	repo := r.repo
	r.mu.Unlock()

	if repo != nil {
		if parsedID, err := strconv.ParseUint(strings.TrimSpace(id), 10, 64); err == nil && parsedID > 0 {
			if err := repo.Delete(parsedID); err != nil {
				return "", err
			}
		}
	}

	r.mu.Lock()
	delete(r.entries, name)
	r.mu.Unlock()

	return name, nil
}

// Execute invokes an enabled registered tool by name (used by the AI engine).
func (r *Registry) Execute(ctx context.Context, name string, args map[string]any) (string, error) {
	return r.executeInternal(ctx, name, args, false)
}

// TestExecute invokes any registered tool by ID or name (even if disabled) for Admin testing.
func (r *Registry) TestExecute(ctx context.Context, idOrName string, args map[string]any) (TestResult, error) {
	r.mu.RLock()
	entry := r.findLocked(idOrName)
	if entry == nil {
		r.mu.RUnlock()
		return TestResult{}, ErrToolNotFound
	}
	toolName := entry.config.Name
	r.mu.RUnlock()

	start := time.Now()
	out, err := r.executeInternal(ctx, toolName, args, true)
	res := TestResult{
		ToolName:  toolName,
		Success:   err == nil,
		Output:    out,
		LatencyMs: time.Since(start).Milliseconds(),
	}
	if err != nil {
		res.Error = err.Error()
	}
	return res, nil
}

func (r *Registry) executeInternal(ctx context.Context, name string, args map[string]any, allowDisabled bool) (string, error) {
	r.mu.RLock()
	entry, ok := r.entries[name]
	if !ok {
		r.mu.RUnlock()
		return "", fmt.Errorf("unknown tool: %s", name)
	}
	cfg := cloneToolConfig(entry.config)
	handler := entry.handler
	client := r.httpClient
	repo := r.repo
	r.mu.RUnlock()

	if !allowDisabled && !cfg.IsEnabled {
		return "", fmt.Errorf("%w: %s", ErrToolDisabled, cfg.Name)
	}

	var (
		out string
		err error
	)
	switch {
	case handler != nil:
		out, err = handler.Execute(ctx, args)
	case cfg.Kind == KindHTTP:
		out, err = executeHTTPTool(ctx, client, cfg, args)
	case cfg.Kind == KindCommand:
		out, err = executeCommandTool(ctx, cfg, args)
	default:
		err = fmt.Errorf("unsupported tool kind: %s", cfg.Kind)
	}

	now := time.Now().UTC()
	errText := ""
	if err != nil {
		errText = err.Error()
	}

	r.mu.Lock()
	if cur, exists := r.entries[cfg.Name]; exists {
		cur.config.CallCount++
		cur.config.LastCalledAt = &now
		cur.config.LastError = errText
	}
	r.mu.Unlock()

	if repo != nil {
		if parsedID, parseErr := strconv.ParseUint(strings.TrimSpace(cfg.ID), 10, 64); parseErr == nil && parsedID > 0 {
			if recErr := repo.RecordExecution(parsedID, now, errText); recErr != nil {
				slog.Warn("failed recording tool execution telemetry", "tool", cfg.Name, "error", recErr)
			}
		}
	}

	return out, err
}

func (r *Registry) findLocked(idOrName string) *toolEntry {
	key := strings.TrimSpace(idOrName)
	if key == "" {
		return nil
	}
	if entry, ok := r.entries[key]; ok {
		return entry
	}
	for _, entry := range r.entries {
		if entry.config.ID == key || strings.EqualFold(entry.config.Name, key) {
			return entry
		}
	}
	return nil
}

func normalizeCustomTool(input ToolConfig, existingID string) (ToolConfig, error) {
	name := strings.ToLower(strings.TrimSpace(input.Name))
	if !toolNamePattern.MatchString(name) {
		return ToolConfig{}, ErrInvalidToolName
	}

	displayName := strings.TrimSpace(input.DisplayName)
	if displayName == "" {
		displayName = name
	}

	description := strings.TrimSpace(input.Description)
	if description == "" {
		return ToolConfig{}, errors.New("tool description is required so the assistant knows when to use it")
	}

	kind := strings.ToLower(strings.TrimSpace(input.Kind))
	switch kind {
	case KindHTTP, KindCommand:
	default:
		return ToolConfig{}, fmt.Errorf("invalid custom tool kind %q (must be %q or %q)", kind, KindHTTP, KindCommand)
	}

	category := strings.TrimSpace(input.Category)
	if category == "" {
		if kind == KindHTTP {
			category = "http"
		} else {
			category = "command"
		}
	}

	var httpMethod, httpURL, httpBody, cmdTemplate string
	if kind == KindHTTP {
		httpMethod = strings.ToUpper(strings.TrimSpace(input.HTTPMethod))
		if httpMethod == "" {
			httpMethod = http.MethodGet
		}
		switch httpMethod {
		case http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		default:
			return ToolConfig{}, fmt.Errorf("unsupported HTTP method %q", httpMethod)
		}
		httpURL = strings.TrimSpace(input.HTTPURL)
		if httpURL == "" {
			return ToolConfig{}, errors.New("http_url is required for HTTP tools")
		}
		httpBody = input.HTTPBodyTemplate
	} else {
		cmdTemplate = strings.TrimSpace(input.CommandTemplate)
		if cmdTemplate == "" {
			return ToolConfig{}, errors.New("command_template is required for command tools")
		}
	}

	params := make([]ToolParameter, 0, len(input.Parameters))
	seenParams := make(map[string]bool)
	for _, p := range input.Parameters {
		pName := strings.TrimSpace(p.Name)
		if pName == "" || seenParams[pName] {
			continue
		}
		seenParams[pName] = true
		pType := strings.ToLower(strings.TrimSpace(p.Type))
		switch pType {
		case "string", "number", "boolean":
		default:
			pType = "string"
		}
		params = append(params, ToolParameter{
			Name:         pName,
			Type:         pType,
			Description:  strings.TrimSpace(p.Description),
			Required:     p.Required,
			DefaultValue: p.DefaultValue,
		})
	}

	headers := make([]ToolHeader, 0, len(input.Headers))
	seenHeaders := make(map[string]bool)
	for _, h := range input.Headers {
		hName := strings.TrimSpace(h.Name)
		key := strings.ToLower(hName)
		if hName == "" || seenHeaders[key] {
			continue
		}
		seenHeaders[key] = true
		headers = append(headers, ToolHeader{
			Name:  hName,
			Value: h.Value,
		})
	}

	id := strings.TrimSpace(existingID)

	return ToolConfig{
		ID:               id,
		Name:             name,
		DisplayName:      displayName,
		Description:      description,
		Category:         category,
		Kind:             kind,
		IsBuiltin:        false,
		IsEnabled:        input.IsEnabled,
		HTTPMethod:       httpMethod,
		HTTPURL:          httpURL,
		HTTPBodyTemplate: httpBody,
		CommandTemplate:  cmdTemplate,
		TimeoutSeconds:   clampTimeout(input.TimeoutSeconds),
		Parameters:       params,
		Headers:          headers,
		UpdatedAt:        time.Now().UTC(),
	}, nil
}

func clampTimeout(sec int) int {
	if sec <= 0 {
		return 10
	}
	if sec > 120 {
		return 120
	}
	return sec
}

func buildParametersSchema(params []ToolParameter) map[string]any {
	if len(params) == 0 {
		return nil
	}
	props := make(map[string]any, len(params))
	var required []string
	for _, p := range params {
		entry := map[string]any{
			"type": p.Type,
		}
		if p.Description != "" {
			entry["description"] = p.Description
		}
		props[p.Name] = entry
		if p.Required {
			required = append(required, p.Name)
		}
	}
	schema := map[string]any{
		"type":       "object",
		"properties": props,
	}
	if len(required) > 0 {
		schema["required"] = required
	}
	return schema
}

func cloneToolConfig(src ToolConfig) ToolConfig {
	cp := src
	if src.LastCalledAt != nil {
		ts := *src.LastCalledAt
		cp.LastCalledAt = &ts
	}
	if len(src.Parameters) > 0 {
		cp.Parameters = append([]ToolParameter(nil), src.Parameters...)
	}
	if len(src.Headers) > 0 {
		cp.Headers = append([]ToolHeader(nil), src.Headers...)
	}
	return cp
}

func (r *Registry) nextIDLocked() string {
	var maxID uint64
	for _, entry := range r.entries {
		if n, err := strconv.ParseUint(strings.TrimSpace(entry.config.ID), 10, 64); err == nil && n > maxID {
			maxID = n
		}
	}
	return strconv.FormatUint(maxID+1, 10)
}

func configToEntity(cfg ToolConfig) dbtool.Tool {
	id, _ := strconv.ParseUint(strings.TrimSpace(cfg.ID), 10, 64)
	now := time.Now().UTC()
	var lastErr *string
	if strings.TrimSpace(cfg.LastError) != "" {
		clean := strings.TrimSpace(cfg.LastError)
		lastErr = &clean
	}

	params := make([]dbtool.Parameter, 0, len(cfg.Parameters))
	for idx, p := range cfg.Parameters {
		params = append(params, dbtool.Parameter{
			ToolID:       id,
			Name:         p.Name,
			Type:         p.Type,
			Description:  p.Description,
			Required:     p.Required,
			DefaultValue: p.DefaultValue,
			Order:        idx,
			CreatedAt:    now,
		})
	}

	headers := make([]dbtool.Header, 0, len(cfg.Headers))
	for _, h := range cfg.Headers {
		headers = append(headers, dbtool.Header{
			ToolID:    id,
			Name:      h.Name,
			Value:     h.Value,
			CreatedAt: now,
		})
	}

	return dbtool.Tool{
		ID:               id,
		Name:             cfg.Name,
		DisplayName:      cfg.DisplayName,
		Description:      cfg.Description,
		Category:         cfg.Category,
		Kind:             cfg.Kind,
		IsBuiltin:        cfg.IsBuiltin,
		IsEnabled:        cfg.IsEnabled,
		HTTPMethod:       cfg.HTTPMethod,
		HTTPURL:          cfg.HTTPURL,
		HTTPBodyTemplate: cfg.HTTPBodyTemplate,
		CommandTemplate:  cfg.CommandTemplate,
		TimeoutSeconds:   cfg.TimeoutSeconds,
		CallCount:        cfg.CallCount,
		LastCalledAt:     cfg.LastCalledAt,
		LastError:        lastErr,
		CreatedAt:        now,
		Parameters:       params,
		Headers:          headers,
	}
}

func entityToConfig(row dbtool.Tool) ToolConfig {
	params := make([]ToolParameter, 0, len(row.Parameters))
	for _, p := range row.Parameters {
		params = append(params, ToolParameter{
			Name:         p.Name,
			Type:         p.Type,
			Description:  p.Description,
			Required:     p.Required,
			DefaultValue: p.DefaultValue,
		})
	}
	headers := make([]ToolHeader, 0, len(row.Headers))
	for _, h := range row.Headers {
		headers = append(headers, ToolHeader{
			Name:  h.Name,
			Value: h.Value,
		})
	}
	lastErr := ""
	if row.LastError != nil {
		lastErr = *row.LastError
	}
	updatedAt := row.CreatedAt
	if row.UpdatedAt != nil {
		updatedAt = *row.UpdatedAt
	}

	return ToolConfig{
		ID:               strconv.FormatUint(row.ID, 10),
		Name:             row.Name,
		DisplayName:      row.DisplayName,
		Description:      row.Description,
		Category:         row.Category,
		Kind:             row.Kind,
		IsBuiltin:        row.IsBuiltin,
		IsEnabled:        row.IsEnabled,
		HTTPMethod:       row.HTTPMethod,
		HTTPURL:          row.HTTPURL,
		HTTPBodyTemplate: row.HTTPBodyTemplate,
		CommandTemplate:  row.CommandTemplate,
		TimeoutSeconds:   row.TimeoutSeconds,
		Parameters:       params,
		Headers:          headers,
		CallCount:        row.CallCount,
		LastCalledAt:     row.LastCalledAt,
		LastError:        lastErr,
		UpdatedAt:        updatedAt,
	}
}
