import hashlib
import json
import os
from pathlib import Path
import plistlib
import stat
import sys
from types import SimpleNamespace
import unittest
from unittest.mock import patch

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
import keinemagie_lifecycle as life


class LaunchGuard(unittest.TestCase):
    def setUp(self):
        self.args = SimpleNamespace(guard_installation='installation', guard_url='http://127.0.0.1:7070/status')
        self.label = 'dev.tinyserve.daemon'
        self.binary = '/Library/Keinemagie/tinyserved'
        self.socket = '/Library/Keinemagie/first-authority.sock'
        self.plist = '/Library/LaunchDaemons/dev.tinyserve.daemon.plist'
        digest = hashlib.sha256(b'binary').hexdigest()
        self.install = dict(launchd_domain='system', launchd_label=self.label, plist=self.plist,
                            binary=self.binary, launcher=self.binary, binary_sha256=digest, launcher_sha256=digest)
        env = dict(HOME='/Users/tinyserve', PATH='/Library/Keinemagie/bin:/usr/bin:/bin:/usr/sbin:/sbin',
                   DOCKER_CONTEXT='colima', TINYSERVE_KM_FIRST_AUTHORITY='1', TINYSERVE_FIRST_IDENTITY='1:2:'+'a'*64)
        self.job = dict(Label=self.label, UserName='tinyserve', ProgramArguments=[self.binary, 'first-launchd'],
                        EnvironmentVariables=env, KeepAlive={'SuccessfulExit': False}, RunAtLoad=True,
                        ThrottleInterval=10, ProcessType='Background', Sockets={'FirstAuthority': dict(
                            SockType='stream', SockPassive=True, SockPathName=self.socket, SockPathMode=0o666)})
        self.live = (f'system/{self.label} = {{\n\tpath = {self.plist}\n\ttype = LaunchDaemon\n\tstate = running\n'
                     f'\tprogram = {self.binary}\n\targuments = {{\n\t\t{self.binary}\n\t\tfirst-launchd\n\t}}\n'
                     '\tenvironment = {\n' + ''.join(f'\t\t{k} => {v}\n' for k,v in env.items()) +
                     '\t}\n\tdomain = system\n\tusername = tinyserve\n\tpid = 42\n\tsockets = {\n'
                     '\t\t"FirstAuthority" = {\n\t\t\ttype = stream\n\t\t\tpath = '+self.socket+
                     '\n\t\t\tmode = 666\n\t\t\tactive = 1\n\t\t\tpassive = 1\n\t\t}\n\t}\n}\n')
        self.queries = []
        self.status = json.dumps(dict(lifecycle_exception=dict(service=life.SERVICE, mode='managedCompose',
                                  policy_version=life.POLICY, automatic_up_excluded=True))).encode()
        self.nodes = {path: dict(st_uid=0, st_gid=0, st_ino=10, st_nlink=1, st_mode=mode) for path,mode in [
            ('/',stat.S_IFDIR|0o755),('/Library',stat.S_IFDIR|0o755),('/Library/LaunchDaemons',stat.S_IFDIR|0o755),
            ('/Library/Keinemagie',stat.S_IFDIR|0o750),(self.binary,stat.S_IFREG|0o550),
            (self.plist,stat.S_IFREG|0o644),(self.socket,stat.S_IFSOCK|0o666)]}
        self.process = f'501 501 1 {self.binary}\n'
        self.listener = '127.0.0.1:7070'
        self.inode = 10

    def run_command(self, cmd, **kwargs):
        if cmd[1] == 'print':
            self.queries.append(cmd[2])
            return self.live.encode()
        if cmd[0] == '/bin/ls':
            return b'metadata\n'
        if cmd[0] == '/bin/ps':
            self.assertIn('42', cmd)
            return self.process.encode()
        self.assertEqual(cmd[0], '/usr/sbin/lsof')
        self.assertIn('42', cmd)
        if 'txt' in cmd:
            return f'p42\nftxt\ni{self.inode}\nn{self.binary}\n'.encode()
        return ('p42\nf4\nn'+(self.socket if '-U' in cmd else self.listener)+'\n').encode()

    def check(self):
        raw = plistlib.dumps(self.job)
        self.install['plist_sha256'] = hashlib.sha256(raw).hexdigest()
        files = {'installation': json.dumps(self.install).encode(), self.plist: raw, self.binary:b'binary'}
        user = SimpleNamespace(pw_name='tinyserve', pw_dir='/Users/tinyserve')
        with patch.object(Path,'read_bytes',lambda p: files[str(p)]), \
             patch.object(Path,'lstat',lambda p: SimpleNamespace(**self.nodes[str(p)])), \
             patch.object(os,'getuid',return_value=501), patch.object(os,'geteuid',return_value=501), \
             patch('pwd.getpwuid',return_value=user), patch.object(life,'run',self.run_command), \
             patch('http.client.HTTPConnection') as conn, patch('urllib.request.urlopen') as get:
            response = conn.return_value.getresponse.return_value
            response.status = 200
            response.read.return_value = get.return_value.__enter__.return_value.read.return_value = self.status
            return life.guard(self.args)

    def test_legacy_gui_only(self):
        del self.install['launchd_domain']
        self.plist = self.install['plist'] = '/Users/tinyserve/Library/LaunchAgents/guard.plist'
        self.binary = self.install['binary'] = self.install['launcher'] = '/Users/tinyserve/bin/tinyserved'
        self.job = dict(Label=self.label, ProgramArguments=[self.binary], KeepAlive=True, RunAtLoad=True)
        self.live = (f'gui/501/{self.label} = {{\n\tpath = {self.plist}\n\ttype = LaunchAgent\n'
                     f'\tstate = running\n\tprogram = {self.binary}\n\tcoalition = {{\n\t\tstate = active\n\t}}\n}}\n')
        self.assertEqual(self.check(), self.install)
        for old,new in [('gui/501','system'), (self.plist,'/other'), (self.binary,self.binary+'.other')]:
            with self.subTest(old=old), patch.object(self,'live',self.live.replace(old,new)), self.assertRaises(RuntimeError):
                self.check()
        self.assertEqual(set(self.queries), {'gui/501/'+self.label})

    def test_missing_domain_cannot_select_system(self):
        del self.install['launchd_domain']
        with self.assertRaises(RuntimeError):
            self.check()
        self.assertFalse(self.queries)

    def test_system(self):
        self.assertEqual(self.check(), self.install)
        self.assertEqual(set(self.queries), {'system/'+self.label})

    def test_no_fallback_or_live_substring_matches(self):
        for old,new in [('system/', 'gui/501/'), ('running','running-old'), ('pid = 42','pid = 0'),
                        ('username = tinyserve','username = root'), ('first-launchd','first-launchd-alt'),
                        ('program = '+self.binary,'program = /other'), (self.plist, self.plist+'.old'),
                        ('FirstAuthority','Other'), ('active = 1','active = 0'), ('1:2:', '3:4:')]:
            with self.subTest(old=old), patch.object(self,'live',self.live.replace(old,new)), self.assertRaises(RuntimeError):
                self.check()
        self.assertEqual(set(self.queries), {'system/'+self.label})

    def test_ownership_and_process(self):
        for path in self.nodes:
            with self.subTest(path=path), patch.dict(self.nodes[path], st_uid=501), self.assertRaises(RuntimeError):
                self.check()
        for key,bad in [('process','0 0 1 '+self.binary), ('listener','127.0.0.1:1111'), ('inode',11)]:
            with self.subTest(key=key), patch.object(self,key,bad), self.assertRaises(RuntimeError):
                self.check()

    def test_unreviewed_settings_or_nonboolean_policy(self):
        with patch.object(self, 'live', self.live.replace('DOCKER_CONTEXT', 'DOCKER_HOST => other\n\t\tDOCKER_CONTEXT')), self.assertRaises(RuntimeError):
            self.check()
        with patch.object(self, 'status', self.status.replace(b'true', b'1')), self.assertRaises(RuntimeError):
            self.check()

    def test_untrusted_files_or_missing_live_job(self):
        for path,mode in [('/Library',stat.S_IFDIR|0o775), (self.plist,stat.S_IFLNK|0o644),
                          (self.binary,stat.S_IFREG|0o555), (self.socket,stat.S_IFREG|0o666)]:
            with self.subTest(path=path), patch.dict(self.nodes[path], st_mode=mode), self.assertRaises(RuntimeError):
                self.check()
        with patch.object(self, 'live', ''), self.assertRaises(RuntimeError):
            self.check()
        self.assertEqual(self.queries, ['system/'+self.label])

    def test_wrong_pinned_job(self):
        for key,value in [('UserName','root'), ('KeepAlive',True), ('ProgramArguments',[self.binary]), ('Sockets',{})]:
            with self.subTest(key=key), patch.dict(self.job,{key:value}), self.assertRaises(RuntimeError):
                self.check()
        with patch.dict(self.install, launchd_domain='other'), self.assertRaises(RuntimeError):
            self.check()
        self.assertFalse(self.queries)
