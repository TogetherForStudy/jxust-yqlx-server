package handlers

import (
	"encoding/json"
	"testing"

	"github.com/mark3labs/mcp-go/server"
)

func TestToolSchemas(t *testing.T) {
	s := server.NewMCPServer("test", "1.0")
	th := &mcpToolHandlers{}
	th.registerTools(s)

	tools := s.ListTools()
	for name, tool := range tools {
		schemaJSON, err := json.Marshal(tool.Tool)
		if err != nil {
			t.Fatalf("Marshal %s failed: %v", name, err)
		}

		var raw map[string]any
		if err := json.Unmarshal(schemaJSON, &raw); err != nil {
			t.Fatalf("Unmarshal %s failed: %v", name, err)
		}

		inputSchema, ok := raw["inputSchema"].(map[string]any)
		if !ok {
			t.Fatalf("Tool %s inputSchema is not an object", name)
		}

		properties, ok := inputSchema["properties"].(map[string]any)
		if !ok || properties == nil {
			continue
		}

		for propName, propVal := range properties {
			if _, isObj := propVal.(map[string]any); !isObj {
				t.Errorf("Tool %s property %s is not an object, got %T: %v", name, propName, propVal, propVal)
			}
		}
	}
}
