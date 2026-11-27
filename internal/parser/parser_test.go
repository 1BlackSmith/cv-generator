package parser

import "testing"

func TestParseRawResume(t *testing.T) {
	source := `Example Candidate
Software Engineer
Canada
[candidate@example.com](mailto:candidate@example.com)
linkedin.com/in/example-candidate
github.com/example-candidate

SUMMARY

Backend engineer building production systems.

SKILLS

Backend: Go, Node.js, PostgreSQL
AI Systems: LangGraph, RAG

EXPERIENCE

Example Company
Senior Backend Engineer
March 2021 - Present
Ottawa, Canada

* Improved search response times.
* Built an event-driven platform.

Stack: Go, PostgreSQL, NATS

PROJECTS

RAG Assistant

* Built an OCR and hybrid search pipeline.

EDUCATION

Example University — Computer Science

September 2015 - June 2019

LANGUAGES

English — Native
French — B2`

	resume, err := Parse(source, "")
	if err != nil {
		t.Fatal(err)
	}
	if resume.Name != "Example Candidate" || resume.Locale != "en" {
		t.Fatalf("unexpected identity: %#v", resume)
	}
	if resume.Contacts.Email != "candidate@example.com" || len(resume.Skills) != 2 {
		t.Fatalf("contacts or skills were not parsed: %#v", resume)
	}
	if len(resume.Experience) != 1 || resume.Experience[0].Stack != "Go, PostgreSQL, NATS" {
		t.Fatalf("experience was not parsed: %#v", resume.Experience)
	}
	if len(resume.Projects) != 1 || len(resume.Education) != 1 || len(resume.Languages) != 2 {
		t.Fatalf("sections were not parsed: %#v", resume)
	}
}
