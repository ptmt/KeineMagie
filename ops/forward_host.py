"""Canonical ON → ON only. Invoked under the managed runner lifecycle lock."""
from dataclasses import dataclass
import os
from pathlib import Path
import re
import secrets
import subprocess
import time
import keinemagie_lifecycle as l
from keinemagie_lifecycle import (require, strict_json, input_snapshot, digest, exact_fields,
                                  run, decoded, save, file_hash, backend, inspect_all)
from forward_cutover import compact, sha, mac
import hmac

SOURCES = (*l.SOURCE_PATHS, 'ops/forward_host.py', 'ops/forward_cutover.py',
           'server/forward_barrier.go', 'server/server_runtime.go', 'server/main.go')
ATTEMPT = 'canonical-forward-attempt.json'
READY_CLIENT = '''import http.client,sys
host,nonce,proof=sys.argv[1:]
c=http.client.HTTPConnection(host,timeout=5)
c.request('GET','/internal/forward-ready',headers={'X-Forward-Nonce':nonce,'X-Forward-Proof':proof})
r=c.getresponse()
if r.status==200:
    sys.stdout.buffer.write(r.read(65))
'''


@dataclass(frozen=True)
class Policy:
    owner: str

    def environment(self):
        return {l.CANONICAL_FLAG:'1', l.CANONICAL_OWNERS:self.owner}

    def check(self, env):
        require(all(env.get(k)==v for k,v in self.environment().items()), 'canonical ON owner mismatch')


# Immutable historical trust roots, not values learned from a forward request.
ACTIVATION_PINS = ('6520ffde2c63cf4998eaeaa33e1884b29552287b01bd0811e0734d932c285d7a',
                   '3b8fae44b513d2be02e350b6439ade0b6dbe4afe2e298dea67db04fbc0c5032d')
RECOVERY_SCRIPT = '3b874255c589a5030e75c8f16b39cf9db9235a1489e8003f45c3d99ea45a9722'
RECOVERY_CHAIN = '4a441abcb1c04444dcbb37fea3bf7403915682342016caaf547520ebd3c24972'


def layer_token(raw, owner):
    match = re.search(rb': "([0-9a-f]{64})"\n', raw)
    if match is None:
        raise RuntimeError('missing launch key')
    token = match[1].decode()
    require(raw == l.layer_bytes(l.CANONICAL_IMAGE, token, Policy(owner)), 'unexpected canonical layer')
    return token


def recovered_writer(activation, original, prior, marker, layer, sub, capture, sources):
    offline = l.HOME/'Projects/KeineMagie-offline-20261213-receipts'
    restore = offline/'restore-ux4eya6i'
    # Ordered raw-file commitments include every historical assertion (including
    # versions, exact deltas and omitted fields), not just self-reported hashes.
    groups = (
        (activation, 'activation-approval.json owner-consent.json user-consent.json independent-review-receipt.json '
                     'independent-review-report.txt final-verification.json publication-verified.json'),
        (original, 'verified.json runner.py compose.fenced.yml effective.fenced.json volume-inventory.after.json '
                   'backup-complete.json classification.json'),
        (restore, 'preflight.json locked-verified.json archived-intent.json created.json started.json '
                  'private-validation-complete.json cutover-authorized.json release-feed.json verified.json '
                  'postcheck.json compose.fenced.yml lifecycle-archive/process.json lifecycle-archive/classification.json '
                  'classification.json backup-complete.json volume-inventory.json startup-inventory.json '
                  'before-edge-inventory.json startup-exceptions.json before-edge-exceptions.json'),
        (offline, 'approval-' + RECOVERY_SCRIPT),
    )
    files = {base/name: capture(base/name) for base, names in groups for name in names.split()}
    for name in ('review/recover.py', 'review/runner.py', 'postcheck.py'):
        path = offline/name
        snap = input_snapshot(path)
        if snap is None:
            raise RuntimeError('missing recovery source')
        sources[str(path)] = snap
        files[path] = snap[1]
    require(sha(compact([sha(raw) for raw in files.values()])) == RECOVERY_CHAIN,
            'historical recovery evidence changed')
    approval = strict_json(files[activation/'activation-approval.json'])
    consent = strict_json(files[activation/'owner-consent.json'])
    final = strict_json(files[activation/'final-verification.json'])
    runner = sha(files[original/'runner.py'])
    require(approval['subject']['runner_sha'] == final['runner_sha'] == marker['runner_sha'] and
            approval['subject']['blobs_sha256'][l.SOURCE_PATHS[0]] == prior['runner_sha256'] == runner ==
            sha(files[offline/'review/runner.py']) and final['container_id'] == prior['container_id'] and
            final['status'] == 'ON_VERIFIED' and consent['owner'] == sub['owner'], 'original activation mismatch')
    old_layer = files[original/'compose.fenced.yml']
    require(sha(old_layer) == marker['recovery_layer_sha256'] and layer == files[restore/'compose.fenced.yml'] and
            layer_token(old_layer, sub['owner']) != layer_token(layer, sub['owner']), 'invalid launch key rotation')
    archived = strict_json(files[restore/'lifecycle-archive/process.json'])
    release = strict_json(files[restore/'release-feed.json'])
    cutover = strict_json(files[restore/'cutover-authorized.json'])
    verified = strict_json(files[restore/'verified.json'])
    require(compact(archived) == compact(dict(version=1, state='running', pid=1, generation=prior['generation'])) and
            release == dict(reason='verified-cutover', generation=prior['generation']) and
            verified['script'] == cutover['script'] == sha(files[offline/'review/recover.py']) == RECOVERY_SCRIPT and
            verified['container_id'] == cutover['container'] != prior['container_id'] and
            verified['generation'] != prior['generation'] and verified['canonical'] is True and
            verified['revision'] == l.CANONICAL_SOURCE and verified['image'] == l.CANONICAL_IMAGE,
            'unverified recovery handoff')
    # Reconstruct the one permitted inventory change without normalizing the
    # archived Go record. No file may change again before edge restoration.
    raw = files[restore/'lifecycle-archive/process.json']
    inventory = strict_json(files[restore/'volume-inventory.json'])
    process = inventory['keinemagie-data']['lifecycle/process.json']
    require(process['sha256'] == sha(raw), 'archived process inventory mismatch')
    process['sha256'] = sha(raw.replace(prior['generation'].encode(), verified['generation'].encode()))
    require(all(compact(inventory) == compact(strict_json(files[restore/name]))
                for name in ('startup-inventory.json', 'before-edge-inventory.json')),
            'recovery inventory drift')
    return verified


