require 'yaml'

path = './.github/workflows/native-distribution.yml'
workflow = YAML.load_file(path)
triggers = workflow['on'] || workflow[true]
abort 'missing native workflow contract' unless triggers.fetch('workflow_call').fetch('inputs').fetch('source-ref').fetch('required')
job = workflow.fetch('jobs').fetch('build-native')
settings = job.fetch('strategy').fetch('matrix').fetch('settings')
expected = %w[x86_64-unknown-linux-gnu aarch64-unknown-linux-gnu x86_64-apple-darwin aarch64-apple-darwin x86_64-pc-windows-gnullvm aarch64-pc-windows-gnullvm]
gnu_path = './.github/workflows/windows-gnu-rc09.yml'
gnu_call = workflow.fetch('jobs').fetch('windows-gnu')
abort 'wrong GNU producer caller' unless gnu_call.fetch('uses') == gnu_path
abort 'GNU source is not forwarded' unless gnu_call.fetch('with').fetch('source-ref') == '${{ inputs.source-ref }}'
gnu = YAML.load_file(gnu_path)
gnu_triggers = gnu['on'] || gnu[true]
abort 'missing GNU source contract' unless gnu_triggers.fetch('workflow_call').fetch('inputs').fetch('source-ref').fetch('required')
abort 'duplicate GNU PR producer' if gnu_triggers.key?('pull_request')
gnu_jobs = gnu.fetch('jobs')
gnu_targets = gnu_jobs.fetch('cabi-gnullvm-rc').fetch('strategy').fetch('matrix').fetch('include').map { |item| item.fetch('target') }
abort 'wrong GNU target matrix' unless gnu_targets.sort == %w[x86_64-pc-windows-gnullvm aarch64-pc-windows-gnullvm].sort
abort 'incomplete combined native target matrix' unless (settings.map { |item| item.fetch('target') } + gnu_targets).sort == expected.sort
consumers = gnu_jobs.fetch('go-consumers-rc')
abort 'missing GNU producer dependency' unless consumers.fetch('needs') == 'cabi-gnullvm-rc'
actual = consumers.fetch('strategy').fetch('matrix').fetch('include').map { |item| [item.fetch('os'), item.fetch('arch'), item.fetch('go-arch'), item.fetch('target')] }
required = [['windows-latest', 'x64', 'amd64', 'x86_64-pc-windows-gnullvm'], ['windows-11-arm', 'arm64', 'arm64', 'aarch64-pc-windows-gnullvm']]
abort 'incomplete genuine Go consumer matrix' unless actual.sort == required.sort
# RC producer: full verified inputs — reviewed SDK sha guard, real CRT
# notices (cabi_gnullvm prepare AND verify), sha256 sidecar, matching-CPU
# x64 AND arm64 consumers, and the unprivileged lock bootstrap artifact.
rc_text = File.read(gnu_path)
abort 'missing reviewed SDK sha guard' unless rc_text.include?('fd5462b7f5d93b2ff981fcd3f9c7e427e47f3203c64ea91c27bcc444eebd74cd')
abort 'missing reviewed candidate lock pin' unless rc_text.include?('rc09-reviewed-lock-pin: 88ad2259c6a1f53e64db3de777aec95e473789cdb53aff8053dd9b683b1e5a6e')
abort 'missing in-tree reviewed candidate lock path' unless rc_text.include?('ci/rc09-candidate.lock')
abort 'missing RC release-role staging' unless rc_text.include?('stage_go_gnu_release.py rc') && rc_text.include?('stage-rc09-gnu')
stage_steps = gnu_jobs.fetch('stage-rc09-gnu').fetch('steps')
abort 'incorrect RC staging shell' unless stage_steps.any? { |s| s['shell'] == 'bash' && s['run'].to_s.include?('python -I scripts/stage_go_gnu_release.py rc') }
abort 'missing collectable Windows artifacts' unless stage_steps.any? { |s| s['uses'].to_s.start_with?('actions/upload-artifact@') && s.dig('with', 'name') == 'native-distribution-${{ matrix.target }}' }
abort 'missing independent RC source-SHA passing' unless rc_text.include?('KTAV_EXPECTED_SOURCE_REF')
abort 'RC producer must strictly require the committed notice hook' unless rc_text.include?('candidate source must carry exactly one committed notice hook')
abort 'missing CRT runtime notice preparation' unless rc_text.include?("cabi_gnullvm_notices.py', 'prepare'")
abort 'missing CRT runtime notice verification' unless rc_text.include?("cabi_gnullvm_notices.py', 'verify'")
abort 'missing asset sha256 sidecar role' unless rc_text.include?('.sha256')
lock_uploads = gnu_jobs.fetch('rc09-lock').fetch('steps').select { |step| step['uses'].to_s.start_with?('actions/upload-artifact@') && step.dig('with', 'name') == 'rc09-candidate-lock' }
abort 'missing RC bootstrap role rc09-candidate-lock' unless lock_uploads.size == 1 && lock_uploads.first.dig('with', 'if-no-files-found') == 'error'
%w[rc09-candidate-lock go-cabi-gnu-rc-].each do |role|
  abort "missing RC bootstrap role #{role}" unless rc_text.include?(role)
