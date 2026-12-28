import { Page, Route, expect } from '@playwright/test';
import { TURNS, afterFill, ask, formFillTurn, textTurn } from './assistant-panel';
import { locale } from './paths';
import { settleAct } from './settle';

/*
 * The assistant's fill of the forms beyond a new repository (agent.md R-AGENT-011, R-AGENT-014): a dialog whose fill is a map of its
 * fields, the deprecation of a NuGet version, which the fill opens from the version's page; and a settings page whose fill is written by
 * hand, the settings of a generic repository, whose sections open for the fields set; on a narrow window the panel closes after the
 * answer (agent.md Q-AGENT-65), so each state there shows the filled form or dialog;
 * and AG-9's dialog of a new project, whose marks take the same bar; and the authentication settings, a page that saves a merge patch,
 * whose lifetimes of the tokens the API counts in seconds and the fields in days. No model runs: the walk answers each turn in the
 * browser as assistant-panel.ts does, and the fill is the browser's own.
 */

const words = {
  en: {
    deprecateQuestion: 'Deprecate this version: it is legacy, use Acme.Logging from 3.0.0 on.',
    deprecating: 'I fill in the deprecation of this version for you.',
    deprecated: 'The deprecation is filled in. Check the fields with the mark, then click **Save the deprecation**.',
    message: 'The abstractions moved into Acme.Logging 3.0; this package gets no further fixes.',
    settingsQuestion: 'Describe this repository and let it take only releases and tools.',
    setting: 'I fill in the settings of this repository for you.',
    set: 'The settings are filled in. Check the fields with the mark, then save each section.',
    description: 'Installers and build outputs of the customer portal, released by the release pipeline.',
    notes: 'Asked for by the web team in the review of 2026-12-16.',
    projectQuestion: 'Prepare a project for the billing team, visible to everyone signed in.',
    projecting: 'I fill in the dialog of a new project for you.',
    projected: 'The dialog is filled in. Check the fields with the mark, then click **Create project**.',
    projectName: 'Billing',
    projectDescription: 'The invoices service and its client libraries.',
    check: 'The fields are filled in. Check the fields with the mark, then save.',
    userQuestion: 'Sam is now Sam Rivera, with the address sam.rivera@example.com.',
    userFilling: 'I fill in the name and the address of this user for you.',
    groupQuestion: 'Rename this group to web-platform and describe it as the team of the web platform.',
    groupFilling: 'I fill in the name and the description of this group for you.',
    groupDescription: 'The team of the web platform: the portal, its build and its releases.',
    keyQuestion: 'Prepare a signing key for Example Corp in Germany, for releases from https://quader.example.com.',
    keyFilling: 'I open the dialog of a new signing key and fill in its subject for you.',
    keyName: 'Example Corp release signing',
    bastionQuestion: 'Let the web interface of this Bastion take 40 requests a second, with bursts of 80.',
    bastionFilling: 'I fill in the flood protection of the web interface for you.',
    storageQuestion: 'Warn at 75 percent of the storage and refuse uploads at 90 percent.',
    storageFilling: 'I fill in the two levels of the storage for you.',
    authQuestion: 'Let personal tokens last at most 90 days and service account tokens 30 days by default.',
    authFilling: 'I set the lifetimes of the tokens for you.',
    authFilled:
      'Personal tokens now last at most 90 days, and a service account token 30 days unless its issuer says otherwise. Check the marked fields, then click **Save changes**.',
  },
  de: {
    deprecateQuestion: 'Markieren Sie diese Version als veraltet: sie ist überholt, ab 3.0.0 gilt Acme.Logging.',
    deprecating: 'Ich fülle die Abkündigung dieser Version für Sie aus.',
    deprecated: 'Die Abkündigung ist ausgefüllt. Prüfen Sie die markierten Felder und klicken Sie dann auf **Markierung speichern**.',
    message: 'Die Abstraktionen sind in Acme.Logging 3.0 aufgegangen; dieses Paket erhält keine Korrekturen mehr.',
    settingsQuestion: 'Beschreiben Sie dieses Repository und lassen Sie nur Releases und Werkzeuge zu.',
    setting: 'Ich fülle die Einstellungen dieses Repositorys für Sie aus.',
    set: 'Die Einstellungen sind ausgefüllt. Prüfen Sie die markierten Felder und speichern Sie dann jeden Abschnitt.',
    description: 'Installer und Build-Ergebnisse des Kundenportals, veröffentlicht von der Release-Pipeline.',
    notes: 'Vom Web-Team in der Durchsicht vom 16.12.2026 erbeten.',
    projectQuestion: 'Legen Sie ein Projekt für das Abrechnungsteam an, sichtbar für alle Angemeldeten.',
    projecting: 'Ich fülle den Dialog eines neuen Projekts für Sie aus.',
    projected: 'Der Dialog ist ausgefüllt. Prüfen Sie die markierten Felder und klicken Sie dann auf **Projekt anlegen**.',
    projectName: 'Abrechnung',
    projectDescription: 'Der Rechnungsdienst und seine Client-Bibliotheken.',
    check: 'Die Felder sind ausgefüllt. Prüfen Sie die markierten Felder und speichern Sie dann.',
    userQuestion: 'Sam heißt jetzt Sam Rivera, mit der Adresse sam.rivera@example.com.',
    userFilling: 'Ich fülle den Namen und die Adresse dieses Benutzers für Sie aus.',
    groupQuestion: 'Benennen Sie diese Gruppe in web-platform um und beschreiben Sie sie als das Team der Web-Plattform.',
    groupFilling: 'Ich fülle den Namen und die Beschreibung dieser Gruppe für Sie aus.',
    groupDescription: 'Das Team der Web-Plattform: das Portal, sein Build und seine Releases.',
    keyQuestion: 'Bereiten Sie einen Signaturschlüssel für Example Corp in Deutschland vor, für Releases von https://quader.example.com.',
    keyFilling: 'Ich öffne den Dialog eines neuen Signaturschlüssels und fülle seinen Inhaber für Sie aus.',
    keyName: 'Example Corp Release-Signatur',
    bastionQuestion: 'Die Weboberfläche dieser Bastion soll 40 Anfragen in der Sekunde annehmen, in Spitzen 80.',
    bastionFilling: 'Ich fülle den Flutschutz der Weboberfläche für Sie aus.',
    storageQuestion: 'Warnen Sie bei 75 Prozent des Speichers und weisen Sie Uploads ab 90 Prozent ab.',
    storageFilling: 'Ich fülle die beiden Schwellen des Speichers für Sie aus.',
    authQuestion: 'Persönliche Tokens sollen höchstens 90 Tage gelten und Tokens von Dienstkonten standardmäßig 30 Tage.',
    authFilling: 'Ich trage die Laufzeiten der Tokens für Sie ein.',
    authFilled:
      'Persönliche Tokens gelten jetzt höchstens 90 Tage, ein Token eines Dienstkontos 30 Tage, wenn sein Aussteller nichts anderes angibt. Prüfen Sie die markierten Felder und klicken Sie dann auf **Änderungen speichern**.',
  },
}[locale];