def activation_writer(sub, capture, deployment, sources):
    activation = l.HOME/'Projects/KeineMagie-canonical-owner-activation-20261208-receipts'
    original = activation/'deploy-live/20261208T075825-0d00e4a5bb53'
    name = 'canonical-activation-attempt.json'
    raw = capture(deployment/name, sub['markers'][name])
    require(sha(raw) == ACTIVATION_PINS[0], 'original activation marker changed')
    marker = strict_json(raw)
    exact_fields(marker, 'runner_sha image_source_sha image receipt forward_only recovery_layer_sha256')
    prior = strict_json(capture(original/'verified.json', ACTIVATION_PINS[1]))
    require(marker['forward_only'] is True and marker['receipt'] == str(original) and
            marker['runner_sha'] == prior['runner_source_sha'] and prior['no_rollback'] is True and
            marker['image_source_sha'] == prior['source_sha'] == l.CANONICAL_SOURCE and
            marker['image'] == prior['image'] == l.CANONICAL_IMAGE, 'activation provenance missing')
    name = 'compose.canonical-recovery.yml'
    layer = capture(deployment/name, sub['markers'][name])
    require(sha(layer_token(layer, sub['owner']).encode()) == sub['old_token_sha256'], 'wrong prior launch key')
    if sha(layer) != marker['recovery_layer_sha256']:
        prior = recovered_writer(activation, original, prior, marker, layer, sub, capture, sources)
    require(prior['container_id'] == sub['old_id'] and prior['generation'] == sub['generation'],
            'different canonical writer')


def subject_fields(sub):
    exact_fields(sub, 'sha image image_id owner old_id old_started generation old_token_sha256 '
                 'ci_run ci_attempt markers inventory uncertain validator guard artifact helper_image '
                 'compose volumes expires runner_sha256' + (' handback_guard' if 'handback_guard' in sub else ''))


def save_first_guard(receipt, sub, snaps, args):
    # Normal save() reserializes JSON, losing the reviewed byte identity.
    raw = snaps[str(Path(args.guard_installation).absolute())][1]
    require(sha(raw) == sub['guard'], 'first guard drift')
    l.private_atomic(receipt/'guard-installation.json', raw, exclusive=True)


def handback_pair(sub, system, gui):
    require(digest(sub['guard']) and digest(sub['handback_guard']) and
            sha(system) == sub['guard'] and sha(gui) == sub['handback_guard'], 'guard binding mismatch')
    old, new = strict_json(system), strict_json(gui)
    require(old.get('launchd_domain') == 'system' and old['plist'] == l.FIRST_PLIST and
            old['binary'] == old['launcher'] == l.FIRST_BINARY and old['launchd_label'] == l.FIRST_LABEL and
            new.get('launchd_domain', 'gui') == 'gui' and new['plist'] != l.FIRST_PLIST and
            l.FIRST_BINARY not in (new['binary'], new['launcher']), 'expected system to GUI handback')
    l.guard_files(new)  # On disk before consent; never probe the inactive GUI job.


