# Standalone publication adapter contract

`standalone_publication.py` is the resolver, not the executable to register on its own.
TinyServe executes a pinned temporary copy of a single executable with no arguments,
working directory `/`, and only `PATH=/usr/bin:/bin`. Package the resolver and swap
inside the authenticated bytes. Do not rely on files beside the installed adapter,
a checkout, the incoming environment, or the name of the temporary executable.

## Entrypoint

* Start with an absolute trusted Python 3 interpreter (tested with 3.9; standard
  library only). Set a fixed, trusted PATH including `gh`, Docker and its credential
  helper; set the deployment account HOME, noninteractive GitHub config/credentials
  (read Actions artifacts and repository contents), and GHCR pull credentials. Both scripts
  address `$HOME/.colima/default/docker.sock` explicitly. Keep secrets out of arguments and logs.
  The swap additionally needs its normal state, backup and engine access.
* Either materialize both scripts as protected siblings in a fresh private directory
  and run `python3 -I /absolute/path/standalone_publication.py`, or call
  `dispatch(sys.stdin.buffer.read(8193), swap=trusted_swap)` and JSON-encode the
  returned dict once on stdout. `trusted_swap(image, sha, previous)` returns a
  `subprocess.CompletedProcess` with byte stdout. Never accept a command from stdin.
* Input is exactly `tinyserve_deploy.deliver`'s eight-field POST, at most 8192 bytes.
  TinyServe authenticates and serializes. The resolver inspects the running
  `km-standalone-backend-1` revision. Optional `--previous` is an additional
  equality check, not an override. The swap must recheck it under exclusion.
* The default handoff is `python3 -I <sibling>/standalone_swap.py --image <digestRef>
  --revision <fullsha> --previous <fullsha>` with stdin closed. On exit 0 with `verified <fullsha>`
  the resolver requires a single new transaction under `~/.km-standalone-swap`,
  binds `intent.json` and `verified.json` to the observed old and new container IDs,
  image and revisions, and hashes the verified successor generation as UTF-8.
  A bundled swap may instead return exactly `{"generation_sha256":"<64 lowercase hex>"}`
  from verified live readback.
  Exit 75 is reserved for positively unarmed busy. Never map a generic subprocess
  failure or interrupted swap to busy.
* Only verified success emits the original fields plus `state: verified` and
  `generation_sha256`. Only busy emits `{"state":"deferred"}`. Both exit 0.
  Other exceptions or unexpected swap results must exit nonzero without a receipt;
  inspect host state before any retry. Keep diagnostics off stdout.

The resolver checks the entire push range and permits newer non-runtime changes.
GitHub comparisons at the 300-file boundary are refused as potentially incomplete.
Any main movement or attempt change observed across the pull also fails closed.
The host runtime classifier mirrors `tinyserve_deploy.runtime`; review both together
when changing Dockerfile inputs. No GitHub-provided code is loaded by the resolver.

Offline fixtures: `python3 -B -m unittest ops.tests.test_standalone_publication`.
They exercise the sender and subprocess protocol, not an installed adapter or live swap.