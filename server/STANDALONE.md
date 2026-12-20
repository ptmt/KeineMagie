# Dedicated Compose writer

`KEINEMAGIE_STANDALONE=1` is an explicit new-installation mode, not a way to
release or restart a managed writer. Default startup and its host checks are
unchanged. Never mount an existing installation or point at its stores. Use a
new Compose project, private local volumes and one backend replica. No launch
token, forward endpoints, or host controller. Keep automatic restart and
rollback disabled.

From `server/`, combine `-f podcast-worker/compose.example.yml -f compose.standalone.yml`
with `docker compose -p NEW_PROJECT` (substitute a unique lowercase project).
Pin the worker and set `STANDALONE_IMAGE` to the backend built from the repo
root with `server/Dockerfile`. Set `STANDALONE_ORIGIN` to the exact HTTPS
origin. Only the backend binds loopback (default port 18787); configure TLS
separately. Set `PODCAST_WORKER_SECRET` and `PODCAST_BACKEND_SECRET` to two
read-only copies of the same freshly generated 32-byte random value encoded
as 64 lowercase hex characters, mode 0600, owned inside Linux by root and
65532 respectively. Never publish worker ports. Validate with `config`, then
`up -d`. The sample supplies no paid credentials. Keep the existing Apple
client ID and web-auth settings for the intended origin. Provider connections
need the corresponding original protected `PROVIDER_KEY_FILE` separately;
never regenerate that key for imported records. Preserve all spending limits.

- Empty installation: leave canonical admissions off and the owner unset.
  Sign in normally. No users are fabricated.
- Offline import: require a generation-matched positive drain and stopped,
  excluded source writer. Copy the complete verified snapshot into **new**
  volumes before first startup, excluding `data/lifecycle` entirely (not even
  an empty directory). Never delete or edit the source fence. Preserve the
  complete auth, history, provider data including `providers/quotas`, podcast
  jobs/budgets, media, learning, coach, dictation and other durable stores.
  Verify inventory, hashes, ownership and permissions independently; the app
  cannot detect an omitted store. Use private directories and 0600 files
  owned by the backend UID. Set `PODCAST_CANONICAL_ADMISSIONS=1` and
  `PODCAST_CANONICAL_CONSENTED_OWNERS` to the single existing consented user
  ID. Capability checks still apply. The restart reader rejects incompatible
  auth/jobs, active or queued work, pending resumes and outstanding grants
  before schedulers start. Do not repair a rejected import in place. Validate
  a disposable copy first. Due feed metadata refreshes may run normally.

Before stopping, wait for idle. Stop the backend first with SIGTERM and keep
the worker ready until the backend exits zero. Allow enough time for the full
drain; never rely on the Compose timeout as evidence. Verify matching PID and
generation in `process.json`, `maintenance.json`, `complete.json` and
`standalone-clean.json`. Start the same project again with its volumes intact.
No automatic crash clearance: a missing, mixed or foreign lifecycle, failed
drain or interrupted restart requires offline review. Never use `down -v` on
retained data. Check `/health`, unauthenticated 401s, authenticated library,
worker readiness and unchanged jobs/quotas before opening ingress.
