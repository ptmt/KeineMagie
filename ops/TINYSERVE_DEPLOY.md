# Automatic server delivery — client only, not active

**Do not enable on the installed host.** The installed `tinyserved` source
`91ce85ea6a5f70c01d86f98fd09da35832428ae2` reports `managedCompose`,
`keinemagie-managed-compose-v1`, `automatic_up_excluded: true` for `keinemagie`.
`internal/api/api.go:HandleWebhookDeploy` calls `denyManagedService` (403)
**before** token validation. No token fixes this. Keep that denial for generic
operations, including webhook, apply, edit, rollback and indirect recreation.
The registered `keinemagie:local` is not the running image. Do not repoint it.

## What runs

* Like WeirdStats: main push → GitHub Actions → multi-platform GHCR → HTTPS
  `POST /webhook/deploy/keinemagie` on `api.tinyserve.org` with a scoped Bearer
  token. Unlike WeirdStats: no tag releases, mutable `latest`, empty POST,
  unverified success or generic pull/restart. PR validation is read-only;
  the publishing job and the webhook secret are isolated from PR builds.
* `server-docker.yml` checks the whole push range, including deletions. The
  runtime list follows the root Go package and Dockerfile web COPY allowlist;
  update `runtime()` and its tests for new build inputs. Every main push gets a read-only range check to avoid truncated GitHub
  path filters. Native-only pushes skip validation, build, publish and webhook. Tests, docs and worker-only edits do not deploy.
  Reviewed lifecycle sources (`forward_host.SOURCES`) also need immutable
  publication evidence even when they alone change, but never trigger a swap
  alone. The receipt format and name are unchanged. Keep full history.
* `server-deploy.yml` follows a **completed successful** main push automatically,
  never via dispatch or an approval job. The existing runner checks the build
  run's final conclusion; putting a synchronous deploy inside it would deadlock
  that check. The title `Server from <before>` transports the push base, not
  authority. Use trusted main code, not an artifact checkout. Revalidate run,
  attempt, receipt, ancestry and runtime currency; allow intervening native
  commits. A lifecycle-only successor cannot itself deploy or supersede
  a pending runtime; the host must still enforce exact reviewed runner pins.
  Never cancel an in-progress request. Per-SHA concurrency avoids an
  unrelated validation evicting a pending release; **host serialization is
  mandatory**. A skipped job or step is not deployment evidence.
* This uses the identity and receipt checks from `9488412` without installing
  its second GitHub webhook, static-only baseline, queue or pre-canonical runner.

## Missing host contract (required before activation)

1. The current writer `2e132740446101887897eccc36d14d3750afd8cb` requires the
   separately authorized **one-time** [canonical forward transition](FORWARD.md).
   This webhook cannot authorize it. Neither bootstrap, ordinary deploy, nor
   reusing a forward approval/attempt is a subsequent upgrade path.
2. Add an independently reviewed, pinned **recurring** host lifecycle owner
   and a dedicated authenticated protocol handler on the existing Tinyserve
   route, separate from the generic deploy handler. Reject legacy requests.
   Reverify guard, worker, installed pins, compatibility and actual ARM64
   artifact acceptance. Independently validate successful main build, unique
   exact-attempt artifact, digest, OCI revision and monotonic ancestry versus
   live and current main under the host lock; recheck before mutation. Deduplicate
   durably by publication and deployed identity. Never execute repository code
   from the request. Never accept CI as approval for a migration.
3. Defer active jobs before disruption; retain only the newest eligible pending
   work and freshly revalidate before execution. Require positive generation
   drain and clean exit, locked six-volume preservation and verified archives,
   held startup and authenticated admission/readiness. Preserve all uncertain
   attempts, receipts, budgets, claims and holds. No paid replay, automatic
   rollback, force stop, restore, or retry after uncertain admission. Keep
   recovery separate. Exercise busy, crash, duplicate and stale paths offline.
4. Accept only the six fields from `server-image-receipt/image-receipt.json`
   (`repository`, `workflow`, `source_sha`, immutable `image`, integer `run_id`
   and `run_attempt`) plus `service: keinemagie`, `protocol: managedCompose-v2`
   as JSON. This is a proposed wire contract, not a change to the installed
   guard policy. Only after exact running digest/revision, fresh generation,
   internal/edge/public checks and durable receipt readback return HTTP 200
   with precisely those fields plus `state: verified` and `generation_sha256`
   (lowercase SHA-256 of generation bytes). CI then independently requires
   `/health` 200 JSON status `ok` and `/v1/history` 401 over public TLS, without
   credentials. Deferred (202/409), 403, redirects, stale/malformed results,
   timeouts and failed probes never count as verified; consult the host ledger,
   never blindly replay. Ensure synchronous response fits ingress timeouts;
   asynchronous completion would require a separately verified status protocol.
5. Only after these gates, protect main and workflow edits, provision a
   `keinemagie`-only `TINYSERVE_DEPLOY_TOKEN` Actions secret and set repository
   variable `KM_PROTECTED_DEPLOY=true` last. No host/provider credentials in CI.
   Disabling the variable prevents future requests, not an in-flight operation.

Offline checks (full checkout, cached Go dependencies, private scratch TMPDIR):

```sh
actionlint .github/workflows/server-*.yml
GOWORK=off GOPROXY=off GOSUMDB=off python3 -B -m unittest discover -s ops/tests -v
```

The TLS test uses a disposable loopback certificate and synthetic webhook;
there is no production POST, live swap, provider call or host readiness claim.
