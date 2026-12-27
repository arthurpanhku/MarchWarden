import test from 'node:test';
import assert from 'node:assert/strict';
import { mkdtempSync, writeFileSync, readFileSync, readdirSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join, resolve } from 'node:path';
import { spawnSync } from 'node:child_process';

function fixture(t, system, extra = {}) {
  const directory = mkdtempSync(join(tmpdir(), 'warden-vm-runner-'));
  t.after(() => rmSync(directory, { recursive: true, force: true }));
  const log = join(directory, 'order');
  const scripts = {
    uname: '#!/bin/sh\nprintf "%s\\n" "$FAKE_SYSTEM"\n',
    go: `#!/bin/sh
printf 'build\\n' >> "$ORDER_LOG"
while [ "$#" -gt 0 ]; do
  if [ "$1" = -o ]; then shift; binary=$1; break; fi
  shift
done
cat > "$binary" <<'BINARY'
#!/bin/sh
printf 'run\\n' >> "$ORDER_LOG"
if [ "\${FAKE_TEST_SKIP:-0}" = 1 ]; then
  printf '%s\\n' '--- SKIP: TestLimaBoot (0.00s)'
else
  printf '%s\\n' '--- PASS: TestLimaBoot (0.01s)'
fi
exit "\${FAKE_TEST_EXIT:-0}"
BINARY
chmod +x "$binary"
`,
    codesign: `#!/bin/sh
if [ "$1" = --force ]; then
  printf 'sign\\n' >> "$ORDER_LOG"
  [ "\${FAKE_SIGN_FAILURE:-0}" = 0 ] || exit 3
else
  printf 'verify\\n' >> "$ORDER_LOG"
fi
`,
  };
  for (const [name, content] of Object.entries(scripts)) writeFileSync(join(directory, name), content, { mode: 0o700 });
  const result = spawnSync('bash', [resolve('scripts/test-real-vm.sh')], {
    encoding: 'utf8',
    env: { ...process.env, PATH: `${directory}:${process.env.PATH}`, GO: join(directory, 'go'), TMPDIR: directory,
      FAKE_SYSTEM: system, ORDER_LOG: log, ...extra },
  });
  assert.ifError(result.error);
  assert.equal(readdirSync(directory).filter(name => name.startsWith('warden-vm-test.')).length, 0, 'temporary executable was not cleaned up');
  return { result, order: readFileSync(log, 'utf8').trim().split('\n') };
}

test('macOS signs and verifies the hostagent executable before starting the VM test', t => {
  const { result, order } = fixture(t, 'Darwin');
  assert.equal(result.status, 0, result.stderr);
  assert.deepEqual(order, ['build', 'sign', 'verify', 'run']);
});

test('a signing failure prevents VM startup and remains a failed acceptance', t => {
  const { result, order } = fixture(t, 'Darwin', { FAKE_SIGN_FAILURE: '1' });
  assert.equal(result.status, 3);
  assert.deepEqual(order, ['build', 'sign']);
});

test('Linux needs no signing and test failure cannot become a successful run', t => {
  const { result, order } = fixture(t, 'Linux', { FAKE_TEST_EXIT: '42' });
  assert.equal(result.status, 42);
  assert.deepEqual(order, ['build', 'run']);
});

test('a skipped VM test cannot be reported as completed acceptance', t => {
  const { result, order } = fixture(t, 'Linux', { FAKE_TEST_SKIP: '1' });
  assert.equal(result.status, 1);
  assert.deepEqual(order, ['build', 'run']);
  assert.match(result.stderr, /skipped test is not acceptance/);
});
