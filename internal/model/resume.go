package model

type Resume struct {
	Locale     string       `json:"locale,omitempty" jsonschema:"Template language: ru or en"`
	Photo      string       `json:"photo,omitempty" jsonschema:"PNG, JPEG, or WebP data URI"`
	Name       string       `json:"name" jsonschema:"Candidate full name"`
	Position   string       `json:"position,omitempty" jsonschema:"Target position"`
	Location   string       `json:"location,omitempty" jsonschema:"Candidate location"`
	Contacts   Contacts     `json:"contacts,omitempty"`
	Summary    string       `json:"summary,omitempty"`
	Skills     []Skill      `json:"skills,omitempty"`
	Experience []Experience `json:"experience,omitempty"`
	Projects   []Project    `json:"projects,omitempty"`
	Education  []Education  `json:"education,omitempty"`
	Languages  []Language   `json:"languages,omitempty"`
}

type Contacts struct {
	Email    string `json:"email,omitempty"`
	LinkedIn string `json:"linkedin,omitempty"`
	GitHub   string `json:"github,omitempty"`
}

type Skill struct {
	Category string `json:"category,omitempty"`
	Items    string `json:"items"`
}

type Experience struct {
	Company     string `json:"company"`
	Role        string `json:"role"`
	Period      string `json:"period"`
	Location    string `json:"location,omitempty"`
	Description string `json:"description,omitempty" jsonschema:"Achievements separated by newlines"`
	Stack       string `json:"stack,omitempty"`
}

type Project struct {
	Name        string `json:"name"`
	Link        string `json:"link,omitempty"`
	Description string `json:"description,omitempty"`
}

type Education struct {
	Institution string `json:"institution"`
	Degree      string `json:"degree,omitempty"`
	Period      string `json:"period,omitempty"`
}

type Language struct {
	Name  string `json:"name"`
	Level string `json:"level,omitempty"`
}
