---
name: candidate-profile-collector
description: Use when collecting or updating candidate profile data for a CV: experience, education, skills, projects, workplaces, achievements, contacts, and job preferences; writes structured facts into profile.
---

# Candidate Profile Collector

Use this skill when the user wants to collect, enrich, or update source data about a job seeker before generating a CV.

## Goal

Build the most complete factual candidate profile possible and store it under `profile/`, which is intentionally gitignored because it can contain private data.

Default profile file: `profile/candidate-profile.md`.

## Rules

- Do not invent facts, dates, metrics, employer names, technologies, education, or achievements.
- Preserve the user's wording when it contains important nuance, but normalize duplicated or fragmented facts into a structured profile.
- Ask follow-up questions when information is missing, vague, contradictory, or too generic for a strong CV.
- Collect maximum useful detail before suggesting resume wording.
- If the user provides files, notes, links, or raw text, extract facts from them and merge them into the profile.
- Mark unknown data as `Unknown` rather than guessing.
- Keep sensitive data only in `profile/` unless the user explicitly asks to place it elsewhere.

## Workflow

1. Check whether `profile/candidate-profile.md` exists.
2. If it exists, read it and preserve all existing facts unless the user corrects them.
3. If it does not exist, create it with the profile structure below.
4. Interview the user in small batches of focused questions.
5. After each useful answer, update `profile/candidate-profile.md`.
6. End with a short list of missing high-value details that would improve future CV tailoring.

## Profile Structure

Use this structure in `profile/candidate-profile.md`:

```markdown
# Candidate Profile

## Personal
- Full name:
- Location:
- Contacts:
- Links:

## Target Roles
- Desired positions:
- Desired industries/domains:
- Preferred employment format:
- Relocation/remote preferences:
- Salary expectations:

## Professional Summary Source Facts
- Years of experience:
- Main specialization:
- Strongest domains:
- Strongest technical/business strengths:
- Notable scale, metrics, or impact:

## Skills
### Hard Skills
-

### Tools And Technologies
-

### Soft Skills
-

### Languages
-

## Experience
### Company, Role, Dates
- Location/format:
- Product/domain:
- Team size and role scope:
- Responsibilities:
- Achievements and metrics:
- Technologies/tools:
- Reason for leaving or transition context:

## Projects
### Project Name
- Context:
- Candidate role:
- Problem:
- Actions:
- Result:
- Technologies/tools:

## Education
- Institution:
- Degree/program:
- Dates:
- Relevant courses or achievements:

## Certifications And Courses
-

## Awards, Publications, Talks
-

## Preferences And Constraints
-

## Gaps, Risks, Clarifications Needed
-

## Source Notes
-
```

## Question Bank

Use these questions as needed. Do not ask all questions at once.

- What target role or roles should the CV support?
- Which companies, roles, and dates should be included?
- For each role, what product or business problem did you work on?
- What was your exact responsibility and decision-making scope?
- What measurable results can be stated: revenue, cost, speed, conversion, reliability, volume, team size, users, transactions, automation, reduced manual work?
- Which tools, technologies, methods, or processes did you use?
- What were your strongest achievements at each workplace?
- What education, courses, certificates, languages, publications, or awards should be included?
- Which facts should be omitted or treated carefully?
- What kind of vacancies should this profile be optimized for later?

## Output Style

When updating the profile, keep the user-facing response brief:

- State which profile sections were updated.
- List the most important missing details.
- Ask the next 3-7 questions that would add the most value.
