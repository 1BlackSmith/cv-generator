package mcptools

import (
	"context"

	"github.com/1BlackSmith/cv-generator/internal/templates"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type templateList struct {
	Templates []templates.Metadata `json:"templates" jsonschema:"Active templates in the Folio gallery"`
}

func AddListTemplates(server *mcp.Server, list func(context.Context) ([]templates.Metadata, error)) {
	mcp.AddTool(server, &mcp.Tool{
		Name:        "list_templates",
		Description: "List active templates in the Folio gallery. Show the names and languages so the user can choose, then pass the selected id as templateId to generate_cv.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
	}, func(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, templateList, error) {
		items, err := list(ctx)
		if err != nil {
			return nil, templateList{}, err
		}
		return nil, templateList{Templates: items}, nil
	})
}
