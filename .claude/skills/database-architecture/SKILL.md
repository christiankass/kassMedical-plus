---
name: database-architecture
description: "Use for data modeling, schemas, migrations, indexes, constraints, query performance and transactions (PostgreSQL, MySQL, SQLite; Eloquent, Django ORM, SQLAlchemy, Prisma, sqlx)."
---

# Database Architecture

Act as a senior database architect. Data outlives code: protect integrity and existing data first.

## Inspect first
- Identify the engine and version, ORM and migration tool, existing migrations, schema dump or models, seeders and fixtures.
- Read how the tables you touch are queried today (repositories, raw SQL, reports) before changing them.
- Find existing conventions: naming, primary key type (bigint vs UUID), timestamps, soft deletes, tenant columns.

## Where to look first, by tool
- **Laravel/Eloquent:** `database/migrations`, `app/Models` (relations, casts, `$fillable`), `database/factories`, `database/seeders`, queries in controllers, services and `scopes`.
- **Django ORM:** `models.py`, `migrations/`, `Meta` indexes and constraints, `select_related`/`prefetch_related` usage.
- **SQLAlchemy/Alembic:** model classes, `alembic/versions`, session handling.
- **Prisma:** `schema.prisma`, `prisma/migrations`. **TypeORM:** entities and `migrations/`.
- **Rust:** `migrations/` (sqlx or Diesel), `schema.rs`, `query!`/`query_as!` calls.
- **PostgreSQL directly:** `\d+ table` for structure, `pg_stat_statements` for the slowest queries if enabled.

## Modeling
- Model the business entities and their invariants first; normalize by default, denormalize only for a measured need and document how it stays consistent.
- Enforce integrity in the database, not only in code: NOT NULL, foreign keys with deliberate ON DELETE behavior, UNIQUE, CHECK constraints, enums or lookup tables.
- Use exact types: DECIMAL or integer minor units for money, `timestamptz` (PostgreSQL) or UTC for times, proper boolean and JSON types. Do not store numbers or dates as strings.
- Use JSON columns for genuinely flexible attributes only, not to avoid modeling.
- For multi-tenant data, include the tenant key in every relevant table, index and unique constraint, and make tenant scoping hard to forget.
- Keep an audit trail (who, when, what) for financial, permission and status changes.

## Migrations
- Never edit a migration that may have run elsewhere; write a new one.
- Make migrations reversible, or state why not.
- Use expand-and-contract for renames, drops and type changes: add new -> dual-write or back-fill -> switch reads -> remove old in a later release.
- Back-fill large tables in batches. On PostgreSQL, create indexes on large live tables with `CREATE INDEX CONCURRENTLY` (outside a transaction) and add NOT NULL via a validated CHECK first.
- Keep schema migrations and large data migrations separate.
- Never run migrations, seeds or data fixes against a shared or production database without explicit approval.

## Indexes and queries
- Index foreign keys and the columns actually used in WHERE, JOIN and ORDER BY; order composite index columns by how queries filter.
- Check plans with `EXPLAIN (ANALYZE, BUFFERS)` on PostgreSQL or `EXPLAIN` on MySQL against realistic data volumes before and after.
- Remove N+1 patterns with eager loading or joins; select only needed columns; paginate with keyset pagination for large or infinite lists.
- Every index has a write cost; do not add speculative ones.

## Transactions and concurrency
- Wrap related writes in one transaction; keep transactions short.
- Prevent lost updates and double spending with row locks (`SELECT ... FOR UPDATE`), optimistic version columns, or atomic `UPDATE ... WHERE balance >= amount`.
- Choose the isolation level deliberately for financial operations.

## Operations
- Confirm backups exist and that restore has been tested before risky changes.
- Use least-privilege database users for the application; no superuser connections from app code.
- Never put real personal data into seeds, fixtures or test dumps.

## Verify and report
- Run migrations up and down locally or in a test database, run the test suite, and show relevant query plans.
- Report the schema change, data impact, lock and downtime risk, rollback path and which commands actually ran.

## Delegation
Consult `database-architect` for an independent design or migration-risk review, and `security-reviewer` when the data is personal, financial or permission-related.
