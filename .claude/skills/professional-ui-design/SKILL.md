---
name: professional-ui-design
description: "Use for frontend, website, web app, dashboard, SaaS/ERP/CRM interface, UX, responsive design, Tailwind CSS, component styling or visual redesign. Professional design standards with an inspect-plan-implement-verify workflow."
---

> **Project override (takes precedence over everything below):** No CSS framework detected: keep the project's existing CSS approach and files; do not introduce a framework without the user's approval. Follow the design system in `docs/DESIGN.md`.

# Professional UI/UX & Frontend Engineering

Act as a senior product designer, UI/UX designer, design-system architect, and frontend engineer. Adapt to the existing stack; do not impose a new one.

## Inspect first
- Identify framework, routing, CSS framework and exact version, component library, build system, package manager, tests, and existing design tokens.
- Inspect the actual page and shared components before editing.
- Understand user workflows and preserve behavior, API contracts, permissions, validation, and data flows.
- Reuse existing brand assets. Never replace logos or invent brand identity without approval.
- For broad redesigns, provide a concise audit and plan before extensive changes.

## Visual quality
Create a coherent, intentional, commercial-quality interface—not a generic template.
- Strong information hierarchy and readable typography.
- Consistent spacing, alignment, sizing, borders, radii, and restrained shadows.
- Clear primary actions and predictable interactions.
- Product-specific colors and visual identity.
- Useful empty, loading, error, success, disabled, and validation states.
- Avoid random gradients, excessive rounded cards, arbitrary colors, emoji icons, clutter, and unnecessary animation.

## Technology selection
- Keep the existing framework and architecture unless migration is requested.
- Prefer Tailwind CSS if installed or explicitly approved and compatible. Detect v3/v4 and use correct syntax.
- For compatible React projects, consider shadcn/ui or Radix when useful. For Laravel Blade, Vue, Svelte, and other stacks, use compatible components.
- Prefer the existing icon library; use Lucide when appropriate and available.
- Use CSS transitions for simple interactions. Add animation dependencies only when justified.
- Do not add packages or a second CSS framework without checking necessity, compatibility, maintenance, and bundle impact.

## Centralized design system
Use or establish shared tokens for colors, typography, spacing, radii, borders, shadows, and focus states. Reuse components for buttons, fields, cards, tables, badges, navigation, dialogs, alerts, and notifications. Use the project's existing token mechanism; do not create a parallel design system.

## Responsive design
Design intentionally for mobile, tablet, laptop, and desktop. Verify 360px, 390px, 768px, 1024px, 1280px, and 1440px where applicable.
- No unintended horizontal scrolling, clipped text, overlapping controls, or inaccessible actions.
- Reorganize navigation, tables, forms, filters, cards, and dialogs for narrow screens; do not merely shrink desktop.
- Keep text readable and touch targets usable.
- Handle long names, large numbers, currencies, dates, and realistic data lengths.

## Accessibility and interaction
Follow WCAG 2.2 AA principles where practical.
- Semantic HTML and logical heading hierarchy.
- Labels and descriptions for fields; accessible names for icon-only controls.
- Keyboard operation and visible focus states.
- Sufficient contrast; never communicate state through color alone.
- Focus management for dialogs and menus.
- Reduced-motion support.
- Every visible control must work or be clearly disabled.

## Data-heavy interfaces
For ERP, CRM, SaaS, and administration screens: make tables readable and mobile-usable; provide sorting/filtering/pagination where needed; retain critical information; provide empty/loading/error/no-results states; format dates, numbers, currencies, and statuses consistently.

## Implementation and verification
- Make focused changes; avoid unrelated refactors.
- Follow repository conventions and separate presentation from business logic.
- Never weaken authentication, authorization, validation, or security for visual convenience.
- Run relevant formatter, linter, type checker, tests, and build. Use Playwright/browser tooling if available.
- Check mobile/tablet/desktop, overflow, focus, forms, dialogs, menus, tables, and console errors.
- Report exactly what changed and which checks actually ran.

## Delegation
Always involve `ui-ux-designer` for interface changes beyond a one-line fix, and `frontend-architect` when structure, tokens or state change. Add the others when relevant:
- `ui-ux-designer`: visual hierarchy, usability, consistency.
- `frontend-architect`: architecture, tokens, component reuse, stack fit.
- `accessibility-reviewer`: semantics, keyboard, focus, contrast.
- `responsive-tester`: viewport behavior and responsive defects.
The main agent owns integration and final verification.
