"""Сохранить проверенный GNU candidate в совместимых native release roles."""

import hashlib
import json
from pathlib import Path
import shutil
import subprocess
import sys

import os

SOURCE = 'dd7a14cc1c88199b5515f5c891100dd72ef211fd'
TARGETS = {'x86_64-pc-windows-gnullvm': 'ktav_cabi-windows-amd64.dll', 'aarch64-pc-windows-gnullvm': 'ktav_cabi-windows-arm64.dll'}
RC_LOCK_SHA256 = 'c57386a468908dc99e722e48975fa46ffd87b49018cca4fffb8f1f4c0dabd091'
RC_CORE_PIN = '5ed1219a040fa93ca1071085fd6660c94912fa911de7125ae01e2a1ca8f51257'


def rc_identity_checks(source, runtime, identity, evidence_lock_sha256, expected_source_ref, expected_target, lock_sha256=RC_LOCK_SHA256, core_pin=RC_CORE_PIN):
    """Pure identity gate of the RC staging mode, isolated from artifact
    I/O so negative tests can exercise every wrong input: a different
    but VALID head, the OLD reviewed 0.8.1 lock, or a wrong asset."""
    if expected_source_ref == SOURCE:
        raise ValueError('RC mode must not reuse the historical 0.8.1 source ref')
    if source.get('source_ref') != expected_source_ref:
        raise ValueError('RC producer and expected PR head differ')
    if source.get('candidate') != '0.9.0-rc' or source.get('core_pin') != core_pin:
        raise ValueError('RC candidate identity or crate checksum differs')
    if evidence_lock_sha256 != lock_sha256:
        raise ValueError('evidence lock is not the reviewed ci/rc09-candidate.lock bytes')
    for record, name in ((runtime, 'runtime'), (identity, 'identity')):
        if record.get('target') != expected_target or record.get('binary_sha256') != identity['binary_sha256']:
            raise ValueError('wrong asset or producer identity for target: ' + name)


def stage(evidence, output, target):
    if target not in TARGETS or output.exists():
        raise ValueError('reviewed target and new release directory required')
    binary = evidence / 'ktav_cabi.dll'
    if binary.is_symlink() or not binary.is_file() or binary.stat().st_size > 128 * 1024 * 1024:
        raise ValueError('bounded regular candidate DLL required')
    report = json.loads(subprocess.check_output([sys.executable, '-I', str(Path(__file__).with_name('check_embedded_notices.py')), str(binary), str(evidence / 'NOTICE.json')]))
    runtime = json.loads((evidence / 'native-runtime-verification.json').read_bytes())
    source = json.loads((evidence / 'source-provenance.json').read_bytes())
    bundle = json.loads((evidence / 'NOTICE.json').read_bytes())
    if source['source_ref'] != SOURCE or source['target'] != target or runtime['target'] != target or runtime['binary_sha256'] != report['binary_sha256']:
        raise ValueError('source-bound GNU producer identity differs')
    if source['sdk_archive_sha256'] != 'fd5462b7f5d93b2ff981fcd3f9c7e427e47f3203c64ea91c27bcc444eebd74cd' or hashlib.sha256((evidence / 'Cargo.lock').read_bytes()).hexdigest() != 'a7066ecc92727ae12c3905cbf1a2b73266da609773356f725e931682381b7a8b':
        raise ValueError('reviewed SDK or original Go lock differs')
    compiler = bundle['rust_compiler_builtins']
    runtimes = bundle['non_cargo_runtimes']
    if compiler['profile_sha256'] != '39cbf18420d5e0c0a35fb2d5e5fbed4db755488ea0ca11414944ead9fbabab92' or len(compiler['materials']) != 14 or compiler['compiler_builtins_license'] != 'MIT AND Apache-2.0 WITH LLVM-exception':
        raise ValueError('complete reviewed compiler originals required')
    if len(runtimes) != 1 or runtimes[0]['target'] != target or runtimes[0]['catalog_sha256'] != '793c61f930c31a27f987c169eec4a07cc8c140dd16e91653fec3d029f803a816' or len(runtimes[0]['source_files']) != 58 or len(runtimes[0]['original_documents']) != 6:
        raise ValueError('complete reviewed runtime grants required')
    for item in compiler['materials']:
        raw = item['text'].encode('utf-8')
        if hashlib.sha256(raw).hexdigest() != item['sha256'] or len(raw) != item['bytes']:
            raise ValueError('delivered compiler original text differs')
    for item in runtimes[0]['original_documents']:
        if hashlib.sha256(item['text'].encode('utf-8')).hexdigest() != item['sha256']:
            raise ValueError('delivered runtime original text differs')
    output.mkdir(parents=True)
    asset = output / TARGETS[target]
    shutil.copyfile(binary, asset)
    shutil.copyfile(evidence / 'NOTICE.json', output / (asset.name + '.NOTICE.json'))
    manifest = {**report, 'binary': asset.name, 'source_ref': SOURCE, 'tooling_ref': source['tooling_ref'], 'target': target, 'sdk_archive_sha256': source['sdk_archive_sha256'], 'coverage': 'GNU native distribution role; original metadata hook only. Complete runtime and compiler grant texts remain embedded and in the adjacent NOTICE.json. No historical asset repair.'}
    (output / (asset.name + '.NOTICE.manifest.json')).write_text(json.dumps(manifest, sort_keys=True, indent=2) + '\n', encoding='utf-8')
    if asset.read_bytes() != binary.read_bytes():
        raise ValueError('staged release DLL differs')
    print(json.dumps(manifest, sort_keys=True))


