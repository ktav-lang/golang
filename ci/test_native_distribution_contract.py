"""Проверить обязательные combined targets и distribution gates в CI."""

from pathlib import Path
import shutil
import subprocess
import tempfile
import unittest

ROOT = Path(__file__).resolve().parents[1]
FILES = ['ci/check_native_distribution.rb', '.github/workflows/native-distribution.yml', '.github/workflows/windows-gnu-cabi-candidate.yml', '.github/workflows/windows-gnu-rc09.yml', '.github/workflows/native-distribution-check.yml', '.github/workflows/release.yml', 'scripts/stage_go_gnu_release.py']
GNU = '.github/workflows/windows-gnu-rc09.yml'
CALLER = '.github/workflows/native-distribution-check.yml'
NATIVE = '.github/workflows/native-distribution.yml'


class NativeDistributionContractTests(unittest.TestCase):
    def check(self, path=None, before=None, after=None):
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary)
            for name in FILES:
                destination = root / name
                destination.parent.mkdir(parents=True, exist_ok=True)
                shutil.copyfile(ROOT / name, destination)
            if path is not None:
                destination = root / path
                text = destination.read_text(encoding='utf-8')
                self.assertEqual(text.count(before), 1, 'unique actual workflow mutation anchor')
                destination.write_text(text.replace(before, after), encoding='utf-8')
            return subprocess.run(['ruby', 'ci/check_native_distribution.rb'], cwd=root, stdout=subprocess.PIPE, stderr=subprocess.PIPE, text=True, timeout=30)

    def reject(self, path, before, after, reason):
        result = self.check(path, before, after)
        self.assertNotEqual(result.returncode, 0)
        self.assertIn(reason, result.stderr)

    def test_actual_workflow_preserves_all_six_native_roles(self):
        result = self.check()
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertIn('native distribution workflow and publication gates verified', result.stdout)

    def test_missing_genuine_gnu_target_is_rejected(self):
        self.reject(GNU, '          - target: aarch64-pc-windows-gnullvm\n', '          - target: aarch64-pc-windows-msvc\n', 'wrong GNU target matrix')

    def test_missing_source_forwarding_is_rejected(self):
        self.reject(NATIVE, '      source-ref: ${{ inputs.source-ref }}\n', '      source-ref: fixed-unreviewed-source\n', 'GNU source is not forwarded')

    def test_wrong_arm_runner_is_rejected(self):
        self.reject(GNU, '          - os: windows-11-arm\n', '          - os: windows-latest\n', 'incomplete genuine Go consumer matrix')

    def test_missing_producer_dependency_is_rejected(self):
        self.reject(GNU, '    needs: cabi-gnullvm-rc\n', '    needs: missing-producer\n', 'missing GNU producer dependency')

    def test_pinned_historical_caller_sha_is_rejected(self):
        self.reject(CALLER, 'source-ref: ${{ github.event.pull_request.head.sha }}', 'source-ref: dd7a14cc1c88199b5515f5c891100dd72ef211fd', 'not the explicit PR head commit')

    def test_missing_sdk_sha_guard_is_rejected(self):
        self.reject(GNU, 'fd5462b7f5d93b2ff981fcd3f9c7e427e47f3203c64ea91c27bcc444eebd74cd', 'unverified-sdk-archive', 'missing reviewed SDK sha guard')

    def test_missing_crt_notice_verification_is_rejected(self):
        self.reject(GNU, "cabi_gnullvm_notices.py', 'verify'", "cabi_gnullvm_notices.py', 'skip'", 'missing CRT runtime notice verification')

    def test_missing_lock_bootstrap_artifact_is_rejected(self):
        upload = '          name: rc09-candidate-lock\n          path: ${{ runner.temp }}/rc09-lock/\n'
        self.reject(GNU, upload, upload.replace('name: rc09-candidate-lock', 'name: wrong-lock'), 'missing RC bootstrap role rc09-candidate-lock')

    def test_missing_rc_stage_roles_are_rejected(self):
        self.reject(GNU, 'stage_go_gnu_release.py rc', 'stage_go_gnu_release.py plain', 'missing RC release-role staging')

    def test_lenient_committed_hook_is_rejected(self):
        self.reject(GNU, 'candidate source must carry exactly one committed notice hook', 'notice hook is optional', 'RC producer must strictly require the committed notice hook')

    def test_missing_reviewed_lock_pin_is_rejected(self):
        self.reject(GNU, 'rc09-reviewed-lock-pin: 88ad2259c6a1f53e64db3de777aec95e473789cdb53aff8053dd9b683b1e5a6e', 'rc09-reviewed-lock-pin: unverified', 'missing reviewed candidate lock pin')

    def test_missing_sidecar_role_is_rejected(self):
        self.reject('scripts/stage_go_gnu_release.py', "manifest_path = output / (asset.name + '.NOTICE.manifest.json')", "manifest_path = output / (asset.name + '.unexpected.json')", 'missing RC manifest sidecar')

    def test_missing_publication_dependency_is_rejected(self):
        self.reject('.github/workflows/release.yml', '    needs: build-native\n', '    needs: missing-native\n', 'missing native publication gate')

    def test_broad_release_artifact_selector_is_rejected(self):
        self.reject('.github/workflows/release.yml', '          pattern: native-distribution-*\n', '          pattern: native-*\n', 'unsafe release artifact download')


if __name__ == '__main__':
    unittest.main()
