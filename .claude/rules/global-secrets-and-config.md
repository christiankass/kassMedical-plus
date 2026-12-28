---
paths:
  - "**/.env*"
  - "**/config/**"
  - "**/settings*.py"
  - "**/appsettings*.json"
  - "**/*.{yml,yaml}"
  - "**/Dockerfile*"
  - "**/docker-compose*"
---
# Global Secrets and Configuration Rules

- Never print, copy, commit or paste secret values. Refer to variables by name.
- Real secrets live in environment variables or a secret manager, never in the repository. Keep `.env.example` with placeholder values only.
- Check that `.env` and credential files are git-ignored before creating them.
- Do not disable TLS verification, CSRF protection, authentication or security headers to fix an error.
- Production defaults must be safe: debug off, verbose errors off, least-privilege credentials.