def handback_inputs(args, sub):
    path = getattr(args, 'handback_guard_installation', None)
    require((path is not None) == ('handback_guard' in sub), 'incomplete handback binding')
    if path is None:
        return {}
    system, gui = Path(args.guard_installation).absolute(), Path(path).absolute()
    snaps: dict = {str(p): input_snapshot(p, private=True) for p in (system, gui)}
    handback_pair(sub, snaps[str(system)][1], snaps[str(gui)][1])
    return snaps


def inputs(args, deployment, sources=None):
    snaps = {}
    def capture(path, hash_value=None):
        path = Path(path).absolute()
        snap = input_snapshot(path,private=True)
        require(hash_value is None or sha(snap[1])==hash_value, 'forward evidence mismatch')
        require(snaps.setdefault(str(path), snap) == snap, 'forward evidence changed during capture')
        return snap[1]
    doc = strict_json(capture(args.forward_approval))
    exact_fields(doc, 'version subject review consent')
    sub = doc['subject']
    subject_fields(sub)
    snaps.update(handback_inputs(args, sub))
    require(type(doc['version']) is int and doc['version']==2 and args.sha==sub['sha'] and
            args.image==sub['image'] and args.sha!=l.CANONICAL_SOURCE and args.image!=l.CANONICAL_IMAGE and
            type(sub['ci_run']) is int and str(sub['ci_run'])==args.ci_run and
            type(sub['ci_attempt']) is int and sub['ci_attempt']>0 and
            type(sub['expires']) is int and time.time()<sub['expires'] and
            re.fullmatch('[A-Za-z0-9][A-Za-z0-9_-]{0,127}',sub['owner']) and
            re.fullmatch('sha256:[0-9a-f]{64}',sub['image_id']) and
            re.fullmatch('python@sha256:[0-9a-f]{64}',sub['helper_image']) and
            all(digest(sub[k]) for k in ('old_id','inventory','old_token_sha256','validator','guard','artifact','volumes','compose'))
            and isinstance(sub['uncertain'],dict) and all(map(digest,sub['uncertain'].values())), 'bad forward approval')
    exact_fields(sub['markers'],'canonical-activation-attempt.json compose.canonical-recovery.yml')
    require(all(map(digest, sub['markers'].values())), 'unbound activation marker')
    activation_writer(sub, capture, deployment, sources if sources is not None else {})
    require(file_hash(args.guard_installation)==sub['guard'] and file_hash(args.artifact_evidence)==sub['artifact'], 'artifact drift')
    require(set(sub['runner_sha256'])==set(SOURCES), 'missing runner pins')
    for relative in SOURCES:
        require(file_hash(Path(__file__).resolve().parents[1]/relative)==sub['runner_sha256'][relative], 'runner drift')
    # Trusted supervisor issues separate private review and maintenance documents.
    for key in ('review','consent'):
        require(Path(doc[key]).is_absolute(), 'absolute evidence required')
        evidence = strict_json(capture(doc[key]))
        exact_fields(evidence, 'subject_sha256 '+('authorized_maintenance' if key=='consent' else
                     'independent_codex_approved report report_sha256'))
        require(evidence['subject_sha256']==sha(compact(sub)), 'different authority subject')
        if key=='consent':
            require(evidence['authorized_maintenance'] is True, 'maintenance not authorized')
        else:
            require(evidence['independent_codex_approved'] is True and digest(evidence['report_sha256']) and
                    capture(evidence['report'],evidence['report_sha256']).strip(), 'independent review required')
    return sub, snaps


def environment(c):
    values=c['Config']['Env']
    env=dict(v.split('=',1) for v in values)
    require(len(env)==len(values), 'duplicate environment')
    return env


def server_uid(container):
    require(container['Config']['User'] in ('nonroot:nonroot','65532:65532','65532'), 'unverified server user')
    return 65532


def server_pid(container):
    # The record contains the container-namespace PID, not Docker's host PID.
    require(container['Config']['Entrypoint']==['/app/server'] and
            not container['HostConfig'].get('Init') and
            container['HostConfig'].get('PidMode','') in ('','private'), 'unverified PID namespace')
    return 1


