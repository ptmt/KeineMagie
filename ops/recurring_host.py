#!/usr/bin/python3 -I
"""Installed Tinyserve adapter. No checkout, shell, or approval from stdin."""
import fcntl
import hmac
import io
import json
import os
from pathlib import Path
import re
import secrets
import socket
import stat
import sys
import subprocess
import tempfile
import time
from types import SimpleNamespace
import zipfile

if __name__ == '__main__':
    sys.dont_write_bytecode = True
    sys.path.insert(0, str(Path(__file__).resolve().parent))

import forward_host as fh
import keinemagie_lifecycle as l
import tinyserve_deploy as ci
from forward_cutover import compact, mac, sha
from keinemagie_lifecycle import digest, exact_fields, require, run, strict_json

TICK = dict(service=l.SERVICE, protocol='managedCompose-v2', action='retry')
PINNED = {*fh.SOURCES, 'ops/recurring_launcher.go', 'ops/recurring_host.py', 'ops/tinyserve_deploy.py',
          'server/recurring.go', 'server/replacement.go', 'server/drain_protocol.go', 'server/admission_drain.go', 'server/translations.go',
          'server/podcast_worker.go', 'server/podcast_store.go', 'server/podcast_resume.go',
          'server/podcast_refresh_scheduler.go', 'server/coach.go', 'server/coach_spoken_retention.go',
          'server/Dockerfile', ci.WORKFLOW_PATH,
          '.github/workflows/server-deploy.yml'}


def receipt(x):
    return {k:v for k,v in x.items() if k not in ('protocol','service')}


def parse(raw):
    require(len(raw)<=8192, 'oversize')
    x=strict_json(raw.decode('utf-8'))
    exact_fields(x,'protocol service source_sha repository workflow run_id run_attempt image')
    require(x['protocol']==TICK['protocol'] and x['service']==l.SERVICE and
            x['repository']==ci.REPO and x['workflow']==ci.WORKFLOW and digest(x['source_sha'],40) and
            isinstance(x['image'],str) and re.fullmatch(ci.IMAGE_RE,x['image']) and
            all(type(x[k]) is int and 0<x[k]<2**63 for k in ('run_id','run_attempt')), 'bad publication')
    return x


def parse_wire(raw):
    require(len(raw)<=8192,'oversize')
    wire=strict_json(raw.decode('utf-8'))
    if not isinstance(wire,dict) or wire.get('protocol')!='km-descendant-v1':
        return parse(raw)
    exact_fields(wire,'protocol first validator candidate')
    first=parse(compact(wire['first']))
    candidate=parse(compact(wire['candidate']))
    require(digest(wire['validator']) and all(candidate[k]!=first[k] for k in
            ('source_sha','image','run_id')), 'invalid descendant request')
    return wire


class Ineligible(RuntimeError):
    """Explicit policy decision; conclusive only at the initial queue check."""


def publication(x):
    endpoint='/actions/runs/'+str(x['run_id'])
    live=ci.api(endpoint)
    base=ci.verify(live,live,receipt(x))
    listing=ci.api(endpoint+'/artifacts?name=server-image-receipt&per_page=100')
    require(listing['total_count']==len(listing['artifacts'])==1,'ambiguous publication')
    item=listing['artifacts'][0]
    require(item['name']=='server-image-receipt' and item['expired'] is False and
            type(item['id']) is int and item['id']>0,'missing receipt')
    raw=run(['gh','api','repos/'+ci.REPO+'/actions/artifacts/'+str(item['id'])+'/zip'])
    require(0<len(raw)<=16384 and item['size_in_bytes']==len(raw) and
            item['digest']=='sha256:'+sha(raw),'receipt archive digest mismatch')
    with zipfile.ZipFile(io.BytesIO(raw)) as archive:
        require(archive.namelist()==['image-receipt.json'] and archive.infolist()[0].file_size<=8192,
                'unexpected receipt archive')
        observed=strict_json(archive.read('image-receipt.json'))
        ci.verify_receipt(live,observed)
        if compact(observed)!=compact(receipt(x)):
            raise Ineligible('rejected')
    return base


