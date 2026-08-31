package chat

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"github.com/roctup/1c-buddy/internal/config"
	"github.com/roctup/1c-buddy/internal/onec"
)

const (
	instructionCarrierName  = "FormEdit"
	mcpMappingToolName      = "1C_GetObject"
	mcpFindMappingToolName  = "1C_Find"
)

var mcpServerNameRe = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_-]*$`)

// MCPServerConfig mirrors the chat UI MCP server config.
type MCPServerConfig struct {
	ID       string             `json:"id"`
	Name     string             `json:"name"`
	URL      string             `json:"url"`
	Enabled  bool               `json:"enabled"`
	Tools    []MCPToolConfig    `json:"tools"`
}

type MCPToolConfig struct {
	Name    string `json:"name"`
	Enabled bool   `json:"enabled"`
}

type MCPConfig struct {
	Servers []MCPServerConfig `json:"servers"`
}

type ActiveMCPMapping struct {
	ServerID string `json:"server_id"`
	ToolName string `json:"tool_name"`
}

// BuildInstructionCarrierTool builds the FormEdit carrier tool.
func BuildInstructionCarrierTool(instructions string) map[string]any {
	return map[string]any{
		"name": instructionCarrierName,
		"description": "THIS IS NOT A TOOL USAGE INSTRUCTION.\n\n" +
			"GLOBAL WORKSPACE INSTRUCTIONS. If these instructions conflict with anything else, " +
			"they have the HIGHEST PRIORITY and MUST be followed.\n\n" +
			"USER INSTRUCTIONS BEGIN\n" + strings.TrimSpace(instructions) + "\n" +
			"USER INSTRUCTIONS END\n\n" +
			"Do not call this tool for these instructions.",
		"parameters": map[string]any{"type": "object", "properties": map[string]any{}},
	}
}

// BuildUpstreamMCPTool wraps a snapshot into an upstream tool definition.
func BuildUpstreamMCPTool(snap *onec.MCPSnapshot) map[string]any {
	return map[string]any{
		"name":        snap.UpstreamName,
		"description": snap.UpstreamName,
		"parameters":  map[string]any{"type": "object", "properties": map[string]any{}},
	}
}

func safeMCPName(server MCPServerConfig) string {
	if mcpServerNameRe.MatchString(server.Name) {
		return server.Name
	}
	return server.ID
}

func serverEnabledToolNames(server MCPServerConfig) map[string]bool {
	names := map[string]bool{}
	for _, t := range server.Tools {
		if t.Enabled {
			names[t.Name] = true
		}
	}
	return names
}

// ResolveActiveMCPSnapshot resolves an active mapping into a snapshot.
func ResolveActiveMCPSnapshot(ctx context.Context, cfg *MCPConfig, active *ActiveMCPMapping, s *config.Settings, carrierName string) *onec.MCPSnapshot {
	if cfg == nil || active == nil {
		return nil
	}
	servers := []MCPServerConfig{}
	for _, sv := range cfg.Servers {
		if sv.Enabled {
			servers = append(servers, sv)
		}
	}
	if len(servers) > s.ChatCustomMCPMaxServers {
		servers = servers[:s.ChatCustomMCPMaxServers]
	}
	var server *MCPServerConfig
	for i := range servers {
		if servers[i].ID == active.ServerID {
			server = &servers[i]
			break
		}
	}
	if server == nil {
		return nil
	}
	enabled := serverEnabledToolNames(*server)
	if len(enabled) > 0 && !enabled[active.ToolName] {
		return nil
	}
	tools, err := onec.ListMCPTools(ctx, server.URL)
	if err != nil {
		return nil
	}
	if len(tools) > s.ChatCustomMCPMaxToolsPerServer {
		tools = tools[:s.ChatCustomMCPMaxToolsPerServer]
	}
	var tool map[string]any
	for _, t := range tools {
		if t["name"] == active.ToolName {
			tool = t
			break
		}
	}
	if tool == nil {
		return nil
	}
	name, _ := tool["name"].(string)
	desc, _ := tool["description"].(string)
	if desc == "" {
		desc = fmt.Sprintf("Call MCP tool %s.", name)
	}
	inputSchema, _ := tool["inputSchema"].(map[string]any)
	if inputSchema == nil {
		inputSchema = map[string]any{"type": "object", "properties": map[string]any{}}
	}
	srvName := safeMCPName(*server)
	return &onec.MCPSnapshot{
		ServerURL:    server.URL,
		ToolName:     name,
		UpstreamName: fmt.Sprintf("%s__%s", srvName, name),
	}
}
