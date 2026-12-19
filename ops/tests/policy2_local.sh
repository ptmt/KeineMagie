#!/bin/bash
# Local only: pinned evidence + synthetic stores; no host mounts, pulls or service access.
set -euo pipefail
umask 077
export COPYFILE_DISABLE=1
cd "$(dirname "$0")/../.."
evidence=$(cd "${1:?acceptance evidence directory required}" && pwd -P)
tmp=$(mktemp -d "${TMPDIR:?}/policy2.XXXXXXXX")
trap 'rm -rf "$tmp"' EXIT
# Pin the local endpoint before using an empty CLI config (no proxy/registry secrets).
endpoint=$(docker context inspect --format '{{.Endpoints.docker.Host}}')
[[ "$endpoint" == unix:///* && "${DOCKER_HOST:-$endpoint}" == "$endpoint" ]] || exit 1
unset DOCKER_CONTEXT DOCKER_AUTH_CONFIG
export DOCKER_HOST="$endpoint" DOCKER_CONFIG="$tmp/docker"
mkdir "$DOCKER_CONFIG"
prior=2e132740446101887897eccc36d14d3750afd8cb
target=86bd783171d675496b253168e109ae05dc07d0f6
(
  cd "$evidence"
  shasum -a 256 -c <<'PINS'
33ce60d4e61d9368c859593a4f117083410ca89990c9707e651d235dc99c3b77  index.json
9f25a2ba73a8e705a1edbd1223025aa040b1adf13d9a035714fc327cdb39877d  published
2c063ad55c806cdd2eb6ffb0cff0505192e68d0787b46c2b8de6f434db43351d  fwd/prior
cdab92b2c980559110f0498d94fffb53d7fd74807dd0535318f0ecdb6d286bde  fwd/suite
PINS
)
python3 -B ops/tests/policy2_archive.py "$evidence"
mkdir "$tmp/old"
git archive "$target" server | tar -xf - -C "$tmp"
git archive "$prior" server | tar -xf - -C "$tmp/old"
cp ops/tests/policy2_probe.go.fixture "$tmp/server/probe_test.go"
cp ops/tests/policy2_prior.go.fixture "$tmp/old/server/probe_test.go"
sandbox=(docker run --pull=never --rm -i --network none --read-only --cap-drop ALL --user 65532:65532 -e HOME=/tmp)
tar -cf - -C "$tmp" server old -C "$evidence/input" mod -C "$evidence/fwd" suite |
  "${sandbox[@]}" --tmpfs /tmp:exec,mode=1777,size=1400m -e GOPATH=/tmp/go -e GOMODCACHE=/tmp/work/mod \
    -e GOPROXY=off -e CGO_ENABLED=0 golang:1.27.4-bookworm sh -ec '
      umask 077; mkdir /tmp/work; cd /tmp/work; tar -xf -
      KM_SYNTHETIC_FORWARD_DIR=/tmp ./suite -test.run "^TestForwardInert$" -test.v >&2
      cd old/server; go test -count=1 -run "^TestPriorWriteInert$" -v . >&2
      cd ../../server; go test -count=1 -run "^TestPolicy2Liability$" -v . >&2
      tar -C /tmp -cf - jobs.json quota.json fixture.json' | tar -xf - -C "$tmp"
tar -cf - ops/{forward_cutover,keinemagie_lifecycle,policy2_first,policy2_admin,policy2_recovery,forward_host,release_admission,release_window,recurring_host,tinyserve_deploy,first_host}.py ops/tests/policy2_local.py ops/tests/policy2_archive.py \
    -C "$tmp" server/Dockerfile jobs.json quota.json fixture.json -C "$evidence" published fixtures/next -C "$evidence/fwd" prior > "$tmp/lab.tar"
python3 -B ops/tests/policy2_docker.py < "$tmp/lab.tar"
"${sandbox[@]}" --tmpfs /tmp:exec,mode=1777,size=500m python:3.12-alpine sh -ec '
    umask 077; mkdir /tmp/work; cd /tmp/work; tar -xf -; python -B ops/tests/policy2_local.py -v' < "$tmp/lab.tar"
