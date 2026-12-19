"""Forward-only volume protocol. Private trusted controller input via pipe only."""
from contextlib import contextmanager, ExitStack
from dataclasses import dataclass
import datetime
import fcntl
import hashlib
import hmac
import json
import os
from pathlib import Path
import re
import secrets
import stat
import subprocess
import sys
import tarfile
import tempfile
import time
import keinemagie_lifecycle as life
from keinemagie_lifecycle import strict_json, valid_ack, require, exact_fields, digest, emit


_NAMES = ('process.json', 'maintenance.json', 'complete.json')


def _identity(path):
    info = path.lstat()
    if not stat.S_ISREG(info.st_mode) or info.st_nlink != 1:
        raise RuntimeError('unsafe lifecycle file')
    return info.st_dev, info.st_ino


@contextmanager
def _open(path):
    expected = _identity(path)
    with os.fdopen(os.open(path, os.O_RDONLY | os.O_NOFOLLOW | os.O_NONBLOCK), 'rb') as stream:
        info = os.fstat(stream.fileno())
        if expected != (info.st_dev, info.st_ino) or not stat.S_ISREG(info.st_mode):
            raise RuntimeError('changed lifecycle file')
        yield stream, expected


def _read(path):
    try:
        with _open(path) as (stream, _):
            raw = stream.read(4097)
        if len(raw) > 4096:
            raise RuntimeError('oversize lifecycle record')
        obj = strict_json(raw.decode('utf-8'))
    except (OSError, ValueError) as exc:
        raise RuntimeError('missing or malformed lifecycle record') from exc
    if not isinstance(obj, dict) or set(obj) != {'version', 'pid', 'generation', 'state'}:
        raise RuntimeError('invalid lifecycle fields')
    return raw, obj


@dataclass(frozen=True)
class _Request:
    root: Path
    inode: tuple
    running: bytes

    def observe(self):
        records = [_read(self.root/name) for name in _NAMES]
        if (records[0][0] != self.running or not valid_ack(*(obj for _, obj in records))
                or _identity(self.root/'process.lock') != self.inode):
            raise RuntimeError('drain evidence mismatch')
        return _Ack(self, tuple(raw for raw, _ in records))


@dataclass(frozen=True)
class _Ack:
    request: _Request
    records: tuple

    @contextmanager
    def locked(self):
        """The forward-only writer must not call legacy offline_release."""
        with _open(self.request.root/'process.lock') as (stream, inode):
            fcntl.flock(stream, fcntl.LOCK_EX | fcntl.LOCK_NB)

            def verify():
                if stream.closed or inode != self.request.inode or self.request.observe() != self:
                    raise RuntimeError('locked ACK changed')

            verify()
            yield verify  # caller verifies immediately before atomic replacement


def before_request(root, pid, generation):
    """Caller must separately authenticate runtime and witness the actual request."""
    if (root.is_symlink() or type(pid) is not int or pid <= 0 or not isinstance(generation, str)
            or not re.fullmatch('[A-Za-z0-9_-]{42}[AEIMQUYcgkosw048]', generation)):
        raise RuntimeError('invalid expected identity')
    with _open(root/'process.lock') as (stream, inode):
        try:
            fcntl.flock(stream, fcntl.LOCK_EX | fcntl.LOCK_NB)
        except BlockingIOError:
            pass
        else:
            raise RuntimeError('missing running lock holder')
        raw, obj = _read(root/'process.json')
        if (type(obj['version']) is not int or type(obj['pid']) is not int or
                obj != dict(version=1, pid=pid, generation=generation, state='running')):
            raise RuntimeError('wrong running generation')
        for name in _NAMES[1:]:
            try:
                (root/name).lstat()
            except FileNotFoundError:
                continue
            raise RuntimeError('preexisting drain evidence')
        return _Request(root, inode, raw)

LOCKS = ('.lock', '.active', '.worker', '.feed-worker')


def compact(value):
    return json.dumps(value, separators=(',', ':'), sort_keys=True).encode()


def sha(raw):
    return hashlib.sha256(raw).hexdigest()


def files(root):
    def walk(directory):
        require(stat.S_ISDIR(directory.lstat().st_mode), 'not a directory')
        for path in sorted(directory.iterdir()):  # propagate traversal errors
            if stat.S_ISDIR(path.lstat().st_mode):
                yield from walk(path)
            else:
                _identity(path)
                yield path
    yield from walk(Path(root))


