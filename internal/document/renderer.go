package document

import (
	"bytes"
	"embed"
	"html/template"
	"net/url"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/1BlackSmith/cv-generator/internal/model"
)

//go:embed template.html
var templateFiles embed.FS

type Renderer struct {
	functions       template.FuncMap
	defaultTemplate *CompiledTemplate
	defaultSource   []byte
}

type CompiledTemplate struct{ template *template.Template }

type labels struct {
	DocumentTitle   string
	Contacts        string
	Skills          string
	Languages       string
	DefaultPosition string
	About           string
	Experience      string
	Tools           string
	Projects        string
	Education       string
}

type view struct {
	Resume model.Resume
	Labels labels
}

var safePhotoRE = regexp.MustCompile(`(?i)^data:image/(png|jpeg|webp);base64,[a-z0-9+/=]+$`)
var headTagRE = regexp.MustCompile(`(?i)<head(?:\s[^>]*)?>`)

var contentSecurityPolicy = []byte(`<meta http-equiv="Content-Security-Policy" content="default-src 'none'; img-src data:; style-src 'unsafe-inline'; script-src 'none'; frame-src 'none'">`)

func NewRenderer() (*Renderer, error) {
	functions := template.FuncMap{
		"initials": initials,
		"lines":    lines,
		"webURL":   webURL,
		"mailURL":  func(value string) template.URL { return template.URL("mailto:" + url.PathEscape(value)) }, // #nosec G203 -- escaped mailto only
		"displayURL": func(value string) string {
			return strings.TrimPrefix(strings.TrimPrefix(value, "https://"), "http://")
		},
		"photoURL": func(value string) template.URL {
			if safePhotoRE.MatchString(value) {
				return template.URL(value) // #nosec G203 -- restricted to image data URIs
			}
			return ""
		},
		"fallback": func(value, fallback string) string {
			if strings.TrimSpace(value) == "" {
				return fallback
			}
			return value
		},
	}
	source, err := templateFiles.ReadFile("template.html")
	if err != nil {
		return nil, err
	}
	renderer := &Renderer{functions: functions, defaultSource: source}
	compiled, err := renderer.Compile(source)
	if err != nil {
		return nil, err
	}
	renderer.defaultTemplate = compiled
	return renderer, nil
}

func (r *Renderer) Render(resume model.Resume) ([]byte, error) {
	return r.RenderCompiled(resume, r.defaultTemplate)
}

func (r *Renderer) Compile(source []byte) (*CompiledTemplate, error) {
	parsed, err := template.New("resume").Funcs(r.functions).Parse(string(source))
	if err != nil {
		return nil, err
	}
	return &CompiledTemplate{template: parsed}, nil
}

func (r *Renderer) DefaultSource() []byte {
	return append([]byte(nil), r.defaultSource...)
}

func (r *Renderer) RenderCompiled(resume model.Resume, compiled *CompiledTemplate) ([]byte, error) {
	locale := resume.Locale
	if locale != "en" {
		locale = "ru"
	}
	resume.Locale = locale
	data := view{Resume: resume, Labels: localizedLabels(locale)}
	var output bytes.Buffer
	if err := compiled.template.Execute(&output, data); err != nil {
		return nil, err
	}
	html := output.Bytes()
	if head := headTagRE.FindIndex(html); head != nil {
		secured := make([]byte, 0, len(html)+len(contentSecurityPolicy))
		secured = append(secured, html[:head[1]]...)
		secured = append(secured, contentSecurityPolicy...)
		html = append(secured, html[head[1]:]...)
	} else {
		html = append(append([]byte(nil), contentSecurityPolicy...), html...)
	}
	return html, nil
}

func localizedLabels(locale string) labels {
	if locale == "en" {
		return labels{
			DocumentTitle: "Resume", Contacts: "Contacts", Skills: "Skills", Languages: "Languages",
			DefaultPosition: "Target position", About: "Profile", Experience: "Experience", Tools: "Tools",
			Projects: "Projects", Education: "Education",
		}
	}
	return labels{
		DocumentTitle: "Резюме", Contacts: "Контакты", Skills: "Навыки", Languages: "Языки",
		DefaultPosition: "Желаемая позиция", About: "Обо мне", Experience: "Опыт", Tools: "Инструменты",
		Projects: "Проекты", Education: "Образование",
	}
}

func initials(name string) string {
	parts := strings.Fields(name)
	var result strings.Builder
	for index := 0; index < len(parts) && index < 2; index++ {
		runeValue, _ := utf8.DecodeRuneInString(parts[index])
		result.WriteRune(runeValue)
	}
	if result.Len() == 0 {
		return "CV"
	}
	return strings.ToUpper(result.String())
}

func lines(value string) []string {
	var result []string
	for _, line := range strings.Split(value, "\n") {
		line = strings.TrimSpace(strings.TrimLeft(line, "-*• "))
		if line != "" {
			result = append(result, line)
		}
	}
	return result
}

func webURL(value string) template.URL {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	if !strings.HasPrefix(strings.ToLower(value), "http://") && !strings.HasPrefix(strings.ToLower(value), "https://") {
		value = "https://" + value
	}
	parsed, err := url.Parse(value)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return ""
	}
	return template.URL(parsed.String()) // #nosec G203 -- URL restricted to HTTP(S)
}