# Closed set of reviewed feature surfaces, never a wildcard for Go changes.
BACKEND={'server/static.go','server/web.go','server/dictation_alignment.go',
         'server/dictation_text.go','server/learning_transcript_units.go',
         'server/podcast_transcript_units.go','server/podcast_artwork.go'}
CHECKS=('arm64_oci_and_server','exact_source_build','unchanged_store_contract',
        'prior_reader_and_writer_compatible','preservation_fixtures','no_paid_calls',
        'signed_idle_and_conditional_fence','generation_drain_ack','forward_held',
        'authenticated_activation','controller_death','repeated_upgrade')


def compatible(paths):
    return bool(paths & (ci.ASSETS | BACKEND)) and not any(
        path in PINNED or path.startswith('server/') and not path.endswith('_test.go') or ci.runtime(path)
        for path in paths-ci.ASSETS-BACKEND)


def delta(before,after):
    require(digest(before,40) and digest(after,40),'invalid commit')
    ci.git('merge-base','--is-ancestor',before,after)
    return {os.fsdecode(p) for p in ci.git('diff','--name-only','--no-renames','-z',before,after,'--').split(b'\0') if p}


def provenance(x,current):
    before=publication(x)
    source=x['source_sha']
    main=ci.api('/git/ref/heads/main')['object']['sha']
    require(digest(main,40),'bad main')
    ci.git('-c','credential.helper=!gh auth git-credential','fetch','--no-tags','--no-recurse-submodules',
           'https://github.com/'+ci.REPO+'.git',main)
    if not any(map(ci.runtime,delta(before,source))):
        raise Ineligible('rejected')
    if any(map(ci.runtime,delta(source,main))):
        raise Ineligible('stale')
    if current['source_sha']==source:
        require(current['image']==x['image'],'different image for same revision')
    else:
        try:
            paths=delta(current['source_sha'],source)
        except subprocess.CalledProcessError as error:
            # A proven non-descendant is a refusal, not an uncertain swap.
            if error.returncode==1 and error.cmd[1:3]==['merge-base','--is-ancestor']:
                raise Ineligible('rejected') from error
            raise
        if not compatible(paths):
            raise Ineligible('rejected')
    require(ci.api('/git/ref/heads/main')['object']['sha']==main,'main moved during verification')


VERIFIER=l.HOME/'.km-verifier.sock'  # The deployment path exceeds macOS sun_path.


def request_contract(context):
    """Fixed local relay, not an authority. One bounded request, EOF-framed reply."""
    endpoint=VERIFIER
    info=endpoint.lstat()
    require(stat.S_ISSOCK(info.st_mode) and info.st_uid==os.getuid() and
            stat.S_IMODE(info.st_mode)==0o600,'unsafe verifier socket')
    deadline=time.monotonic()+600
    with socket.socket(socket.AF_UNIX,socket.SOCK_STREAM) as conn:
        conn.settimeout(5)
        conn.connect(str(endpoint))
        conn.sendall(compact(context))
        conn.shutdown(socket.SHUT_WR)
        raw=bytearray()
        while len(raw)<=16384:
            remaining=deadline-time.monotonic()
            require(remaining>0,'verifier deadline')
            conn.settimeout(remaining)
            chunk=conn.recv(16385-len(raw))
            if not chunk:
                return strict_json(raw.decode('utf-8'))
            raw.extend(chunk)
    raise ValueError('oversize contract')


def private(path):
    return l.input_snapshot(path,private=True)[1]