def inventory(mounts, state):
    result = {}
    for name, root in mounts.items():
        result[name] = {}
        for path in files(root):
            rel = str(path.relative_to(root))
            if Path(root)==state and rel.startswith('lifecycle/'):
                continue
            with _open(path) as (f, _):
                info = os.fstat(f.fileno())
                if path.name.endswith(LOCKS):
                    require(info.st_size == 0, 'nonempty advisory lock')
                result[name][rel] = dict(sha256=sha(f.read()), size=info.st_size,
                    mode=stat.S_IMODE(info.st_mode), uid=info.st_uid, gid=info.st_gid)
    return result


def snapshot_hash(mounts, state):
    return sha(compact(inventory(mounts,state)))


def writer_ids(mounts, state):
    return {str(path):list(_identity(path)) for root in mounts.values() for path in files(root)
            if path.name.endswith(LOCKS) and path != state/'lifecycle/process.lock'}


def require_sidecars(rows):
    required={'auth.json.lock','podcasts/jobs.json.lock','podcasts/jobs.json.worker',
              'podcasts/jobs.json.feed-worker'}
    for path in rows:
        if path.startswith('providers/translation-receipts/') and path.endswith('.json'):
            required.add(str(Path(path).parent/'admission.lock'))
        elif path.endswith('.json') or path=='providers/host':
            required.add(path+'.lock')
            if path.startswith('providers/quotas/'):
                required.add(path+'.active')
    require(required<=rows.keys(), 'missing writer sidecar')


def lock_writers(stack, mounts, state):
    held = {}
    for root in mounts.values():
        for path in files(root):
            if path.name.endswith(LOCKS) and path != state/'lifecycle/process.lock':
                f, held[path] = stack.enter_context(_open(path))
                fcntl.flock(f, fcntl.LOCK_EX | fcntl.LOCK_NB)
    def verify():
        require(held == {path:_identity(path) for root in mounts.values() for path in files(root)
                         if path.name.endswith(LOCKS) and path != state/'lifecycle/process.lock'},
                'writer lock set changed')
        return {str(path):list(identity) for path,identity in held.items()}
    return verify


