"""Negative guards of the RC 0.9.0 staging identity gate.

Pure, offline, no artifacts: exercises rc_identity_checks — the same
gate stage_go_gnu_release.py rc mode applies before any output is
written. Every wrong input must be rejected: a different but VALID
head, the OLD reviewed 0.8.1 lock bytes, a wrong asset/target, a wrong
crate checksum, and the historical 0.8.1 source ref itself (RC mode must
never accept it). The exact accepted identity is asserted once, so a
loosened gate fails here.
"""

import importlib.util
import sys
import unittest
from pathlib import Path

SCRIPT = Path(__file__).resolve().parents[1] / 'scripts' / 'stage_go_gnu_release.py'
_spec = importlib.util.spec_from_file_location('stage_go_gnu_release', SCRIPT)
stager = importlib.util.module_from_spec(_spec)
sys.modules.setdefault('stage_go_gnu_release', stager)
_spec.loader.exec_module(stager)

VALID_HEAD = 'efff7127de1ca98a304bc1a1a1388235c7e4fe3b'.ljust(40, '0')
SDK_SHA = 'fd5462b7f5d93b2ff981fcd3f9c7e427e47f3203c64ea91c27bcc444eebd74cd'
OTHER_VALID_HEAD = 'a' * 40
RC_LOCK_SHA = 'c57386a468908dc99e722e48975fa46ffd87b49018cca4fffb8f1f4c0dabd091'
OLD_LOCK_SHA = 'a7066ecc92727ae12c3905cbf1a2b73266da609773356f725e931682381b7a8b'
BINARY_SHA = 'b' * 64


def good_source():
    return {'source_ref': VALID_HEAD, 'candidate': '0.9.0-rc', 'core_pin': stager.RC_CORE_PIN, 'sdk_archive_sha256': SDK_SHA}


def good_runtime():
    return {'target': 'x86_64-pc-windows-gnullvm', 'binary_sha256': BINARY_SHA}


def good_identity():
    return {'target': 'x86_64-pc-windows-gnullvm', 'binary_sha256': BINARY_SHA}


def accept(source, runtime, identity, lock, expected, target):
    stager.rc_identity_checks(source, runtime, identity, lock, expected, target)


class Rc09StageGuardTests(unittest.TestCase):
    def test_exact_accepted_identity_passes(self):
        accept(good_source(), good_runtime(), good_identity(), RC_LOCK_SHA, VALID_HEAD, 'x86_64-pc-windows-gnullvm')

    def test_different_but_valid_head_is_rejected(self):
        source = good_source()
        source['source_ref'] = OTHER_VALID_HEAD
        with self.assertRaises(ValueError):
            accept(source, good_runtime(), good_identity(), RC_LOCK_SHA, VALID_HEAD, 'x86_64-pc-windows-gnullvm')

    def test_expected_head_mismatch_is_rejected(self):
        with self.assertRaises(ValueError):
            accept(good_source(), good_runtime(), good_identity(), RC_LOCK_SHA, OTHER_VALID_HEAD, 'x86_64-pc-windows-gnullvm')

    def test_historical_081_source_ref_is_rejected(self):
        source = good_source()
        source['source_ref'] = stager.SOURCE
        with self.assertRaises(ValueError):
            accept(source, good_runtime(), good_identity(), RC_LOCK_SHA, stager.SOURCE, 'x86_64-pc-windows-gnullvm')

    def test_old_reviewed_lock_is_rejected(self):
        with self.assertRaises(ValueError):
            accept(good_source(), good_runtime(), good_identity(), OLD_LOCK_SHA, VALID_HEAD, 'x86_64-pc-windows-gnullvm')

    def test_wrong_asset_target_is_rejected(self):
        runtime = good_runtime()
        runtime['target'] = 'aarch64-pc-windows-gnullvm'
        with self.assertRaises(ValueError):
            accept(good_source(), runtime, good_identity(), RC_LOCK_SHA, VALID_HEAD, 'x86_64-pc-windows-gnullvm')

    def test_wrong_binary_identity_is_rejected(self):
        identity = good_identity()
        identity['binary_sha256'] = 'c' * 64
        with self.assertRaises(ValueError):
            accept(good_source(), good_runtime(), identity, RC_LOCK_SHA, VALID_HEAD, 'x86_64-pc-windows-gnullvm')

    def test_wrong_core_pin_is_rejected(self):
        source = good_source()
        source['core_pin'] = '8' * 40
        with self.assertRaises(ValueError):
            accept(source, good_runtime(), good_identity(), RC_LOCK_SHA, VALID_HEAD, 'x86_64-pc-windows-gnullvm')

    def test_not_rc_candidate_is_rejected(self):
        source = good_source()
        source['candidate'] = '0.8.1'
        with self.assertRaises(ValueError):
            accept(source, good_runtime(), good_identity(), RC_LOCK_SHA, VALID_HEAD, 'x86_64-pc-windows-gnullvm')


if __name__ == '__main__':
    unittest.main()