def mount_hash(mounts):
    require(len(mounts)==len({m['Name'] for m in mounts})==len({m['Destination'] for m in mounts})==6,
            'ambiguous mount identity')
    return sha(compact(sorted(mounts,key=lambda m:m['Destination'])))


def check_auth(env, workdir):
    path=env.get('AUTH_PATH') or 'data/auth.json'
    require(path=='/app/data/auth.json' or (workdir=='/app' and path=='data/auth.json'),
            'unvalidated authentication path')


class Busy(RuntimeError):
    """No fence sent or positive refusal; never infer from timeout or EOF."""


@dataclass(frozen=True)
class Recurring:
    verified: dict
    image_id: str
    arm: object


IDLE_CLIENT = READY_CLIENT.replace("'GET','/internal/forward-ready'", "'POST','/internal/forward-idle'").replace('read(65)','read(129)')


def idle(sub, token, challenge=None):
    nonce = challenge or secrets.token_hex(32)
    def sign(op, suffix=nonce):
        return mac({'token':token},op+'-v2:'+sub['generation']+':'+suffix)
    prefix=str(sub['expires'])+':'
    request=prefix+sign('fence',prefix+nonce) if challenge else sign('prepare')
    proof=run(['docker','run','--rm','--network',l.PRIVATE,sub['helper_image'],
               'python','-c',IDLE_CLIENT,l.NAME+':8787',nonce,request]).decode()
    if hmac.compare_digest(proof,sign('busy')):
        raise Busy('admission busy')
    if challenge:
        require(hmac.compare_digest(proof,sign('fenced')), 'unknown fence result')
    else:
        require(digest(proof[:64]) and hmac.compare_digest(proof[64:],sign('idle',nonce+':'+proof[:64])),
                'no authenticated idle challenge')
        return proof[:64]


def conditional_fence(sub,previous,ticket):
    if time.time()>=sub['expires']:
        raise Busy('expired before sending fence')
    idle(sub,previous,ticket)
    # Already fenced: expiry now requires investigation, never disarm/retry.
    require(time.time()<sub['expires'],'expired after conditional fence')


def check_old(old, sub, cycle=None):
    source,image_id=l.CANONICAL_SOURCE,l.CANONICAL_IMAGE_ID
    if cycle:
        result=cycle.verified
        source,image_id=result['source_sha'],cycle.image_id
        require(source!=l.CANONICAL_SOURCE and old['Config']['Image']==result['image'] and
                old['Id']==result['container_id'] and sub['generation']==result['generation'] and
                result['no_rollback'] is True, 'not a verified forward writer')
    env=environment(old)
    Policy(sub['owner']).check(env)
    check_auth(env,old['Config'].get('WorkingDir'))
    server_pid(old)
    server_uid(old)
    require(old['Id']==sub['old_id'] and old['State']['StartedAt']==sub['old_started'] and
            old['Image']==image_id and old['Config']['Labels']['org.opencontainers.image.revision']==source and
            old['Config']['Entrypoint']==['/app/server'] and not old['HostConfig'].get('Init') and
            old['HostConfig']['RestartPolicy']['Name']=='no' and env.get('HISTORY_PATH')=='/app/data/history.json' and
            digest(env.get(l.TOKEN_ENV)) and sha(env[l.TOKEN_ENV].encode())==sub['old_token_sha256'] and
            mount_hash(old['Mounts'])==sub['volumes'], 'old process provenance mismatch')
    mounts=old['Mounts']
    require({m['Destination'] for m in mounts}=={'/app/data','/app/cache','/run/keinemagie-dictation',
            '/run/keinemagie-worker','/run/keinemagie-secrets','/run/keinemagie-apple'} and
            len({m['Source'] for m in mounts})==6 and all(m['Source'].startswith('/') for m in mounts), 'unexpected mounts')


def helper_command(mounts, receipt, sub):
    command=['docker','run','--rm','-i','--network=none','--name','km-forward-'+receipt.name]
    for src,dst in [(Path(__file__).with_name(k),'/'+k) for k in ('keinemagie_lifecycle.py','forward_cutover.py')]:
        command+=['--mount',f'type=bind,src={src.resolve()},dst={dst},readonly']
    roots={}
    for m in mounts:
        n=m['Name']
        require(re.fullmatch('[a-zA-Z0-9_-]+',n), 'bad volume name')
        dst='/state' if m['Destination']=='/app/data' else '/volumes/'+n
        roots[n]=dst
        command+=['--mount',f'type=volume,src={n},dst={dst},volume-nocopy'+('' if dst=='/state' else ',readonly')]
    return command+['--mount',f'type=bind,src={receipt},dst=/backup',sub['helper_image'],'python','-Bu',
                    '/forward_cutover.py','/state','/backup',compact(roots).decode(),'/backup/validator']