def validate(mounts, state, validator, auth):
    require(life.file_hash(validator)==auth['validator'], 'wrong validator')
    data = inventory(mounts,state)
    require(sha(compact(data))==auth['inventory'], 'unapproved durable snapshot')
    require_sidecars(next(data[n] for n,p in mounts.items() if Path(p)==state))
    require((state/'podcasts/jobs.json').is_file(), 'missing podcast store')
    users = strict_json((state/'auth.json').read_bytes())['users']
    owners = {sha(v.encode()):v for v in users.values()}
    require(auth['owner'] in owners.values(), 'canonical owner missing')
    provider_key = None
    if auth['provider_key'] is not None:
        volume, filename = auth['provider_key'].split('/')
        require(Path(mounts[volume])!=state and re.fullmatch('[a-zA-Z0-9_-][a-zA-Z0-9._-]*',filename)
                and (state/'providers/host').is_file(), 'invalid provider key location or missing host')
        with _open(Path(mounts[volume])/filename) as (f, _):
            provider_key = f.read(33)
            require(len(provider_key)==32 and not os.fstat(f.fileno()).st_mode & 0o077 and
                    sha(provider_key)==data[volume][filename]['sha256'], 'provider key drift')
    uncertain = {}
    audio = {}
    keep = {}
    dictation_audio, ready = set(), set()
    for name, rows in data.items():
        for path, meta in rows.items():
            if path.endswith(LOCKS):
                continue
            if Path(mounts[name]) != state:
                # Non-data volumes are restricted to reviewed opaque credential/cache
                # files. Only the bound provider key is sent to the offline validator.
                require(re.fullmatch(r'[A-Za-z0-9_-][A-Za-z0-9._-]*',path) and
                        not path.lower().endswith('.json') and meta['size']>0, 'unrecognized auxiliary file')
                continue
            if re.fullmatch(r'podcasts/media/[0-9a-f]{64}\.audio',path):
                require(meta['size']>0,'empty podcast media')
                continue
            if re.fullmatch(r'spoken-audio/[0-9a-f]{64}/[0-9a-f]{64}\.audio',path):
                audio[path] = meta['sha256']
                continue
            with _open(Path(mounts[name])/path) as (f, _):
                raw = f.read()
            require(meta['sha256']==sha(raw), 'validator input drift')
            parts = path.split('/')
            if parts[0] in ('users','coach','translation-profiles','learning','dictations','providers') and len(parts)>1:
                account = parts[2] if parts[1] in ('quotas','translation-receipts') else parts[1]
                if account not in ('host','paid-budget.json','paid-months'):
                    require(Path(account).stem in owners,'unknown store owner')
            if path.endswith('.enc'):
                require(provider_key is not None,'missing encryption key')
                raw=provider_key+owners[Path(path).stem].encode()+b'\0'+raw
            if parts[0]=='dictations' and path.endswith('.wav'):
                dictation_audio.add(path)
            if path.endswith('.json'):
                obj = strict_json(raw.decode('utf-8'))
                if parts[0]=='dictations' and parts[-1]=='history.json':
                    for item in obj['items']:
                        for index in item['ready']:
                            ready.add(f"dictations/{parts[1]}/{item['id']}/{index}.wav")
                if path=='podcasts/jobs.json':
                    pending=[row for row in obj['jobs'] if row.get('translation_pending')]
                    # Go validates each checkpoint, its source evidence and identity uniqueness.
                    states = [row['state'] for row in pending]
                    require(not pending or (states.count('completed') <= 1 and
                            set(states) <= {'failed','completed'} and
                            all(row['owner']==auth['owner'] for row in pending) and
                            auth['uncertain'].get(name+'/'+path)==meta['sha256']), 'unapproved historical source')
                    require(all(row['owner'] in owners.values() for row in obj['jobs']+obj.get('subscriptions',[]))
                            and set(obj['budgets'])<=set(owners),'unknown podcast owner')
                if path.startswith('coach/'):
                    for row in obj.get('spoken',[]):
                        expires=datetime.datetime.fromisoformat(row['expires_at'].replace('Z','+00:00'))
                        require(expires.tzinfo and expires.timestamp()>time.time()+900 and
                                row['state'] not in ('expired','canceled'), 'retention would mutate evidence')
                        if row.get('digest'):
                            key='spoken-audio/'+Path(path).stem+'/'+sha(row['id'].encode())+'.audio'
                            keep[key]=row['digest']
            v = subprocess.run([validator, 'forward-validate', path], input=raw,
                               env={}, capture_output=True, timeout=30)
            require(v.returncode==0 and v.stdout in (b'valid\n', b'uncertain\n'), 'unsupported or invalid store')
            if v.stdout==b'uncertain\n':
                uncertain[name+'/'+path]=meta['sha256']
    require(dictation_audio==ready, 'unowned or missing dictation audio')
    require(keep==audio, 'unowned or changed spoken audio')
    require(uncertain==auth['uncertain'], 'historic uncertainty mismatch')
    return data


def verify_archives(backup, mounts, hashes, expected):
    require(set(hashes)=={name+'.tar' for name in mounts}==
            {p.name for p in backup.iterdir() if p.name.endswith('.tar')}, 'archive set')
    for name, rows in expected.items():
        path = backup/(name+'.tar')
        with _open(path) as (f, _):
            require(sha(f.read())==hashes[path.name], 'archive digest')
            f.seek(0)
            members = set()
            dirs = {'.'} | {str(parent) for rel in rows for parent in Path(rel).parents}
            # Include empty directories from the stable backup inventory.
            with tarfile.open(fileobj=f, mode='r:') as tar:
                for m in tar:
                    require(m.name not in members and (m.name=='.' or m.name.startswith('./'))
                            and '..' not in Path(m.name).parts, 'unsafe archive path')
                    members.add(m.name)
                    rel = str(Path(m.name))
                    if m.isdir():
                        require(m.name==('.' if rel=='.' else './'+rel) and
                                stat.S_ISDIR((Path(mounts[name])/rel).lstat().st_mode), 'unexpected directory')
                        continue
                    require(m.isfile() and m.name=='./'+rel and rel in rows and
                            rows[rel]==dict(sha256=sha(tar.extractfile(m).read()),size=m.size,
                                            mode=m.mode,uid=m.uid,gid=m.gid), 'archive member mismatch')
                require({'./'+rel for rel in rows} <= members and
                        {'.' if rel=='.' else './'+rel for rel in dirs} <= members, 'missing members')
            f.seek(0)
            require(sha(f.read())==hashes[path.name], 'archive drift')


def mac(auth, text):
    return hmac.digest(auth['token'].encode(), text.encode(), 'sha256').hex()


