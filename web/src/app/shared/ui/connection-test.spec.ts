import { clearTranslations, loadTranslations } from '@angular/localize';
import { ConnectionTestRun, finishedRun } from '../../api/connection-test';
import { agentTestPassed, testStage } from '../../api/testing/fakes-agent-settings';
import { EXPIRED_KEYS, rpmUpstreamTest } from '../../api/testing/fakes-upstream-test';
import { germanTranslations } from '../../testing/german';
import xliff from '../../../locale/messages.de.xlf' with { loader: 'text' };
import { expectAccessible, renderScreen, settle, text } from '../../testing/screen';
import { ConnectionTest } from './connection-test';
import { CONNECTION_TEST_WORDS, connectionTestReport, factValue, reasonText, stageFacts, stageReason, stageTitle } from './connection-test-words';

const AT = new Date('2026-12-17T10:42:07Z');

/** A test that failed at HTTP: a proxy's 502 with its page, the stages after it not reached. */
function failedAtHttp(): ConnectionTestRun {
  const passed = agentTestPassed();
  return finishedRun({
    ...passed,
    passed: false,
    stages: passed.stages.map((s, i) =>
      i < 4
        ? s
        : i === 4
          ? testStage('http', {
              state: 'failed',
              reason: 'server_error',
              detail:
                'GET https://models.example.com/v1/models answered 502 Bad Gateway: the API does not answer there',
              facts: [{ name: 'status', value: '502 Bad Gateway' }],
              exchange: {
                method: 'GET',
                url: 'https://models.example.com/v1/models',
                status: 502,
                header: [
                  { name: 'Content-Type', value: 'text/html' },
                  { name: 'Set-Cookie', value: '[redacted]' },
                ],
                body: '<html><body><h1>502 Bad Gateway</h1></body></html>',
                bodyCut: false,
                bodyBinary: false,
              },
            })
          : testStage(s.name, { state: 'not_reached', durationMs: 0 }),
    ),
  });
}