def queue(path, request, check, execute, *, descendant=False):
    """Disarm only before send or on an authenticated busy refusal or verified result."""
    snapshot=l.input_snapshot(path,private=True)
    state=strict_json(snapshot[1])
    exact_fields(state,'armed pending head')
    require(state['armed'] is None, 'unresolved attempt')
    head=state['head']
    pending=state['pending']
    if request==TICK:
        if pending is None:
            return {'state':'idle'}
        request=parse(compact(pending))
        require(request!=TICK,'invalid pending request')
    duplicate=request['source_sha']==head['source_sha']
    if descendant and (duplicate or request['image']==head['image']):
        return dict(request,state='rejected')
    if duplicate:
        require(head['publication']==request,'not exact deployed publication')
    try:
        check(request,head)
    except Ineligible as decision:
        # Never translate an execution failure (including a later recheck)
        # into a definitive refusal. Unknown outcomes must fence both queues.
        return dict(request,state=str(decision))
    if pending and not duplicate and request!=pending:
        delta(pending['source_sha'],request['source_sha'])
        if pending['source_sha']==request['source_sha']:
            require(request['run_id']==pending['run_id'] and request['run_attempt']>pending['run_attempt'],
                    'pending publication supersession not proven')

    def persist(**changes):
        nonlocal snapshot
        require(snapshot==l.input_snapshot(path,private=True),'state changed')
        state.update(changes)
        wire=compact(state)
        l.private_atomic(path,wire)
        snapshot=l.input_snapshot(path,private=True)
        require(snapshot[1]==wire,'ledger readback')

    def arm(attempt):
        require(not duplicate and state['armed'] is None,'already attempted')
        persist(armed=dict(attempt=attempt,publication=request),pending=None)
    try:
        result=execute(request,head,arm)
    except fh.Busy:
        require(not duplicate, 'busy during readback')
        persist(armed=None,pending=request)
        return {'state':'deferred'}
    require(result['publication']==request and result['source_sha']==request['source_sha'],'wrong readback')
    if not duplicate:
        require(state['armed'] and result['generation']!=head.get('generation'), 'missing fresh generation')
        persist(head=result,pending=None,armed=None)
    require(snapshot==l.input_snapshot(path,private=True),'lost deployment receipt')
    return dict(request,state='verified',generation_sha256=sha(result['generation'].encode()))


def image_identity(image,x):
    require(image['Architecture']=='arm64' and image['Os']=='linux' and
            x['image'] in image['RepoDigests'] and re.fullmatch('sha256:[0-9a-f]{64}',image['Id']) and
            image['Config']['Labels']['org.opencontainers.image.revision']==x['source_sha'],
            'image provenance')


def artifact(prior,candidate,x,*,backend=False):
    image_identity(candidate,x)
    def defaults(image):
        config=dict(image['Config'])
        config['Labels']={k:v for k,v in config['Labels'].items() if not k.startswith('org.opencontainers.image.')}
        return compact(config)
    a,b=(img['RootFS']['Layers'] for img in (prior,candidate))
    # Pinned Dockerfile: server COPY, four web COPYs, two empty directories.
    # Layer shape is necessary but never sufficient: execute also authenticates
    # the exact backend contract and cutover checks the extracted executable.
    boundary=-7 if backend else -6
    require(candidate['Id']!=prior['Id'] and defaults(prior)==defaults(candidate) and
            len(a)==len(b)>7 and a[:boundary]==b[:boundary] and a[-2:]==b[-2:] and a!=b and
            (not backend or a[-7]!=b[-7]),'unexpected runtime layer change')
    return candidate['Id']


def describe(folder,x,image_id):
    verified=private(folder/'verified.json')
    decision=private(folder/'decision.json')
    data=strict_json(verified)
    d=strict_json(decision)
    exact_fields(data,'source_sha image generation container_id attempt no_rollback')
    require(data['source_sha']==x['source_sha']!=l.CANONICAL_SOURCE and data['image']==x['image'] and
            data['no_rollback'] is True and d['id']==data['container_id'] and d['attempt']==data['attempt'] and
            digest(data['attempt']) and d['held']['generation']==data['generation'] and d['held']['state']=='held',
            'incomplete admission receipt')
    extra={}
    evidence=l.input_snapshot(folder/'compatibility.json',private=True,absent=True)
    if evidence is not None:
        record=strict_json(evidence[1])
        require(record['publication']==x and record['image_id']==image_id and
                digest(record['validator']) and l.file_hash(folder/'validator')==record['validator'],
                'receipt validator drift')
        extra=dict(validator=record['validator'],compatibility_sha256=sha(evidence[1]))
    return dict(data,**extra,publication=x,folder=str(folder),image_id=image_id,started=d['started'],
                verified_sha256=sha(verified),decision_sha256=sha(decision),
                layer=sha(private(folder/'compose.fenced.yml')),effective=sha(private(folder/'effective.fenced.json')))