end
consumer_jobs = [gnu_jobs.fetch('go-consumers-rc')]
consumer_jobs.each do |item|
  archs = item.fetch('strategy').fetch('matrix').fetch('include').map { |entry| entry.fetch('arch') }
  abort 'incomplete RC consumer CPU matrix' unless archs.sort == %w[arm64 x64].sort
end
stager = File.read('scripts/stage_go_gnu_release.py')
rc_stager = stager.split('def stage_rc(', 2).last
abort 'missing RC manifest sidecar' unless rc_stager.include?("manifest_path = output / (asset.name + '.NOTICE.manifest.json')")
%w[ktav_cabi-windows-amd64.dll ktav_cabi-windows-arm64.dll .NOTICE.json .NOTICE.manifest.json check_embedded_notices.py source_ref target].each do |role|
  abort "missing GNU delivery role #{role}" unless stager.include?(role)
end
abort 'incompatible Go macOS runner' unless settings.select { |item| item.fetch('target').include?('apple') }.all? { |item| item.fetch('os') == 'macos-15' }
caller = YAML.load_file('.github/workflows/native-distribution-check.yml').fetch('jobs').fetch('native-distribution')
abort 'wrong native CI caller' unless caller.fetch('uses') == path
abort 'native CI source is not the explicit PR head commit' unless caller.fetch('with').fetch('source-ref') == '${{ github.event.pull_request.head.sha }}'
release = YAML.load_file('.github/workflows/release.yml').fetch('jobs')
producer = release.fetch('build-native')
abort 'production native build differs from CI' unless producer.fetch('uses') == path
abort 'production source must follow caller commit' unless producer.fetch('with').fetch('source-ref') == '${{ github.sha }}'
abort 'missing native publication gate' unless Array(release.fetch('release').fetch('needs')).include?('build-native')
downloads = release.fetch('release').fetch('steps').select { |step| step['uses'].to_s.start_with?('actions/download-artifact@') }
selectors = downloads.map { |step| step.fetch('with').slice('name', 'pattern') }
abort 'unsafe release artifact download' unless selectors == [{'pattern' => 'native-distribution-*'}]
uploads = job.fetch('steps').select { |step| step['uses'].to_s.start_with?('actions/upload-artifact@') }
distribution = uploads.find { |step| step.fetch('with').fetch('name').start_with?('native-distribution-') }
abort 'missing native notice sidecars' unless distribution && distribution.fetch('with').fetch('path').include?('.NOTICE.json') && distribution.fetch('with').fetch('path').include?('.NOTICE.manifest.json')
steps = job.fetch('steps')
%w[Prepare\ locked\ native\ notice\ resource Verify\ embedded\ resource\ and\ write\ distribution\ sidecars Run\ Go\ tests\ on\ matching\ target\ architecture].each do |name|
  step = steps.find { |item| item['name'] == name }
  abort "missing mandatory step: #{name}" unless step && !step.key?('if') && !step['continue-on-error']
end
puts 'native distribution workflow and publication gates verified'
