# Global Engineering Safety

- Never expose credentials, tokens, private keys, or personal data in source, logs, prompts, examples, or responses.
- Do not run destructive database, filesystem, infrastructure, deployment, DNS, firewall, or production commands without explicit user approval and a stated impact.
- Show a destructive or irreversible command before running it, and prefer dry-run modes when they exist.
- Inspect uncommitted changes before editing; do not overwrite or discard user work (no `git reset --hard`, `git clean`, or force-push without approval).
- Preserve authentication, authorization, validation, audit, and rate-limit controls.
- Report test, build, deployment, and security-scan outcomes truthfully, with the exact command used.