/** Opens the panel on a fresh conversation, asks for the fill and waits until the form shows `marks` marks. */
async function fillAndWait(page: Page, question: string, turn: (route: Route) => Promise<void>, answer: string, marks: number): Promise<void> {
  // Each width loads the screen again in the same browser, whose storage keeps the conversation of the width before (R-AGENT-008).
  await page.evaluate(() => {
    for (const key of Object.keys(localStorage)) if (key.startsWith('quader.agent.')) localStorage.removeItem(key);
  });
  await page.locator('.assistant-toggle').click();
  await expect(page.locator('quader-agent-panel #agent-field')).toBeFocused();
  let n = 0;
  const turns = (route: Route): Promise<void> => (n++ === 0 ? turn(route) : textTurn(route, answer));
  await page.route(TURNS, turns);
  await ask(page, question);
  await expect(page.locator('quader-agent-mark.on')).toHaveCount(marks);
  await afterFill(page);
  await page.unroute(TURNS, turns);
}

/** The deprecation dialog of a NuGet version, opened and filled by the assistant: its reasons, message and the package to use instead. */
export async function* assistantFillsDialog(page: Page): AsyncGenerator<string> {
  const call = {
    form: 'setPackageDeprecation',
    values: { reasons: ['Legacy'], message: words.message, alternatePackage: { name: 'Acme.Logging', range: '[3.0.0, )' } },
  };
  await fillAndWait(page, words.deprecateQuestion, (route) => formFillTurn(route, words.deprecating, call), words.deprecated, 4);
  await expect(page.locator('.quader-dialog')).toBeVisible();
  yield 'filled';
  await page.keyboard.press('Escape');
}

/** The settings of a generic repository, filled by the assistant: the description, the include patterns and the notes, their sections open. */
export async function* assistantFillsSettings(page: Page): AsyncGenerator<string> {
  const call = {
    form: 'updateRepository',
    values: { description: words.description, includePatterns: ['releases/**', 'tools/**'], adminNotes: words.notes },
  };
  await fillAndWait(page, words.settingsQuestion, (route) => formFillTurn(route, words.setting, call), words.set, 3);
  yield 'filled';
}

