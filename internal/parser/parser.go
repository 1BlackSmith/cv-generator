package parser

import (
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/1BlackSmith/cv-generator/internal/model"
)

const maxPhotoSize = 4 << 20

var (
	markdownLinkRE = regexp.MustCompile(`\[([^\]]+)]\((mailto:)?[^)]+\)`)
	boldRE         = regexp.MustCompile(`(\*\*([^*]+)\*\*|__([^_]+)__)`)
	paragraphRE    = regexp.MustCompile(`\n\s*\n`)
	periodRE       = regexp.MustCompile(`(?i)(present|current|now|настоящее время|сейчас|\b(19|20)\d{2}\b).*(-|–|—|to|по|present|current|now|настоящее время|сейчас|\b(19|20)\d{2}\b)`)
	bulletRE       = regexp.MustCompile(`^\s*([-*•]|\d+[.)])\s+`)
	skillRE        = regexp.MustCompile(`^(.+?)(:|\s+[—–]\s+)(.+)$`)
	contactEmailRE = regexp.MustCompile(`^[^\s@]+@[^\s@]+\.[^\s@]+$`)
	photoDataRE    = regexp.MustCompile(`(?i)^data:image/(png|jpeg|webp);base64,`)
	projectLinkRE  = regexp.MustCompile(`(?i)^(https?://|[\w.-]+\.[a-z]{2,}/)`)
)

var sectionAliases = map[string]string{
	"SUMMARY": "summary", "PROFILE": "summary", "О СЕБЕ": "summary", "ОБО МНЕ": "summary",
	"SKILLS": "skills", "НАВЫКИ": "skills",
	"EXPERIENCE": "experience", "ОПЫТ": "experience", "ОПЫТ РАБОТЫ": "experience",
	"PET PROJECTS": "projects", "PROJECTS": "projects", "ПРОЕКТЫ": "projects", "ПЕТ-ПРОЕКТЫ": "projects",
	"EDUCATION": "education", "ОБРАЗОВАНИЕ": "education",
	"LANGUAGES": "languages", "ЯЗЫКИ": "languages",
}

func Parse(source, requestedLocale string) (model.Resume, error) {
	if strings.TrimSpace(source) == "" {
		return model.Resume{}, errors.New("resume content is empty")
	}
	sections := splitSections(source)
	header := parseHeader(sections["header"])
	if header.Name == "" {
		return model.Resume{}, errors.New("could not determine the candidate name from the first line")
	}
	locale := requestedLocale
	if locale == "" {
		locale = "ru"
		upper := strings.ToUpper(source)
		for _, heading := range []string{"SUMMARY", "SKILLS", "EXPERIENCE", "EDUCATION", "LANGUAGES"} {
			if strings.Contains(upper, heading) {
				locale = "en"
				break
			}
		}
	}

	header.Locale = locale
	header.Summary = joinCleanLines(sections["summary"])
	header.Skills = parseSkills(sections["skills"])
	header.Experience = parseExperience(sections["experience"])
	header.Projects = parseProjects(sections["projects"])
	header.Education = parseEducation(sections["education"])
	header.Languages = parseLanguages(sections["languages"])
	return header, nil
}

func LoadPhoto(source string) (string, error) {
	if source == "" {
		return "", nil
	}
	if photoDataRE.MatchString(source) {
		if len(source) > maxPhotoSize*4/3+128 {
			return "", errors.New("photo must be smaller than 4 MB")
		}
		return source, nil
	}
	mimeTypes := map[string]string{".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".png": "image/png", ".webp": "image/webp"}
	mimeType := mimeTypes[strings.ToLower(filepath.Ext(source))]
	if mimeType == "" {
		return "", errors.New("photo must be a JPG, PNG, or WebP file")
	}
	file, err := os.Open(source)
	if err != nil {
		return "", fmt.Errorf("open photo: %w", err)
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return "", fmt.Errorf("stat photo: %w", err)
	}
	if info.Size() > maxPhotoSize {
		return "", errors.New("photo must be smaller than 4 MB")
	}
	data, err := os.ReadFile(source)
	if err != nil {
		return "", fmt.Errorf("read photo: %w", err)
	}
	return "data:" + mimeType + ";base64," + base64.StdEncoding.EncodeToString(data), nil
}

func splitSections(source string) map[string]string {
	parts := map[string][]string{"header": {}}
	current := "header"
	for _, rawLine := range strings.Split(strings.ReplaceAll(source, "\r", ""), "\n") {
		heading := strings.ToUpper(strings.TrimSuffix(strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(rawLine), "#")), ":"))
		if section, ok := sectionAliases[heading]; ok {
			current = section
			continue
		}
		parts[current] = append(parts[current], rawLine)
	}
	result := make(map[string]string, len(parts))
	for key, lines := range parts {
		result[key] = strings.TrimSpace(strings.Join(lines, "\n"))
	}
	return result
}

func parseHeader(value string) model.Resume {
	lines := cleanLines(value)
	var email, linkedIn, gitHub string
	identity := make([]string, 0, len(lines))
	for _, line := range lines {
		switch {
		case contactEmailRE.MatchString(line):
			email = line
		case strings.Contains(strings.ToLower(line), "linkedin.com") || strings.HasPrefix(strings.ToLower(line), "linkedin:"):
			linkedIn = regexp.MustCompile(`(?i)^linkedin:\s*`).ReplaceAllString(line, "")
		case strings.Contains(strings.ToLower(line), "github.com") || strings.HasPrefix(strings.ToLower(line), "github:"):
			gitHub = regexp.MustCompile(`(?i)^github:\s*`).ReplaceAllString(line, "")
		default:
			identity = append(identity, line)
		}
	}
	resume := model.Resume{Contacts: model.Contacts{Email: email, LinkedIn: linkedIn, GitHub: gitHub}}
	if len(identity) > 0 {
		resume.Name = identity[0]
	}
	if len(identity) > 1 {
		resume.Position = identity[1]
	}
	if len(identity) > 2 {
		resume.Location = strings.Join(identity[2:], ", ")
	}
	return resume
}

