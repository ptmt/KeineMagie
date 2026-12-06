# Candidate validation, 2026-12-06

The real signed integration harness delivered a fixture HMAC through the receiver
and SQLite worker, independently verified GitHub workflow/run/attempt/publication,
then ran the real registry image through both synthetic artifact fixtures.
`result.json`, `evidence.json`, the drain/handoff reports and logs retain the actual
observations. The ephemeral fixture HMAC secret was not a repository webhook secret.

- CI run: 47619164533, attempt 1; workflow ID 230136481.
- Source: `7e51acf43518faa77fa7ba2a22bceafdab098ea3`.
- Image: `ghcr.io/ptmt/diktat-server@sha256:284e1f63152a4c6af565df3738fa1ab79c3b3da44e0385d83d27409c54b880f4`.
- Helper: `python@sha256:c5ba3deef00c7758561a0f03c26f44f10589263d40e732b8748e0d1f38f6dd89`.
- All artifact containers had network=none or shared that same loopback namespace;
  all mounted stores/keys were disposable synthetic fixtures.
- Full private synthetic tars are retained at `/private/tmp/km-autodeploy-real-e2e-retained`.
- No production lifecycle command, installation, public listener, forwarding,
  webhook/secret change or paid call occurred.

The first real attempt failed because Colima did not share the /private/tmp bind
source; it produced no acceptance evidence. The successful attempt used a task-owned
shared directory, then archived its full evidence under the private path above.

The default ops suite is separate: fake Docker exercises the actual lifecycle
subprocess and signed queue once, while real temporary loopback HTTP verifies the
serving parser. Its complete final output is retained as `ops-tests.txt`.
Targeted actual Go protocol tests also passed:

```text
GOCACHE=/private/tmp/keinemagie-lifecycle-go-cache go test -race -count=1 -run 'TestOfflineLaunchIntent|TestDrain' .
ok diktat/server 4.233s
```

An actual committed source snapshot was independently materialized from the owned
bare mirror, without touching an original worktree. Rendered config hashes, both
launchd plists and the mirror-init shell template were checked without installation.
Full application/native suites were not run for this ops-only change.

The candidate is automatic only within the documented web/static compatibility
policy. General backend migrations fail closed. Production activation and the
secure forwarding/private ingress integration remain for parent review.
