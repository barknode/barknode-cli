# Govulncheck Policy — `apps/cli`

Reference plan: `plan/2026-04-28-chore-p4-polish-perfect-5-0-v2.md` (TASK-009a, TASK-009b).

## Blocking threshold

- Any `govulncheck` output classified as `VULNERABILITY` is **blocking** for CI.
- The CLI CI job must fail when a `VULNERABILITY` finding is present.

## Suppression policy (unfixable transitive CVEs only)

Suppressions are allowed only when **all** conditions are met:

1. The finding is transitive/unfixable in the current dependency graph.
2. A mitigation or risk rationale is documented.
3. Security + engineering sign-off is recorded.
4. Suppression has an explicit expiry date no more than 90 days from approval.

Required suppression record fields:

- Finding ID (GO-* / CVE)
- Affected package/module
- Why currently unfixable
- Mitigation/compensating controls
- Sign-off owner(s)
- Approved date
- Expiry date (<= 90 days)

## Retry policy for transient tool failures

- Transient CI/tooling failures (network/tool bootstrap issues) may be retried up to **3** times.
- Use **30s backoff** between attempts.
- Retries apply only to execution/transient failures, not to vulnerability findings.
- `VULNERABILITY` findings must not be suppressed without the sign-off process above.

## Current findings snapshot

- Scan command: `cd apps/cli && go tool govulncheck ./...`
- Snapshot date: 2026-04-28
- Result: **No vulnerabilities found**

No active suppression entries are required at this time.