func parseSkills(value string) []model.Skill {
	var result []model.Skill
	for _, group := range paragraphs(value) {
		for _, line := range group {
			matches := skillRE.FindStringSubmatch(line)
			if len(matches) == 4 {
				result = append(result, model.Skill{Category: cleanText(matches[1]), Items: cleanText(matches[3])})
			} else if item := cleanText(line); item != "" {
				result = append(result, model.Skill{Items: item})
			}
		}
	}
	return result
}

func parseExperience(value string) []model.Experience {
	var result []model.Experience
	var current *model.Experience
	for _, group := range paragraphs(value) {
		periodIndex := -1
		hasBullet := false
		for index, line := range group {
			if periodRE.MatchString(line) {
				periodIndex = index
			}
			hasBullet = hasBullet || bulletRE.MatchString(line)
		}
		if len(group) >= 3 && periodIndex >= 0 && !hasBullet {
			if current != nil {
				result = append(result, *current)
			}
			current = &model.Experience{
				Company:  cleanText(group[0]),
				Role:     cleanText(strings.Join(group[1:periodIndex], " / ")),
				Period:   cleanText(group[periodIndex]),
				Location: cleanText(strings.Join(group[periodIndex+1:], ", ")),
			}
			continue
		}
		if current == nil {
			continue
		}
		for _, line := range group {
			lower := strings.ToLower(strings.TrimSpace(line))
			if strings.HasPrefix(lower, "stack:") || strings.HasPrefix(lower, "стек:") || strings.HasPrefix(lower, "tools:") || strings.HasPrefix(lower, "инструменты:") {
				_, stack, _ := strings.Cut(line, ":")
				current.Stack = cleanText(stack)
				continue
			}
			if description := cleanText(line); description != "" {
				if current.Description != "" {
					current.Description += "\n"
				}
				current.Description += description
			}
		}
	}
	if current != nil {
		result = append(result, *current)
	}
	return result
}

func parseProjects(value string) []model.Project {
	groups := paragraphs(value)
	var result []model.Project
	for index := 0; index < len(groups); {
		group := groups[index]
		if len(group) != 1 || bulletRE.MatchString(group[0]) {
			index++
			continue
		}
		project := model.Project{Name: cleanText(group[0])}
		index++
		for index < len(groups) {
			group = groups[index]
			if len(group) == 1 && !bulletRE.MatchString(group[0]) {
				break
			}
			for _, line := range group {
				if projectLinkRE.MatchString(line) {
					project.Link = cleanText(line)
				} else if text := cleanText(line); text != "" {
					if project.Description != "" {
						project.Description += "\n"
					}
					project.Description += text
				}
			}
			index++
		}
		result = append(result, project)
	}
	return result
}

func parseEducation(value string) []model.Education {
	groups := paragraphs(value)
	var result []model.Education
	for index := 0; index < len(groups); index++ {
		lines := groups[index]
		periodIndex := -1
		for lineIndex, line := range lines {
			if periodRE.MatchString(line) {
				periodIndex = lineIndex
				break
			}
		}
		detailLines := append([]string(nil), lines...)
		period := ""
		if periodIndex >= 0 {
			period = cleanText(lines[periodIndex])
			detailLines = append(detailLines[:periodIndex], detailLines[periodIndex+1:]...)
		} else if index+1 < len(groups) && len(groups[index+1]) == 1 && periodRE.MatchString(groups[index+1][0]) {
			index++
			period = cleanText(groups[index][0])
		}
		details := strings.Join(detailLines, " ")
		separator := regexp.MustCompile(`\s+[—–]\s+`).FindStringIndex(details)
		entry := model.Education{Institution: cleanText(details), Period: period}
		if separator != nil {
			entry.Institution = cleanText(details[:separator[0]])
			entry.Degree = cleanText(details[separator[1]:])
		}
		if entry.Institution != "" || entry.Degree != "" {
			result = append(result, entry)
		}
	}
	return result
}

func parseLanguages(value string) []model.Language {
	var result []model.Language
	separatorRE := regexp.MustCompile(`\s+(—|–|-)\s+`)
	for _, line := range cleanLines(value) {
		parts := separatorRE.Split(line, 2)
		language := model.Language{Name: cleanText(parts[0])}
		if len(parts) > 1 {
			language.Level = cleanText(parts[1])
		}
		result = append(result, language)
	}
	return result
}

func paragraphs(value string) [][]string {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	var result [][]string
	for _, paragraph := range paragraphRE.Split(value, -1) {
		if lines := cleanLines(paragraph); len(lines) > 0 {
			result = append(result, lines)
		}
	}
	return result
}

func cleanLines(value string) []string {
	var result []string
	for _, line := range strings.Split(value, "\n") {
		if line = cleanInlineMarkdown(line); line != "" {
			result = append(result, line)
		}
	}
	return result
}

func joinCleanLines(value string) string {
	return strings.Join(cleanLines(value), "\n")
}

func cleanInlineMarkdown(value string) string {
	value = markdownLinkRE.ReplaceAllString(value, "$1")
	value = boldRE.ReplaceAllStringFunc(value, func(match string) string {
		return strings.Trim(match, "*_")
	})
	return strings.TrimSpace(value)
}

func cleanText(value string) string {
	return strings.TrimSpace(bulletRE.ReplaceAllString(cleanInlineMarkdown(value), ""))
}