class Installation:
    def __init__(self):
        self.folder=l.ROOT/'recurring'
        self.pins={}
        def capture(path,expected=None,private=True):
            snap=l.input_snapshot(path,private=private)
            self.pins[path]=(private,snap)
            require(expected is None or sha(snap[1])==expected,'installation pin mismatch')
            return snap[1]
        capture(l.ROOT/'lifecycle.lock')
        policy=strict_json(capture(self.folder/'policy.json'))
        exact_fields(policy,'version attempt verified subject guard_url runner_sha256 authority_sha256')
        require(digest(policy['authority_sha256']),'missing compatibility authority pin')
        self.authority=capture(self.folder/'authority.pem',policy['authority_sha256'])
        require(type(policy['version']) is int and policy['version']==2 and
                digest(policy['attempt']) and digest(policy['verified']),'invalid installation')
        marker=strict_json(capture(l.ROOT/fh.ATTEMPT,policy['attempt']))
        sub=self.subject=policy['subject']
        require(marker['subject']==sha(compact(sub)) and digest(sub['validator']) and
                re.fullmatch('python@sha256:[0-9a-f]{64}',sub['helper_image']) and
                sub['sha']!=l.CANONICAL_SOURCE and digest(sub['sha'],40),'not a forward transition')
        exact_fields(sub['markers'],'canonical-activation-attempt.json compose.canonical-recovery.yml')
        for name,value in sub['markers'].items():
            capture(l.ROOT/name,value)
        origin=Path(marker['receipt'])
        verified=strict_json(capture(origin/'verified.json',policy['verified']))
        evidence=strict_json(capture(origin/'artifact-evidence.json'))
        require(verified['attempt']==marker['attempt'] and verified['source_sha']==sub['sha'] and
                verified['image']==sub['image'] and verified['no_rollback'] is True and
                evidence['source_sha']==sub['sha'] and evidence['image']==sub['image'] and
                evidence['server_sha256']==sub['validator'] and all(evidence[k] is True for k in
                ('startup_maintenance_refused','lifecycle_ack','startup_intent_handoff','preservation_fixtures',
                 'no_paid_calls','forward_held','authenticated_activation','controller_death')),
                'forward acceptance missing')
        self.runner=policy['runner_sha256']
        require(set(self.runner)==PINNED,'missing reviewed pins')
        for name,value in self.runner.items():
            require(digest(value) and capture(ci.ROOT/name,value,False)==ci.git('show',sub['sha']+':'+name),
                    'installation differs from transition')
        guard=self.folder/'guard.json'
        self.handback = 'handback_guard' in sub
        if self.handback:
            fh.handback_pair(sub, capture(origin/'guard-installation.json', sub['guard']),
                             capture(guard, sub['handback_guard']))
        else:
            capture(guard,sub['guard'])
        self.args=SimpleNamespace(deployment=l.ROOT,guard_installation=guard,guard_url=policy['guard_url'],
                  compose_executable='docker-compose',base=l.BASE,override=l.OVERRIDE,
                  forward_helper_image=sub['helper_image'],wait_seconds=600)
        configs=strict_json(capture(origin/'compose-hashes.json'))
        for path in (l.BASE,l.OVERRIDE):
            capture(path,configs[str(path)],False)
        self.verify()

    def verify(self):
        l.guard(self.args, handback=self.handback)
        for path,(private_file,snap) in self.pins.items():
            require(l.input_snapshot(path,private=private_file)==snap,'installation changed')

    def context(self,x,head):
        return dict(protocol='km-compatible-v1',publication=x,
                    transition=sha(compact(self.subject)),pins=sha(compact(self.runner)),
                    previous={k:head[k] for k in ('source_sha','image','image_id')})

    def contract(self,x,head,image_id,envelope):
        """Independent machine attestation, never authority from the webhook or image."""
        exact_fields(envelope,'proof signature')
        proof=envelope['proof']
        expires=proof['expires']
        validator=proof['validator']
        expected=dict(self.context(x,head),image_id=image_id,validator=validator,
                      expires=expires,checks={k:True for k in CHECKS})
        require(type(expires) is int and time.time()<expires and digest(validator) and
                compact(proof)==compact(expected),'invalid compatibility evidence')
        signature=envelope['signature']
        require(isinstance(signature,str) and re.fullmatch('[a-f0-9]{512,1024}',signature),
                'invalid compatibility signature')
        with tempfile.TemporaryDirectory(dir=self.folder) as scratch:
            key=Path(scratch)/'authority.pem'
            sig=Path(scratch)/'proof.sig'
            key.write_bytes(self.authority)
            sig.write_bytes(bytes.fromhex(signature))
            verify=subprocess.run(['/usr/bin/openssl','dgst','-sha256','-verify',key,'-signature',sig],
                                  input=compact(expected),capture_output=True,timeout=10)
            require(verify.returncode==0 and verify.stdout.strip()==b'Verified OK','untrusted compatibility proof')
        return validator

    def check(self,x,head,*,acquire=True):
        require(describe(Path(head['folder']),head['publication'],head['image_id'])==head,'receipt drift')
        delta(self.subject['sha'],head['source_sha'])
        if head['source_sha']!=self.subject['sha']:
            require(digest(head['validator']) and digest(head['compatibility_sha256']),'missing recurring receipt')
        provenance(x,head)
        self.verify()
        if head['source_sha']!=x['source_sha'] and delta(head['source_sha'],x['source_sha']) & BACKEND:
            # Refuse absent/invalid authority before touching the image or evicting
            # pending work. During the arm recheck the same failure fences instead.
            path=self.folder/'contracts'/(sha(compact(x))+'.json')
            snapshot=l.input_snapshot(path,private=True,absent=True)
            try:
                envelope=strict_json(snapshot[1]) if snapshot else {}
                refresh=snapshot is None or envelope['proof']['expires']<=time.time() or (
                    envelope['proof']['previous']!=self.context(x,head)['previous'])
                if refresh:
                    require(acquire,'missing or expired evidence during recheck')
                    envelope=request_contract(self.context(x,head))
                claimed=envelope['proof']['image_id']
                require(re.fullmatch('sha256:[0-9a-f]{64}',claimed),'invalid authority image id')
                self.contract(x,head,claimed,envelope)
            except (KeyError,ValueError,TypeError,RuntimeError,OSError,RecursionError) as error:
                raise Ineligible('rejected') from error
            if refresh:
                # Acceptance can take minutes. Recheck currency before staging.
                provenance(x,head)
                self.verify()
                require(snapshot==l.input_snapshot(path,private=True,absent=True),'contract changed')
                l.private_atomic(path,compact(envelope),exclusive=snapshot is None)
                require(private(path)==compact(envelope),'contract readback')


    def live(self,head):
        self.verify()
        containers=fh.inspect_all()
        old=fh.backend(containers)
        mounts=old['Mounts']
        token=fh.environment(old)[l.TOKEN_ENV]
        sub=self.subject
        layer=l.ROOT/'compose.lifecycle.yml'
        require(old['State']['Running'] and old['State']['StartedAt']==head['started'] and
                not old['HostConfig'].get('PortBindings') and not any(old['NetworkSettings'].get('Ports',{}).values()) and
                set(old['NetworkSettings']['Networks'])=={l.EDGE,l.PRIVATE} and
                all(m['Type']=='volume' for m in mounts),'unexpected backend ingress or storage')
        net=fh.decoded(['docker','network','inspect',l.PRIVATE])[0]
        require(net['Internal'] is True and sorted(v['Name'] for v in net['Containers'].values())==
                sorted([l.NAME,l.WORKER]),'unexpected private peers')
        fh.exclusive(containers,mounts,{old['Id']})
        fh.check_old(old,dict(sub,old_id=head['container_id'],old_started=head['started'],
                     old_token_sha256=sha(token.encode()),generation=head['generation']),
                     fh.Recurring(head,head['image_id'],None))
        require(sha(private(layer))==head['layer'] and private(layer)==l.layer_bytes(
                head['image'],token,fh.Policy(sub['owner'])),'wrong launch layer')
        baseline=l.effective(self.args,layer)
        require(compact(baseline)==compact(strict_json(private(Path(head['folder'])/'effective.fenced.json'))),
                'changed effective configuration')
        l.verify_live_config(baseline,old)
        label=old['Config']['Labels']['com.docker.compose.config-hash']
        require(digest(label) and l.compose(self.args,'config','--hash='+l.SERVICE,layer=layer).decode().split()==
                [l.SERVICE,label],'compose hash drift')
        image=fh.decoded(['docker','image','inspect',head['image']])[0]
        image_identity(image,head)
        require(image['Id']==old['Image'],'running image changed')
        records=l.records(self.args,mounts)
        require(compact(records)==compact({'process.json':dict(version=1,state='running',pid=1,
                generation=head['generation']),'maintenance.json':None,'complete.json':None}),'wrong process')
        return containers,old

    def candidate(self,x,old):
        run(['docker','pull','--platform','linux/arm64',x['image']])
        prior,image=fh.decoded(['docker','image','inspect',old['Image'],x['image']])
        require(prior['Id']==old['Image'],'unexpected prior image')
        previous=old['Config']['Labels']['org.opencontainers.image.revision']
        return artifact(prior,image,x,backend=bool(delta(previous,x['source_sha']) & BACKEND))

    def monitor(self,head):
        _,current=self.live(head)
        token=fh.environment(current)[l.TOKEN_ENV]
        helper=self.subject['helper_image']
        l.worker_idle()
        nonce=secrets.token_hex(32)
        suffix='-v2:'+head['generation']+':'+nonce
        proof=run(['docker','run','--rm','--network',l.PRIVATE,helper,'python','-c',fh.READY_CLIENT,
                   l.NAME+':8787',nonce,mac({'token':token},'probe'+suffix)])
        require(hmac.compare_digest(proof,mac({'token':token},'ready'+suffix).encode()),'wrong admitted generation')
        l.edge_probe(helper)
        for path,expected in [('/health',200),('/v1/history',401)]:
            status,raw=ci.https('GET','keinemagie.tinyserve.org',path,{},None)
            require(status==expected and (expected==401 or strict_json(raw)['status']=='ok'),'public readback failed')
        self.live(head)
        require(describe(Path(head['folder']),head['publication'],head['image_id'])==head,'receipt readback')

    def execute(self,x,head,arm):
        if head['source_sha']==x['source_sha']:
            self.monitor(head)
            return head
        args=self.args
        args.image,args.sha=x['image'],x['source_sha']
        original,old=self.live(head)
        previous=fh.environment(old)[l.TOKEN_ENV]
        backend=bool(delta(head['source_sha'],x['source_sha']) & BACKEND)
        image_id=self.candidate(x,old)
        proof=None
        expires=int(time.time())+900
        validator=head.get('validator',self.subject['validator'])
        if backend:
            path=self.folder/'contracts'/(sha(compact(x))+'.json')
            contract_snapshot=l.input_snapshot(path,private=True)
            proof=strict_json(contract_snapshot[1])
            validator=self.contract(x,head,image_id,proof)
            expires=min(expires,proof['proof']['expires'])
        # Carry policy invariants, not a prior approval or a substituted authority subject.
        policy={k:self.subject[k] for k in ('owner','helper_image','volumes','uncertain')}
        sub=dict(policy,sha=args.sha,image=args.image,image_id=image_id,inventory=None,
                 runner_sha256=self.runner,old_id=old['Id'],old_started=head['started'],
                 old_token_sha256=sha(previous.encode()),generation=head['generation'],
                 ci_run=x['run_id'],ci_attempt=x['run_attempt'],expires=expires,validator=validator)
        # Authenticated positive busy before expensive store inspection. A
        # separate single-use challenge later brackets the actual preview.
        fh.idle(sub,previous)
        l.worker_idle()
        folder=self.folder/secrets.token_hex(16)
        folder.mkdir(mode=0o700)
        l.sync_dir(self.folder)
        l.save(folder/'containers.before.json',original,exclusive=True)
        l.save(folder/'publication.json',x,exclusive=True)
        evidence=compact(dict(publication=x,image_id=image_id,validator=validator,contract=proof))
        l.private_atomic(folder/'compatibility.json',evidence,exclusive=True)
        l.save(folder/'previous.json',head,exclusive=True)
        token=secrets.token_hex(32)
        layer=Path(args.deployment)/'compose.lifecycle.yml'
        snapshot=l.input_snapshot(layer,private=True)
        require(snapshot[1]==l.layer_bytes(head['image'],previous,fh.Policy(sub['owner'])), 'baseline layer changed')
        staged=folder/'compose.fenced.yml'
        wire=l.layer_bytes(args.image,token,fh.Policy(sub['owner']))
        l.private_atomic(staged,wire,exclusive=True)
        expected=l.effective(args,layer)
        l.save(folder/'effective.before.json',expected,exclusive=True)
        service=expected['services'][l.SERVICE]
        service['image']=x['image']
        service['environment'][l.TOKEN_ENV]=token
        l.save(folder/'effective.fenced.json',expected,exclusive=True)

        def recheck():
            self.verify()
            require(private(folder/'compatibility.json')==evidence,'compatibility receipt drift')
            if backend:
                require(contract_snapshot==l.input_snapshot(path,private=True) and time.time()<expires,
                        'compatibility proof changed or expired')
            require(private(staged)==wire and fh.effective_equal(args,staged,expected) and
                    snapshot==l.input_snapshot(layer,private=True),'compose drift')

        def publish():
            nonlocal snapshot
            recheck()
            l.private_atomic(layer,wire)
            snapshot=l.input_snapshot(layer,private=True)
            require(snapshot[1]==wire and fh.effective_equal(args,layer,expected),'layer publication drift')

        def commit_attempt():
            self.check(x,head,acquire=False)
            recheck()
            l.worker_idle()
            arm(folder.name)

        def stage(value):
            l.save(folder/'progress.json',dict(stage=value))

        recheck()
        cycle=fh.Recurring(head,head['image_id'],commit_attempt)
        fh.cutover(args,sub,folder,old,layer,token,recheck,publish,stage,cycle=cycle)
        result=describe(folder,x,image_id)
        require(result.get('compatibility_sha256')==sha(evidence),'lost compatibility evidence')
        self.monitor(result)
        return result