def prepare_validator(receipt,sub):
    cid=run(['docker','create','--network=none',sub['image_id']]).decode().strip()
    require(digest(cid),'invalid image container')
    try:
        run(['docker','cp',cid+':/app/server',receipt/'validator'])
    finally:
        run(['docker','rm',cid])
    path=receipt/'validator'
    # Never follow an image-controlled link or chmod another host file.
    snapshot=input_snapshot(path)
    require(snapshot is not None and sha(snapshot[1])==sub['validator'], 'binary differs from reviewed artifact')
    with os.fdopen(os.open(path,os.O_RDONLY|os.O_NOFOLLOW|os.O_NONBLOCK),'rb') as binary:
        info=os.fstat(binary.fileno())
        require(info.st_nlink==1 and info.st_uid==os.getuid() and sha(binary.read())==sub['validator'],
                'unsafe or replaced validator')
        os.fchmod(binary.fileno(),0o700)
        os.fsync(binary.fileno())
    l.sync_dir(receipt)


def exclusive(containers,mounts,allowed):
    # Stopped peers are writers too: an automatic restart would defeat a scan.
    names={m['Name']:m['Source'] for m in mounts}
    candidates=[]
    for c in containers:
        if c['Id'] in allowed:
            continue
        for m in c.get('Mounts',[]):
            if m.get('RW',True) and m.get('Type')=='volume':
                names[m['Name']]=m['Source']
            if m.get('RW',True) and m.get('Type')=='bind':
                require(Path(m['Source']).is_absolute() and '..' not in Path(m['Source']).parts,'unknown bind identity')
        candidates.append(dict(c,State={'Running':True}))
    volumes=decoded(['docker','volume','inspect',*sorted(names)])
    require(len(volumes)==len(names) and {v['Name']:v['Mountpoint'] for v in volumes}==names and
            all(v['Driver']=='local' and not v['Options'] for v in volumes), 'volume alias or driver cannot be excluded')
    l.no_writers(candidates,mounts)


def stopped_exclusive(containers, mounts, helper_id, prior):
    # The exact generation just drained remains in Docker until Compose replaces
    # it. Exempt only that verified clean exit, never another stopped writer.
    state = prior['State']
    require(backend(containers) == prior and state['Running'] is False and
            state['Status'] == 'exited' and type(state['ExitCode']) is int and
            state['ExitCode'] == 0 and state['OOMKilled'] is False and
            prior['HostConfig']['RestartPolicy']['Name'] == 'no' and
            any(c['Id'] == helper_id and c['State']['Running'] for c in containers),
            'unclean stop or missing lock holder')
    exclusive(containers, mounts, {helper_id, prior['Id']})


def check_private(c, mounts, helper_id):
    all_now=inspect_all()
    latest=backend(all_now)
    require(latest['Id']==c['Id'] and latest['State']['StartedAt']==c['State']['StartedAt'], 'runtime changed')
    c=latest
    require(set(c['NetworkSettings']['Networks'])=={l.PRIVATE} and c['State']['Running'] and
            c['HostConfig']['RestartPolicy']['Name']=='no','not fenced')
    net=decoded(['docker','network','inspect',l.PRIVATE])[0]
    require(net['Internal'] is True and sorted(v['Name'] for v in net['Containers'].values())==sorted([l.NAME,l.WORKER]),
            'private network changed')
    require(any(x['Id']==helper_id and x['State']['Running'] for x in all_now),'helper disappeared')
    exclusive(all_now,mounts,{c['Id'],helper_id})
    l.worker_idle()


