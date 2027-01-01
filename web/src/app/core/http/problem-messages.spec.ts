import { ApiError } from '../../api/problem';
import { clearTranslations, loadTranslations } from '@angular/localize';
import errorCodes from '../../../../../docs/manual/reference/error-codes.md' with { loader: 'text' };
import { germanTranslations } from '../../testing/german';
import { describeProblem } from './problem-messages';

/** What `read` answers with the German texts of the build. */
function inGerman<T>(read: () => T): T {
  loadTranslations(germanTranslations());
  try {
    return read();
  } finally {
    clearTranslations();
  }
}

describe('describeProblem', () => {
  it('R-UI-042 translates a known code and ignores the English detail', () => {
    const e = new ApiError(403, { code: 'forbidden', detail: 'missing repositories:write-config' }, 'r1');
    expect(describeProblem(e)).toEqual({ text: 'You do not have the permission for this.', known: true });
  });

  it('R-UI-216 an unknown code is said by its status in the reader\'s words and marked unknown; the English detail is no sentence', () => {
    const e = new ApiError(409, { code: 'a_code_from_the_future', detail: 'The server explains it in English.' }, 'rid-1');
    expect(describeProblem(e)).toEqual({ text: 'The server refused this request.', known: false });
    const missing = new ApiError(404, { code: 'widget_not_found', detail: 'No widget x.' }, 'rid-2');
    expect(describeProblem(missing).text).toBe('This does not exist, or you may not see it.');
  });

  it('R-UI-216 every failure without a problem document has a sentence, never the bare status', () => {
    const said = (e: ApiError): string => describeProblem(e).text;
    expect(said(new ApiError(502, null, null))).toBe('The server did not answer through the gateway in front of it. It may be restarting or overloaded.');
    expect(said(new ApiError(504, null, null))).toBe(said(new ApiError(502, null, null)));
    expect(said(new ApiError(503, null, null))).toBe('The server is not ready to answer. It may be starting or in maintenance.');
    expect(said(new ApiError(500, null, null))).toBe('The server failed to answer this request.');
    expect(said(new ApiError(418, null, null))).toBe('The server refused this request.');
    expect(said(new ApiError(403, null, null))).toBe('You do not have the permission for this.');
    expect(said(new ApiError(429, null, null, 30))).toBe('Too many requests. Try again in 30\u00a0seconds.');
    expect(said(new ApiError(429, null, null, 1))).toBe('Too many requests. Try again in 1\u00a0second.');
    expect(said(new ApiError(200, null, null, null, { unreadable: true, fault: 'SyntaxError: Unexpected token <' }))).toBe(
      'The server answered, but its answer could not be read.',
    );
    expect(said(new ApiError(0, null, null, null, { fault: 'TypeError: x is undefined' }))).toContain('in this page');
    for (const s of [0, 400, 401, 404, 408, 409, 413, 418, 422, 500, 501, 502, 503, 504, 599, 302]) {
      expect(said(new ApiError(s, null, null)), String(s)).not.toMatch(/^HTTP \d+/);
    }
  });

  it('R-UI-299 a file whose every stored copy is damaged says what went wrong, that it is Quader\'s storage and what helps, not the bare 500', () => {
    const e = new ApiError(500, { code: 'blob_unreadable', detail: 'Every stored copy of this file is damaged in Quader\'s storage (request ID 4bf9).' }, '4bf9');
    const p = describeProblem(e);
    expect(p.known).toBe(true);
    expect(p.text).toContain("damaged in Quader's storage");
    expect(p.text).toContain('request ID');
    expect(p.text).not.toBe(describeProblem(new ApiError(500, null, null)).text);
  });

  // >>> M1 ui-b
  it('R-UI-042 the codes of the identity and permission screens are translated and known', () => {
    const e = new ApiError(409, { code: 'auto_join_admin_conflict', detail: 'English detail' }, 'rid-1');
    expect(describeProblem(e)).toEqual({ text: 'An auto-join group cannot hold the administrator role.', known: true });
    expect(describeProblem(new ApiError(422, { code: 'action_not_allowed' }, null)).known).toBe(true);
  });
  // <<< M1 ui-b

  // >>> M2 ownership
  it('R-UI-042 R-AUTHZ-019 R-AUTHZ-018 the codes of package ownership and of the populate check are translated and known', () => {
    for (const code of ['package_owned_by_other_owner', 'name_reserved', 'last_owner', 'populate_not_permitted']) {
      const p = describeProblem(new ApiError(403, { code, detail: 'English detail' }, 'rid-1'));
      expect(p.known, code).toBe(true);
      expect(p.text, code).not.toBe('English detail');
    }
  });
  // <<< M2 ownership

  it('R-UI-216 a read refused as malformed or for a value names the page\'s values, which the server\'s message names; a write keeps the code\'s sentence', () => {
    const read = new ApiError(400, { code: 'malformed_request', detail: 'The query parameter "outcome" must be success, failure, denied or warning.' }, 'rid-1', null, {
      call: { method: 'GET', path: '/api/v1/audit/rows?outcome=maybe' },
    });
    expect(describeProblem(read)).toEqual({
      text: "The server does not take a value this page asked with, from its address or a filter; the server's message names it.",
      known: true,
    });
    const value = new ApiError(422, { code: 'validation_failed' }, 'rid-1', null, { call: { method: 'GET', path: '/api/v1/audit/rows?outcome=maybe' } });
    expect(describeProblem(value).text).toBe(describeProblem(read).text);
    const write = new ApiError(400, { code: 'malformed_request' }, 'rid-2', null, { call: { method: 'POST', path: '/api/v1/projects' } });
    expect(describeProblem(write).text).toBe('The request could not be understood.');
  });

  it('R-HEX-016 a Hex remote refused without a key of its upstream says what to paste, in the page\'s language', () => {
    expect(describeProblem(new ApiError(422, { code: 'hex_upstream_key_required', detail: 'is required' }, null))).toEqual({
      text: "A Hex remote reads only what its upstream signed. Paste the upstream's public key, the file it serves at public_key.",
      known: true,
    });
  });

  it('R-APK-009 R-CONDA-008 a full Alpine directory and a full Conda list say what is full, whose the limit is and what helps', () => {
    const apk = { code: 'apk_directory_full', status: 409, detail: 'The server explains it in English.' };
    expect(describeProblem(new ApiError(409, { ...apk, directory: 'v3.22/main/x86_64', list: 'v2', limit: 64 * 2 ** 20 - 2 ** 16 }, 'rid-1'))).toEqual({
      text: "The directory v3.22/main/x86_64 is full: its index holds at most 63.9\u00a0MiB of package data. The limit is Quader's own; no setting raises it. Nothing was changed. Delete packages the directory no longer needs, or publish into another directory.",
      known: true,
    });
    const conda = { code: 'conda_name_full', status: 409, detail: 'The server explains it in English.' };
    expect(describeProblem(new ApiError(409, { ...conda, name: 'acme-proj', subdir: 'linux-64', limit: 2_000_000 }, 'rid-2'))).toEqual({
      text: "The list of acme-proj in linux-64 is full: Quader reads at most 64\u00a0MiB or 2,000,000\u00a0values of one. The limit is Quader's own; no setting raises it. Nothing was stored. Delete builds of the package that nobody needs, by hand or with a cleanup rule.",
      known: true,
    });
    for (const without of [apk, conda]) expect(describeProblem(new ApiError(409, without, 'rid-3')).known, without.code).toBe(false);
  });

  it('R-REPO-011 a save, a delete or an upload that could not take its repository in time says what it waited for, that nothing was stored and what helps', () => {
    expect(describeProblem(new ApiError(503, { code: 'repository_busy', detail: 'The repository web/npm-local is being written to' }, 'rid-1', 1))).toEqual({
      text: 'The repository is busy with another change or upload, which did not end in time. Nothing was stored. Try again in a moment.',
      known: true,
    });
  });

  it('R-ARCH-005 R-UI-042 a refused path says which rule it breaks, and the general sentence stands for an answer that names none', () => {
    const sentence = (rule?: string) => describeProblem(new ApiError(400, { code: 'invalid_path', detail: 'In English.', ...(rule && { rule }) }, 'rid-1'));
    const sentences: Record<string, string> = {
      too_long: 'The path is too long: at most 2,048\u00a0bytes.',
      segment_too_long: 'One folder or file name of the path is longer than 255\u00a0bytes.',
      empty_segment: 'The path has two slashes in a row, or one at its start or end.',
      dot_segment: 'The path has a folder named . or ..',
      forbidden_character: 'The path has a backslash or a control character.',
      bidirectional_control: 'The path has an invisible character that changes the direction of the text.',
      encoding: 'The path is not valid UTF-8.',
    };
    for (const [rule, text] of Object.entries(sentences)) expect(sentence(rule), rule).toEqual({ text, known: true });
    const general = sentence();
    expect(general.known).toBe(true);
    expect(general.text).toContain('changes the direction of the text');
    expect(general.text).toContain('not valid UTF-8');
    expect(sentence('a_rule_of_a_later_server')).toEqual(general);
    expect(sentence('constructor')).toEqual(general);
  });

  it('R-UI-042 a wait for another change and each state of the installation say what happened and what helps, never that the server may be starting', () => {
    const sentences: Record<string, string> = {
      change_in_progress: 'Another change was still being saved and did not end in time. Nothing was stored. Try again in a moment.',
      database_timeout:
        "This request did not finish in time: the database was slow, or another change was in its way. Try again in a moment. If it keeps happening, an administrator should look at the database's load.",
      handler_timeout:
        'The server took too long over this request and stopped it. A change it had begun may have been kept or not: look at the current state before you try again.',
      database_unavailable: 'Quader cannot reach its database right now. Try again in a moment. If it stays, an administrator should check the database.',
      object_store_unavailable: 'Quader cannot reach its file storage right now. Try again in a moment. If it stays, an administrator should check the object store.',
      server_busy: 'The server is handling as many requests as it can right now. Try again in a moment.',
      shutting_down: 'This server is being restarted. Try again in a moment.',
      not_ready: 'This Bastion has just started and has nothing to show yet. It reads its state from the main installation. Try again in a moment.',
      upstream_rate_limited: 'The upstream asked Quader to wait before it sends more requests. Try again later.',
      fetch_queue_timeout: 'Quader is fetching as much from upstreams as it may at the same time, so this request got no turn. Try again in a moment.',
      shadow_check_unavailable:
        'Whether a remote repository serves this package name could not be checked, so nothing was stored. Try again later. If it stays so, someone who may manage the repository uploads it or claims the name.',
    };
    for (const [code, text] of Object.entries(sentences)) {
      expect(describeProblem(new ApiError(503, { code, detail: 'The server says more.' }, 'rid-1', 1))).toEqual({ text, known: true });
    }
  });

  it('R-UI-042 every code the registry answers with 503 has a sentence of its own, or a reason why no screen reads it as an answer', () => {
    const run = 'the failure of a stored sync run, which no request answers';
    const without: Record<string, string> = {
      bastion_disabled: 'answered to a Bastion, which passes it to nobody',
      busy: "a Bastion's answer to a package client",
      sync_interrupted: run,
      sync_lease_lost: run,
      worker_lost: run,
    };
    const section = /^## 503 [^\n]*\n(.*?)(?=^## |$(?![^]))/ms.exec(errorCodes)?.[1] ?? '';
    const codes = Array.from(section.matchAll(/^\| `([a-z0-9_]+)` \|/gm), (m) => m[1] ?? '');
    expect(codes.length).toBeGreaterThan(20);
    const unsaid = codes.filter((code) => !describeProblem(new ApiError(503, { code, detail: 'The server says more.' }, 'rid-1')).known);
    expect(unsaid.sort()).toEqual(Object.keys(without));
  });

  it('R-UI-042 R-ANS-036 a search text the documentation does not take is said with its bounds, in both languages', () => {
    const refused = new ApiError(422, { code: 'invalid_query', detail: 'The search text has at least 2 and at most 512 characters.' }, 'rid-1');
    const plain = (): string => describeProblem(refused).text.replaceAll('\u00a0', ' ');
    expect(describeProblem(refused).known).toBe(true);
    expect(plain()).toBe('The search text must have 2 to 512 characters.');
    expect(inGerman(plain)).toBe('Der Suchtext muss 2 bis 512 Zeichen lang sein.');
  });

  it('R-UI-042 R-STOR-040 a cleanup run without a waiting place says that runs wait, and nothing of requests or seconds', () => {
    const refused = new ApiError(429, { code: 'cleanup_queue_full', detail: 'As many cleanup runs of the project web wait as cleanup.queue_size allows (2).' }, 'rid-1', 60);
    expect(describeProblem(refused)).toEqual({ text: 'As many cleanup runs are waiting as may wait. Try again once one has ended.', known: true });
    expect(inGerman(() => describeProblem(refused).text)).toBe('Es warten so viele Aufräumläufe, wie warten dürfen. Versuchen Sie es erneut, sobald einer beendet ist.');
  });

  it('R-UI-042 R-CI-014 an unanchored template is told that its fixed text stands in the same part as the claim, in both languages', () => {
    const refused = new ApiError(422, { code: 'template_unanchored' }, 'rid-1');
    expect(describeProblem(refused).text).toBe(
      'A template in a repository pattern needs fixed text beside the claim, in the same part of project/key: web/{{ … }}-releases, not web/{{ … }}.',
    );
    expect(inGerman(() => describeProblem(refused).text)).toBe(
      'Eine Vorlage in einem Repository-Muster braucht festen Text neben dem Claim, im selben Teil von Projekt/Schlüssel: web/{{ … }}-releases, nicht web/{{ … }}.',
    );
  });

  it('R-AGENT-013 a failure of the model endpoint says that the language model failed and who helps, not that a gateway did not answer', () => {
    const p = describeProblem(new ApiError(502, { code: 'agent_model_failed', status: 502, detail: 'The model endpoint answered 503.' }, null));
    expect(p.known).toBe(true);
    expect(p.text).toBe('The language model the assistant uses did not answer as it should. Ask again; if it fails again, tell an instance administrator.');
  });

  it('R-UI-042 a lost connection and a rate limit with a wait time are described', () => {
    expect(describeProblem(new ApiError(0, null, null)).text).toContain('could not be reached');
    expect(describeProblem(new ApiError(429, { code: 'rate_limited' }, null, 7)).text).toContain('7');
  });

  it('R-UI-042 every generic code of R-API-009 that the UI handles has a translated text', () => {
    for (const code of [
      'unauthenticated', 'reauthentication_required', 'forbidden', 'csrf_failed', 'not_found',
      'already_exists', 'conflict', 'idempotency_in_progress', 'idempotency_key_reused',
      'token_already_issued', 'precondition_failed', 'precondition_required',
      'authz_epoch_unknown', 'payload_too_large', 'validation_failed', 'malformed_request',
      'invalid_cursor', 'rate_limited', 'upstream_error', 'unavailable', 'authz_stale', 'internal',
    ]) {
      expect(describeProblem(new ApiError(400, { code }, null)).known, code).toBe(true);
    }
  });
});
