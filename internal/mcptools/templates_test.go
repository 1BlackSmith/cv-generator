package mcptools

import (
	"context"
	"testing"
	"time"

	"github.com/1BlackSmith/cv-generator/internal/templates"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestListTemplatesToolReturnsSelectableMetadata(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	server := mcp.NewServer(&mcp.Implementation{Name: "folio-cv"}, nil)
	AddListTemplates(server, func(context.Context) ([]templates.Metadata, error) {
		return []templates.Metadata{{
			ID: "12345678-1234-4234-9234-123456789abc", Name: "Folio Default",
			Locale: "all", IsDefault: true, CreatedAt: time.Unix(0, 0).UTC(),
		}}, nil
	})
	clientTransport, serverTransport := mcp.NewInMemoryTransports()
	serverSession, err := server.Connect(ctx, serverTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer serverSession.Close()
	client := mcp.NewClient(&mcp.Implementation{Name: "test"}, nil)
	session, err := client.Connect(ctx, clientTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()

	discovery, err := session.ListTools(ctx, &mcp.ListToolsParams{})
	if err != nil {
		t.Fatal(err)
	}
	if len(discovery.Tools) != 1 || discovery.Tools[0].Name != "list_templates" {
		t.Fatalf("unexpected tools: %#v", discovery.Tools)
	}
	result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "list_templates"})
	if err != nil {
		t.Fatal(err)
	}
	output, ok := result.StructuredContent.(map[string]any)
	if result.IsError || !ok || len(result.Content) == 0 {
		t.Fatalf("missing template catalog: %#v", result)
	}
	items, ok := output["templates"].([]any)
	if !ok || len(items) != 1 {
		t.Fatalf("unexpected template catalog: %#v", output)
	}
	item, ok := items[0].(map[string]any)
	if !ok || item["id"] != "12345678-1234-4234-9234-123456789abc" ||
		item["name"] != "Folio Default" || item["locale"] != "all" || item["isDefault"] != true {
		t.Fatalf("unexpected template metadata: %#v", items[0])
	}
}