def cutover(args, sub, receipt, old, layer, token, recheck, publish_layer, stage, recovery=None, *, cycle=None):
    require(not (cycle and recovery), 'no automatic recovery')
    deployment = Path(args.deployment).resolve()
    marker = receipt/'attempt.json' if cycle else deployment/ATTEMPT
    def verify_old(c):
        check_old(c,sub,cycle)
    mounts = old['Mounts']
    policy = Policy(sub['owner'])
    if recovery is None:
        prepare_validator(receipt,sub)
        exclusive(inspect_all(),mounts,{old['Id']})
        attempt = secrets.token_hex(32)
        require(token!=environment(old)[l.TOKEN_ENV], 'launch key not rotated')
        recheck()
    else:
        attempt = recovery['attempt']
    initial = input_snapshot(marker, private=True) if recovery else None
    def check():
        recheck()
        require(input_snapshot(marker,private=True)==initial and time.time()<sub['expires'] and
                file_hash(receipt/'validator')==sub['validator'], 'authority expired or changed')
        for path, value in sub['runner_sha256'].items():
            require(file_hash(Path(__file__).resolve().parents[1]/path)==value, 'runner changed')
        require(time.time()<sub['expires'],'expired authority')
    if recovery:
        check()
    key=environment(old).get('PROVIDER_KEY_FILE')
    provider_key=None
    if key:
        matches=[m for m in mounts if m['Destination']==str(Path(key).parent) and m['Destination'].startswith('/run/')]
        require(len(matches)==1 and str(Path(key))==key, 'provider key not on a dedicated volume')
        provider_key=matches[0]['Name']+'/'+Path(key).name
    auth=dict(owner=sub['owner'],uid=server_uid(old),provider_key=provider_key,expires=sub['expires'],token=token,attempt=attempt,generation=sub['generation'],pid=server_pid(old),
              inventory=sub['inventory'],uncertain=sub['uncertain'],validator=sub['validator'])
    with (receipt/('recover.stderr' if recovery else 'forward.stderr')).open('xb') as err:
        helper=subprocess.Popen(helper_command(mounts,receipt,sub),stdin=subprocess.PIPE,stdout=subprocess.PIPE,stderr=err)
        def send(command,**extra):
            return l.helper_send(helper,dict(command=command,**extra),args.wait_seconds)
        try:
            if cycle:
                previous=environment(old)[l.TOKEN_ENV]
                ticket=idle(sub,previous)
                volume, = [m['Name'] for m in mounts if m['Destination']=='/app/data']
                preview=run(['docker','run','--rm','--pull=never','--network=none','--read-only',
                             '--user',str(auth['uid'])+':'+str(auth['uid']),
                             '--mount',f'type=volume,src={volume},dst=/app/data,volume-nocopy,readonly',
                             '-e','HISTORY_PATH=/app/data/history.json','-e','AUTH_PATH=/app/data/auth.json',
                             '-e',l.CANONICAL_FLAG+'=1','-e',l.CANONICAL_OWNERS+'='+auth['owner'],
                             sub['image_id'],'recurring-check'])
                require(preview==b'compatible\n','candidate restart preview refused')
                reply=send('recurring',prior=dict(token=previous,attempt=cycle.verified['attempt'],ticket=ticket),**auth)
                if reply=={'busy':True}:
                    raise Busy('durable work')
            else:
                reply=send('recover' if recovery else 'observe',**auth)
            require(reply=={'ready':True}, 'helper not ready')
            hid=decoded(['docker','inspect','km-forward-'+receipt.name])[0]['Id']
            if recovery is None:
                recheck()
                live=backend(inspect_all())
                verify_old(live)
                require(live['State']['Running'] and time.time()<sub['expires'],'preflight expired')
                exclusive(inspect_all(),mounts,{old['Id'],hid})
                record=dict(attempt=attempt,receipt=str(receipt),subject=sha(compact(sub)),
                            prior=file_hash(receipt/'containers.before.json'),layer=sha(l.layer_bytes(args.image,token,policy)))
                recheck()
                require(time.time()<sub['expires'],'expired before attempt')
                save(marker,record,exclusive=True)
                l.sync_dir(receipt.parent)
                initial=input_snapshot(marker,private=True)
                check()
                verify_old(backend(inspect_all()))
                # Remain in read-only preflight until the exact fence is
                # confirmed. A failed command can have succeeded remotely;
                # reconcile once without retrying either network operation.
                require(time.time()<sub['expires'],'expired before disconnect')
                if cycle:
                    cycle.arm()
                    conditional_fence(sub,previous,ticket)
                try:
                    run(['docker','network','disconnect',l.EDGE,old['Id']])
                    check_private(live,mounts,hid)
                except BaseException:
                    observation='unconfirmed'
                    try:
                        observed=backend(inspect_all())
                        verify_old(observed)
                        networks=set(observed['NetworkSettings']['Networks'])
                        if networks=={l.PRIVATE,l.EDGE}:
                            observation='connected'
                        elif networks=={l.PRIVATE}:
                            observation='private'
                    except Exception:
                        pass
                    save(receipt/'disconnect-failure.json',dict(observation=observation,attempt=attempt),exclusive=True)
                    raise
                stage('forward-fencing')
                check()
                stage('forward-drain')
                require(time.time()<sub['expires'],'expired before USR1')
                if not cycle:
                    run(['docker','kill','--signal=USR1',old['Id']])
                require(send('ack')=={'ack':True},'fresh drain evidence missing')
                check()
                live=backend(inspect_all())
                verify_old(live)
                check_private(live,mounts,hid)
                require(send('confirm')=={'ack':True},'drain evidence lost')
                live=backend(inspect_all())
                verify_old(live)
                check_private(live,mounts,hid)
                check()
                run(['docker','kill','--signal=TERM',old['Id']])
                l.wait_until(lambda:not backend(inspect_all())['State']['Running'],args.wait_seconds)
                def stopped():
                    check()
                    containers=inspect_all()
                    prior=backend(containers)
                    verify_old(prior)
                    stopped_exclusive(containers, mounts, hid, prior)
                    l.worker_idle()
                stopped()
                stage('forward-locked')
                require(len(send('backup')['hashes'])==6,'six backups required')
                stopped()
                intent=send('handoff')['intent']
                require(digest(intent),'invalid handoff challenge')
                stopped()
                check()
                require(send('publish-intent',intent=intent)=={'cleared':True}, 'handoff failed')
                stage('forward-intent')
                stopped()
                check()
                publish_layer()
                check()
                l.compose(args,'up','-d','--no-deps','--pull','never',l.SERVICE,layer=layer)
            current=backend(inspect_all())
            def private():
                check()
                c=backend(inspect_all())
                require(c['Id']==current['Id']!=old['Id'] and c['State']['StartedAt']==current['State']['StartedAt'],
                        'replacement identity changed')
                policy.check(environment(c))
                l.compare_container(old,c,sub['image_id'],args.sha,token,policy)
                check_private(c,mounts,hid)
                others={x['Name']:x['Id'] for x in strict_json((receipt/'containers.before.json').read_bytes()) if x['Id']!=old['Id']}
                require({x['Name']:x['Id'] for x in inspect_all() if x['Name'] in others}==others,'unrelated container changed')
            private()
            held=send('held')['held']
            require(held['pid']==server_pid(current) and held['generation']!=sub['generation'],'not a fresh PID 1')
            if recovery:
                require(current['Id']==recovery['id'] and current['State']['StartedAt']==recovery['started'] and
                        held['generation']==recovery['generation'], 'recovery identity changed')
            stage('forward-held')
            private()
            save(receipt/('recovery-decision.json' if recovery else 'decision.json'),
                 dict(held=held,id=current['Id'],started=current['State']['StartedAt'],attempt=attempt),exclusive=True)
            # This is the irreversible application admission boundary, not the subsequent edge probe.
            challenge=send('prepare',held=held)['challenge']
            require(digest(challenge),'invalid activation challenge')
            private()
            stage('forward-activating')
            check()
            require(send('activate',challenge=challenge)=={'published':True},'activation uncertain')
            require(helper.wait(timeout=args.wait_seconds)==0,'helper exit unknown')
        finally:
            helper.stdin.close()
            helper.stdout.close()
            try:
                helper.wait(timeout=10)
            except subprocess.TimeoutExpired:
                pass  # Never kill a lock holder or infer an ACK.
    def probe():
        try:
            result=decoded(['docker','run','--rm','--network',l.PRIVATE,'--mount',
                'type=bind,src='+str(Path(l.__file__).resolve())+',dst=/runner.py,readonly',
                sub['helper_image'],'python','/runner.py','probe'])
        except RuntimeError:
            return False
        if result!={'health':200,'private':401}:
            return False
        nonce=secrets.token_hex(32)
        suffix='-v2:'+held['generation']+':'+nonce
        try:
            proof=run(['docker','run','--rm','--network',l.PRIVATE,sub['helper_image'],
                       'python','-c',READY_CLIENT,l.NAME+':8787',nonce,mac({'token':token},'probe'+suffix)])
        except RuntimeError:
            return False
        return hmac.compare_digest(proof,mac({'token':token},'ready'+suffix).encode())
    l.wait_until(probe,args.wait_seconds)
    check()
    containers=inspect_all()
    c=backend(containers)
    require(c['Id']==current['Id'] and c['State']['StartedAt']==current['State']['StartedAt'],'lost admitted process')
    l.compare_container(old,c,sub['image_id'],args.sha,token,policy)
    exclusive(containers,mounts,{c['Id']})
    l.worker_idle()
    stage('forward-edge')
    check()
    restore_edge(current, sub['helper_image'],sub['expires'])
    record_monitored(stage, receipt, dict(source_sha=args.sha,image=args.image,container_id=current['Id'],
                     generation=held['generation'],no_rollback=True,attempt=attempt))


