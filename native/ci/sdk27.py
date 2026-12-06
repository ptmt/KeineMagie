"""Fail-closed SDK/tool checks and allowlisted build receipts (no Apple calls)."""
import argparse
import json
from pathlib import Path
import plistlib
import re
import subprocess


def version(value):
    if not isinstance(value, str) or not re.fullmatch(r'\d+(?:\.\d+){0,2}', value):
        raise ValueError('Malformed tool/SDK version')
    result = tuple(map(int, value.split('.')))
    if result[0] < 27:
        raise ValueError('Xcode and iPhoneOS SDK must be >=27')
    return result


def tool_versions(xcode, sdk):
    match = re.fullmatch(r'Xcode ([\d.]+)\nBuild version ([A-Za-z0-9]+)\n?', xcode)
    if not match:
        raise ValueError('Unrecognized xcodebuild version output')
    version(match[1])
    version(sdk.strip())
    return {'xcode': match[1], 'xcode_build': match[2], 'iphoneos_sdk': sdk.strip()}


def uploader(help_text):
    """Recognize complete supported command shapes; never default on unknown help."""
    options = set(re.findall(r'(?<![\w-])--?[A-Za-z][A-Za-z-]*\b', help_text))
    legacy = {'--validate-app', '--upload-app', '-f', '-t', '--apiKey', '--apiIssuer'}
    modern = {'--validate-app', '--upload-package', '--api-key', '--api-issuer'}
    # Match each command's documented arguments, not flags mentioned by unrelated
    # commands (27's generate-jwt still documents camelCase authentication).
    package = r'<(?:file|filepath|path|ipa|package)>'
    prefix = r'^\s*(?:altool\s+)?'
    positional = all(re.search(prefix + re.escape(command) + r'\s+' + package,
                               help_text, re.I | re.M)
                     for command in ('--validate-app', '--upload-package'))
    legacy_commands = all(re.search(prefix + re.escape(command) + r'\s+-f\s+' + package
                                    + r'\s+(?:-t|--type)\s+<(?:platform|type)>',
                                    help_text, re.I | re.M)
                          for command in ('--validate-app', '--upload-app'))
    is_modern = modern <= options and positional
    is_legacy = legacy <= options and legacy_commands
    if is_modern == is_legacy:
        raise ValueError('Unknown or ambiguous altool help; refusing Apple calls')
    return 'modern' if is_modern else 'legacy'


def application_metadata(plist):
    sdk = plist.get('DTSDKName')
    match = re.fullmatch(r'iphoneos([\d.]+)', sdk) if isinstance(sdk, str) else None
    if not match:
        raise ValueError('Archive application must identify an iPhoneOS SDK')
    version(match[1])
    xcode = plist.get('DTXcode')
    if not isinstance(xcode, str) or not re.fullmatch(r'\d{4}', xcode) or int(xcode) < 2700:
        raise ValueError('Archive application DTXcode must be >=2700')
    keys = ('DTSDKName', 'DTXcode', 'DTXcodeBuild', 'CFBundleIdentifier',
            'CFBundleShortVersionString', 'CFBundleVersion', 'MinimumOSVersion')
    record = {key: plist[key] for key in keys if key in plist}
    if any(not isinstance(value, str) or any(ord(c) < 32 for c in value) for value in record.values()):
        raise ValueError('Invalid application receipt metadata')
    return record


def run(*args):
    return subprocess.check_output(args, text=True)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    commands = parser.add_subparsers(dest='command', required=True)
    tool = commands.add_parser('toolchain')
    tool.add_argument('--output', type=Path, required=True)
    app = commands.add_parser('application')
    app.add_argument('plist', type=Path)
    app.add_argument('--output', type=Path, required=True)
    upload = commands.add_parser('uploader')
    upload.add_argument('help', type=Path)
    args = parser.parse_args()
    if args.command == 'uploader':
        print(uploader(args.help.read_text()))
        return
    if args.command == 'toolchain':
        args.output.mkdir(parents=True, exist_ok=True)
        record = tool_versions(run('xcodebuild', '-version'),
                               run('xcrun', '--sdk', 'iphoneos', '--show-sdk-version'))
        # Capture only public tool help, before any signing environment is present.
        result = subprocess.run(['xcrun', 'altool', '--help'], text=True, capture_output=True, check=False)
        help_text = result.stdout + result.stderr
        (args.output / 'altool-help.txt').write_text(help_text)
        if result.returncode:
            raise ValueError('Selected altool --help failed; public help saved')
        record['uploader'] = uploader(help_text)
        destination = args.output / 'toolchain.json'
    else:
        with args.plist.open('rb') as source:
            record = application_metadata(plistlib.load(source))
        destination = args.output
        destination.parent.mkdir(parents=True, exist_ok=True)
    encoded = json.dumps(record, sort_keys=True)
    destination.write_text(encoded + '\n')
    print(encoded)


if __name__ == '__main__':
    main()