/** The dialog of a new project, opened from the list of projects and filled by the assistant: AG-9's form, with the bar at each field. */
export async function* assistantFillsProject(page: Page): AsyncGenerator<string> {
  const call = {
    form: 'createProject',
    values: { key: 'billing', displayName: words.projectName, description: words.projectDescription, visibility: 'internal' },
  };
  await fillAndWait(page, words.projectQuestion, (route) => formFillTurn(route, words.projecting, call), words.projected, 4);
  await expect(page.locator('.quader-dialog')).toBeVisible();
  yield 'filled';
  await page.keyboard.press('Escape');
}

/** The authentication settings, filled by the assistant: the longest lifetime of a personal token and a service account token's default, in days. */
export async function* assistantFillsAuthSettings(page: Page): AsyncGenerator<string> {
  const call = { form: 'updateAuthSettings', values: { tokens: { pat: { maxTTLSeconds: 7_776_000 }, sat: { defaultTTLSeconds: 2_592_000 } } } };
  await fillAndWait(page, words.authQuestion, (route) => formFillTurn(route, words.authFilling, call), words.authFilled, 2);
  await page.locator('main quader-agent-mark.on').first().scrollIntoViewIfNeeded();
  yield 'filled';
}

/**
 * A form whose marks stand in a grid or a flex row of fields (R-AGENT-014), filled by the assistant: each mark under its own field,
 * with its bar. `before` opens what holds the fields (a card and its disclosure) before the question is asked.
 */
function marksWalk(
  question: string,
  filling: string,
  call: { readonly form: string; readonly values: Record<string, unknown> },
  marks: number,
  options: { readonly before?: (page: Page) => Promise<void> } = {},
): (page: Page) => AsyncGenerator<string> {
  return async function* (page: Page): AsyncGenerator<string> {
    // What the page opens first, before the panel stands over it on a narrow window.
    await options.before?.(page);
    // On a narrow window the panel closes after the answer (fillAndWait's afterFill): the state there shows the page with its marks.
    await fillAndWait(page, question, (route) => formFillTurn(route, filling, call), words.check, marks);
    await page.locator('quader-agent-mark.on').first().scrollIntoViewIfNeeded();
    yield 'filled';
  };
}

/** A user's display name, in the grid beside the address, and the address. */
export const assistantFillsUser = marksWalk(
  words.userQuestion,
  words.userFilling,
  { form: 'updateUser', values: { displayName: 'Sam Rivera', email: 'sam.rivera@example.com' } },
  2,
);

/** A group's name, in the grid beside its origin, and its description. */
export const assistantFillsGroup = marksWalk(
  words.groupQuestion,
  words.groupFilling,
  { form: 'updateGroup', values: { name: 'web-platform', description: words.groupDescription } },
  2,
);

/** The dialog of a new signing key, opened by the fill: the common name, the organization and the country side by side, the URI. */
export const assistantFillsSigningKey = marksWalk(
  words.keyQuestion,
  words.keyFilling,
  { form: 'createSigningKey', values: { subject: { CN: words.keyName, O: 'Example Corp', C: 'DE' }, uris: ['https://quader.example.com'] } },
  4,
);

/** A Bastion's flood protection of its web interface, two fields of a grid in the card's Details. */
export const assistantFillsBastion = marksWalk(
  words.bastionQuestion,
  words.bastionFilling,
  { form: 'updateBastion', values: { limits: { flood: { gui: { requestsPerSecond: 40, burst: 80 } } } } },
  2,
  {
    before: async (page) => {
      // The profile's card, opened, then its Details: a closed card's Details are not seen.
      const card = page.locator('main').getByRole('button', { name: 'ui-dev', exact: true });
      if ((await card.getAttribute('aria-expanded')) !== 'true') await card.click();
      await expect(card).toHaveAttribute('aria-expanded', 'true');
      // The opening card moves its Details: the press waits for it (Q-UI-2584).
      await settleAct(page);
      const details = page.locator('main .collapse-region.open quader-bastion-limits quader-disclosure.details button[aria-expanded]').first();
      if ((await details.getAttribute('aria-expanded')) !== 'true') await details.click();
      await expect(details).toHaveAttribute('aria-expanded', 'true');
      await page.evaluate(() => Promise.all(document.getAnimations().map((a) => a.finished.catch(() => undefined))));
    },
  },
);

/** The storage's two levels, side by side in a flex row. */
export const assistantFillsStorage = marksWalk(
  words.storageQuestion,
  words.storageFilling,
  { form: 'putStorageSettings', values: { capacity: { warnPercent: 75, limitPercent: 90 } } },
  2,
);
