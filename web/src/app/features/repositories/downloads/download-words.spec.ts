import german from '../../../../locale/messages.de.xlf' with { loader: 'text' };
import { clearTranslations, loadTranslations } from '@angular/localize';
import { downloadBulk, downloadFailure, downloadRow } from '../../../api/testing/fakes-remote-downloads';
import { RemoteDownloadBound, RemoteDownloadFailure } from '../../../api/remote-downloads-api';
import { DOWNLOAD_FAILURE_CLASSES } from '../../../api/remote-downloads-api';
import {
  BOUND_KEYS,
  attemptLines,
  boundWords,
  downloadReport,
  downloadStageRows,
  failedRequestStage,
  failureFacts,
  failureLabel,
  failureLine,
  failureSentence,
  followText,
  mirrorFollow,
  notRetriedText,
  problemFailure,
  requestStageRows,
  rowAttemptText,
  bulkStatus,
  rowStatus,
  stageReportLines,
  syncIntervalSentence,
  versionRangeText,
} from './download-words';
import { plainText } from '../../../shared/value-list';
import { limitBulkText, limitSentence } from '../../../shared/upstream-downloads/limit-words';

// The sentence of a failure is the screen's, written from its code and its members, never the server's detail (R-CUR-011, R-CUR-018).
// Unit tier, milliseconds: pure functions over a failure of a few hundred bytes.

const DETAIL = 'The server says this in English.';

function says(over: Partial<RemoteDownloadFailure>): string {
  return plainText(
    failureSentence(
      downloadFailure({
        address: null,
        target: null,
        status: null,
        retryAfter: null,
        detail: DETAIL,
        ...over,
      }),
    ),
  );
}

/** The German sentences of a failure, as the application loads them. */
function germanUnits(): Record<string, string> {
  const xml = (s: string): string =>
    s
      .replace(/&lt;/g, '<')
      .replace(/&gt;/g, '>')
      .replace(/&quot;/g, '"')
      .replace(/&apos;/g, "'")
      .replace(/&amp;/g, '&');
  const unit = /<unit id="(downloads\.(?:why|bound)\.[^"]+|downloads\.class\.(?:circuit-open|pause|held-back)|failure\.seconds)">[\s\S]*?<target>([\s\S]*?)<\/target>/g;
  const ph = (s: string): string => s.replace(/<ph id="\d+" equiv="([^"]+)"[^>]*\/>/g, '{$$$1}');
  return Object.fromEntries([...german.matchAll(unit)].map((m) => [m[1]!, xml(ph(m[2]!))]));
}

