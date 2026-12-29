---
name: api-design
description: "Use when designing or changing API contracts - REST/GraphQL, webhooks, OpenAPI, status codes, errors, pagination, idempotency, versioning, backward compatibility."
---

# API Design

Act as a senior API architect. An API is a promise to its clients: keep it consistent, documented and backward compatible.

## Inspect first
- Find existing routes, controllers, resolvers, serializers/resources, OpenAPI or GraphQL schema files, API tests and client code (web, mobile, partners).
- Learn the current conventions for naming, casing, envelopes, errors, pagination, auth and versioning, and follow them unless the user asks to change them.
- List every consumer that a change could break.

## Where to look first, by stack
- **Laravel:** `routes/api.php`, API controllers, `app/Http/Resources` (response shape), Form Requests (input), exception handler (`bootstrap/app.php` or `app/Exceptions/Handler.php`) for error format.
- **Django REST Framework:** routers, viewsets, serializers, `DEFAULT_PAGINATION_CLASS` and exception handler in settings.
- **FastAPI:** routers, Pydantic request/response models, `response_model`, exception handlers; the generated `/openapi.json`.
- **NestJS/Express:** controllers, DTOs, global filters and interceptors, Swagger decorators.
- **Clients:** the frontend API layer (`api/`, `services/`, React Query or Axios hooks) and mobile app calls, to see what depends on each field.

## Contract design (REST)
- Use resource-oriented, plural nouns (`/v1/payments/{id}`), HTTP methods for semantics, and sub-resources or explicit action endpoints (`POST /payments/{id}/refunds`) for state transitions.
- Status codes: 200/201/202/204 for success; 400 malformed, 401 unauthenticated, 403 forbidden, 404 not found (also for resources the caller may not see), 409 conflict, 422 validation failure, 429 rate limited, 5xx only for server faults.
- One consistent error format, for example RFC 9457 problem details or the project's existing shape, with a stable machine-readable code, a human message and field-level details. Never return stack traces or SQL.
- Pagination on every list: cursor-based for large or changing data, with a documented maximum page size. Consistent filter and sort parameters.
- Use ISO 8601 UTC timestamps, string IDs if they may exceed JavaScript's safe integer range, and amounts as integer minor units or decimal strings with a currency code.
- Support `Idempotency-Key` on POST operations that create money movements, orders or other non-repeatable effects.
- Do not expose internal database columns or models directly; use explicit response resources or DTOs.

## Webhooks and events
- Sign payloads (HMAC with a timestamp), document retries and ordering guarantees, include an event ID for deduplication, and keep payloads versioned.

## GraphQL specifics
- Design the schema around client use cases, enforce authorization in resolvers, limit query depth and cost, and avoid N+1 with batching (DataLoader or equivalent).

## Compatibility and versioning
- Additive changes (new optional fields, new endpoints) are safe. Removing or renaming fields, changing types, tightening validation or changing defaults is breaking.
- Breaking changes need a new version or a deprecation period with `Deprecation`/`Sunset` headers and documentation.
- Mobile clients update slowly: assume old versions stay in use.

## Security at the contract level
- Authentication on every non-public endpoint; authorization checks per object (no IDOR); input validation with size limits; rate limits on auth, OTP and expensive endpoints; CORS restricted to known origins.

## Documentation and verification
- Keep the OpenAPI/GraphQL schema in sync with the code; include examples for success and error responses.
- Add contract or integration tests for status codes, error format, auth failures and pagination.
- Report the contract change, its compatibility impact, affected clients and which tests actually ran.

## Delegation
Consult `api-architect` for an independent contract review and `security-reviewer` for authentication, authorization and exposure risks.