def stage_rc(evidence, output, target):
    """Full RC release-role staging: production-compatible output with
    the independently passed expected PR source SHA, the reviewed SDK,
    the verified candidate lock bytes, the immutable crates.io core, the exact
    binary and the complete notice sidecars. Nothing is published."""
    if target not in TARGETS or output.exists():
        raise ValueError('reviewed target and new RC directory required')
    expected_source_ref = os.environ.get('KTAV_EXPECTED_SOURCE_REF', '')
    if not expected_source_ref:
        raise ValueError('RC mode requires KTAV_EXPECTED_SOURCE_REF')
    binary = evidence / 'ktav_cabi.dll'
    if binary.is_symlink() or not binary.is_file() or binary.stat().st_size > 128 * 1024 * 1024:
        raise ValueError('bounded regular candidate DLL required')
    report = json.loads(subprocess.check_output([sys.executable, '-I', str(Path(__file__).with_name('check_embedded_notices.py')), str(binary), str(evidence / 'NOTICE.json')]))
    runtime = json.loads((evidence / 'native-runtime-verification.json').read_bytes())
    identity = json.loads((evidence / 'native-verification.json').read_bytes())
    source = json.loads((evidence / 'source-provenance.json').read_bytes())
    bundle = json.loads((evidence / 'NOTICE.json').read_bytes())
    evidence_lock = hashlib.sha256((evidence / 'Cargo.lock').read_bytes()).hexdigest()
    rc_identity_checks(source, runtime, identity, evidence_lock, expected_source_ref, target)
    if source['sdk_archive_sha256'] != 'fd5462b7f5d93b2ff981fcd3f9c7e427e47f3203c64ea91c27bcc444eebd74cd':
        raise ValueError('reviewed SDK differs for RC candidate')
    if source.get('tooling_ref') != os.environ.get('KTAV_TOOLING_REF'):
        raise ValueError('RC tooling reference differs')
    compiler = bundle['rust_compiler_builtins']
    runtimes = bundle['non_cargo_runtimes']
    if compiler['profile_sha256'] != '39cbf18420d5e0c0a35fb2d5e5fbed4db755488ea0ca11414944ead9fbabab92' or len(compiler['materials']) != 14 or compiler['compiler_builtins_license'] != 'MIT AND Apache-2.0 WITH LLVM-exception':
        raise ValueError('complete reviewed compiler originals required')
    if len(runtimes) != 1 or runtimes[0]['target'] != target or runtimes[0]['catalog_sha256'] != '793c61f930c31a27f987c169eec4a07cc8c140dd16e91653fec3d029f803a816' or len(runtimes[0]['source_files']) != 58 or len(runtimes[0]['original_documents']) != 6:
        raise ValueError('complete reviewed runtime grants required')
    for item in compiler['materials']:
        raw = item['text'].encode('utf-8')
        if hashlib.sha256(raw).hexdigest() != item['sha256'] or len(raw) != item['bytes']:
            raise ValueError('delivered compiler original text differs')
    for item in runtimes[0]['original_documents']:
        if hashlib.sha256(item['text'].encode('utf-8')).hexdigest() != item['sha256']:
            raise ValueError('delivered runtime original text differs')
    output.mkdir(parents=True)
    asset = output / TARGETS[target]
    shutil.copyfile(binary, asset)
    shutil.copyfile(evidence / 'NOTICE.json', output / (asset.name + '.NOTICE.json'))
    manifest = {**report, 'candidate': '0.9.0-rc', 'binary': asset.name, 'source_ref': expected_source_ref, 'tooling_ref': source['tooling_ref'], 'core_pin': RC_CORE_PIN, 'candidate_lock_sha256': evidence_lock, 'sdk_archive_sha256': source['sdk_archive_sha256'], 'binary_sha256': identity['binary_sha256'], 'target': target, 'coverage': 'GNU RC 0.9.0 native distribution roles; committed notice hook only. Complete runtime and compiler grant texts remain embedded and in the adjacent NOTICE.json. Not published; no historical asset claim.'}
    manifest_path = output / (asset.name + '.NOTICE.manifest.json')
    manifest_path.write_text(json.dumps(manifest, sort_keys=True, indent=2) + '\n', encoding='utf-8')
    (output / (asset.name + '.sha256')).write_text(hashlib.sha256(asset.read_bytes()).hexdigest() + '  ' + asset.name + '\n', encoding='utf-8')
    if asset.read_bytes() != binary.read_bytes() or hashlib.sha256(asset.read_bytes()).hexdigest() != identity['binary_sha256']:
        raise ValueError('staged RC DLL differs from the verified producer')
    print(json.dumps(manifest, sort_keys=True))


if __name__ == '__main__':
    if len(sys.argv) == 5 and sys.argv[1] == 'rc':
        stage_rc(Path(sys.argv[2]), Path(sys.argv[3]), sys.argv[4])
    elif len(sys.argv) == 4:
        stage(Path(sys.argv[1]), Path(sys.argv[2]), sys.argv[3])
    else:
        raise SystemExit('usage: stage_go_gnu_release.py EVIDENCE NEW_OUTPUT TARGET | rc EVIDENCE NEW_OUTPUT TARGET')