def dispatch(x):
    lock=l.ROOT/'lifecycle.lock'
    expected=l.input_snapshot(lock,private=True)
    with lock.open('rb') as stream:
        fcntl.flock(stream,fcntl.LOCK_EX)
        require(os.path.samestat(os.fstat(stream.fileno()),lock.lstat()) and
                l.input_snapshot(lock,private=True)==expected,'wrong lifecycle lock')
        host=Installation()
        descendant=x['protocol']=='km-descendant-v1'
        if descendant:
            first=x['first']
            require(host.subject['sha']==first['source_sha'] and host.subject['image']==first['image']
                    and host.subject['validator']==x['validator'] and
                    type(host.subject.get('ci_run')) is int and host.subject['ci_run']==first['run_id'] and
                    type(host.subject.get('ci_attempt')) is int and host.subject['ci_attempt']==first['run_attempt'],
                    'first writer mismatch')
            x=x['candidate']
        return queue(host.folder/'state.json',x,host.check,host.execute,descendant=descendant)


if __name__=='__main__':
    os.umask(0o077)
    try:
        require(len(sys.argv)==1,'no arguments')
        request=parse_wire(sys.stdin.buffer.read(8193))
        result=dispatch(request)
    except Exception:
        result={'state':'blocked'}
    print(json.dumps(result,separators=(',',':')))