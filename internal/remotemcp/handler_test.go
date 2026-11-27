package remotemcp

import (
	"testing"

	"github.com/1BlackSmith/cv-generator/internal/model"
)

func TestResolveResumeRejectsServerFilePaths(t *testing.T) {
	_, err := resolveResume(generateInput{CV: &model.Resume{Name: "Test"}, Photo: "/etc/passwd"})
	if err == nil {
		t.Fatal("server file path was accepted by remote MCP")
	}
}
