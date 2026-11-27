package document

import (
	"strings"
	"testing"

	"github.com/1BlackSmith/cv-generator/internal/model"
)

func TestRendererEscapesUserContent(t *testing.T) {
	renderer, err := NewRenderer()
	if err != nil {
		t.Fatal(err)
	}
	output, err := renderer.Render(model.Resume{
		Locale: "en", Name: `<script>alert("xss")</script>`, Position: "Engineer",
		Photo: "javascript:alert(1)", Contacts: model.Contacts{LinkedIn: "javascript:alert(1)"},
	})
	if err != nil {
		t.Fatal(err)
	}
	html := string(output)
	if strings.Contains(html, `<script>alert`) || strings.Contains(html, `href="javascript:`) || strings.Contains(html, `src="javascript:`) {
		t.Fatalf("unsafe content reached HTML: %s", html)
	}
	if !strings.Contains(html, "&lt;script&gt;") {
		t.Fatal("candidate name was not HTML-escaped")
	}
}

func TestRendererInjectsContentSecurityPolicy(t *testing.T) {
	renderer, err := NewRenderer()
	if err != nil {
		t.Fatal(err)
	}
	for _, source := range []string{
		`<!doctype html><HTML><HEAD data-theme="test"><style>body{color:red}</style></HEAD><body>{{.Resume.Name}}</body></HTML>`,
		`<main>{{.Resume.Name}}</main>`,
	} {
		compiled, err := renderer.Compile([]byte(source))
		if err != nil {
			t.Fatal(err)
		}
		output, err := renderer.RenderCompiled(model.Resume{Name: "Preview"}, compiled)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(output), `Content-Security-Policy`) {
			t.Fatalf("CSP was not injected into %q", source)
		}
	}
}