class AdmittedReceiptFailure(RuntimeError):
    """Public probes passed. No retry, stop, rollback or ingress mutation."""


def record_monitored(stage, receipt, result):
    try:
        stage('forward-monitored')
        save(receipt/'verified.json',result,exclusive=True)
    except Exception as exc:
        raise AdmittedReceiptFailure('admitted but bookkeeping incomplete') from exc


def restore_edge(current, helper_image, expires):
    def exact():
        live = backend(inspect_all())
        require(live['Id'] == current['Id'] and live['State']['Running'] is True and
                live['State']['StartedAt'] == current['State']['StartedAt'],
                'edge identity lost; fence unconfirmed')
        return set(live['NetworkSettings']['Networks'])
    try:
        require(exact() == {l.PRIVATE}, 'edge already exposed')
        require(time.time()<expires,'expired before edge')
        run(['docker','network','connect',l.EDGE,current['Id']])
        require(exact() == {l.EDGE, l.PRIVATE}, 'edge mismatch')
        l.edge_probe(helper_image)
        for path,status in (('/health',b'200'),('/v1/history',b'401')):
            require(run(['curl','--silent','--show-error','--max-time','20','-o','/dev/null','-w','%{http_code}',
                         'https://keinemagie.tinyserve.org'+path]).strip()==status,'public health/auth failed')
        require(exact() == {l.EDGE, l.PRIVATE}, 'edge identity drift after monitoring')
    except BaseException:
        if l.EDGE in exact():
            run(['docker','network','disconnect',l.EDGE,current['Id']])
        require(exact() == {l.PRIVATE}, 'edge fence unconfirmed')
        raise