describe('A connection test in stages (R-UI-288)', () => {
  it('R-UI-288 a passed test names its stages, each with its icon, its state for a screen reader, its time and what it learned', async () => {
    const r = await renderScreen(ConnectionTest, {
      inputs: { run: finishedRun(agentTestPassed()), at: AT },
    });
    expect(text(r.root.querySelector('[data-testid="connection-test-heading"]')!)).toBe(
      'check_circleThe connection works: 8 stages passed',
    );
    const rows = [...r.root.querySelectorAll('li.stage')];
    expect(rows.map((row) => row.querySelector('.title')!.textContent)).toEqual([
      'Address',
      'DNS',
      'TCP',
      'TLS',
      'HTTP',
      'Authentication',
      'Models',
      'Tool call',
    ]);
    expect(rows[0]!.querySelector('.icon')!.textContent).toBe('check_circle');
    expect(rows[0]!.querySelector('.visually-hidden')!.textContent).toBe(': Passed');
    expect(text(rows[3]!)).toContain('Verified bySystem roots');
    expect(text(rows[7]!)).toMatch(/Passed1\.6\ss/);
    expect(r.root.querySelector('quader-technical-details')).toBeNull();
    await expectAccessible(r.root);
  });

  it('R-UI-288 a skipped stage is not counted as passed', async () => {
    const passed = agentTestPassed();
    const stages = passed.stages.map((s) =>
      s.name === 'tls' ? testStage('tls', { state: 'skipped', reason: 'plain_http' }) : s,
    );
    const r = await renderScreen(ConnectionTest, {
      inputs: { run: finishedRun({ ...passed, stages }), at: AT },
    });
    expect(text(r.root.querySelector('[data-testid="connection-test-heading"]')!)).toMatch(
      /The connection works:\s7\sstages passed, 1\sskipped$/,
    );
  });

  it('R-UI-288 a failed stage says why in words, folds its exchange, and the stages after it are not reached', async () => {
    const r = await renderScreen(ConnectionTest, { inputs: { run: failedAtHttp(), at: AT } });
    expect(text(r.root.querySelector('[data-testid="connection-test-heading"]')!)).toBe(
      'cancelFailed at stage 5 of 8: HTTP',
    );
    const http = r.root.querySelector('[data-stage="http"]')!;
    expect(http.querySelector('.icon')!.textContent).toBe('cancel');
    expect(text(http.querySelector('.reason')!)).toBe(
      'The server answered with an error: the API does not answer at this address.',
    );
    const folded = http.querySelector('quader-technical-details')!;
    expect(folded.querySelector('h1')).toBeNull();
    expect(text(folded.querySelector('[data-testid="connection-test-exchange"]')!)).toContain(
      '502 Bad Gateway',
    );
    expect(text(folded)).toContain('Set-Cookie: [redacted]');
    const after = [...r.root.querySelectorAll('li.state-not_reached')];
    expect(after.map((row) => row.getAttribute('data-stage'))).toEqual([
      'authentication',
      'models',
      'tool_call',
    ]);
    expect(after[0]!.querySelector('.icon')!.textContent).toBe('radio_button_unchecked');
    expect(after[0]!.querySelector('.time')).toBeNull();
    await expectAccessible(r.root);
  });

  it('R-UI-288 while the test runs, the stages decided so far stand above the spinner of the next one, and nothing is copied yet', async () => {
    const passed = agentTestPassed();
    const run: ConnectionTestRun = {
      planned: passed.stages.map((s) => s.name),
      stages: passed.stages.slice(0, 3),
      result: null,
    };
    const r = await renderScreen(ConnectionTest, { inputs: { run, running: true } });
    expect(text(r.root.querySelector('[data-testid="connection-test-heading"]')!)).toBe(
      'Testing the connection: stage 4 of 8',
    );
    expect(r.root.querySelectorAll('li.stage[data-stage]')).toHaveLength(3);
    expect(text(r.root.querySelector('quader-loading')!)).toBe('Testing TLS.');
    expect(r.root.querySelector('[data-testid="connection-test-copy"]')).toBeNull();
  });

  it('R-UI-288 Copy report copies every stage with its facts, its reason, the server sentence and the exchange', async () => {
    const writeText = vi.fn<(text: string) => Promise<void>>(async () => undefined);
    Object.defineProperty(navigator, 'clipboard', { value: { writeText }, configurable: true });
    const run = failedAtHttp();
    const r = await renderScreen(ConnectionTest, { inputs: { run, at: AT } });
    r.root.querySelector<HTMLButtonElement>('[data-testid="connection-test-copy"]')!.click();
    await settle(r.fixture);
    const report = writeText.mock.calls[0]![0];
    expect(report).toBe(connectionTestReport(run, AT, 'en-US'));
    const lines = report.split('\n');
    expect(lines[0]).toBe('Failed at stage 5 of 8: HTTP');
    expect(lines[1]).toContain('(2026-12-17T10:42:07.000Z)');
    expect(report).toContain('2. DNS: Passed (3\u00a0ms)');
    expect(report).toContain('   Addresses: 203.0.113.7');
    expect(report).toContain(
      '   Reason: The server answered with an error: the API does not answer at this address.',
    );
    expect(report).toContain(
      "   Server's message: GET https://models.example.com/v1/models answered 502 Bad Gateway",
    );
    expect(report).toContain('   Request: GET https://models.example.com/v1/models');
    expect(report).toContain('     Set-Cookie: [redacted]');
    expect(report).toContain('8. Tool call: Not reached');
  });

  it('R-UI-288 an answer that is no text is named as binary, in the details and in the report', async () => {
    const run = failedAtHttp();
    const result = run.result!;
    const stages = result.stages.map((s) => (s.exchange ? { ...s, exchange: { ...s.exchange, body: '', bodyCut: true, bodyBinary: true } } : s));
    const binary = finishedRun({ ...result, stages });
    const r = await renderScreen(ConnectionTest, { inputs: { run: binary, at: AT } });
    const said = 'The answer is binary (compressed or no text), so it is not shown.';
    expect(text(r.root.querySelector('[data-testid="connection-test-exchange"] dd.note')!)).toBe(said);
    const report = connectionTestReport(binary, AT, 'en-US');
    expect(report).toContain(said);
    expect(report).not.toContain('beyond its first KiB');
  });

  it('R-UI-288 upstream keys that have expired are named in the reason of the stage and of the report, once', () => {
    const run = finishedRun(rpmUpstreamTest('https://download.vendor.example.com/el10/x86_64/', 'expired'));
    const report = connectionTestReport(run, AT, 'en-GB');
    expect(report).toContain(`Reason: These keys have expired: ${EXPIRED_KEYS.join(', ')}. Paste the distribution's current key: a distribution often publishes the same key again with a later expiry.`);
    expect(report.split(EXPIRED_KEYS[0])).toHaveLength(2);
  });

  it("R-UI-288 an answer whose head is too large is said as a bound of Quader's own", () => {
    expect(reasonText('response_head_too_large')).toBe(
      'Quader refused the answer: its status line and headers are larger than 256\u00a0KiB, the most Quader reads. The server sends too many headers, or one that is too long.',
    );
  });

  it("R-UI-288 a server's word is said in the reader's language, data stays as it is", () => {
    expect(factValue('verifiedBy', 'system, /etc/quader/ca.pem')).toEqual({
      text: 'System roots, /etc/quader/ca.pem',
      word: true,
    });
    expect(factValue('addresses', '203.0.113.7, 2001:db8::7')).toEqual({
      text: '203.0.113.7, 2001:db8::7',
      word: false,
    });
  });

  it('R-UI-288 R-AGENT-001 a count is written as the reader writes numbers, and one of a list that was cut says "at least" and why', () => {
    const models = (cut?: string): ConnectionTestRun['stages'][number] =>
      testStage('models', { facts: [{ name: 'count', value: '3950' }, ...(cut === undefined ? [] : [{ name: 'countCut', value: cut }])] });
    const said = (cut: string | undefined, locale: string) => stageFacts(models(cut), locale).map((f) => [f.label, f.text, f.note]);
    expect(said(undefined, 'en-US')).toEqual([['Models listed', '3,950', null]]);
    expect(said(undefined, 'de')).toEqual([['Models listed', '3.950', null]]);
    expect(said('too_long', 'en-US')).toEqual([['Models listed', 'at least 3,950', 'The list is longer than Quader reads.']]);
    expect(said('broken_off', 'en-US')).toEqual([['Models listed', 'at least 3,950', 'The list broke off.']]);
    const index = testStage('index', { facts: ['records', 'recordsAtLeast', 'recordsLeftOut'].map((name) => ({ name, value: '1234567' })) });
    expect(stageFacts(index, 'en-US').map((f) => f.text)).toEqual(['1,234,567', '1,234,567', '1,234,567']);
    expect(stageFacts(index, 'de').map((f) => f.text)).toEqual(['1.234.567', '1.234.567', '1.234.567']);
    const passed = agentTestPassed();
    const run = finishedRun({ ...passed, stages: passed.stages.map((s) => (s.name === 'models' ? models('too_long') : s)) });
    expect(connectionTestReport(run, AT, 'en-US')).toContain('   Models listed: at least 3,950\n     The list is longer than Quader reads.\n');
  });

  it("R-UI-288 R-AGENT-001 every reason of the language model's test has a sentence of its own", () => {
    const reasons = [
      'agent_endpoint_insecure', 'server_error', 'not_found', 'http_status', 'key_required', 'key_refused', 'model_not_listed', 'no_model',
      'no_tool_call', 'other_tool', 'endpoint_error', 'answer_too_long', 'answer_broken',
    ];
    const said = reasons.map(reasonText);
    expect(said).not.toContain(reasonText('a reason nobody words'));
    expect(new Set(said).size).toBe(reasons.length);
  });

  it('R-UI-288 R-APK-017 an Alpine index that does not read and one that Quader refuses have a sentence each, and what was left out its labels', () => {
    expect(reasonText('apk_index_unreadable')).toBe('The address answered, but not with an index apk reads.');
    expect(reasonText('apk_index_refused')).toBe(
      "The index tells apk to fetch its packages from outside the index's own folder, so Quader does not take it. The server's message names the value.",
    );
    const passed = testStage('signature', { facts: [{ name: 'leftOut', value: '1' }, { name: 'firstLeftOut', value: 'entry 2: no version' }] });
    expect(stageFacts(passed, 'en-US').map((f) => [f.label, f.text])).toEqual([['Entries left out', '1'], ['First one left out because', 'entry 2: no version']]);
  });

  it("R-UI-283 R-UI-288 a key's ID opens from the row that names the key, and the report writes it out", async () => {
    const facts = [{ name: 'signedBy', value: 'vendor.rsa.pub (RSA 4096)' }, { name: 'keyId', value: '6165ee59a1c07d4b9a2f3e58d05c41b7' }, { name: 'packages', value: '5412' }];
    const run = finishedRun({ passed: true, durationMs: 31, stages: [testStage('signature', { facts })] });
    const r = await renderScreen(ConnectionTest, { inputs: { run } });
    const row = r.root.querySelector<HTMLElement>('[data-stage="signature"]')!;
    expect([...row.querySelectorAll('dt')].map((e) => text(e))).toEqual(['Signed by a key of the upstream keys', 'Packages listed']);
    expect(text(row)).not.toContain('6165ee59');
    row.querySelector<HTMLElement>('button[aria-label="Details of the signing key"]')!.click();
    await settle(r.fixture);
    expect(text(r.root.ownerDocument.body.querySelector('.hash-facts')!)).toContain('Key ID6165ee59a1c07d4b9a2f3e58d05c41b7');
    expect(connectionTestReport(run, new Date(0), 'en-US')).toContain('   Key ID: 6165ee59a1c07d4b9a2f3e58d05c41b7');
    await expectAccessible(r.root);
    expect(factValue('signedBy', 'unnamed_key')).toEqual({ text: 'A key without a user ID', word: true });
  });

  it('R-UI-288 R-RPM-018 the stage Package list says that a list names another server, and why one was not checked', () => {
    const failed = rpmUpstreamTest('https://rpm.example.com/el10/', 'elsewhere').stages.at(-1)!;
    expect(stageTitle(failed.name)).toBe('Package list');
    expect(stageReason(failed)).toBe(
      "The package list sends clients to another server for the packages, so Quader does not serve this repository. The server's message names the address.",
    );
    const passed = testStage('packageList', { facts: ['not_checked', 'no_list_read'].map((value) => ({ name: 'checkedAgainst', value })) });
    expect(stageFacts(passed, 'en-US').map((f) => f.text)).toEqual([
      'Not checked: larger than the test reads',
      'Not checked: the repository names no package list in a form Quader reads',
    ]);
  });

  it('R-UI-288 the German build says "None" in the gender of its label, in the view and in the report', () => {
    const said: Readonly<Record<string, readonly string[]>> = {
      Keine: ['policy', 'credential', 'searchUrl', 'upstreamKeys', 'packageFile', 'checkedAgainst', 'extensionAsked', 'algorithms'],
      Keiner: ['proxy', 'probePath', 'shardIndex', 'withKey', 'issuerStated', 'jwksUri'],
      Keines: ['clientCertificate', 'model'],
      'Nicht vorhanden': ['validUntil', 'a fact added later'],
    };
    const facts = Object.values(said).flat().map((name) => ({ name, value: 'none' }));
    const stage = testStage('address', { facts });
    const english = stageFacts(stage, 'en-US').map((f) => f.text);
    loadTranslations(germanTranslations());
    try {
      for (const [word, names] of Object.entries(said)) {
        for (const name of names) expect(factValue(name, 'none'), name).toEqual({ text: word, word: true });
      }
      const passed = agentTestPassed();
      const report = connectionTestReport(finishedRun({ ...passed, stages: [stage] }), AT, 'de');
      expect(report).toContain(': Keine\n');
      expect(report).toContain(': Keiner\n');
      expect(report).toContain(': Keines\n');
    } finally {
      clearTranslations();
    }
    expect(new Set(english)).toEqual(new Set(['None']));
  });

  it("R-UI-288 a sentence that sends its reader to the server's message calls it by its label, in both languages", () => {
    const called = (pointer: RegExp) => [...new Set([...xliff.matchAll(pointer)].map((m) => m[1]!.replace('&apos;', "'").toLowerCase()))];
    expect(called(/(the server&apos;s \w+) (?:names|says|holds)\b/gi)).toEqual([`the ${CONNECTION_TEST_WORDS.serverMessage.toLowerCase()}`]);
    expect(called(/((?:der|die|das) \p{L}+ des Servers) (?:nennt|sagt)\b/giu)).toEqual([`die ${germanTranslations()['failure.server-message']!.toLowerCase()}`]);
  });

  it('R-UI-288 the certificate of the outbound proxy is called its own', () => {
    expect(stageReason(testStage('tls', { state: 'failed', reason: 'proxy_certificate_untrusted' }))).toBe(
      "Quader does not accept the outbound proxy's certificate: its CA is not trusted, it has expired, or it is not issued for the proxy's name. The server was not reached.",
    );
  });
});