def signed(auth, state, generation=None, pid=None):
    message = state+'-v2:'+auth['attempt']
    if generation is not None:
        message += ':'+generation+':'+str(pid)
    return json.dumps(dict(version=2,state=state,attempt=auth['attempt'],mac=mac(auth,message)),
                      separators=(',',':')).encode()


def input_absent(path):
    try:
        path.lstat()
    except FileNotFoundError:
        return True
    return False


def message(command, fields=''):
    obj = strict_json(sys.stdin.readline())
    exact_fields(obj,'command '+fields)
    require(obj.pop('command')==command, 'command out of order')
    return obj


def rotate(state,validator,auth,prior,owner,deadline):
    wire='\n'.join([prior['token'],prior['attempt'],auth['generation'],prior['ticket'],
                   auth['token'],auth['attempt'],'']).encode('ascii')
    env=dict(HISTORY_PATH=str(state/'history.json'),AUTH_PATH=str(state/'auth.json'),
             PODCAST_CANONICAL_ADMISSIONS='1',PODCAST_CANONICAL_CONSENTED_OWNERS=auth['owner'])
    # The receipt directory is private to the helper. Stage the reviewed
    # executable in a helper-local directory, not on a writer volume.
    with tempfile.TemporaryDirectory() as tmp:
        exe=Path(tmp)/'server'
        with _open(Path(validator)) as (stream,_):
            binary=stream.read()
        require(sha(binary)==auth['validator'],'validator changed')
        exe.write_bytes(binary)
        exe.chmod(0o555)
        os.chmod(tmp,0o711)
        privileged=os.geteuid()==0
        require(time.monotonic()<deadline and time.time()<auth['expires'],'expired before rotation')
        result=subprocess.run([exe,'recurring-handoff'],input=wire,env=env,capture_output=True,
                              timeout=60,user=owner[0] if privileged else None,
                              group=owner[1] if privileged else None,extra_groups=[] if privileged else None)
        require(result.returncode==0 and result.stdout==b'held-start-required\n','replacement refused')


