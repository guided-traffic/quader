import { ConnectionTestResult, ConnectionTestRun, ConnectionTestStage } from '../connection-test';
import { testStage } from './fakes-agent-settings';

// The staged results of an upstream's connection test (R-UI-288), apart from the fake upstream API so that the fake catalog's
// remotes use them without an import cycle between the two.

/** The test of an upstream that answered at `url` and let the credential in: every stage passed (R-UI-288). */
export function upstreamTestPassed(url = 'https://registry-1.docker.io/v2/', credential = 'basic'): ConnectionTestResult {
  const u = new URL(url);
  return {
    passed: true,
    durationMs: 184,
    stages: [
      testStage('address', { facts: [{ name: 'url', value: url }, { name: 'policy', value: 'none' }, { name: 'proxy', value: 'none' }] }),
      testStage('dns', { facts: [{ name: 'name', value: u.hostname }, { name: 'addresses', value: '203.0.113.7' }] }),
      testStage('tcp', { facts: [{ name: 'address', value: '203.0.113.7:443' }] }),
      testStage('tls', {
        durationMs: 41,
        facts: [
          { name: 'version', value: 'TLS 1.3' },
          { name: 'names', value: u.hostname },
          { name: 'notAfter', value: '2027-05-01' },
          { name: 'verifiedBy', value: 'system' },
        ],
      }),
      testStage('http', {
        durationMs: 84,
        facts: [
          { name: 'request', value: `GET ${url}` },
          { name: 'status', value: '200 OK' },
          { name: 'protocol', value: 'HTTP/2.0' },
        ],
      }),
      testStage('credential', { durationMs: 0, facts: [{ name: 'credential', value: credential }] }),
      testStage('format', { durationMs: 0, facts: [{ name: 'probePath', value: u.pathname.replace(/^\//, '') || 'none' }] }),
    ],
  };
}

/** A test that reached the upstream and was let in. */
export const REACHED: ConnectionTestResult = upstreamTestPassed();

/**
 * The test of `passed` failed at `stage` with `reason`, the stage changed by `over`; the stages after it not reached, as the server
 * answers a failure.
 */
export function upstreamTestFailed(
  passed: ConnectionTestResult,
  stage: string,
  reason: string,
  over: Partial<ConnectionTestStage> = {},
): ConnectionTestResult {
  const at = passed.stages.findIndex((s) => s.name === stage);
  return {
    ...passed,
    passed: false,
    stages: passed.stages.map((s, i) =>
      i < at
        ? s
        : i === at
          ? { ...s, state: 'failed', reason, ...over }
          : { ...s, state: 'not_reached', facts: [], durationMs: 0 },
    ),
  };
}

/** Hands a result's stages to `progress` one by one, as the stream does, and answers the result. */
export function streamed(result: ConnectionTestResult, progress: (run: ConnectionTestRun) => void): ConnectionTestResult {
  const planned = result.stages.map((s) => s.name);
  let run: ConnectionTestRun = { planned, stages: [], result: null };
  progress(run);
  for (const stage of result.stages.filter((s) => s.state !== 'not_reached')) {
    run = { ...run, stages: [...run.stages, stage] };
    progress(run);
  }
  return structuredClone(result);
}

/** The key a fake RPM upstream publishes in repomd.xml.key: what the stage Signature offers and shows of it (formats/rpm.md Q-RPM-95). */
export const RPM_OFFERED_KEY = {
  value: '-----BEGIN PGP PUBLIC KEY BLOCK-----\n\nmDMEZ9Q2ABYJKwYBBAHaRw8BAQdA0Ok3ExampleVendorKey\n=Ab12\n-----END PGP PUBLIC KEY BLOCK-----\n',
  userId: 'Example Vendor Release Key <release@vendor.example.com>',
  fingerprint: '6A3F0C1E9B2D4F8A7C5E1D3B9F0A2C4E6B8D0F12',
  created: '2025-03-14',
} as const;

/** The keys a test's stage Signature names as expired. */
export const EXPIRED_KEYS = ['Example Vendor 2020 <release@vendor.example.com>', 'Example Vendor 2022 <release@vendor.example.com>'] as const;

/**
 * The test of an RPM remote of `url` that ends with the stage Signature (formats/rpm.md R-RPM-018): `missing`, the upstream signs and no
 * keys are entered, with the key of repomd.xml.key offered where `offer` (Q-RPM-94, Q-RPM-95), or a key Quader ships with its preset
 * openSUSE where `offer` is `shipped`, asking no key file (Q-RPM-100); `verified`, the key entered verifies the signature; `unsigned`, the
 * upstream signs nothing and no keys are entered; `expired`, the two keys entered have expired (Q-RPM-1873). Where that stage passes, the
 * stage Package list follows (Q-RPM-99680): `elsewhere`, as `verified`, and the list names another server.
 */
export function rpmUpstreamTest(url: string, state: 'missing' | 'verified' | 'unsigned' | 'expired' | 'elsewhere', offer: boolean | 'shipped' = true): ConnectionTestResult {
  const repomd = `${url}repodata/repomd.xml`;
  const passed = upstreamTestPassed(repomd, 'none');
  const asc = [
    { name: 'request', value: `GET ${repomd}.asc` },
    { name: 'status', value: state === 'unsigned' ? '404 Not Found' : '200 OK' },
  ];
  const k = RPM_OFFERED_KEY;
  if (state === 'expired') {
    const facts = [...asc, { name: 'dataFiles', value: '5' }, { name: 'upstreamKeys', value: '2' }, ...EXPIRED_KEYS.map((value) => ({ name: 'expiredKey', value }))];
    const failed = testStage('signature', { state: 'failed', reason: 'upstream_keys_expired', detail: 'the keys have expired', facts });
    return { ...passed, passed: false, stages: [...passed.stages, failed] };
  }
  const signature =
    state === 'verified' || state === 'elsewhere'
      ? testStage('signature', { facts: [...asc, { name: 'dataFiles', value: '5' }, { name: 'upstreamKeys', value: '1' }, { name: 'signedBy', value: k.userId }] })
      : state === 'unsigned'
        ? testStage('signature', { facts: [...asc, { name: 'dataFiles', value: '5' }, { name: 'upstreamKeys', value: 'none' }] })
        : testStage('signature', {
            state: 'failed',
            reason: 'rpm_upstream_keys_missing',
            detail: `GET ${repomd}.asc answered 200: the upstream signs its repomd.xml, and rpm.upstreamKeys holds no key to verify it with, so Quader and its clients check the metadata by TLS alone; the signature names the key ${k.fingerprint}.`,
            facts: [
              ...asc,
              ...(offer === 'shipped'
                ? []
                : [
                    { name: 'request', value: `GET ${repomd}.key` },
                    { name: 'status', value: offer ? '200 OK' : '404 Not Found' },
                  ]),
              { name: 'dataFiles', value: '5' },
              { name: 'upstreamKeys', value: 'none' },
            ],
            exchange:
              offer === 'shipped'
                ? { method: 'GET', url: `${repomd}.asc`, status: 200, header: [], body: '', bodyCut: false, bodyBinary: false }
                : { method: 'GET', url: `${repomd}.key`, status: offer ? 200 : 404, header: [], body: '', bodyCut: false, bodyBinary: false },
            offer: offer
              ? {
                  setting: '/rpm/upstreamKeys',
                  value: k.value,
                  facts: [
                    { name: 'offeredKey', value: k.userId },
                    { name: 'fingerprint', value: k.fingerprint },
                    { name: 'created', value: k.created },
                    ...(offer === 'shipped' ? [{ name: 'shippedWith', value: 'openSUSE' }] : []),
                  ],
                }
              : null,
          });
  const list = `${url}repodata/3f2a6c1d9b70-primary.xml.gz`;
  const listed = [
    { name: 'request', value: `GET ${list}` },
    { name: 'status', value: '200 OK' },
  ];
  const packageList =
    state === 'missing'
      ? []
      : state === 'elsewhere'
        ? [
            testStage('packageList', {
              state: 'failed',
              reason: 'rpm_package_list_elsewhere',
              detail: `${list} sends its clients to "https://packages.vendor.example.com/el10/" for its files, where Quader checks nothing; a remote passes on only metadata whose files lie below its own URL.`,
              facts: listed,
              exchange: { method: 'GET', url: list, status: 200, header: [], body: '', bodyCut: false, bodyBinary: true },
            }),
          ]
        : [testStage('packageList', { facts: [...listed, { name: 'size', value: '48213' }] })];
  return { ...passed, passed: state !== 'missing' && state !== 'elsewhere', stages: [...passed.stages, signature, ...packageList] };
}

/**
 * The test of an Alpine remote of `url` that ends with the stage Directories (formats/alpine.md R-APK-017, Q-APK-108080): `offer`, the
 * default directories are missing and two likely ones found, which it offers; `named`, the one directory the remote names found;
 * `absent`, no index at all, so the stage before it fails.
 */
export function apkUpstreamTest(url: string, state: 'offer' | 'named' | 'absent'): ConnectionTestResult {
  const passed = upstreamTestPassed(`${url}${state === 'named' ? 'main/aarch64' : 'main/x86_64'}/APKINDEX.tar.gz`, 'none');
  const directories =
    state === 'named'
      ? testStage('directories', { facts: [{ name: 'directoryFound', value: 'main/aarch64' }] })
      : testStage('directories', {
          facts: ['latest-stable/main/x86_64', 'latest-stable/community/x86_64'].map((value) => ({ name: 'directoryMissing', value })),
          offer: { setting: '/apk/directories', value: '', values: ['main/x86_64', 'community/x86_64'], facts: [] },
        });
  const result = { ...passed, stages: [...passed.stages, directories] };
  return state === 'absent' ? upstreamTestFailed(result, 'format', 'apk_directory_missing', { detail: 'No package index was found below this address.' }) : result;
}
