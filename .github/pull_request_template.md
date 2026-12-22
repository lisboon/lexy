## Description
<!-- What was done and why. Link the related issue: Closes #123 -->

## Changes
<!-- This section will be used to generate release notes. Keep it concise. -->
<!-- Suggested format:
  [FEAT] Added idempotent item grants to the inventory service
  [FIX] Ignored a grant that was already applied
  [REFACTOR] Extracted the outbox publisher into its own package
-->

## How to Test / Points to Consider
<!-- This helps the reviewer know where to focus. -->
1. Step-by-step instructions to verify the change (commands to run and the expected result).
2. Indicate whether migrations, contracts (`.proto`), configuration or deployment manifests changed.

## Checklist
- [ ] `go build ./...`, `go vet ./...` and `go test ./...` pass.
- [ ] I tested the change end to end where it applies (Docker Compose or the local cluster).
- [ ] I performed a self-review of my own code.
- [ ] No dead code, leftover debug output or commented blocks remain.
- [ ] Contract changes are backward compatible, or the break is described above.
- [ ] Decisions that pick a technology or pattern have an ADR in `docs/adr`.
- [ ] No secrets or personal data in code, logs or fixtures.
