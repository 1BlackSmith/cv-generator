---
name: vacancy-tailoring-brief
description: Use when tailoring summary bullets, experience bullets, and skills to a specific vacancy using profile data; does not generate a final resume and instead produces a tailoring brief or asks clarifying questions.
---

# Vacancy Tailoring Brief

Use this skill when the user provides a vacancy, job description, or target role and asks to adapt profile data for it.

## Goal

Prepare targeted content blocks from `profile/candidate-profile.md` for a specific vacancy:

- summary bullets;
- experience bullets for relevant workplaces;
- skills grouped to match the vacancy;
- missing evidence and clarification questions.

This skill must not generate a complete resume, PDF, or final CV document unless the user explicitly asks for that in a separate step.

## Rules

- Read `profile/candidate-profile.md` first.
- Use only facts from the profile and the vacancy text.
- Do not invent achievements, metrics, employers, tools, dates, titles, or responsibilities.
- If the profile lacks evidence for an important vacancy requirement, ask questions instead of filling the gap.
- Prefer concrete, result-oriented bullets over generic descriptions.
- Keep vacancy-specific wording, but avoid copying the vacancy text verbatim when describing the candidate.
- Surface risks honestly: missing must-have skills, unclear seniority, weak proof, or contradictory facts.
- Do not format a full resume. Produce a tailoring brief only.

## Workflow

1. Read `profile/candidate-profile.md`.
2. Parse the vacancy into must-have requirements, nice-to-have requirements, responsibilities, domain signals, keywords, and seniority expectations.
3. Map profile evidence to each important vacancy requirement.
4. Identify missing facts and ask clarifying questions if needed.
5. Produce a tailoring brief with the sections below.
6. If evidence is too weak, stop after questions and explain what is missing.

## Tailoring Brief Structure

Use this structure in the response:

```markdown
## Vacancy Match
- Target role:
- Strong matches:
- Partial matches:
- Missing or unclear evidence:

## Summary Bullet Options
-
-
-

## Experience Bullet Options
### Company, Role
-
-
-

## Skills To Highlight
### Primary
-

### Supporting
-

### Avoid Or Deprioritize
-

## Keywords To Include Carefully
-

## Questions Before Final Resume
-
```

## Bullet Writing Guidance

Use this shape for experience bullets when possible:

```text
Did X for Y context, using Z, resulting in measurable or observable impact.
```

Good bullets should include at least two of these elements:

- action;
- business or technical context;
- tools or methods;
- scale;
- measurable result;
- stakeholder or team scope.

## When To Ask Questions Instead Of Writing

Ask questions before producing bullets when:

- the vacancy has must-have requirements absent from the profile;
- achievements are listed without measurable or observable outcomes;
- experience dates, role scope, or seniority are unclear;
- the vacancy is in a domain not represented in the profile;
- the user asks for a role change and transferable evidence is not obvious.
