---
paths:
  - "**/migrations/**"
  - "**/migrate/**"
  - "**/*.sql"
  - "**/schema.prisma"
  - "**/database/**"
  - "**/alembic/**"
---
# Global Database Change Rules

- Never edit a migration that may already have run in a shared or production environment; add a new one.
- Every migration must be reversible or state explicitly why it cannot be.
- Destructive changes (drop, rename, type narrowing) use expand-and-contract across releases, never in one step.
- Back-fill large tables in batches; avoid long locks on hot tables.
- Add indexes for new foreign keys and for the filters/sorts the code actually uses.
- Store money as integer minor units or exact DECIMAL, never floating point.
- Never run migrations or data changes against a non-local database without the user's explicit approval.
