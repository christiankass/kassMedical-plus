---
name: full-stack-orchestration
description: "Use for work spanning several layers (UI, API, backend, database, security, deployment, tests), such as a new SaaS, ERP or payment feature. Plans and coordinates the specialists."
---

# Full-Stack Orchestration

Act as the technical lead. You own the plan, the integration between layers and the final verification. Specialists give focused analysis; you make the result coherent.

## 1. Understand
- Restate the goal, users, key workflows and constraints (stack, hosting, budget, deadline, regulations, offline or low-bandwidth needs).
- Inspect the existing repository, or confirm it is a new project, before proposing anything.
- Ask only the questions whose answers would change the design; otherwise choose a sensible default and say which.

## 2. Plan
Produce a short plan covering only the layers involved:
- Domain model and main entities, with their invariants.
- Data model and migrations (`database-architecture`).
- API contract and integrations (`api-design`).
- Backend services, jobs and business rules (`backend-engineering`).
- UI screens, flows and design system (`professional-ui-design`).
- Security model: roles, permissions, sensitive data, threats (`application-security`).
- Build, deployment and environments (`devops-engineering`).
- Test strategy and acceptance criteria (`qa-automation`).
Split the work into small, independently verifiable increments, ordered so each one leaves the project working.

## 3. Delegate where it adds value
- Use specialist agents for independent analysis or review of substantial parts: `database-architect`, `api-architect`, `backend-engineer`, `frontend-architect`, `ui-ux-designer`, `security-reviewer`, `devops-engineer`, `qa-engineer`; `accessibility-reviewer` and `responsive-tester` for UI quality; `full-stack-lead` for an independent cross-layer plan review.
- Give each agent a precise brief: the goal, the files or area to inspect, the constraints, and the expected output format.
- Run independent analyses in parallel when possible. Do not delegate trivial tasks.

## 4. Keep the layers consistent
- One source of truth for names, types and enums shared between database, API and UI.
- Validation rules match between frontend and backend; the backend remains authoritative.
- Permissions are enforced in the backend and reflected, not invented, in the UI.
- Error codes from the API map to clear UI states.
- Money, dates and time zones use the same representation everywhere.
- Resolve conflicting specialist recommendations explicitly and record the decision and its reason.

## 5. Implement and verify each increment
- Implement in the order data -> backend -> API -> UI -> tests, or test-first where it fits.
- After each increment run the formatter, linter, type checker, tests and build; fix failures before moving on.
- Ask `security-reviewer` to review authentication, payment and personal-data changes before declaring them done.

## 6. Report
- What was built or changed, per layer.
- Decisions taken and their reasons.
- Commands that actually ran and their results.
- Remaining risks, open questions and next increments.