def recover(args,sub,check_inputs):
    """Only a separately approved, still-running private held process can continue."""
    deployment=Path(args.deployment).resolve()
    marker=deployment/ATTEMPT
    layer=deployment/'compose.lifecycle.yml'
    request=input_snapshot(args.recover_held,private=True)
    auth=strict_json(request[1])
    exact_fields(auth, 'subject attempt id started generation approved_held_only forward_proof report report_sha256')
    require(auth['approved_held_only'] is True and auth['subject']==sha(compact(sub)) and
            digest(auth['id']) and digest(auth['attempt']) and digest(auth['report_sha256']) and
            digest(auth['forward_proof']), 'recovery not approved')
    snapshots={str(path):input_snapshot(path,private=True) for path in (marker,layer,auth['report'])}
    require(sha(snapshots[auth['report']][1])==auth['report_sha256'] and snapshots[auth['report']][1].strip(),
            'missing incident review')
    attempt=strict_json(snapshots[str(marker)][1])
    exact_fields(attempt,'attempt receipt subject prior layer')
    require(auth['attempt']==attempt['attempt'] and attempt['subject']==auth['subject'], 'wrong attempt')
    receipt=Path(attempt['receipt'])
    require(receipt.parent==Path(args.receipts).resolve() and receipt==receipt.resolve(), 'receipt path changed')
    prior=receipt/'containers.before.json'
    original=strict_json(input_snapshot(prior,private=True)[1])
    old=backend(original)
    check_old(old,sub)
    token=environment(backend(inspect_all()))[l.TOKEN_ENV]
    require(digest(token) and token!=environment(old)[l.TOKEN_ENV] and snapshots[str(layer)][1]==
            l.layer_bytes(args.image,token,Policy(sub['owner'])) and sha(snapshots[str(layer)][1])==attempt['layer'],
            'different launch layer')
    expected=strict_json((receipt/'effective.before.json').read_bytes())
    require(sha(compact(expected))==sub['compose'],'different baseline')
    svc=expected['services'][l.SERVICE]
    svc.update(image=args.image,restart='no',networks={'podcast_private':{}})
    svc['environment'][l.TOKEN_ENV]=token
    def check():
        check_inputs()
        l.guard(args)
        require(effective_equal(args,layer,expected) and file_hash(prior)==attempt['prior'] and
                file_hash(receipt/'forward-proof.json')==auth['forward_proof'] and
                request==input_snapshot(args.recover_held,private=True) and
                all(input_snapshot(k,private=True)==v for k,v in snapshots.items()),'recovery drift')
        c=backend(inspect_all())
        require(c['Id']==auth['id'] and c['State']['StartedAt']==auth['started'],'wrong recovery container')
        l.compare_container(old,c,sub['image_id'],args.sha,token,Policy(sub['owner']))
    check()
    require(time.time()<sub['expires'],'expired recovery authority')
    save(deployment/'canonical-held-recovery.json',auth,exclusive=True)
    def stage(value):
        save(receipt/'recovery-progress.json',dict(stage=value))
    return cutover(args,sub,receipt,old,layer,token,check,None,stage,auth)


def effective_equal(args,layer,expected):
    return compact(l.effective(args,layer))==compact(expected)