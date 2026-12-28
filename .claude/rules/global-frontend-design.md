---
paths:
  - "**/*.{tsx,jsx,vue,svelte,astro,html,css,scss,sass,less}"
  - "**/*.blade.php"
  - "**/tailwind.config.*"
  - "**/components/**"
---
# Global Frontend Rules

- Inspect the installed framework and exact CSS/tool versions before writing code.
- Follow existing architecture and brand identity.
- Prefer shared design tokens and reusable components.
- Avoid arbitrary values when design tokens exist.
- Do not introduce duplicate CSS frameworks or dependencies without justification.
- Use semantic, accessible markup and keyboard-operable controls.
- Build intentional mobile layouts; prevent overflow, clipping, and overlap.
- Preserve business logic, API behavior, authorization, and validation.
- Test relevant viewports and interactions when browser tooling is available.