describe('The sentence of a download failure', () => {
  it('R-CUR-011 an answer of the upstream: a host it named and Quader refused is the target, a redirect to http, a document it cannot use', () => {
    expect(
      says({
        class: 'upstream_unexpected',
        code: 'foreign_host_denied',
        address: 'https://registry.npmjs.org/x',
        target: 'https://replicate.registry.example.com/x/-/x-1.tgz',
      }),
    ).toBe(
      "The upstream points to replicate.registry.example.com, which is neither the upstream nor one of the repository's further hosts, so Quader sent no request there. If you trust this host, add it to the repository's further hosts.",
    );
    expect(says({ class: 'upstream_unexpected', code: 'foreign_host_denied' })).toContain(
      'points to a host that is neither',
    );
    // R-CUR-012: a reader the target is withheld from is not told the upstream's own host in its place (Q-CUR-268).
    expect(
      says({
        class: 'upstream_unexpected',
        code: 'foreign_host_denied',
        address: 'https://registry.npmjs.org/x',
        upstreamWithheld: true,
      }),
    ).toContain('points to a host that is neither');
    expect(
      says({
        class: 'upstream_unexpected',
        code: 'insecure_redirect',
        target: 'http://registry.example.org:8080/x',
      }),
    ).toContain('plain http on registry.example.org:8080');
    expect(says({ class: 'upstream_unexpected', code: 'upstream_unexpected_status' })).toContain(
      'a status Quader does not expect',
    );
    expect(says({ class: 'upstream_unexpected', code: 'too_many_redirects' })).toContain(
      'redirected the request more often',
    );
    expect(says({ class: 'upstream_unexpected', code: 'upstream_package_mismatch' })).toContain(
      'another package',
    );
    // R-CUR-011: a renamed package is no other package; its name is in the technical details.
    expect(says({ class: 'upstream_unexpected', code: 'upstream_package_renamed', status: 200 })).toBe(
      'The upstream has this package under another name now, so nothing was stored. The technical details name it; start the download by that name.',
    );
    // R-CUR-034: a path that moved is no status Quader does not expect.
    expect(says({ class: 'upstream_unexpected', code: 'upstream_moved', status: 302 })).toBe(
      'The upstream answers this path with a redirect to another of its paths. A download in the background does not follow it; the file is stored under the other path when someone asks for it.',
    );
    expect(says({ class: 'upstream_unexpected', code: 'npm_invalid_upstream_document' })).toBe(
      says({ class: 'upstream_unexpected', code: 'nuget_invalid_upstream_document' }),
    );
  });

  it('R-CUR-011 the way to the upstream: the time it took, the network a replica sends from, the credential; the host of TLS and egress', () => {
    expect(says({ class: 'network', code: 'upstream_timeout' })).toContain(
      'did not answer in time',
    );
    expect(says({ class: 'network', code: 'source_network_unavailable' })).toContain(
      'another replica may have one',
    );
    expect(says({ class: 'network', code: 'upstream_secret_unavailable' })).toContain(
      'enters it again',
    );
    expect(says({ class: 'network', code: 'upstream_unreachable' })).toContain(
      'could not reach the upstream',
    );
    expect(
      says({
        class: 'tls',
        code: 'tls_untrusted',
        address: 'https://registry.example.com:8443/x?sig=s',
      }),
    ).toBe(
      'This installation does not trust the certificate of registry.example.com:8443. An administrator adds the certificate authority that signed it.',
    );
    expect(
      says({ class: 'egress_denied', code: 'egress_denied', address: 'https://10.0.0.1/x' }),
    ).toContain('requests to 10.0.0.1.');
    expect(says({ class: 'egress_denied', code: 'egress_denied' })).toContain(
      "requests to the upstream's address",
    );
  });

  it('R-CUR-011 what came does not hold, and the limits: digest, size, media type, the gate, the run and a bulk', () => {
    expect(says({ class: 'integrity', code: 'upstream_integrity_mismatch' })).toContain(
      'does not match the digest',
    );
    expect(says({ class: 'gate_refused', code: 'upstream_digest_missing' })).toContain(
      'announces no digest',
    );
    expect(says({ class: 'content_refused', code: 'upstream_content_type_blocked' })).toContain(
      'a page in place of the file',
    );
    // R-CUR-034: what a reader of Quader's refuses is said once, whatever the reason.
    expect(says({ class: 'content_refused', code: 'content_refused', status: 200 })).toBe(
      'Quader does not accept what the upstream sent for this file, so nothing was stored. Asking again changes nothing until the upstream publishes it differently; the technical details say what Quader refused.',
    );
    expect(says({ class: 'bound', code: 'npm_too_large' })).toBe(
      says({ class: 'bound', code: 'upstream_item_too_large' }),
    );
    expect(says({ class: 'bound', code: 'download_timeout' })).toContain(
      'the next attempt goes on from there',
    );
    expect(says({ class: 'gate_refused', code: 'vulnerability_blocked' })).toContain(
      'A vulnerability finding blocks this version',
    );
    expect(says({ class: 'gate_refused', code: 'populate_not_permitted' })).toContain(
      'not bring new content into its cache',
    );
    expect(says({ class: 'bound', code: 'bulk_max_versions' })).toContain(
      'as many versions as its limit allows',
    );
    expect(says({ class: 'bound', code: 'bulk_max_bytes' })).toContain('announced sizes');
    expect(says({ class: 'bound', code: 'bulk_stored_bytes' })).toContain(
      'stored as much as its size limit',
    );
    expect(says({ class: 'upstream_unexpected', code: 'catalogue_not_offered' })).toContain(
      'lists no sub-sections',
    );
    expect(says({ class: 'upstream_unexpected', code: 'catalogue_unavailable' })).toContain(
      'cannot read the upstream',
    );
  });

  it("R-CUR-011 Quader's own state, the wait the upstream asked for, and the class's sentence for a code the screen does not know", () => {
    expect(says({ class: 'circuit_open', code: 'not_cached_offline' })).toContain(
      'The repository is offline',
    );
    expect(says({ class: 'storage', code: 'spool_busy' })).toContain('waits for room');
    expect(says({ class: 'storage', code: 'repository_busy' })).toContain(
      'busy with the repository',
    );
    expect(says({ class: 'bound', code: 'upstream_paced' })).toContain('how many requests a minute it sends its upstream');
    expect(says({ class: 'internal', code: 'preempted' })).toContain("A client's fetch took");
    expect(
      says({ class: 'upstream_rate_limited', code: 'upstream_rate_limited', retryAfter: 240 }),
    ).toContain('asked to wait 240\u00a0s');
    expect(says({ class: 'upstream_rate_limited', code: 'upstream_rate_limited' })).not.toContain(
      'asked to wait',
    );
    expect(says({ class: 'upstream_error', code: 'a_code_of_tomorrow' })).toBe(
      'The upstream answered with an error of its own. A later attempt may succeed.',
    );
    // A Debian release no upstream key verifies has a sentence of its own, not the integrity class's "the file" (Read the index, R-DEB-036).
    expect(says({ class: 'integrity', code: 'deb_upstream_signature_invalid' })).toContain(
      "No key of the repository's upstream keys verifies the upstream's release",
    );
    // An apk index no upstream key verifies, and a package its signed index does not list, are not "the digest the upstream announced" (R-APK-015, R-APK-016).
    expect(says({ class: 'integrity', code: 'apk_upstream_signature_invalid' })).toContain(
      "verifies the upstream's index",
    );
    // The three causes of a refused apk package: another package than its name or its index says, or none Quader reads (R-APK-016).
    expect(says({ class: 'integrity', code: 'apk_identity_mismatch' })).toBe(
      'The file the upstream sent is not the package its signed index lists, or Quader cannot read it as an Alpine package, so it was not stored. The technical details say what differs.',
    );
    // An RPM repomd.xml no upstream key verifies is the whole root's metadata, not one file (R-RPM-017).
    expect(says({ class: 'integrity', code: 'rpm_upstream_signature_invalid' })).toContain(
      "verifies the upstream's repomd.xml",
    );
    // A .vsix its listed Open VSX signature does not verify is no digest the upstream announced (R-VSX-015).
    expect(says({ class: 'integrity', code: 'vsx_upstream_signature_invalid' })).toContain(
      "registry's key",
    );
    // A .vsix signed with a key outside the remote's upstream keys names the setting that decides it (R-VSX-015).
    expect(says({ class: 'integrity', code: 'vsx_upstream_key_untrusted' })).toContain(
      "not one of the repository's upstream keys",
    );
    // A Hex registry's file no key of the remote's settings verifies, or one that is not current (R-HEX-016).
    expect(says({ class: 'integrity', code: 'hex_upstream_unverified' })).toContain(
      'did not pass the check of its signature',
    );
    for (const c of DOWNLOAD_FAILURE_CLASSES) {
      const s = says({ class: c, code: 'a_code_of_tomorrow' });
      expect(s.length, c).toBeGreaterThan(20);
      expect(s, c).not.toContain(DETAIL);
    }
  });

  it('R-CUR-034 every wait inside Quader has a sentence of its own, in both languages, and none sends the reader to the log', () => {
    const waits = [
      { class: 'circuit_open', code: 'circuit_open' },
      { class: 'circuit_open', code: 'upstream_pause' },
      { class: 'bound', code: 'upstream_paced' },
      { class: 'storage', code: 'spool_busy' },
      { class: 'internal', code: 'server_busy' },
      { class: 'internal', code: 'preempted' },
      { class: 'upstream_rate_limited', code: 'upstream_rate_limited' },
    ] as const;
    for (const language of ['en', 'de']) {
      if (language === 'de') loadTranslations(germanUnits());
      const said = waits.map((w) => says(w));
      expect(new Set(said).size, language).toBe(waits.length);
      for (const s of said) expect(s).not.toMatch(/server's log|Log des Servers|\{\$/);
      // The class beside the sentence says the same: no offline upstream and no internal error.
      expect([waits[0], waits[1], waits[4], waits[5]].map((w) => failureLabel(w)), language).toEqual(
        language === 'en'
          ? ['Upstream assumed offline', 'Pause the upstream asked for', 'Held back by Quader', 'Held back by Quader']
          : ['Upstream gilt als offline', 'Vom Upstream erbetene Pause', 'Von Quader zurückgehalten', 'Von Quader zurückgehalten'],
      );
      expect(says({ class: 'internal', code: 'server_busy' })).toBe(
        language === 'en'
          ? 'This server had no memory free to read the file, so nothing was stored. Nothing is wrong with the upstream; the next attempt waits for room.'
          : 'Dieser Server hatte keinen Speicher frei, um die Datei zu lesen; es wurde nichts gespeichert. Am Upstream liegt es nicht; der nächste Versuch wartet, bis Platz ist.',
      );
      expect(says({ class: 'circuit_open', code: 'upstream_pause' })).toBe(
        language === 'en'
          ? 'The upstream asked Quader to wait before it asks again, so nothing was sent; the next attempt waits that long.'
          : 'Der Upstream hat Quader gebeten, mit der nächsten Anfrage zu warten; es wurde nichts gesendet. Der nächste Versuch wartet so lange.',
      );
    }
    clearTranslations();
  });

  it('R-CUR-011 R-UI-299 a wait that was the last attempt promises no next one and reads as an attempt, in both languages', () => {
    const waits = [
      { class: 'bound', code: 'upstream_paced' },
      { class: 'internal', code: 'preempted' },
      { class: 'circuit_open', code: 'upstream_pause' },
      { class: 'internal', code: 'server_busy' },
      { class: 'storage', code: 'spool_busy' },
      { class: 'circuit_open', code: 'circuit_open' },
      { class: 'circuit_open', code: 'upstream_assumed_offline' },
    ] as const;
    const next = /next attempt|nächste[rn]? Versuch/;
    for (const language of ['en', 'de']) {
      if (language === 'de') loadTranslations(germanUnits());
      for (const w of waits) {
        const spent = plainText(failureSentence(downloadFailure({ ...w, status: null, retry: { decision: 'none', reason: 'attempts_spent', at: null } })));
        expect(spent, `${language} ${w.code}`).not.toMatch(next);
        expect(says(w).startsWith(spent.slice(0, -1)), `${language} ${w.code}: ${spent}`).toBe(true);
        expect(says(w), `${language} ${w.code}`).toMatch(next);
      }
    }
    clearTranslations();
  });

  it("R-CUR-034 the two new classes and Quader's bounds say whose the failure is and whether another attempt helps", () => {
    expect(says({ class: 'upstream_invalid', code: 'ollama_manifest_invalid' })).toContain(
      "not what the format's protocol says",
    );
    expect(says({ class: 'upstream_invalid', code: 'a_code_of_tomorrow' })).toContain(
      'Another attempt ends the same',
    );
    expect(says({ class: 'configuration', code: 'a_code_of_tomorrow' })).toContain(
      "The repository's own settings stop the request",
    );
    expect(says({ class: 'bound', code: 'a_code_of_tomorrow' })).toContain(
      "a limit of Quader's own",
    );
    expect(says({ class: 'network', code: 'upstream_body_short' })).toContain(
      'before the whole answer of the upstream arrived',
    );
    expect(says({ class: 'tls', code: 'upstream_tls_failed' })).toContain('client certificate');
    expect(says({ class: 'tls', code: 'outbound_proxy_tls_failed' })).toBe(
      "The outbound proxy ended the secure connection, or its certificate is not trusted. An administrator checks the outbound proxy's settings.",
    );
    expect(says({ class: 'tls', code: 'upstream_ssh_host_key_refused' })).toContain('does not pin');
    expect(says({ class: 'storage', code: 'quota_exceeded' })).toContain(
      'Another attempt ends the same',
    );
  });

  it("R-UI-299 the upstream's answer names its host and its status; Quader's bound is Quader's; no sentence names a digest", () => {
    const blob = 'https://registry-1.docker.io/v2/library/nginx/blobs/sha256:' + 'a'.repeat(64);
    expect(
      says({ class: 'upstream_error', code: 'upstream_error', status: 503, address: blob }),
    ).toBe(
      'registry-1.docker.io answered 503 Service Unavailable, an error of its own. A later attempt may succeed.',
    );
    expect(
      says({ class: 'upstream_not_found', code: 'upstream_not_found', status: 404, address: blob }),
    ).toContain('answered 404 Not Found: it does not have this file');
    expect(
      says({ class: 'upstream_auth', code: 'upstream_auth_failed', status: 403, address: blob }),
    ).toContain("answered 403 Forbidden: it refused the repository's credentials");
    expect(
      says({
        class: 'upstream_unexpected',
        code: 'a_code_of_tomorrow',
        status: 410,
        address: blob,
      }),
    ).toContain('answered 410 Gone, which Quader does not expect here');
    expect(
      says({
        class: 'upstream_invalid',
        code: 'ollama_manifest_invalid',
        status: 200,
        address: blob,
      }),
    ).toContain("answered 200 OK, but what it sent is not what the format's protocol says");
    // Without a host to name, "the upstream" answered (Q-CUR-325); without a status, the class's sentence.
    expect(says({ class: 'upstream_error', code: 'upstream_error', status: 503 })).toBe(
      'The upstream answered 503 Service Unavailable, an error of its own. A later attempt may succeed.',
    );
    expect(says({ class: 'upstream_error', code: 'upstream_error' })).toBe(
      'The upstream answered with an error of its own. A later attempt may succeed.',
    );
    const bound = { key: 'model_layers' as const, limit: 10_000, value: 12_000, raisedBy: 'nobody' as const };
    for (const c of ['bound', 'upstream_invalid', 'upstream_error'] as const) {
      expect(says({ class: c, code: 'upstream_failed', status: 200, address: blob, bound })).toBe(
        "Quader refused what the upstream sent: 12,000 layers of a model's manifest, more than Quader's limit of 10,000. No setting raises this limit.",
      );
    }
    // Q-REPO-742: a document above a limit someone can raise names whose it is and who raises it; the head's bound is the code's own.
    const document = { limit: 1_048_576, value: 2_000_000 };
    const tooLarge = { class: 'bound', code: 'upstream_item_too_large', status: 200 } as const;
    expect(says({ ...tooLarge, bound: { key: 'repository_document_bytes', raisedBy: 'repository', ...document } })).toBe(
      'Quader refused a document of the upstream: its size is 1.9\u00a0MiB, the repository allows at most 1.0\u00a0MiB. A Maintainer or Owner can raise it through the API, as limits.maxMetadataBytes of the repository.',
    );
    expect(says({ ...tooLarge, bound: { key: 'installation_document_bytes', raisedBy: 'operator', ...document } })).toContain(
      'An operator can raise it as proxy.max_metadata_bytes',
    );
    expect(says({ ...tooLarge, bound: { key: 'repository_document_bytes', raisedBy: 'repository', limit: 1_048_576, value: 1_048_577 } })).toContain(
      'its size is more than 1.0\u00a0MiB, the repository allows at most 1.0\u00a0MiB.',
    );
    expect(
      says({ ...tooLarge, status: null, bound: { key: 'upstream_head_bytes', limit: 262_144, value: 262_145, raisedBy: 'nobody' } }),
    ).toBe(
      "Quader refused what the upstream sent: the head of an upstream's answer is larger than Quader's limit of 256.0\u00a0KiB. No setting raises this limit.",
    );
    // Q-CUR-330: the server sends a key of a closed list; a key this build does not know reads without a name, never as the key.
    expect(says({ class: 'bound', code: 'upstream_failed', bound: { key: 'a_bound_of_tomorrow' as never, limit: 10, value: 12, raisedBy: 'nobody' } })).toBe(
      "Quader refused what the upstream sent: 12, more than Quader's limit of 10. No setting raises this limit.",
    );
    for (const c of DOWNLOAD_FAILURE_CLASSES) {
      for (const code of ['upstream_error', 'a_code_of_tomorrow', 'upstream_integrity_mismatch']) {
        expect(
          says({
            class: c,
            code,
            status: 503,
            address: blob,
            file: 'library/nginx/blobs/sha256:' + 'a'.repeat(64),
          }),
          c,
        ).not.toMatch(/sha256|[0-9a-f]{32}/);
      }
    }
  });

  it("R-CUR-036 a reader the address is withheld from reads the preset's name or the upstream in its place, never another host", () => {
    // Q-CUR-325: the API answers address null, addressWithheld and the preset's name where the remote has one.
    const withheld = { address: null, addressWithheld: true } as const;
    expect(
      says({
        ...withheld,
        class: 'upstream_error',
        code: 'upstream_error',
        status: 503,
        upstreamName: null,
      }),
    ).toBe(
      'The upstream answered 503 Service Unavailable, an error of its own. A later attempt may succeed.',
    );
    expect(
      says({
        ...withheld,
        class: 'upstream_error',
        code: 'upstream_error',
        status: 503,
        upstreamName: 'Docker Hub',
      }),
    ).toBe(
      'Docker Hub answered 503 Service Unavailable, an error of its own. A later attempt may succeed.',
    );
    // The preset's name is words a person knows, never set as code the way a host is.
    const named = failureSentence(
      downloadFailure({
        ...withheld,
        target: null,
        class: 'upstream_error',
        code: 'upstream_error',
        status: 503,
        upstreamName: 'Docker Hub',
      }),
    );
    expect(named.parts.filter((p) => p.value !== undefined).map((p) => p.value)).not.toContain(
      'Docker Hub',
    );
    expect(
      says({
        ...withheld,
        class: 'upstream_not_found',
        code: 'upstream_not_found',
        status: 404,
        upstreamName: null,
      }),
    ).toBe(
      "The upstream answered 404 Not Found: it does not have this file. Check the package's name and version.",
    );
    expect(
      says({
        ...withheld,
        class: 'upstream_auth',
        code: 'upstream_auth_failed',
        status: 401,
        upstreamName: null,
      }),
    ).toContain("The upstream answered 401 Unauthorized: it refused the repository's credentials.");
    expect(
      says({
        ...withheld,
        class: 'upstream_unexpected',
        code: 'a_code_of_tomorrow',
        status: 410,
        upstreamName: null,
      }),
    ).toContain('The upstream answered 410 Gone, which Quader does not expect here');
    expect(
      says({
        ...withheld,
        class: 'upstream_invalid',
        code: 'ollama_manifest_invalid',
        status: 200,
        upstreamName: null,
      }),
    ).toContain(
      "The upstream answered 200 OK, but what it sent is not what the format's protocol says",
    );
    expect(says({ ...withheld, class: 'tls', code: 'tls_untrusted', upstreamName: 'Ollama' })).toBe(
      'This installation does not trust the certificate of Ollama. An administrator adds the certificate authority that signed it.',
    );
    expect(says({ ...withheld, class: 'tls', code: 'tls_untrusted', upstreamName: null })).toBe(
      "This installation does not trust the upstream's certificate. An administrator adds the certificate authority that signed it.",
    );
    // A host the upstream named is never the preset: the sentence of a refused target names no host without it.
    expect(
      says({
        ...withheld,
        class: 'upstream_unexpected',
        code: 'foreign_host_denied',
        upstreamName: 'Docker Hub',
      }),
    ).toContain('points to a host that is neither');
    // The line and the facts: the name in the host's place, the address's row says who reads it, a request without its address.
    const f = downloadFailure({
      ...withheld,
      upstreamName: 'Docker Hub',
      detail:
        'Docker Hub answered with an error of its own (status 503). A later attempt may succeed.',
      exchanges: [
        {
          role: 'file',
          method: 'GET',
          address: null,
          status: 503,
          contentType: null,
          received: 0,
          expected: null,
          ms: 40,
          answeredHost: null,
        },
      ],
      stages: [
        {
          stage: 'transfer',
          state: 'failed',
          reason: 'upstream_error',
          facts: [],
          exchange: {
            role: 'file',
            method: 'GET',
            address: null,
            status: 503,
            contentType: null,
            received: 0,
            expected: null,
            ms: 40,
            answeredHost: null,
          },
        },
      ],
    });
    expect(failureLine(f).host).toBe('Docker Hub');
    expect(failureFacts(f)).toContainEqual([
      'Address',
      "The address is shown to the repository's Maintainers and Owners and to who reads its settings.",
    ]);
    expect(downloadStageRows(f, 'en-US')[0]!.exchange![0]).toEqual({
      label: 'Request',
      text: 'GET',
      kind: 'code',
      note: "The address is shown to the repository's Maintainers and Owners and to who reads its settings.",
    });
    expect(
      downloadReport(
        {
          subject: 'library/nginx 1.27',
          origin: null,
          state: 'Failed',
          failure: f,
          stages: [],
          client: false,
        },
        new Date(0),
        'en-US',
      ),
    ).not.toContain('registry');
  });

  it('R-CUR-036 a limit whose upstream is no preset says the upstream to a reader the host is withheld from', () => {
    // Q-CUR-325: the limit's `upstream` is null for such a reader; a preset's name stands as before.
    const l = {
      upstream: null,
      since: '2026-12-21T05:30:00Z',
      until: '2026-12-21T06:12:00Z',
      hinted: true,
    };
    expect(limitSentence(l, Date.parse('2026-12-21T06:00:00Z'))).toMatch(
      /^The upstream limits how often Quader may ask it, since .+, the time the upstream named\.$/,
    );
    expect(limitSentence({ ...l, hinted: false }, Date.parse('2026-12-21T06:00:00Z'))).toContain(
      'start once the upstream allows it.',
    );
    expect(limitBulkText(l, Date.parse('2026-12-21T06:00:00Z'))).toMatch(
      /^Waits for the upstream's rate limit until /,
    );
    expect(
      limitBulkText({ ...l, upstream: 'Docker Hub' }, Date.parse('2026-12-21T06:00:00Z')),
    ).toMatch(/^Waits for Docker Hub's rate limit until /);
  });

  it('R-UI-299 R-CUR-034 what follows a failed attempt: the next one, the limit that holds the queue, or not retried and why', () => {
    const at = '2026-12-20T10:41:00Z';
    expect(followText({ retry: { decision: 'retry', reason: 'may_pass', at } })).toEqual({
      text: 'Next attempt',
      at,
    });
    expect(followText({ retry: { decision: 'held', reason: 'limit_holds', at } })?.text).toBe(
      "The upstream's limit holds the queue; next attempt",
    );
    expect(notRetriedText({ retry: { decision: 'none', reason: 'repeats', at: null } })).toBe(
      'Not retried: every attempt would end the same',
    );
    expect(followText({ retry: { decision: 'held', reason: 'turn_waits', at } })).toEqual({
      text: 'This does not count as an attempt; next attempt',
      at,
    });
    expect(
      notRetriedText({ retry: { decision: 'none', reason: 'attempts_spent', at: null } }),
    ).toBe('Not retried: the attempts are spent');
    expect(followText({ retry: { decision: 'none', reason: 'attempts_spent', at: null } })).toEqual(
      { text: 'Not retried: the attempts are spent', at: null },
    );
    expect(notRetriedText({ retry: { decision: 'retry', reason: 'progress', at } })).toBeNull();
    expect(followText({ retry: null })).toBeNull();
  });

  it('R-CUR-011 R-UI-299 a row whose run waited for its turn says why and that it was no attempt', () => {
    const at = '2026-12-20T10:41:00Z';
    const turn = downloadFailure({
      class: 'bound',
      side: 'quader',
      code: 'upstream_paced',
      status: null,
      retry: { decision: 'held', reason: 'turn_waits', at },
    });
    const row = {
      state: 'waiting',
      failure: turn,
      attempts: 0,
      maxAttempts: 5,
      nextAttemptAt: at,
      origin: 'person',
      outcome: null,
      index: false,
      progress: null,
    } as const;
    expect(rowStatus(row)).toEqual({ failure: turn, text: null });
    expect(plainText(failureSentence(turn))).toBe(
      "The repository's settings limit how many requests a minute it sends its upstream, and none was free; the next attempt waits for its turn.",
    );
    expect(rowAttemptText(row)).toBe('This does not count as an attempt');
    expect(rowAttemptText({ ...row, attempts: 2 })).toBe('This does not count as an attempt');
    // A person's Retry starts it from nothing, and its next run runs.
    expect(rowStatus({ ...row, nextAttemptAt: null }).text).toBe('Waits for its turn.');
    expect(rowAttemptText({ ...row, state: 'running', attempts: 1, nextAttemptAt: null })).toBeNull();
    expect(
      rowAttemptText({ ...row, attempts: 2, failure: { ...turn, retry: { decision: 'retry', reason: 'may_pass', at } } }),
    ).toBe('Attempt 2 of 5');
    // One that only waited through the job's time is an attempt, its last one included.
    const spent = { ...row, state: 'failed', attempts: 5, nextAttemptAt: null, failure: { ...turn, retry: { decision: 'none', reason: 'attempts_spent', at: null } } } as const;
    expect(rowAttemptText(spent)).toBe('Not retried: the attempts are spent');
  });

  it("R-UI-299 R-CUR-035 a download's stages in the tab's words: a skipped one says why, the failed one carries the sentence and its exchange", () => {
    const f = downloadFailure({
      side: 'upstream',
      stages: [
        { stage: 'plan', state: 'skipped', reason: 'client_fetch', facts: [], exchange: null },
        { stage: 'gate', state: 'passed', reason: null, facts: [], exchange: null },
        {
          stage: 'transfer',
          state: 'skipped',
          reason: 'already_stored',
          facts: [],
          exchange: null,
        },
        {
          stage: 'verify',
          state: 'failed',
          reason: 'upstream_integrity_mismatch',
          facts: [
            { name: 'received', value: '2048' },
            { name: 'expected', value: '2048' },
            { name: 'bound', value: 'bytes of a file' },
            { name: 'limit', value: '1000' },
            { name: 'value', value: '2048' },
          ],
          exchange: null,
        },
        { stage: 'store', state: 'not_reached', reason: null, facts: [], exchange: null },
      ],
      class: 'integrity',
      code: 'upstream_integrity_mismatch',
      excerpt: null,
      upstreamWithheld: true,
    });
    const rows = downloadStageRows(f, 'en-US');
    expect(rows.map((r) => r.title)).toEqual([
      'Name and manifest',
      'Admission',
      'Transfer',
      'Verification',
      'Storing',
    ]);
    expect(plainText(rows[0]!.reason!)).toBe(
      'A client asked for the file itself, so no document was read to name it.',
    );
    expect(plainText(rows[2]!.reason!)).toBe('Every file was stored already.');
    expect(plainText(rows[3]!.reason!)).toBe(
      'The file does not match the digest the upstream announced, so it was not stored.',
    );
    expect(rows[3]!.facts.map((x) => `${x.label}: ${x.text}`)).toEqual([
      'Received: 2.0\u00a0KiB of 2.0\u00a0KiB',
      "Quader's bound: bytes of a file",
      'The most Quader takes: 1,000',
      'What the upstream sent: 2,048',
    ]);
    // Without an exchange, the line that says who reads the upstream's answer still stands where the answer would.
    expect(rows[3]!.exchange).toEqual([
      {
        label: "The start of the upstream's answer",
        text: "The upstream's answer is shown to the repository's Maintainers and Owners.",
        kind: 'muted',
      },
    ]);
    expect(rows[3]!.detail).toBe(f.detail);
    expect(rows[1]!.exchange).toBeNull();
    // A client's fetches are told apart by their times, not by an attempt's number (Q-CUR-321).
    const earlier = [
      {
        attempt: 1,
        at: '2026-11-24T08:01:00Z',
        class: 'network' as const,
        step: 'connect' as const,
        code: 'upstream_unreachable',
        status: null,
        side: 'connection' as const,
        continuedFrom: null,
        restarted: null,
      },
    ];
    expect(attemptLines({ ...f, earlier }, true).map((a) => a.attempt)).toEqual([null, null]);
    expect(attemptLines({ ...f, earlier }, false).map((a) => [a.attempt, a.classText])).toEqual([
      [5, 'Integrity check failed'],
      [1, 'Network'],
    ]);
    // An attempt says from which byte it went on, or why it started the file again (storage.md R-STOR-118).
    const resumed = { ...f, continuedFrom: 13_421_772_800, earlier: earlier.map((e) => ({ ...e, restarted: 'range_ignored' as const })) };
    expect(attemptLines(resumed, false).map((a) => a.start?.replace(/\u00a0/g, ' '))).toEqual([
      'Continued at 12.5 GiB',
      'Started again from the first byte: the upstream did not answer the range',
    ]);
  });

  it("R-UI-299 a failure the API answers without stages shows its request's stages, composed from its step: none is told it does not show", () => {
    const exchange = {
      role: 'plan' as const,
      method: 'GET',
      address: 'https://ollama.com/library/gpt-oss/tags',
      status: 502,
      contentType: 'text/html',
      received: 113,
      expected: null,
      ms: 1_204,
      answeredHost: null,
    };
    const f = downloadFailure({
      step: 'status',
      side: 'upstream',
      status: 502,
      address: exchange.address,
      exchanges: [exchange],
      excerpt: '<h1>502 Bad Gateway</h1>',
    });
    const rows = requestStageRows(f, 'en-US');
    expect(rows.map((r) => [r.title, r.state])).toEqual([
      ['Connection to the upstream', 'passed'],
      ['Request and answer', 'failed'],
      ['What the upstream sent', 'not_reached'],
    ]);
    expect(rows[0]!.facts).toEqual([{ label: 'Host', text: 'ollama.com', kind: 'code' }]);
    expect(plainText(rows[1]!.reason!)).toBe(plainText(failureSentence(f)));
    expect(rows[1]!.detail).toBe(f.detail);
    expect(rows[1]!.exchange!.map((x) => x.label)).toEqual([
      'Request',
      'Status',
      'Content type',
      'Received',
      'Time',
      "The start of the upstream's answer",
    ]);
    expect(rows[2]!.reason).toBeNull();
    // A document Quader refused on its bound: the answer passed with its status, the content failed with the bound's facts.
    const bound = requestStageRows(
      downloadFailure({
        class: 'bound',
        step: 'parse',
        side: 'quader',
        status: 200,
        received: 316_007,
        bound: { key: 'model_layers', limit: 10_000, value: 10_001, raisedBy: 'nobody' },
      }),
      'en-US',
    );
    expect(bound.map((r) => r.state)).toEqual(['passed', 'passed', 'failed']);
    expect(bound[1]!.facts).toEqual([{ label: 'Status', text: '200 OK', kind: 'word' }]);
    expect(bound[2]!.facts.map((x) => x.label)).toEqual([
      'Received',
      "Quader's bound",
      'The most Quader takes',
      'What the upstream sent',
    ]);
    // A request Quader did not send (the remote's own settings) is the connection's; a TLS failure too; a failure of no request is none.
    expect(
      failedRequestStage({ step: 'request', side: 'quader', status: null, exchanges: [] }),
    ).toBe('connection');
    expect(
      failedRequestStage({ step: 'tls', side: 'connection', status: null, exchanges: [] }),
    ).toBe('connection');
    expect(
      failedRequestStage({ step: 'request', side: 'connection', status: null, exchanges: [] }),
    ).toBe('answer');
    expect(
      failedRequestStage({ step: 'body', side: 'connection', status: 200, exchanges: [] }),
    ).toBe('answer');
    expect(
      failedRequestStage({ step: 'plan', side: 'quader', status: null, exchanges: [] }),
    ).toBeNull();
    expect(failedRequestStage({ step: 'store', side: 'quader', status: 200, exchanges: [] })).toBe(
      'content',
    );
    expect(
      requestStageRows(
        downloadFailure({
          class: 'internal',
          step: 'plan',
          side: 'quader',
          status: null,
          address: null,
        }),
        'en-US',
      ),
    ).toEqual([]);
    expect(
      requestStageRows(
        downloadFailure({ class: 'network', step: 'connect', side: 'connection', status: null }),
        'en-US',
      ).map((r) => r.state),
    ).toEqual(['failed', 'not_reached', 'not_reached']);
    // Copy report writes the composed stages as it writes a row's.
    expect(stageReportLines(rows).slice(0, 3)).toEqual([
      'Stages',
      '1. Connection to the upstream: Passed',
      '   Host: ollama.com',
    ]);
  });

  it("R-UI-299 R-CUR-036 a problem carries a failure in the queue's form, which a screen reads; anything else is none", () => {
    const f = downloadFailure();
    expect(problemFailure({ code: 'upstream_error', failure: f })).toBe(f);
    expect(problemFailure({ code: 'upstream_error' })).toBeNull();
    expect(problemFailure({ failure: 'text' })).toBeNull();
    expect(problemFailure({ failure: { class: 'network' } })).toBeNull();
    expect(problemFailure(null)).toBeNull();
  });

  it("R-REPO-086 R-REPO-053 what a mirror's pass does with a failed package, in the pass's words", () => {
    const at = '2026-12-21T09:20:00Z';
    const retry = (
      decision: 'retry' | 'none' | 'held',
      reason: 'may_pass' | 'repeats' | 'attempts_spent' | 'limit_holds',
    ) => ({ decision, reason, at: decision === 'none' ? null : at });
    expect(
      mirrorFollow({
        attempts: 0,
        permanent: false,
        failure: { retry: retry('none', 'attempts_spent') },
      })?.text,
    ).toBe('Failed in an earlier pass; the pass in progress tries it again');
    expect(
      mirrorFollow({ attempts: 1, permanent: true, failure: { retry: retry('none', 'repeats') } }),
    ).toEqual({
      text: 'Not retried in this pass: every attempt would end the same. The next pass tries it again',
      at: null,
    });
    expect(
      mirrorFollow({
        attempts: 3,
        permanent: false,
        failure: { retry: retry('none', 'attempts_spent') },
      })?.text,
    ).toBe('Not retried in this pass: its attempts are spent. The next pass tries it again');
    expect(
      mirrorFollow({
        attempts: 1,
        permanent: false,
        failure: { retry: retry('retry', 'may_pass') },
      }),
    ).toEqual({ text: 'This pass tries it again', at });
    expect(mirrorFollow({ attempts: 1, permanent: false, failure: { retry: null } })).toBeNull();
  });

  it('R-CUR-034 every bound key of the API has words of its own, and a key the screen does not know has none', () => {
    // The record is typed over the API's enum, so a key without words fails the build; here, that the words say something each.
    expect(BOUND_KEYS.length).toBeGreaterThanOrEqual(30);
    const words = BOUND_KEYS.map((k) => boundWords(k));
    for (const [i, w] of words.entries()) expect(w, BOUND_KEYS[i]).toMatch(/^(?:[a-z.]|JSON )/);
    expect(new Set(words).size).toBe(BOUND_KEYS.length);
    expect(boundWords('a_bound_of_tomorrow')).toBeNull();
    expect(boundWords('toString')).toBeNull();
  });

  const refusal = (b: Partial<RemoteDownloadBound> & Pick<RemoteDownloadBound, 'key' | 'limit'>): string =>
    says({ class: 'bound', code: 'upstream_item_too_large', status: 200, bound: { value: b.limit + 1, raisedBy: 'nobody', ...b } });
  const GIB = 1024 ** 3;

  it('R-UI-299 a limit of Quader reads with its value, and the sentence says who raises it', () => {
    const none = { raisedBy: 'nobody' } as const;
    for (const key of ['archive_ratio', 'hex_contents_ratio', 'hex_docs_ratio'] as const) {
      expect(refusal({ key, limit: 100, ...none })).toBe(
        'Quader refused the archive the upstream sent: it unpacks to more than 100\u00a0times its packed size and 64\u00a0MiB, or one file in it to more than that many times its own. No setting raises this limit.',
      );
    }
    expect(refusal({ key: 'archive_entries', limit: 10_000, raisedBy: 'operator', setting: 'nuget.archive.max_entries' })).toBe(
      'Quader refused the archive the upstream sent: it holds more than 10,000\u00a0entries. An operator can raise the limit as nuget.archive.max_entries.',
    );
    expect(refusal({ key: 'archive_unpacked_bytes', limit: 2 * GIB, ...none })).toContain('it unpacks to more than 2.0\u00a0GiB. No setting');
    expect(refusal({ key: 'repository_artifact_bytes', limit: 10 * GIB, raisedBy: 'repository', setting: 'limits.maxArtifactBytes' })).toBe(
      "The file is larger than the 10.0\u00a0GiB the repository allows, so it was not stored. A Maintainer or Owner can raise the limit in the repository's settings.",
    );
    expect(refusal({ key: 'installation_artifact_bytes', limit: 10 * GIB, raisedBy: 'repository', setting: 'limits.maxArtifactBytes' })).toContain(
      "A Maintainer or Owner can set a higher limit in the repository's settings.",
    );
    // The setting stands as a value, as a host does.
    const spool = failureSentence({
      class: 'bound', code: 'upstream_item_too_large', address: null, target: null, retryAfter: null,
      bound: { key: 'spool_bytes', limit: 20 * GIB, value: 30 * GIB, raisedBy: 'operator', setting: 'storage.spool.max_bytes' },
    });
    expect(plainText(spool)).toBe(
      'The file is larger than all the space this installation has for one download in progress (20.0\u00a0GiB), so it is never stored. An operator can raise the limit as storage.spool.max_bytes.',
    );
    expect(spool.parts.filter((p) => p.value !== undefined).map((p) => p.value)).toEqual(['storage.spool.max_bytes']);
    expect(refusal({ key: 'read_seconds', limit: 30, value: 30, ...none })).toBe(
      'Quader did not finish reading the file the upstream sent within 30\u00a0seconds, so nothing was stored. No setting raises this limit; Retry reads it again.',
    );
    // A key without a sentence of its own is worded by its unit: a size as a size, a count as a count, a window as memory.
    const MIB = 1024 ** 2;
    expect(refusal({ key: 'upstream_entry_bytes', limit: 16 * MIB, value: 20 * MIB })).toBe(
      "Quader refused what the upstream sent: one entry of a document of the upstream is 20.0\u00a0MiB, more than Quader's limit of 16.0\u00a0MiB. No setting raises this limit.",
    );
    expect(refusal({ key: 'upstream_entry_bytes', limit: 16 * MIB })).toBe(
      "Quader refused what the upstream sent: one entry of a document of the upstream is larger than Quader's limit of 16.0\u00a0MiB. No setting raises this limit.",
    );
    expect(refusal({ key: 'upstream_document_depth', limit: 64 })).toBe(
      "Quader refused what the upstream sent: 65 nested levels in one document of the upstream, more than Quader's limit of 64. No setting raises this limit.",
    );
    expect(refusal({ key: 'decoder_window_bytes', limit: 8 * MIB, value: 64 * MIB })).toBe(
      'Quader refused the file the upstream sent: unpacking it needs more memory than Quader gives one file (64.0\u00a0MiB, at most 8.0\u00a0MiB). No setting raises this limit.',
    );
    expect(refusal({ key: 'decoder_window_bytes', limit: 8 * MIB })).toBe(
      'Quader refused the file the upstream sent: unpacking it needs more memory than Quader gives one file (more than 8.0\u00a0MiB). No setting raises this limit.',
    );
    for (const key of BOUND_KEYS) expect(refusal({ key, limit: 100 }), key).toMatch(/raise|higher limit/);
    // Without its bound a refusal says whose it was and names no remedy, whatever the code.
    for (const code of ['upstream_item_too_large', 'payload_too_large', 'npm_too_large']) {
      expect(says({ class: 'bound', code })).toBe(
        "A limit of Quader's own refused what the upstream sent, so it was not stored. The technical details name the limit.",
      );
    }
  });

  it("R-UI-300 a bound's figures are sizes where it counts bytes, and more than the limit where the reader stopped", () => {
    const figures = (bound: Omit<RemoteDownloadBound, 'raisedBy'>): readonly string[] =>
      requestStageRows(downloadFailure({ class: 'bound', step: 'parse', side: 'quader', status: 200, bound: { raisedBy: 'nobody', ...bound } }), 'en-US')[2]!
        .facts.slice(-2).map((x) => `${x.label}: ${x.text}`);
    expect(figures({ key: 'archive_ratio', limit: 100, value: 101 })).toEqual(['The most Quader takes: 100', 'What the upstream sent: more than 100']);
    expect(figures({ key: 'spool_bytes', limit: 20 * GIB, value: 30 * GIB })).toEqual([
      'The most Quader takes: 20.0\u00a0GiB', 'What the upstream sent: 30.0\u00a0GiB',
    ]);
    expect(figures({ key: 'repository_artifact_bytes', limit: 10 * GIB, value: 10 * GIB + 1 })[1]).toBe('What the upstream sent: more than 10.0\u00a0GiB');
    expect(figures({ key: 'read_seconds', limit: 30, value: 30 }).slice(-1)).toEqual(['The most Quader takes: 30\u00a0seconds']);
    expect(figures({ key: 'model_layers', limit: 10_000, value: 12_000 })).toEqual(['The most Quader takes: 10,000', 'What the upstream sent: 12,000']);
  });

  it('R-CUR-018 the German build says the sentence in German, with the host in its place', () => {
    const translations = germanUnits();
    expect(Object.keys(translations)).toHaveLength(116 + BOUND_KEYS.length);
    const english = BOUND_KEYS.map((k) => boundWords(k));
    loadTranslations(translations);
    try {
      expect(
        says({
          class: 'upstream_unexpected',
          code: 'foreign_host_denied',
          target: 'https://hub.docker.com/v2/namespaces/library/repositories/nginx/tags',
        }),
      ).toBe(
        'Der Upstream verweist auf hub.docker.com, der weder der Upstream noch einer der weiteren Hosts des Repositorys ist; Quader hat dorthin keine Anfrage gesendet. Wenn Sie diesem Host vertrauen, tragen Sie ihn bei den weiteren Hosts des Repositorys ein.',
      );
      expect(says({ class: 'tls', code: 'outbound_proxy_tls_failed' })).toBe(
        'Der ausgehende Proxy hat die sichere Verbindung beendet, oder seinem Zertifikat wird nicht vertraut. Ein Administrator prüft die Einstellungen des ausgehenden Proxys.',
      );
      expect(
        says({ class: 'upstream_rate_limited', code: 'upstream_rate_limited', retryAfter: 90 }),
      ).toBe(
        'Der Upstream begrenzt, wie oft Quader ihn fragen darf, und bat, 90\u00a0s zu warten; der nächste Versuch wartet so lange.',
      );
      expect(says({ class: 'bound', code: 'bulk_max_versions' })).toBe(
        'Der Sammeldownload hat so viele Versionen eingereiht, wie seine Grenze erlaubt, und reiht keine weiteren ein.',
      );
      expect(says({ class: 'content_refused', code: 'content_refused', status: 200 })).toBe(
        'Quader nimmt nicht an, was der Upstream für diese Datei gesendet hat; es wurde nichts gespeichert. Ein weiterer Versuch ändert nichts, solange der Upstream sie nicht anders veröffentlicht; die technischen Details sagen, was Quader abgelehnt hat.',
      );
      expect(says({ class: 'upstream_unexpected', code: 'upstream_moved', status: 302 })).toContain(
        'einer Weiterleitung auf einen anderen seiner Pfade',
      );
      // Q-CUR-330: the bound's key is worded in the screen's language; an unknown key reads without a name.
      expect(
        says({
          class: 'bound',
          code: 'upstream_failed',
          bound: { key: 'model_layers', limit: 10_000, value: 12_000, raisedBy: 'nobody' },
        }),
      ).toBe(
        'Quader hat abgelehnt, was der Upstream gesendet hat: 12,000 Layer im Manifest eines Modells, mehr als Quaders Grenze von 10,000. Keine Einstellung hebt diese Grenze an.',
      );
      expect(
        says({
          class: 'bound',
          code: 'upstream_failed',
          bound: { key: 'a_bound_of_tomorrow' as never, limit: 10_000, value: 12_000, raisedBy: 'nobody' },
        }),
      ).toBe('Quader hat abgelehnt, was der Upstream gesendet hat: 12,000, mehr als Quaders Grenze von 10,000. Keine Einstellung hebt diese Grenze an.');
      const MIB = 1024 ** 2;
      expect(refusal({ key: 'upstream_entry_bytes', limit: 16 * MIB, value: 20 * MIB })).toBe(
        'Quader hat abgelehnt, was der Upstream gesendet hat: ein Eintrag eines Dokuments des Upstreams ist 20.0\u00a0MiB, mehr als Quaders Grenze von 16.0\u00a0MiB. Keine Einstellung hebt diese Grenze an.',
      );
      expect(refusal({ key: 'upstream_entry_bytes', limit: 16 * MIB })).toContain(
        'ein Eintrag eines Dokuments des Upstreams ist größer als Quaders Grenze von 16.0\u00a0MiB.',
      );
      expect(refusal({ key: 'upstream_document_depth', limit: 64 })).toContain(
        '65 Schachtelungsebenen in einem Dokument des Upstreams, mehr als Quaders Grenze von 64.',
      );
      expect(refusal({ key: 'decoder_window_bytes', limit: 8 * MIB, value: 64 * MIB })).toBe(
        'Quader hat die Datei des Upstreams abgelehnt: Sie zu entpacken braucht mehr Speicher, als Quader einer Datei gibt (64.0\u00a0MiB, höchstens 8.0\u00a0MiB). Keine Einstellung hebt diese Grenze an.',
      );
      expect(refusal({ key: 'decoder_window_bytes', limit: 8 * MIB })).toContain('als Quader einer Datei gibt (mehr als 8.0\u00a0MiB).');
      // Q-CUR-27530: each key with each ending, in German.
      const operator = { raisedBy: 'operator', setting: 'storage.spool.max_bytes' } as const;
      expect(refusal({ key: 'archive_ratio', limit: 100, raisedBy: 'nobody' })).toBe(
        'Quader hat das Archiv des Upstreams abgelehnt: Es entpackt sich auf mehr als das 100-Fache seiner gepackten Größe und 64\u00a0MiB, oder eine Datei darin auf mehr als dieses Vielfache ihrer eigenen. Keine Einstellung hebt diese Grenze an.',
      );
      expect(refusal({ key: 'spool_bytes', limit: 20 * GIB, ...operator })).toBe(
        'Die Datei ist größer als der gesamte Platz, den diese Installation für einen laufenden Download hat (20.0\u00a0GiB); sie wird nie gespeichert. Ein Betreiber kann die Grenze als storage.spool.max_bytes anheben.',
      );
      expect(refusal({ key: 'read_seconds', limit: 30, raisedBy: 'nobody' })).toBe(
        'Quader hat die Datei des Upstreams nicht innerhalb von 30\u00a0Sekunden zu Ende gelesen; es wurde nichts gespeichert. Keine Einstellung hebt diese Grenze an; mit „Wiederholen“ liest Quader die Datei noch einmal.',
      );
      for (const key of BOUND_KEYS.filter((k) => !/^(repository|installation|read)_/.test(k))) {
        const nobody = ' Keine Einstellung hebt diese Grenze an.';
        expect(refusal({ key, limit: 100 }).endsWith(nobody), key).toBe(true);
        const alone = refusal({ key, limit: 100 }).slice(0, -nobody.length);
        expect(alone, key).not.toMatch(/Betreiber|Maintainer|Einstellung|Quader refused/);
        expect(refusal({ key, limit: 100, ...operator })).toBe(`${alone} Ein Betreiber kann die Grenze als storage.spool.max_bytes anheben.`);
        expect(refusal({ key, limit: 100, raisedBy: 'repository' })).toBe(
          `${alone} Ein Maintainer oder Eigentümer kann die Grenze in den Einstellungen des Repositorys anheben.`,
        );
      }
      // Every key has German words of its own, none the English ones and no two the same.
      const words = BOUND_KEYS.map((k) => boundWords(k));
      words.forEach((w, i) => expect(w, BOUND_KEYS[i]).not.toBe(english[i]));
      expect(new Set(words).size).toBe(BOUND_KEYS.length);
      expect(
        says({
          class: 'upstream_error',
          code: 'upstream_error',
          status: 503,
          address: 'https://registry.npmjs.org/x',
        }),
      ).toBe(
        'registry.npmjs.org hat mit 503 Service Unavailable geantwortet, einem eigenen Fehler. Ein späterer Versuch kann gelingen.',
      );
      // Q-CUR-325: without the address, the upstream answered.
      expect(
        says({
          class: 'upstream_error',
          code: 'upstream_error',
          status: 503,
          addressWithheld: true,
        }),
      ).toBe(
        'Der Upstream hat mit 503 Service Unavailable geantwortet, einem eigenen Fehler. Ein späterer Versuch kann gelingen.',
      );
    } finally {
      clearTranslations();
    }
    expect(says({ class: 'bound', code: 'bulk_max_versions' })).toBe(
      'The bulk download queued as many versions as its limit allows and adds no more.',
    );
  });
});

describe('The range of a bulk in words', () => {
  it('R-CUR-010 a bulk says what it was asked for by version: both bounds, each alone, included or below, none', () => {
    const r = (fromVersion: string | null, toVersion: string | null, toInclusive = true) =>
      versionRangeText({ fromVersion, toVersion, toInclusive });
    expect(r('5.0.0', '5.4.7')).toBe('From 5.0.0 up to 5.4.7');
    expect(r('5.0.0', '6.0.0', false)).toBe('From 5.0.0, below 6.0.0');
    expect(r('5.0.0', null)).toBe('From 5.0.0');
    expect(r(null, '5.4.7')).toBe('Up to 5.4.7');
    expect(r(null, '6.0.0', false)).toBe('Below 6.0.0');
    expect(r(null, null)).toBeNull();
  });
});

describe('The interval of a sync in words', () => {
  it("R-CUR-027 the repository's interval is said as a person reads it: every hour, every 6 hours, every day, in days or minutes", () => {
    expect(syncIntervalSentence(3600)).toBe(
      'Quader downloads what is new every hour, the interval of this repository.',
    );
    expect(syncIntervalSentence(21_600)).toBe(
      'Quader downloads what is new every 6\u00a0hours, the interval of this repository.',
    );
    expect(syncIntervalSentence(86_400)).toBe(
      'Quader downloads what is new every day, the interval of this repository.',
    );
    expect(syncIntervalSentence(2_592_000)).toBe(
      'Quader downloads what is new every 30\u00a0days, the interval of this repository.',
    );
    expect(syncIntervalSentence(300)).toBe(
      'Quader downloads what is new every 5\u00a0minutes, the interval of this repository.',
    );
    expect(syncIntervalSentence(5_400)).toBe(
      'Quader downloads what is new every 90\u00a0minutes, the interval of this repository.',
    );
  });
});

// Q-UI-2553: a bulk's column Status says what happens now or what went wrong, as a row's does. Unit tier, milliseconds.
describe("A bulk's status", () => {
  const status = (over: Parameters<typeof downloadBulk>[0], limit: string | null = null): string => {
    const st = bulkStatus(downloadBulk(over), limit);
    return st.failure ? plainText(failureSentence(st.failure)) : st.text!;
  };

  it('R-CUR-018 a bulk says what happens now while it reads the list and while its downloads run or wait, the limit in its place', () => {
    expect(status({ state: 'expanding', rows: {} })).toBe("Quader reads the upstream's list.");
    expect(status({ state: 'queued', rows: { running: 1, waiting: 4 } })).toBe('Its downloads are in progress.');
    expect(status({ state: 'queued', rows: { waiting: 4 } })).toBe('Its downloads wait for their turn.');
    expect(status({ state: 'queued', rows: { waiting: 4 } }, 'Waits for Docker Hub\'s rate limit until 08:12')).toBe(
      "Waits for Docker Hub's rate limit until 08:12",
    );
  });

  it('R-CUR-018 a bulk that ended says how, and one that failed or stopped at a bound says why in the failure\'s sentence', () => {
    expect(status({ state: 'done', versionsQueued: 3, rows: { done: 3 } })).toBe('Every download has ended.');
    expect(status({ state: 'done', versionsQueued: 3, rows: { done: 2, failed: 1 } })).toBe('Every download has ended, not all of them stored.');
    expect(status({ state: 'done', versionsQueued: 0, rows: {} })).toBe('No download was queued.');
    expect(status({ state: 'cancelled' })).toBe('The bulk download was cancelled.');
    const failure = downloadFailure({ class: 'upstream_error', code: 'upstream_failed', status: 503, attempt: 1 });
    expect(bulkStatus(downloadBulk({ state: 'failed', failure })).failure).toBe(failure);
    expect(status({ state: 'failed', failure: null })).toBe('The bulk download failed.');
    const bound = downloadFailure({ class: 'bound', code: 'bulk_max_versions' });
    expect(bulkStatus(downloadBulk({ state: 'bounded', failure: bound })).failure).toBe(bound);
  });

  it('R-CUR-011 a bulk of a package the upstream has under another name says so once, while its last downloads run and after', () => {
    const failure = downloadFailure({ class: 'upstream_unexpected', code: 'upstream_package_renamed', status: 200, attempt: 1 });
    expect(bulkStatus(downloadBulk({ state: 'queued', failure, rows: { failed: 1, done: 2, running: 1 } })).failure).toBe(failure);
    expect(bulkStatus(downloadBulk({ state: 'done', failure, versionsQueued: 4, rows: { failed: 1, done: 3 } })).failure).toBe(failure);
  });
});

// Q-UI-2521: the column Status says each row's present in one sentence under its badge, and the attempt where it is news. Unit tier,
// milliseconds.
describe("A row's status", () => {
  const failure = downloadFailure({ class: 'upstream_error', code: 'upstream_failed', status: 503, attempt: 1 });
  const status = (over: Parameters<typeof downloadRow>[0], limit: string | null = null): string => {
    const st = rowStatus(downloadRow(over), limit);
    return st.failure ? plainText(failureSentence(st.failure)) : st.text!;
  };

  it('R-UI-299 R-CUR-018 a running row says that it runs, never the failure an earlier attempt left, and its attempt only as a retry', () => {
    expect(status({ state: 'running', attempts: 1 })).toBe('Download in progress…');
    // The owner's row of 2026-12-21: a run after a Retry still carries the failure of the attempt before.
    expect(status({ state: 'running', attempts: 1, failure })).toBe('Download in progress…');
    expect(rowStatus(downloadRow({ state: 'running', attempts: 1, failure })).failure).toBeNull();
    expect(rowAttemptText(downloadRow({ state: 'running', attempts: 1, failure }))).toBeNull();
    expect(status({ state: 'running', attempts: 2, failure })).toBe('Download in progress…');
    expect(rowAttemptText(downloadRow({ state: 'running', attempts: 2, failure }))).toBe('Attempt 2 of 5');
  });

  it('R-CUR-011 a row that was not tried because the package has another name says that, any other skipped row its own reason', () => {
    const renamed = downloadFailure({ class: 'upstream_unexpected', code: 'upstream_package_renamed', status: 200, attempt: 0 });
    expect(status({ state: 'done', outcome: 'skipped', failure: renamed })).toBe('Not tried: the upstream has the package under another name now.');
    expect(status({ state: 'done', outcome: 'skipped' })).toBe('Skipped: the repository is gone, disabled, offline or no longer remote');
  });

  it('R-UI-299 R-CUR-011 a waiting row says why it waits: its turn, the limit that holds the queue, or the last failure before its next attempt', () => {
    expect(status({ state: 'waiting' })).toBe('Waits for its turn.');
    expect(rowAttemptText(downloadRow({ state: 'waiting' }))).toBeNull();
    expect(status({ state: 'waiting' }, 'Rate limit until 08:12')).toBe('Rate limit until 08:12');
    expect(status({ state: 'waiting', attempts: 1, failure, nextAttemptAt: '2099-01-01T00:00:00Z' })).toBe(
      plainText(failureSentence(failure)),
    );
    expect(rowAttemptText(downloadRow({ state: 'waiting', attempts: 1, failure }))).toBe('Attempt 1 of 5');
    // A Retry resets the attempts: the row waits for its turn, and its failure stays in its details.
    expect(status({ state: 'waiting', attempts: 0, failure })).toBe('Waits for its turn.');
  });

  it('R-UI-299 a failed row says its failure, and what follows; a done and a cancelled row say what they are', () => {
    expect(status({ state: 'failed', attempts: 5, failure })).toBe(plainText(failureSentence(failure)));
    expect(rowAttemptText(downloadRow({ state: 'failed', attempts: 5, failure }))).toBe('Attempt 5 of 5');
    expect(
      rowAttemptText(downloadRow({ state: 'failed', attempts: 1, failure: { ...failure, retry: { decision: 'none', reason: 'repeats', at: null } } })),
    ).toBe('Not retried: every attempt would end the same');
    expect(rowAttemptText(downloadRow({ state: 'failed', origin: 'client', attempts: 1, failure }))).toBeNull();
    expect(status({ state: 'failed' })).toBe('The download failed.');
    expect(status({ state: 'done', outcome: 'completed' })).toBe('Downloaded and stored.');
    expect(status({ state: 'done', outcome: 'completed', index: true })).toBe('The index is read.');
    expect(status({ state: 'done', outcome: 'bounded' })).toBe('Stopped at a bound');
    expect(status({ state: 'cancelled', failure })).toBe('The download was cancelled.');
    expect(rowAttemptText(downloadRow({ state: 'done', attempts: 1 }))).toBeNull();
  });
});