def helper(state, backup, mounts, validator):
    require(len(mounts)==6 and str(state) in mounts.values() and
            len({(Path(p).stat().st_dev,Path(p).stat().st_ino) for p in mounts.values()})==6 and
            all(re.fullmatch('[a-zA-Z0-9_-]+',n) for n in mounts), 'six distinct volumes required')
    root = state/'lifecycle'
    require(stat.S_ISDIR(root.lstat().st_mode), 'lifecycle missing')
    owner = root.stat().st_uid, root.stat().st_gid
    auth = strict_json(sys.stdin.readline())
    prior = None
    if auth['command']=='recurring':
        prior = auth.pop('prior')
        exact_fields(prior,'token attempt ticket')
        require(all(digest(v) for v in prior.values()) and prior['token']!=auth['token'] and
                auth['inventory'] is None, 'invalid prior generation')
        auth['inventory']=snapshot_hash(mounts,state)
    exact_fields(auth, 'owner uid provider_key expires command attempt token generation pid inventory uncertain validator')
    require(type(auth['expires']) is int and time.time()<auth['expires'], 'expired authority')
    action = auth.pop('command')
    require(action in ('observe','recover','recurring') and all(digest(auth[k]) for k in ('token','attempt','inventory','validator'))
            and isinstance(auth['uncertain'],dict) and all(map(digest,auth['uncertain'].values())), 'bad authority')
    # Mirror the candidate's privateForwardNode checks. The old writer
    # accepts existing permissive locks; never chmod or repair them here.
    def permissions():
        for path,mode in ((root,stat.S_IFDIR|0o700),(root/'process.lock',stat.S_IFREG|0o600),
                          (root/'process.json',stat.S_IFREG|0o600)):
            info=path.lstat()
            require(type(auth['uid']) is int and info.st_uid==auth['uid'] and info.st_mode==mode and
                    (path==root or info.st_nlink==1), 'lifecycle permissions')
    permissions()
    proof = backup/'forward-proof.json'
    with ExitStack() as stack:
        def identities(include_proof=True):
            paths=[p for p in backup.iterdir() if p.name.endswith('.tar')] + ([proof] if include_proof else [])+[backup/'volume-inventory.json',backup/'backup-complete.json']
            paths.extend(p for root_path in mounts.values() for p in files(root_path) if p!=root/'activation.pending')
            result={}
            for path in paths:
                info=path.lstat()
                result[path]=(info.st_dev,info.st_ino,info.st_ctime_ns,info.st_mtime_ns,info.st_size,info.st_mode,info.st_nlink)
            return result
        history = set()
        if prior and not input_absent(root/'retired'):
            info=(root/'retired').lstat()
            require(info.st_mode==stat.S_IFDIR|0o700 and info.st_uid==auth['uid'],'invalid retirement directory')
            history.add(root/'retired')
        retired = {}
        def check_retired():
            for path, (identity, expected) in retired.items():
                with _open(path) as (f, actual):
                    info=os.fstat(f.fileno())
                    require(actual==identity and info.st_uid==auth['uid'] and stat.S_IMODE(info.st_mode)==0o600
                            and f.read(513)==expected, 'prior admission changed')
        if action in ('observe','recurring'):
            request = before_request(root, auth['pid'], auth['generation'])
            if prior:
                held_raw, held_record = _read(root/'held.json')
                require(compact(held_record)==compact(dict(version=1,state='held',generation=auth['generation'],
                                                            pid=auth['pid'])), 'wrong prior held record')
                admission=signed(prior,'activate',auth['generation'],auth['pid'])
                for name, wire in [('held.json',held_raw),('admitted.json',admission)]:
                    retired[root/name]=(_identity(root/name),wire)
                check_retired()
                jobs=strict_json((state/'podcasts/jobs.json').read_bytes())
                if (any(j['state'] not in ('completed','failed','canceled') or j.get('resume_pending') for j in jobs['jobs'])
                        or any(s.get('refreshing') or s.get('refresh_claim') for s in jobs.get('subscriptions',[]))):
                    emit({'busy':True})
                    return
            require(set(root.iterdir())=={root/'process.lock',root/'process.json',*retired,*history}, 'unexpected lifecycle records')
            # No durable attempt, signal or ingress change until the exact
            # approved bytes pass the same validator used under writer locks.
            original = writer_ids(mounts,state)
            preview = validate(mounts,state,validator,auth)
            require(preview==inventory(mounts,state) and request==before_request(root,auth['pid'],auth['generation']),
                    'unstable live preflight')
            permissions()
            check_retired()
            emit({'ready':True})
            message('ack')
            life.wait_until(lambda: (root/'complete.json').exists(), 600)
            ack = request.observe()
            if prior:
                # Bind the sealed ticket before TERM. Only the candidate can
                # recompute the restart pin and authenticate the full MAC.
                seal=root/'replacement.json'
                with _open(seal) as (stream,identity):
                    raw=stream.read(513)
                    obj=strict_json(raw)
                    require(digest(obj['mac']) and compact(obj)==compact(dict(
                        version=2,state='drained',attempt=prior['ticket'],mac=obj['mac'])),
                        'wrong replacement seal')
                    retired[seal]=(identity,raw)
                check_retired()
            emit({'ack':True})
            message('confirm')
            require(original==writer_ids(mounts,state) and preview==validate(mounts,state,validator,auth), 'drain changed approved stores')
            with _open(root/'process.lock') as (stream, _):
                try:
                    fcntl.flock(stream, fcntl.LOCK_EX | fcntl.LOCK_NB)
                except BlockingIOError:
                    pass
                else:
                    raise RuntimeError('lost running lock before TERM')
                require(request.observe()==ack, 'ack drift before TERM')
                if prior:
                    require(not input_absent(root/'replacement.json'),'replacement seal lost')
                    check_retired()
            emit({'ack':True})
            message('backup')
            with ack.locked() as verify:
                permissions()
                writers = lock_writers(stack,mounts,state)
                require(writers()==original, "writer replaced during stop")
                data = validate(mounts,state,validator,auth)
                hashes = life.stable_backup(mounts,backup)
                expected = strict_json((backup/'volume-inventory.json').read_bytes())
                require(expected=={n:life.manifest(p) for n,p in mounts.items()}, 'inventory mismatch')
                emit({'hashes': hashes})
                message('handoff')
                stable=identities(False)
                verify_archives(backup,mounts,hashes,expected)
                require(data==inventory(mounts,state), 'pre-handoff drift')
                payload = dict(hashes=hashes, inventory=sha(compact(expected)), inode=request.inode,writers=original,
                               authority=sha(compact(auth)), ack=[sha(v) for v in ack.records])
                record=dict(payload=payload,mac=mac(auth,compact(payload).decode()))
                life.save(proof,record,exclusive=True)
                require(time.time()<auth['expires'], 'expired before handoff')
                intent=secrets.token_hex(32)
                deadline=time.monotonic()+60
                emit({'intent':intent})
                require(message('publish-intent','intent')['intent']==intent,'wrong intent challenge')
                writers()
                verify()
                permissions()
                check_retired()
                names={'process.lock',*_NAMES,*(p.name for p in retired),*(p.name for p in history)}
                require(set(p.name for p in root.iterdir())==names, 'unexpected lifecycle records')
                require(stable==identities(False) and strict_json(proof.read_bytes())==strict_json(compact(record)),
                        'handoff evidence changed')
                require(time.monotonic()<deadline and time.time()<auth['expires'], 'handoff expired')
                if not prior:
                    life.atomic(root/'process.json',signed(auth,'forward'),owner=owner)
                    (root/'complete.json').unlink()
                    (root/'maintenance.json').unlink()
                    life.sync_dir(root)
            if prior:
                # Drop only process.lock: the candidate must acquire it itself.
                # All writer descriptors remain locked through held activation.
                rotate(state,validator,auth,prior,owner,deadline)
                writers()
                require(data==inventory(mounts,state),'handoff changed stores')
            emit({'cleared':True})
        else:
            writers = lock_writers(stack,mounts,state)
            record = strict_json(proof.read_bytes())
            exact_fields(record,'payload mac')
            payload = record['payload']
            require(hmac.compare_digest(record['mac'],mac(auth,compact(payload).decode())) and
                    payload['authority']==sha(compact(auth)), 'invalid recovery proof')
            require(payload['writers']==writers(), 'recovery writer identity changed')
            hashes = payload['hashes']
            expected = strict_json((backup/'volume-inventory.json').read_bytes())
            require(sha(compact(expected))==payload['inventory'], 'recovery inventory drift')
            data = validate(mounts,state,validator,auth)
            verify_archives(backup,mounts,hashes,expected)
            emit({'ready':True})
        def held():
            permissions()
            names = {p.name for p in root.iterdir()}
            if 'activation.pending' in names:
                names.remove('activation.pending')
            if prior:
                names.remove('retired')
            require(names=={'process.lock','process.json','held.json'}, 'not privately held')
            _, obj = _read(root/'held.json')
            require(type(obj['version']) is int and obj['version']==1 and obj['state']=='held' and
                    obj['generation']!=auth['generation'], 'bad held record')
            current = before_request(root,obj['pid'],obj['generation'])
            require(current.inode==tuple(payload['inode']), 'process lock replaced')
            return obj
        message('held')
        life.wait_until(lambda: (root/'held.json').exists(), 120)
        new = held()
        emit({'held':new})
        require(compact(message('prepare','held')['held'])==compact(new), 'generation substitution')
        pinned=identities()
        verify_archives(backup,mounts,hashes,expected)
        require(data==validate(mounts,state,validator,auth)==inventory(mounts,state), 'pre-activation drift')
        writers()
        require(new==held(), 'lost held process')
        # Publish only a single-link inode; the Go reader rejects hard links.
        pending = root/'activation.pending'
        wire=signed(auth,'activate',new['generation'],new['pid'])
        if input_absent(pending):
            life.atomic(pending,wire,owner=owner,exclusive=True)
        else:
            require(action=='recover','unexpected pending command')
        with _open(pending) as (f, inode):
            require(f.read()==wire, 'pending activation mismatch')
            challenge=secrets.token_hex(32)
            deadline=time.monotonic()+60
            emit({'challenge':challenge})
            # Never infer consent from EOF. Only this final fresh command commits.
            require(message('activate','challenge')['challenge']==challenge, 'wrong challenge')
            writers()
            require(pinned==identities() and held()==new and _identity(pending)==inode and pending.read_bytes()==wire and
                    input_absent(root/'activate.json') and time.monotonic()<deadline and
                    time.time()<auth['expires'], 'activation changed or expired')
        os.rename(pending,root/'activate.json')
        life.sync_dir(root)
        if prior:
            admitted=root/'admitted.json'
            life.wait_until(lambda: not input_absent(admitted),60)
            with _open(admitted) as (stream,actual):
                require(actual==inode and hmac.compare_digest(stream.read(513),wire) and
                        input_absent(root/'activate.json'),'activation readback failed')
        emit({'published':True})


if __name__=='__main__':
    os.umask(0o077)
    helper(Path(sys.argv[1]), Path(sys.argv[2]), strict_json(sys.argv[3]), sys.argv[4])