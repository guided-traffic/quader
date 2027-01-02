import { Locator, Page, Route, expect } from '@playwright/test';
import { Problem, Schema, amend, answer, problem, read } from './answer';
import { holdCalls } from './routes';
import { TestResult, exchange, failedTest, passedTest, stage, testStream } from './upstream-test';
import { changeAnswer, reloadWith } from './reload';
import { settle, settleAct } from './settle';
import { expandHoldsColumns } from './expand-holds';
import { backupSignatures, backupVerifications, dashboardVerification } from './backups';
import { engine, locale } from './paths';
import { ui } from '../texts';
import { earlierImages, earlierImagesAll, earlierImagesBlock, earlierImagesNone } from './earlier-images';
import { ociKinds, wasmFacts } from './oci-kinds';
import { chartProvenance } from './oci-kinds';
import {
  cachedSources,
  Kind,
  kinds,
  ansibleNotesPackage,
  ansiblePackage,
  debPackage,
  deepFolder,
  emptyProject,
  exposureRule,
  externalGroup,
  externalUser,
  factsImages,
  factsModels,
  group,
  longDebKey,
  longNamePackage,
  longNpmKey,
  longProject,
  mainProject,
  npmPackage,
  npmPackages,
  npmTarball,
  nugetPackage,
  ociPackage,
  commitTagImages,
  otherProject,
  projectServiceAccount,
  probedCache,
  remoteCache,
  remoteImage,
  remoteSource,
  repositoryServiceAccount,
  serviceAccount,
  blockedAddress,
  certificateSubject,
  bitbucketIssuer,
  githubIssuer,
  ciIssuer,
  ciProject,
  privateIssuer,
  genericNotes,
  genericClasses,
  unlistedFiles,
  terraformModule,
  terraformProvider,
  tarGz,
} from './seed';
import { fileCommands, folderUpload, rowFileCommands } from './file-commands';
import { answerConsumerLinks, consumerLinks, linkedFile, linkedFilePage, manyLinks, manyLinksPage, repositoryLinks, shareByLink, shareFromRow } from './file-links';
import { descriptionOpened, repositoryItems } from './descriptions';
import { gradedPackage, manyVersionsPackage, publicGradedPackage, runtimeEndedPackage } from './advisories';
import { screenUpload, screenUploadPackage, screenUploadSymbols } from './screen-upload';
import { answerUploadToken } from './upload-token';
import { anonymousCard, anonymousEndOfLife, anonymousFindings } from './anonymous-vulnerabilities';
import { bastionScreens } from './bastion-gui';
import { malwarePackage, modelFiles, quarantine, sharedBytes } from './malware';
import { fileHits, fileSuggestions, installerSha256 } from './search-files';
import { createHash } from 'node:crypto';
import { widestRow } from './version-widths';
import { gradeDetailsVersion, gradeDetailsVersions, javaArchivesVersion, javaArchivesVersions } from './grade-details';
import { disabledHit, imageArrivals, versionArrivals } from './arrivals';
import { imageTagBeyond } from './image-tags';
import { controllerAtWork, controllerIdle, coverageCounted, scannersWithCalls } from './malware-controller';
import { markedFile, markedTechnical, markedFolder, markedList, markedNewest, markedVersion } from './malware-marks';
import { malwareWaiting, scanFailedCard, scanStatesList, scanStatesPackage, stateCards } from './scan-states';
import { imageScannerDatabases } from './scanners';
import { threeRoles } from './role-replicas';
import { workerLoad } from './worker-load';
import { gradeDetailsWaiting, vulnScanningSettings } from './vuln-scanning';
import { attestedFiles, signedFile, signedImage, signedVersions, weakGem } from './signatures';
import { issuedFile, issuedImage, issuedVersion, pendingReceiptFile } from './receipts';
import { signingAnswer } from './signing';
import { withVerify } from './verify';
import { boundRepository, boundSetup, boundSetupWithoutLogin, ciSnippetTerraform, fetchedProviderDocs, keyRotation, storedSourceKeys, upstreamSignature } from './terraform';
import { conanRevisionRule, revisionsTicked } from './conan-cleanup';
import { ollamaCacheRule, ollamaCachePreview } from './ollama-cleanup';
import { ollamaCached, ollamaCloudModel, ollamaKeysPage, ollamaManyTexts, ollamaModel, ollamaRemoteForm, ollamaRemoteKey, ollamaRemoteTerms, ollamaRepos, ollamaSetup } from './ollama';
import { dataset, datasetCommits, localModel, model, modelCommits } from './models';
import { routeTooMany } from './suggestions';
import { OUTDATED_DAILY, clamavDatabases, clamavRegistry, clamavRow, definitionsExpected, definitionsWith, switchState } from './clamav';
import { accountsNone, accountsOne, accountsOutcome, accountsThree, providerConnections, userAccounts } from './ci-accounts';
import { pickerBitbucket, pickerBounce, pickerEmpty, pickerErrors, pickerGitLab, pickerSetting, pickerSteps } from './ci-picker';
import { projectProvisioningRows, provisioningRows } from './ci-provisioning';
import { delegateEditor, delegateNew, delegateTester, delegationRefused, delegationsTab } from './ci-delegations';
import { derivedIssuances, derivedNew, derivedProject, derivedPublic, derivedTester, derivedView } from './ci-derived';
import { maintainerEditor, maintainerList } from './ci-maintainer';
import { externalMappings, externalTokens } from './external-owner';
import { mirrorFilled } from './mirror';
import { namesAll, namesAutomatic, namesLong, namesNone, namesOff, namesOpened, namesReserved, namesSearch } from './names';
import { namespacePublishers, ownersMany, ownersOne, ownersOpened, ownersPublishers, ownersReserved, ownersTwelve } from './owners';
import { explainAnswers, fileAccess, holdersListed, holdersPath, noAccessKey, noAccessStates, ownVerdictCan, ownVerdictCannot, testerExplain, userExplainAccess } from './explain';
import { badgeTip, cleanupTab, debRule, disableAllAsked, editorWalk, executeAsked, instanceRule, npmOnceRule, npmRule, ociRule, runKept } from './cleanup';
import { markedFilePath, markedFolderPath } from './cleanup-files';
import {
  buildSet,
  fileProperties,
  folderProperties,
  propertiesFile,
  propertiesFolder,
  propertiesTarball,
  repositorySets,
  setEditor,
  versionProperties,
  virtualProperties,
} from './properties';
import { certificateList, certificatePage, partnerCertificate, remoteCertificate } from './client-certificates';
import { gatewayProxy, proxyEditor, proxyList } from './outbound-proxies';
import { assistantSettings, assistantUsage } from './assistant';
import { assistantExpected, assistantLong, assistantLongExpected, assistantPanel, assistantVisitor } from './assistant-panel';
import {
  assistantFillsAuthSettings,
  assistantFillsBastion,
  assistantFillsDialog,
  assistantFillsGroup,
  assistantFillsProject,
  assistantFillsSettings,
  assistantFillsSigningKey,
  assistantFillsStorage,
  assistantFillsUser,
} from './assistant-fills';
import { assistantSavesIssuer, assistantSavesServiceAccount } from './assistant-saves';
import { badgeHead, clientHead, formsHead, headLoading, longReadmeHead, longestName, manyVersionsHead, rowCommand, rowCommandFromList, threeRepositoriesHead, versionHead } from './version-heads';
import { abandonedSuggestion, deprecatedCollection, deprecatedHit, deprecatedNpm, deprecationActs, deprecationRefused } from './deprecations';
import { yankActs, yankRefused, yankedNpm, yankedVersions } from './yanks';
import { commitTagCopy, fileMove, folderCopy, goUnverifiedCopy, helmProvenanceCopy, imageCopy, notDescribedCopy, pypiStaleCopy, versionCopy } from './copies';
import { adminTrash, deletionFiles, imageTrash, modelTrash, repositoryTrash } from './trash';
import { pypiProject, pypiRepos } from './pypi';
import { rpmFinding, rpmKeysAndIndex, rpmLongList, rpmPackage, rpmRemoteForm, rpmRemoteIndex, rpmRemoteSetup, rpmRemoteTest, rpmRemoteTree, rpmRemoteUnchecked, rpmRepos, rpmScripts, rpmScriptStates, rpmSetupFolder, rpmUpload, rpmVirtualForm, rpmVirtualIndex } from './rpm';
import { helmChart, helmChartImages, helmRepos, helmSigned } from './helm';
import { goDeprecated, goModule, goPrefix, goRepos, moduleZip } from './go';
import { mavenArtifact, mavenMoney, mavenMoved, mavenRepos } from './maven';
import { cargoCrate, cargoMacro, cargoRepos } from './cargo';
import { gemFile, rubygemsGem, rubygemsRacc, rubygemsRails, rubygemsRepos, rubygemsTeamGem, rubygemsUpload } from './rubygems';
import { composerAbandoned, composerPackage, composerPlugin, composerRepos, composerUploadArchive } from './composer';
import { conanCachedPackage, conanChannel, conanDeleteWalk, conanDeprecated, conanFilesFolder, conanFilesWalk, conanGone, conanLocalPackage, conanNativeRepos, conanRecipe, conanRepos, conanRevisionsWalk, conanTrash, conanUnchecked } from './conan';
import { huggingFaceFilesWalk, ociFilesWalk } from './hash-files';
import { hexCached, hexPackage, hexRepos, hexUpload, hexUploadBytes } from './hex';
import { pubArchive, pubDiscontinued, pubLongName, pubPackage, pubPath, pubRepos, pubUpload } from './pub';
import { vsxDeprecated, vsxExtension, vsxFile, vsxOwn, vsxOwnFile, vsxRepos } from './vsx';
import { condaPackage, condaRepos, condaScripts, condaUnverified, condaUpload, condaUploadBytes } from './conda';
import { cranAdvisoryPackage, cranCloudPackage, cranCurrentInPackage, cranLinuxBytes, cranMacBytes, cranRepos, cranSourceBytes, cranStatsPackage, cranUpload, cranVersionsPackage } from './cran';
import { apkIndex, apkKeys, apkPackage, apkRemoteForm, apkRemoteTest, apkRepos, apkScripts, apkUpload, apkUploadBytes } from './apk';
import {
  capacityConnections,
  capacityGuard,
  damagedBlobs,
  findingsSeveral,
  findingsTwo,
  historyFor,
  historySeveral,
  historyTwo,
  listOf,
  noDamagedBlob,
  oneConnection,
  overviewOne,
  overviewSeveral,
  overviewTwo,
  problemsSeveral,
  problemsTwo,
  severalConnections,
  storedAs,
  twoForThePage,
} from './storage';
import {
  auditDataKeys,
  bastionFailing,
  bastionLimits,
  bastionLimitsPage,
  bastionProjects,
  bastionProjectsPage,
  bastionSharing,
  bastionSigns,
  bastionStates,
  bastionsHandover,
  bastionsRead,
  bastionsReads,
  forbiddenLink,
  seededBastion,
} from './bastions';
import { auditCommit, auditConan, auditRows } from './audit-rows';
import { auditSearch, auditSearchChips } from './audit-search';
import { avatarCrop } from './avatar';
import { answerUnlistedRemote, debDownloadsWalk, downloadsWalk, genericDownloadsWalk, syncEditWalk } from './downloads';
import { downloadsFailedWalk } from './downloads-failed';
import { downloadsLimitsWalk } from './downloads-limits';
import { downloadsRenamedWalk, modelRenamed } from './downloads-renamed';
import { downloadsRunningWalk } from './downloads-running';
import { downloadPreviewFailedExpected, downloadPreviewFailedWalk, mirrorFailureItems, upstreamUnknownHostWalk, upstreamVersionFailedWalk } from './downloads-why';
import { cachedDeb, cachedNpm, goneNpm } from './cached';
import { debArchiveChosen, debExpiredKeysAccepted, debExpiredReleasesAccepted, debKeysRefused, debSettingsExpected } from './deb-expired-releases';
import { debSuiteTest } from './deb-suite-test';
import { upstreamOldReleases } from './upstream-old-releases';
import { upstreamKeysEnding } from './upstream-keys-end';
import { debMemberDates, debMemberUnnamed } from './deb-member-dates';
import { debSetForm, debUnnamedPage, debUnnamedSettings, debVirtualForm } from './deb-virtual-scope';
import { documentationRefused, explainPath } from './explain-path';
import { nestedMembers } from './nested-members';
import { runningJob } from './job-units';
import { disclosureCountTip, figureTip, headerCountTip, tabCountTip } from './number-tips';
import { debUpload } from './deb-upload';
import { uploadElsewhere } from './upload-hosts';
import { addressesElsewhere, clientsElsewhere } from './clients-elsewhere';
import { brokenDeb, debRefused, debRelationLookups, debScripts, debScriptStates, docLinkedDeb, docsDeb, forwarderDeb, manyFilesDeb } from './debdocs';
import { managePanels } from './manage-panels';
import { nugetReindex } from './nuget-reindex';
import { indexRebuild } from './index-rebuild';
import { nugetOutsideLimits, nugetPackedLicence, nugetReadmeNone } from './nuget-limits';
import { npmReindex } from './npm-reindex';
import { deleteRemoteCache, deleteRemoteCacheAlone, deleteRemoteCacheWellKnown } from './remote-cache';
import {
  factsChocolatey,
  factsCollection,
  factsImage,
  factsNpm,
  factsNuget,
  factsNugetPlain,
  factsNugetTemplate,
  factsNugetTool,
  factsPowerShellModule,
} from './facts';
import { explainOfficialImage } from './virtual-explain';
import { usedByMany, usedByNone, usedByTwo } from './used-by';
import { bareRole, blockedRole, pipRole, remoteCollection } from './roles';
import { accountOfferWalk, registryAccountWalk } from './upstream-accounts';
import { helmGroup, helmIssuer, helmRoleBinding, helmServiceAccount, helmUser } from './helm-fixed';
import { scimSettings, scimUser } from './scim';
import {
  ansibleFind,
  answerGalaxy,
  deepImagePath,
  documentationHits,
  galaxyUpstream,
  longScope,
  namespaceDeepPath,
  namespaceList,
  namespaceOnePackage,
  namespaceReaderOfConfiguration,
  namespaceReaderOfPackages,
} from './namespaces';
import {
  advisorySourceFailures,
  claimTesterFailure,
  issuerKeysFailure,
  issuerListFailure,
  jobsFailures,
  malwareDatabaseFailure,
  mirrorFailure,
  registryTestFailure,
  registryTests,
  remoteSettingsFailures,
  signatureNote,
  signatureRootFailure,
  valkeyDegraded,
  valkeyModes,
} from './server-texts';
import { badgeWithoutBastionPages, crateFromRemote, deletedBastionToken, dockerHubStartCeilings, malwareDiskFull, rpmFromRemote, signInRefused } from './state-answers';
import { downloadsButtonWalk, downloadsExpected, downloadsPanelFailedWalk, downloadsPanelRunningWalk, downloadsPanelUnnamedWalk, downloadsPanelWalk } from './upstream-downloads';
import { failureExpected, failureNotices, failureStates } from './failures';
import { loginLoadsWalk } from './login-loads';
import { authSettingsKeysWalk, authSettingsLockedWalk, loginKeyWalk, registerKeyWalk } from './security-keys';
import { cliLoginExpected, cliLoginWalk, deviceWalk } from './cli-login';
import { sessionEndDialogWalk, sessionEndExpected, sessionEndVisitorSameWalk, sessionEndVisitorWalk, sessionEndWalk, sessionExpiryWalk } from './session-end';
import { loadingWalk, pageLoadExpected, pageLoadNotices, pageLoadWalk, pullPanelWalk } from './loading';
import {
  adminLists,
  debianIndex,
  debianRemoteIndex,
  debianKeys,
  editorPaths,
  everySection,
  findingAndAdvisory,
  dismissFinding,
  dismissedFindings,
  issuerPublicHelp,
  issuerSystems,
  issuerStates,
  projectCiChoices,
  everyJobStates,
  ciViewStates,
  legalAlone,
  legalBar,
  legalDrawers,
  loginNotice,
  mappingStates,
  mirrorRunMenu,
  openedAndSections,
  ownerMenus,
  policyStates,
  indexWarningPolicy,
  indexWarningMapping,
  indexWarningToken,
  virtualOnlyPolicy,
  delegateStates,
  managerNamed,
  ruleOfOneMember,
  ruleRefused,
  securityFinding,
  shellMenus,
  shellNotices,
  upstreamRequestMenu,
  withStates,
} from './states';
import {
  answerComposer,
  answerConan,
  conanCenterRepos,
  cranCloudRepos,
  answerCran,
  upstreamComposerWalk,
  upstreamConanWalk,
  upstreamCranWalk,
  upstreamRubyGemsWalk,
  answerRubyGems,
  upstreamCopiedWalk,
  upstreamDebWalk,
  upstreamExpected,
  upstreamGoGuideWalk,
  upstreamGuideExpected,
  upstreamLookupWalk,
  upstreamOllamaLookupWalk,
  upstreamMavenGuideWalk,
  answerPub,
  upstreamPubWalk,
  upstreamNotIndexedWalk,
  upstreamApkDirectoriesWalk,
  upstreamAuditorWalk,
  upstreamRpmRootsWalk,
  upstreamOwnWalk,
  upstreamRefusedWalk,
  upstreamTabWalk,
  upstreamTerraformGuideWalk,
  upstreamUnknownLevelWalk,
  upstreamVersions,
} from './upstream';
import { readmeExpected, readmeTab, upstreamReadmeGalaxyWalk, upstreamReadmeNpmWalk, upstreamReadmeNuGetWalk } from './upstream-docs';
import { requestWaitingWalk } from './request-waiting';
import { answerReleaseCheck } from './release-check';
import { examinedFindingsWalk, examinedVersionMissing, examinedVersionWalk, refusalCodesWalk } from './examination-codes';

/**
 * Every screen of the app (web/src/app/app.routes.ts and the route files of the feature areas), with the parameters of the
 * seed and the kinds of user that reach it from the navigation. A screen's tabs (`role=tab` inside `main`) are found and
 * rendered one by one; a tab strip of links leads to other routes, which are screens of their own.
 */
export interface Screen {
  /** The file name's screen part and the contact sheet's group. */
  readonly id: string;
  readonly path: string;
  readonly kinds: readonly Kind[];
  /** Answers of the app's own API calls that are the screen's normal state, not a failure, each with its reason. */
  readonly expected?: readonly { readonly match: RegExp; readonly why: string }[];
  /** Error notices that are the state the walk renders (it answered the failure in the browser), each with its reason. */
  readonly notices?: readonly { readonly match: RegExp; readonly why: string }[];
  /**
   * The lists of the screen that keep the form of a table from 1,024 px on, whatever they hold (Q-UI-969): the host element of each
   * as a selector inside `main`. One that stands as blocks there is a finding `stacked`.
   */
  readonly tables?: string;
  /**
   * The lists of the screen whose pair of columns (Vulnerabilities and Malware scan, Q-UI-1708) stands apart at 1,440 px and joined in
   * the column Security at 1,024 px, both decided by the list's own room: the host element of each as a selector inside `main`. One in the
   * other form there is a finding `pair`.
   */
  readonly pairs?: string;
  /**
   * A flow through the screen: each value it yields names a state that is rendered, after the actions before it ran. Without a
   * walk the screen is rendered as it opens and with each of its tabs.
   */
  readonly walk?: (page: Page) => AsyncGenerator<string>;
  /**
   * Calls answered in the browser before each load of the screen, for a screen whose first load would ask an upstream of the internet
   * through the server before its walk answers the calls (Q-UI-2149): the tab Upstream of a public remote asks its levels or its
   * capabilities as it opens.
   */
  readonly answers?: (page: Page) => Promise<void>;
  /**
   * Widths beyond the run's three, for this screen only: where a list changes its form between them (R-UI-173, R-UI-174). The
   * start page's list was wider than the page at 1,100 px, which neither 1,024 nor 1,440 showed.
   */
  readonly widths?: readonly number[];
  /**
   * Where a state of the walk is taken, by the name the walk yields: at the widths of `widths` only, and its dark picture at those of
   * `dark` only (the light one is taken wherever the state is, since the checks measure it). A state that an overlay alone changes (a
   * menu, a drawer, a dialog) shows at 1,024 px nothing that 1,440 and 390 do not. Without an entry: every width, both schemes.
   */
  readonly states?: Readonly<Record<string, { readonly widths?: readonly number[]; readonly dark?: readonly number[] }>>;
  /**
   * The run's widths this screen is loaded at, where none of its states differs at the others (Q-UI-1231): a screen whose every state
   * is an overlay (a menu, a drawer) is not loaded and walked at 1,024 px for no picture. Without it: every width of the run.
   */
  readonly only?: readonly number[];
  /**
   * Rendered in the German pass too (UI_RENDERS_LOCALE=de, Q-UI-1048), into `.out/ui-renders-de`: a screen whose German words were
   * not looked at otherwise. Its walk finds its controls by their place (a selector, a test id, an ID), never by an English word.
   * A list of kinds renders it as those kinds only in the German pass, where one kind shows what the pass is for (Q-UI-1090).
   */
  readonly de?: boolean | readonly Kind[];
}

/**
 * A screen with a field that names a principal (R-UI-150): as it opens, then with the matches of a search open under the field
 * (the avatar, the name and the username of each match).
 */
function principalSearch(label: string, text: string): Screen['walk'] {
  return async function* (page) {
    yield '';
    await page.getByRole('combobox', { name: label, exact: true }).first().fill(text);
    await expect(page.locator('quader-principal-field [role="option"]').first()).toBeVisible();
    yield 'search';
  };
}

/**
 * A list as it opens, then with its filter drawer open over the page (Q-UI-420): the list behind it keeps its width and columns.
 * With `fill`, the drawer's filters are then set through its fields and applied: the head shows them as chips beside **Filters**
 * (Q-UI-422), and at 390 px more chips than fit fold into **+N more**.
 */
function filtersOpen(fill?: (drawer: Locator) => Promise<void>): Screen['walk'] {
  return async function* (page) {
    yield '';
    await page.locator('main .filter-toggle').first().click();
    const drawer = page.getByRole('dialog', { name: ui('filters.title', locale) });
    await expect(drawer.locator('form.filter-form')).toBeVisible();
    yield 'filters';
    if (!fill) return;
    await fill(drawer);
    await drawer.getByRole('button', { name: ui('filters.apply', locale) }).click();
    await expect(drawer).toBeHidden();
    await expect(page.locator('main .list-filters .chip-row')).toBeVisible();
    yield 'chips';
  };
}

/**
 * The issued CI tokens (R-CI-020): the list, its filters, then the seeded token's **Details**, whose bundle names its groups, `web-team`
 * and one deleted since, by name and as deleted, never by ID. The filters close by Escape, without applying.
 */
async function* issuances(page: Page): AsyncGenerator<string> {
  const open = filtersOpen();
  if (open) yield* open(page);
  await page.keyboard.press('Escape');
  await expect(page.getByRole('dialog', { name: ui('filters.title', locale) })).toBeHidden();
  await page.locator('main quader-ci-issuance-list tbody tr td.actions button').first().click();
  await expect(page.locator('quader-ci-issuance-detail pre').first()).toContainText(group);
  yield 'detail';
}

/**
 * A list with its first row's menu open (G5-20, R-UI-163): the menu of **Actions for <name>** over the list, which no other state shows,
 * so that the layout checks see its entries and the row it stands beside. One state per list that has a row menu; nothing is chosen.
 */
/** The documentation's lightbox (R-UI-276): the page, then its first diagram large, then its first screenshot large. */
async function* docsLightbox(page: Page): AsyncGenerator<string> {
  await expect(page.locator('figure.diagram svg').first()).toBeVisible();
  yield '';
  for (const [what, state] of [['figure.diagram .zoom', 'diagram-large'], ['figure.shot .zoom', 'shot-large']] as const) {
    await page.locator(what).first().click();
    await expect(page.locator('dialog.lightbox')).toBeVisible();
    yield state;
    await page.keyboard.press('Escape');
    await expect(page.locator('dialog.lightbox')).toBeHidden();
  }
}

/** The first group of a page of the generated reference opened (Q-UI-1681): a table wider than the text column in its container. */
async function* docsReferenceGroupOpen(page: Page): AsyncGenerator<string> {
  await page.locator('.docs-article details:not(.toc-inline) > summary').first().click();
  await expect(page.locator('.docs-article details[open]:not(.toc-inline) table').first()).toBeVisible();
  yield '';
}

/** The documentation's search (Q-UI-1675): the field focused with `/`, a query typed, its results listed under the field. */
async function* docsSearch(page: Page): AsyncGenerator<string> {
  await page.keyboard.press('/');
  await page.keyboard.type('token');
  await expect(page.locator('.docs-search [role="option"]').first()).toBeVisible();
  await page.keyboard.press('ArrowDown');
  yield 'results';
}

async function* rowMenuOpen(page: Page): AsyncGenerator<string> {
  const trigger = page.locator('main td.actions button[aria-haspopup="menu"]').first();
  await trigger.click();
  await expect(page.locator('.cdk-overlay-container [role="menu"]')).toBeVisible();
  yield 'menu';
}

/**
 * A tooltip open (Q-UI-1065): the first row's **Rotate**, focused as the keyboard focuses it, so that the bubble, its arrow over the
 * button and its colours are in the picture of each scheme; at 390 px the window's edge pushes the bubble off the button's middle and
 * the arrow keeps pointing at it. Found by its place, so the German pass takes it too. Nothing is chosen.
 */
async function* tooltipOpen(page: Page): AsyncGenerator<string> {
  await page.locator('main td.actions button[aria-describedby]').first().focus();
  await expect(page.locator('.cdk-overlay-container quader-tooltip')).toBeVisible();
  yield 'tooltip';
}

/**
 * The format's icon before a repository's key (R-UI-020, the owner's rule of 2026-12-02), focused as the keyboard focuses it: OCI's,
 * an owner's logo whose tooltip is the format's name, then npm's, Quader's own icon whose tooltip adds that the original cannot be used
 * yet. Found by the formats' names, which are the same in German.
 */
async function* formatTips(page: Page): AsyncGenerator<string> {
  const tip = page.locator('.cdk-overlay-container quader-tooltip');
  await page.locator('main quader-format-mark [role="img"][aria-label="OCI (Docker)"]').first().focus();
  await expect(tip).toBeVisible();
  yield 'tip-original';
  await page.locator('main quader-format-mark [role="img"][aria-label="npm"]').first().focus();
  await expect(tip).toHaveCount(1);
  await expect(tip).toContainText('npm.');
  yield 'tip-custom';
}

/** A list without a drawer: as it opens, then with a text in the search field of its head (Q-UI-421). */
function searched(text: string): Screen['walk'] {
  return async function* (page) {
    yield '';
    const field = page.locator('main .list-search input');
    await field.fill(text);
    await field.press('Enter');
    await expect(field).toHaveValue(text);
    yield 'search';
  };
}

/** A version's files with the first file's checksums open (R-UI-283): its SHA-256 and SHA-1 with their copy actions (storage.md R-STOR-002). */
async function* checksumsOpened(page: Page): AsyncGenerator<string> {
  yield '';
  await page.locator('main quader-hash-details button.hash-button').first().click();
  await expect(page.locator('.hash-facts dt', { hasText: 'SHA-1' })).toBeVisible();
  yield 'checksums';
}

/**
 * A repository's items as they open, then with the first item opened (R-UI-176): the opened row's versions table, its copy
 * buttons, badges and grades stand on their lines as every other row's controls do. The row's button is the one the owner's
 * picture of 2026-11-19 showed off its line.
 */
async function* rowOpened(page: Page): AsyncGenerator<string> {
  yield '';
  await page.locator('main .name-cell button[aria-controls^="versions-"][aria-expanded="false"]').first().click();
  await expect(page.locator('main .collapse-region.open quader-repository-item-versions table.data tbody tr').first()).toBeVisible();
  yield 'opened';
}

/**
 * A repository of images with the image `name` opened in its row (R-UI-052, Q-UI-1130): its newest images, a row each with its leading
 * tag, its other tags and its signature badge. `closed` renders the list before it is opened as well.
 */
function imageOpened(name: string, closed: boolean): (page: Page) => AsyncGenerator<string> {
  return async function* (page: Page): AsyncGenerator<string> {
    if (closed) yield '';
    await page.locator('main tbody tr', { has: page.locator('.name-cell a', { hasText: new RegExp(`^${name}$`) }) }).locator('.name-cell button[aria-controls^="versions-"][aria-expanded="false"]').click();
    await expect(page.locator('main .collapse-region.open quader-repository-item-versions quader-image-tags').first()).toBeVisible();
    yield 'opened';
  };
}

/**
 * Images tagged by their commits: the one with versions opened, then the one whose branch tag is older than its builds only commit tags
 * name, which its row lists first (Q-UI-115200).
 */
async function* commitImagesOpened(page: Page): AsyncGenerator<string> {
  yield* imageOpened(commitTagImages.named, true)(page);
  const row = page.locator('main tbody tr', { has: page.locator('.name-cell a', { hasText: new RegExp(`^${commitTagImages.branched}$`) }) });
  await row.locator('.name-cell button[aria-controls^="versions-"][aria-expanded="false"]').click();
  const leads = page.locator('main .collapse-region.open quader-repository-item-versions quader-image-tags .lead');
  await expect(leads.filter({ hasText: 'main' })).toBeVisible(); // walk-words: the branch's name, not a word of the pages
  yield 'branch-opened';
}

/**
 * A page whose image has commit tags (formats/oci.md Q-OCI-356): as it opens, then with the first card of commit tags open, each whole with
 * its copy action (R-UI-283).
 */
function commitTagsOpened(where: string): (page: Page) => AsyncGenerator<string> {
  return async function* (page: Page): AsyncGenerator<string> {
    const button = page.locator(`${where} quader-hash-details button`).first();
    await expect(button).toBeVisible();
    await page.waitForLoadState('networkidle');
    yield '';
    await button.click();
    await expect(page.locator('.hash-facts').first()).toBeVisible();
    yield 'commit-tags';
  };
}

/**
 * The page of an image some of whose builds only commit tags name (Q-UI-2395): as it opens, those behind **Commit tags** with their count;
 * the card of the first image's hashes; then the section opened, its rows under the columns of the table above.
 */
async function* commitBuildsOpened(page: Page): AsyncGenerator<string> {
  yield* commitTagsOpened('main .size-line')(page);
  await page.keyboard.press('Escape');
  await expect(page.locator('.hash-facts')).toHaveCount(0);
  const section = page.locator('main [data-testid="package-commit-tags"]');
  await section.locator('button[aria-expanded="false"]').first().click();
  await expect(section.locator('tbody tr').first()).toBeVisible();
  yield 'opened';
}

/** An image's page (R-UI-110, Q-UI-1130): its images with every tag, then narrowed to those with a tag that holds "1.1". */
async function* imageTagsFiltered(page: Page): AsyncGenerator<string> {
  yield '';
  // Found by its place, not its English words: the German pass walks it too.
  await page.locator('main .versions-filter input').fill('1.1');
  await expect(page.locator('main .pkg-versions tbody tr')).toHaveCount(3);
  yield 'filtered';
}

/**
 * The page Repositories of the project upstream (R-UI-192): as it opens, with the section of its system repositories closed; with
 * the section opened by its toggle; and, closed again, with a filter text that matches one of them, which opens the section and
 * counts the match while the list above says that none of its rows matches.
 */
async function* systemRepositories(page: Page): AsyncGenerator<string> {
  const section = page.locator('main quader-disclosure.system-repositories');
  // The section's own toggle, not a row's Show more of its description (R-UI-275), which shares the class.
  const toggle = section.locator('button.toggle[aria-controls^="quader-disclosure-"]');
  await expect(section.locator('.heading-count')).toHaveText('3');
  yield '';
  await toggle.click();
  await expect(toggle).toHaveAttribute('aria-expanded', 'true');
  yield 'opened';
  await toggle.click();
  await expect(toggle).toHaveAttribute('aria-expanded', 'false');
  const field = page.locator('main .list-search input');
  await field.fill('trivy');
  await field.press('Enter');
  await expect(toggle).toHaveAttribute('aria-expanded', 'true');
  await expect(section.locator('.heading-count')).toHaveText('1');
  yield 'search';
}

/** The repositories of every project with the project chosen in the drawer (Q-UI-1042). */
const projectFilter = async (drawer: Locator): Promise<void> => {
  await drawer.getByRole('combobox', { name: ui('repo.col.project', locale) }).selectOption(mainProject);
};

/**
 * The start page as it opens, with the column Size (R-UI-041), then with **Show Owners** ticked (Q-UI-1041), which the browser keeps for
 * the viewer, then with the projects of one level (Q-UI-51530); seen by the administrator and the auditor, who are members of no project.
 */
async function* projectDetails(page: Page): AsyncGenerator<string> {
  // By place, not by words: the German pass walks it too. The head's last check box is the Owners', after Your projects.
  const box = page.locator('main quader-list-head quader-checkbox input[type="checkbox"]').last();
  const heads = page.locator('main thead th');
  if (await box.isChecked()) await box.uncheck();
  // Project, Description, Visibility, Your role, Repositories, Members and Size: the size needs no click (R-UI-041).
  await expect(heads).toHaveCount(7);
  await expect(heads.last()).toHaveClass(/\bnum\b/);
  // The administrator and the auditor are members of no project: **Your role**, the fourth column, is the dash in every row (Q-UI-561),
  // the state whose empty cells the layout check `empty-cell` names (2026-11-23). Attached, not visible: where the rows stack (1,024 and
  // 390 px) a field without a value leaves its line out.
  await expect(page.locator('main tbody tr > :nth-child(4) quader-no-value').first()).toBeAttached();
  yield '';
  await box.check();
  await expect(heads).toHaveCount(8);
  yield 'details';
  await box.uncheck();
  // The projects of one level, without the built-in one, which has none of its own (Q-UI-51530).
  const level = page.locator('main [data-testid="projects-visibility"]');
  await level.selectOption('public');
  await expect(page.locator('main tbody tr')).toHaveCount(1);
  yield 'public';
  await level.selectOption('');
}

/** The repository list of the main project with two filters set: a format and a class. */
const repositoryChips = async (drawer: Locator): Promise<void> => {
  await drawer.getByRole('combobox', { name: 'Format' }).selectOption('npm');
  await drawer.getByRole('combobox', { name: ui('repo.col.class', locale) }).selectOption('local');
};

/** The packages of the main project with three filters set: a type, a repository and a period. */
const packageChips = async (drawer: Locator): Promise<void> => {
  await drawer.getByRole('checkbox', { name: 'npm', exact: true }).check();
  await drawer.getByRole('checkbox', { name: `${mainProject}/npm-vendor`, exact: true }).check();
  await drawer.getByRole('combobox', { name: ui('pkg.filter.created', locale) }).selectOption('30');
};

/** The findings of the main project with five filters set: more chips than fit beside **Filters** at 390 px. */
const findingChips = async (drawer: Locator): Promise<void> => {
  await drawer.getByRole('checkbox', { name: ui('vuln.severity.critical', locale), exact: true }).check();
  await drawer.getByRole('checkbox', { name: ui('vuln.severity.high', locale), exact: true }).check();
  await drawer.getByRole('checkbox', { name: `${mainProject}/npm-vendor`, exact: true }).check();
  await drawer.getByLabel(ui('vuln.filter.fix', locale)).selectOption('true');
  await drawer.getByRole('combobox', { name: ui('vuln.filter.kind', locale) }).selectOption('vulnerability');
};

/** The list sorted by the exploit probability, then the drawer scrolled to its category Exploit probability (R-VULN-030, Q-UI-2141). */
async function* epssFilter(page: Page): AsyncGenerator<string> {
  yield '';
  await page.locator('main .filter-toggle').first().click();
  const drawer = page.getByRole('dialog', { name: ui('filters.title', locale) });
  const field = drawer.locator('.vuln-epss-input');
  await field.scrollIntoViewIfNeeded();
  await expect(field).toHaveValue('1');
  yield 'filters';
}

/** The security dashboard's drawer with two projects (one with a long name) and a severity set (R-UI-159, Q-UI-624). */
const securityChips = async (drawer: Locator): Promise<void> => {
  await drawer.getByRole('checkbox', { name: 'Web frontend', exact: true }).check();
  await drawer.getByRole('checkbox', { name: 'Customer portal release engineering and delivery', exact: true }).check();
  await drawer.getByRole('checkbox', { name: ui('vuln.severity.critical', locale), exact: true }).check();
};

/** The audit log filtered by a resource, its kind and its identifier (Q-UI-998): the events of the advisory sync's task. */
const auditResource = async (drawer: Locator): Promise<void> => {
  await drawer.getByLabel(ui('audit.filter.resource-type', locale), { exact: true }).fill('task');
  await drawer.getByLabel(ui('audit.filter.resource-id', locale), { exact: true }).fill('vuln-sync-osv');
};

/** The users with two filters set. */
const userChips = async (drawer: Locator): Promise<void> => {
  await drawer.getByLabel('Status').selectOption('active');
  await drawer.getByLabel(ui('users.origin', locale)).selectOption('jit');
};

/**
 * Upload collection of an Ansible Galaxy repository (R-ANS-061): the page with the act in the toolbar of its collections, the dialog with
 * an archive chosen, the import's log of a completed publish with its warnings (R-ANS-062), and a refusal before the archive was read with
 * every fact of the answer (R-UI-216). The publish is answered by the walk, so the seed's repository stays as it is. The controls are found
 * by their place, so that the German pass walks it too.
 */
/**
 * Upload package on a local NuGet repository (R-NUGET-006, Q-UI-1364): the dialog with a package and its symbol package chosen, then the
 * result of the push, which the walk answers as the server answers the package the seed pushed (screen-upload.ts), and the version's link.
 */
async function* nugetUpload(page: Page): AsyncGenerator<string> {
  const act = page.locator('quader-repository-items .files-actions button');
  if ((await act.count()) === 0) return;
  yield '';
  await act.click();
  const dialog = page.locator('quader-nuget-upload-dialog');
  await expect(dialog.locator('.target')).toBeVisible();
  const id = screenUpload.id;
  await dialog.locator('input[type=file]').setInputFiles([
    { name: `${id}.${screenUpload.version}.nupkg`, mimeType: 'application/octet-stream', buffer: screenUploadPackage() },
    { name: `${id}.${screenUpload.version}.snupkg`, mimeType: 'application/octet-stream', buffer: screenUploadSymbols() },
  ]);
  yield 'upload';
  const base = `/api/nuget/${otherProject}/nuget-internal/v3`;
  const tokenEnds = await answerUploadToken(page, `${base}/package`, `${base}/symbolpackage`);
  const push = `**${base}/*package`;
  await page.route(push, (r) =>
    r.request().method() === 'PUT' ? r.fulfill({ status: 201, headers: { 'Quader-Package': id, 'Quader-Version': screenUpload.version } }) : r.fallback(),
  );
  await dialog.locator('.dialog-actions .btn-confirm').click();
  await expect(dialog.locator('[data-testid="nuget-upload-outcome"]')).toBeVisible();
  yield 'completed';
  await page.unroute(push);
  await tokenEnds();
  await page.keyboard.press('Escape');
}

/**
 * Upload package on a local npm repository (R-NPM-036, Q-UI-1879): the page with the act in the toolbar of its packages, the dialog with a
 * seeded version's tarball chosen, the result of its publish with the latest guard's npm-notice, and the refusal of other bytes for that
 * stored version (R-NPM-008). The walk answers the upload token and the deploys as the server does, so the seed's repository stays as it is.
 */
async function* npmUpload(page: Page): AsyncGenerator<string> {
  const act = page.locator('quader-repository-items .files-actions button');
  if ((await act.count()) === 0) return;
  yield '';
  await act.click();
  const dialog = page.locator('quader-npm-upload-dialog');
  await expect(dialog.locator('.target')).toBeVisible();
  const seeded = npmPackages.find((p) => p.name === '@acme/eslint-config')!;
  const file = `${seeded.name.split('/').pop()}-${seeded.version}.tgz`;
  await dialog.locator('input[type=file]').setInputFiles({ name: file, mimeType: 'application/gzip', buffer: npmTarball(seeded) });
  yield 'upload';
  // The latest guard's npm-notice (R-NPM-016), as the server words it (publish.go latestKeptNotice): a higher version holds latest.
  const latestKept = `latest stays at ${Number(seeded.version.split('.')[0]) + 1}.0.0; move it with npm dist-tag add`;
  const deploy = `**/files/${mainProject}/npm-internal/**`;
  const tokenEnds = await answerUploadToken(page, `/files/${mainProject}/npm-internal/`);
  await page.route(deploy, (r) =>
    r.request().method() === 'PUT'
      ? answer<'Item'>(
          r,
          uploadedItem(new URL(`/api/v1/projects/${mainProject}/repositories/npm-internal/content/${seeded.name}/-/${file}`, r.request().url())),
          { status: 201, headers: { 'npm-notice': latestKept } },
        )
      : r.fallback(),
  );
  await dialog.locator('.dialog-actions .btn-confirm').click();
  await expect(dialog.locator('[data-testid="npm-upload-outcome"]')).toBeVisible();
  yield 'completed';
  await page.unroute(deploy);
  await page.keyboard.press('Escape');
  await expect(dialog).toBeHidden();
  await act.click();
  // The same version with a README the stored one does not have: other bytes, refused as the server refuses them (publish.go).
  const requestId = '3cdd38d713ad472494f36caf4447c790';
  const detail = `${seeded.name}@${seeded.version} is published already; a version is never accepted again with other bytes.`;
  await page.route(deploy, (r) =>
    r.request().method() === 'PUT'
      ? problem(r, { type: 'about:blank', title: 'Conflict', status: 409, code: 'npm_version_exists', detail, requestId }, { headers: { 'X-Request-Id': requestId } })
      : r.fallback(),
  );
  await dialog.locator('input[type=file]').setInputFiles({ name: file, mimeType: 'application/gzip', buffer: npmTarball({ ...seeded, readme: '# @acme/eslint-config\n' }) });
  await dialog.locator('.dialog-actions .btn-confirm').click();
  await expect(dialog.locator('quader-error-notice')).toBeVisible();
  yield 'refused';
  await page.unroute(deploy);
  await tokenEnds();
  await page.keyboard.press('Escape');
}

/**
 * Upload chart on a local Helm repository (formats/helm.md R-HELM-011): the page with the act in the toolbar of its charts, the dialog
 * with an archive and its provenance file chosen, the chart published without the file the server refuses, and the result with the right one
 * (the walk answers the deploys, so the seed's repository stays as it is).
 */
async function* helmUpload(page: Page): AsyncGenerator<string> {
  const act = page.locator('quader-repository-items .files-actions button');
  if ((await act.count()) === 0) return;
  yield '';
  await act.click();
  const dialog = page.locator('quader-helm-upload-dialog');
  await expect(dialog.locator('.target')).toBeVisible();
  const archive = 'gateway-1.5.0.tgz';
  await dialog.locator('input[type=file]').setInputFiles([
    { name: archive, mimeType: 'application/gzip', buffer: tarGz([['gateway/Chart.yaml', Buffer.from('apiVersion: v2\nname: gateway\nversion: 1.5.0\n')]]) },
    { name: `${archive}.prov`, mimeType: 'application/pgp-signature', buffer: Buffer.alloc(556, 1) },
  ]);
  yield 'upload';
  const deploy = `**/files/${otherProject}/${helmRepos.local}/**`;
  const tokenEnds = await answerUploadToken(page, `/files/${otherProject}/${helmRepos.local}/`);
  const path = `charts/${helmChart.name}/${archive}`;
  let signed = false;
  await page.route(deploy, (r) => {
    const { url, method } = { url: r.request().url(), method: r.request().method() };
    if (method !== 'PUT') return r.fallback();
    if (url.endsWith('.prov') && !signed) {
      return problem(r, { type: 'about:blank', title: 'Invalid provenance file', status: 400, code: 'invalid_provenance', detail: 'The provenance file signs gateway-1.4.0.tgz; deploy it beside that archive.', requestId: 'render' });
    }
    return answer<'Item'>(r, uploadedItem(new URL(`/api/v1/projects/${otherProject}/repositories/${helmRepos.local}/content/${path}`, url)), { status: 201 });
  });
  await dialog.locator('.dialog-actions .btn-confirm').click();
  await expect(dialog.locator('quader-error-notice')).toBeVisible();
  yield 'without-provenance';
  signed = true;
  await dialog.locator('[data-testid="helm-provenance-file"]').setInputFiles({ name: `${archive}.prov`, mimeType: 'application/pgp-signature', buffer: Buffer.alloc(556, 2) });
  await expect(dialog.locator('quader-error-notice')).toHaveCount(0);
  await dialog.locator('.dialog-actions .btn-confirm').click();
  await expect(dialog.locator('.dialog-actions a.btn-confirm')).toBeVisible();
  yield 'completed';
  await page.unroute(deploy);
  await tokenEnds();
  await page.keyboard.press('Escape');
}

/**
 * Upload module on a local Go repository (formats/go.md R-GO-006): the page with the act in the toolbar of its modules, the dialog with the
 * zip `git archive` writes of a tag chosen, and the result (the walk answers the deploy, so the seed's repository stays as it is).
 */
async function* goUpload(page: Page): AsyncGenerator<string> {
  const act = page.locator('quader-repository-items .files-actions button');
  if ((await act.count()) === 0) return;
  yield '';
  await act.click();
  const dialog = page.locator('quader-go-upload-dialog');
  await expect(dialog.locator('.target')).toBeVisible();
  const version = 'v1.5.0';
  await dialog.locator('input[type=file]').setInputFiles({ name: `ledger-${version}.zip`, mimeType: 'application/zip', buffer: moduleZip(goModule.name, version) });
  yield 'upload';
  const deploy = `**/files/${otherProject}/${goRepos.local}/**`;
  const tokenEnds = await answerUploadToken(page, `/files/${otherProject}/${goRepos.local}/`);
  const path = `${goModule.name}/@v/${version}.zip`;
  await page.route(deploy, (r) =>
    r.request().method() === 'PUT'
      ? answer<'Item'>(r, uploadedItem(new URL(`/api/v1/projects/${otherProject}/repositories/${goRepos.local}/content/${path}`, r.request().url())), {
          status: 201,
        })
      : r.fallback(),
  );
  await dialog.locator('.dialog-actions .btn-confirm').click();
  await expect(dialog.locator('[data-testid="go-upload-outcome"]')).toBeVisible();
  yield 'completed';
  await page.unroute(deploy);
  await tokenEnds();
  await page.keyboard.press('Escape');
}

/**
 * Upload package on a local Composer repository (formats/composer.md R-COMPOSER-009, R-COMPOSER-025): the zip `composer archive` writes,
 * whose composer.json names the package and its version; then one whose composer.json names no version, with the field Version that asks
 * for it; and the result (the walk answers the deploy, so the seed's repository stays as it is).
 */
async function* composerUpload(page: Page): AsyncGenerator<string> {
  const act = page.locator('quader-repository-items .files-actions button');
  if ((await act.count()) === 0) return;
  yield '';
  await act.click();
  const dialog = page.locator('quader-composer-upload-dialog');
  const chooser = dialog.locator('input[type=file]');
  await chooser.setInputFiles({ name: 'acme-billing-1.4.0.zip', mimeType: 'application/zip', buffer: composerUploadArchive('1.4.0') });
  await expect(dialog.locator('[data-testid="composer-upload-package"] .target')).toContainText('1.4.0');
  yield 'named';
  await chooser.setInputFiles({ name: 'acme-billing.zip', mimeType: 'application/zip', buffer: composerUploadArchive(null) });
  const version = dialog.locator('input[name="version"]');
  await expect(version).toBeVisible();
  await version.fill('1.4.0');
  yield 'version';
  const deploy = `**/files/${otherProject}/${composerRepos.local}/**`;
  const tokenEnds = await answerUploadToken(page, `/files/${otherProject}/${composerRepos.local}/`);
  const path = 'acme/billing/1.4.0.zip';
  await page.route(deploy, (r) =>
    r.request().method() === 'PUT'
      ? answer<'Item'>(r, uploadedItem(new URL(`/api/v1/projects/${otherProject}/repositories/${composerRepos.local}/content/${path}`, r.request().url())), {
          status: 201,
        })
      : r.fallback(),
  );
  await dialog.locator('.dialog-actions .btn-confirm').click();
  await expect(dialog.locator('[data-testid="composer-upload-outcome"]')).toBeVisible();
  yield 'completed';
  await page.unroute(deploy);
  await tokenEnds();
  await page.keyboard.press('Escape');
}

/**
 * Upload gem on a local RubyGems repository (formats/rubygems.md R-GEMS-011, R-GEMS-024): the page with the act beside the gem push line in
 * the toolbar of its gems, the dialog with rack's .gem chosen, and the result (the walk answers the deploy, so the seed's repository stays
 * as it is).
 */
async function* gemUpload(page: Page): AsyncGenerator<string> {
  const act = page.locator('quader-repository-items .files-actions > button');
  if ((await act.count()) === 0) return;
  yield '';
  await act.click();
  const dialog = page.locator('quader-rubygems-upload-dialog');
  await expect(dialog.locator('.target')).toBeVisible();
  const full = `${rubygemsUpload.name}-${rubygemsUpload.version}`;
  await dialog.locator('input[type=file]').setInputFiles({ name: `${full}.gem`, mimeType: 'application/octet-stream', buffer: gemFile(rubygemsUpload) });
  yield 'upload';
  const deploy = `**/files/${otherProject}/${rubygemsRepos.local}/**`;
  const tokenEnds = await answerUploadToken(page, `/files/${otherProject}/${rubygemsRepos.local}/`);
  await page.route(deploy, (r) =>
    r.request().method() === 'PUT'
      ? answer<'Item'>(r, uploadedItem(new URL(`/api/v1/projects/${otherProject}/repositories/${rubygemsRepos.local}/content/gems/${full}.gem`, r.request().url())), {
          status: 201,
        })
      : r.fallback(),
  );
  await dialog.locator('.dialog-actions .btn-confirm').click();
  await expect(dialog.locator('[data-testid="rubygems-upload-outcome"]')).toBeVisible();
  yield 'completed';
  await page.unroute(deploy);
  await tokenEnds();
  await page.keyboard.press('Escape');
}

/**
 * Upload package on a local Dart and Flutter repository (formats/pub.md R-PUB-011, R-PUB-025): the page with the act beside the two lines
 * of dart pub publish, the dialog with an archive chosen, the refusal of a version that holds other bytes, and the result (the walk
 * answers the upload token and the deploy, so the seed's repository stays as it is).
 */
async function* pubUploadWalk(page: Page): AsyncGenerator<string> {
  await page.locator('quader-repository-items .files-actions > button').click();
  const dialog = page.locator('quader-pub-upload-dialog');
  await expect(dialog.locator('.target')).toBeVisible();
  await dialog.locator('input[type=file]').setInputFiles({ name: `${pubUpload.name}-${pubUpload.version}.tar.gz`, mimeType: 'application/gzip', buffer: pubArchive(pubUpload) });
  yield 'upload';
  const tokenEnds = await answerUploadToken(page, `/files/${otherProject}/${pubRepos.local}/`);
  const deploy = `**/files/${otherProject}/${pubRepos.local}/**`;
  const detail = `${pubUpload.name} ${pubUpload.version} is published with other bytes. A published version never changes: publish a new version.`;
  await page.route(deploy, (r) =>
    r.request().method() === 'PUT'
      ? problem(r, { type: '/api/v1/problems/pub_version_exists', title: 'Conflict', status: 409, code: 'pub_version_exists', detail }, {})
      : r.fallback(),
  );
  await dialog.locator('.dialog-actions .btn-confirm').click();
  await expect(dialog.locator('quader-error-notice')).toBeVisible();
  yield 'refused';
  await page.unroute(deploy);
  await page.route(deploy, (r) =>
    r.request().method() === 'PUT'
      ? answer<'Item'>(r, uploadedItem(new URL(`/api/v1/projects/${otherProject}/repositories/${pubRepos.local}/content/${pubPath(pubUpload)}`, r.request().url())), {
          status: 201,
        })
      : r.fallback(),
  );
  await dialog.locator('.dialog-actions .btn-confirm').click();
  await expect(dialog.locator('[data-testid="pub-upload-outcome"]')).toBeVisible();
  yield 'completed';
  await page.unroute(deploy);
  await tokenEnds();
  await page.keyboard.press('Escape');
}

/**
 * The acts of a pub version (formats/pub.md R-PUB-012, R-PUB-026) for one who may publish: the menu in pub's words, the dialog that
 * retracts the version, and the one that discontinues the package with its replacement; each closed without a write. Then the page of one
 * who publishes through the virtual repository alone (Q-UI-2425): the browser answers the right on the local repository with no.
 */
async function* pubActs(page: Page): AsyncGenerator<string> {
  const menu = async (act: string): Promise<void> => {
    await page.locator('[data-testid="version-acts"]').click();
    await page.locator('.cdk-overlay-container .menu-item', { hasText: act }).click();
    await expect(page.locator('.quader-dialog h2')).toBeVisible();
  };
  await page.locator('[data-testid="version-acts"]').click();
  await expect(page.locator('.cdk-overlay-container .menu')).toBeVisible();
  yield 'menu';
  await page.keyboard.press('Escape');
  await menu(ui('pkg.acts.retract-version', locale));
  yield 'retract';
  await page.keyboard.press('Escape');
  await menu(ui('pkg.acts.discontinue', locale));
  yield 'discontinue';
  await page.keyboard.press('Escape');
  const rights = '**/api/v1/authz/check';
  await page.route(rights, (r) => {
    const { checks } = r.request().postDataJSON() as { checks: { repository: string; action: string }[] };
    return amend<'PermissionCheckResponse'>(r, (body) => ({
      ...body,
      results: body.results.map((x, n) => (checks[n]?.action === 'deploy' ? { ...x, allowed: checks[n]?.repository === `${otherProject}/${pubRepos.virtual}` } : x)),
    }));
  });
  await page.reload();
  await expect(page.locator('[data-testid="changed-in"]')).toBeVisible();
  yield 'elsewhere';
  await page.unroute(rights);
}

/**
 * A retired Hex release for one who may publish (formats/hex.md R-HEX-014, Q-HEX-62): its banner in Mix's words above its files, the
 * documentation among them (R-HEX-013), the head's menu, and the dialog with Hex's reason before the message, closed without a write.
 */
async function* hexRetired(page: Page): AsyncGenerator<string> {
  await expect(page.locator('main [data-testid="yank-banner"]')).toBeVisible();
  await expect(page.locator('main').getByText(`docs/${hexPackage.name}-${hexPackage.retired}.tar.gz`).first()).toBeVisible();
  yield '';
  await page.locator('main [data-testid="version-acts"]').click();
  await expect(page.locator('.cdk-overlay-container .menu')).toBeVisible();
  yield 'acts';
  await page.locator('.cdk-overlay-container [data-testid="version-change-yank"]').click();
  await expect(page.locator('.quader-dialog textarea')).toHaveValue(/^security: /);
  yield 'dialog';
  await page.keyboard.press('Escape');
}

/**
 * Upload package on a local Hex repository (formats/hex.md R-HEX-011, R-HEX-023): the page with the act beside the mix hex.publish line,
 * the dialog with a tarball of mix hex.build chosen, and the result (the walk answers the deploy, so the seed's repository stays as it is).
 */
async function* hexUploadWalk(page: Page): AsyncGenerator<string> {
  const act = page.locator('quader-repository-items .files-actions > button');
  await expect(act).toBeVisible();
  await expect(page.locator('[data-testid="hex-publish"] quader-address-field')).toBeVisible();
  yield '';
  await act.click();
  const dialog = page.locator('quader-hex-upload-dialog');
  await expect(dialog.locator('.target')).toBeVisible();
  const full = `${hexUpload.name}-${hexUpload.version}`;
  await dialog.locator('input[type=file]').setInputFiles({ name: `${full}.tar`, mimeType: 'application/x-tar', buffer: hexUploadBytes() });
  yield 'upload';
  const deploy = `**/files/${otherProject}/${hexRepos.local}/**`;
  const tokenEnds = await answerUploadToken(page, `/files/${otherProject}/${hexRepos.local}/`);
  await page.route(deploy, (r) =>
    r.request().method() === 'PUT'
      ? answer<'Item'>(r, uploadedItem(new URL(`/api/v1/projects/${otherProject}/repositories/${hexRepos.local}/content/tarballs/${full}.tar`, r.request().url())), {
          status: 201,
        })
      : r.fallback(),
  );
  await dialog.locator('.dialog-actions .btn-confirm').click();
  await expect(dialog.locator('[data-testid="hex-upload-outcome"]')).toBeVisible();
  yield 'completed';
  await page.unroute(deploy);
  await tokenEnds();
  await page.keyboard.press('Escape');
}

/** A Hex release's files (formats/hex.md R-HEX-023, R-UI-283): the tarball's checksums opened, the outer and the inner one with their copy. */
async function* hexChecksums(page: Page): AsyncGenerator<string> {
  yield '';
  await page.locator('main quader-hash-details button.hash-button').first().click();
  await expect(page.locator('.hash-facts dt', { hasText: ui('hash.hex-inner', locale) })).toBeVisible();
  yield 'checksums';
}

/**
 * A Hex repository's settings (formats/hex.md R-HEX-006, R-UI-290): every section open, the signing key with the public_key file's
 * address; then the primary key's fingerprints, the one Mix prints among them.
 */
async function* hexSigningKey(page: Page): AsyncGenerator<string> {
  for await (const state of allSections(page)) yield state;
  await page.locator('main quader-repository-signing-keys th quader-hash-details button').first().click();
  await expect(page.locator('quader-detail-popover-panel')).toBeVisible();
  yield 'fingerprints';
}

/** The screen as it opens, without its other tabs, which another screen of the same view renders. */
async function* asOpened(): AsyncGenerator<string> {
  yield '';
}

/** The license file of a pub package's archive, opened under its name (formats/pub.md R-PUB-026). */
async function* pubLicense(page: Page): AsyncGenerator<string> {
  yield '';
  // walk-words: the license file's name in the seed's archive
  await page.locator('main quader-disclosure button', { hasText: 'LICENSE' }).click();
  await expect(page.locator('main quader-kept-text')).toBeVisible();
  yield 'license';
}

/**
 * Upload package on a local apk repository (formats/alpine.md R-APK-013, R-APK-022): the page with the act in the toolbar of its packages,
 * the dialog as it opens with the directory published last in its fields, the next release of acme-agent chosen, the refusal of a
 * directory that is full, and the result (the walk answers the upload token and the deploy, so the seed's repository
 * stays as it is).
 */
async function* apkUploadWalk(page: Page): AsyncGenerator<string> {
  const act = page.locator('quader-repository-items .files-actions > button');
  await expect(act).toBeVisible();
  yield '';
  await act.click();
  const dialog = page.locator('quader-apk-upload-dialog');
  await expect(dialog.locator('#apk-upload-arch')).not.toHaveValue('');
  yield 'open';
  const file = `${apkUpload.name}-${apkUpload.version}.apk`;
  await dialog.locator('#apk-upload-directory').fill(apkUpload.directory);
  await dialog.locator('#apk-upload-arch').fill(apkUpload.arch);
  await dialog.locator('input[type=file]').setInputFiles({ name: file, mimeType: 'application/vnd.apk', buffer: apkUploadBytes() });
  yield 'upload';
  const tokenEnds = await answerUploadToken(page, `/files/${otherProject}/${apkRepos.local}/`);
  const deploy = `**/files/${otherProject}/${apkRepos.local}/**`;
  const path = `${apkUpload.directory}/${apkUpload.arch}/${file}`;
  const directory = `${apkUpload.directory}/${apkUpload.arch}`;
  const limit = 64 * 2 ** 20 - 2 ** 16;
  const detail = `The directory ${directory} of this repository is full: its index APKINDEX.tar.gz would take ${limit + 212} bytes, more than the ${limit} Quader reads of one directory.`;
  await page.route(deploy, (r) =>
    r.request().method() === 'PUT'
      ? problem(r, { type: 'about:blank', title: 'apk directory is full', status: 409, code: 'apk_directory_full', detail, requestId: 'render', ...{ directory, list: 'v2', limit } })
      : r.fallback(),
  );
  await dialog.locator('.dialog-actions .btn-confirm').click();
  await expect(dialog.locator('quader-error-notice')).toBeVisible();
  yield 'refused';
  await page.unroute(deploy);
  await page.route(deploy, (r) =>
    r.request().method() === 'PUT'
      ? answer<'Item'>(r, uploadedItem(new URL(`/api/v1/projects/${otherProject}/repositories/${apkRepos.local}/content/${path}`, r.request().url())), {
          status: 201,
        })
      : r.fallback(),
  );
  await dialog.locator('.dialog-actions .btn-confirm').click();
  await expect(dialog.locator('[data-testid="apk-upload-outcome"]')).toBeVisible();
  yield 'completed';
  await page.unroute(deploy);
  await tokenEnds();
  await page.keyboard.press('Escape');
}

/**
 * Upload extension on a local VS Code extension repository (formats/vsx.md R-VSX-029, R-VSX-034): the page with the act in the toolbar of its
 * extensions and ovsx's publish line, the dialog as it opens, the refusal of a version the repository holds, and the next version published
 * (the walk answers the upload token and the publish, so the seed's repository stays as it is).
 */
async function* vsxUploadWalk(page: Page): AsyncGenerator<string> {
  const act = page.locator('quader-repository-items .files-actions > button');
  await expect(act).toBeVisible();
  await expect(page.locator('[data-testid="vsx-publish"] quader-address-field')).toBeVisible();
  yield '';
  await act.click();
  const dialog = page.locator('quader-vsx-upload-dialog');
  await expect(dialog.locator('.drop')).toBeVisible();
  yield 'open';
  const choose = (version: string) =>
    dialog.locator('input[type=file]').setInputFiles({ name: `${vsxOwn.extension}-${version}.vsix`, mimeType: 'application/octet-stream', buffer: vsxOwnFile(version) });
  const publish = `/api/vsx/${otherProject}/${vsxRepos.local}/api/-/publish`;
  const tokenEnds = await answerUploadToken(page, publish);
  const stored = { namespace: vsxExtension.namespace, name: vsxOwn.extension, version: vsxOwn.next, targetPlatform: 'universal' };
  let refuse = true;
  const refusal = { error: `Extension ${vsxOwn.name} ${vsxOwn.version} is already published.`, code: 'vsx_version_exists' };
  // answer-untyped: the format's own publish route answers in Open VSX's shape, which no schema of the API describes.
  await page.route(`**${publish}`, (r) => r.fulfill(refuse ? { status: 409, json: refusal } : { status: 201, json: stored }));
  await choose(vsxOwn.version);
  await dialog.locator('.dialog-actions .btn-confirm').click();
  await expect(dialog.locator('quader-error-notice')).toBeVisible();
  yield 'refused';
  refuse = false;
  await choose(vsxOwn.next);
  await dialog.locator('.dialog-actions .btn-confirm').click();
  await expect(dialog.locator('[data-testid="vsx-upload-outcome"]')).toBeVisible();
  yield 'completed';
  await page.unroute(`**${publish}`);
  await tokenEnds();
  await page.keyboard.press('Escape');
}

/**
 * Upload package on a local Conda repository (formats/conda.md R-CONDA-008, R-CONDA-022): the page with the act in the toolbar of its
 * packages, the dialog as it opens, a new build of acme-proj chosen with its subdir typed, the refusal of a package whose list is full,
 * and the result (the walk answers the upload token and the deploy, so the seed's repository stays as it is).
 */
async function* condaUploadWalk(page: Page): AsyncGenerator<string> {
  const act = page.locator('quader-repository-items .files-actions > button');
  await expect(act).toBeVisible();
  yield '';
  await act.click();
  const dialog = page.locator('quader-conda-upload-dialog');
  await expect(dialog.locator('#conda-upload-subdir')).toBeVisible();
  yield 'open';
  const file = `${condaUpload.name}-${condaUpload.version}-${condaUpload.build}.conda`;
  await dialog.locator('input[type=file]').setInputFiles({ name: file, mimeType: 'application/octet-stream', buffer: condaUploadBytes() });
  await dialog.locator('#conda-upload-subdir').fill(condaUpload.subdir);
  yield 'upload';
  const tokenEnds = await answerUploadToken(page, `/files/${otherProject}/${condaRepos.local}/`);
  const deploy = `**/files/${otherProject}/${condaRepos.local}/**`;
  const path = `${condaUpload.subdir}/${file}`;
  const detail = `${condaUpload.name} in ${condaUpload.subdir} of this repository is full: its shard would pass what Quader reads of one shard (64 MiB).`;
  await page.route(deploy, (r) =>
    r.request().method() === 'PUT'
      ? problem(r, { type: 'about:blank', title: 'Conda package is full', status: 409, code: 'conda_name_full', detail, requestId: 'render', ...{ name: condaUpload.name, subdir: condaUpload.subdir, limit: 64 * 2 ** 20 } })
      : r.fallback(),
  );
  await dialog.locator('.dialog-actions .btn-confirm').click();
  await expect(dialog.locator('quader-error-notice')).toBeVisible();
  yield 'refused';
  await page.unroute(deploy);
  await page.route(deploy, (r) =>
    r.request().method() === 'PUT'
      ? answer<'Item'>(r, uploadedItem(new URL(`/api/v1/projects/${otherProject}/repositories/${condaRepos.local}/content/${path}`, r.request().url())), {
          status: 201,
        })
      : r.fallback(),
  );
  await dialog.locator('.dialog-actions .btn-confirm').click();
  await expect(dialog.locator('[data-testid="conda-upload-outcome"]')).toBeVisible();
  yield 'completed';
  await page.unroute(deploy);
  await tokenEnds();
  await page.keyboard.press('Escape');
}

/**
 * Upload R package on a local CRAN repository (formats/cran.md R-CRAN-013, Q-CRAN-62): the page with the act in the toolbar of its
 * packages, the dialog as it opens, a source package read with its path proposed, a macOS binary with its build chosen, an R 4.6 binary
 * of Linux with its build typed, and the source package uploaded (the walk answers the upload token and the deploy, so the seed's
 * repository stays as it is).
 */
async function* cranUploadWalk(page: Page): AsyncGenerator<string> {
  const act = page.locator('quader-repository-items .files-actions > button');
  await expect(act).toBeVisible();
  yield '';
  await act.click();
  const dialog = page.locator('quader-cran-upload-dialog');
  await expect(dialog.locator('.drop')).toBeVisible();
  yield 'open';
  const file = dialog.locator('input[type=file]');
  const stem = `${cranUpload.name}_${cranUpload.version}`;
  await file.setInputFiles({ name: `${stem}.tgz`, mimeType: 'application/octet-stream', buffer: cranMacBytes() });
  await expect(dialog.locator('#cran-upload-build')).toHaveValue('sonoma-arm64');
  yield 'macos';
  await file.setInputFiles({ name: `${stem}_R_x86_64-pc-linux-gnu.tar.xz`, mimeType: 'application/octet-stream', buffer: cranLinuxBytes() });
  await expect(dialog.locator('#cran-upload-system')).toBeVisible();
  yield 'linux-open';
  await dialog.locator('#cran-upload-build').fill('noble-x86_64');
  await expect(dialog.locator('[data-testid="cran-upload-path"] code')).toBeVisible();
  yield 'linux';
  await file.setInputFiles({ name: `${stem}.tar.gz`, mimeType: 'application/gzip', buffer: cranSourceBytes() });
  await expect(dialog.locator('[data-testid="cran-upload-path"] code')).toHaveText(`src/contrib/${stem}.tar.gz`);
  yield 'source';
  const tokenEnds = await answerUploadToken(page, `/files/${otherProject}/${cranRepos.local}/`);
  const deploy = `**/files/${otherProject}/${cranRepos.local}/**`;
  const path = `src/contrib/${stem}.tar.gz`;
  await page.route(deploy, (r) =>
    r.request().method() === 'PUT'
      ? answer<'Item'>(r, uploadedItem(new URL(`/api/v1/projects/${otherProject}/repositories/${cranRepos.local}/content/${path}`, r.request().url())), {
          status: 201,
        })
      : r.fallback(),
  );
  await dialog.locator('.dialog-actions .btn-confirm').click();
  await expect(dialog.locator('[data-testid="cran-upload-outcome"]')).toBeVisible();
  yield 'completed';
  await page.unroute(deploy);
  await tokenEnds();
  await page.keyboard.press('Escape');
}

/**
 * Upload files of a Hugging Face repository (formats/huggingface.md R-HF-037, R-HF-049): the seed's local model repository (models.ts
 * localModel), whose toolbar offers Upload files; the dialog with Model chosen, a model's ID, the branch main in its field and three files
 * chosen; the same with Dataset chosen and a dataset's ID; and the model's commit named by its branch (the walk answers the upload token
 * and the format's calls, so the seed's repository stays as it is).
 */
async function* hfUpload(page: Page): AsyncGenerator<string> {
  const act = page.locator('quader-repository-items .files-actions button');
  if ((await act.count()) === 0) return;
  yield '';
  await act.click();
  const dialog = page.locator('quader-huggingface-upload-dialog');
  await expect(dialog.locator('.target')).toBeVisible();
  await dialog.locator('#hf-upload-model').fill('acme/support-chat-1b');
  const modelFiles = [
    { name: 'config.json', mimeType: 'application/json', buffer: Buffer.from('{"model_type":"llama","hidden_size":2048}\n') },
    { name: 'README.md', mimeType: 'text/markdown', buffer: Buffer.from('# Support chat 1B\n') },
    { name: 'tokenizer.json', mimeType: 'application/json', buffer: Buffer.from('{"version":"1.0"}\n') },
  ];
  await dialog.locator('[data-testid="hf-upload-chooser"]').setInputFiles(modelFiles);
  yield 'upload';
  const kind = dialog.locator('[data-testid="hf-upload-kind"] button');
  await kind.nth(1).click();
  await dialog.locator('#hf-upload-model').fill('acme/support-tickets');
  await dialog.locator('[data-testid="hf-upload-chooser"]').setInputFiles([
    { name: 'README.md', mimeType: 'text/markdown', buffer: Buffer.from('# Support tickets\n') },
    { name: 'train.csv', mimeType: 'text/csv', buffer: Buffer.from('text,team\nWhere is my parcel?,delivery\n') },
    { name: 'test.csv', mimeType: 'text/csv', buffer: Buffer.from('text,team\nI was charged twice.,billing\n') },
  ]);
  await expect(kind.nth(1)).toHaveAttribute('aria-pressed', 'true');
  yield 'dataset';
  await kind.nth(0).click();
  await dialog.locator('#hf-upload-model').fill('acme/support-chat-1b');
  await dialog.locator('[data-testid="hf-upload-chooser"]').setInputFiles(modelFiles);
  const protocol = `**/api/huggingface/${otherProject}/${localModel.key}/**`;
  const tokenEnds = await answerUploadToken(page, `/api/huggingface/${otherProject}/${localModel.key}/`);
  await page.route(protocol, (r) => {
    const path = new URL(r.request().url()).pathname;
    const asked = path.includes('/preupload/') ? (r.request().postDataJSON() as { files: { path: string }[] }).files : null;
    const body = asked
      ? { files: asked.map((f) => ({ path: f.path, uploadMode: 'regular', shouldIgnore: false })) }
      : path.includes('/commit/')
        ? { commitUrl: 'https://quader.example/', commitOid: '7d3e1f0a9b8c2d4e6f8a0b1c3d5e7f9a1b2c3d4e' }
        : { url: 'https://quader.example/' };
    // answer-untyped: the format's own write routes answer in the Hub's shape, which no schema of the API describes.
    return r.fulfill({ json: body });
  });
  await dialog.locator('.dialog-actions .btn-confirm').click();
  await expect(dialog.locator('[data-testid="hf-upload-outcome"]')).toBeVisible();
  yield 'completed';
  await page.keyboard.press('Escape');
  await page.unroute(protocol);
  await tokenEnds();
}

/**
 * Deleting an image a remote in mode mirror stored (R-REPO-050): the question says the mirror's next pass fetches it again and links to
 * the mirror's settings, which open on the section Mirror. The render stack runs no pass, so the repository is answered in the browser as
 * a stored mirror, its settings and its status (between two passes) as the server answers them for one. By places: the German pass walks
 * it.
 */
async function* mirrorDelete(page: Page): AsyncGenerator<string> {
  const repo = `**/api/v1/projects/${otherProject}/repositories/${remoteCache.key}`;
  await page.route(`${repo}/mirror`, (route) => answer<'MirrorStatus'>(route, scheduledStatus));
  // A bounded mirror of the image's names, as a stored one is: its packages, a storage limit and the tags it mirrors (R-OCI-026).
  await page.route(repo, (route) =>
    amend<'Repository'>(route, (r) => ({
      ...mirrored(r, { include: ['tools/*'], maxBytes: 10_737_418_240 }),
      ...(r.oci ? { oci: { ...r.oci, mirror: formatMirror.oci } } : {}),
    })),
  );
  await page.reload();
  await page.locator('main').getByRole('button', { name: ui('files.folder-actions', locale) }).click();
  await page.getByRole('menuitem', { name: ui('files.delete-folder', locale) }).click();
  const link = page.locator('quader-confirm-dialog a');
  await expect(link).toBeVisible();
  yield 'delete-asked';
  await link.click();
  await expect(page.locator('main quader-disclosure#mirror quader-mirror-settings')).toBeVisible();
  await page.evaluate(() => Promise.all(document.getAnimations().map((a) => a.finished.catch(() => undefined))));
  yield 'mirror-settings';
  await page.unrouteAll({ behavior: 'ignoreErrors' });
}

/**
 * A local model's commits with a long summary (formats/huggingface.md R-HF-037): the commit named by its summary carries a title of
 * a hundred characters, answered in the browser, and its time stays whole after it (the row wraps the summary, never the time).
 */
async function* hfLongSummary(page: Page): AsyncGenerator<string> {
  const summary = 'Retrain the intent classifier on the support chats of the third quarter, with the new labels for billing disputes';
  await page.route('**/api/v1/packages/*/versions?*', (route) =>
    amend<'PackageVersionList'>(route, (body) => ({ ...body, items: body.items.map((v) => (v.commitSummary ? { ...v, commitSummary: summary } : v)) })),
  );
  await page.reload();
  await expect(page.locator(`main ${versionList} tbody .version-cell a time`).first()).toBeVisible();
  yield '';
  await page.unrouteAll({ behavior: 'ignoreErrors' });
}

/**
 * A local model's page (formats/huggingface.md R-HF-037, models.ts seedLocalModel): its commits, each named by the branches and tags that
 * name it now, the create's commit no name names by its summary; then the commit main and v1.0 name, and the one named by its summary.
 * By the names the seed wrote, which are the same in German.
 */
async function* hfLocalCommits(page: Page): AsyncGenerator<string> {
  const rows = page.locator(`main ${versionList} tbody tr`);
  await expect(rows).toHaveCount(3);
  yield '';
  for (const [name, state] of [
    [localModel.tag, 'named'],
    ['initial commit', 'summary'],
  ] as const) {
    await page.goto(pkg(O, hfLocal));
    await rows.locator('.version-cell a', { hasText: name }).first().click();
    await expect(page).toHaveURL(/@[0-9a-f]{40}/);
    await expect(page.locator('main h1')).toBeVisible();
    yield state;
  }
}

/**
 * Upload package on a local Maven repository (formats/maven.md R-MVN-006, Q-MVN-50): the page with the act in the toolbar of its
 * packages, the dialog with a project's `pom.xml` (its group from its parent), the JAR, the sources and a checksum file chosen and each
 * file's path shown, the outcome of each (the walk answers the deploys, so the seed's repository stays as it is), and a POM without a group
 * refused with the reason.
 */
async function* mavenUpload(page: Page): AsyncGenerator<string> {
  const act = page.locator('quader-repository-items .files-actions button');
  if ((await act.count()) === 0) return;
  yield '';
  await act.click();
  const dialog = page.locator('quader-maven-upload-dialog');
  await expect(dialog.locator('.target')).toBeVisible();
  const [group, artifact] = mavenArtifact.name.split(':') as [string, string];
  const version = '4.4.0';
  const pom = (parent: string) =>
    Buffer.from(`<project xmlns="http://maven.apache.org/POM/4.0.0">${parent}<artifactId>${artifact}</artifactId><version>${version}</version></project>`);
  const jar = (name: string, size: number) => ({ name, mimeType: 'application/java-archive', buffer: Buffer.alloc(size, 1) });
  await dialog.locator('input[type=file]').setInputFiles([
    { name: 'pom.xml', mimeType: 'application/xml', buffer: pom(`<parent><groupId>${group}</groupId><artifactId>platform-parent</artifactId><version>12</version></parent>`) },
    jar(`${artifact}-${version}.jar`, 48_213),
    jar(`${artifact}-${version}-sources.jar`, 21_904),
    { name: `${artifact}-${version}.jar.sha1`, mimeType: 'text/plain', buffer: Buffer.from('0'.repeat(40)) },
  ]);
  await expect(dialog.locator('[data-testid="maven-upload-coordinates"]')).toBeVisible();
  yield 'upload';
  const deploy = `**/files/${otherProject}/${mavenRepos.local}/**`;
  const tokenEnds = await answerUploadToken(page, `/files/${otherProject}/${mavenRepos.local}/`);
  const files = `/files/${otherProject}/${mavenRepos.local}/`;
  await page.route(deploy, (r) => {
    const url = new URL(r.request().url());
    const path = url.pathname.slice(url.pathname.indexOf(files) + files.length);
    return r.request().method() === 'PUT'
      ? answer<'Item'>(r, uploadedItem(new URL(`/api/v1/projects/${otherProject}/repositories/${mavenRepos.local}/content/${path}`, url)), { status: 201 })
      : r.fallback();
  });
  await dialog.locator('.dialog-actions .btn-confirm').click();
  await expect(dialog.locator('a.btn-confirm')).toBeVisible();
  yield 'completed';
  await page.unroute(deploy);
  await tokenEnds();
  await page.keyboard.press('Escape');
  await expect(dialog).toBeHidden();
  await act.click();
  await dialog.locator('input[type=file]').setInputFiles([
    { name: 'pom.xml', mimeType: 'application/xml', buffer: pom('') },
    jar(`${artifact}-${version}.jar`, 48_213),
  ]);
  await expect(dialog.locator('[data-testid="maven-upload-refusal"]')).toBeVisible();
  yield 'refused';
  await page.keyboard.press('Escape');
}

/**
 * A Go module version the remote checked against the checksum database (formats/go.md R-GO-012, R-GO-019): the seed's remote keeps the
 * team's modules from the public database, so its version is `Not checked`; the version's read is answered in the browser with the state
 * `Verified by sum.golang.org`, as a module of a public path stands.
 */
async function* goVerified(page: Page): AsyncGenerator<string> {
  const details = `**/api/v1/packages/*/versions/${goModule.version}`;
  await page.route(details, (route) => amend<'PackageVersion'>(route, (body) => ({ ...body, metadata: { ...body.metadata, checksumDatabase: { state: 'verified', name: 'sum.golang.org' } } })));
  await page.reload();
  await expect(page.locator('main [data-testid="go-sumdb"]')).toBeVisible();
  yield '';
  await page.unroute(details);
}

/**
 * The endpoints, then with one more that the Helm configuration no longer names while its rules are kept: the profile configures no
 * further endpoint, so the list is answered in the browser.
 */
async function* endpointNoLongerConfigured(page: Page): AsyncGenerator<string> {
  yield '';
  const read = (url: URL): boolean => url.pathname === '/api/v1/endpoints';
  await page.route(read, (route) =>
    amend<'EndpointList'>(route, (body) => ({
      ...body,
      items: [...body.items, { ...body.items[0]!, name: 'partners', inert: true, configuration: null, ruleCount: 3, enabledRuleCount: 2 }],
    })),
  );
  await page.reload();
  await expect(page.locator('main tbody tr', { hasText: 'partners' }).locator('td[colspan]')).toBeVisible();
  yield 'not-configured';
  await page.unroute(read);
}

/**
 * An endpoint's page, then its Helm configuration open with an answer whose `ui_base_url` is `""` (endpoints.md Q-EP-114): the profile
 * configures no further endpoint, so the endpoint's read is answered in the browser with `uiBaseUrl: null`. The configuration with an
 * address is admin-endpoint-sections'.
 */
async function* endpointWithoutPageLinks(page: Page): AsyncGenerator<string> {
  yield '';
  const read = '**/api/v1/endpoints/default';
  await page.route(read, (route) =>
    amend<'Endpoint'>(route, (body) => ({ ...body, configuration: body.configuration && { ...body.configuration, uiBaseUrl: null } })),
  );
  await page.reload();
  const toggle = page.locator('main quader-disclosure .toggle').first();
  await toggle.click();
  await expect(toggle).toHaveAttribute('aria-expanded', 'true');
  await page.evaluate(() => Promise.all(document.getAnimations().map((a) => a.finished.catch(() => undefined))));
  await expect(page.locator('main input[name="uiBaseUrl"]')).toHaveValue(ui('ep.ui-base-url.none', locale));
  yield 'no-page-links';
  await page.unroute(read);
  yield* endpointWithClientCertificates(page);
}

/**
 * The Helm configuration open with the most DNS names of client certificates an endpoint may admit, 20 (Q-EP-79180): the profile's
 * listener asks for none, as admin-endpoint-sections shows, so the read is answered in the browser.
 */
async function* endpointWithClientCertificates(page: Page): AsyncGenerator<string> {
  const read = '**/api/v1/endpoints/default';
  const dnsNames = Array.from({ length: 20 }, (_, i) => `build-${String(i + 1).padStart(2, '0')}.${['berlin', 'hamburg', 'munich', 'cologne'][i % 4]}.devices.example.com`);
  dnsNames[0] = '*.release-engineering.platform-infrastructure.internal.devices.example.com';
  await page.route(read, (route) =>
    amend<'Endpoint'>(route, (body) => ({
      ...body,
      configuration: body.configuration && { ...body.configuration, clientCertificates: { required: true, dnsNames, revocationList: true } },
    })),
  );
  await page.reload();
  const toggle = page.locator('main quader-disclosure .toggle').first();
  await toggle.click();
  await expect(toggle).toHaveAttribute('aria-expanded', 'true');
  await page.evaluate(() => Promise.all(document.getAnimations().map((a) => a.finished.catch(() => undefined))));
  await expect(page.locator('main textarea[name="clientDnsNames"]')).toHaveValue(dnsNames.join('\n'));
  yield 'client-certificates';
  await page.unroute(read);
}

/** A detached armored signature as `gpg --armor --detach-sign` writes one: the walks answer its post, so its bytes are never checked. */
const renderSignature = Buffer.from(
  '-----BEGIN PGP SIGNATURE-----\n\niHUEABYKAB0WIQQLXR86nC5Nb4obPF1+nwCitMbYDgUCaU1rAAAKCRB+nwCitMbYDgkA\n=Jt0x\n-----END PGP SIGNATURE-----\n',
);

/**
 * Upload collection into a repository whose signature gate is on (R-ANS-061, Q-ANS-145): the dialog with an archive chosen and the gate's
 * sentence, then a signature chosen, then the completed import with its signature added. The repository's document is the profile's,
 * its gate switched on in the browser; the publish and the signature's post are answered by the walk.
 */
async function* collectionUploadGated(page: Page): AsyncGenerator<string> {
  const doc = '**/api/v1/projects/*/repositories/collections';
  await changeAnswer<'Repository'>(page, doc, (b) => ({ ...b, ...('signatureGate' in b ? { signatureGate: true } : { signatures: { fetch: true, onlyVerified: true, anchors: [] } }) }));
  const act = page.locator('quader-repository-items .files-actions button');
  if ((await act.count()) === 0) return;
  await act.click();
  const dialog = page.locator('quader-ansible-upload-dialog');
  await expect(dialog.locator('.target')).toBeVisible();
  await dialog.locator('input[type=file]').first().setInputFiles({ name: 'acme-platform_kubernetes_infrastructure-2.4.0-rc.3.tar.gz', mimeType: 'application/gzip', buffer: Buffer.alloc(2048) });
  await expect(dialog.locator('[data-testid="ansible-upload-gate-note"]')).toBeVisible();
  yield '';
  await dialog.locator('[data-testid="ansible-upload-signature-input"]').setInputFiles({
    name: 'acme-platform_kubernetes_infrastructure-2.4.0-rc.3.tar.gz.asc',
    mimeType: 'application/pgp-signature',
    buffer: renderSignature,
  });
  yield 'signature';
  const at = '2026-11-26T09:41:07Z';
  const id = '6f1c0000-0000-4000-8000-0000000000a2';
  const publish = '**/api/ansible/*/*/v3/artifacts/collections/';
  const tasks = '**/api/v1/projects/*/repositories/*/ansible/imports/*';
  const sign = '**/api/v1/projects/*/repositories/*/ansible/collections/*/versions/*/signatures';
  const tokenEnds = await answerUploadToken(page, '/api/ansible/platform/collections/v3/artifacts/collections/');
  // answer-untyped: the Galaxy client's own publish route answers in Galaxy's shape, which no schema of the API describes.
  await page.route(publish, (r) => r.fulfill({ status: 202, json: { task: `https://quader.example/api/ansible/platform/collections/v3/imports/collections/${id}/` } }));
  await page.route(tasks, (r) =>
    answer<'AnsibleImportTask'>(r, {
      id,
      state: 'completed',
      namespace: 'acme',
      name: 'platform_kubernetes_infrastructure',
      version: '2.4.0-rc.3',
      createdAt: at,
      finishedAt: at,
      createdBy: null,
      error: null,
      messages: [{ level: 'INFO', message: 'Collection acme.platform_kubernetes_infrastructure 2.4.0-rc.3 stored (sha256 d3499c41a2b7…)', time: at }],
    }),
  );
  await page.route(sign, (r) => answer<'AnsibleSignature'>(r, { fingerprint: '0b5d1f3a9c2e4d6f8a1b3c5d7e9f0a2b4c6d8e0f', signature: renderSignature.toString() }, { status: 201 }));
  await dialog.locator('.dialog-actions .btn-confirm').click();
  await expect(dialog.locator('[data-testid="ansible-upload-signed"]')).toBeVisible();
  yield 'completed';
  await page.keyboard.press('Escape');
  for (const u of [publish, tasks, sign, doc]) await page.unroute(u);
  await tokenEnds();
}

/**
 * A collection's version its repository's gate refuses for want of a signature (R-SIG-074, Q-ANS-145): the banner with **Add signature**
 * for a reader who may publish there, its dialog with a signature file chosen, and the server's refusal of a signature of other content
 * with every fact of the answer (R-UI-216). The member `refused` is the profile's answer changed in the browser; the post is the walk's.
 */
async function* signatureAddWalk(page: Page): AsyncGenerator<string> {
  const details = `**/api/v1/packages/*/versions/${ansiblePackage.versions[1]}`;
  const refused: Schema<'SignatureStatus'> = { state: 'none', stale: false, refused: true, refusedReason: 'missing' };
  await reloadWith<'PackageVersion'>(page, details, (b) => ({ ...b, signatures: refused, files: b.files.map((f) => ({ ...f, signatures: refused })) }));
  await expect(page.locator('main [data-testid="signature-banner"]').first()).toBeVisible();
  yield '';
  const add = page.locator('main [data-testid="signature-add"]');
  if ((await add.count()) === 0) return;
  await add.first().click();
  const dialog = page.locator('quader-signature-add-dialog');
  await expect(dialog).toBeVisible();
  await dialog.locator('input[type=file]').setInputFiles({ name: 'MANIFEST.json.asc', mimeType: 'application/pgp-signature', buffer: renderSignature });
  yield 'dialog';
  const sign = '**/api/v1/projects/*/repositories/*/ansible/collections/*/versions/*/signatures';
  await page.route(sign, (r) =>
    problem(
      r,
      { type: 'about:blank', title: 'Signature invalid', status: 422, code: 'signature_invalid', detail: "The signature does not sign the version's MANIFEST.json." },
      { headers: { 'X-Request-Id': '7f3c9a2e5b8d4f1a6c0e9b3d7a5f2c90' } },
    ),
  );
  await dialog.locator('.dialog-actions .btn-confirm').click();
  await expect(dialog.locator('quader-error-notice')).toBeVisible();
  yield 'refused';
  await page.unroute(sign);
  await page.keyboard.press('Escape');
}

/**
 * A collection's version a gated virtual repository refuses for want of a signature, its local member's gate off (R-SIG-074, Q-ANS-145): the
 * tab **Signatures** with the virtual repository's gate and **Add signature** under it for a reader who may publish through it, and its
 * dialog with a signature file chosen. The report is the profile's answer with the virtual repository's entry made gated in the browser.
 */
async function* signatureAddVirtualWalk(page: Page): AsyncGenerator<string> {
  const report = `**/api/v1/packages/*/versions/${ansiblePackage.versions[1]}/signatures`;
  await page.unroute(report);
  await page.route(report, (route) =>
    amend<'SignatureVersionReport'>(route, (body) => {
      const local = body.repositories.find((r) => r.class === 'local') ?? body.repositories[0];
      if (!local) return body;
      const virtual = body.repositories.find((r) => r.class === 'virtual') ?? {
        ...local,
        repository: `${otherProject}/ansible`,
        class: 'virtual',
        members: [local.repository],
      };
      const gated = { ...virtual, gate: gateView('refused') };
      return { ...body, repositories: [local, gated] };
    }),
  );
  await page.reload();
  await page.waitForLoadState('networkidle');
  await expect(page.locator('main [data-testid="gate-refused"]')).toBeVisible();
  yield '';
  const add = page.locator('main [data-testid="gate-refused"] [data-testid="signature-add"]');
  if ((await add.count()) === 0) return;
  await add.first().click();
  const dialog = page.locator('quader-signature-add-dialog');
  await expect(dialog).toBeVisible();
  await dialog.locator('input[type=file]').setInputFiles({ name: 'MANIFEST.json.asc', mimeType: 'application/pgp-signature', buffer: renderSignature });
  yield 'dialog';
  await page.keyboard.press('Escape');
  await page.unroute(report);
}

async function* collectionUpload(page: Page): AsyncGenerator<string> {
  const act = page.locator('quader-repository-items .files-actions button');
  if ((await act.count()) === 0) return;
  yield '';
  await act.click();
  const dialog = page.locator('quader-ansible-upload-dialog');
  await expect(dialog.locator('.target')).toBeVisible();
  await dialog.locator('input[type=file]').setInputFiles({
    name: 'acme-platform_kubernetes_infrastructure-2.4.0-rc.3.tar.gz',
    mimeType: 'application/gzip',
    buffer: Buffer.alloc(2048),
  });
  yield 'upload';
  const at = '2026-11-26T09:41:07Z';
  const id = '6f1c0000-0000-4000-8000-0000000000a1';
  const task: Schema<'AnsibleImportTask'> = {
    id,
    state: 'completed',
    namespace: 'acme',
    name: 'platform_kubernetes_infrastructure',
    version: '2.4.0-rc.3',
    createdAt: at,
    finishedAt: at,
    createdBy: null,
    error: null,
    messages: [
      { level: 'INFO', message: 'Collection acme.platform_kubernetes_infrastructure 2.4.0-rc.3 stored (sha256 d3499c41a2b7…)', time: at },
      { level: 'WARNING', message: 'No changelog found: the collection has none of changelogs/changelog.yaml, CHANGELOG.md or CHANGELOG.rst, at its root or in docs/.', time: at },
      { level: 'WARNING', message: 'No licence named: collection_info has neither license nor license_file.', time: at },
    ],
  };
  // The three calls of the upload (R-ANS-061): the upload token, the client's publish route with it, and the task.
  const tokenEnds = await answerUploadToken(page, '/api/ansible/platform/collections/v3/artifacts/collections/');
  const publish = '**/api/ansible/*/*/v3/artifacts/collections/';
  const tasks = '**/api/v1/projects/*/repositories/*/ansible/imports/*';
  // answer-untyped: the Galaxy client's own publish route answers in Galaxy's shape, which no schema of the API describes.
  await page.route(publish, (r) => r.fulfill({ status: 202, json: { task: `https://quader.example/api/ansible/platform/collections/v3/imports/collections/${id}/` } }));
  await page.route(tasks, (r) => answer<'AnsibleImportTask'>(r, task));
  await dialog.locator('.dialog-actions .btn-confirm').click();
  await expect(dialog.locator('[data-testid="ansible-upload-outcome"]')).toBeVisible();
  yield 'completed';
  await page.unroute(publish);
  await page.keyboard.press('Escape');
  await expect(dialog).toBeHidden();
  await page.route(publish, (r) =>
    // answer-untyped: the Galaxy client's own publish route refuses in Galaxy's shape of errors, which no schema of the API describes.
    r.fulfill({
      status: 409,
      headers: { 'X-Request-Id': '7f3c9a2e5b8d4f1a6c0e9b3d7a5f2c8e' },
      json: { errors: [{ status: '409', code: 'version_exists', title: 'Conflict.', detail: 'acme.platform 1.2.0 is stored with other bytes; publish the changed collection under a new version.' }] },
    }),
  );
  await act.click();
  await dialog.locator('input[type=file]').setInputFiles({ name: 'acme-platform-1.2.0.tar.gz', mimeType: 'application/gzip', buffer: Buffer.alloc(1024) });
  await dialog.locator('.dialog-actions .btn-confirm').click();
  await expect(dialog.locator('quader-error-notice')).toBeVisible();
  yield 'refused';
  await page.unroute(publish);
  await page.unroute(tasks);
  await tokenEnds();
}

/**
 * The operations of a folder as its Owner uses them (R-UI-011, R-UI-012): the folder, the upload dialog with a file chosen and
 * then uploaded (the upload is answered by the walk, so the seed's folder stays as it is), New folder with a name typed, the
 * folder's menu, and the confirmation of Delete folder from it, cancelled.
 */
/** The item a deploy of the upload dialog answers (R-UI-011): the walk answers it, so the seed's folder stays as it is. */
function uploadedItem(url: URL): Schema<'Item'> {
  const [, project = '', key = '', path = ''] = /^\/api\/v1\/projects\/([^/]+)\/repositories\/([^/]+)\/content\/(.+)$/.exec(url.pathname) ?? [];
  const stamp = { at: new Date().toISOString(), by: 'priya' };
  return {
    repository: `${project}/${key}`,
    path: decodeURIComponent(path),
    kind: 'file',
    created: stamp,
    modified: stamp,
    updatedAt: stamp.at,
    package: null,
    upstreamUrl: null,
    itemUrl: `${url.origin}/api/v1/projects/${project}/repositories/${key}/items?path=${path}`,
  };
}

async function* folderOperations(page: Page): AsyncGenerator<string> {
  yield '';
  if ((await page.getByRole('button', { name: ui('files.upload', locale) }).count()) === 0) return;
  await page.getByRole('button', { name: ui('files.upload', locale) }).click();
  const dialog = page.getByRole('dialog');
  await expect(dialog.getByRole('heading', { name: ui('upload.title', locale) })).toBeVisible();
  await dialog.locator('input[type=file]').setInputFiles({
    name: 'design-system-2.5.0-release-notes-for-the-customer-portal-frontend.md',
    mimeType: 'text/markdown',
    buffer: Buffer.from('# Design system 2.5.0\n'),
  });
  yield 'upload';
  await page.route('**/api/v1/projects/*/repositories/*/content/**', (route) =>
    route.request().method() === 'PUT' ? answer<'Item'>(route, uploadedItem(new URL(route.request().url())), { status: 201 }) : route.fallback(),
  );
  await dialog.getByRole('button', { name: ui('files.upload-verb', locale), exact: true }).click();
  await expect(dialog.getByText(ui('upload.state.done', locale), { exact: true })).toBeVisible();
  yield 'uploaded';
  await page.unroute('**/api/v1/projects/*/repositories/*/content/**');
  await dialog.getByRole('button', { name: ui('upload.close', locale) }).click();
  await page.getByRole('button', { name: ui('files.new-folder', locale) }).click();
  await page.getByLabel(ui('folder.name', locale)).fill('2026/q4-hotfixes');
  yield 'new-folder';
  await page.getByRole('dialog').getByRole('button', { name: ui('folder.cancel', locale) }).click();
  await page.getByRole('button', { name: ui('files.folder-actions', locale) }).click();
  await expect(page.getByRole('menuitem', { name: ui('files.delete-folder', locale) })).toBeVisible();
  yield 'folder-menu';
  await page.getByRole('menuitem', { name: ui('files.delete-folder', locale) }).click();
  await expect(page.getByRole('dialog')).toContainText('releases/design-system/2.5.0');
  yield 'delete-folder';
  await page.getByRole('dialog').getByRole('button', { name: ui('confirm.cancel', locale) }).click();
}

/** A deep path as it opens, then, where it is narrow, with the folders in between opened from their menu (Q-UI-521). */
async function* deepPath(page: Page): AsyncGenerator<string> {
  yield '';
  const more = page.getByRole('button', { name: ui('files.trail.between', locale) });
  if (!(await more.isVisible())) return;
  await more.click();
  await expect(page.getByRole('menu')).toBeVisible();
  yield 'folders';
}

/** A file's page, then its Details opened, then, for whoever may delete it, the confirmation of Delete, cancelled. */
/** An entry of a collection's documentation, as it opens; the other tabs of the version are the screen package-version-ansible's. */
async function* docEntry(page: Page): AsyncGenerator<string> {
  await expect(page.locator('quader-ansible-doc-entry .doc-title')).toBeVisible();
  yield '';
}

/** A note of what Quader could not read (R-ANS-052), as it opens, then with its Technical details unfolded. */
async function* unreadNote(page: Page): AsyncGenerator<string> {
  const note = page.getByTestId('unread-note');
  await expect(note).toBeVisible();
  yield '';
  await note.locator('quader-technical-details button').click();
  await expect(note.getByTestId('unread-files')).toBeVisible();
  yield 'details';
}

/**
 * A version with files a remote stored and could not read (storage.md Q-STOR-2210): its answer with the code at the files `codes` names by
 * their place, and without the README and the dependencies such a file leaves out. The seed's upstream serves no damaged file.
 */
function versionUnread(version: string, codes: Readonly<Record<number, string>>): (page: Page) => AsyncGenerator<string> {
  return async function* (page) {
    await reloadWith<'PackageVersion'>(page, `**/api/v1/packages/*/versions/${version}`, (b) => ({
      ...b,
      hasReadme: false,
      metadata: {},
      files: b.files.map((f, i) => ({ ...f, unread: codes[i] })),
    }));
    yield* unreadNote(page);
  };
}

/** An entry opened at the anchor of a suboption: the row marked and in view below the page's head (R-ANS-048). */
async function* docAnchor(page: Page): AsyncGenerator<string> {
  await expect(page.locator('tr.is-target')).toBeInViewport();
  yield '';
}

/** A collection's changelog as it opens: its head and the first version (R-ANS-053). */
async function* docChangelog(page: Page): AsyncGenerator<string> {
  await expect(page.getByTestId('docs-changelog')).toBeVisible();
  await expect(page.locator('quader-ansible-docs .readme h2').first()).toBeVisible();
  yield '';
}

/**
 * A version whose documentation is none, as a remote with the fetch of the documentation off holds one (R-UI-060): the tab shows
 * the version's README and then the changelog its archive holds, without a tree. The profile's version has documentation, so the
 * announcement and the tree are its answers with the state none in the browser; the README and the changelog are the server's.
 */
async function* docNoneChangelog(page: Page): AsyncGenerator<string> {
  const version = ansibleNotesPackage.versions[0];
  await changeAnswer<'PackageDocTree'>(page, `**/api/v1/packages/*/versions/${version}/docs`, (b) => ({ state: 'none', repository: b['repository'], changelog: b['changelog'] }));
  await reloadWith<'PackageVersion'>(page, `**/api/v1/packages/*/versions/${version}`, (b) => ({
    ...b,
    metadata: { ...(b['metadata'] as Record<string, unknown>), docs: { state: 'none', changelog: true } },
  }));
  await expect(page.locator('[data-testid="docs-none"] [data-testid="docs-changelog"]')).toBeVisible();
  await expect(page.locator('[data-testid="docs-none"] .none-changelog .readme h1').first()).toBeVisible();
  yield '';
}

/**
 * A version two repositories hold whose changelog another one keeps than the one its documentation is of (R-UI-060): the entry **Changelog**
 * opens it and its head names that repository. The profile holds the collection once, so the second repository is the browser's, and its
 * changelog is the first one's.
 */
async function* docChangelogOfAnother(page: Page): AsyncGenerator<string> {
  const at = `**/api/v1/packages/*/versions/${ansibleNotesPackage.versions[0]}`;
  await page.route((url) => url.pathname.endsWith(`/versions/${ansibleNotesPackage.versions[0]}/docs/files/changelog`), async (route) => {
    const url = new URL(route.request().url());
    url.searchParams.delete('repository');
    return route.fulfill({ response: await route.fetch({ url: url.toString() }) });
  });
  await changeAnswer<'PackageVersion'>(page, at, (b) => {
    const held = b.repositories[0];
    return held ? { ...b, repositories: [held, { ...held, key: 'galaxy', class: 'remote' as const, arrivedBy: 'fetch' as const }] } : b;
  });
  await reloadWith<'PackageDocTree'>(page, `${at}/docs`, (b) => ({
    ...b,
    changelog: b.changelog && { ...b.changelog, repository: `${(b.repository ?? '').split('/')[0]}/galaxy` },
  }));
  await expect(page.locator('quader-ansible-docs a[data-doc]').first()).toBeVisible();
  yield '';
  await page.locator('quader-ansible-docs a[data-doc="file/changelog"]').click();
  await expect(page.getByTestId('docs-changelog-repository')).toBeVisible();
  yield 'opened';
  await page.unrouteAll({ behavior: 'ignoreErrors' });
}

async function* fileView(page: Page): AsyncGenerator<string> {
  yield '';
  await page.getByRole('button', { name: /^Details/ }).click();
  await expect(page.getByText(ui('files.stats.hint', locale))).toBeVisible();
  yield 'details';
  const remove = page.locator('.file-actions').getByRole('button', { name: ui('files.delete', locale) });
  if ((await remove.count()) === 0) return;
  await remove.click();
  await expect(page.getByRole('dialog')).toContainText('README.md');
  yield 'delete';
  await page.getByRole('dialog').getByRole('button', { name: ui('confirm.cancel', locale) }).click();
}

/** A version's details of the ClamAV definitions with the fold of the archive's checksums open (R-UI-194). */
async function openChecksums(page: Page): Promise<void> {
  await page.getByRole('button', { name: opening(ui('clamav.checksums', locale)) }).click();
  await expect(page.getByText(ui('clamav.fact.computed-md5', locale))).toBeVisible();
}

/** The file of `upstream/clamav` the file page of a system repository shows: a signature database as the task stores it. */
const systemFile = 'main/63/main.cvd';

/**
 * The page of a file of a system repository (R-UI-193, Q-UI-898, Q-UI-899): no Download, no download address and no download with
 * curl, one sentence in the address's place; as it opens and with Details open. The profile runs no malware scanning, so
 * `clamav` holds nothing: the item and its statistics are the answers the server gives for a stored version, routed in the
 * browser; the repository, the session's checks and everything else are the server's.
 */
async function* systemFileView(page: Page): AsyncGenerator<string> {
  const base = '**/api/v1/projects/upstream/repositories/clamav';
  // Relative to the render's clock: the page says how long ago, and a fixed date grew from "3 days ago" to months with the calendar.
  const at = new Date(Date.now() - 3 * 86_400_000).toISOString().replace(/\.\d{3}Z$/, 'Z');
  const item: Schema<'Item'> = {
    repository: 'upstream/clamav',
    path: systemFile,
    kind: 'file',
    size: 170_479_789,
    mediaType: 'application/octet-stream',
    created: { at, by: 'system:malware-database' },
    modified: { at, by: 'system:malware-database' },
    updatedAt: at,
    digests: {
      sha256: '6f1c0d7d9a9b3c1e5a0f7e2d4b8c9a1e3f5d7b9c1a3e5f7d9b1c3e5a7f9d1b3c',
      sha512: '9e1b'.repeat(32),
      sha1: '3a5c7e9b1d3f5a7c9e1b3d5f7a9c1e3b5d7f9a1c',
      md5: '7c9e1b3d5f7a9c1e3b5d7f9a1c3e5b7d',
    },
    contentStatus: 'ok',
    package: null,
    upstreamUrl: null,
    downloadUrl: `https://localhost:4200/files/upstream/clamav/${systemFile}`,
    contentUrl: `/api/v1/projects/upstream/repositories/clamav/content/${systemFile}`,
    itemUrl: `https://localhost:4200/api/v1/projects/upstream/repositories/clamav/items?path=${encodeURIComponent(systemFile)}`,
  };
  await page.route(`${base}/items?**`, (route) => answer<'Item'>(route, item));
  await page.route(`${base}/stats?**`, (route) => answer<'ItemStats'>(route, { downloads: 0, lastDownloadAt: null, lastDownloader: null }));
  // The seed leaves ClamAV definition updates on; this page is the one of a repository that answers no client (Q-UI-908).
  await switchState(page, 'off');
  await expect(page.locator('[data-testid="file-system"]')).toBeVisible();
  yield '';
  await page.getByRole('button', { name: /^Details/ }).click();
  await expect(page.getByText(ui('files.stats.hint', locale))).toBeVisible();
  yield 'details';
  await page.unroute(`${base}/items?**`);
  await page.unroute(`${base}/stats?**`);
}

/**
 * The repositories of the project upstream on the list of every project (R-UI-193, Q-UI-896, Q-UI-902, Q-UI-1042): every registry
 * with Set up client and its menu, the three system repositories marked **System** (the badges of scanner-grype and scanner-trivy,
 * clamav's class) and the menu alone; then the menu of `scanner-trivy`.
 */
async function* systemRows(page: Page): AsyncGenerator<string> {
  // scanner-grype and scanner-trivy by the badge after their keys, clamav by its class cell, a system-only format's one mark (Q-UI-1203).
  await expect(page.locator('main tbody th[scope="row"] .badge', { hasText: /^System$/ })).toHaveCount(2);
  await expect(page.locator('main tbody td.class-cell', { hasText: /^\s*settings\s*System\s*$/ })).toHaveCount(1);
  yield '';
  await page.locator('main tbody tr', { has: page.getByRole('link', { name: 'scanner-trivy', exact: true }) }).locator('button[aria-haspopup]').click();
  await expect(page.locator('.menu').getByRole('menuitem', { name: ui('repo.content.files-menu', locale) })).toBeVisible();
  yield 'menu';
  await page.keyboard.press('Escape');
}

/** The top bar's suggestions for a text that finds the two system repositories, each with the badge **System** (Q-UI-902). */
async function* systemSuggestions(page: Page): AsyncGenerator<string> {
  yield '';
  const narrow = (page.viewportSize()?.width ?? 1440) < 576;
  if (narrow) await page.getByRole('button', { name: ui('search.label', locale), exact: true }).click();
  else await page.locator('#global-search').click();
  await page.locator('#global-search').fill('scanner');
  await expect(page.locator('#search-suggestions [role=option]', { hasText: 'scanner-trivy' })).toContainText('System');
  yield 'search-system';
}

/** A folder with more entries than a page holds, then filtered while a page is still to load, then with every page loaded. */
async function* manyEntries(page: Page): AsyncGenerator<string> {
  yield '';
  const filter = page.getByRole('searchbox', { name: ui('repo.content.filter-files', locale) });
  await filter.fill('00');
  await expect(page.locator('main .filter-note')).toContainText('200');
  yield 'filtered';
  await filter.fill('');
  await page.getByRole('button', { name: ui('list.load-more', locale) }).click();
  await expect(page.locator('main tbody tr')).toHaveCount(230);
  yield 'more';
}

/** The list as it opens, then sorted by its Detected button: the click fails where the button cannot be reached. */
async function* sortByDetection(page: Page): AsyncGenerator<string> {
  yield '';
  await page.locator('th').getByRole('button', { name: ui('vuln.col.detected', locale), exact: true }).click();
  await expect(page).toHaveURL(/sort=detectedAt/);
  yield 'sorted';
}

/**
 * Set up client (R-UI-120, R-UI-125): the page as it opens, then with every folded section of the explanation opened, which is
 * where long prose and its code blocks are judged.
 */
async function* explained(page: Page): AsyncGenerator<string> {
  yield '';
  if (await openExplanation(page)) yield 'explained';
}

/**
 * The project's members (R-UI-041), then the question before the plain user is removed, whose membership the seed marks as a pipeline's
 * (managed.ts): it names the pipeline (Q-UI-1915). Cancelled; a plain user, who has no Remove, sees the page alone.
 */
async function* memberRemoveAsked(page: Page): AsyncGenerator<string> {
  yield '';
  const remove = page
    .locator('main quader-project-members tr')
    .filter({ has: page.locator('.secondary', { hasText: new RegExp(`^@${kinds.plain}$`) }) })
    .locator('td.actions button');
  if ((await remove.count()) === 0) return;
  await remove.click();
  await expect(page.locator('quader-confirm-dialog')).toBeVisible();
  yield 'remove-confirm';
  await page.locator('quader-confirm-dialog [quaderDialogClose]').click();
  await expect(page.locator('quader-confirm-dialog')).toBeHidden();
}

/**
 * The advisory sources as they open, with the line that leads to the image scanning's page, which holds its scanners now (R-VULN-053);
 * where the image database comes from a local repository, with the fold of the commands that fill it open (R-VULN-045, Q-UI-890), which
 * the database's default repository, a remote, does not have.
 */
async function* databaseCommandsOpen(page: Page): AsyncGenerator<string> {
  await expect(page.locator('main [data-testid="image-scanning-link"]')).toBeVisible();
  yield '';
  const closed = page.locator('main quader-vulnerability-sources > quader-disclosure button[aria-expanded="false"]');
  if ((await closed.count()) > 0) {
    await closed.first().click();
    await expect(page.locator('main quader-vulnerability-sources > quader-disclosure button[aria-expanded="true"]')).toHaveCount(1);
    yield 'commands';
  }
}

/**
 * The System page's scanner replicas (R-OPS-048, Q-UI-897): as seeded (both kinds, image scanners that hold no database yet, a malware
 * scanner that waits for its first database with the longest pod name); the image scanners in each state of the database they hold, and
 * every one on the database in use (Q-UI-915); no replica of either kind reported though both report, which the header warns of; and the
 * profile's own answer without rows: its role all runs no scanner pod and says so. Then two replicas lost, and a key ring with retired keys.
 */
async function* systemScanners(page: Page): AsyncGenerator<string> {
  // The image scanners, the malware scanners and the malware scanning's updater (Q-UI-913).
  await expect(page.locator('main [data-testid="scanner-replicas"] table')).toHaveCount(3);
  yield '';
  const url = '**/api/v1/system/scanners';
  await reloadWith<'ScannerList'>(page, url, imageScannerDatabases('mixed'));
  await expect(page.locator('main [data-testid="scanner-database-lag"]')).toBeVisible();
  yield 'scanners-databases';
  await reloadWith<'ScannerList'>(page, url, imageScannerDatabases('current'));
  await expect(page.locator('main [data-testid="scanner-replicas"] .database-state')).toHaveCount(2);
  await expect(page.locator('main [data-testid="scanner-database-lag"]')).toHaveCount(0);
  yield 'scanners-current';
  await reloadWith<'ScannerList'>(page, url, (b) => ({
    ...b,
    items: [],
    kinds: b.kinds.map((k) => ({ ...k, replicas: 'reporting' })),
  }));
  await expect(page.locator('main [data-testid="scanners-none-clamav"]')).toBeVisible();
  yield 'scanners-none';
  await reloadWith<'ScannerList'>(page, url, (b) => ({ ...b, items: [] }));
  await expect(page.locator('main [data-testid="scanners-none-grype"]')).toBeVisible();
  yield 'scanners-all';
  await page.unroute(url);
  // Two replicas lost without draining (G4-08): the header's statement with their names and the moment of the last heartbeat, which
  // the profile's one replica never shows. Each is a process of its own, so each has its instance UID: copies of the profile's replica
  // that kept its UID gave the replicas' table one key three times, NG0955 on the page's next read.
  const replicas = '**/api/v1/system/replicas';
  const lostAt = new Date(Date.now() - 47 * 60_000).toISOString();
  await reloadWith<'ReplicaList'>(page, replicas, (b) => {
    const items = b.items;
    const first = items[0];
    if (!first) return b;
    const lost = (name: string, instanceUid: string): Schema<'ReplicaList'>['items'][number] => ({
      ...first,
      name,
      instanceUid,
      lost: true,
      state: 'ready',
      heartbeatAt: lostAt,
    });
    return {
      ...b,
      items: [
        ...items,
        lost('quader-worker-7f9c6d5b8-x2v4q', '3b8e2f41-6c0d-4a9e-8f17-5d2c9a0b7e61'),
        lost('quader-api-6d8b9c7f5-k3m8n', '9d4a7c13-2e5f-4b80-a6c9-1f3e8b2d0c47'),
      ],
    };
  });
  await expect(page.locator('main .condition').filter({ hasText: 'quader-worker-7f9c6d5b8-x2v4q' })).toBeVisible();
  // Angular checks the keys of a list only where it compares the list with the one before, never on its first render after the reload:
  // one read more, as the page's timer makes every 15 s, so that a key given twice fails this step on every run, not once in three.
  const reread = page.waitForResponse(replicas);
  await page.getByRole('button', { name: ui('system.refresh', locale), exact: true }).click();
  await reread;
  await page.waitForLoadState('networkidle');
  yield 'replicas-lost';
  await page.unroute(replicas);
  // A retired key without a sealed value that signed journal entries (R-UI-038): until when a restore needs it, and one that signed none.
  // The profile's ring holds one key.
  const ring = '**/api/v1/system/encryption';
  await reloadWith<'EncryptionStatus'>(page, ring, (b) => ({
    ...b,
    keys: [
      ...b.keys,
      { id: '2026-04', active: false, sealedValues: 0, canary: 'ok', journalEntriesUntil: '2026-10-28T09:14:00Z' },
      { id: '2025-10', active: false, sealedValues: 0, canary: 'ok' },
    ],
  }));
  await expect(page.locator('main section[aria-labelledby="card-keys"] td time[datetime="2026-10-28T09:14:00Z"]')).toBeVisible();
  yield 'keys-retired';
  await page.unroute(ring);
}

/** The deletion pause's read (backup-and-restore.md Q-BAK-130). */
const deletionPause = '**/api/v1/system/maintenance/deletions';

/**
 * A pause a restore onto existing blob stores left 26 hours ago, past the day of QuaderDeletionsPaused: its backup and the objects the
 * restored database does not reference.
 */
function pausedByARestore(): () => Schema<'DeletionPause'> {
  return () => ({
    paused: true,
    since: new Date(Date.now() - 26 * 3_600_000).toISOString(),
    reason: 'restore of backup 20261206T020000Z-4f1c onto existing blob stores (R-BAK-025)',
    restore: { backupId: '20261206T020000Z-4f1c', orphans: 1284, orphanBytes: 7_340_032_000 },
  });
}

/**
 * **Settings › Storage** (R-UI-262 to R-UI-265): as the render profile answers it (one connection, perhaps before the first storage
 * summary); the deletion pause a restore left and its Resume deletions confirmation; then answered in the browser (storage.ts): one
 * connection with its summary and a quiet period; the plan's two connections (one encrypted, one nearly full, one filling and unreachable on one replica) with both folds and the keys of the encrypted one open, an
 * outage a week ago and three copies the scrub repaired, the Integrity marks of a plain and an encrypted connection; six connections in
 * every state, a detached one among them, with blobs no connection holds whole, an open damaged copy no other copy held, refused uploads
 * and the acknowledge dialog of a finding; the period of 24 hours.
 */
async function* storagePage(page: Page): AsyncGenerator<string> {
  const overview = '**/api/v1/storage/overview**';
  const connections = '**/api/v1/system/storage-connections';
  const damaged = '**/api/v1/storage/damaged-blobs**';
  const history = '**/api/v1/storage/history**';
  const problems = '**/api/v1/storage/problems**';
  const findings = '**/api/v1/storage/findings**';
  const main = page.locator('main quader-storage-page');
  await expect(main.locator('quader-storage-summary')).toBeVisible();
  await expect(main.locator('#connections quader-data-table')).toBeVisible();
  await expect(main.locator('#problems quader-storage-timeline').first()).toBeVisible();
  yield '';
  // The deletion pause a restore onto existing blob stores left (backup-and-restore.md Q-BAK-130, Q-UI-1830): the notice above the figures,
  // then Resume deletions' confirmation. The render database holds no pause: the answer is changed in the browser, and the next state's
  // reload reads the real one again.
  await reloadWith<'DeletionPause'>(page, deletionPause, pausedByARestore());
  await expect(main.locator('[data-testid="deletions-paused"]')).toBeVisible();
  yield 'deletions-paused';
  await main.locator('[data-testid="deletions-paused"] button').click();
  await expect(page.locator('quader-resume-deletions-dialog')).toBeVisible();
  yield 'resume-deletions';
  await page.keyboard.press('Escape');
  await expect(page.locator('quader-resume-deletions-dialog')).toHaveCount(0);
  await page.unroute(deletionPause);
  await changeAnswer<'DamagedBlobList'>(page, damaged, noDamagedBlob());
  await changeAnswer<'StorageOverview'>(page, overview, overviewOne());
  await changeAnswer<'StorageHistory'>(page, history, historyFor(['default']));
  await changeAnswer<'StorageProblemList'>(page, problems, listOf([]));
  await changeAnswer<'StorageFindingList'>(page, findings, listOf([]));
  await reloadWith<'StorageConnectionList'>(page, connections, oneConnection());
  await expect(main.locator('#connections tbody tr:not(.expansion)')).toHaveCount(1);
  await expect(main.locator('#problems quader-storage-timeline')).toHaveCount(1);
  await expect(main.locator('#problems tbody tr')).toHaveCount(0);
  yield 'one';
  await changeAnswer<'StorageOverview'>(page, overview, overviewTwo());
  await changeAnswer<'StorageHistory'>(page, history, historyTwo());
  await changeAnswer<'StorageProblemList'>(page, problems, problemsTwo());
  await changeAnswer<'StorageFindingList'>(page, findings, findingsTwo());
  await reloadWith<'StorageConnectionList'>(page, connections, twoForThePage());
  await expect(main.locator('#connections tbody tr:not(.expansion)')).toHaveCount(2);
  await expect(main.locator('#problems quader-storage-timeline')).toHaveCount(2);
  // Each fold by its place, and its state awaited before the next: a list of the closed toggles shrinks under the loop.
  for (let i = 0; i < 2; i++) {
    const toggle = main.locator('#connections tbody th button').nth(i);
    await toggle.click();
    await expect(toggle).toHaveAttribute('aria-expanded', 'true');
    // The opening row moves the next one and the list of keys below: the next press waits for it (Q-UI-2584).
    await settleAct(page);
  }
  const keys = main.locator('#encryption td button[aria-expanded]').first();
  await keys.click();
  await expect(keys).toHaveAttribute('aria-expanded', 'true');
  // The opening keys move the problems below them: the press waits for them (Q-UI-2584).
  await settleAct(page);
  // A cell of the outage named under its strip (Q-UI-1600).
  await main.locator('#problems button.cell[data-tone="warning"]').first().click();
  await expect(main.locator('#problems .picked')).toBeVisible();
  await page.evaluate(() => Promise.all(document.getAnimations().map((a) => a.finished.catch(() => undefined))));
  yield 'two';
  await changeAnswer<'DamagedBlobList'>(page, damaged, damagedBlobs());
  await changeAnswer<'StorageOverview'>(page, overview, overviewSeveral());
  await changeAnswer<'StorageHistory'>(page, history, historySeveral());
  await changeAnswer<'StorageProblemList'>(page, problems, problemsSeveral());
  await changeAnswer<'StorageFindingList'>(page, findings, findingsSeveral());
  await reloadWith<'StorageConnectionList'>(page, connections, severalConnections());
  await expect(main.locator('#connections tbody tr:not(.expansion)')).toHaveCount(6);
  const fold = main.locator('quader-storage-damaged-blobs quader-disclosure > .disclosure > .heading > button.toggle');
  await fold.click();
  await expect(fold).toHaveAttribute('aria-expanded', 'true');
  await page.evaluate(() => Promise.all(document.getAnimations().map((a) => a.finished.catch(() => undefined))));
  yield 'several-detached';
  // The acknowledge dialog of the open damaged copy no other copy held (Q-UI-1607), through the row's menu (R-UI-163).
  await main.locator('quader-storage-findings td.actions button').first().click();
  await page.locator('.cdk-overlay-container .menu-item').filter({ hasText: /Acknowledge|Quittieren/ }).click();
  await expect(page.locator('quader-storage-acknowledge-dialog')).toBeVisible();
  await page.locator('quader-storage-acknowledge-dialog textarea').fill('The bucket lifecycle rule removed it; the platform team fixed the rule.');
  yield 'acknowledge';
  await page.keyboard.press('Escape');
  await expect(page.locator('quader-storage-acknowledge-dialog')).toHaveCount(0);
  // The period of 24 hours: the group pressed, every read of the period asked anew.
  await main.locator('quader-page-header .period button').first().click();
  await expect(main.locator('quader-page-header .period button[aria-pressed="true"]')).toHaveText(/24/);
  await expect(main.locator('#problems quader-storage-timeline').first().locator('button.cell')).toHaveCount(24);
  yield 'period-24h';
  for (const url of [overview, connections, damaged, history, problems, findings]) await page.unroute(url);
}

/**
 * The dashboard (R-UI-266): as it opens, a newer version out (R-OPS-1080, release-check.ts), then the card Storage with the plan's two connections, one unreachable on a replica; then the
 * row Last backup with the newest verification's findings beside it (R-UI-165).
 */
async function* dashboardStorage(page: Page): AsyncGenerator<string> {
  yield '';
  const overview = '**/api/v1/storage/overview**';
  await reloadWith<'StorageOverview'>(page, overview, overviewTwo());
  await expect(page.locator('main section[aria-labelledby="dash-s3"] quader-storage-summary .tile')).toHaveCount(6);
  yield 'storage';
  await page.unroute(overview);
  yield* dashboardVerification(page);
  // The deletion pause as the instance bar's warning, a link to its notice on Settings › Storage (R-UI-266, Q-BAK-130).
  await reloadWith<'DeletionPause'>(page, deletionPause, pausedByARestore());
  await expect(page.locator('main [data-testid="dashboard-deletions-paused"]')).toBeVisible();
  yield 'deletions-paused';
  await page.unroute(deletionPause);
}

/** Opens every folded section of the explanation; false where there is none. */
async function openExplanation(page: Page): Promise<boolean> {
  const selector = 'main quader-guide-view quader-disclosure button[aria-expanded="false"]';
  if ((await page.locator(selector).count()) === 0) return false;
  // One click each, in the page: a click by position could hit a heading that the previous section's opening moved.
  await page.$$eval(selector, (buttons) => buttons.forEach((b) => (b as HTMLButtonElement).click()));
  await expect(page.locator(selector)).toHaveCount(0);
  return true;
}

/** Set up client of `upstream/clamav` (R-CLAMAV-006): as it opens, then with every section of the guide open. */
async function* clamavSetupWalk(page: Page): AsyncGenerator<string> {
  yield '';
  if (await openExplanation(page)) yield 'guide';
}

/**
 * Set up client of the npm virtual repository: as it opens; with another client chosen in the one control (Q-UI-482); with More
 * options open and a token to be written into the snippets (R-UI-122); with the explanation opened. No token is created: the render
 * database is shared.
 */
async function* setupWalk(page: Page): AsyncGenerator<string> {
  yield '';
  const select = page.locator('main select#setup-client');
  if ((await select.count()) === 0) return;
  await select.selectOption('yarn');
  await expect(page).toHaveURL(/client=yarn/);
  await expect(page.locator('main quader-setup-snippet pre').first()).toContainText('npmRegistryServer');
  yield 'yarn';
  // By its place, not its words: the German pass walks the page too (UI_RENDERS_LOCALE=de).
  // The choice is made once the fold has opened: while it opens, Playwright's scroll into view scrolls the fold's clipping box, which
  // scrolls back as the fold grows and moved the radio away between the press and the release (CI run 46532611736).
  const more = page.locator('main quader-disclosure.more-options button.inline-toggle');
  await more.click();
  await expect(more).toHaveAttribute('aria-expanded', 'true');
  await page.evaluate(() => Promise.all(document.getAnimations().map((a) => a.finished.catch(() => undefined))));
  await page.locator('main input[name="credentials"][value="paste"]').check();
  await expect(page.locator('main #setup-token')).toBeVisible();
  yield 'more';
  if (await openExplanation(page)) yield 'explained';
}

/** The suggestions' answer of a 429 and its seconds: the notice of R-UI-097 is a state of the field. */
const tooMany = [
  { match: /^GET \/api\/v1\/search\/suggestions\?\S* answered 429$/, why: 'the 429 notice is rendered on purpose' },
  { match: /^GET \/api\/v1\/auth\/whoami answered 401$/, why: 'an anonymous visitor has no session' },
];

/**
 * The search field of the top bar and its list (R-UI-095 to R-UI-097): the bar as it opens; the list opened empty; typing `web`
 * (every group of the main area); the start of the seed's longest key; a text with no match; `us` where the caller is an instance
 * administrator (Admin pages, Users); the filter menu and the chip **Packages**; the 429 notice. Below 36 rem the button opens the
 * sheet, and the sheet with suggestions is the state. The suggestions are the server's (R-API-060); only the 429 is routed.
 */
async function* searchField(page: Page): AsyncGenerator<string> {
  // The 429 of the previous width's last state stays on the page: the server answers again.
  await page.unroute('**/api/v1/search/suggestions?**');
  yield '';
  const narrow = (page.viewportSize()?.width ?? 1440) < 576;
  const field = page.locator('#global-search');
  const list = page.locator('#search-suggestions');
  const heading = (name: string | RegExp) => list.getByRole('group', { name, exact: typeof name === 'string' });
  if (narrow) await page.getByRole('button', { name: ui('search.label', locale), exact: true }).click();
  else await field.click();
  await expect(list).toBeVisible();
  const admin = (await heading(ui('search.group.admin-area', locale)).count()) > 0;
  yield 'search-empty';
  // An anonymous visitor reads the public repository collections of the platform project only.
  const anonymous = (await page.getByRole('link', { name: ui('shell.sign-in', locale) }).count()) > 0;
  await field.fill(anonymous ? 'coll' : 'web');
  await expect(heading(ui('search.group.repositories', locale))).toBeVisible();
  yield 'search-typing';
  if (!anonymous) {
    // Two letters of "frontend" swapped (Q-API-13410): every suggestion says why it is listed (Q-UI-13410).
    await field.fill('frnotend');
    await expect(heading(ui('search.group.repositories', locale)).locator('.badge').first()).toBeVisible();
    yield 'search-similar';
  }
  // The other states are a signed-in user's; an anonymous visitor's list differs only in what it may read.
  if (narrow || anonymous) return;
  await field.fill(longNpmKey.slice(0, 24));
  await expect(list.locator('[role=option]').first()).toContainText('release-candidates');
  yield 'search-long';
  await field.fill('zzqx');
  await expect(page.locator('.search-status')).toContainText('zzqx');
  yield 'search-none';
  if (admin) {
    await field.fill('us');
    await expect(heading(opening(ui('search.group.admin-pages', locale)))).toBeVisible();
    yield 'search-admin';
  }
  await page.locator('.search-filter').click();
  await expect(page.locator('.search-filter-menu')).toBeVisible();
  yield 'search-filter-menu';
  await page.getByRole('menuitemradio', { name: ui('search.group.packages', locale) }).click();
  await field.fill('acme');
  await expect(heading(ui('search.group.packages', locale))).toBeVisible();
  yield 'search-chip';
  await routeTooMany(page, 30);
  await field.fill('acme-ui');
  // The seconds the answer named, in the sentence of either language.
  await expect(page.locator('.search-status')).toContainText(/\b30\b/);
  yield 'search-limited';
}

/** Below 1024 px the side bar is a drawer behind the top bar's menu button (R-UI-002). */
async function openSidebar(page: Page): Promise<void> {
  if ((page.viewportSize()?.width ?? 1440) >= 1024) return;
  await page.getByRole('button', { name: ui('shell.menu', locale) }).click();
  await expect(page.locator('aside.sidebar')).toBeVisible();
}

/** The admin area with its side bar shown, pinned or in the drawer: no entry Projects and none Repositories (Q-UI-1040). */
async function* adminSidebarShown(page: Page): AsyncGenerator<string> {
  const drawer = (page.viewportSize()?.width ?? 1440) < 1024;
  // The names of the animations that start, not a look at a class that is gone 200 ms later.
  if (drawer) {
    await page.evaluate(() => {
      const names = ((window as unknown as { __started: string[] }).__started = []) as string[];
      addEventListener('animationstart', (e) => names.push(e.animationName), { capture: true });
    });
  }
  await openSidebar(page);
  if (drawer) {
    // The viewer's act slides the drawer in; what comes with a page does not (Q-UI-8320, held by `load-moved`).
    await settleAct(page);
    expect(await page.evaluate(() => (window as unknown as { __started: string[] }).__started)).toContain('quader-sidebar-in');
  }
  const nav = page.getByRole('navigation', { name: ui('shell.nav', locale) });
  await expect(nav.getByRole('link', { name: 'Dashboard', exact: true })).toBeVisible();
  await expect(nav.getByRole('link', { name: ui('nav.repositories', locale), exact: true })).toHaveCount(0);
  yield '';
}

/** The page with its side bar shown: as it is where the side bar is pinned, the drawer opened below 1024 px. */
async function* sidebarShown(page: Page): AsyncGenerator<string> {
  await openSidebar(page);
  await expect(page.getByRole('navigation', { name: ui('shell.nav', locale) }).getByRole('group', { name: ui('nav.section.security-audit', locale), exact: true })).toBeVisible();
  yield '';
}

/**
 * The search's store of frequently visited places (R-UI-096): four repositories (one of them with the seed's long key) opened
 * first, then the side bar's **Recently opened** opened on the start page (R-UI-167; at 390 px in the drawer), the field
 * opened with its frequently visited groups, and the project switcher's recent list.
 */
async function* frequentPlaces(page: Page): AsyncGenerator<string> {
  for (const path of [
    `/ui/projects/${mainProject}/repositories/npm-vendor`,
    `/ui/projects/${otherProject}/repositories/collections`,
    `/ui/projects/${mainProject}/repositories/${longNpmKey}`,
    `/ui/projects/${mainProject}/repositories/npm-internal`,
  ]) {
    await page.goto(path);
    await expect(page.locator('main h1')).toBeVisible();
  }
  await page.goto('/ui/projects');
  await openSidebar(page);
  const group = page.getByRole('navigation', { name: ui('shell.nav', locale) }).getByRole('button', { name: ui('nav.recent', locale) });
  if ((await group.getAttribute('aria-expanded')) !== 'true') await group.click();
  await expect(page.locator('#nav-group-recent a').first()).toBeVisible();
  yield '';
  await page.keyboard.press('Escape');
  const narrow = (page.viewportSize()?.width ?? 1440) < 576;
  if (narrow) await page.getByRole('button', { name: ui('search.label', locale), exact: true }).click();
  else await page.locator('#global-search').click();
  await expect(page.locator('#search-suggestions').getByRole('group', { name: ui('search.group.frequent-repositories', locale) })).toBeVisible();
  yield 'search-frequent';
  await page.goto(`/ui/projects/${mainProject}/repositories`);
  if (narrow) await page.getByRole('button', { name: ui('shell.menu', locale) }).click();
  // The drawer slides in with the switcher on it (Q-UI-2519).
  await settleAct(page);
  await page.locator('.switcher-button').click();
  await expect(page.locator('#project-switcher-panel')).toBeVisible();
  yield 'switcher';
}

/**
 * The versions table of a package of many versions (R-UI-110): as it opens, narrowed by a typed version, sorted by its
 * vulnerabilities (worst first), and with the second page of rows shown.
 */
async function* versionsTable(page: Page): AsyncGenerator<string> {
  yield '';
  const table = page.locator('main .pkg-versions');
  await page.getByRole('searchbox', { name: ui('pkg.ver.filter', locale) }).fill('3.');
  await expect(table.locator('tbody tr')).toHaveCount(12);
  yield 'filtered';
  await page.getByRole('searchbox', { name: ui('pkg.ver.filter', locale) }).fill('');
  // Whole names: the column's help button is named "About the column Security", which a name matched as a part also finds. The grade
  // sorts in either form of the pair (Q-UI-1708): Vulnerabilities where the table shows it apart (1,440 px), Security where it shows
  // them joined; the hidden form's header is no button a reader reaches, so the visible one is the one sort button that matches.
  const grade = new RegExp(`^(${ui('repo.content.col.vulnerabilities', locale)}|${ui('security.col', locale)})$`);
  const byGrade = table.locator('th').getByRole('button', { name: grade });
  await byGrade.click();
  await byGrade.click();
  await expect(page).toHaveURL(/sort=-vulnerabilities/);
  yield 'by-grade';
}

/** The closed Advanced section at the end of a page, opened: where a page keeps its destructive action (the style guide). */
async function* advancedOpen(page: Page): AsyncGenerator<string> {
  yield '';
  // By its place: the last fold of the page, its destructive button the one in the style guide's danger style.
  await page.locator('main quader-disclosure').last().locator('.toggle').click();
  await expect(page.locator('main quader-disclosure').last().locator('.btn-danger').first()).toBeVisible();
  yield 'advanced';
}

/**
 * A repository's settings page (R-UI-087) as it opens, with the standard sections open and the details closed, then with every
 * closed section opened, Advanced last; a caller who sees the reduced view has none to open.
 */
async function* allSections(page: Page): AsyncGenerator<string> {
  yield '';
  const closed = page.locator('main quader-disclosure .toggle[aria-expanded="false"]');
  if ((await closed.count()) === 0) return;
  while ((await closed.count()) > 0) {
    // The toggle is named by the region it controls, and the walk waits until that toggle says it is open. The page writes
    // `aria-expanded` a moment after the click, not with it: counting the closed toggles in that moment found the one just
    // clicked, and the click meant for it then waited 15 s for a closed toggle that no longer existed (thirteen screens of the
    // run on a runner, 2026-11-19; one in twenty runs on a fast machine).
    const region = await closed.first().getAttribute('aria-controls');
    const toggle = page.locator(`main quader-disclosure .toggle[aria-controls="${region}"]`);
    await toggle.click();
    await expect(toggle).toHaveAttribute('aria-expanded', 'true');
    // A section that opens moves the toggles under it while it grows, and again when what it loads has come: the next click waits
    // until it stands still, or it hits the toggle that moved into its place and closes a section again (Q-UI-2612).
    await settleAct(page);
  }
  // The sections; a fold inside one (`inline`, the pattern syntax) stays as the page has it.
  await expect(page.locator('main quader-disclosure:not(.inline) > .disclosure > .collapse-region:not(.open)')).toHaveCount(0);
  // But the fold of the wiki's own level (R-UI-055): closed while the wiki has the repository's level, which the first picture
  // shows, and opened here, so that its options are rendered for a repository whose wiki does not differ too.
  const wiki = page.locator('main quader-repository-visibility').getByRole('button', { name: opening(ui('repo.visibility.wiki-fold', locale)) });
  if ((await wiki.count()) > 0 && (await wiki.getAttribute('aria-expanded')) !== 'true') {
    await wiki.click();
    await expect(wiki).toHaveAttribute('aria-expanded', 'true');
    await settleAct(page);
  }
  yield 'sections';
}

/**
 * A remote repository's settings page with every section open and the upstream's details too (R-UI-082, R-UI-083): the switch of the
 * background download (R-REPO-065, Q-UI-766) and, for OCI, the platforms in the format's settings (Q-UI-767). A caller who sees the
 * reduced view has nothing to open.
 */
async function* remoteSections(page: Page): AsyncGenerator<string> {
  for await (const step of allSections(page)) {
    if (step === 'sections') {
      // By its place, not its English name: the German pass renders this walk too.
      const details = page.locator('main quader-upstream-settings quader-disclosure.upstream-details button.inline-toggle');
      await details.click();
      await expect(page.locator('main #f-remote-downloadOnProbe')).toBeVisible();
      await page.evaluate(() => Promise.all(document.getAnimations().map((a) => a.finished.catch(() => undefined))));
    }
    yield step;
  }
}

/**
 * A Debian remote's settings (R-DEB-030, Q-UI-2064): after the sections of remoteSections, the upstream keys with **Replace the keys**
 * open, its field empty, and the question of **Remove the keys**, which names every key (Q-UI-2097); it is cancelled. The preset's
 * keyring is the archive's real one, so the list is as long as Debian's. Then a text that is no key, refused at its field; the banner of a
 * remote that takes the signatures of expired keys and of one that takes releases past their Valid-Until; and the keys with one near its
 * end and one past it.
 */
async function* debRemoteKeys(page: Page): AsyncGenerator<string> {
  for await (const step of remoteSections(page)) yield step;
  // By its place, not its English name: the German pass renders this walk too.
  await page.locator('main [data-testid="upstream-keys"] quader-disclosure button.inline-toggle').click();
  await expect(page.locator('main [data-testid="upstream-keys"] textarea')).toBeVisible();
  await page.evaluate(() => Promise.all(document.getAnimations().map((a) => a.finished.catch(() => undefined))));
  yield 'keys-replace';
  await page.locator('main [data-testid="upstream-keys"] .remove button').click();
  const dialog = page.locator('.cdk-overlay-container [role="dialog"]');
  await expect(dialog.locator('.items li').first()).toBeVisible();
  yield 'keys-remove';
  await page.keyboard.press('Escape');
  await expect(dialog).toBeHidden();
  yield* debKeysRefused(page);
  yield* debExpiredKeysAccepted(page);
  yield* debExpiredReleasesAccepted(page);
  yield* upstreamKeysEnding(page, 'deb', '**/api/v1/projects/*/repositories/debian');
}

/**
 * The settings page of a remote whose upstream keeps a sealed password (R-UI-021, Q-REPO-503): after the sections of remoteSections, the
 * line under the password field as it opens and while the URL differs from the stored one, which says that the stored password is not
 * kept for the new address. The seed stores no password, so the read of the repository is answered in the browser with `{"set": true}`;
 * the URL is typed back before the walk ends, and nothing is saved. No control is found by an English word, so the German pass walks it.
 */
async function* storedPasswordAddress(page: Page): AsyncGenerator<string> {
  for await (const step of remoteSections(page)) yield step;
  const item = (url: URL): boolean => /^\/api\/v1\/projects\/[^/]+\/repositories\/nuget-org$/.test(url.pathname);
  await page.route(item, (route) =>
    route.request().method() !== 'GET'
      ? route.fallback()
      : amend<'Repository'>(route, (repo) => ({
          ...repo,
          remote: { ...repo.remote!, authMode: 'basic', username: 'ci-robot', password: { set: true } },
        })),
  );
  await page.reload();
  const hint = page.locator('main #d-remote-password');
  await expect(hint).toBeVisible();
  const stored = (await hint.textContent()) ?? '';
  yield 'password-stored';
  const url = page.locator('main #f-remote-url');
  const before = await url.inputValue();
  await url.fill('https://nuget.example-company.com/v3/index.json');
  await expect(hint).not.toHaveText(stored);
  yield 'password-address-changed';
  await url.fill(before);
  await expect(hint).toHaveText(stored);
  await page.unroute(item);
}

/**
 * A remote repository's section **Mirror** switched to the mode mirror (G5-65, R-UI-088): the format's own mirror settings (an OCI
 * remote's tags and platforms, a Debian remote's distributions and architectures) appear under the bounds, which no stored repository of
 * the seed shows; nothing is saved.
 */
async function* mirrorMode(page: Page): AsyncGenerator<string> {
  // The section is found by its radio of the mode, not by its heading: a change puts "Unsaved changes" into the heading's name.
  const section = page.locator('main quader-disclosure').filter({ has: page.locator('quader-mirror-settings') });
  await section.getByRole('button', { name: 'Mirror', exact: true }).click();
  // The opening section moves its radios: the press waits for it (Q-UI-2584).
  await settleAct(page);
  await section.getByRole('radio', { name: opening(ui('mirror.mode.mirror', locale)) }).check();
  await expect(section.locator('quader-format-settings')).toBeVisible();
  await page.evaluate(() => Promise.all(document.getAnimations().map((a) => a.finished.catch(() => undefined))));
  yield 'mirror';
  // The packages to mirror (remote.mirror.include, R-CUR-017): several patterns, one of them long; the bound's notice goes.
  await section
    .locator('#f-remote-mirror-include')
    .fill('library/nginx\nbitnami/redis\ncustomer-portal-release-delivery/frontend-assets-*\nacme/*');
  await expect(section.locator('#mirror-unbounded')).toHaveCount(0);
  yield 'mirror-scope';
}

/**
 * A repository's settings with every section open (`allSections`), the remote in the mode mirror: the hint of **Mirror only these
 * packages** for a format whose mirror takes whole names alone (`mirrorReach` `names`, Q-UI-2591). Nothing is saved.
 */
async function* mirrorOfWholeNames(page: Page): AsyncGenerator<string> {
  for await (const step of allSections(page)) {
    if (step === 'sections') {
      await page.locator('main quader-mirror-settings input[name="remote-mode"][value="mirror"]').check();
      await expect(page.locator('main #d-mirror-include')).toContainText('symfony/console');
      await settleAct(page);
    }
    yield step;
  }
}

/**
 * A VS Code extension remote's section **Mirror** switched to the mode mirror (formats/vsx.md R-VSX-018, Q-VSX-76): **Versions per package**
 * with the format's own hint, 0 the newest version alone; nothing is saved.
 */
async function* vsxMirrorMode(page: Page): AsyncGenerator<string> {
  const section = page.locator('main quader-disclosure').filter({ has: page.locator('quader-mirror-settings') });
  await section.getByRole('button', { name: 'Mirror', exact: true }).click();
  await settleAct(page);
  await section.getByRole('radio', { name: opening(ui('mirror.mode.mirror', locale)) }).check();
  await expect(section.getByText(ui('mirror.max-versions.hint-vsx', locale))).toBeVisible();
  await section.getByText(ui('mirror.max-versions.hint-vsx', locale)).scrollIntoViewIfNeeded();
  await page.evaluate(() => Promise.all(document.getAnimations().map((a) => a.finished.catch(() => undefined))));
  yield 'mirror';
}

/**
 * The capacity guard on Settings › Storage (storage.md R-STOR-029, W68-B): as the profile runs it, without a stated capacity (nothing is
 * guarded, the levels in their fields); then two connections that state 5 TiB and 8 TiB with 1.8 TiB stored (the tile Stored against the
 * capacity, the section's meter); 4.3 TiB, nearly full (amber, the administrators' notice above the content); 4.9 TiB, full (red, uploads
 * refused); and the levels declared in the Helm configuration, read only. The profile states no capacity: the answers are changed in the
 * browser; nothing is saved.
 */
async function* storageCapacity(page: Page): AsyncGenerator<string> {
  const TiB = 1024 ** 4;
  const settings = '**/api/v1/settings/storage';
  const overview = '**/api/v1/storage/overview**';
  const connections = '**/api/v1/system/storage-connections';
  const section = page.locator('main quader-storage-capacity');
  // The next width walks the same page: the answers of the last width's states go first, and the page is read as the profile runs it.
  for (const url of [settings, overview, connections]) await page.unroute(url);
  await page.reload();
  await expect(section.locator('input[name="capacity-warn"]')).toBeVisible();
  await expect(section.locator('[data-testid="capacity-none"]')).toBeVisible();
  yield 'unset';
  const at = async (used: number, declared = false): Promise<void> => {
    await changeAnswer<'StorageOverview'>(page, overview, storedAs(used));
    await changeAnswer<'StorageConnectionList'>(page, connections, capacityConnections(used));
    await reloadWith<'StorageSettings'>(page, settings, capacityGuard(used, declared));
    await expect(section.locator('[data-testid="capacity-use"]')).toBeVisible();
    await expect(page.locator('main quader-storage-summary [data-tile="stored"] quader-storage-meter')).toBeVisible();
  };
  await at(1.8 * TiB);
  yield 'set';
  await at(4.3 * TiB);
  await expect(page.locator('quader-capacity-notice .banner')).toBeVisible();
  yield 'near-full';
  await at(4.9 * TiB);
  await expect(page.locator('quader-capacity-notice .banner[data-severity="critical"]')).toBeVisible();
  yield 'full';
  await at(4.3 * TiB, true);
  yield 'declared';
}

/**
 * The section Offline on Settings › Storage (R-UI-034, R-REPO-031, Q-UI-2094): as the profile runs it, off; the check box ticked with a
 * reason and the confirmation Save changes asks before every remote stops; then on, switched by an administrator with the reason; and on by
 * the configuration, which offers no switch. The states after the first are the real answer changed in the browser; nothing is saved.
 */
async function* storageOffline(page: Page): AsyncGenerator<string> {
  const url = '**/api/v1/system/proxy-offline';
  const section = page.locator('main quader-storage-offline');
  // The next width walks the same page: the last width's answer goes first, and the page is read as the profile runs it.
  await page.unroute(url);
  await page.reload();
  await expect(section.locator('[data-testid="offline-enabled"]')).toBeVisible();
  await section.scrollIntoViewIfNeeded();
  yield 'off';
  await section.locator('[data-testid="offline-enabled"] input').check();
  await section.locator('input[name="offline-reason"]').fill('Upstream incident 2026-12-14: registry.npmjs.org serves altered tarballs');
  await section.locator('button[type="submit"]').click();
  const dialog = page.locator('quader-confirm-dialog');
  await expect(dialog.locator('.dialog-actions .btn-confirm')).toBeVisible();
  yield 'confirm';
  await page.keyboard.press('Escape');
  await expect(dialog).toHaveCount(0);
  const on = (body: Schema<'ProxyOfflineSwitch'>): Schema<'ProxyOfflineSwitch'> => ({
    ...body,
    enabled: true,
    fromConfiguration: false,
    reason: 'Upstream incident 2026-12-14: registry.npmjs.org serves altered tarballs',
    changedAt: new Date(Date.now() - 42 * 60_000).toISOString(),
    changedBy: 'user:admin',
  });
  await reloadWith<'ProxyOfflineSwitch'>(page, url, on);
  await expect(section.locator('[data-testid="offline-changed"]')).toBeVisible();
  await section.scrollIntoViewIfNeeded();
  yield 'on';
  await reloadWith<'ProxyOfflineSwitch'>(page, url, (body) => ({ ...body, enabled: false, fromConfiguration: true, reason: '' }));
  await expect(section.locator('[data-testid="offline-enabled"]')).toHaveCount(0);
  await section.scrollIntoViewIfNeeded();
  yield 'configuration';
}

/**
 * A mirror's pass stopped by a storage bound (R-REPO-052, storage.md R-STOR-029): the project's storage quota, then the installation's
 * capacity guard at its warning level, each in the state's sentence and the facts of the bound. The answer of the status is changed in the
 * browser; nothing is saved.
 */
async function* mirrorStorageBound(page: Page): AsyncGenerator<string> {
  const repo = `**/api/v1/projects/${mainProject}/repositories/npmjs`;
  const status = (reached: Schema<'MirrorBoundKind'>): Schema<'MirrorStatus'> => ({
    ...scheduledStatus,
    state: 'bound_reached',
    lastCompletePass: scheduledStatus.lastCompletePass && { ...scheduledStatus.lastCompletePass, outcome: 'bound_reached' },
    bound: { reached, at: '2026-11-23T08:14:37Z', maxBytes: null, usedBytes: 3_435_973_837 },
  });
  const section = page.locator('main quader-disclosure').filter({ has: page.locator('quader-mirror-settings') });
  for (const reached of ['quota', 'capacity'] as const) {
    await page.unroute(`${repo}/mirror`);
    await page.route(`${repo}/mirror`, (route) =>
      answer<'MirrorStatus'>(route, status(reached)),
    );
    await reloadWith<'Repository'>(page, repo, (body) => mirrored(body, { include: ['@acme/*'], maxBytes: null }));
    await section.locator('.toggle').first().click();
    await expect(section.locator('[data-testid="mirror-state"][data-state="bound_reached"]')).toBeVisible();
    await expect(section.locator('[data-testid="mirror-bound"]')).toBeVisible();
    await page.evaluate(() => Promise.all(document.getAnimations().map((a) => a.finished.catch(() => undefined))));
    yield `bound-${reached}`;
  }
}

/**
 * A cleanup rule's editor on a remote in mode mirror (R-UI-282, R-REPO-050): beside the warning of a remote's cache, that the mirror's next
 * pass fetches again what a rule removed, with the link to the section Mirror. The seed stores no mirror: the repository's answer is
 * changed in the browser to the mode mirror; nothing is saved.
 */
async function* cleanupMirror(page: Page): AsyncGenerator<string> {
  await reloadWith<'Repository'>(page, `**/api/v1/projects/${mainProject}/repositories/npmjs`, (body) => mirrored(body));
  await expect(page.locator('main [data-testid="cleanup-mirror-link"]')).toBeVisible();
  yield '';
  await page.unrouteAll({ behavior: 'ignoreErrors' });
}

/** A mirror status of the state unbounded, as the server answers it for a stored mirror of a well-known registry without a bound. */
const unboundedStatus: Schema<'MirrorStatus'> = {
  mode: 'mirror',
  state: 'unbounded',
  pass: null,
  lastCompletePass: null,
  nextPassAt: '2026-11-23T09:00:00Z',
  lastFullPassAt: null,
  errors: { consecutiveFailures: 0, lastAt: null, lastCode: null, lastMessage: null },
  rateLimit: { waits: 0, waitSeconds: 0, lastAt: null, lastStatus: null, until: null },
  bound: { reached: null, at: null, maxBytes: null, usedBytes: 0 },
  versionsSkipped: 0,
};

/**
 * A stored mirror of a well-known registry without a bound (Q-CUR-43): the status says **No bound** and plans no pass, and **Run a pass
 * now** is disabled with its reason beside it (Q-UI-1061); the sentence tells the administrator to set a bound and the Owner, who keeps
 * the mirror's settings as stored, who can. The seed stores no such mirror (a save refuses it): the repository's answer is changed in
 * the browser to the mode mirror and the status is the server's answer for one; nothing is saved.
 */
async function* mirrorUnbounded(page: Page): AsyncGenerator<string> {
  const repo = `**/api/v1/projects/${mainProject}/repositories/npmjs`;
  await page.route(`${repo}/mirror`, (route) =>
    answer<'MirrorStatus'>(route, unboundedStatus),
  );
  await reloadWith<'Repository'>(page, repo, (body) => mirrored(body));
  const section = page.locator('main quader-disclosure').filter({ has: page.locator('quader-mirror-settings') });
  await section.getByRole('button', { name: 'Mirror', exact: true }).click();
  await expect(section.locator('[data-testid="mirror-state"][data-state="unbounded"]')).toBeVisible();
  await expect(section.locator('quader-mirror-status .split .btn-confirm').first()).toBeDisabled();
  await page.evaluate(() => Promise.all(document.getAnimations().map((a) => a.finished.catch(() => undefined))));
  yield 'unbounded';
}

/**
 * A mirror's failed packages (R-REPO-086, R-UI-299): the section Mirror of the remote `npmjs` stored as a bounded mirror whose last
 * complete pass left four packages failed, **Show them** beside the count and the list under the facts, each package with its sentence
 * and what the pass does with it; then the first package opened to the stages of its request, the failed stage's exchange unfolded. The
 * administrator reads it in the settings, the plain user with manage (a Maintainer who reads no configuration) in the consumer view's
 * panel. The status and the failures are answered in the browser as the server answers them to a reader who manages the repository;
 * nothing is saved.
 */
async function* mirrorFailures(page: Page): AsyncGenerator<string> {
  const repo = `**/api/v1/projects/${mainProject}/repositories/npmjs`;
  const last = scheduledStatus.lastCompletePass;
  const status: Schema<'MirrorStatus'> = { ...scheduledStatus, lastCompletePass: last && { ...last, outcome: 'partial', packagesFailed: 4 } };
  await page.route(`${repo}/mirror`, (route) => (route.request().method() === 'GET' ? answer<'MirrorStatus'>(route, status) : route.fallback()));
  await page.route(`${repo}/mirror/failures*`, (route) => answer<'MirrorFailurePage'>(route, { items: mirrorFailureItems(), nextCursor: null }));
  // The consumer view's note or the settings' Mirror section, whichever the reader gets, decides the way in.
  const note = page.locator('main .settings > .banner-warning[role="note"]');
  await expect(note.or(page.locator('main quader-mirror-settings')).first()).toBeAttached();
  const consumer = (await note.count()) > 0;
  let section = page.locator('main quader-disclosure').filter({ has: page.locator('quader-mirror-settings') });
  if (consumer) {
    await page.route('**/api/v1/authz/check', (route) => {
      const asked = (route.request().postDataJSON() as Schema<'PermissionCheckRequest'>).checks;
      return amend<'PermissionCheckResponse'>(route, (body) => ({
        ...body,
        results: body.results.map((r, i) => (asked[i]?.repository === `${mainProject}/npmjs` && asked[i]?.action === 'manage' ? { allowed: true } : r)),
      }));
    });
    // The newest reindex of the npm repository, which the panels read for a holder of manage: none.
    await page.route(`${repo}/reindex`, (route) => (route.request().method() === 'GET' ? answer<'RepositoryReindex'>(route, { job: null }) : route.fallback()));
    await page.reload();
    // The Mirror panel by its own mark: it comes with the mirror's status, after the panels of the manage check. As the first panel, the
    // walk opened Package metadata whenever the status answered after the click (the chain-66 gate at 1,024 px, Q-UI-2519).
    section = page.locator('main .consumer-panels quader-disclosure[data-testid="consumer-mirror"]');
  } else {
    await reloadWith<'Repository'>(page, repo, (body) => mirrored(body, { maxBytes: 10_737_418_240 }));
  }
  await section.locator('.toggle').first().click();
  const list = section.locator('[data-testid="mirror-failures"] > li');
  await expect(list).toHaveCount(4);
  await page.evaluate(() => Promise.all(document.getAnimations().map((a) => a.finished.catch(() => undefined))));
  yield '';
  // The first package opened: its request's stages, the failed one's exchange unfolded.
  await list.first().locator('button[aria-expanded]').first().click();
  const stages = list.first().locator('[data-testid="download-stages"]');
  await expect(stages).toBeVisible();
  // The opening package moves its stages: the press waits for it (Q-UI-2584).
  await settleAct(page);
  await stages.locator('quader-technical-details button').first().click();
  await expect(stages.locator('quader-technical-details .collapse-region.open')).toBeVisible();
  await page.evaluate(() => Promise.all(document.getAnimations().map((a) => a.finished.catch(() => undefined))));
  await list.first().scrollIntoViewIfNeeded();
  yield 'details';
  await page.unrouteAll({ behavior: 'ignoreErrors' });
}

/**
 * The versions a mirror left out (R-REPO-056, Q-REPO-69110): the section Mirror of an OCI remote stored as a bounded mirror whose last
 * pass was complete and left five tags out, **Show them** beside the count and the table under the facts, each version with the reason,
 * a tag that is a commit's hash as "Commit tag" with the hash behind its button (R-UI-283); then the first one's technical details open.
 * The status and the versions are answered in the browser as the server answers them; nothing is saved.
 */
async function* mirrorSkipped(page: Page): AsyncGenerator<string> {
  const repo = `**/api/v1/projects/${otherProject}/repositories/${remoteCache.key}`;
  const schema1 = 'The upstream served a manifest of Docker schema 1, which the registry does not serve (MANIFEST_INVALID).';
  const foreign =
    'the layer sha256:3889bb8d808bbae6fa5a33e07093e65c31371bcf9e4c38c21be6b9af52ad1548 has the media type application/vnd.docker.image.rootfs.foreign.diff.tar.gzip: its bytes are outside the registry';
  const at = '2026-11-23T08:09:41Z';
  const items: Schema<'MirrorSkippedPage'>['items'] = [
    { name: 'library/golang', version: '1.10-windowsservercore', reason: 'foreign_layer', detail: foreign, at },
    { name: 'library/postgres', version: '8.4', reason: 'docker_schema1', detail: schema1, at },
    { name: 'library/postgres', version: '9.0.22', reason: 'docker_schema1', detail: schema1, at },
    { name: 'tools/release-notes', version: '076e1794aa2de8bde4445d532c7910cebb94ab6a', reason: 'docker_schema1', detail: schema1, at },
    { name: 'tools/release-notes', version: 'nightly', reason: 'not_accepted', detail: 'the manifest names no config', at },
  ];
  await page.route(`${repo}/mirror`, (route) => answer<'MirrorStatus'>(route, { ...scheduledStatus, versionsSkipped: items.length }));
  await page.route(`${repo}/mirror/skipped*`, (route) => answer<'MirrorSkippedPage'>(route, { items, nextCursor: null }));
  await reloadWith<'Repository'>(page, repo, (r) => ({
    ...mirrored(r, { include: ['library/*', 'tools/*'], maxBytes: 10_737_418_240 }),
    ...(r.oci ? { oci: { ...r.oci, mirror: formatMirror.oci } } : {}),
  }));
  const section = page.locator('main quader-disclosure').filter({ has: page.locator('quader-mirror-settings') });
  await section.locator('.toggle').first().click();
  const rows = section.locator('[data-testid="mirror-skipped"] tbody tr');
  await expect(rows).toHaveCount(items.length);
  await page.evaluate(() => Promise.all(document.getAnimations().map((a) => a.finished.catch(() => undefined))));
  yield '';
  await rows.first().locator('quader-technical-details button').click();
  await expect(rows.first().locator('quader-technical-details .collapse-region.open')).toBeVisible();
  await page.evaluate(() => Promise.all(document.getAnimations().map((a) => a.finished.catch(() => undefined))));
  yield 'details';
  await page.unrouteAll({ behavior: 'ignoreErrors' });
}

/** A mirror status of a bounded mirror between two passes, after a complete one, as the server answers it. */
const scheduledStatus: Schema<'MirrorStatus'> = {
  mode: 'mirror',
  state: 'scheduled',
  pass: null,
  lastCompletePass: {
    outcome: 'complete',
    kind: 'incremental',
    method: 'listing',
    startedAt: '2026-11-23T08:00:00Z',
    finishedAt: '2026-11-23T08:14:37Z',
    packages: 42,
    packagesFailed: 0,
    itemsStored: 1318,
    bytesStored: 3_435_973_837,
    discoveryComplete: true,
    discoveryNote: null,
  },
  nextPassAt: '2026-11-23T09:00:00Z',
  lastFullPassAt: '2026-11-22T02:00:00Z',
  errors: { consecutiveFailures: 0, lastAt: null, lastCode: null, lastMessage: null },
  rateLimit: { waits: 3, waitSeconds: 95, lastAt: '2026-11-23T08:06:12Z', lastStatus: 429, until: null },
  bound: { reached: null, at: null, maxBytes: 10_737_418_240, usedBytes: 3_435_973_837 },
  versionsSkipped: 0,
};

/**
 * A Debian mirror whose pass reads the package indexes of its scope (R-DEB-024, R-UI-021): how many of them are read, with the help that
 * says what is counted shown, while the packages of the indexes read are stored. The seed stores no mirror: the repository and the
 * status are answered in the browser as the server answers them; nothing is saved.
 */
async function* mirrorReadingIndexes(page: Page): AsyncGenerator<string> {
  const repo = `**/api/v1/projects/${otherProject}/repositories/debian`;
  const status: Schema<'MirrorStatus'> = {
    ...scheduledStatus,
    state: 'running',
    pass: {
      kind: 'full',
      method: 'listing',
      startedAt: '2026-11-23T09:00:04Z',
      namesDiscovered: 0,
      packagesDone: 0,
      packagesPending: 0,
      packagesFailed: 0,
      itemsStored: 1284,
      bytesStored: 2_254_857_830,
      discoveryDone: false,
      readingIndexes: { read: 7, total: 24 },
      job: { id: '0193f2c4-7a7e-7b51-9b1e-2f0d6c9e1a10', kind: 'mirror-pass', state: 'running', href: '/api/v1/system/jobs/0193f2c4-7a7e-7b51-9b1e-2f0d6c9e1a10' },
    },
  };
  await page.route(`${repo}/mirror`, (route) => answer<'MirrorStatus'>(route, status));
  await reloadWith<'Repository'>(page, repo, (body) => ({
    ...mirrored(body, { maxBytes: 10_737_418_240 }),
    ...(body.deb ? { deb: { ...body.deb, mirror: formatMirror.deb } } : {}),
  }));
  const section = page.locator('main quader-disclosure').filter({ has: page.locator('quader-mirror-settings') });
  await section.locator('.toggle').first().click();
  // The opening section moves the line of its pass: the press waits for it (Q-UI-2584).
  await settleAct(page);
  const help = section.locator('[data-testid="mirror-pass"] quader-help button');
  // In the middle of the window, so that the whole line and what the pass has stored show at 390 px too.
  await help.evaluate((e) => e.scrollIntoView({ block: 'center' }));
  await help.click();
  await expect(page.locator('quader-tooltip')).toBeVisible();
  // The line's spinner turns for as long as the pass reads, so only what ends is waited for.
  await page.evaluate(() =>
    Promise.all(document.getAnimations().filter((a) => a.effect?.getComputedTiming().iterations !== Infinity).map((a) => a.finished.catch(() => undefined))),
  );
  yield '';
}

/** The format's own mirror members of a stored mirror (R-OCI-026, R-DEB-024): what the seed's remotes never store. */
const formatMirror: { readonly oci: NonNullable<Schema<'OciSettings'>['mirror']>; readonly deb: NonNullable<Schema<'DebSettings'>['mirror']> } = {
  oci: { tags: ['1.*', 'stable', 'latest'], excludeTags: ['*-rc*', '*-debug'] },
  deb: { suites: ['bookworm', 'bookworm-updates', 'bookworm-security'], components: ['main', 'contrib'], architectures: ['amd64', 'arm64'], translations: ['en', 'de'], sources: false },
};

/**
 * The repository's answer as a remote in the mode mirror: its mirror's settings as the server returns them (every member, R-REPO-050),
 * with `change` over them. An answer without them is left as it is, and the walk's wait for the mirror's state says so.
 */
function mirrored(body: Schema<'Repository'>, change: Partial<Schema<'MirrorSettings'>> = {}): Schema<'Repository'> {
  const remote = body.remote;
  if (!remote?.mirror) return body;
  return { ...body, remote: { ...remote, mode: 'mirror', mirror: { ...remote.mirror, ...change } } };
}

/**
 * A remote of a format with mirror settings of its own (an OCI and a Debian remote), stored in the mode mirror (section 12, part C; W-24):
 * first a bounded mirror (packages to mirror, a storage limit and the format's own members) between two passes, then a mirror of the
 * well-known registry stored without its bound, as **No bound** with **Run a pass now** disabled. The seed stores neither (no mirror runs
 * on the render stack): the repository's answer is changed in the browser and the status is the server's answer for one; nothing is
 * saved.
 */
async function* storedMirror(page: Page): AsyncGenerator<string> {
  const repo = `**/api/v1/projects/${otherProject}/repositories/${new URL(page.url()).pathname.split('/').at(-2)}`;
  const section = page.locator('main quader-disclosure').filter({ has: page.locator('quader-mirror-settings') });
  const stored = (bounded: boolean) => (body: Schema<'Repository'>): Schema<'Repository'> => {
    const oci = body.format === 'oci';
    const own = oci && body.oci ? { oci: { ...body.oci, mirror: formatMirror.oci } } : body.deb ? { deb: { ...body.deb, mirror: formatMirror.deb } } : {};
    return {
      ...mirrored(body, bounded ? { include: oci ? ['library/nginx', 'library/postgres', 'bitnami/*'] : ['nginx*', 'postgresql-16*'], maxBytes: 10_737_418_240 } : { include: [], maxBytes: null }),
      ...own,
    };
  };
  const open = async (state: string): Promise<void> => {
    // The section's own toggle, by its place: the German pass walks the same page (Q-UI-1048).
    await section.locator('.toggle').first().click();
    await expect(section.locator(`[data-testid="mirror-state"][data-state="${state}"]`)).toBeVisible();
    await expect(section.locator('quader-format-settings')).toBeVisible();
    await page.evaluate(() => Promise.all(document.getAnimations().map((a) => a.finished.catch(() => undefined))));
  };
  await page.route(`${repo}/mirror`, (route) => answer<'MirrorStatus'>(route, scheduledStatus));
  await reloadWith<'Repository'>(page, repo, stored(true));
  await open('scheduled');
  yield 'stored';
  await page.unroute(`${repo}/mirror`);
  await page.route(`${repo}/mirror`, (route) => answer<'MirrorStatus'>(route, unboundedStatus));
  await reloadWith<'Repository'>(page, repo, stored(false));
  await open('unbounded');
  await expect(section.locator('quader-mirror-status .split .btn-confirm').first()).toBeDisabled();
  yield 'stored-unbounded';
}

/**
 * A service account's page (R-UI-181) as it opens, with its technical tokens (an active one, one with a long name, an expired and a
 * revoked one in the seed), a token's description being edited and its removal being confirmed, then the create form of a technical
 * token with its name first, where the caller may create one.
 */
async function* technicalTokens(page: Page): AsyncGenerator<string> {
  await expect(page.locator('main quader-technical-token-table tbody tr').first()).toBeVisible();
  yield '';
  // A token's own changes from its row's menu (G5-51), where the caller may make them: the dialog of its description, then the
  // confirmation of its removal; each is cancelled, nothing is saved.
  const menu = page.locator('main quader-technical-token-table').first().locator('td.actions button[aria-haspopup]');
  if ((await menu.count()) > 0) {
    await menu.first().click();
    await page.getByRole('menuitem', { name: ui('tt-table.edit-description', locale) }).click();
    const dialog = page.getByRole('dialog');
    await expect(dialog.getByRole('textbox')).toBeVisible();
    yield 'description';
    await dialog.getByRole('button', { name: ui('tt-desc.cancel', locale) }).click();
    await expect(dialog).toHaveCount(0);
    await menu.first().click();
    await page.getByRole('menuitem', { name: ui('tt-table.delete', locale) }).click();
    await expect(dialog.getByRole('button', { name: ui('tt.delete-confirm', locale) })).toBeVisible();
    yield 'delete';
    await dialog.getByRole('button', { name: ui('confirm.cancel', locale) }).click();
    await expect(dialog).toHaveCount(0);
  }
  // The rule dialog of a token's limit, at the account's place (R-UI-181): its limit opens Set limit for a token without a rule.
  const setLimit = page.locator('main quader-technical-token-table').first().getByRole('button', { name: new RegExp(ui('tt-table.set-limit', locale)) });
  if ((await setLimit.count()) > 0) {
    await setLimit.first().click();
    const dialog = page.getByRole('dialog');
    await expect(dialog.getByRole('combobox', { name: ui('limits.rule.profile', locale) })).toBeVisible();
    yield 'set-limit';
    await dialog.getByRole('button', { name: ui('limits.cancel', locale) }).click();
    await expect(dialog).toHaveCount(0);
  }
  const create = page.locator('main').getByRole('button', { name: ui('tt.create', locale) });
  if ((await create.count()) === 0) return;
  await create.click();
  await expect(page.locator('main quader-token-form input[name="name"]')).toBeVisible();
  yield 'new-token';
}

/** A name that begins with the words of the pages (a control whose name goes on with a count, a value or a sentence). */
function opening(words: string): RegExp {
  return new RegExp(`^${words.trim().replace(/[.*+?^${}()|[\]\\]/g, '\\$&')}`);
}

/**
 * A section of a settings page by its own head, not by its text: a filter on the text takes every fold that holds the words, a
 * closed one too, and the level Internal's sentence in the fold Wiki visibility names service accounts. The head is the label of
 * the section's toggle; a note after it ("2 rules") does not change it.
 */
function sectionHeaded(page: Page, heading: string): { readonly section: Locator; readonly toggle: Locator } {
  const toggle = page.locator('main quader-disclosure .toggle').filter({ has: page.getByText(heading, { exact: true }) });
  return { section: toggle.locator('xpath=ancestor::quader-disclosure[1]'), toggle };
}

/** A repository's settings with its section Service accounts open, then its create dialog with the rights (R-UI-181). */
async function* repositoryAccounts(page: Page): AsyncGenerator<string> {
  const { section, toggle } = sectionHeaded(page, ui('repo.settings.service-accounts', locale));
  await toggle.click();
  await expect(toggle).toHaveAttribute('aria-expanded', 'true');
  await expect(section.locator('quader-repository-service-accounts tbody tr').first()).toBeVisible();
  await page.evaluate(() => Promise.all(document.getAnimations().map((a) => a.finished.catch(() => undefined))));
  yield '';
  await section.getByRole('button', { name: ui('repo-sas.add', locale) }).click();
  await expect(page.locator('quader-service-account-create-dialog .rights')).toBeVisible();
  yield 'new-account';
}

/** The closed Visibility section of a project's settings page, opened: where the level of a project is chosen (R-UI-054). */
async function* visibilityOpen(page: Page): AsyncGenerator<string> {
  yield '';
  await sectionHeaded(page, ui('project.visibility', locale)).toggle.click();
  await expect(page.locator('main quader-visibility-level').first()).toBeVisible();
  yield 'visibility';
}

/**
 * The visibility settings of the installation (R-UI-140): the section is open as the page opens, with the default project
 * visibility and the restricted levels; then Public is ticked as restricted, which turns the default's option Public off with its
 * reason. Nothing is saved.
 */
async function* restrictedLevels(page: Page): AsyncGenerator<string> {
  await expect(page.locator('main quader-restricted-levels')).toBeVisible();
  yield '';
  // Public by its place: the last of the levels, the value of its option.
  await page.locator('main quader-restricted-levels input[type="checkbox"]').last().check();
  await expect(page.locator('main quader-visibility-level input[type="radio"][value="public"]')).toBeDisabled();
  yield 'restricted';
}

/**
 * **Settings › General › Theme** (R-UI-294) opened alone, for a theme a provisioning pipeline set (terraform-provider.md R-TFP-013). The
 * marker is put into the real answer in the browser: the seeded pipeline is narrowed to one project and could not set the theme.
 */
async function* managedTheme(page: Page): AsyncGenerator<string> {
  const lastWrite = new Date(Date.now() - 3 * 3600 * 1000).toISOString();
  await reloadWith<'ThemeSetting'>(page, '**/api/v1/system/theme', (body) => ({
    ...body,
    managedBy: { principal: `ci:${ciIssuer}/provisioning:installation-settings`, lastWrite },
  }));
  const section = page.locator('main quader-disclosure').filter({ has: page.locator('form[data-agent-form="putSystemTheme"]') });
  await section.locator('.toggle').click();
  await expect(section.locator('.toggle')).toHaveAttribute('aria-expanded', 'true');
  await settleAct(page);
  yield 'managed';
}

/**
 * The contact address of Settings › General (R-REPO-11280): the section open with none set, an entry the server refuses at its field,
 * the address saved, and the folded section that names it. The save is answered in the browser, so the profile sends no address.
 */
async function* contactAddress(page: Page): AsyncGenerator<string> {
  const form = page.locator('form[data-agent-form="putUpstreamContact"]');
  const section = page.locator('main quader-disclosure').filter({ has: form });
  const field = form.locator('input[name="upstreamContact"]');
  await section.locator('.toggle').click();
  await expect(section.locator('.toggle')).toHaveAttribute('aria-expanded', 'true');
  await settleAct(page);
  yield 'open';
  await field.fill('ops');
  await form.locator('button[type="submit"]').click();
  await expect(form.locator('.field-error')).toBeVisible();
  await settleAct(page);
  yield 'refused';
  const address = 'registry-contact@acme.example';
  await page.route('**/api/v1/system/upstream-contact', (route) =>
    route.request().method() === 'PUT'
      ? answer<'UpstreamContact'>(route, { address, registries: [{ id: 'packagist', displayName: 'Packagist' }] })
      : route.fallback(),
  );
  await field.fill(address);
  await form.locator('button[type="submit"]').click();
  await expect(form.locator('button[type="submit"]')).toBeDisabled();
  await expect(form.locator('.field-error')).toHaveCount(0);
  await settleAct(page);
  yield 'saved';
  await section.locator('.toggle').click();
  await expect(section.locator('.toggle')).toHaveAttribute('aria-expanded', 'false');
  await settleAct(page);
  yield 'folded';
  await page.unroute('**/api/v1/system/upstream-contact');
}

/**
 * The caller's visibility choices with the level Internal restricted, answered in the browser from the real answer, so that whether
 * the caller is an administrator stays the server's (R-UI-141). The page is loaded again, because the forms read the choices once.
 */
async function restrictInternal(page: Page): Promise<void> {
  await page.route('**/api/v1/visibility-choices', (route) => amend<'VisibilityChoices'>(route, { restrictedLevels: ['internal'] }));
  // The reloaded form is used once its calls are answered: a project chosen while the page was still loading stood on "Choose a
  // project" again afterwards, and the walk waited for a key in vain.
  const answered = page.waitForResponse('**/api/v1/visibility-choices');
  await page.reload();
  await answered;
  await page.waitForLoadState('networkidle');
}

/**
 * **Settings › Malware scanning** (R-MAL-023, R-MAL-041): as seeded (the switch off, the backlog of the seed's files without a verdict, a
 * current database, two scanners, a controller that has not run: the profile runs no scanner); the scan controller at work with three
 * replicas working, one paused for a signature reload and one resting, its queue of 20 opened and the replicas' calls opened; the same far
 * behind its backlog, with the advice to add replicas; the rescans opened; an idle controller; the question before the switch goes on with
 * a backlog; a database four days old whose updates fail, a backlog of tens of thousands, no scanner ready and an installation without
 * internet with its commands; no database yet and the switch on; the scanning off in the configuration.
 */
async function* malwareSettings(page: Page): AsyncGenerator<string> {
  // The controls by their place, not their words: the German pass walks the page too (UI_RENDERS_LOCALE=de).
  const settings = '**/api/v1/malware/settings';
  const controller = '**/api/v1/malware/controller';
  const database = page.locator('main h2#malware-database');
  const downloads = page.locator('main section[aria-labelledby="malware-downloads"]');
  await expect(database).toBeVisible();
  yield '';
  // The controller at work (R-MAL-041, R-UI-257): the replicas' calls name rows of its queue, so Working on names their files.
  await changeAnswer<'ScannerList'>(page, '**/api/v1/system/scanners', scannersWithCalls);
  await reloadWith<'MalwareController'>(page, controller, controllerAtWork(false));
  await expect(page.locator('main [data-testid="malware-controller-stopped"]')).toBeVisible();
  yield 'controller';
  await page.locator('main quader-malware-controller quader-disclosure.queue button.inline-toggle').click();
  await expect(page.locator('main [data-testid="malware-queue"] tbody tr').first()).toBeVisible();
  // The opening queue moves the replicas' fold: the press waits for it (Q-UI-2584).
  await settleAct(page);
  const clamavFold = page.locator('main quader-scanner-replicas quader-disclosure button.inline-toggle').first();
  await clamavFold.click();
  await expect(clamavFold).toHaveAttribute('aria-expanded', 'true');
  yield 'queue';
  await reloadWith<'MalwareController'>(page, controller, controllerAtWork(true));
  await expect(page.locator('main [data-testid="malware-controller-advice"]')).toBeVisible();
  yield 'behind';
  await page.locator('main [data-testid="malware-rescans"] button.toggle').click();
  await expect(page.locator('main [data-testid="malware-rescans"] input[name="recent"]')).toBeVisible();
  yield 'rescans';
  await reloadWith<'MalwareController'>(page, controller, controllerIdle);
  await expect(page.locator('main [data-testid="malware-controller"]')).toHaveAttribute('data-state', 'idle');
  yield 'idle';
  await page.unroute(controller);
  await page.unroute('**/api/v1/system/scanners');
  await page.reload();
  await expect(database).toBeVisible();
  // The replicas of malware-scanner-clamav under the summary, and those of the updater malware-updater-freshclam, the folds opened
  // (R-OPS-048, Q-UI-897, Q-UI-913).
  const folds = page.locator('main quader-scanner-replicas quader-disclosure button.inline-toggle');
  for (const fold of await folds.all()) {
    await fold.click();
    await expect(fold).toHaveAttribute('aria-expanded', 'true');
    // A fold that opens moves the next one down: its click waits for the end of it.
    await page.evaluate(() => Promise.all(document.getAnimations().map((a) => a.finished.catch(() => undefined))));
  }
  yield 'scanners';
  // The question before the switch goes on (R-MAL-019): with a counted backlog, and before the controller counted it (Q-UI-1519). The
  // profile's controller counts on its own, so both are its answer changed in the browser, the switch off.
  for (const [state, backlog] of [
    ['confirm', { unchecked: 48213, notCheckable: 1207 }],
    ['confirm-uncounted', null],
  ] as const) {
    await reloadWith<'MalwareSettings'>(page, settings, (b) => ({ ...b, onlyChecked: false, backlog, backlogAt: backlog ? b['backlogAt'] : null }));
    await downloads.getByRole('checkbox').check();
    await downloads.locator('button[type="submit"]').click();
    const dialog = page.getByRole('dialog');
    await expect(dialog).toBeVisible();
    yield state;
    await page.keyboard.press('Escape');
    await expect(dialog).toBeHidden();
  }
  await reloadWith<'MalwareSettings'>(page, settings, (b) => ({
    ...b,
    backlog: { unchecked: 48213, notCheckable: 1207 },
    database: {
      version: 'main-62.daily-27832.bytecode-339',
      builtAt: new Date(Date.now() - 4 * 86_400_000).toISOString(),
      importedAt: new Date(Date.now() - 4 * 86_400_000 + 3_600_000).toISOString(),
      stale: true,
      repository: 'upstream/clamav',
      source: 'repository',
      sourceRepository: 'ops/clamav-db',
      lastError: {
        code: 'database_missing',
        detail: 'The repository ops/clamav-db holds no main.cvd, daily.cvd or bytecode.cvd at its root.',
        at: new Date(Date.now() - 25 * 60_000).toISOString(),
        failures: 12,
      },
    },
  }));
  await expect(page.locator('main section[aria-labelledby="malware-database"] quader-code-window')).toBeVisible();
  yield 'stale';
  await reloadWith<'MalwareSettings'>(page, settings, (b) => ({
    ...b,
    onlyChecked: true,
    backlog: { unchecked: 0, notCheckable: 0 },
    database: { ...b.database, version: null, builtAt: null, importedAt: null, stale: false, lastError: null },
  }));
  await expect(page.locator('main [data-testid="malware-db-none"]')).toBeVisible();
  yield 'none';
  // No malware scanner replica: the profile's own answer, in which no scanner is configured (R-OPS-048).
  const scanners = '**/api/v1/system/scanners';
  await reloadWith<'ScannerList'>(page, scanners, (b) => ({ ...b, items: [] }));
  await expect(page.locator('main [data-testid="scanners-none-clamav"]')).toBeVisible();
  // Before the first set and with no updater configured, the database part says why none arrives (Q-UI-1003).
  await expect(page.locator('main [data-testid="malware-db-no-updater"]')).toBeVisible();
  yield 'scanners-none';
  await page.unroute(scanners);
  await reloadWith<'MalwareSettings'>(page, settings, (b) => ({ ...b, enabled: false }));
  await expect(page.locator('main [data-testid="malware-off"]')).toBeVisible();
  yield 'off';
  await page.unroute(settings);
}

/**
 * The malware view of the security dashboard (R-MAL-025) as the instance auditor: the finds as they open (one find in three
 * repositories, a long signature in a long path, the unscannable, failed and released ones); the first find opened to its files; the
 * drawer; the release dialog of the find in three repositories, sent without a reason; the empty list.
 */
async function* malwareFinds(page: Page): AsyncGenerator<string> {
  // The controls by their place, not their words: the German pass walks the page too (UI_RENDERS_LOCALE=de).
  await expect(page.locator('main quader-malware-finds > quader-data-table tbody tr').first()).toBeVisible();
  yield '';
  // How current the checks are (R-MAL-041, R-UI-257): the profile's controller never counts, so the page opens with "Not counted yet";
  // the four classes and the 20 checks made longest ago are the real answer changed in the browser, the fold opened.
  const coverage = '**/api/v1/malware/coverage';
  await reloadWith<'MalwareCoverage'>(page, coverage, coverageCounted);
  await page.locator('main [data-testid="malware-coverage"] quader-disclosure button.inline-toggle').click();
  await expect(page.locator('main [data-testid="malware-oldest"] tbody tr').first()).toBeVisible();
  yield 'coverage';
  await page.unroute(coverage);
  await page.reload();
  await expect(page.locator('main quader-malware-finds > quader-data-table tbody tr').first()).toBeVisible();
  await page.locator('main .name-cell button[aria-controls^="find-"][aria-expanded="false"]').first().click();
  await expect(page.locator('main .collapse-region.open .find-items li').first()).toBeVisible();
  yield 'opened';
  await page.locator('main .name-cell button[aria-controls^="find-"][aria-expanded="true"]').first().click();
  await page.locator('main .filter-toggle').first().click();
  const drawer = page.getByRole('dialog');
  await expect(drawer.locator('form.filter-form')).toBeVisible();
  yield 'filters';
  await page.keyboard.press('Escape');
  await expect(drawer).toBeHidden();
  // The find in three repositories by its file's name, which is data.
  const eicar = page.locator('main quader-malware-finds tbody tr', { has: page.locator('.find-name', { hasText: /^eicar\.com\.txt$/ }) });
  await eicar.first().locator('td.actions button').click();
  const dialog = page.getByRole('dialog');
  await dialog.locator('button[type="submit"]').click();
  await expect(dialog.locator('textarea[name="reason"]')).toHaveAttribute('aria-invalid', 'true');
  yield 'release';
  await page.keyboard.press('Escape');
  await expect(dialog).toBeHidden();
  await reloadWith<'MalwareFindPage'>(page, '**/api/v1/malware/finds?**', () => ({ items: [], nextCursor: null }));
  await expect(page.locator('main quader-malware-finds quader-empty-state')).toBeVisible();
  yield 'empty';
  await page.unroute('**/api/v1/malware/finds?**');
}

/** A version's states at its page (R-MAL-024): the infected tarball, the unscannable one its strict repository refuses, a clean one, one that waits. */
async function* malwareVersions(page: Page): AsyncGenerator<string> {
  await expect(page.locator('main [data-testid="malware-banner"]')).toBeVisible();
  yield '';
  for (const [version, state] of [
    ['2.4.0-rc.1', 'unscannable'],
    ['2.2.0', 'clean'],
    ['2.5.0-next.1', 'pending'],
  ] as const) {
    await page.goto(`${ver(P, malwarePackage, version)}?tab=files`);
    await expect(page.locator('main .malware-cell [data-testid="malware-mark"]:visible').first()).toBeVisible();
    yield state;
  }
}

/**
 * A version whose tarball holds a Go program past clamd's scan-size limit (Q-MAL-105): the banner and the cell as they open, then the
 * cell's mark opened (R-UI-256) with its Technical details unfolded. By place, not by words: the German pass walks it too.
 */
async function* malwareLimitVersion(page: Page): AsyncGenerator<string> {
  await expect(page.locator('main [data-testid="malware-banner"]')).toBeVisible();
  yield '';
  await page.locator('main .malware-cell [data-testid="malware-mark"]:visible').first().click();
  const card = page.locator('.cdk-overlay-container [data-testid="malware-details"]');
  await card.locator('quader-technical-details button').first().click();
  await expect(card.locator('[data-testid="technical-details"]').first()).toBeVisible();
  yield 'details';
}

/**
 * The find of that Go program in the malware view (Q-UI-1206): the row, the row opened with the scanner's text unfolded, and the
 * release dialog with the false alarm and its Technical details unfolded. By place, not by words: the German pass walks it too.
 */
async function* malwareLimitFind(page: Page): AsyncGenerator<string> {
  // The finds' own table: the coverage's fold above it (W36-P6) holds a table of its own, closed.
  await expect(page.locator('main quader-malware-finds > quader-data-table tbody tr').first()).toBeVisible();
  yield '';
  await page.locator('main .name-cell button[aria-controls^="find-"][aria-expanded="false"]').first().click();
  // The opening row moves its details' toggle: the press waits for it (Q-UI-2584).
  await settleAct(page);
  await page.locator('main .find-detail quader-technical-details button').first().click();
  await expect(page.locator('main .find-detail [data-testid="technical-details"]')).toBeVisible();
  yield 'opened';
  await page.locator('main .name-cell button[aria-controls^="find-"][aria-expanded="true"]').first().click();
  await settleAct(page);
  await page.locator('main td.actions button').first().click();
  const dialog = page.locator('.cdk-overlay-container [role="dialog"]');
  await expect(dialog.locator('[data-testid="release-false-alarm"]')).toBeVisible();
  // The dialog takes its place once its content has loaded: the press waits for it.
  await settleAct(page);
  await dialog.locator('quader-technical-details button').click();
  await expect(dialog.locator('[data-testid="technical-details"]')).toBeVisible();
  yield 'release';
  await page.keyboard.press('Escape');
  await expect(dialog).toBeHidden();
}

/** A file's fact at its page (R-MAL-024): a long signature in an archive's member, a release, a file that waits. */
async function* malwareFiles(page: Page): AsyncGenerator<string> {
  await expect(page.locator('main [data-testid="malware-fact"]')).toBeVisible();
  yield '';
  for (const [file, state] of [
    ['nightly-build-cache.tar.zst', 'released'],
    ['README.md', 'pending'],
  ] as const) {
    await page.goto(`${P}/repositories/assets/files/${quarantine}/${file}`);
    await expect(page.locator('main [data-testid="malware-fact"]')).toBeVisible();
    yield state;
  }
}

/**
 * The repository's section **Malware scan** (R-MAL-020): opened on the strict npm repository (its Owner cannot switch it off, an
 * administrator can), then with the installation's switch on, which makes it checked and read-only.
 */
async function* malwareSection(page: Page): AsyncGenerator<string> {
  // The section by its component, not its heading: the German pass walks the page too (UI_RENDERS_LOCALE=de).
  await openSectionOf(page, 'quader-repository-malware');
  yield '';
  await reloadWith<'MalwareSwitch'>(page, '**/api/v1/malware/switch', (b) => ({ ...b, onlyChecked: true }));
  await openSectionOf(page, 'quader-repository-malware');
  await expect(page.locator('main quader-repository-malware .check-row input[aria-disabled="true"]')).toBeVisible();
  yield 'installation-on';
  await page.unroute('**/api/v1/malware/switch');
}

/**
 * **Keep a copy of every downloaded artifact** in the closed section Cache of a remote's settings (R-REPO-044, Q-UI-2114): as stored,
 * checked and free, and its help pinned, which names the format's own cost (Q-UI-2177); the section's sentence names what the format's
 * cache holds (Q-UI-2098). With `gate`, the image gate of an OCI remote (`vulnerabilities.onMissingData: block`, repositories-and-proxy.md
 * Q-REPO-617) holds the box checked and read-only, its reason pinned. Then the remote as it passes its artifacts through
 * (`cache.storeArtifacts: false`): every section open, the choices that need a stored copy held with the reason, each reason pinned.
 * The repository's read is answered in the browser, so the seed's repository stays as it is.
 */
function keepCopySection(doc: string, gate = false): Screen['walk'] {
  return async function* (page) {
    // The section by its component, not its heading: the German pass walks the page too (UI_RENDERS_LOCALE=de).
    await openSectionOf(page, 'quader-remote-cache-invalidation');
    yield '';
    await pinned(page, page.locator('main quader-remote-cache-invalidation [data-testid="cache-store"] button.help-sign'));
    yield 'help';
    await page.keyboard.press('Escape');
    if (gate) {
      await reloadWith<'Repository'>(page, doc, (body) => ({
        ...body,
        vulnerabilities: { enabled: true, matchPublicAdvisories: 'auto', blockMalicious: true, onMissingData: 'block' },
      }));
      await openSectionOf(page, 'quader-remote-cache-invalidation');
      await pinned(page, page.locator('main quader-remote-cache-invalidation .check-row input[aria-disabled="true"]'));
      yield 'image-gate';
      await page.keyboard.press('Escape');
      await page.unroute(doc);
    }
    await reloadWith<'Repository'>(page, doc, (body) => {
      const remote = body.remote;
      return remote?.cache ? { ...body, remote: { ...remote, cache: { ...remote.cache, storeArtifacts: false } } } : body;
    });
    for await (const step of allSections(page)) if (step === 'sections') yield 'passes-through';
    for (const section of ['malware', 'vulnerabilities', 'signatures'] as const) {
      const held = page.locator(`main quader-repository-${section} .check-row input[aria-disabled="true"]`);
      if ((await held.count()) === 0) continue;
      await pinned(page, held.first());
      yield `no-copy-${section}`;
      await page.keyboard.press('Escape');
    }
    await page.unroute(doc);
  };
}

/** Taps a control whose tooltip pins on a tap (a help sign, an unavailable control) and waits for the bubble. */
async function pinned(page: Page, control: Locator): Promise<void> {
  await control.scrollIntoViewIfNeeded();
  // A forced tap: the bubble of an unavailable control pins on its click, which the check of what is under the pointer can refuse.
  await control.click({ force: true });
  await expect(page.locator('.cdk-overlay-container quader-tooltip')).toBeVisible();
}

/**
 * The section **Vulnerability scanning** of a repository's settings (R-VULN-002, Q-UI-1880), opened by the fragment the report's reasons
 * link with (Q-UI-1881): the defaults in the fields; for the project's Owner the loosening choices read-only with whom to ask. Then, for
 * the administrator, the server's weakening refusal at the field it names, as it stands when the caller's capabilities changed after the
 * page loaded; the answer is the walk's, so the seed's repository stays as it is.
 */
async function* vulnerabilitySection(page: Page): AsyncGenerator<string> {
  const section = page.locator('main quader-repository-vulnerabilities');
  await expect(section.locator('quader-disclosure button.toggle').first()).toHaveAttribute('aria-expanded', 'true');
  await page.evaluate(() => Promise.all(document.getAnimations().map((a) => a.finished.catch(() => undefined))));
  yield '';
  const never = section.locator('input[type="radio"][value="never"]');
  if (await never.isDisabled()) return;
  const stored = `**/api/v1/projects/${mainProject}/repositories/npm-internal`;
  await page.route(stored, (route) =>
    route.request().method() === 'PATCH'
      ? problem(route, {
          type: 'about:blank',
          title: 'Forbidden',
          status: 403,
          code: 'vulnerability_weakening_refused',
          detail: 'Weakening the vulnerability scanning of a repository needs repositories:write-config or vulnerabilities:triage.',
        })
      : route.fallback(),
  );
  await never.check();
  await section.locator('button[type="submit"]').click();
  await expect(section.locator('.field-error')).toBeVisible();
  yield 'refused';
  await page.unroute(stored);
}

// >>> download-links
/** Opens the closed section that the component `host` is, found by its tag and not its heading, and waits for its fold to end. */
async function openSectionOf(page: Page, host: string): Promise<void> {
  const toggle = page.locator(`main ${host} quader-disclosure button.toggle`).first();
  await toggle.click();
  await expect(toggle).toHaveAttribute('aria-expanded', 'true');
  await page.evaluate(() => Promise.all(document.getAnimations().map((a) => a.finished.catch(() => undefined))));
}

/** Opens the closed section headed `heading` and waits for its fold to end. */
async function openHeaded(page: Page, heading: string): Promise<void> {
  const { toggle } = sectionHeaded(page, heading);
  await toggle.click();
  await expect(toggle).toHaveAttribute('aria-expanded', 'true');
  await page.evaluate(() => Promise.all(document.getAnimations().map((a) => a.finished.catch(() => undefined))));
}

/**
 * **Settings › Storage** (R-UI-200): as the stack answers (the switch off, the profile's one connection); Details open; a test link of
 * the connection's endpoint; the switch on with that connection; four connections of which one failed its link check and
 * two are encrypted, one a Bastion reads and one under a host of Quader it cannot (Q-UI-990), Details open; the encrypted one's test link
 * (Q-UI-958); no connection that can serve a link (an address under
 * a host of Quader and an encrypted one);
 * a link life and an address the page refuses at their fields before it sends. Nothing is saved.
 */
async function* storageSettings(page: Page): AsyncGenerator<string> {
  const settings = '**/api/v1/download-links/settings';
  await expect(page.getByRole('heading', { name: ui('links.heading', locale) })).toBeVisible();
  yield '';
  await openHeaded(page, 'Details');
  yield 'details';
  // A test writes a probe to the object store: the walk answers it as the API does, with a link at the address that was sent.
  const test = '**/api/v1/download-links/test';
  await page.route(test, (route) => {
    const { publicAddress } = route.request().postDataJSON() as Schema<'DownloadLinkTestRequest'>;
    const url = `${publicAddress}/quader-blobs/quader/_probe/link-test-4f1c?X-Amz-Expires=60&X-Amz-Signature=5e3d`;
    return answer<'DownloadLinkTest'>(route, { url, expiresAt: new Date(Date.now() + 60_000).toISOString(), command: `curl -fsS '${url}'` });
  });
  await page.getByRole('button', { name: opening(ui('links.test', locale)) }).first().click();
  await expect(page.locator('main [data-testid^="links-test-"] quader-address-field').first()).toBeVisible();
  yield 'test';
  await reloadWith<'DownloadLinkSettings'>(page, settings, (b) => ({ ...b, enabled: true }));
  await expect(page.locator('main [data-testid="links-status"] .ok')).toBeVisible();
  yield 'on';
  const plain = (name: string, endpoint: string, over: Partial<Schema<'DownloadLinkSettings'>['connections'][number]> = {}): Schema<'DownloadLinkSettings'>['connections'][number] => ({
    name, encrypted: false, endpoint, publicAddress: null, usable: true, reasons: [], handoverUsable: true, handoverReasons: [], ...over,
  });
  await reloadWith<'DownloadLinkSettings'>(page, settings, (b) => ({
    ...b,
    enabled: true,
    minSize: 16 * 1048576,
    connections: [
      plain('default', 'https://s3.eu-central-1.example.com', { publicAddress: 'https://objects.example.com' }),
      plain('archive', 'https://objects.archive.internal.example.com', {
        encrypted: true, usable: false, reasons: [{ code: 'encrypted', detail: null }],
      }),
      plain('eu-backup-frankfurt', 'https://s3.backup.eu-central-2.example.net', {
        usable: false, handoverUsable: false,
        reasons: [{ code: 'link_check_failed', detail: "the link answered 403 with 0 bytes, want 200 with the probe's 2048", check: forbiddenLink }],
        handoverReasons: [{ code: 'link_check_failed', detail: "the link answered 403 with 0 bytes, want 200 with the probe's 2048", check: forbiddenLink }],
      }),
      // An encrypted connection a Bastion cannot read: its sentence and why a Bastion cannot stand under its field (Q-UI-990).
      plain('vault-eu-west', 'https://vault.s3.quader.example.com', {
        encrypted: true, usable: false, handoverUsable: false,
        reasons: [{ code: 'encrypted', detail: null }, { code: 'quader_host', detail: 'quader.example.com' }],
        handoverReasons: [{ code: 'quader_host', detail: 'quader.example.com' }],
      }),
    ],
  }));
  await openHeaded(page, 'Details');
  yield 'several';
  // The encrypted connection's test link, for a Bastion's network (R-STOR-096, Q-UI-958).
  await page.getByRole('button', { name: `${ui('links.test', locale)} (archive)` }).click();
  await expect(page.locator('main [data-testid="links-test-archive"] quader-address-field')).toBeVisible();
  yield 'encrypted-test';
  await page.unroute(test);
  await reloadWith<'DownloadLinkSettings'>(page, settings, (b) => ({
    ...b,
    enabled: true,
    connections: [
      plain('default', 'https://s3.localhost:8443', { usable: false, reasons: [{ code: 'quader_host', detail: 'localhost' }] }),
      plain('archive', 'https://objects.archive.internal.example.com', { encrypted: true, usable: false, reasons: [{ code: 'encrypted', detail: null }] }),
    ],
  }));
  await expect(page.locator('main [data-testid="links-none"]')).toBeVisible();
  yield 'none';
  await page.unroute(settings);
  await page.reload();
  await page.waitForLoadState('networkidle');
  await openHeaded(page, 'Details');
  await page.locator('main #links-life').fill('5');
  await page.locator('main input[id^="links-address-"]').first().fill('http://objects.example.com/blobs');
  // By its whole name: the page's section Untagged images has a Save changes of its own.
  await page.getByRole('button', { name: ui('links.save', locale) + ui('links.save-for', locale), exact: true }).click();
  await expect(page.getByText(ui('links.life.invalid', locale))).toBeVisible();
  yield 'invalid';
}

/**
 * The repository's section **Download links** (R-UI-201, Q-UI-956) on an OCI repository: with the installation's switch off as the stack
 * has it (usable, with the sentence that the choice takes effect when an administrator switches links on), with the switch on, and on an
 * npm repository, not every client of which checks a digest (disabled, with its reason). Nothing is saved.
 */
async function* downloadLinksSection(page: Page): AsyncGenerator<string> {
  // The section by its component, not its heading: the German pass walks the page too (UI_RENDERS_LOCALE=de).
  await openSectionOf(page, 'quader-repository-download-links');
  await expect(page.locator('main [data-testid="repo-links-installation-off"]')).toBeVisible();
  yield '';
  const sw = '**/api/v1/download-links/switch';
  await reloadWith<'DownloadLinkSwitch'>(page, sw, (b) => ({ ...b, enabled: true }));
  await openSectionOf(page, 'quader-repository-download-links');
  await expect(page.locator('main [data-testid="repo-links-installation-on"]')).toBeVisible();
  yield 'on';
  await page.goto(`${P}/repositories/npm-internal/settings`);
  await page.waitForLoadState('networkidle');
  await openSectionOf(page, 'quader-repository-download-links');
  await expect(page.locator('main [data-testid="repo-links-not-applicable"]')).toBeVisible();
  yield 'not-applicable';
  await page.unroute(sw);
}
// <<< download-links

// >>> W68-A storage quotas
// ---- The storage quotas (storage.md R-STOR-029) ----

/**
 * A project's settings with **Details** open: **Size** against the project's storage quota with its meter (the seed's quotas.ts: the
 * main project at 85 %, the long one over its quota); for an administrator also the section **Storage quota** open with its field. The
 * sections are found by their place, not their words: the German pass walks it.
 */
async function* projectQuota(page: Page): AsyncGenerator<string> {
  const details = page.locator('main quader-disclosure').filter({ has: page.locator('dl.facts') }).locator('button.toggle').first();
  await expect(details).toBeVisible();
  if ((await details.getAttribute('aria-expanded')) !== 'true') await details.click();
  await expect(details).toHaveAttribute('aria-expanded', 'true');
  await expect(page.locator('main dl.facts [role="meter"]')).toBeVisible();
  await page.evaluate(() => Promise.all(document.getAnimations().map((a) => a.finished.catch(() => undefined))));
  yield '';
  if ((await page.locator('main quader-project-storage-quota').count()) === 0) return;
  await openSectionOf(page, 'quader-project-storage-quota');
  await expect(page.locator('main quader-project-storage-quota input[name="quota"]')).toBeVisible();
  yield 'quota';
}

/** A local repository's section **Storage quota** opened: its own quota near what it holds (the seed's 14 GiB of npm-internal). */
async function* repositoryQuota(page: Page): AsyncGenerator<string> {
  await openSectionOf(page, 'quader-repository-storage-quota');
  await expect(page.locator('main quader-repository-storage-quota input[name="quota"]')).toBeVisible();
  yield '';
}

/**
 * The line above a local repository's content near its quota (npm-internal at 89 % of its own); with bytes its cleanup rules' scheduled
 * deletions would free, and at 100 %, both from the real answer changed in the browser: the seed's few kilobytes hold no mark of size.
 */
async function* quotaNotice(page: Page): AsyncGenerator<string> {
  await expect(page.locator('main [data-testid="quota-notice"]')).toBeVisible();
  yield '';
  const url = `**/api/v1/projects/${mainProject}/repositories/npm-internal/storage-quota`;
  await reloadWith<'RepositoryStorageQuota'>(page, url, (b) => ({ ...b, scheduledBytes: Math.round(1.6 * 1024 ** 3) }));
  await expect(page.locator('main [data-testid="quota-notice"]')).toBeVisible();
  yield 'scheduled';
  await reloadWith<'RepositoryStorageQuota'>(page, url, (b) => ({ ...b, usedBytes: Math.round(14.2 * 1024 ** 3), reached: true, scheduledBytes: Math.round(1.6 * 1024 ** 3) }));
  await expect(page.locator('main [data-testid="quota-notice"]')).toBeVisible();
  yield 'reached';
  await page.unroute(url);
}

/**
 * An upload of the dialog Upload files refused by a storage quota (R-STOR-029, R-UI-216): the row's sentence names the repository, what it
 * holds and its quota, and **Details** opens every member of the answer. The answer is the walk's, in the server's words and members, so
 * the seed's repository stays as it is.
 */
async function* quotaUpload(page: Page): AsyncGenerator<string> {
  const limit = 384 * 1024 ** 2;
  const used = Math.round(384.5 * 1024 ** 2);
  await page.route('**/api/v1/projects/*/repositories/assets/content/**', (route) =>
    route.request().method() === 'PUT'
      ? problem(route, {
          type: 'about:blank',
          title: 'Quota exceeded',
          status: 507,
          code: 'quota_exceeded',
          detail: `The storage quota of the repository ${mainProject}/assets is reached: it holds 384.5 MiB of its quota of 384.0 MiB. The project's Owner can raise the repository's quota; deleting content or running its cleanup rules frees space.`,
          requestId: '01JF7Q4M2Z8Y6X5W4V3T2S1R0Q',
          quota: `${mainProject}/assets`,
          scope: 'repository',
          limitBytes: limit,
          usedBytes: used,
        }, { headers: { 'X-Request-Id': '01JF7Q4M2Z8Y6X5W4V3T2S1R0Q' } })
      : route.fallback(),
  );
  // walk-words: the icon's ligature, which no language translates.
  await page.locator('main .files-actions button.btn-default:has(.material-icons:text("upload"))').first().click();
  const dialog = page.getByRole('dialog');
  await dialog.locator('input[type=file]').setInputFiles([{ name: 'portal-assets-2.6.0.tar.gz', mimeType: 'application/gzip', buffer: Buffer.from('quota render') }]);
  await dialog.locator('.dialog-actions .btn-confirm').click();
  await expect(dialog.locator('.state.failed')).toBeVisible();
  yield '';
  await dialog.locator('button.details').click();
  await expect(page.locator('[data-testid="error-notice"]').last()).toBeVisible();
  yield 'details';
}
// <<< W68-A storage quotas

/** A repository's settings with Internal restricted: the Owner keeps the internal levels with a note, an administrator sees notes. */
async function* restrictedSettings(page: Page): AsyncGenerator<string> {
  await restrictInternal(page);
  await expect(page.locator('main quader-repository-visibility .note, main quader-repository-visibility .reason').first()).toBeVisible();
  yield '';
  await page.unroute('**/api/v1/visibility-choices');
}

/**
 * A change of a repository's visibility that the server refuses (R-UI-055): the level is lowered, which takes the wiki with it
 * behind its closed fold, and the save is answered in the browser with a field problem at each level. Each stands under its
 * group, the wiki's in its fold, which the answer opened. Nothing is saved.
 */
async function* visibilityRefused(page: Page): AsyncGenerator<string> {
  const block = page.locator('main quader-repository-visibility');
  await block.locator('quader-visibility-level').first().locator('input[type="radio"][value="private"]').check();
  const stored = `**/api/v1/projects/${mainProject}/repositories/npm-internal`;
  await page.route(stored, (route) =>
    route.request().method() === 'PATCH'
      ? problem(route, {
          type: 'about:blank',
          title: 'Unprocessable Entity',
          status: 422,
          code: 'validation_failed',
          detail: 'The repository document is not valid.',
          errors: [
            { pointer: '/visibility/artifacts', code: 'invalid_value', reason: 'above_project', detail: "The artifacts level is at most the project's level, private." },
            { pointer: '/visibility/wiki', code: 'invalid_value', reason: 'above_artifacts', detail: 'The wiki level is at most the artifacts level, private.' },
          ],
        })
      : route.fallback(),
  );
  await block.locator('button[type="submit"]').click();
  // the seed marks npm-internal as written by a provisioning pipeline (managed.ts), so lowering its level asks first (Q-TFP-12)
  await page.getByRole('dialog').getByRole('button', { name: ui('repo.visibility.lower-managed-confirm', locale) }).click();
  await expect(block.getByRole('button', { name: opening(ui('repo.visibility.wiki-fold', locale)) })).toHaveAttribute('aria-expanded', 'true');
  await expect(block.locator('.field-error')).toHaveCount(2);
  await page.evaluate(() => Promise.all(document.getAnimations().map((a) => a.finished.catch(() => undefined))));
  yield '';
  await page.unroute(stored);
}

/** The creation form with Internal restricted: the Owner sees it off with the reason, an administrator with a note (R-UI-141). */
async function* restrictedCreate(page: Page): AsyncGenerator<string> {
  await restrictInternal(page);
  await chooseProject(page);
  await expect(page.locator('#f-key')).not.toHaveValue('');
  await expect(page.locator('main quader-visibility-level .note, main quader-visibility-level .reason').first()).toBeVisible();
  yield '';
  await page.unroute('**/api/v1/visibility-choices');
}

/**
 * In the admin area the form starts without a project: choose the seed's, once the select offers it (R-UI-080). The select is held
 * while the projects load, so a choice is made only after the option is there.
 */
async function chooseProject(page: Page): Promise<void> {
  const project = page.locator('#f-project');
  if ((await project.count()) === 0) return;
  await expect(project.locator(`option[value="${mainProject}"]`)).toHaveCount(1);
  await project.selectOption(mainProject);
  await expect(project).toHaveValue(mainProject);
}

/**
 * The creation form of one format and class (R-UI-080 to R-UI-088): as it opens with the class chosen, a virtual repository with
 * two members, Advanced settings open, for a local one Show as API request open, and the key's error after a wrong key was typed
 * and left. Nothing is created.
 */
function createForm(cls: 'Local' | 'Remote' | 'Virtual'): Screen['walk'] {
  return async function* (page) {
    // The title's words ("New npm repository") are the page's spec's; the walk waits for the heading alone.
    await expect(page.locator('main h1')).toBeVisible();
    await chooseProject(page);
    if (cls !== 'Local') await page.locator(`main #class-${cls.toLowerCase()}`).check();
    await expect(page.locator('#f-key')).not.toHaveValue('');
    yield 'opened';
    if (cls === 'Virtual') {
      const available = page.locator('[data-testid="vm-available"] [role="option"]');
      const members = page.locator('[data-testid="vm-members"] [role="option"]');
      for (let i = 0; i < 2 && (await available.count()) > 0; i++) {
        await available.first().click();
        await page.getByRole('button', { name: ui('virtual.add', locale), exact: true }).click();
        // The added repository leaves the list of the available ones before the next is picked.
        await expect(members).toHaveCount(i + 1);
      }
      yield 'members';
    }
    await page.getByRole('button', { name: ui('repo.create.advanced', locale) }).click();
    await expect(page.locator('.advanced-settings .collapse-region.open')).toHaveCount(1);
    yield 'advanced';
    if (cls === 'Local') {
      // The request as the API takes it: the form's second closed section, with the chevron of every other one (Q-UI-552).
      await page.getByRole('button', { name: ui('repo.create.advanced', locale) }).click();
      // The closing section moves the next one's toggle: the press waits for it (Q-UI-2584).
      await settleAct(page);
      await page.getByRole('button', { name: ui('repo.review.api', locale) }).click();
      await expect(page.locator('.api-request .collapse-region.open')).toHaveCount(1);
      yield 'api-request';
    }
    await page.locator('#f-key').fill('A');
    await page.locator('#f-key').blur();
    await expect(page.locator('#e-key')).toBeVisible();
    yield 'key-error';
  };
}

/**
 * The creation form of a Hugging Face remote (formats/huggingface.md R-HF-014): the class remote chosen, it shows its upstream, the
 * preset Hugging Face pressed and the field of the optional access token; then its Upstream details with the largest file, the format
 * default in it, the cache periods and the background download; then the Advanced settings with the files a background download
 * fetches; then a token typed. Nothing is created; the Advanced settings are found by their message ID, so the German pass walks it.
 */
async function* modelCreateForm(page: Page): AsyncGenerator<string> {
  await expect(page.locator('main h1')).toBeVisible();
  await chooseProject(page);
  await page.locator('main #class-remote').check();
  await expect(page.locator('main #f-remote-url')).toHaveValue('https://huggingface.co/');
  yield 'opened';
  await page.locator('main quader-upstream-settings quader-disclosure.upstream-details button.inline-toggle').click();
  await expect(page.locator('main #f-remote-limits-maxArtifactBytes')).toBeVisible();
  await page.evaluate(() => Promise.all(document.getAnimations().map((a) => a.finished.catch(() => undefined))));
  yield 'upstream-details';
  await page.getByRole('button', { name: ui('repo.create.advanced', locale) }).click();
  await expect(page.locator('.advanced-settings .collapse-region.open')).toHaveCount(1);
  yield 'advanced';
  await page.locator('main #f-remote-password').fill('hf_render_example_token');
  yield 'token';
}

/**
 * The errors of the creation form (R-UI-086, R-UI-083): a key that a repository of the project already holds, named once the server
 * answered; then a create the server refuses with an error at an include pattern, routed in the browser, which opens the closed
 * Advanced settings and lists the field in the summary. Nothing is created.
 */
async function* createErrors(page: Page): AsyncGenerator<string> {
  await chooseProject(page);
  // The project's suggested key arrives first; a key typed before it would be typed into it.
  await expect(page.locator('#f-key')).not.toHaveValue('');
  await page.locator('#f-key').fill('npm-internal');
  await expect(page.locator('#e-key')).toHaveText(ui('repo.key.taken', locale));
  yield 'key-taken';
  await page.locator('#f-key').fill('renders-npm-refused');
  await page.getByRole('button', { name: ui('repo.create.advanced', locale) }).click();
  await page.locator('#f-includePatterns').fill('@acme/[');
  await page.getByRole('button', { name: ui('repo.create.advanced', locale) }).click();
  // The closing section moves Create repository up: its press waits for it (Q-UI-2584).
  await settleAct(page);
  await page.route('**/api/v1/projects/*/repositories', (route) =>
    route.request().method() === 'POST'
      ? problem(route, {
          type: 'about:blank',
          title: 'Unprocessable Entity',
          status: 422,
          code: 'validation_failed',
          detail: 'The repository document is not valid.',
          errors: [{ pointer: '/includePatterns/0', code: 'invalid_value', reason: 'pattern', detail: "the pattern '@acme/[' has an unclosed bracket" }],
        })
      : route.fallback(),
  );
  await page.getByRole('button', { name: ui('repo.wizard.create', locale) }).click();
  await expect(page.locator('main [role="alert"]')).toBeVisible();
  await expect(page.locator('.advanced-settings .collapse-region.open')).toHaveCount(1);
  yield 'server-error';
  await page.unroute('**/api/v1/projects/*/repositories');
}

/** Eight repositories with long keys a virtual repository can take as members, answered in the browser for the picker (R-UI-081). */
function eightCandidates(): Schema<'RepositoryList'> {
  const keys = [
    'release-candidates-for-the-customer-portal-frontend',
    'shared-design-system-components-and-icons-internal',
    'payment-service-client-libraries-for-the-checkout',
    'registry-npmjs-org-cached-for-the-web-frontend-team',
    'analytics-dashboards-widgets-and-chart-primitives',
    'internationalisation-message-catalogues-and-tools',
    'feature-flags-sdk-wrappers-for-the-browser-and-node',
    'legacy-angularjs-packages-kept-for-the-old-portal',
  ];
  return {
    items: keys.map((key, i): Schema<'RepositorySummary'> => ({
      key,
      project: mainProject,
      class: i === 3 ? 'remote' : 'local',
      format: 'npm',
      description: '',
      avatarUrl: null,
      visibility: { artifacts: 'private', wiki: 'private' },
      bastions: [],
      addresses: [],
      disabled: false,
      lifecycle: 'active',
      lastActivityAt: null,
      logicalBytes: 0,
    })),
    nextCursor: null,
  };
}

/** A virtual npm repository with eight members of long keys, Advanced settings closed (R-UI-081, R-UI-085). */
async function* eightMembers(page: Page): AsyncGenerator<string> {
  await chooseProject(page);
  const list = (url: URL): boolean => url.pathname === '/api/v1/repositories';
  await page.route(list, (route) =>
    route.request().method() === 'GET'
      ? answer<'RepositoryList'>(route, eightCandidates())
      : route.fallback(),
  );
  await page.locator('main #class-virtual').check();
  const available = page.locator('[data-testid="vm-available"] [role="option"]');
  const members = page.locator('[data-testid="vm-members"] [role="option"]');
  await expect(available).toHaveCount(8);
  for (let i = 0; i < 8; i++) {
    await available.first().click();
    await page.getByRole('button', { name: ui('virtual.add', locale), exact: true }).click();
    await expect(members).toHaveCount(i + 1);
  }
  yield 'eight-members';
  await page.unroute(list);
}

/** The format chooser (R-UI-080): the tiles as they open, then a search that leaves none. */
async function* chooser(page: Page): AsyncGenerator<string> {
  yield '';
  await page.locator('#f-format-search').fill('zzz');
  await expect(page.locator('a.tile')).toHaveCount(0);
  yield 'no-match';
}

/** The answer of a create the walk refuses in the browser, and the key check of a free key. */
const refused = [
  { match: /^POST \/api\/v1\/projects\/[^/]+\/repositories answered 422$/, why: 'the create the walk refuses with a field error' },
  { match: /^GET \/api\/v1\/projects\/[^/]+\/repositories\/renders-[a-z-]+ answered 404$/, why: 'the key check: 404 is a free key' },
];

/**
 * The classes of a new Debian repository with the warning of each open (R-DEB-029, Q-DEB-13): at Remote whom the clients trust and what
 * it lists, then at Virtual, each focused as the keyboard focuses it. Found by its place, so the German pass takes it too.
 */
async function* debClassHints(page: Page): AsyncGenerator<string> {
  await chooseProject(page);
  // The form's loads end first (the key's suggestion is the last): focused before, the bubble was gone from a picture at 390 px.
  await expect(page.locator('#f-key')).not.toHaveValue('');
  const tip = page.locator('.cdk-overlay-container quader-tooltip');
  await page.locator('main [data-testid="class-hint-remote"]').focus();
  await expect(tip).toBeVisible();
  yield 'remote-hint';
  await page.locator('main [data-testid="class-hint-virtual"]').focus();
  await expect(tip).toHaveCount(1);
  await expect(tip).toBeVisible();
  yield 'virtual-hint';
}

/**
 * The form of a repository set (R-UI-023): as it opens, the upstream at the format's default registry; Advanced settings open with
 * the three suggested keys; a wrong key refused before the request. Nothing is created.
 */
async function* setForm(page: Page): AsyncGenerator<string> {
  await expect(page.locator('main h1')).toBeVisible();
  await expect(page.locator('main [aria-pressed="true"]')).toHaveCount(1);
  yield 'opened';
  await page.getByRole('button', { name: ui('repo.create.advanced', locale) }).click();
  await expect(page.locator('.advanced-settings .collapse-region.open')).toHaveCount(1);
  await expect(page.locator('#f-set-virtual-key')).not.toHaveValue('');
  yield 'advanced';
  await page.locator('#f-set-remote-key').fill('A');
  await page.getByRole('button', { name: ui('repo.set.create', locale) }).click();
  await expect(page.locator('#f-set-remote-key-error')).toBeVisible();
  yield 'key-error';
}

/** The states of the creation form the class walks do not reach (R-UI-086, R-UI-081). */
const createStates: Screen[] = [
  { id: 'new-npm-set', path: `/ui/projects/${mainProject}/repositories/new/npm/set`, kinds: ['power'], walk: setForm, de: true },
  { id: 'new-oci-set', path: `/ui/projects/${mainProject}/repositories/new/oci/set`, kinds: ['power'], walk: setForm },
  { id: 'new-deb-class-hints', path: `/ui/projects/${mainProject}/repositories/new/deb`, kinds: ['power'], walk: debClassHints, de: true },
  { id: 'new-deb-remote-test', path: `/ui/projects/${mainProject}/repositories/new/deb`, kinds: ['power'], walk: debArchiveChosen, de: true, expected: debSettingsExpected },
  { id: 'new-deb-remote-suite', path: `/ui/projects/${mainProject}/repositories/new/deb`, kinds: ['power'], walk: debSuiteTest, de: true },
  { id: 'new-npm-errors', path: `/ui/projects/${mainProject}/repositories/new/npm`, kinds: ['power'], de: true, walk: createErrors, expected: refused },
  { id: 'new-npm-eight-members', path: `/ui/projects/${mainProject}/repositories/new/npm`, kinds: ['power'], de: true, walk: eightMembers },
  { id: 'new-npm-restricted', path: `/ui/projects/${mainProject}/repositories/new/npm`, kinds: ['power'], walk: restrictedCreate },
  { id: 'new-npm-assistant', path: `/ui/projects/${mainProject}/repositories/new/npm`, kinds: ['power'], de: true, walk: assistantPanel, expected: assistantExpected },
];

/**
 * The creation form of a Terraform remote with its Upstream details open at **Access to module sources** (formats/terraform.md R-TF-017,
 * Q-TF-105 to Q-TF-107): the SSH key, the host keys, the S3 key and the service account's key, empty; then the host keys and an S3 key
 * typed; then two well-known module sources added to the further hosts (Q-TF-119). Nothing is created.
 */
async function* terraformSourcesForm(page: Page): AsyncGenerator<string> {
  await expect(page.locator('main h1')).toBeVisible();
  await chooseProject(page);
  await page.locator('main #class-remote').check();
  await expect(page.locator('main #f-remote-url')).toHaveValue('https://registry.terraform.io/');
  // The project's defaults come above the details and move them (Q-UI-2612).
  await settleAct(page);
  await page.locator('main quader-upstream-settings quader-disclosure.upstream-details button.inline-toggle').click();
  const sources = page.locator('main quader-source-access');
  await expect(sources).toBeVisible();
  await page.evaluate(() => Promise.all(document.getAnimations().map((a) => a.finished.catch(() => undefined))));
  await sources.scrollIntoViewIfNeeded();
  yield 'source-access';
  await page.locator('main #f-remote-sources-ssh-knownHosts').fill(
    'git.example.com ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIOMqqnkVzrm0SdG6UOoqKLsabgH5C9okWi0dh2l9GKJl',
  );
  await page.locator('main #f-remote-sources-s3-accessKeyId').fill('AKID' + 'EXAMPLE');
  await page.locator('main #f-remote-sources-s3-secretAccessKey').fill('render-example-secret');
  await page.locator('main #f-remote-sources-ssh-allowedRepositories').fill('git.example.com/platform');
  await page.locator('main #f-remote-sources-s3-allowedBuckets').fill('acme-modules\nacme-shared/terraform');
  yield 'source-access-filled';
  // The well-known module sources under the further hosts (R-TF-017, Q-TF-119): GitHub's come with the preset; GitLab and Amazon S3
  // clicked add their hosts after them.
  const choices = page.locator('main quader-source-hosts');
  await choices.getByRole('button', { name: 'GitLab' }).click();
  await choices.getByRole('button', { name: 'Amazon S3', exact: true }).click();
  await expect(page.locator('main #f-remote-extraHosts-5')).toHaveValue('s3.*.amazonaws.com');
  await page.locator('main #upstream-hosts-label').scrollIntoViewIfNeeded();
  yield 'source-hosts';
}

/**
 * The creation form of a Terraform repository (formats/terraform.md R-TF-013): the plain path, a local repository asks nothing else; a
 * remote offers the two public registries, the Terraform Registry with the sentence of its terms (R-TF-018); a virtual asks its members
 * and the repository that takes publishes (R-TF-020).
 */
const terraformCreate: Screen[] = [
  { id: 'new-terraform-local', path: `/ui/projects/${mainProject}/repositories/new/terraform`, kinds: ['power'], walk: createForm('Local'), de: true },
  { id: 'new-terraform-remote', path: `/ui/projects/${mainProject}/repositories/new/terraform`, kinds: ['power'], walk: createForm('Remote'), de: true },
  // The access to module sources in its Upstream details (R-TF-017, Q-TF-105 to Q-TF-107): empty, then filled.
  { id: 'new-terraform-remote-sources', path: `/ui/projects/${mainProject}/repositories/new/terraform`, kinds: ['power'], walk: terraformSourcesForm, de: true },
  // In the project of the seeded Terraform repositories, so the members offered are its local repository and its remote.
  { id: 'new-terraform-virtual', path: `/ui/projects/${otherProject}/repositories/new/terraform`, kinds: ['admin'], walk: createForm('Virtual'), de: true },
  // A Hugging Face local holds the models its clients upload (formats/huggingface.md R-HF-020): the plain form.
  { id: 'new-huggingface-local', path: `/ui/projects/${mainProject}/repositories/new/huggingface`, kinds: ['power'], walk: createForm('Local'), de: true },
  // A Hugging Face remote (formats/huggingface.md R-HF-014): the Hub, the token and the largest file.
  { id: 'new-huggingface-remote', path: `/ui/projects/${mainProject}/repositories/new/huggingface`, kinds: ['power'], walk: modelCreateForm, de: true },
  // A Hugging Face virtual over a local and a remote, with its deployment target (formats/huggingface.md R-HF-035, R-HF-037).
  { id: 'new-huggingface-virtual', path: `/ui/projects/${otherProject}/repositories/new/huggingface`, kinds: ['admin'], walk: createForm('Virtual'), de: true },
  // An Ollama repository (formats/ollama.md R-OLL-011): a local one asks nothing else; a remote opens on the library and offers Hugging
  // Face's Ollama view beside it.
  { id: 'new-ollama-local', path: `/ui/projects/${mainProject}/repositories/new/ollama`, kinds: ['power'], walk: createForm('Local'), de: true },
  { id: 'new-ollama-remote', path: `/ui/projects/${mainProject}/repositories/new/ollama`, kinds: ['power'], walk: ollamaRemoteForm(chooseProject), de: true },
  // A PyPI repository (formats/pypi.md R-PYPI-021): a local one asks nothing else; a remote offers PyPI and says what the site's
  // address is; a virtual one its members (R-PYPI-017).
  { id: 'new-pypi-local', path: `/ui/projects/${mainProject}/repositories/new/pypi`, kinds: ['power'], walk: createForm('Local'), de: true },
  { id: 'new-pypi-remote', path: `/ui/projects/${mainProject}/repositories/new/pypi`, kinds: ['power'], walk: pypiRemoteForm, de: true },
  // A Conda remote of an upstream whose provider attaches terms (R-REPO-062, Q-UI-2321, Q-UI-2322): Anaconda main pressed with the mark
  // of its terms, the dialog the create's refusal opens, and a refusal of the confirmed version.
  {
    id: 'new-conda-remote-terms',
    path: `/ui/projects/${mainProject}/repositories/new/conda`,
    kinds: ['power'],
    walk: condaTermsForm,
    de: true,
    expected: [
      { match: /^POST \/api\/v1\/projects\/[^/]+\/repositories(\?termsAccepted=[0-9-]+)? answered 422$/, why: 'the create the server refuses until the terms are confirmed, and the confirmed one the walk refuses' },
    ],
    notices: [{ match: /upstream_terms_required/, why: 'the refusal of the confirmed version, the state the walk renders' }],
  },
  { id: 'new-pypi-virtual', path: `/ui/projects/${mainProject}/repositories/new/pypi`, kinds: ['power'], walk: createForm('Virtual') },
  // A Helm repository (formats/helm.md R-HELM-021): the line to OCI under the title (Q-UI-2031); a remote offers the four chart
  // repositories, Prometheus Community in the field, and the connection test's hint for an address that holds no index.yaml.
  { id: 'new-helm-local', path: `/ui/projects/${mainProject}/repositories/new/helm`, kinds: ['power'], walk: createForm('Local'), de: true },
  { id: 'new-helm-remote', path: `/ui/projects/${mainProject}/repositories/new/helm`, kinds: ['power'], walk: helmRemoteForm, de: true },
  { id: 'new-helm-virtual', path: `/ui/projects/${mainProject}/repositories/new/helm`, kinds: ['power'], walk: createForm('Virtual') },
  // A Go repository (formats/go.md R-GO-019): a local one asks nothing else; a remote offers Go's module mirror, its checksum database
  // the value in the field of Advanced settings, and the connection test's hint for a web site's address; a virtual its members and its
  // deploy target, in the project of the seeded Go repositories, so the members offered are its local repository and the mirror's remote.
  { id: 'new-go-local', path: `/ui/projects/${mainProject}/repositories/new/go`, kinds: ['power'], walk: createForm('Local'), de: true },
  { id: 'new-go-remote', path: `/ui/projects/${mainProject}/repositories/new/go`, kinds: ['power'], walk: goRemoteForm, de: true },
  { id: 'new-go-virtual', path: `/ui/projects/${otherProject}/repositories/new/go`, kinds: ['admin'], walk: createForm('Virtual'), de: true },
  // A Maven repository (formats/maven.md R-MVN-021): a local one asks nothing else, its versions taken and the sweep of earlier snapshot
  // builds behind Advanced settings; a remote offers the three presets with Maven Central in the field; a virtual its members and its
  // deploy target, in the project of the seeded Maven repositories.
  { id: 'new-maven-local', path: `/ui/projects/${mainProject}/repositories/new/maven`, kinds: ['power'], walk: createForm('Local'), de: true },
  { id: 'new-maven-remote', path: `/ui/projects/${mainProject}/repositories/new/maven`, kinds: ['power'], walk: mavenRemoteForm, de: true },
  { id: 'new-maven-virtual', path: `/ui/projects/${otherProject}/repositories/new/maven`, kinds: ['admin'], walk: createForm('Virtual'), de: true },
  // A Cargo repository (formats/cargo.md R-CARGO-023): a local one asks nothing else; a remote offers crates.io with its sparse index in
  // the field and the connection test's hint for crates.io's web site; a virtual its members and its publish target, in the project of
  // the seeded crates, so the members offered are its local repository and the remote of crates.io.
  { id: 'new-cargo-local', path: `/ui/projects/${mainProject}/repositories/new/cargo`, kinds: ['power'], walk: createForm('Local'), de: true },
  { id: 'new-cargo-remote', path: `/ui/projects/${mainProject}/repositories/new/cargo`, kinds: ['power'], walk: cargoRemoteForm, de: true },
  // A Composer remote (formats/composer.md R-COMPOSER-018): Packagist in the field, Drupal beside it, Drupal pressed and tested, a site's hint.
  // A Composer local repository (formats/composer.md R-COMPOSER-024): its key and nothing else.
  { id: 'new-composer-local', path: `/ui/projects/${mainProject}/repositories/new/composer`, kinds: ['power'], walk: createForm('Local'), de: true },
  { id: 'new-composer-remote', path: `/ui/projects/${mainProject}/repositories/new/composer`, kinds: ['power'], walk: composerRemoteForm, de: true },
  // A RubyGems remote (formats/rubygems.md R-GEMS-018, Q-GEMS-22, Q-GEMS-49): rubygems.org, the one preset, in the field and tested, the
  // stage Format naming the compact index's host; a gem's page typed, the format's hint.
  { id: 'new-rubygems-remote', path: `/ui/projects/${mainProject}/repositories/new/rubygems`, kinds: ['power'], walk: rubygemsRemoteForm, de: true },
  // A local RubyGems repository asks nothing else; a virtual its members and its deploy target, in the project of the seeded gems, so the
  // members offered are its local repository and the remote of rubygems.org (formats/rubygems.md R-GEMS-024).
  { id: 'new-rubygems-local', path: `/ui/projects/${mainProject}/repositories/new/rubygems`, kinds: ['power'], walk: createForm('Local'), de: true },
  { id: 'new-rubygems-virtual', path: `/ui/projects/${otherProject}/repositories/new/rubygems`, kinds: ['admin'], walk: createForm('Virtual'), de: true },
  // A pub local's creation form (formats/pub.md R-PUB-025).
  { id: 'new-pub-local', path: `/ui/projects/${mainProject}/repositories/new/pub`, kinds: ['power'], walk: createForm('Local'), de: true },
  // A Conan local's creation form as it stands before its screens are built (formats/conan.md R-CONAN-026). The manual's shot of the
  // format (docs/manual/formats/conan.md).
  { id: 'new-conan-local', path: `/ui/projects/${mainProject}/repositories/new/conan`, kinds: ['power'], walk: createForm('Local') },
  // A new Conan remote (formats/conan.md R-CONAN-017): ConanCenter, the one preset, in the field, and its connection test.
  { id: 'new-conan-remote', path: `/ui/projects/${mainProject}/repositories/new/conan`, kinds: ['power'], walk: conanRemoteForm, de: true },
  // A new VS Code extension remote (formats/vsx.md R-VSX-016, R-VSX-017): Open VSX, the one preset, in the field, its
  // connection test passed and failed at the registry's version, and the minimum release age in the advanced settings (R-VSX-022).
  { id: 'new-vsx-remote', path: `/ui/projects/${mainProject}/repositories/new/vsx`, kinds: ['power'], walk: vsxRemoteForm, de: true },
  // A VS Code extension local asks its key alone (formats/vsx.md R-VSX-034).
  { id: 'new-vsx-local', path: `/ui/projects/${mainProject}/repositories/new/vsx`, kinds: ['power'], walk: createForm('Local'), de: true },
  // A VS Code extension virtual (formats/vsx.md R-VSX-031, R-VSX-032): its members and its deploy target, in the project of the seeded
  // remotes, the members it offers.
  { id: 'new-vsx-virtual', path: `/ui/projects/${otherProject}/repositories/new/vsx`, kinds: ['admin'], walk: createForm('Virtual'), de: true },
  // The settings of a VS Code extension remote (formats/vsx.md R-VSX-022): the minimum release age in the section of the format's settings.
  { id: 'repository-settings-vsx-remote', path: `/ui/projects/${otherProject}/repositories/open-vsx/settings`, kinds: ['admin'], walk: allSections, de: true },
  { id: 'repository-settings-vsx-mirror', path: `/ui/projects/${otherProject}/repositories/open-vsx/settings`, kinds: ['admin'], walk: vsxMirrorMode, de: true },
  // A Conan virtual (formats/conan.md R-CONAN-021, R-CONAN-022): its members and its deploy target, in the project of the seeded Conan
  // repositories (conan.ts).
  { id: 'new-conan-virtual', path: `/ui/projects/${otherProject}/repositories/new/conan`, kinds: ['admin'], walk: createForm('Virtual'), de: true },
  // A CRAN local's creation form (formats/cran.md R-CRAN-024): the three classes, the key. The manual's shot of the format
  // (docs/manual/formats/cran.md).
  { id: 'new-cran-local', path: `/ui/projects/${mainProject}/repositories/new/cran`, kinds: ['power'], walk: createForm('Local'), de: true },
  // A Hex local's creation form (formats/hex.md R-HEX-001, R-HEX-023): the three classes, the key. The manual's shot of the
  // format (docs/manual/formats/hex.md).
  { id: 'new-hex-local', path: `/ui/projects/${mainProject}/repositories/new/hex`, kinds: ['power'], walk: createForm('Local'), de: true },
  // A Hex virtual (formats/hex.md R-HEX-019, R-HEX-020): its members and its deploy target, in the project of the seeded Hex repositories,
  // so the members offered are its local repositories and the remote of hex.pm.
  { id: 'new-hex-virtual', path: `/ui/projects/${otherProject}/repositories/new/hex`, kinds: ['admin'], walk: createForm('Virtual'), de: true },
  // A new Hex remote (formats/hex.md R-HEX-016, R-HEX-018): hex.pm, the one preset, in the field with its root keys in the advanced settings,
  // and an upstream of the user's own, whose public key is asked for.
  {
    id: 'new-hex-remote',
    path: `/ui/projects/${mainProject}/repositories/new/hex`,
    kinds: ['power'],
    walk: hexRemoteForm,
    expected: [{ match: /^POST \/api\/v1\/projects\/[^/]+\/repositories answered 422$/, why: 'the create the server refuses without a key of the upstream' }],
    de: true,
  },
  // A CRAN virtual (formats/cran.md R-CRAN-020, R-CRAN-021): its members and its deploy target, in the project of the seeded local and the
  // remote of the CRAN cloud mirror, the two members it offers.
  { id: 'new-cran-virtual', path: `/ui/projects/${otherProject}/repositories/new/cran`, kinds: ['admin'], walk: createForm('Virtual'), de: true },
  // A new CRAN remote (formats/cran.md R-CRAN-015, R-CRAN-019): the CRAN cloud mirror, the default, in the field and the three repositories of
  // Bioconductor beside it; Bioconductor pressed; then the mirror tested in stages, the stage Format naming the source index it read.
  { id: 'new-cran-remote', path: `/ui/projects/${mainProject}/repositories/new/cran`, kinds: ['power'], walk: cranRemoteForm, de: true },
  // A new pub remote (formats/pub.md R-PUB-017): pub.dev in the field, its connection test, and a server whose archives lie on a host the
  // repository may not reach.
  { id: 'new-pub-remote', path: `/ui/projects/${mainProject}/repositories/new/pub`, kinds: ['power'], walk: pubRemoteForm, de: true },
  // A pub virtual (formats/pub.md R-PUB-018, R-PUB-019): its members and its deploy target, in the project of the seeded pub repositories,
  // so the members offered are its local repository and the remote of pub.dev.
  { id: 'new-pub-virtual', path: `/ui/projects/${otherProject}/repositories/new/pub`, kinds: ['admin'], walk: createForm('Virtual'), de: true },
  // The remote's settings: its connection test in stages (R-UI-288).
  { id: 'repository-settings-rubygems-remote', path: `/ui/projects/${otherProject}/repositories/${rubygemsRepos.remote}/settings`, kinds: ['admin'], walk: rubygemsRemoteSettings, de: true },
  // A Composer virtual (formats/composer.md R-COMPOSER-019): its members and its deploy target, in the project of the seeded packages.
  { id: 'new-composer-virtual', path: `/ui/projects/${otherProject}/repositories/new/composer`, kinds: ['admin'], walk: createForm('Virtual'), de: true },
  { id: 'new-cargo-virtual', path: `/ui/projects/${otherProject}/repositories/new/cargo`, kinds: ['admin'], walk: createForm('Virtual'), de: true },
  // A Conda repository (formats/conda.md R-CONDA-022): a local one asks nothing else and refuses a subdir as its key under the field; a
  // remote offers conda-forge in the field, its channels as one-click choices and the connection test's hint for anaconda.org's web page; a
  // virtual its members and its deploy target, in the project of the seeded packages.
  { id: 'new-conda-local', path: `/ui/projects/${mainProject}/repositories/new/conda`, kinds: ['power'], walk: condaLocalForm, de: true },
  { id: 'new-conda-remote', path: `/ui/projects/${mainProject}/repositories/new/conda`, kinds: ['power'], walk: condaRemoteForm, de: true },
  { id: 'new-conda-virtual', path: `/ui/projects/${otherProject}/repositories/new/conda`, kinds: ['admin'], walk: createForm('Virtual'), de: true },
  // An Alpine (apk) repository (formats/alpine.md R-APK-022): a local one asks nothing else, its key generated; a remote offers Alpine
  // Linux and OpenWrt, Alpine's mirror in the field and the preset's keys behind Advanced settings; a virtual its members and its deploy
  // target, in the project of the seeded apk repositories.
  { id: 'new-apk-local', path: `/ui/projects/${mainProject}/repositories/new/apk`, kinds: ['power'], walk: createForm('Local'), de: true },
  { id: 'new-apk-remote', path: `/ui/projects/${mainProject}/repositories/new/apk`, kinds: ['power'], walk: apkRemoteForm, de: true },
  { id: 'new-apk-remote-test', path: `/ui/projects/${mainProject}/repositories/new/apk`, kinds: ['power', 'admin'], walk: apkRemoteTest, de: true },
  { id: 'new-apk-virtual', path: `/ui/projects/${otherProject}/repositories/new/apk`, kinds: ['admin'], walk: createForm('Virtual'), de: true },
];

/** The creation form of every format with settings of its own, in every class: its Advanced settings show them (R-UI-088). */
const createForms: Screen[] = (['oci', 'npm', 'ansible', 'nuget', 'deb'] as const).flatMap((name) =>
  (['Local', 'Remote', 'Virtual'] as const).flatMap((cls): Screen[] => {
    const id = `new-${name}-${cls.toLowerCase()}`;
    // OCI's three in the German pass too: every class's steps of the walk, once.
    return [{ id, path: `/ui/projects/${mainProject}/repositories/new/${name}`, kinds: ['power'], walk: createForm(cls), ...(name === 'oci' ? { de: true } : {}) }];
  }),
);

/**
 * The screens of RPM (formats/rpm.md R-RPM-025, R-RPM-026, rpm.ts): the creation form of a local repository and of a virtual one, which
 * asks for the folders of its remote members under Members; the setup page with its folder, of each class; the settings, with the keys
 * and the index answered in the browser; the upload; the package and its version, described by its first binary package.
 */
const rpmBase = `/ui/projects/${otherProject}`;
const rpmScreens: Screen[] = [
  { id: 'new-rpm-local', path: `/ui/projects/${mainProject}/repositories/new/rpm`, kinds: ['power'], walk: createForm('Local') },
  { id: 'new-rpm-remote', path: `/ui/projects/${mainProject}/repositories/new/rpm`, kinds: ['power'], walk: rpmRemoteForm, de: true },
  { id: 'new-rpm-remote-test', path: `/ui/projects/${mainProject}/repositories/new/rpm`, kinds: ['power'], walk: rpmRemoteTest, de: true },
  { id: 'new-rpm-remote-tree', path: `/ui/projects/${mainProject}/repositories/new/rpm`, kinds: ['power'], walk: rpmRemoteTree, de: true },
  // In the project of the seeded RPM repositories, which only its administrator may create in.
  { id: 'new-rpm-virtual', path: `${rpmBase}/repositories/new/rpm`, kinds: ['admin'], walk: rpmVirtualForm, de: true },
  { id: 'setup-rpm', path: `${rpmBase}/repositories/${rpmRepos.local}/setup`, kinds: ['power'], walk: rpmSetupFolder, de: true },
  { id: 'setup-rpm-remote', path: `${rpmBase}/repositories/${rpmRepos.remote}/setup`, kinds: ['power'], walk: rpmRemoteSetup, de: true },
  { id: 'setup-rpm-virtual', path: `${rpmBase}/repositories/${rpmRepos.virtual}/setup?client=zypper`, kinds: ['power'] },
  { id: 'repository-rpm', path: `${rpmBase}/repositories/${rpmRepos.local}`, kinds: ['plain'] },
  // Upload package of a local apk and a local Conda repository (formats/alpine.md R-APK-022, formats/conda.md R-CONDA-022).
  {
    id: 'repository-apk-upload',
    path: `/ui/projects/${otherProject}/repositories/${apkRepos.local}`,
    kinds: ['power'],
    walk: apkUploadWalk,
    expected: [{ match: /^PUT \/files\/[^ ]+ answered 409$/, why: 'the refusal of a full directory the walk shows' }],
    notices: [{ match: /apk_directory_full/, why: 'the refusal of a full directory, the state the walk renders' }],
    de: true,
  },
  {
    id: 'repository-conda-upload',
    path: `/ui/projects/${otherProject}/repositories/${condaRepos.local}`,
    kinds: ['power'],
    walk: condaUploadWalk,
    expected: [{ match: /^PUT \/files\/[^ ]+ answered 409$/, why: 'the refusal of a full list the walk shows' }],
    notices: [{ match: /conda_name_full/, why: 'the refusal of a full list, the state the walk renders' }],
    de: true,
  },
  // Upload R package of a local CRAN repository (formats/cran.md R-CRAN-013, Q-CRAN-62): the dialog with each kind of package file.
  { id: 'repository-cran-upload', path: `/ui/projects/${otherProject}/repositories/${cranRepos.local}`, kinds: ['power'], walk: cranUploadWalk, de: true },
  // Upload extension of a local VS Code extension repository (formats/vsx.md R-VSX-034), refused and published; the virtual's page, whose upload
  // goes to its deploy target.
  { id: 'repository-vsx-upload', path: `/ui/projects/${otherProject}/repositories/${vsxRepos.local}`, kinds: ['power'], walk: vsxUploadWalk, expected: [{ match: /^POST \/api\/vsx\/[^/]+\/vsx-own\/api\/-\/publish answered 409$/, why: 'the walk uploads another file of a published version' }], de: true },
  { id: 'repository-vsx-virtual', path: `/ui/projects/${otherProject}/repositories/${vsxRepos.virtual}`, kinds: ['power'], de: true },
  { id: 'repository-rpm-upload', path: `${rpmBase}/repositories/${rpmRepos.local}`, kinds: ['power'], walk: rpmUpload, de: true },
  { id: 'repository-settings-rpm', path: `${rpmBase}/repositories/${rpmRepos.local}/settings`, kinds: ['admin'], walk: allSections, de: true },
  {
    id: 'repository-settings-rpm-keys',
    path: `${rpmBase}/repositories/${rpmRepos.local}/settings`,
    kinds: ['admin'],
    walk: rpmKeysAndIndex,
    de: true,
    states: { promote: { widths: [1440, 390], dark: [1440, 390] } },
  },
  { id: 'repository-settings-rpm-remote', path: `${rpmBase}/repositories/${rpmRepos.remote}/settings`, kinds: ['admin'], walk: rpmRemoteUnchecked, de: true },
  { id: 'repository-settings-rpm-remote-index', path: `${rpmBase}/repositories/${rpmRepos.remote}/settings`, kinds: ['admin'], walk: rpmRemoteIndex, de: true },
  { id: 'repository-settings-rpm-virtual-index', path: `${rpmBase}/repositories/${rpmRepos.virtual}/settings`, kinds: ['admin'], walk: rpmVirtualIndex, de: true },
  { id: 'package-rpm', path: `${rpmBase}/packages/rpm/${rpmPackage.name}`, kinds: ['plain'], tables: 'quader-data-table.versions-table' },
  { id: 'package-version-rpm-details', path: `${rpmBase}/packages/rpm/${rpmPackage.name}@${rpmPackage.versions[1]}?tab=details`, kinds: ['plain'], walk: rpmScripts, de: true },
  // The same version as a remote holds it, which its upstream withdrew (R-RPM-016, R-REPO-079), answered in the browser.
  { id: 'package-version-rpm-from-remote', path: `${rpmBase}/packages/rpm/${rpmPackage.name}@${rpmPackage.versions[1]}?tab=details`, kinds: ['plain'], walk: rpmFromRemote, only: [1440, 390] },
  // A version whose package runs no scriptlet, and the states of a cached one's header that no seeded file stays in (R-RPM-8530).
  { id: 'package-version-rpm-no-scripts', path: `${rpmBase}/packages/rpm/${rpmPackage.name}-debuginfo@${rpmPackage.versions[1]}?tab=details`, kinds: ['plain'], only: [1440, 390], de: true },
  { id: 'package-version-rpm-scripts', path: `${rpmBase}/packages/rpm/${rpmPackage.name}@${rpmPackage.versions[1]}?tab=details`, kinds: ['plain'], walk: rpmScriptStates, only: [1440, 390], de: true },
  // A version whose package provides thousands of names, as a kernel package does (Q-RPM-60600).
  { id: 'package-version-rpm-long-list', path: `${rpmBase}/packages/rpm/${rpmPackage.name}@${rpmPackage.versions[1]}?tab=details`, kinds: ['plain'], walk: rpmLongList, only: [1440, 390], de: true },
  // An RPM version's card that names no release with advisories, and in a repository no advisory source covers (R-RPM-027): the sentence of
  // each, the states answered in the browser.
  {
    id: 'package-version-rpm-scan-states',
    path: `${rpmBase}/packages/rpm/${rpmPackage.name}@${rpmPackage.versions[1]}?tab=vulnerabilities`,
    kinds: ['plain'],
    walk: stateCards('no_release', 'format_not_scanned'),
    de: true,
  },
];

/** The test of a remote's address that answered and that the format's hint fails at the stage Format (R-REPO-024, ADR-329). */
function hintTest(asked: string, status: string, contentType: string, code: string, detail: string, probePath = 'none'): TestResult {
  const passed = passedTest({ asked, status, format: { probePath, contentType } });
  const code3 = Number(status.slice(0, 3));
  return failedTest(passed, 'format', code, detail, { exchange: exchange(asked, code3, { 'Content-Type': contentType }, '<!DOCTYPE html>\n<html lang="en">') });
}

/** Presses **Test connection** once the form stands: the project's defaults come above it and move it (Q-UI-2612). */
const pressTest = async (page: Page, upstream: Locator): Promise<void> => {
  await settleAct(page);
  await upstream.locator('.test > button').click();
};

/** The format's hint in the failed stage Format, waited for before the picture. */
const hintShown = (upstream: Locator): Promise<void> =>
  expect(upstream.locator('[data-stage="format"] [data-testid="connection-test-reason"]')).toBeVisible();

/**
 * A new Ansible remote whose URL is the Galaxy's site, not its API root: **Test connection** answers `answered` with the format's hint
 * (R-REPO-024, ADR-329), answered by the route, so no Galaxy is contacted. In German too: the walk finds its controls by their place.
 */
async function* upstreamHint(page: Page): AsyncGenerator<string> {
  await chooseProject(page);
  await page.locator('main input[name="class"][value="remote"]').check();
  const upstream = page.locator('quader-upstream-settings');
  await expect(upstream).toBeVisible();
  await page.locator('#f-remote-url').fill('https://galaxy.ansible.com/');
  const body = hintTest(
    'https://galaxy.ansible.com/',
    '200 OK',
    'text/html; charset=utf-8',
    'ansible_api_root_expected',
    'https://galaxy.ansible.com/ answered, but not with the API root of a Galaxy server (a JSON object with available_versions); the API root of a Galaxy server usually ends in /api/.',
  );
  await page.route('**/upstream-tests', (route) => testStream(route, body));
  await pressTest(page, upstream);
  await hintShown(upstream);
  yield 'test-hint';
  await page.unroute('**/upstream-tests');
}

/**
 * A new PyPI remote (formats/pypi.md R-PYPI-014, R-PYPI-021): PyPI pressed with https://pypi.org/simple/ in the field; then the site's
 * address typed, whose test answers `answered` with the format's hint (answered by the route, so pypi.org is not contacted).
 */
async function* pypiRemoteForm(page: Page): AsyncGenerator<string> {
  await chooseProject(page);
  await page.locator('main input[name="class"][value="remote"]').check();
  const upstream = page.locator('quader-upstream-settings');
  await expect(page.locator('#f-remote-url')).toHaveValue('https://pypi.org/simple/');
  yield 'presets';
  await page.locator('#f-remote-url').fill('https://pypi.org/');
  const body = hintTest(
    'https://pypi.org/',
    '200 OK',
    'text/html; charset=utf-8',
    'pypi_simple_index_expected',
    'https://pypi.org/ answered, but not with a simple index; index URLs usually end in /simple/ (try https://pypi.org/simple/).',
  );
  await page.route('**/upstream-tests', (route) => testStream(route, body));
  await pressTest(page, upstream);
  await hintShown(upstream);
  yield 'test-hint';
  await page.unroute('**/upstream-tests');
}

/** The refusal `upstream_terms_required` as the server writes it for Anaconda main (R-REPO-062, Q-API-596). */
function anacondaTermsRequired(): Problem {
  return {
    type: 'about:blank',
    title: 'Unprocessable Entity',
    status: 422,
    code: 'upstream_terms_required',
    detail: "The upstream's provider attaches terms to its use; confirm them with termsAccepted=2025-07-15.",
    terms: { url: 'https://www.anaconda.com/legal/terms/terms-of-service', note: 'anaconda', version: '2025-07-15' },
    preset: { id: 'anaconda-main', displayName: 'Anaconda main' },
  };
}

/**
 * A new Conda remote of Anaconda main (R-REPO-062, Q-UI-2321, Q-UI-2322): the preset pressed, with the mark of Anaconda's terms on the
 * presets' label line; then Create, which the server refuses until the terms are confirmed, opens the dialog; then, cancelled and sent
 * again against a route that refuses the confirmed version too, the form's error. Nothing is created: the server's own refusal opens the
 * dialog, and the confirmed create is answered by the route.
 */
async function* condaTermsForm(page: Page): AsyncGenerator<string> {
  await chooseProject(page);
  await page.locator('main input[name="class"][value="remote"]').check();
  await expect(page.locator('#f-remote-url')).toHaveValue('https://conda.anaconda.org/conda-forge/');
  await page.locator('main quader-upstream-settings button.preset', { hasText: /^\s*Anaconda main\s*$/ }).click();
  await expect(page.locator('#f-remote-url')).toHaveValue('https://repo.anaconda.com/pkgs/main/');
  await expect(page.locator('main quader-provider-terms a')).toBeVisible();
  yield 'terms';
  const dialog = page.locator('[data-testid="terms-dialog"]');
  await page.getByRole('button', { name: ui('repo.wizard.create', locale) }).click();
  await expect(dialog.locator('a')).toBeVisible();
  yield 'terms-dialog';
  await page.getByRole('button', { name: ui('confirm.cancel', locale), exact: true }).click();
  await expect(dialog).toHaveCount(0);
  await page.route('**/api/v1/projects/*/repositories*', (route) =>
    route.request().method() === 'POST' ? problem(route, anacondaTermsRequired()) : route.fallback(),
  );
  await page.getByRole('button', { name: ui('repo.wizard.create', locale) }).click();
  await page.locator('[data-testid="terms-confirm"]').click();
  await expect(page.locator('main [role="alert"]')).toBeVisible();
  yield 'refused';
  await page.unroute('**/api/v1/projects/*/repositories*');
}

/**
 * Anaconda main's page in the admin area (R-REPO-062, Q-UI-2322): off, with the mark of its provider's terms on the switch's line, then
 * its note open on focus; then the switch, which the server refuses until the terms are confirmed, opens the dialog. Cancelled, so
 * nothing is switched on.
 */
async function* registryTermsWalk(page: Page): AsyncGenerator<string> {
  const mark = page.locator('main quader-provider-terms a');
  await expect(mark).toBeVisible();
  yield 'terms';
  // Focused as the keyboard focuses it: a hover is lost when the picture's window grows to the page's length.
  await mark.focus();
  await expect(page.locator('.cdk-overlay-container quader-tooltip')).toBeVisible();
  yield 'terms-tip';
  await mark.blur();
  await expect(page.locator('.cdk-overlay-container quader-tooltip')).toHaveCount(0);
  await page.locator('main .state-row [role="switch"]').click();
  const dialog = page.locator('[data-testid="terms-dialog"]');
  await expect(dialog.locator('a')).toBeVisible();
  yield 'terms-dialog';
  await page.getByRole('button', { name: ui('confirm.cancel', locale), exact: true }).click();
  await expect(dialog).toHaveCount(0);
  await settle(page);
}

/**
 * A new Helm remote (formats/helm.md R-HELM-014, R-HELM-021): Prometheus Community pressed with its URL in the field; then an address that
 * holds no index.yaml typed, whose test answers `answered` with the format's hint (answered by the route, so no chart repository is
 * contacted).
 */
async function* helmRemoteForm(page: Page): AsyncGenerator<string> {
  await chooseProject(page);
  await page.locator('main input[name="class"][value="remote"]').check();
  const upstream = page.locator('quader-upstream-settings');
  await expect(page.locator('#f-remote-url')).toHaveValue('https://prometheus-community.github.io/helm-charts/');
  yield 'presets';
  await page.locator('#f-remote-url').fill('https://cert-manager.io/docs/');
  const body = hintTest(
    'https://cert-manager.io/docs/index.yaml',
    '404 Not Found',
    'text/html; charset=utf-8',
    'helm_index_expected',
    "https://cert-manager.io/docs/index.yaml is no index.yaml. A chart repository's URL is the folder of its index.yaml, as helm repo add takes it.",
    'index.yaml',
  );
  await page.route('**/upstream-tests', (route) => testStream(route, body));
  await pressTest(page, upstream);
  await hintShown(upstream);
  yield 'test-hint';
  await page.unroute('**/upstream-tests');
}

/**
 * A new Maven remote (formats/maven.md R-MVN-015, R-MVN-021): the presets with Maven Central's URL in the field; Advanced settings open
 * with the versions taken, whose field holds its default. Nothing is created.
 */
async function* mavenRemoteForm(page: Page): AsyncGenerator<string> {
  await chooseProject(page);
  await page.locator('main input[name="class"][value="remote"]').check();
  await expect(page.locator('#f-remote-url')).toHaveValue('https://repo.maven.apache.org/maven2/');
  yield 'presets';
  await page.getByRole('button', { name: ui('repo.create.advanced', locale) }).click();
  await expect(page.locator('.advanced-settings .collapse-region.open')).toHaveCount(1);
  await expect(page.locator('#f-maven-versionPolicy')).toBeVisible();
  yield 'advanced';
}

/**
 * A new Cargo remote (formats/cargo.md R-CARGO-018, R-CARGO-023): crates.io pressed with its sparse index in the field; then crates.io's
 * web site typed, whose test answers `answered` with the format's hint (answered by the route, so crates.io is not contacted). Nothing is
 * created.
 */
/**
 * A new Conda local repository (formats/conda.md R-CONDA-022, Q-CONDA-18): the steps of every local form, then a subdir typed as the key,
 * refused under the field with conda's reason before anything is sent (Q-API-612). Nothing is created.
 */
async function* condaLocalForm(page: Page): AsyncGenerator<string> {
  yield* createForm('Local')!(page);
  await page.locator('#f-key').fill('noarch');
  await expect(page.locator('#e-key')).toBeVisible();
  yield 'key-refused';
}

const condaIndexAsked = 'GET https://prefix.dev/bioconda/noarch/repodata_shards.msgpack.zst';

/** The connection test of prefix.dev's bioconda with shards.prefix.dev among the further hosts (formats/conda.md R-CONDA-016). */
const condaPassed = ((): TestResult => {
  const probed = passedTest({
    asked: 'https://prefix.dev/bioconda/noarch/repodata.json',
    status: '200 OK',
    format: { probePath: 'noarch/repodata.json', contentType: 'application/json' },
  });
  const shard = 'https://shards.prefix.dev/bioconda/noarch/3f1c0a7be25d94c86e0b1f7a2d5c8e934b6071fd8a2ce5b90d47f6138ea2c05b.msgpack.zst';
  const asked = [condaIndexAsked, `GET ${shard}`].flatMap((value) => [{ name: 'request', value }, { name: 'status', value: '200 OK' }]);
  const learned = Object.entries({ packages: '4712', shardsHost: 'shards.prefix.dev' }).map(([name, value]) => ({ name, value }));
  const index = stage('index', 143, {}, { facts: [...asked, ...learned] });
  return { ...probed, stages: [...probed.stages, index] };
})();

/** The same test without that further host: the stage index names the host the shards lie on. */
const condaShardsDenied = failedTest(
  condaPassed,
  'index',
  'conda_host_not_allowed',
  "The channel's index names https://shards.prefix.dev for its shards, and shards.prefix.dev is neither the upstream's host nor one of the repository's further hosts.",
  {
    facts: Object.entries({
      request: condaIndexAsked,
      status: '200 OK',
      packages: '4712',
      shardsHost: 'shards.prefix.dev',
    }).map(([name, value]) => ({ name, value })),
    exchange: exchange('https://prefix.dev/bioconda/noarch/repodata_shards.msgpack.zst', 200, { 'Content-Type': 'application/octet-stream' }, '(\ufffd/\ufffd'),
  },
);

/** The test of a channel without a shard index, one record of whose classic index Quader leaves out (formats/conda.md Q-CONDA-109750). */
const condaLeftOut = ((): TestResult => {
  const channel = 'https://conda.example.com/geo/noarch/';
  const probed = passedTest({ asked: `${channel}repodata.json`, format: { probePath: 'noarch/repodata.json', contentType: 'application/json' } });
  const asked = Object.entries({ 'repodata_shards.msgpack.zst': '404 Not Found', 'repodata.json.zst': '200 OK' }).flatMap(([file, value]) => [
    { name: 'request', value: `GET ${channel}${file}` },
    { name: 'status', value },
  ]);
  const learned = Object.entries({
    shardIndex: 'none',
    records: '18342',
    recordsLeftOut: '1',
    firstLeftOut: 'the record of "acme-geo-data-2.4.1-py_0.conda" is larger than 262144 bytes',
  }).map(([name, value]) => ({ name, value }));
  return { ...probed, stages: [...probed.stages, stage('index', 212, {}, { facts: [...asked, ...learned] })] };
})();

/**
 * A new Conda remote (formats/conda.md R-CONDA-022): conda-forge pressed with its channel URL in the field, bioconda and Anaconda's channels
 * beside it; prefix.dev's bioconda, whose shards lie on a host of their own, tested without and with that further host; a channel without
 * a shard index whose test counts the records of its classic one; then
 * anaconda.org's web page of conda-forge typed, whose test answers with the format's hint. The tests are answered by the route, so no
 * channel is contacted. Nothing is created.
 */
async function* condaRemoteForm(page: Page): AsyncGenerator<string> {
  await chooseProject(page);
  await page.locator('main input[name="class"][value="remote"]').check();
  const upstream = page.locator('quader-upstream-settings');
  await expect(page.locator('#f-remote-url')).toHaveValue('https://conda.anaconda.org/conda-forge/');
  yield 'presets';
  await page.locator('#f-remote-url').fill('https://prefix.dev/bioconda/');
  await page.route('**/upstream-tests', (route) => testStream(route, condaShardsDenied));
  await pressTest(page, upstream);
  await expect(upstream.locator('[data-stage="index"] [data-testid="connection-test-reason"]')).toBeVisible();
  yield 'test-index';
  await page.unroute('**/upstream-tests');
  await page.route('**/upstream-tests', (route) => testStream(route, condaPassed));
  await pressTest(page, upstream);
  await expect(upstream.locator('[data-stage="index"]')).toBeVisible();
  await expect(upstream.locator('[data-testid="connection-test-reason"]')).toHaveCount(0);
  yield 'test';
  await page.unroute('**/upstream-tests');
  await page.locator('#f-remote-url').fill('https://conda.example.com/geo/');
  await page.route('**/upstream-tests', (route) => testStream(route, condaLeftOut));
  await pressTest(page, upstream);
  await expect(upstream.locator('[data-stage="index"]')).toBeVisible();
  yield 'test-left-out';
  await page.unroute('**/upstream-tests');
  await page.locator('#f-remote-url').fill('https://anaconda.org/conda-forge/');
  const body = hintTest(
    'https://anaconda.org/conda-forge/noarch/repodata.json',
    '404 Not Found',
    'text/html; charset=utf-8',
    'conda_channel_page',
    'https://anaconda.org/conda-forge/ is the web page of the channel conda-forge; its channel URL is https://conda.anaconda.org/conda-forge/.',
    'noarch/repodata.json',
  );
  await page.route('**/upstream-tests', (route) => testStream(route, body));
  await pressTest(page, upstream);
  await hintShown(upstream);
  yield 'test-hint';
  await page.unroute('**/upstream-tests');
}

/**
 * A new Composer remote (formats/composer.md R-COMPOSER-018, Q-COMPOSER-22): Packagist, the default, with its repository's URL in the
 * field and Drupal beside it; then Drupal pressed and tested, the stage Format naming where its packages.json puts the documents and
 * the search; then packagist.org's site typed, whose test fails with the format's hint. The tests are answered by the route, so no
 * upstream is contacted, and nothing is created.
 */
async function* composerRemoteForm(page: Page): AsyncGenerator<string> {
  await chooseProject(page);
  await page.locator('main input[name="class"][value="remote"]').check();
  const upstream = page.locator('quader-upstream-settings');
  await expect(page.locator('#f-remote-url')).toHaveValue('https://repo.packagist.org/');
  yield 'presets';
  await page.locator('main quader-upstream-settings button.preset', { hasText: /^\s*Drupal\s*$/ }).click();
  await expect(page.locator('#f-remote-url')).toHaveValue('https://packages.drupal.org/8/');
  yield 'drupal';
  const drupal = passedTest({
    asked: 'https://packages.drupal.org/8/packages.json',
    format: {
      probePath: 'packages.json',
      contentType: 'application/json',
      metadataUrl: 'https://packages.drupal.org/files/packages/8/p2/%package%.json',
      searchUrl: 'https://packages.drupal.org/8/search.json?s=%query%',
    },
  });
  await page.route('**/upstream-tests', (route) => testStream(route, drupal));
  await upstream.locator('.test > button').click();
  await expect(upstream.locator('[data-stage="format"]')).toBeVisible();
  yield 'test-drupal';
  await page.unroute('**/upstream-tests');
  await page.locator('#f-remote-url').fill('https://packagist.org/');
  const body = hintTest(
    'https://packagist.org/packages.json',
    '404 Not Found',
    'text/html; charset=UTF-8',
    'composer_web_page',
    "https://packagist.org/packages.json answered with a web page, not as a Composer repository. A Composer repository's URL is the one before packages.json, such as https://repo.packagist.org/.",
    'packages.json',
  );
  await page.route('**/upstream-tests', (route) => testStream(route, body));
  await pressTest(page, upstream);
  await hintShown(upstream);
  yield 'test-hint';
  await page.unroute('**/upstream-tests');
}

/**
 * A passed test of rubygems.org as the server answers it: versions read on rubygems.org, then in the stage Index on index.rubygems.org
 * (formats/rubygems.md Q-GEMS-12790).
 */
const rubygemsPassed = ((): TestResult => {
  const probed = passedTest({
    asked: 'https://rubygems.org/versions',
    status: '200 OK',
    format: { probePath: 'versions', contentType: 'text/plain; charset=utf-8', searchUrl: 'https://rubygems.org/api/v1/search.json' },
  });
  const index = stage('index', 87, {
    request: 'GET https://index.rubygems.org/versions',
    status: '200 OK',
    indexUrl: 'https://index.rubygems.org/',
    created: '2026-12-01T00:00:04Z',
  });
  return { ...probed, stages: [...probed.stages, index] };
})();

/** The same test where a proxy answers index.rubygems.org with a page of its own. */
const rubygemsIndexBlocked = failedTest(
  rubygemsPassed,
  'index',
  'rubygems_index_host_unreadable',
  "https://index.rubygems.org/versions answered 403. The remote reads the compact index there, so every read of a gem's versions would fail.",
  {
    facts: Object.entries({ request: 'GET https://index.rubygems.org/versions', status: '403 Forbidden', indexUrl: 'https://index.rubygems.org/' }).map(
      ([name, value]) => ({ name, value }),
    ),
    exchange: exchange(
      'https://index.rubygems.org/versions',
      403,
      { 'Content-Type': 'text/html', Via: '1.1 proxy.example-company.com' },
      '<html><head><title>Blocked</title></head><body>This address is blocked by your organisation.</body></html>',
    ),
  },
);

/**
 * A new RubyGems remote (formats/rubygems.md R-GEMS-018): rubygems.org in the field, tested in stages (answered by the route, so
 * rubygems.org is not contacted), passed and with an index host out of reach; then a gem's page typed, whose test answers with the
 * format's hint.
 */
async function* rubygemsRemoteForm(page: Page): AsyncGenerator<string> {
  await chooseProject(page);
  await page.locator('main input[name="class"][value="remote"]').check();
  const upstream = page.locator('quader-upstream-settings');
  await expect(page.locator('#f-remote-url')).toHaveValue('https://rubygems.org/');
  yield 'presets';
  await page.route('**/upstream-tests', (route) => testStream(route, rubygemsPassed));
  await upstream.locator('.test > button').click();
  await expect(upstream.locator('[data-stage="index"]')).toBeVisible();
  yield 'test';
  await page.unroute('**/upstream-tests');
  await page.route('**/upstream-tests', (route) => testStream(route, rubygemsIndexBlocked));
  await pressTest(page, upstream);
  await expect(upstream.locator('[data-stage="index"] [data-testid="connection-test-reason"]')).toBeVisible();
  yield 'test-index';
  await page.unroute('**/upstream-tests');
  await page.locator('#f-remote-url').fill('https://rubygems.org/gems/rails/');
  const body = hintTest(
    'https://rubygems.org/gems/rails/versions',
    '200 OK',
    'text/html; charset=utf-8',
    'rubygems_web_page',
    "https://rubygems.org/gems/rails/versions answered with a web page, not as a gem source. A gem source's URL is the one a Gemfile's source line names, such as https://rubygems.org/.",
    'versions',
  );
  await page.route('**/upstream-tests', (route) => testStream(route, body));
  await pressTest(page, upstream);
  await hintShown(upstream);
  yield 'test-hint';
  await page.unroute('**/upstream-tests');
}

/** A passed test of ConanCenter as the server answers it: the ping, whose answer has no body and names its capabilities in a header. */
const conanPassed = passedTest({
  asked: 'https://center2.conan.io/v1/ping',
  status: '200 OK',
  format: { probePath: 'v1/ping', capabilities: 'complex_search, checksum_deploy, revisions, matrix_params' },
});

/**
 * A new Conan remote (formats/conan.md R-CONAN-020): ConanCenter in the field, tested in stages, the stage Format naming the remote's
 * capabilities; then ConanCenter's site typed, whose test fails with the format's hint. The tests are answered by the route, so no
 * upstream is contacted, and nothing is created.
 */
async function* conanRemoteForm(page: Page): AsyncGenerator<string> {
  await chooseProject(page);
  await page.locator('main input[name="class"][value="remote"]').check();
  const upstream = page.locator('quader-upstream-settings');
  await expect(page.locator('#f-remote-url')).toHaveValue('https://center2.conan.io/');
  yield 'presets';
  await page.route('**/upstream-tests', (route) => testStream(route, conanPassed));
  await upstream.locator('.test > button').click();
  await expect(upstream.locator('[data-stage="format"]')).toBeVisible();
  yield 'test';
  await page.unroute('**/upstream-tests');
  await page.locator('#f-remote-url').fill('https://conan.io/center/');
  const body = hintTest(
    'https://conan.io/center/v1/ping',
    '404 Not Found',
    'text/html; charset=utf-8',
    'conan_web_page',
    "https://conan.io/center/v1/ping answered with a web page, not as a Conan remote. ConanCenter's remote is https://center2.conan.io/.",
    'v1/ping',
  );
  await page.route('**/upstream-tests', (route) => testStream(route, body));
  await pressTest(page, upstream);
  await hintShown(upstream);
  yield 'test-hint';
  await page.unroute('**/upstream-tests');
}

/**
 * A passed test of open-vsx.org as it answers [V-live 2026-12-20, 2026-12-22]: its search probed, then api/version, then the document of the
 * extension the test asks, with the registry's request limit.
 */
const vsxPassed: TestResult = (() => {
  const probed = passedTest({
    asked: 'https://open-vsx.org/api/-/search',
    status: '200 OK',
    format: { probePath: 'api/-/search?size=1', contentType: 'application/json' },
  });
  return {
    ...probed,
    durationMs: 318,
    stages: [
      ...probed.stages,
      stage('registry', 41, { request: 'GET https://open-vsx.org/api/version', status: '200 OK', extensionsListed: '25709', registryVersion: 'v1.5.0-ef.1' }),
      stage('extension', 96, { extensionAsked: 'redhat.vscode-yaml', rateLimit: '10800', rateLimitRemaining: '10798', held: 'yes', latest: '1.19.0' }),
      stage('signingKey', 38, {
        extensionAsked: 'redhat.vscode-yaml',
        signatureListed: 'yes',
        keyId: '14ccb407-4e79-41ed-be5a-6d608325c45a',
        request: 'GET https://open-vsx.org/api/-/public-key/14ccb407-4e79-41ed-be5a-6d608325c45a',
        status: '200 OK',
        upstreamKeys: '1',
        keyTrusted: 'yes',
      }),
    ],
  };
})();

/** The public key of a registry of the organization's own, made for the render. */
const vsxOwnKey = `-----BEGIN PUBLIC KEY-----
MCowBQYDK2VwAyEAE5jeRWXnp7YqPWWWZxJxGXyxFEHXXXuMcsAGpwJVFSU=
-----END PUBLIC KEY-----
`;

/** A registry that signs with a key the remote does not list: the stage signingKey fails and offers the key (Q-VSX-9663). */
const vsxKeyUntrusted: TestResult = (() => {
  const id = '5c0de1f2-8f3a-4b52-9d0e-2b7a61c4e8f7';
  const key = `https://extensions.example.com/api/-/public-key/${id}`;
  const fingerprint = '3b1f6c0d9a2e47588e0c5d7f1a6b94c2d8e3f7051b4a69cc27e8d0f35a917b64';
  const probed = passedTest({
    asked: 'https://extensions.example.com/api/-/search',
    status: '200 OK',
    format: { probePath: 'api/-/search?size=1', contentType: 'application/json' },
  });
  const staged = {
    ...probed,
    stages: [
      ...probed.stages,
      stage('registry', 12, { request: 'GET https://extensions.example.com/api/version', status: '200 OK', extensionsListed: '12', registryVersion: 'v1.5.0' }),
      stage('extension', 9, { extensionAsked: 'redhat.vscode-yaml', held: 'no' }),
      stage('signingKey', 11, {}),
    ],
  };
  return failedTest(
    staged,
    'signingKey',
    'vsx_upstream_key_untrusted',
    `${key} is the key the registry signs acme.build-tools with, and none of the remote's upstream keys: the remote refuses every extension signed with it.`,
    {
      facts: [
        { name: 'extensionAsked', value: 'acme.build-tools' },
        { name: 'signatureListed', value: 'yes' },
        { name: 'keyId', value: id },
        { name: 'request', value: `GET ${key}` },
        { name: 'status', value: '200 OK' },
        { name: 'upstreamKeys', value: '1' },
        { name: 'keyTrusted', value: 'no' },
      ],
      exchange: exchange(key, 200, { 'Content-Type': 'text/plain' }, vsxOwnKey),
      offer: {
        setting: '/vsx/upstreamKeys',
        value: vsxOwnKey,
        facts: [
          { name: 'keyId', value: id },
          { name: 'fingerprint', value: fingerprint },
        ],
      },
    },
  );
})();

/** The stages of a test of a repository of another Quader whose search answered `status`, the format's own after them. */
function vsxOfQuader(asked: string, status: string): TestResult {
  const probed = passedTest({ asked, status, credential: 'bearer', format: { probePath: 'api/-/search?size=1', contentType: 'application/json' } });
  return { ...probed, stages: [...probed.stages, stage('registry', 0, {}), stage('extension', 0, {}), stage('signingKey', 0, {})] };
}

/** Another Quader refuses the remote's token at the search: the stage Credential fails with the search's request and answer (Q-VSX-109). */
const vsxRefused: TestResult = (() => {
  const asked = 'https://quader.example.com/api/vsx/tools/vsx-extensions/api/-/search';
  return failedTest(vsxOfQuader(asked, '401 Unauthorized'), 'credential', 'credential_refused', `GET ${asked} answered 401 Unauthorized to the credential sent`, {
    exchange: exchange(
      `${asked}?size=1`,
      401,
      { 'Content-Type': 'application/json', 'WWW-Authenticate': 'Bearer realm="quader"' },
      '{"error":"The credential is not valid.","code":"credentials_invalid"}',
    ),
  });
})();

/** Another Quader answers the search of a repository that does not exist with a JSON 404: the stage Format names it. */
const vsxAbsent: TestResult = (() => {
  const asked = 'https://quader.example.com/api/vsx/tools/vsx-extension/api/-/search';
  return failedTest(
    vsxOfQuader(asked, '404 Not Found'),
    'format',
    'vsx_registry_absent',
    `${asked} answered 404: no registry answers its search at this address. On a Quader instance the address names a repository that does ` +
      "not exist, is disabled, or that the remote's account may not read: check its project, its name and the account's rights.",
    {
      exchange: exchange(`${asked}?size=1`, 404, { 'Content-Type': 'application/json' }, '{"error":"tools/vsx-extension does not exist.","code":"repository_not_found"}'),
    },
  );
})();

/** The test of a server whose search answers, and whose api/version answers JSON without a version: the stage registry fails. */
const vsxNoVersion: TestResult = (() => {
  const asked = 'https://extensions.example.com/api/-/search';
  const version = 'https://extensions.example.com/api/version';
  const probed = passedTest({ asked, status: '200 OK', format: { probePath: 'api/-/search?size=1', contentType: 'application/json' } });
  const staged = { ...probed, stages: [...probed.stages, stage('registry', 0, {}), stage('extension', 0, {}), stage('signingKey', 0, {})] };
  return failedTest(
    staged,
    'registry',
    'vsx_registry_unreadable',
    `${version} answered 200, not with an Open VSX registry's version: a JSON object whose version names its release.`,
    {
      facts: [
        { name: 'request', value: `GET ${version}` },
        { name: 'status', value: '200 OK' },
        { name: 'extensionsListed', value: '12' },
      ],
      exchange: exchange(version, 200, { 'Content-Type': 'application/json' }, '{"status":"UP"}'),
    },
  );
})();

/** A passed test of hex.pm as the server answers it [V-live 2026-12-21]: its key lists, then its names, 23,955 packages. */
const hexPassed: TestResult = (() => {
  const probed = passedTest({
    asked: 'https://repo.hex.pm/names',
    status: '200 OK',
    format: { probePath: 'names', contentType: 'binary/octet-stream' },
  });
  return {
    ...probed,
    durationMs: 402,
    stages: [
      ...probed.stages,
      stage('keys', 88, { verifiedBy: 'hexpm_root_keys', notAfter: '2027-01-20' }),
      stage('names', 21, { packages: '23955', repositoryNamed: 'hexpm', verifiedBy: 'hexpm_root_keys', currentUntil: '2026-12-22 18:30 UTC' }),
    ],
  };
})();

/** A public key of nobody's repository, made for the render. */
const hexOtherKey = `-----BEGIN PUBLIC KEY-----
MIIBIjANBgkqhkiG9w0BAQEFAAOCAQ8AMIIBCgKCAQEAqPlcXPcfU4YpmnX/wWHx
LtUzWwSPd2zpRQ0FliXZGMzfRpc3RTZD31Rg7vvoiFObENCy0nihU0NMN1EshGfM
LZrapvrDGVUqprsFeZ4uLSqcTh7y1JT2eyCEgoRmymspLX9sz/bzWpMgnLDk2YMT
LUxdRYWAF3yfyW57Ly7p4n0CfO9egFkCL84F6x4xEnzOWtbtQmRpUVhzsJEr8S1Z
VPVZhgyjdKVxibZVOeCepjgWl0skzubsPA8YRxkfrge+nIHP+OYa/uZVeK/JWdl4
FFOBC6fCioEOzbzVaWLfmmdXykOVMG1FC0m/103jdejEk6TvnyakSbB0UaYXYFeI
5QIDAQAB
-----END PUBLIC KEY-----`;

/** The test of an upstream whose names another key signed: the stage names fails and names the key expected by what it is. */
const hexWrongKey: TestResult = (() => {
  const asked = 'https://hex.example.com/repo/names';
  const probed = passedTest({ asked, status: '200 OK', format: { probePath: 'names', contentType: 'application/octet-stream' } });
  const staged = { ...probed, stages: [...probed.stages, stage('keys', 0, { verifiedBy: 'upstream_public_key' }), stage('names', 3, {})] };
  return failedTest(
    staged,
    'names',
    'hex_names_unverified',
    "The upstream's file names is not signed by the key this remote is set up with (hex.upstreamPublicKey), so nothing of it was stored. Either " +
      "the key is not this upstream's, or the upstream changed it.",
    {
      facts: [{ name: 'expectedKey', value: 'upstream_public_key' }],
      exchange: exchange(asked, 200, { 'Content-Type': 'application/octet-stream' }),
    },
  );
})();

/**
 * A new Hex remote (formats/hex.md R-HEX-016, R-HEX-018): the remote class, hex.pm in the field; its connection test in stages, the key
 * lists and the package list read; the advanced settings with its root keys; an upstream of the user's own without a key, which the form
 * refuses at the public key's field; then that upstream with another repository's key, failing the stage names. The tests are answered by
 * the route, so no upstream is contacted, and nothing is created.
 */
async function* hexRemoteForm(page: Page): AsyncGenerator<string> {
  await expect(page.locator('main h1')).toBeVisible();
  await chooseProject(page);
  await page.locator('main #class-remote').check();
  await expect(page.locator('#f-remote-url')).toHaveValue('https://repo.hex.pm/');
  yield 'presets';
  const upstream = page.locator('quader-upstream-settings');
  await page.route('**/upstream-tests', (route) => testStream(route, hexPassed));
  await upstream.locator('.test > button').click();
  await expect(upstream.locator('[data-stage="names"]')).toBeVisible();
  yield 'test';
  await page.unroute('**/upstream-tests');
  await page.getByRole('button', { name: ui('repo.create.advanced', locale) }).click();
  await expect(page.locator('.advanced-settings .collapse-region.open')).toHaveCount(1);
  yield 'advanced';
  await page.locator('#f-remote-url').fill('https://hex.example.com/repo/');
  await expect(page.locator('#f-hex-upstreamRootKeys')).toHaveValue('');
  await page.locator('main button[type="submit"]').click();
  await expect(page.locator('main quader-error-summary [role="alert"]')).toBeVisible();
  yield 'own-without-key';
  await page.locator('#f-hex-upstreamPublicKey').fill(hexOtherKey);
  await page.route('**/upstream-tests', (route) => testStream(route, hexWrongKey));
  await upstream.locator('.test > button').click();
  await expect(upstream.locator('[data-stage="names"] [data-testid="connection-test-reason"]')).toBeVisible();
  yield 'test-names';
  await page.unroute('**/upstream-tests');
}

/**
 * A new VS Code extension remote (formats/vsx.md R-VSX-016, R-VSX-017, R-VSX-022, Q-VSX-109): the remote class, Open VSX in the field; its
 * connection test in stages, the search, the registry's version and one extension's document read; another Quader that refuses the token,
 * failing the stage Credential; one whose repository is not there, failing the stage Format; a server that answers api/version without a
 * version, failing the stage registry with the stage extension not reached; then the advanced settings with the minimum release age. The
 * tests are answered by the route, so no registry is contacted, and nothing is created.
 */
async function* vsxRemoteForm(page: Page): AsyncGenerator<string> {
  await expect(page.locator('main h1')).toBeVisible();
  await chooseProject(page);
  const remote = page.locator('main input[name="class"][value="remote"]');
  if (!(await remote.isChecked())) await remote.check();
  await expect(page.locator('#f-remote-url')).toHaveValue('https://open-vsx.org/');
  yield 'presets';
  const upstream = page.locator('quader-upstream-settings');
  await page.route('**/upstream-tests', (route) => testStream(route, vsxPassed));
  await upstream.locator('.test > button').click();
  await expect(upstream.locator('[data-stage="signingKey"]')).toBeVisible();
  yield 'test';
  await page.unroute('**/upstream-tests');
  await page.locator('#f-remote-url').fill('https://quader.example.com/api/vsx/tools/vsx-extensions/');
  await page.locator('#f-remote-authMode').selectOption('bearer');
  await page.locator('#f-remote-password').fill('a-token-of-the-renders');
  await page.route('**/upstream-tests', (route) => testStream(route, vsxRefused));
  await upstream.locator('.test > button').click();
  await expect(upstream.locator('[data-stage="credential"] [data-testid="connection-test-reason"]')).toBeVisible();
  yield 'test-credential';
  await page.unroute('**/upstream-tests');
  await page.route('**/upstream-tests', (route) => testStream(route, vsxAbsent));
  await upstream.locator('.test > button').click();
  await expect(upstream.locator('[data-stage="format"] [data-testid="connection-test-reason"]')).toBeVisible();
  yield 'test-absent';
  await page.unroute('**/upstream-tests');
  await page.locator('#f-remote-url').fill('https://extensions.example.com/');
  await page.locator('#f-remote-authMode').selectOption('none');
  await page.route('**/upstream-tests', (route) => testStream(route, vsxNoVersion));
  await upstream.locator('.test > button').click();
  await expect(upstream.locator('[data-stage="registry"] [data-testid="connection-test-reason"]')).toBeVisible();
  yield 'test-registry';
  await page.unroute('**/upstream-tests');
  await page.route('**/upstream-tests', (route) => testStream(route, vsxKeyUntrusted));
  await upstream.locator('.test > button').click();
  await expect(upstream.locator('[data-stage="signingKey"] [data-testid="upstream-use-offer"]')).toBeVisible();
  yield 'test-key';
  await page.unroute('**/upstream-tests');
  await page.locator('#f-remote-url').fill('https://open-vsx.org/');
  await page.getByRole('button', { name: ui('repo.create.advanced', locale) }).click();
  await expect(page.locator('.advanced-settings .collapse-region.open')).toHaveCount(1);
  yield 'advanced';
}

/** A passed test of the CRAN cloud mirror as the server answers it [V-live 2026-12-21]: the source index, gzip-compressed. */
const cranProbed = passedTest({
  asked: 'https://cloud.r-project.org/src/contrib/PACKAGES.gz',
  status: '200 OK',
  format: { probePath: 'src/contrib/PACKAGES.gz', contentType: 'application/x-gzip' },
});

/** The file of the first entry of CRAN's source index, which the stage file fetches. */
const cranFirstFile = 'https://cloud.r-project.org/src/contrib/A3_1.0.0.tar.gz';

/** A test with CRAN's own stages after Format (R-CRAN-019, Q-CRAN-76): the whole index counted, then its first file held to its MD5sum. */
const withCranStages = (probed: TestResult): TestResult => ({
  ...probed,
  durationMs: 486,
  stages: [
    ...probed.stages,
    stage('index', 41, { packages: '22417', firstPackage: 'A3 1.0.0' }),
    stage('file', 187, { packageFile: 'src/contrib/A3_1.0.0.tar.gz', request: `GET ${cranFirstFile}`, status: '200 OK', size: '42736', checkedAgainst: 'MD5sum' }),
  ],
});

/** The passed test of the CRAN cloud mirror. */
const cranPassed = withCranStages(cranProbed);

/** The test of a mirror whose first file is not the one its index names: the stage file fails with its request and answer. */
const cranMismatch = failedTest(
  cranPassed,
  'file',
  'cran_file_mismatch',
  `${cranFirstFile} is not the file the index names: its MD5sum differs, so the remote refuses it (R-CRAN-017).`,
  { exchange: exchange(cranFirstFile, 200, { 'Content-Type': 'application/x-gzip', 'Content-Length': '42736' }) },
);

/** The test of CRAN's web page of packages, typed in place of the mirror's root: the hint fails Format, index and file not reached. */
const cranWebPage = failedTest(
  withCranStages(
    passedTest({
      asked: 'https://cran.r-project.org/web/packages/src/contrib/PACKAGES',
      status: '404 Not Found',
      format: { probePath: 'src/contrib/PACKAGES', contentType: 'text/html' },
    }),
  ),
  'format',
  'cran_web_page',
  'https://cran.r-project.org/web/packages/src/contrib/PACKAGES answered with a web page, not as an R package repository. Use the address R takes in repos, the one with src/contrib below it, such as https://cloud.r-project.org/.',
  { exchange: exchange('https://cran.r-project.org/web/packages/src/contrib/PACKAGES', 404, { 'Content-Type': 'text/html' }, '<!DOCTYPE html>\n<html lang="en">') },
);

/**
 * A new CRAN remote (formats/cran.md R-CRAN-015, R-CRAN-019): the cloud mirror, the default, in the field with Bioconductor's software,
 * annotation and experiment repositories beside it; Bioconductor pressed; then the mirror chosen again and tested in stages, the stage
 * Format naming the source index, CRAN's own stages counting it and holding its first file to its MD5sum; the same test failing at that
 * file; and CRAN's page of packages typed in place of the root, failing Format with the hint. The tests are answered by the route, so no
 * upstream is contacted, and nothing is created.
 */
async function* cranRemoteForm(page: Page): AsyncGenerator<string> {
  await chooseProject(page);
  await page.locator('main input[name="class"][value="remote"]').check();
  const upstream = page.locator('quader-upstream-settings');
  await expect(page.locator('#f-remote-url')).toHaveValue('https://cloud.r-project.org/');
  yield 'presets';
  await page.locator('main quader-upstream-settings button.preset', { hasText: /^\s*Bioconductor\s*$/ }).click();
  await expect(page.locator('#f-remote-url')).toHaveValue('https://bioconductor.org/packages/3.24/bioc/');
  yield 'bioconductor';
  await page.locator('main quader-upstream-settings button.preset', { hasText: /^\s*CRAN\s*$/ }).click();
  await expect(page.locator('#f-remote-url')).toHaveValue('https://cloud.r-project.org/');
  await page.route('**/upstream-tests', (route) => testStream(route, cranPassed));
  await upstream.locator('.test > button').click();
  await expect(upstream.locator('[data-stage="file"]')).toBeVisible();
  yield 'test';
  await page.unroute('**/upstream-tests');
  await page.route('**/upstream-tests', (route) => testStream(route, cranMismatch));
  await upstream.locator('.test > button').click();
  await expect(upstream.locator('[data-stage="file"] [data-testid="connection-test-reason"]')).toBeVisible();
  yield 'test-file';
  await page.unroute('**/upstream-tests');
  await page.locator('#f-remote-url').fill('https://cran.r-project.org/web/packages/');
  await page.route('**/upstream-tests', (route) => testStream(route, cranWebPage));
  await pressTest(page, upstream);
  await hintShown(upstream);
  yield 'test-hint';
  await page.unroute('**/upstream-tests');
}

/** A passed test of pub.dev as the server answers it: the listing of meta read as far as the probe's 64 KiB reach, so no count. */
const pubPassed = passedTest({
  asked: 'https://pub.dev/api/packages/meta',
  status: '200 OK',
  format: { probePath: 'api/packages/meta', contentType: 'application/json; charset="utf-8"', latest: '1.17.0', archiveHost: 'pub.dev' },
});

/**
 * A new pub remote (formats/pub.md R-PUB-017): pub.dev in the field, tested in stages (answered by the route, so pub.dev is not
 * contacted); then a private server whose listing names its archives on another host, whose test fails with the host to add.
 */
async function* pubRemoteForm(page: Page): AsyncGenerator<string> {
  await chooseProject(page);
  await page.locator('main input[name="class"][value="remote"]').check();
  const upstream = page.locator('quader-upstream-settings');
  await expect(page.locator('#f-remote-url')).toHaveValue('https://pub.dev/');
  yield 'presets';
  await page.route('**/upstream-tests', (route) => testStream(route, pubPassed));
  await upstream.locator('.test > button').click();
  await expect(upstream.locator('[data-stage="format"]')).toBeVisible();
  yield 'test';
  await page.unroute('**/upstream-tests');
  await page.locator('#f-remote-url').fill('https://pub.example.com/');
  const asked = 'https://pub.example.com/api/packages/meta';
  const listing = '{"name":"meta","latest":{"version":"1.17.0","archive_url":"https://storage.example.com/packages/meta-1.17.0.tar.gz"';
  const body = failedTest(
    passedTest({ asked, status: '200 OK', format: { probePath: 'api/packages/meta', contentType: 'application/json' } }),
    'format',
    'pub_archive_host_not_allowed',
    `${asked} names the archives of meta on storage.example.com, which this repository may not reach: add storage.example.com to its extra hosts.`,
    { exchange: exchange(asked, 200, { 'Content-Type': 'application/json' }, listing) },
  );
  await page.route('**/upstream-tests', (route) => testStream(route, body));
  await pressTest(page, upstream);
  await hintShown(upstream);
  yield 'test-hint';
  await page.unroute('**/upstream-tests');
}

/** The settings of the rubygems.org remote: its connection test in stages, answered by the route. */
async function* rubygemsRemoteSettings(page: Page): AsyncGenerator<string> {
  const upstream = page.locator('quader-upstream-settings');
  await expect(upstream.locator('#f-remote-url')).toBeVisible();
  await page.route('**/upstream-tests', (route) => testStream(route, rubygemsPassed));
  await upstream.locator('.test > button').click();
  await expect(upstream.locator('[data-stage="format"]')).toBeVisible();
  yield 'test';
  await page.unroute('**/upstream-tests');
}

async function* cargoRemoteForm(page: Page): AsyncGenerator<string> {
  await chooseProject(page);
  await page.locator('main input[name="class"][value="remote"]').check();
  const upstream = page.locator('quader-upstream-settings');
  await expect(page.locator('#f-remote-url')).toHaveValue('https://index.crates.io/');
  yield 'presets';
  await page.locator('#f-remote-url').fill('https://crates.io/');
  const body = hintTest(
    'https://crates.io/config.json',
    '404 Not Found',
    'text/html; charset=utf-8',
    'cargo_sparse_index_expected',
    'https://crates.io/config.json answered with a web page. A sparse index\'s URL is what Cargo\'s index = "sparse+…" takes, such as https://index.crates.io/.',
    'config.json',
  );
  await page.route('**/upstream-tests', (route) => testStream(route, body));
  await pressTest(page, upstream);
  await hintShown(upstream);
  yield 'test-hint';
  await page.unroute('**/upstream-tests');
}

/**
 * A Maven snapshot version's files (formats/maven.md R-MVN-009, R-MVN-021): the newest build's files, then Earlier builds with ten rows;
 * Show all grows the page by the rest; then the first build's card, as wide as a phone's window less its gutters at 390 px, which the
 * CDK's push left at 0 px (Q-UI-2192).
 */
async function* mavenEarlierBuilds(page: Page): AsyncGenerator<string> {
  const all = page.locator('[data-testid="maven-builds-all"]');
  await expect(all).toBeVisible();
  yield '';
  await all.click();
  await expect(page.locator('[data-testid="maven-builds"] tbody tr')).toHaveCount(11);
  yield 'all';
  await page.locator('main [data-testid="maven-builds"] tbody tr').first().locator('button.details-button').click();
  await expect(page.locator('quader-detail-popover-panel .build-facts')).toBeVisible();
  yield 'card';
}

/**
 * A new Go remote (formats/go.md R-GO-013, R-GO-019): Go module mirror pressed with its URL in the field; Advanced settings open with the
 * preset's checksum database in its field; then a web site's address typed, whose test answers `answered` with the format's hint
 * (answered by the route, so no proxy is contacted). Nothing is created.
 */
async function* goRemoteForm(page: Page): AsyncGenerator<string> {
  await chooseProject(page);
  await page.locator('main input[name="class"][value="remote"]').check();
  const upstream = page.locator('quader-upstream-settings');
  await expect(page.locator('#f-remote-url')).toHaveValue('https://proxy.golang.org/');
  yield 'presets';
  await page.getByRole('button', { name: ui('repo.create.advanced', locale) }).click();
  await expect(page.locator('.advanced-settings .collapse-region.open')).toHaveCount(1);
  await expect(page.locator('#f-go-checksumDatabase')).toHaveValue('sum.golang.org');
  yield 'advanced';
  await page.getByRole('button', { name: ui('repo.create.advanced', locale) }).click();
  await page.locator('#f-remote-url').fill('https://pkg.go.dev/');
  const body = hintTest(
    'https://pkg.go.dev/golang.org/x/mod/@v/list',
    '404 Not Found',
    'text/html; charset=utf-8',
    'go_proxy_expected',
    "https://pkg.go.dev/ answered with a web page. A module proxy's URL is what GOPROXY takes, such as https://proxy.golang.org/.",
    'golang.org/x/mod/@v/list',
  );
  await page.route('**/upstream-tests', (route) => testStream(route, body));
  await pressTest(page, upstream);
  await hintShown(upstream);
  yield 'test-hint';
  await page.unroute('**/upstream-tests');
}

/**
 * A new generic remote (formats/generic.md R-GENERIC-031, api-and-ui.md Q-UI-2009): GitHub releases pressed and its URL in the field;
 * the test of the folder refused with 404, which offers **Try a file**; the test of a file below it accepted (both answered by the route,
 * so GitHub is not contacted); then Upstream details open with **Reach private addresses**, read-only for an Owner; then Advanced settings
 * open with **Follow files the upstream changes** at its default, on (R-GENERIC-021); last the Flutter SDK pressed, with the two folders it
 * delivers under **Delivery** (R-REPO-062). Nothing is created.
 */
async function* genericRemoteForm(page: Page): AsyncGenerator<string> {
  await chooseProject(page);
  await page.locator('main input[name="class"][value="remote"]').check();
  const upstream = page.locator('quader-upstream-settings');
  await expect(upstream).toBeVisible();
  yield 'presets';
  const folder = failedTest(
    passedTest({ asked: 'https://github.com/', status: '404 Not Found', format: { probePath: 'none', contentType: 'text/html; charset=utf-8' } }),
    'format',
    'probe_not_found',
    'GET https://github.com/ answered 404 Not Found: the upstream has nothing at this address',
    { exchange: exchange('https://github.com/', 404, { 'Content-Type': 'text/html; charset=utf-8', Server: 'github.com' }, 'Not Found') },
  );
  await page.route('**/upstream-tests', (route) => testStream(route, folder));
  await upstream.getByRole('button', { name: ui('upstream.test', locale) }).click();
  await expect(upstream.locator('[data-stage="format"] [data-testid="upstream-try-file"]')).toBeVisible();
  yield 'test-folder-refused';
  await page.unroute('**/upstream-tests');
  const file = 'cli/cli/releases/download/v2.63.0/gh_2.63.0_linux_amd64.tar.gz';
  const accepted = passedTest({ asked: `https://github.com/${file}`, format: { file, contentType: 'application/octet-stream' } });
  await page.route('**/upstream-tests', (route) => testStream(route, accepted));
  await page.locator('#f-remote-test-path').fill(file);
  const asked = page.waitForRequest('**/upstream-tests');
  await upstream.getByRole('button', { name: ui('upstream.test.try-file', locale) }).click();
  await asked;
  // The hint of the refused folder goes once a file was tested; the field stays for another file.
  await expect(upstream.locator('[data-testid="upstream-try-file"] p')).toHaveCount(0);
  yield 'test-file';
  await page.unroute('**/upstream-tests');
  const details = upstream.getByRole('button', { name: ui('upstream.details', locale) });
  await details.click();
  await expect(details).toHaveAttribute('aria-expanded', 'true');
  await expect(page.locator('#f-remote-privateAddresses')).toBeVisible();
  await page.evaluate(() => Promise.all(document.getAnimations().map((a) => a.finished.catch(() => undefined))));
  yield 'details';
  await details.click();
  await expect(details).toHaveAttribute('aria-expanded', 'false');
  // The closing Details move Advanced settings up: its press waits for them (Q-UI-2584).
  await settleAct(page);
  await page.getByRole('button', { name: ui('repo.create.advanced', locale) }).click();
  await expect(page.locator('.advanced-settings .collapse-region.open')).toHaveCount(1);
  await expect(page.locator('#f-generic-followChanges')).toBeChecked();
  yield 'advanced';
  // Flutter SDK pressed: the folders it brings stand in the group Delivery (R-GENERIC-026).
  await upstream.getByRole('button', { name: 'Flutter SDK', exact: true }).click();
  await expect(page.locator('#f-remote-delivery-allowSections')).toHaveValue(/^flutter_infra_release/);
  yield 'flutter-sdk';
}

/**
 * A new generic virtual repository (formats/generic.md R-GENERIC-031, api-and-ui.md Q-UI-2010): the member picker offers the
 * repositories of every format, each with its format's icon and name; then narrowed by its search to npm. Nothing is created.
 */
async function* genericVirtualForm(page: Page): AsyncGenerator<string> {
  await chooseProject(page);
  await page.locator('main input[name="class"][value="virtual"]').check();
  const available = page.locator('[data-testid="vm-available"] [role="option"]');
  await expect(available.first()).toBeVisible();
  yield 'members';
  await page.locator('[data-testid="vm-filter"]').fill('npm');
  await expect(available.first()).toContainText('npm');
  yield 'filtered';
}

/**
 * The tab Upstream of a generic remote (api-and-ui.md Q-UI-2012): the mode and the path rules alone; then the rule list with its path
 * pattern, for who may set rules.
 */
async function* genericUpstreamWalk(page: Page): AsyncGenerator<string> {
  await expect(page.locator('main [data-testid="upstream-paths"]')).toBeVisible();
  yield '';
  const rules = page.locator('main [data-testid="upstream-rules"]');
  if ((await rules.count()) === 0) return;
  await rules.click();
  await expect(page.locator('.quader-dialog input[name="pattern"]')).toBeVisible();
  yield 'rules';
}

/** GitLab's token service as the test names it, with the status of its answer to the login. */
function gitlabLogin(status: string): Record<string, string> {
  return {
    tokenService: 'gitlab.com',
    realm: 'https://gitlab.com/jwt/auth',
    service: 'container_registry',
    tokenServiceAllowed: 'yes',
    extraHost: 'gitlab.com',
    receivesCredential: 'yes',
    login: status,
  };
}

/**
 * The upstream section of a new remote repository (R-UI-082) for one format: the presets as it opens, then, where `full`, a preset
 * with credentials and the line that names their hosts, a typed URL, the four kinds of test result (answered by the route, so
 * no registry is contacted), and Upstream details open with two further hosts, one of 64 characters. Nothing is created.
 */
function upstreamWalk(preset: string | null, full: boolean): Screen['walk'] {
  return async function* (page) {
    await chooseProject(page);
    await page.getByRole('radio', { name: /^Remote/ }).check();
    const upstream = page.locator('quader-upstream-settings');
    await expect(upstream).toBeVisible();
    yield 'presets';
    if (full && preset) {
      await upstream.getByRole('button', { name: preset, exact: true }).click();
      await page.locator('#f-remote-authMode').selectOption('basic');
      await page.locator('#f-remote-username').fill('ci-robot');
      await page.locator('#f-remote-password').fill('a-password-of-the-renders');
      yield 'preset-credentials';
      const asked = 'https://registry.gitlab.com/v2/';
      const challenge = { status: '401 Unauthorized', credential: 'basic', format: { probePath: 'v2/', contentType: 'application/json' } };
      const accepted = passedTest({ asked, ...challenge, login: gitlabLogin('200 OK') });
      const answers: [string, TestResult][] = [
        ['test-accepted', accepted],
        [
          'test-refused',
          failedTest(
            passedTest({ asked, ...challenge, login: gitlabLogin('401 Unauthorized') }),
            'credential',
            'credential_refused',
            'the token service on gitlab.com refused the credential: 401 Unauthorized',
            { exchange: exchange('https://gitlab.com/jwt/auth?service=', 401, { 'Content-Type': 'application/json', 'Www-Authenticate': 'Basic realm="GitLab"' }, '{"errors":[{"code":"UNAUTHORIZED","message":"HTTP Basic: Access denied"}]}') },
          ),
        ],
        [
          'test-unreachable',
          failedTest(accepted, 'dns', 'name_not_found', 'lookup registry.gitlab.com: no such host', {
            facts: [{ name: 'name', value: 'registry.gitlab.com' }],
          }),
        ],
        [
          'test-token-foreign',
          failedTest(
            passedTest({
              asked,
              ...challenge,
              login: {
                tokenService: 'gitlab.example-company.com',
                realm: 'https://gitlab.example-company.com/jwt/auth',
                service: 'container_registry',
                tokenServiceAllowed: 'no',
              },
            }),
            'credential',
            'token_service_not_allowed',
            "the registry's token service is on gitlab.example-company.com, which is neither the upstream nor one of the repository's further hosts; Quader did not ask it",
            {
              exchange: exchange(asked, 401, {
                'Content-Type': 'application/json',
                'Www-Authenticate': 'Bearer realm="https://gitlab.example-company.com/jwt/auth",service="container_registry"',
              }, '{"errors":[{"code":"UNAUTHORIZED","message":"authentication required"}]}'),
            },
          ),
        ],
      ];
      for (const [state, body] of answers) {
        await page.route('**/upstream-tests', (route) => testStream(route, body));
        await upstream.getByRole('button', { name: ui('upstream.test', locale) }).click();
        await expect(upstream.locator('[data-testid="connection-test-copy"]')).toBeVisible();
        yield state;
        await page.unroute('**/upstream-tests');
      }
      await page.locator('#f-remote-url').fill('https://registry.example-company.com/team/');
      yield 'typed-url';
    }
    const details = upstream.getByRole('button', { name: ui('upstream.details', locale) });
    await details.click();
    await expect(details).toHaveAttribute('aria-expanded', 'true');
    await page.evaluate(() => Promise.all(document.getAnimations().map((a) => a.finished.catch(() => undefined))));
    const rows = upstream.locator('.host-row input[type="text"]');
    const n = (await rows.count()) + 2;
    // Each click adds a row above the button, drawn by the render after the click: the next click waits for it. A click whose press
    // lands before that render and whose release after it, on the moved button's old place, is no click (one row of two at 1,024 px,
    // 2026-11-27).
    const add = upstream.getByRole('button', { name: ui('upstream.hosts.add', locale) });
    await add.click();
    await expect(rows).toHaveCount(n - 1);
    await add.click();
    await expect(rows).toHaveCount(n);
    await rows.nth(n - 2).fill('cdn.registry.example-company.com');
    await rows.nth(n - 1).fill('a-very-long-host-name-of-a-token-service.eu-central.example-co.com');
    // A period for the cache cleanup: its days and the warning under it (storage.md R-STOR-045, Q-UI-1706).
    await upstream.locator('#f-remote-cache-unusedRetentionHours').selectOption('after');
    await expect(upstream.locator('#f-remote-cache-unusedRetentionHours ~ input')).toBeVisible();
    yield 'details';
    if (full && preset) {
      // Both further hosts receive the credential: the line under the password names every host, the long one last, and its full
      // stop stays with it where the line wraps (R-UI-171, `with-stop`).
      const receives = upstream.getByRole('checkbox', { name: ui('upstream.hosts.send', locale) });
      await receives.nth((await receives.count()) - 2).check();
      await receives.last().check();
      await expect(page.locator('#d-remote-credential-hosts code')).toHaveCount(3);
      yield 'credential-hosts';
    }
  };
}

/**
 * The page Upstream registries with the section of the installation's registries (R-UI-195): as it opens, scrolled to the section,
 * and, for an administrator, the dialog of **Add registry** with a further host, the row's menu and the dialog of **Edit** of the
 * long-named one.
 * Nothing is saved.
 */
async function* registryPresetsWalk(page: Page): AsyncGenerator<string> {
  const section = page.locator('quader-registry-presets');
  await expect(section.locator('tbody tr').first()).toBeVisible();
  yield '';
  await section.scrollIntoViewIfNeeded();
  yield 'presets';
  const add = section.getByRole('button', { name: ui('presets.add', locale) });
  if ((await add.count()) === 0) return;
  await add.click();
  const dialog = page.locator('quader-registry-preset-dialog');
  await expect(dialog).toBeVisible();
  await dialog.getByLabel('Name').fill('Artifacts of the platform team');
  await dialog.getByLabel(ui('upstream.url', locale)).fill('https://registry.platform.example-company.com/');
  await dialog.getByRole('button', { name: ui('upstream.hosts.add', locale) }).click();
  await dialog.locator('.host-row input[type="text"]').first().fill('login.platform.example-company.com');
  yield 'add-dialog';
  await dialog.getByRole('button', { name: ui('confirm.cancel', locale) }).click();
  await section.locator('tbody tr', { hasText: 'build farm in Frankfurt' }).locator('button[aria-haspopup]').click();
  yield 'row-menu';
  await page.getByRole('menuitem', { name: ui('presets.edit', locale) }).click();
  await expect(dialog).toBeVisible();
  yield 'edit-dialog';
  await dialog.getByRole('button', { name: ui('confirm.cancel', locale) }).click();
}

/**
 * The toasts of R-UI-042 (Q-UI-1063) on the page where the owner saw them stack (2026-11-24): a registry switched on, its write answered
 * in the browser so the seed's registries stay as they are; a second one switched on, whose toast replaces the first's; and beside it
 * the toasts that keep their place, a notice with an action and an error. Those two are sent to the app's `Notifier` through Angular's
 * debugging API of the development build, with the texts of their real callers (the tab Upstream's bulk download, a copy that failed),
 * because this page has neither. Its controls are found by role and state, so it renders in German too.
 */
async function* toastsWalk(page: Page): AsyncGenerator<string> {
  await page.route('**/api/v1/upstream-repositories/*/state', async (route) => {
    const url = new URL(route.request().url());
    const item = await read<'UpstreamRepository'>(await page.request.get(url.href.replace(/\/state$/, '')));
    await answer<'UpstreamRepository'>(route, { ...item, state: 'active' }, { headers: { ETag: '"1"' } });
  });
  // The switch shown: the table's, or a card's where the table would stack (Q-UI-2271), whose rows stay for its measurement only.
  const off = page.locator('main quader-upstream-registries [role="switch"][aria-checked="false"]:visible');
  const toasts = page.locator('quader-notices .toast');
  await expect(off.first()).toBeVisible();
  await off.first().click();
  await expect(toasts).toHaveCount(1);
  yield 'toast';
  await off.first().click();
  await expect(page.locator('main [role="switch"][aria-busy="true"]')).toHaveCount(0);
  await expect(toasts).toHaveCount(1);
  yield 'toast-replaced';
  await page.evaluate(() => {
    const de = document.documentElement.lang.startsWith('de');
    const ng = (window as unknown as { ng: { getComponent(el: Element): unknown } }).ng;
    const host = ng.getComponent(document.querySelector('quader-notices') as Element) as {
      notifier: { status(text: string, action?: { label: string; run(): void }): void; alert(text: string): void };
    };
    host.notifier.status(
      de
        ? 'Der Sammeldownload hat begonnen; Quader liest zuerst seine Versionen und reiht sie dann ein.'
        : 'The bulk download has started; Quader reads its versions first, then queues them.',
      { label: de ? 'Sammeldownload anzeigen' : 'Show bulk download', run: () => undefined },
    );
    host.notifier.alert(
      de ? 'Die Zwischenablage ist nicht verfügbar. Markieren Sie den Text und kopieren Sie ihn.' : 'The clipboard is not available. Select the text and copy it.',
    );
  });
  await expect(toasts).toHaveCount(3);
  yield 'toasts';
}

/**
 * Every case of the column Status of the upstream registries (R-UI-187, the owner of 2026-12-03), answered in the browser from the
 * server's own list: Docker Hub on and distributed through a Bastion; Quay off, listed by nothing, holding nothing (no symbol); npm off
 * while five virtual repositories list it; nuget.org off with 1.5 GiB in its cache; Debian off, listed once and holding a file; GitHub
 * never switched on and listed; GitLab on, Private and listed. Then the hint of npm open, focused as the keyboard focuses it (the bubble
 * a hover shows); where the table would stack, the first card of a registry that is off and still listed hovered instead (Q-UI-2271).
 * Nothing is changed on the server; no control is found by an English word, so the German pass walks it too.
 */
async function* upstreamStatusWalk(page: Page): AsyncGenerator<string> {
  const cases: Record<string, Partial<Schema<'UpstreamRepository'>>> = {
    'docker-hub': {
      state: 'active',
      bastions: [{ name: 'partners', addresses: ['https://pkgs.partner.example.com'], disabled: false }],
      listedBy: 2,
      listedByProjects: 2,
      listedByNames: ['ops/oci-all', 'web/oci-all'],
      storedFiles: 1840,
      storedBytes: 9_663_676_416,
    },
    quay: { state: 'switched-off' },
    npmjs: { state: 'switched-off', listedBy: 5, listedByProjects: 3, listedByNames: ['ops/npm-all', 'web/npm-all', 'web/npm-build'] },
    'nuget-org': { state: 'switched-off', storedFiles: 312, storedBytes: 1_610_612_736 },
    debian: { state: 'switched-off', listedBy: 1, listedByProjects: 1, listedByNames: ['web/apt-all'], storedFiles: 1, storedBytes: 48_213 },
    ghcr: { state: 'not-switched-on', listedBy: 1, listedByProjects: 1, listedByNames: ['web/oci-all'] },
    gitlab: { state: 'active', visibility: 'private', listedBy: 1, listedByProjects: 1, listedByNames: ['ops/oci-all'], storedFiles: 6, storedBytes: 31_457_280 },
  };
  await page.route('**/api/v1/upstream-repositories', async (route) => {
    if (route.request().method() !== 'GET') return route.fallback();
    await amend<'UpstreamRepositoryList'>(route, (list) => ({ ...list, items: list.items.map((it) => ({ ...it, ...cases[it.key] })) }));
  });
  await page.reload();
  const listed = page.locator('main quader-upstream-registries [data-testid="status-off-listed"]');
  await expect(listed).toHaveCount(3);
  await expect(page.locator('main quader-upstream-registries [data-testid="status-off-stored"]')).toHaveCount(2);
  yield 'status';
  if (await page.locator('main quader-data-table.registries.stacked').count() === 0) {
    // Focused as the keyboard focuses it: the pictures' settling moves the pointer away, which would close a hover's bubble.
    await listed.nth(1).focus();
    await expect(page.locator('.cdk-overlay-container quader-tooltip')).toBeVisible();
    yield 'status-hover';
  } else if (engine === 'chromium') {
    // Where the table would stack the registries are cards (Q-UI-2271): the first card of one that is off and still listed hovered,
    // the whole card one hover unit. Only Chromium can hold a hover through the pictures (hoverHeld).
    await hoverHeld(page, 'main quader-upstream-registries li.registry-card:has([data-testid="card-off-listed"])');
    yield 'card-hover';
  }
  await page.unroute('**/api/v1/upstream-repositories');
}

/**
 * Holds the hover of the first element a selector names through the pictures (Chromium's DevTools protocol, so a Chromium run only):
 * the pictures' settling moves the pointer away, which ends a real hover. For a state whose picture is the hover itself, such as a
 * card's (Q-UI-2271).
 */
async function hoverHeld(page: Page, selector: string): Promise<void> {
  await expect(page.locator(selector).first()).toBeVisible();
  const cdp = await page.context().newCDPSession(page);
  await cdp.send('DOM.enable');
  await cdp.send('CSS.enable');
  const { root } = await cdp.send('DOM.getDocument', { depth: 0 });
  const { nodeId } = await cdp.send('DOM.querySelector', { nodeId: root.nodeId, selector });
  await cdp.send('CSS.forcePseudoState', { nodeId, forcedPseudoClasses: ['hover'] });
}

/**
 * A registry's switch while its answer is open (R-UI-217, Q-UI-2267): the spinner stands in the switch's knob after the delay of every
 * load, and nothing in its row or its column moves (the layout check switch-apart). The request is held as a load the
 * pictures do not wait for (`holdCalls`), then answered with the registry as it was, so the server changes nothing. The switch is found
 * by its place: the first one that is off.
 */
async function* upstreamSwitchBusy(page: Page): AsyncGenerator<string> {
  const release = await holdCalls(page, '**/api/v1/upstream-repositories/*/state', 'PUT', async (route) =>
    route.fulfill({ response: await page.request.get(route.request().url().replace(/\/state$/, '')) }),
  );
  // The table's switch, or a card's where the table would stack (Q-UI-2271).
  const off = page.locator('main :is(td.state-cell, .card-head) [role="switch"][aria-checked="false"]:visible').first();
  await off.click();
  await expect(page.locator('main :is(td.state-cell, .card-head) quader-switch .knob quader-spinner:visible')).toBeVisible();
  yield 'busy';
  await release();
  await expect(page.locator('main :is(td.state-cell, .card-head) quader-switch quader-spinner')).toHaveCount(0);
  // The switch's end lets the list read itself again at once (live, R-UI-213): the walk ends when that read has been answered, so the
  // next width's navigation cancels no call, which WebKit reports as an uncaught error ("… due to access control checks").
  await settle(page);
}

/**
 * The size of a registry's cache in its page's Details (R-UI-188, the development agent after the owner's sizes of 2026-12-03): Docker Hub
 * on with 9 GiB in its cache, then off with the same cache, answered in the browser from the server's own item. Details is opened by its
 * place, so the German pass walks it too.
 */
async function* registrySizeWalk(page: Page): AsyncGenerator<string> {
  let state: Schema<'UpstreamRepository'>['state'] = 'active';
  await page.route('**/api/v1/upstream-repositories/docker-hub', (route) => {
    if (route.request().method() !== 'GET') return route.fallback();
    return amend<'UpstreamRepository'>(route, (item) => ({ ...item, state, storedFiles: 1840, storedBytes: 9_663_676_416 }));
  });
  for (const [s, name] of [['active', 'on'], ['switched-off', 'off']] as const) {
    state = s;
    await page.reload();
    const toggle = page.locator('main .details quader-disclosure button[aria-expanded]').first();
    if ((await toggle.getAttribute('aria-expanded')) === 'false') await toggle.click();
    // The exact byte count in the title ends in a no-break space and its unit (exactBytes, #107c); an attribute selector matches it
    // literally, unlike Playwright's text assertions, which fold every space.
    await expect(page.locator('main .details dl.facts dd[title$=" B"]')).toHaveCount(1);
    yield name;
  }
  await page.unroute('**/api/v1/upstream-repositories/docker-hub');
}

/**
 * The cache of a registry that is off on its page (R-UI-188, Q-REPO-505): nuget.org off with 312 files of 1.5 GiB, opened with #cache
 * as the list's symbol opens it; the question before the cache is deleted; and the job deleting it in the button's place. The item is
 * answered in the browser from the server's own, the deletion with a job that runs: the server's cache and queue are not touched. The
 * controls are found by their place, so the German pass walks it too.
 */
async function* registryCacheWalk(page: Page): AsyncGenerator<string> {
  const item = '**/api/v1/upstream-repositories/nuget-org';
  const cache = '**/api/v1/projects/upstream/repositories/nuget-org/cache';
  const id = '0193c4a0-7b1e-7c3a-9f00-00000000c0de';
  const job = `**/api/v1/system/jobs/${id}`;
  await page.route(item, (route) =>
    route.request().method() !== 'GET'
      ? route.fallback()
      : amend<'UpstreamRepository'>(route, { state: 'switched-off', storedFiles: 312, storedBytes: 1_610_612_736 }),
  );
  await page.route(cache, (route) =>
    route.request().method() !== 'DELETE'
      ? route.fallback()
      : answer<'JobReferenceEnvelope'>(
          route,
          { job: { id, kind: 'remote-cache-delete', state: 'queued', href: `/api/v1/system/jobs/${id}` } },
          { status: 202, headers: { Location: `/api/v1/system/jobs/${id}` } },
        ),
  );
  await page.route(job, (route) =>
    answer<'Job'>(route, {
      id, kind: 'remote-cache-delete', state: 'running', replica: 'quader-0', enqueuedAt: new Date(Date.now() - 20_000).toISOString(),
      startedAt: new Date(Date.now() - 18_000).toISOString(), finishedAt: null, attempt: 1, maxAttempts: 3,
      progress: { done: 120, total: null, unit: 'items' }, result: null, error: null, triggeredBy: null, target: null,
      href: `/api/v1/system/jobs/${id}`,
    }),
  );
  await page.reload();
  const row = page.locator('main #cache');
  await expect(row.locator('button.btn-danger')).toBeVisible();
  yield 'held';
  await row.locator('button.btn-danger').click();
  const dialog = page.locator('quader-confirm-dialog');
  await expect(dialog.locator('.dialog-actions .btn-confirm')).toBeVisible();
  yield 'question';
  await dialog.locator('.dialog-actions .btn-confirm').click();
  await expect(row.locator('quader-job-progress progress')).toBeVisible();
  yield 'deleting';
  // The job's read stays answered while the screen is open, as in job-units.ts: quader-job-progress polls the running job, and a poll
  // after an unroute reached the server, which knows no such job and answered 404 (CI run 49022972770). The run removes it once the
  // screen is judged (endScreen of routes.ts).
  await page.unroute(item);
  await page.unroute(cache);
}

/** The section without a registry of the installation: the list answered empty (R-UI-195). */
async function* registryPresetsEmpty(page: Page): AsyncGenerator<string> {
  await page.route('**/api/v1/settings/registry-presets', (route) =>
    answer<'RegistryPresets'>(route, { presets: [] }, { headers: { ETag: '"1"' } }),
  );
  await page.reload();
  const section = page.locator('quader-registry-presets');
  await expect(section).toContainText(ui('presets.empty', locale));
  await section.scrollIntoViewIfNeeded();
  yield 'empty';
  await page.unroute('**/api/v1/settings/registry-presets');
}

const upstreams: Screen[] = [
  { id: 'upstream-oci', path: `/ui/projects/${mainProject}/repositories/new/oci`, kinds: ['power'], de: true, walk: upstreamWalk('GitLab', true) },
  { id: 'upstream-npm', path: `/ui/projects/${mainProject}/repositories/new/npm`, kinds: ['power'], de: true, walk: upstreamWalk(null, false) },
  { id: 'upstream-deb', path: `/ui/projects/${mainProject}/repositories/new/deb`, kinds: ['power'], de: true, walk: upstreamWalk(null, false) },
  { id: 'upstream-ansible-hint', path: `/ui/projects/${mainProject}/repositories/new/ansible`, kinds: ['power'], walk: upstreamHint, only: [1440, 390], de: true },
];

/**
 * The download limits and the usage in Enforce (R-UI-177, R-UI-183): the settings and the usage answers are read through the
 * page's routes with the mode Enforce. The render database is shared and the setup puts it in Audit (an instance starts in
 * Enforce), so the seed's own heavy requests and another builder's run never meet a refusal of these limits, and the main
 * pictures show what Audit records: "Would have been limited". A refused and a blocked caller are pictured in Enforce.
 */
const enforceAnswers = /\/api\/v1\/(limits\/settings|usage|users\/me\/usage|projects\/[^/]+\/usage)(\/|\?|$)/;

async function inEnforce(page: Page): Promise<void> {
  await page.route(enforceAnswers, async (route) => {
    const res = await route.fetch();
    const body = (await res.text()).replaceAll('"mode":"audit"', '"mode":"enforce"');
    // answer-untyped: the server's own answers of four reads, their mode switched text for text; no member is built here.
    await route.fulfill({ response: res, body });
  });
  await page.reload();
}

/** The answers as they are again: the next width of a walk opens its page in Audit, the database's mode. */
async function backToAudit(page: Page): Promise<void> {
  await page.unroute(enforceAnswers);
}

/** A page of the limits or the usage as it opens, then the same page in Enforce. */
async function* limitsModes(page: Page): AsyncGenerator<string> {
  yield '';
  await inEnforce(page);
  await expect(page.locator('main h1')).toBeVisible();
  yield 'enforce';
  await backToAudit(page);
}

/**
 * The rules of the instance (R-UI-177, R-UI-179): as they open; for an administrator the rule dialog with the single figures
 * opened, then the switch's dialog with the preview of the last 24 hours (R-UI-182), each cancelled; then in Enforce.
 */
async function* limitRulesWalk(page: Page): AsyncGenerator<string> {
  yield '';
  const add = page.locator('main').getByRole('button', { name: ui('limits.rules.add', locale) });
  if ((await add.count()) > 0) {
    await add.click();
    const dialog = page.getByRole('dialog', { name: ui('limits.rule.add-title', locale) });
    await expect(dialog).toBeVisible();
    await dialog.getByRole('combobox', { name: ui('limits.rule.profile', locale) }).selectOption('restricted');
    await dialog.getByRole('button', { name: ui('limits.rule.single', locale) }).click();
    await expect(dialog.locator('input[name="cachedBytesPerHour"]')).toBeVisible();
    yield 'add-rule';
    await dialog.getByRole('button', { name: ui('limits.cancel', locale) }).click();
    await page.locator('main').getByRole('button', { name: ui('limits.mode.to-enforce', locale) }).click();
    await expect(page.getByRole('dialog', { name: ui('limits.mode.to-enforce-title', locale) })).toBeVisible();
    yield 'switch';
    await page.getByRole('dialog').getByRole('button', { name: ui('limits.cancel', locale) }).click();
  }
  await inEnforce(page);
  await expect(page.locator('main quader-limit-mode')).toContainText('Enforce');
  yield 'enforce';
  // The switch back removes the protection: its dialog says so (Q-LIM-4).
  const toAudit = page.locator('main').getByRole('button', { name: ui('limits.mode.to-audit', locale) });
  if ((await toAudit.count()) > 0) {
    await toAudit.click();
    await expect(page.getByRole('dialog', { name: ui('limits.mode.to-audit-title', locale) })).toBeVisible();
    yield 'to-audit';
    await page.getByRole('dialog').getByRole('button', { name: ui('limits.cancel', locale) }).click();
  }
  await backToAudit(page);
}

/** A list of the usage: as it opens, with its filter drawer, then in Enforce (R-UI-183). */
async function* usageWalk(page: Page): AsyncGenerator<string> {
  yield '';
  await page.locator('main .filter-toggle').first().click();
  await expect(page.getByRole('dialog', { name: ui('filters.title', locale) })).toBeVisible();
  yield 'filters';
  await page.keyboard.press('Escape');
  await inEnforce(page);
  await expect(page.locator('main h1')).toBeVisible();
  yield 'enforce';
  await backToAudit(page);
}

/** A caller's usage (R-UI-184, R-UI-185): as it opens, with the explanation for a repository, the history as a table, in Enforce. */
async function* usageDetailWalk(page: Page): AsyncGenerator<string> {
  yield '';
  const explain = page.locator('main').getByRole('button', { name: ui('explain.open', locale) });
  await explain.click();
  // The panel opens over 200 ms with its content clipped: a field focused meanwhile scrolls the clipped content, and the button under
  // it moves with the opening, so on a loaded runner the press of the click landed on the button and its release beside it, and
  // nothing was submitted (stopped at 390 px, 2026-11-24). The walk acts once the panel stands open.
  await expect(explain).toHaveAttribute('aria-expanded', 'true');
  await page.evaluate(() => Promise.all(document.getAnimations().map((a) => a.finished.catch(() => undefined))));
  await page.locator('#explain-repository').fill(`${mainProject}/npm-internal`);
  await page.locator('main quader-limit-explain').getByRole('button', { name: ui('explain.ask', locale), exact: true }).click();
  await expect(page.locator('main ol.steps li').first()).toBeVisible();
  yield 'explain';
  await page.locator('main quader-usage-history').getByRole('button', { name: ui('vuln.trend.show-table', locale) }).click();
  yield 'table';
  // R-UI-242: the caller also took something through the seed's Bastion, answered in the browser (the profile runs no Bastion, and no
  // Bastion reports usage yet): By place lists the installation, the Bastion and the sum. The three screens of this walk read the detail
  // from three addresses: the instance's caller, a project's caller and the own usage of the profile (Q-UI-1593).
  const detail = (url: URL): boolean => /^\/api\/v1\/((projects\/[^/]+\/)?usage\/subjects\/|users\/me\/usage$)/.test(url.pathname);
  await page.route(detail, (route) =>
    amend<'UsageDetail'>(route, (body) => {
      const first = body.budgets[0];
      if (first) {
        const used = (n: number) => (f: Schema<'UsageBudgetFigure'>): Schema<'UsageBudgetFigure'> => ({ ...f, used: n });
        body.budgets.push({
          ...first,
          place: { kind: 'bastion', bastion: seededBastion.name },
          figures: {
            ...first.figures,
            requestsPerHour: used(4_200)(first.figures.requestsPerHour),
            uncachedBytesPerHour: used(1_800_000_000)(first.figures.uncachedBytesPerHour),
            bytesPerDay: used(31_000_000_000)(first.figures.bytesPerDay),
          },
        });
      }
      return body;
    }),
  );
  await page.reload();
  await expect(page.locator('main quader-usage-places')).toBeVisible();
  yield 'places';
  // One reload into Enforce: a reload right after another left the first document's sign-in call in flight when the second began, a
  // call Chromium cancels without a "failed" that `settle` would hear; every later state then waited out its 15 s, and the screen ran past
  // its 5 minutes at 390 px on the runners (2026-11-27).
  await page.unroute(detail);
  await inEnforce(page);
  await expect(page.locator('main h1')).toBeVisible();
  yield 'enforce';
  await backToAudit(page);
}

/** The section **Download limits** of a settings page opened (R-UI-180), then the rule dialog of an Owner. */
async function* limitsSectionOpen(page: Page): AsyncGenerator<string> {
  yield '';
  const { section, toggle } = sectionHeaded(page, ui('limits.section.heading', locale));
  await toggle.click();
  await expect(toggle).toHaveAttribute('aria-expanded', 'true');
  yield 'limits';
  const add = section.getByRole('button', { name: ui('limits.rules.add', locale) });
  if ((await add.count()) === 0) return;
  await add.click();
  await expect(page.getByRole('dialog', { name: ui('limits.rule.add-title', locale) })).toBeVisible();
  yield 'add-rule';
  await page.getByRole('dialog').getByRole('button', { name: ui('limits.cancel', locale) }).click();
}

// ---- The signatures (R-SIG-035 to R-SIG-038) ----

/** Opens every fold of the details of the signatures (Technical details), each once the one before it stands still. */
async function openTechnical(page: Page): Promise<void> {
  for (const fold of await page.locator('main quader-signature-report quader-disclosure button.inline-toggle').all()) {
    await fold.click();
    await expect(fold).toHaveAttribute('aria-expanded', 'true');
    // A fold that opens moves the next one down: its click waits for the end of it.
    await page.evaluate(() => Promise.all(document.getAnimations().map((a) => a.finished.catch(() => undefined))));
  }
}

/**
 * The tab **Signatures** of the versions of one package in every state (R-SIG-009, R-SIG-035): Verified · public with npm's registry
 * signature and a provenance, its technical details opened, Verified · internal, a blocked signer, an invalid provenance, one that
 * waits and none; the blocked signer again with a signature no key has checked (Q-SIG-66870), and as a reader outside the company is
 * told it, without the administrator's reason (Q-SIG-138360), both answered in the browser.
 */
async function* signatureVersions(page: Page): AsyncGenerator<string> {
  await expect(page.locator('main [data-testid="signature-entry"]').first()).toBeVisible();
  yield '';
  await openTechnical(page);
  yield 'technical';
  for (const [state, version] of Object.entries(signedVersions).filter(([k]) => k !== 'public')) {
    await page.goto(`${ver(P, manyVersionsPackage, version)}?tab=signatures`);
    await expect(page.locator('main [data-testid="signature-state"]')).toBeVisible();
    yield state;
  }
  // R-SIG-056: the same local version as an installation with a signing identity answers it, Quader's npm signature beside the
  // publisher's provenance and its receipt under Attestations, the receipt's fold opened (renders/receipts.ts).
  const report = `**/api/v1/packages/*/versions/${signedVersions.public}/signatures`;
  await page.goto(`${ver(P, manyVersionsPackage, signedVersions.public)}?tab=signatures`);
  await reloadWith<'SignatureVersionReport'>(page, report, issuedVersion);
  await expect(page.locator('main [data-testid="signature-receipt"]')).toBeVisible();
  await page.locator('main [data-testid="signature-receipt"] quader-disclosure button.inline-toggle').click();
  await page.evaluate(() => Promise.all(document.getAnimations().map((a) => a.finished.catch(() => undefined))));
  yield 'issued';
  await page.unroute(report);
  const blocked = `**/api/v1/packages/*/versions/${signedVersions.blocked}/signatures`;
  await page.goto(`${ver(P, manyVersionsPackage, signedVersions.blocked)}?tab=signatures`);
  await reloadWith<'SignatureVersionReport'>(page, blocked, (b) => ({
    ...b,
    repositories: b.repositories.map((r) => ({ ...r, signatures: r.signatures.map((e) => (e.trust?.block ? { ...e, state: 'no_key' as const } : e)) })),
  }));
  await expect(page.locator('main [data-testid="signature-blocked-sentence"]')).toBeVisible();
  yield 'blocked-unchecked';
  await reloadWith<'SignatureVersionReport'>(page, blocked, (b) => ({
    ...b,
    repositories: b.repositories.map((r) => ({ ...r, signatures: r.signatures.map(withoutReason) })),
  }));
  await expect(page.locator('main [data-testid="signature-blocked-sentence"]')).toBeVisible();
  yield 'blocked-external';
  await page.unroute(blocked);
}

/** A signature whose block comes without its reason, as an external account is told it. */
const withoutReason = (e: Schema<'SignatureEntry'>): Schema<'SignatureEntry'> =>
  e.trust?.block ? { ...e, trust: { ...e.trust, block: { ...e.trust.block, reason: null } } } : e;

/** A signature whose check failed (R-SIG-009): the tab **Signatures**, then its file. The seed's waiting signature is changed in the browser. */
async function* signatureCheckFailed(page: Page): AsyncGenerator<string> {
  const failed: Schema<'SignatureStatus'> = { state: 'check_failed', stale: false };
  const version = `**/api/v1/packages/*/versions/${signedVersions.pending}`;
  await changeAnswer<'PackageVersion'>(page, version, (b) => ({ ...b, signatures: failed, files: b.files.map((f) => ({ ...f, signatures: failed })) }));
  await reloadWith<'SignatureVersionReport'>(page, `${version}/signatures`, (b) => ({
    ...b,
    repositories: b.repositories.map((r) => ({ ...r, state: failed.state, signatures: r.signatures.map((e) => ({ ...e, state: e.state === 'pending' ? 'failed' : e.state })) })),
  }));
  await expect(page.locator('main [data-testid="signature-entry"]').first()).toBeVisible();
  yield '';
  await page.unrouteAll({ behavior: 'ignoreErrors' });
}

/**
 * The image's tab **Signatures** (R-SIG-024): its signatures and, apart, its attestations and SBOMs; with Quader's receipt standing as
 * its referrer (R-SIG-056); an older tag whose signature is past the end date its signer set (R-SIG-007, Q-SIG-8370); then the image no
 * anchor knows, whose older cosign signature tag puts its receipt behind the API, as the page says (R-SIG-054). The receipts are the real
 * answers changed in the browser (renders/receipts.ts).
 */
async function* signatureImages(page: Page): AsyncGenerator<string> {
  await expect(page.locator('main .sig-attestations table')).toBeVisible();
  yield '';
  await openTechnical(page);
  yield 'technical';
  const image = `**/api/v1/packages/*/versions/${signedImage.tag}/signatures`;
  await reloadWith<'SignatureVersionReport'>(page, image, issuedImage('referrer'));
  await expect(page.locator('main [data-testid="signature-receipt-served"]')).toContainText(ui('sig.receipt.served-referrer', locale));
  yield 'receipt';
  await page.unroute(image);
  await page.goto(`${ver(P, ociPackage, signedImage.expired)}?tab=signatures`);
  await expect(page.locator('main [data-testid="signature-entry"]')).toHaveCount(1);
  yield 'expired';
  await changeAnswer<'SignatureVersionReport'>(page, image, issuedImage('hides_signature'));
  await page.goto(`${ver(P, { format: 'oci', name: signedImage.untrusted }, '1.4.0')}?tab=signatures`);
  await expect(page.locator('main [data-testid="signature-entry"]').first()).toBeVisible();
  await expect(page.locator('main [data-testid="signature-receipt-served"]')).toContainText(ui('sig.receipt.reason-hides', locale));
  yield 'untrusted';
  await page.unroute(image);
}

/**
 * A file's section **Signatures** opened (R-SIG-035, R-SIG-010, R-SIG-056): three signature files, the pipeline that uploaded it and
 * Quader's receipt (the real answer with the receipt added in the browser, renders/receipts.ts); then one of the signature files.
 */
async function* signatureFile(page: Page): AsyncGenerator<string> {
  await expect(page.locator('main [data-testid="signature-fact"]')).toBeVisible();
  yield '';
  // The section reads the file's answer when it opens, so the change is in place before the toggle.
  const report = `**/api/v1/projects/${mainProject}/repositories/${signedFile.repo}/signatures?**`;
  await changeAnswer<'SignatureFileReport'>(page, report, issuedFile);
  const { toggle } = sectionHeaded(page, ui('files.signatures', locale));
  await toggle.click();
  await expect(page.locator('main [data-testid="signature-origin"]')).toBeVisible();
  await expect(page.locator('main [data-testid="signature-receipt"]')).toBeVisible();
  await page.evaluate(() => Promise.all(document.getAnimations().map((a) => a.finished.catch(() => undefined))));
  yield 'details';
  await page.unroute(report);
  // R-SIG-056: the same file while its receipt waits for the checks, before any is listed.
  await changeAnswer<'SignatureFileReport'>(page, report, pendingReceiptFile);
  await page.reload();
  await expect(page.locator('main [data-testid="signature-fact"]')).toBeVisible();
  // The reloaded page may keep the section open or close it, so it is opened only when it is closed, and its state is what is asserted.
  const pendingToggle = sectionHeaded(page, ui('files.signatures', locale)).toggle;
  await expect(async () => {
    if ((await pendingToggle.getAttribute('aria-expanded')) !== 'true') await pendingToggle.click();
    await expect(pendingToggle).toHaveAttribute('aria-expanded', 'true', { timeout: 1_000 });
  }).toPass();
  await expect(page.locator('main [data-testid="signature-receipt-pending"]')).toBeVisible();
  await page.evaluate(() => Promise.all(document.getAnimations().map((a) => a.finished.catch(() => undefined))));
  yield 'receipt-pending';
  await page.unroute(report);
  await page.goto(`${P}/repositories/${signedFile.repo}/files/${signedFile.folder}/${signedFile.name}.asc`);
  await expect(page.locator('main dl.file-facts')).toBeVisible();
  yield 'sibling';
}

/**
 * A PyPI version's tab **Signatures** (R-SIG-083, R-PYPI-030): the wheel's publish attestation and provenance held to the GitHub workflow
 * its publisher names and the sdist's signed by another workflow, then their technical details opened; then the yanked version, whose
 * attestation names a publisher Quader does not compare.
 */
async function* pypiSignatures(page: Page): AsyncGenerator<string> {
  await expect(page.locator('main [data-testid="signature-published-from"]').first()).toBeVisible();
  yield '';
  await openTechnical(page);
  yield 'technical';
  await page.goto(`${ver(O, pypiProject, pypiProject.yanked)}?tab=signatures`);
  await expect(page.locator('main [data-testid="signature-published-from"]')).toBeVisible();
  yield 'unknown';
}

/**
 * A gem signed over SHA-1 (R-GEMS-027, R-SIG-035): its tab **Signatures** at the local repository and the virtual one that serves it,
 * the technical details opened with the check's note; the version refused by a gate, whose banner names the algorithm (R-SIG-068; the
 * member `refused` is the server's answer changed in the browser); the gem's file, whose fact says the same words.
 */
async function* weakGemSignature(page: Page): AsyncGenerator<string> {
  await expect(page.locator('main [data-testid="signature-entry"]').first()).toBeVisible();
  yield '';
  await openTechnical(page);
  yield 'technical';
  const refused: Schema<'SignatureStatus'> = { state: 'unsupported', stale: false, refused: true, refusedReason: 'not_checked' };
  const details = `**/api/v1/packages/*/versions/${weakGem.version}`;
  await reloadWith<'PackageVersion'>(page, details, (b) => ({ ...b, signatures: refused, files: b.files.map((f) => ({ ...f, signatures: refused })) }));
  await expect(page.locator('main [data-testid="signature-banner"]').first()).toBeVisible();
  yield 'refused';
  await page.unroute(details);
  await page.goto(`${O}/repositories/${weakGem.repo}/files/${weakGem.path}`);
  await expect(page.locator('main [data-testid="signature-fact"]')).toBeVisible();
  yield 'file';
}

/**
 * Set up client of a VS Code extension remote (formats/vsx.md R-VSX-024, R-VSX-005): VSCodium as it opens with the level line and VS Code's
 * sentence; VSCodium's product.json opened; code-server, which sends the token and has no level line; Kiro's policy; Devin Desktop marked
 * as not tested; every section of the guide open.
 */
async function* vsxSetupWalk(page: Page): AsyncGenerator<string> {
  await expect(page.locator('main [data-testid="setup-vsx-vscode"]')).toBeVisible();
  yield '';
  const fold = page.locator('main quader-setup-steps quader-disclosure button.inline-toggle').first();
  if ((await fold.count()) > 0) {
    await fold.click();
    await page.evaluate(() => Promise.all(document.getAnimations().map((a) => a.finished.catch(() => undefined))));
    yield 'product';
  }
  const select = page.locator('main select#setup-client');
  for (const client of ['code-server', 'kiro', 'devin-desktop']) {
    await select.selectOption(client);
    await expect(page).toHaveURL(new RegExp(`client=${client}`));
    await expect(page.locator('main quader-setup-snippet pre').first()).toBeVisible();
    yield client;
  }
  if (await openExplanation(page)) yield 'guide';
}

/**
 * Set up client of a local or a virtual VS Code extension repository (formats/vsx.md R-VSX-034): the editor it opens with, which publishes
 * nothing, then ovsx with its publish, the token's row beside the level line and the line about the publisher's name opened, then the
 * publish of a pipeline without a token in its fold.
 */
async function* vsxPublishSetupWalk(page: Page): AsyncGenerator<string> {
  await expect(page.locator('main [data-testid="setup-vsx-level"]')).toBeVisible();
  yield '';
  await page.locator('main select#setup-client').selectOption('ovsx');
  await expect(page.locator('main section[aria-labelledby="step-publish"] pre[data-snippet="ovsx.publish"]')).toBeVisible();
  await page.locator('main [data-testid="setup-vsx-claim"] button.inline-toggle').click();
  await page.evaluate(() => Promise.all(document.getAnimations().map((a) => a.finished.catch(() => undefined))));
  yield 'ovsx';
  // The second way of the publish: a pipeline's job without a token (R-VSX-027), its fold of GitHub Actions opened.
  const pipeline = page.locator('main section[aria-labelledby="step-publish"] quader-disclosure.second-way').first();
  await pipeline.locator('button').first().click();
  await expect(pipeline.locator('pre')).toBeVisible();
  await page.evaluate(() => Promise.all(document.getAnimations().map((a) => a.finished.catch(() => undefined))));
  yield 'ovsx-pipeline';
}

/**
 * A version of the team's own extension (formats/vsx.md R-VSX-034, vsx.ts): the details of the newest, which the local repository holds, with
 * No signature, who uploaded it and the member the virtual has it from; then the version the remote stored, whose member is the remote.
 */
async function* vsxOwnWalk(page: Page): AsyncGenerator<string> {
  await expect(page.locator('main [data-testid="vsx-member"]')).toBeVisible();
  yield '';
  await page.goto(`${ver(O, vsxOwn, vsxOwn.cached)}?tab=details`);
  await expect(page.locator('main [data-testid="vsx-member"]')).toBeVisible();
  yield 'cached';
}

/**
 * A VS Code extension's version (formats/vsx.md R-VSX-025, vsx.ts): the tab Details of portal-tools 1.4.0 with its four platforms and their
 * signatures, its publisher verified by the upstream, its pack of three with the decision of each, one blocked; then its technical details
 * opened with the extension's UUID and the keys' IDs.
 */
async function* vsxDetailsWalk(page: Page): AsyncGenerator<string> {
  await expect(page.locator('main [data-testid="vsx-platforms"]')).toBeVisible();
  await expect(page.locator('main .dependency-list .badge').first()).toBeVisible();
  yield '';
  await page.locator('main quader-vsx-extension quader-disclosure button.inline-toggle').click();
  await page.evaluate(() => Promise.all(document.getAnimations().map((a) => a.finished.catch(() => undefined))));
  yield 'technical';
}

/**
 * A VS Code extension's stored .vsix (formats/vsx.md R-VSX-015): the signed version's file with its section **Signatures** opened, then
 * its technical details, then the version whose key the registry no longer serves. An extension has no version page before its view, so
 * the stored file's page is where its signature shows. The signature job checks a fill's signature after the seed: each waits until the
 * file's report names no signature that is not checked yet, read as the page reads it, so that a render shows the verdict.
 */
async function* vsxSignatures(page: Page): AsyncGenerator<string> {
  const checked = async (version: string): Promise<void> => {
    const path = vsxFile(version);
    const report = `/api/v1/projects/${otherProject}/repositories/${vsxRepos.remote}/signatures?path=${encodeURIComponent(path)}`;
    await expect
      .poll(async () => {
        const res = await page.request.get(report);
        if (!res.ok()) return false;
        const body = (await res.json()) as { signatures: { state: string }[] };
        return body.signatures.length > 0 && body.signatures.every((e) => e.state !== 'pending');
      }, { timeout: 30_000 })
      .toBe(true);
    await page.goto(`${O}/repositories/${vsxRepos.remote}/files/${path}`);
    await sectionHeaded(page, ui('files.signatures', locale)).toggle.click();
    await expect(page.locator('main [data-testid="signature-entry"]').first()).toBeVisible();
    await page.evaluate(() => Promise.all(document.getAnimations().map((a) => a.finished.catch(() => undefined))));
  };
  await checked(vsxExtension.signed);
  yield '';
  await openTechnical(page);
  yield 'technical';
  await checked(vsxExtension.keyless);
  yield 'keyless';
}

/**
 * The version a PyPI remote fetched and its upstream yanked (formats/pypi.md Q-PYPI-63, Q-UI-2148): as the seed holds it, where the local
 * repository holds it longest and its banner says **Yanked.**; then as a version only the remote holds, its details' arrival and holders
 * narrowed to the remote's, whose banner says **Yanked upstream.** The seed's remote fetches from the local repository, which always
 * holds the version first.
 */
async function* pypiUpstreamYank(page: Page): AsyncGenerator<string> {
  await expect(page.locator('main [data-testid="yank-banner"]')).toBeVisible();
  yield '';
  const detail = `**/api/v1/packages/*/versions/${pypiProject.yanked}`;
  await page.route(detail, (route) =>
    amend<'PackageVersion'>(route, (b) => ({ ...b, arrivedBy: 'fetch', repositories: b.repositories.filter((r) => r.class === 'remote') })),
  );
  await page.reload();
  await expect(page.locator('main [data-testid="yank-banner"]')).toBeVisible();
  yield 'remote';
  await page.unroute(detail);
}

/** A PyPI file's page (R-PYPI-030): its badge among the facts, then its section **Signatures** opened. */
async function* pypiAttestationFile(page: Page): AsyncGenerator<string> {
  await expect(page.locator('main [data-testid="signature-fact"] quader-signature-badge')).toBeVisible();
  yield '';
  await sectionHeaded(page, ui('files.signatures', locale)).toggle.click();
  await expect(page.locator('main [data-testid="signature-published-from"]').first()).toBeVisible();
  await page.evaluate(() => Promise.all(document.getAnimations().map((a) => a.finished.catch(() => undefined))));
  yield 'details';
}

/** The sections of **Settings › Signatures** by their content, not their headings: the German pass walks the page too. */
const signatureBlocks = (page: Page): Locator => page.locator('main quader-disclosure[data-testid="signature-blocks"]');
const signatureRoot = (page: Page): Locator => page.locator('main quader-disclosure', { has: page.locator('[data-testid="signature-root"]') });

/** Opens the section **Public Sigstore root** of **Settings › Signatures**, which a reload closes. */
async function openRoot(page: Page): Promise<void> {
  const section = signatureRoot(page);
  const toggle = section.locator('button.toggle').first();
  await toggle.click();
  await expect(toggle).toHaveAttribute('aria-expanded', 'true');
  await expect(section.locator('[data-testid="signature-root"]')).toBeVisible();
  await page.evaluate(() => Promise.all(document.getAnimations().map((a) => a.finished.catch(() => undefined))));
}

/** The anchors with every key or certificate of the one with `key` expired, which no save accepts (R-SIG-015): answered in the browser. */
const withExpired = (items: readonly Schema<'SignatureAnchor'>[], key: string): Schema<'SignatureAnchor'>[] =>
  items.map((a) => (a.key === key ? { ...a, fingerprints: a.fingerprints.map((f, i) => ({ ...f, notAfter: i === 0 ? '2026-06-30T23:59:59Z' : '2025-03-31T23:59:59Z' })) } : a));

/** The anchors with the one with `key` as a restore suspended it (R-SIG-041), which only a replay of the journal does: answered in the browser. */
const withSuspended = (items: readonly Schema<'SignatureAnchor'>[], key: string): Schema<'SignatureAnchor'>[] =>
  items.map((a) => (a.key === key ? { ...a, enabled: false, applied: false, suspendedAt: '2026-12-30T21:14:00Z' } : a));

/**
 * The settings as an auditor reads them, then as an external one does, answered in the browser: neither who blocked a signer nor why
 * (Q-SIG-138360), nor who changed the settings and made the signing identity (Q-SIG-139600).
 */
async function* signatureSettingsRead(page: Page): AsyncGenerator<string> {
  await expect(page.locator('main quader-anchor-table tbody tr').first()).toBeVisible();
  yield '';
  const settings = '**/api/v1/signatures/settings';
  const signing = '**/api/v1/signing/identity';
  const blocks = '**/api/v1/signatures/blocks';
  await reloadWith<'SignatureSettings'>(page, settings, { updatedBy: null });
  await reloadWith<'SigningOverview'>(page, signing, (b) => {
    const shown = signingAnswer('upload')(b);
    return { ...shown, current: shown.current && { ...shown.current, createdBy: null } };
  });
  await reloadWith<'SignatureBlockList'>(page, blocks, (b) => ({ items: b.items.map((i) => ({ ...i, reason: null, createdBy: null })) }));
  await signatureBlocks(page).locator('button.toggle').first().click();
  await expect(signatureBlocks(page).locator('tbody tr').first()).toBeVisible();
  yield 'external';
  for (const url of [settings, signing, blocks]) await page.unroute(url);
}

/**
 * **Settings › Signatures** (R-SIG-036): as seeded (anchors of every kind and scope, the switch on, a block), the closed sections opened,
 * the form of each kind of anchor with a CA's More options, the form of a block, the impact of a removal and of a block; an anchor
 * whose every certificate has expired beside those of npm and nuget.org, and the tooltip of nuget.org's expired ones; an anchor a
 * restore suspended with its tooltip; then the public
 * root refreshed (the profile's own is the release's snapshot, Q-UI-1047), the switch off with a project's anchor kept, the public root
 * refreshed with a failure and a backlog, and the signatures off in the configuration. Nothing is saved.
 */
async function* signatureSettings(page: Page): AsyncGenerator<string> {
  const settings = '**/api/v1/signatures/settings';
  await expect(page.locator('main quader-anchor-table tbody tr').first()).toBeVisible();
  yield '';
  for (const section of [signatureBlocks(page), signatureRoot(page)]) {
    const toggle = section.locator('button.toggle').first();
    await toggle.click();
    await expect(toggle).toHaveAttribute('aria-expanded', 'true');
    // The opening section moves the next one's toggle: its press waits for it (Q-UI-2584).
    await settleAct(page);
  }
  yield 'sections';
  const blockSigner = signatureBlocks(page).locator('.row-actions button');
  await page.locator('main section[aria-labelledby="sig-anchors"] .row-actions button').click();
  const dialog = page.getByRole('dialog');
  await expect(dialog).toBeVisible();
  await dialog.locator('quader-disclosure button.inline-toggle').click();
  yield 'anchor-ca';
  for (const [kind, name] of [
    ['openpgp', 'anchor-openpgp'],
    ['public-key', 'anchor-public-key'],
    ['sigstore', 'anchor-sigstore'],
  ] as const) {
    await dialog.locator('select[name="kind"]').selectOption(kind);
    yield name;
  }
  await page.keyboard.press('Escape');
  await expect(dialog).toBeHidden();
  await blockSigner.click();
  await expect(dialog.locator('form')).toBeVisible();
  yield 'block';
  await page.keyboard.press('Escape');
  await expect(dialog).toBeHidden();
  // The impact before a removal and a block (R-SIG-071, R-SIG-074), answered in the browser: the profile gates no repository. The block's
  // lists the two artifacts of the signer that releases keep serving (Q-SIG-424); 'block-impact-no-releases' the dialog without any.
  const impact = '**/api/v1/signatures/impact';
  let released = gateReleases().slice(0, 2);
  await page.route(impact, (route) =>
    answer<'SignatureImpact'>(route, {
      artifacts: 1328,
      repositories: 23,
      complete: true,
      bound: 'exact',
      byRepository: [
        { repository: `${mainProject}/images`, artifacts: 1120 },
        { repository: `${mainProject}/npm-vendor`, artifacts: 140 },
        { repository: 'customer-portal-release-delivery/signed-release-artifacts', artifacts: 61 },
        { repository: `${otherProject}/collections`, artifacts: 7 },
      ],
      released,
      releasedCount: released.length,
    }),
  );
  // The anchor by its name, which is data.
  await page.locator('main quader-anchor-table tr').filter({ hasText: 'Release key 2026' }).locator('td.actions button').click();
  await expect(dialog).toBeVisible();
  yield 'impact';
  await page.keyboard.press('Escape');
  await expect(dialog).toBeHidden();
  await blockSigner.click();
  await dialog.locator('input[name="value"]').fill('9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08');
  await dialog.locator('textarea[name="reason"]').fill('The key of the old build server was copied.');
  await dialog.locator('button[type="submit"]').click();
  await expect(dialog.locator('[data-testid="block-released"]')).toBeVisible();
  // The list of releases and its choice, at the end of the dialog's body.
  await dialog.locator('[data-testid="block-withdraw"]').scrollIntoViewIfNeeded();
  yield 'block-impact';
  await page.keyboard.press('Escape');
  await expect(dialog).toBeHidden();
  released = [];
  await blockSigner.click();
  await dialog.locator('input[name="value"]').fill('9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08');
  await dialog.locator('textarea[name="reason"]').fill('The key of the old build server was copied.');
  await dialog.locator('button[type="submit"]').click();
  await expect(dialog.locator('[data-testid="block-impact"]')).toBeVisible();
  yield 'block-impact-no-releases';
  await page.keyboard.press('Escape');
  await expect(dialog).toBeHidden();
  await page.unroute(impact);
  const anchors = '**/api/v1/signatures/anchors*';
  await reloadWith<'SignatureAnchorList'>(page, anchors, (b) => ({ ...b, items: withExpired(b.items, 'example-code-signing') }));
  await expect(page.locator('main quader-anchor-table td .warn')).toHaveCount(1);
  yield 'anchors-expired';
  await page.locator('main quader-anchor-table tr').filter({ hasText: 'nuget.org repository signing certificates' }).locator('.expiry-note').focus();
  yield 'anchor-expiry-tip';
  await reloadWith<'SignatureAnchorList'>(page, anchors, (b) => ({ ...b, items: withSuspended(b.items, 'release-key-2026') }));
  await page.locator('main [data-testid="anchor-suspended"]').focus();
  yield 'anchor-suspended';
  await page.unroute(anchors);
  // The profile does not refresh the public root (Q-UI-1047): 'sections' shows the release's snapshot, the stack's answer, and a
  // refreshed root is answered here, without a failure, and in 'switch-off' with one.
  await reloadWith<'SignatureSettings'>(page, settings, (b) => ({
    ...b,
    trustRoot: {
      source: 'refreshed',
      refresh: true,
      fetchedAt: new Date(Date.now() - 20 * 86_400_000).toISOString(),
      // Sigstore published no newer root for 20 days; the refresh of this morning confirmed the one in use (Q-SIG-536).
      checkedAt: new Date(Date.now() - 6 * 3_600_000).toISOString(),
      tufVersion: 171,
      heldRootVersion: null,
      heldNpmKeysVersion: null,
      lastError: null,
      lastErrorAt: null,
    },
  }));
  await openRoot(page);
  yield 'root-refreshed';
  await reloadWith<'SignatureSettings'>(page, settings, (b) => ({
    ...b,
    projectAnchors: false,
    backlog: { pending: 1240, stale: 38211 },
    trustRoot: {
      source: 'refreshed',
      refresh: true,
      fetchedAt: new Date(Date.now() - 3 * 86_400_000).toISOString(),
      checkedAt: new Date(Date.now() - 26 * 3_600_000).toISOString(),
      // A stored root is newer than the release's snapshot (166), or the task does not store it (R-SIG-017).
      tufVersion: 171,
      heldRootVersion: null,
      heldNpmKeysVersion: null,
      lastError: 'tuf: fetching timestamp.json from https://tuf-repo-cdn.sigstore.dev: dial tcp: i/o timeout',
      lastErrorAt: new Date(Date.now() - 2 * 3_600_000).toISOString(),
    },
  }));
  await openRoot(page);
  yield 'switch-off';
  await reloadWith<'SignatureSettings'>(page, settings, (b) => ({ ...b, enabled: false }));
  yield 'off';
  await page.unroute(settings);
}

/**
 * The section **Signing identity** of **Settings › Signatures** (R-SIG-056): the page without an identity is the real answer and
 * `admin-settings-signatures`' first picture; here, for the holder of `security-settings:write`, the form of **Create signing key**
 * with its More options; then, for both kinds, a key request shown, one beside the identity it replaces (their values at one x), an upload that expires in 12 days with two previous identities
 * (the section opened), the Helm values' identity of a P-384 key that signs no npm package, and the Helm values with a refused pair of an RSA key; signing off, with an identity and without one. The states are answered in the browser
 * (renders/signing.ts); nothing is saved. The walk finds its controls by their message IDs, so the German pass renders the same states.
 */
async function* signingIdentity(page: Page): AsyncGenerator<string> {
  const url = '**/api/v1/signing/identity';
  const section = page.locator('main quader-signing-identity');
  await expect(section.locator('[data-testid="signing-none"]')).toBeVisible();
  const create = section.getByRole('button', { name: ui('signing.key.heading', locale) });
  if ((await create.count()) > 0) {
    await create.click();
    const dialog = page.getByRole('dialog', { name: ui('signing.key.heading', locale) });
    await expect(dialog).toBeVisible();
    await dialog.locator('quader-disclosure button.inline-toggle').click();
    await page.evaluate(() => Promise.all(document.getAnimations().map((a) => a.finished.catch(() => undefined))));
    yield 'create';
    await dialog.getByRole('button', { name: ui('signing.dialog.cancel', locale) }).click();
  }
  await reloadWith<'SigningOverview'>(page, url, signingAnswer('pending'));
  await expect(section.locator('quader-code-window')).toBeVisible();
  yield 'pending';
  await reloadWith<'SigningOverview'>(page, url, signingAnswer('replace'));
  await expect(section.locator('[data-testid="signing-facts-current"]')).toBeVisible();
  await expect(section.locator('[data-testid="signing-pending"]')).toBeVisible();
  yield 'replace';
  await reloadWith<'SigningOverview'>(page, url, signingAnswer('upload'));
  const { toggle } = sectionHeaded(page, ui('signing.prev', locale));
  await toggle.click();
  await expect(toggle).toHaveAttribute('aria-expanded', 'true');
  await page.evaluate(() => Promise.all(document.getAnimations().map((a) => a.finished.catch(() => undefined))));
  // The job's backlog of both kinds in its quiet line (R-SIG-055 `backlog`); the Helm values' state below has none ("Nothing waits").
  await expect(section.locator('[data-testid="signing-backlog"]')).not.toHaveText(ui('signing.backlog.idle', locale));
  yield 'upload';
  await reloadWith<'SigningOverview'>(page, url, signingAnswer('helm'));
  await expect(section.locator('[data-testid="signing-facts-current"]')).toBeVisible();
  await expect(section.locator('[data-testid="signing-no-npm"]')).toBeVisible();
  await expect(section.locator('[data-testid="signing-backlog"]')).toHaveText(ui('signing.backlog.idle', locale));
  yield 'helm';
  await reloadWith<'SigningOverview'>(page, url, signingAnswer('helm-refused'));
  await expect(section.locator('[data-testid="signing-refused"]')).toBeVisible();
  yield 'helm-refused';
  // signing.enabled false (R-SIG-058): with an identity, whose npm keys stay listed, then without one.
  for (const [current, name] of [[true, 'off'], [false, 'off-none']] as const) {
    await reloadWith<'SigningOverview'>(page, url, (b) => ({ ...(current ? signingAnswer('upload')(b) : b), enabled: false }));
    await expect(section.locator('[data-testid="signing-off"]')).toBeVisible();
    await expect(section.locator('[data-testid="signing-facts-current"]')).toHaveCount(current ? 1 : 0);
    yield name;
  }
  await page.unroute(url);
}

/**
 * The client setup page as it opens, then with the step **Verify** (R-SIG-056): the profile holds no signing identity, so the tab is the real
 * answer with the server's snippet added in the browser (renders/verify.ts).
 */
async function* setupVerify(page: Page): AsyncGenerator<string> {
  yield '';
  const url = '**/api/v1/projects/*/repositories/*/client-setup*';
  await reloadWith<'ClientSetup'>(page, url, withVerify);
  // npm's step holds npm audit signatures before the attestation's command: the last one is the server's added snippet either way.
  await expect(page.locator('main section[aria-labelledby="step-verify"] quader-setup-snippet pre').last()).toBeVisible();
  yield 'verify';
  await page.unroute(url);
}

/**
 * The project's section **Trust anchors** opened (R-SIG-037), its form for an Owner; its anchor with its key expired; then the switch off,
 * with the anchor not applied.
 */
async function* projectAnchors(page: Page): AsyncGenerator<string> {
  const anchors = `**/api/v1/projects/${mainProject}/signatures/anchors`;
  const { toggle } = sectionHeaded(page, ui('sig.project.heading', locale));
  await toggle.click();
  await expect(toggle).toHaveAttribute('aria-expanded', 'true');
  await page.evaluate(() => Promise.all(document.getAnimations().map((a) => a.finished.catch(() => undefined))));
  yield '';
  const add = page.getByRole('button', { name: ui('sig.form.heading', locale) });
  if ((await add.count()) > 0) {
    await add.click();
    await expect(page.getByRole('dialog', { name: ui('sig.form.heading-project', locale) })).toBeVisible();
    yield 'add';
    await page.getByRole('dialog').getByRole('button', { name: ui('sig.form.cancel', locale) }).click();
  }
  await reloadWith<'ProjectSignatureAnchorList'>(page, anchors, (b) => ({ ...b, items: withExpired(b.items, 'web-team-release-key') }));
  const again = sectionHeaded(page, ui('sig.project.heading', locale));
  await again.toggle.click();
  await expect(page.locator('main quader-anchor-table td .warn')).toHaveCount(1);
  await settleAct(page);
  yield 'expired';
  await reloadWith<'ProjectSignatureAnchorList'>(page, anchors, (b) => ({ ...b, items: withSuspended(b.items, 'web-team-release-key') }));
  const suspended = sectionHeaded(page, ui('sig.project.heading', locale));
  await suspended.toggle.click();
  await page.locator('main [data-testid="anchor-suspended"]').focus();
  await settleAct(page);
  yield 'suspended';
  await reloadWith<'ProjectSignatureAnchorList'>(page, anchors, (b) => ({
    ...b,
    projectAnchors: false,
    items: b.items.map((a) => ({ ...a, applied: false })),
  }));
  const off = sectionHeaded(page, ui('sig.project.heading', locale));
  if ((await off.toggle.count()) > 0) {
    await off.toggle.click();
    await expect(page.locator('main [data-testid="project-anchors-off"]')).toBeVisible();
    yield 'off';
  }
  await page.unroute(anchors);
}

/** A remote repository's closed section **Signatures** opened (R-SIG-040): the fetch of the upstream's signatures. */
async function* signaturesSection(page: Page): AsyncGenerator<string> {
  const { toggle } = sectionHeaded(page, ui('repo.signatures.heading', locale));
  await toggle.click();
  await expect(toggle).toHaveAttribute('aria-expanded', 'true');
  await page.evaluate(() => Promise.all(document.getAnimations().map((a) => a.finished.catch(() => undefined))));
  yield '';
  // The gate on and the fetch off, unsaved: what is refused then (R-SIG-074), in OCI's words and in the general ones.
  const form = page.locator('main [data-testid="repo-signatures"]');
  await form.locator('quader-checkbox input').first().check();
  await form.locator('.fetch quader-checkbox input').uncheck();
  await expect(form.locator('[data-testid="gate-fetch-off"]')).toBeVisible();
  yield 'fetch-off';
}

/**
 * The dashboard's view **Signatures** (R-SIG-038): the findings, the drawer, a filter of a kind, the blocked signer without the
 * administrator's reason (Q-SIG-138360), and the empty list.
 */
async function* signatureFindings(page: Page): AsyncGenerator<string> {
  await expect(page.locator('main tbody tr').first()).toBeVisible();
  yield '';
  // The findings' own head, after the refused downloads' (R-SIG-074).
  await page.locator('main .filter-toggle').last().click();
  const drawer = page.getByRole('dialog', { name: ui('filters.title', locale) });
  await expect(drawer.locator('form.filter-form')).toBeVisible();
  yield 'filters';
  await drawer.getByRole('combobox', { name: ui('sig.findings.filter.kind', locale) }).selectOption('blocked');
  await drawer.getByRole('button', { name: ui('filters.apply', locale) }).click();
  await expect(drawer).toBeHidden();
  await expect(page.locator('main .list-filters .chip-row')).toBeVisible();
  await expect(page.locator('main tbody tr').first()).toBeVisible();
  yield 'blocked';
  await reloadWith<'SignatureFindingPage'>(page, '**/api/v1/signatures/findings?**', (b) => ({
    ...b,
    items: b.items.map((f) => (f.block ? { ...f, block: { ...f.block, reason: null } } : f)),
  }));
  await expect(page.locator('main tbody tr').first()).toBeVisible();
  yield 'external';
  await page.unroute('**/api/v1/signatures/findings?**');
  await page.route('**/api/v1/signatures/findings?**', (route) => answer<'SignatureFindingPage'>(route, { items: [], nextCursor: null }));
  await page.goto('/ui/security/signatures');
  await expect(page.getByText(ui('sig.findings.empty', locale))).toBeVisible();
  yield 'empty';
  await page.unroute('**/api/v1/signatures/findings?**');
}

// ---- The gate per repository (R-SIG-074) ----

/** The generic repository of the main project whose settings show the gate, and the anchors a choice of it names (seeded by signatures.ts). */
const gateRepo = 'assets';
const chosenAnchors = ['installation/example-code-signing', 'installation/release-key-2026', 'project/web-team-release-key', 'installation/old-build-server'];
/** A preview of thousands of artifacts with refusals of several reasons and twenty examples (R-SIG-072), answered in the browser. */
function gatePreviewOf(complete: boolean): Schema<'SignatureGatePreview'> {
  const reasons = ['missing', 'blocked', 'missing', 'invalid', 'not_chosen'] as const;
  return {
    examined: 6203,
    complete,
    artifacts: 4812,
    pass: 3410,
    pending: 12,
    refused: { missing: 1180, untrusted: 0, notChosen: 9, invalid: 3, blocked: 198, notChecked: 0 },
    examples: Array.from({ length: 20 }, (_, i) => ({
      repository: `${mainProject}/${gateRepo}`,
      path: `releases/portal-cli/1.${20 - i}.0/portal-cli-1.${20 - i}.0-linux-amd64-with-a-long-build-suffix.tar.gz`,
      package: null,
      version: null,
      reason: reasons[i % reasons.length]!,
    })),
  };
}

/** Opens the section Signatures of a repository's settings and waits for its state line or its notice. */
async function openGate(page: Page): Promise<void> {
  const { toggle } = sectionHeaded(page, ui('repo.signatures.heading', locale));
  await toggle.click();
  await expect(toggle).toHaveAttribute('aria-expanded', 'true');
  await expect(page.locator('main [data-testid="gate-state"], main [data-testid="gate-checks-off"]').first()).toBeVisible();
  await page.evaluate(() => Promise.all(document.getAnimations().map((a) => a.finished.catch(() => undefined))));
}

/**
 * The section **Signatures** of a repository's settings (R-SIG-074): the gate off with the real preview of the profile (the real
 * answer); the question before switching it on, with a preview of thousands; then the stored member changed in the browser: on with any
 * anchor (the warning of Q-SIG-76), on with three chosen anchors and a removed one (read-only where an Owner may not loosen it), and the
 * checks switched off in the installation. Nothing is saved.
 */
async function* gateSection(page: Page): AsyncGenerator<string> {
  const doc = `**/api/v1/projects/${mainProject}/repositories/${gateRepo}`;
  const preview = `**/api/v1/projects/${mainProject}/repositories/${gateRepo}/signatures/preview**`;
  await openGate(page);
  yield 'off';
  await page.route(preview, (route) => answer<'SignatureGatePreview'>(route, gatePreviewOf(true)));
  await page.locator('main [data-testid="repo-signatures"] quader-checkbox input').first().check();
  await page.getByRole('button', { name: ui('repo.settings.save', locale) + ui('repo.signatures.save-for', locale) }).click();
  const dialog = page.getByRole('dialog');
  await expect(dialog).toBeVisible();
  yield 'confirm';
  await dialog.getByRole('button', { name: ui('confirm.cancel', locale) }).click();
  // A repository of the defaults has no member `signatures`.
  const gateOf = (anchors: readonly string[]) => (b: Schema<'Repository'>): Schema<'Repository'> => ({
    ...b,
    signatures: { fetch: b.signatures?.fetch ?? true, onlyVerified: true, anchors: [...anchors] },
  });
  await reloadWith<'Repository'>(page, doc, gateOf([]));
  await openGate(page);
  yield 'any';
  await page.unroute(preview);
  await page.route(preview, (route) => answer<'SignatureGatePreview'>(route, gatePreviewOf(false)));
  await reloadWith<'Repository'>(page, doc, gateOf(chosenAnchors));
  await openGate(page);
  yield 'chosen';
  await page.unroute(preview);
  await page.route(preview, (route) =>
    problem(route, { type: '/api/v1/problems/signatures_not_enabled', code: 'signatures_not_enabled', status: 409, title: 'Conflict' }),
  );
  await reloadWith<'Repository'>(page, doc, gateOf([]));
  await openGate(page);
  yield 'checks-off';
  await page.unroute(preview);
  await page.unroute(doc);
}

/** The gate's member of a signatures answer (R-SIG-073), as the walks below answer it. */
function gateView(decision: Schema<'SignatureGateView'>['decision'], over: Partial<Schema<'SignatureGateView'>> = {}): Schema<'SignatureGateView'> {
  return {
    onlyVerified: true,
    anchors: [
      { ref: 'installation/example-code-signing', title: 'Example Code Signing CA', kind: 'ca', scope: 'installation', removed: false },
      { ref: 'project/web-team-release-key', title: 'Web team release key', kind: 'openpgp', scope: 'project', removed: false },
      { ref: 'installation/old-build-server', title: null, kind: null, scope: 'installation', removed: true },
    ],
    decision,
    reason: decision === 'refused' ? 'missing' : null,
    passedBy: null,
    ...over,
  };
}

/**
 * A gate's member as the reader of the page gets it (R-SIG-073, Q-SIG-2080): the accepted anchors only who reads the repository's
 * configuration, which the server's own answer of its document shows (only the reduced one carries `signatureGate`); null else.
 */
async function gateFor(page: Page, repo: string): Promise<(gate: Schema<'SignatureGateView'>) => Schema<'SignatureGateView'>> {
  const told = await page.evaluate(async (url) => {
    const res = await fetch(url);
    if (!res.ok) throw new Error(`${url}: ${res.status}`);
    return !('signatureGate' in ((await res.json()) as object));
  }, `/api/v1/projects/${mainProject}/repositories/${repo}`);
  return (gate) => (told ? gate : { ...gate, anchors: null });
}

/** Each repository of a version's signatures answer with the gate's member. */
async function withGate(page: Page, url: string, gate: Schema<'SignatureGateView'>): Promise<void> {
  await changeAnswer<'SignatureVersionReport'>(page, url, (body) => ({ ...body, repositories: body.repositories.map((r) => ({ ...r, gate })) }));
}

/**
 * A version's files with the badge of a signer no anchor trusts (R-SIG-035): the state the screen stands for, waited for by the badge's
 * state and not its words, so the German pass renders it too (Q-UI-1076: the badge **Signed** and "signer not trusted" after it).
 */
async function* untrustedFiles(page: Page): AsyncGenerator<string> {
  await expect(page.locator('main quader-data-table.version-files [data-testid="signature-badge"][data-state="untrusted"]').first()).toBeVisible();
  yield '';
}

/**
 * A version a repository's gate refuses (R-SIG-074): the banner and the Files tab's "Refused here" without Download; its tab
 * **Signatures** with the gate's decision; for the holder of the triage right the release's dialog, and the version released, by whom,
 * when and why. The member `refused` and the gate are the profile's real answers changed in the browser.
 */
async function* refusedVersionWalk(page: Page): AsyncGenerator<string> {
  const details = `**/api/v1/packages/*/versions/${signedVersions.none}`;
  const report = `**/api/v1/packages/*/versions/${signedVersions.none}/signatures`;
  const releases = `**/api/v1/projects/${mainProject}/repositories/*/signatures/releases`;
  const refused: Schema<'SignatureStatus'> = { state: 'none', stale: false, refused: true, refusedReason: 'missing' };
  let sha = '';
  const seen = await gateFor(page, manyVersionsPackage.repo);
  await reloadWith<'PackageVersion'>(page, details, (b) => {
    sha = b.files[0]?.sha256 ?? '';
    return { ...b, signatures: refused, files: b.files.map((f) => ({ ...f, signatures: refused })) };
  });
  await expect(page.locator('main [data-testid="signature-banner"]').first()).toBeVisible();
  yield '';
  await withGate(page, report, seen(gateView('refused')));
  await page.getByRole('tab', { name: ui('pkg.tab.signatures', locale) }).click();
  await expect(page.locator('main [data-testid="gate-refused"]')).toBeVisible();
  yield 'signatures';
  const release = page.locator('main [data-testid="signature-banner"] button');
  if ((await release.count()) > 0) {
    await release.first().click();
    const dialog = page.getByRole('dialog');
    await expect(dialog).toBeVisible();
    await dialog.getByRole('textbox').fill('The vendor signs its releases from 3.6.0 on; the hotfix of ticket OPS-4711 needs this one today.');
    yield 'release';
    await dialog.getByRole('button', { name: ui('sig.release.cancel', locale) }).click();
    await withGate(page, report, seen(gateView('pass', { passedBy: { kind: 'release', signature: null } })));
    await page.route(releases, (route) =>
      answer<'SignatureReleaseList'>(route, {
        items: [
          {
            repository: `${mainProject}/${manyVersionsPackage.repo}`,
            format: manyVersionsPackage.format,
            path: `${manyVersionsPackage.name}/-/${manyVersionsPackage.name}-${signedVersions.none}.tgz`,
            package: manyVersionsPackage.name,
            version: signedVersions.none,
            sha256: sha,
            reason: 'The vendor signs its releases from 3.6.0 on; the hotfix of ticket OPS-4711 needs this one today.',
            refusedReason: 'missing',
            releasedBy: 'user:noor',
            releasedAt: new Date(Date.now() - 2 * 3_600_000).toISOString(),
          },
        ],
      }),
    );
    await reloadWith<'PackageVersion'>(page, details, (b) => b);
    await page.getByRole('tab', { name: ui('pkg.tab.signatures', locale) }).click();
    await expect(page.locator('main [data-testid="gate-released"] .release-reason')).toBeVisible();
    yield 'released';
    await page.unroute(releases);
  }
  await page.unroute(report);
  await page.unroute(details);
}

/** An image whose index passes the gate on its own signature (R-SIG-063, R-SIG-074): each platform signed through its index. */
async function* gateImage(page: Page): AsyncGenerator<string> {
  const details = `**/api/v1/packages/*/versions/${signedImage.tag}`;
  const report = `**/api/v1/packages/*/versions/${signedImage.tag}/signatures`;
  const seen = await gateFor(page, 'images');
  await page.route(details, (route) =>
    amend<'PackageVersion'>(route, (body) => {
    const given: unknown[] = Array.isArray(body.metadata['platforms']) ? body.metadata['platforms'] : [];
    const platforms =
      given.length > 1
        ? given
        : ['linux/amd64', 'linux/arm64', 'linux/arm/v7'].map((platform, i) => ({
            platform,
            digest: `sha256:${String(i + 1).repeat(64)}`,
            mediaType: 'application/vnd.oci.image.manifest.v1+json',
            size: 1024,
          }));
    return { ...body, metadata: { ...body.metadata, platforms } };
    }),
  );
  await page.route(report, (route) =>
    amend<'SignatureVersionReport'>(route, (body) => ({
      ...body,
      repositories: body.repositories.map((r) => {
        const own = r.signatures.find((e) => !e.platform) ?? r.signatures[0];
        return { ...r, gate: seen(gateView('pass', { anchors: [], passedBy: { kind: 'signature', signature: own?.id ?? null } })) };
      }),
    })),
  );
  await page.reload();
  await expect(page.locator('main [data-testid="gate-platforms"]')).toBeVisible();
  yield '';
  await page.unroute(report);
  await page.unroute(details);
}

/**
 * An image whose index the gate refuses (R-SIG-074, R-SIG-063): each platform with its own decision, one passing on its own signature
 * with its digest, one refused, one not checked yet and one never fetched; under the anchors a removed one, whose line wraps in German. The gate is
 * the profile's answer changed in the browser.
 */
async function* gateImageRefused(page: Page): AsyncGenerator<string> {
  const report = `**/api/v1/packages/*/versions/${signedImage.tag}/signatures`;
  const decisions: Pick<Schema<'SignatureGatePlatform'>, 'decision' | 'reason' | 'passedBy'>[] = [
    { decision: 'pass', reason: null, passedBy: { kind: 'signature', signature: 1 } },
    { decision: 'refused', reason: 'untrusted', passedBy: null },
    { decision: 'pending', reason: null, passedBy: null },
    { decision: 'not_stored', reason: null, passedBy: null },
  ];
  const decided = (i: number) => decisions[i % decisions.length]!;
  const seen = await gateFor(page, 'images');
  const fallback = ['linux/amd64', 'linux/arm64', 'linux/arm/v7', 'linux/s390x'].map((platform, i) => ({
    platform,
    digest: `sha256:${String(i + 1).repeat(64)}`,
  }));
  await page.route(report, (route) =>
    amend<'SignatureVersionReport'>(route, (body) => ({
      ...body,
      repositories: body.repositories.map((r) => ({
        ...r,
        gate: seen(gateView('refused', { platforms: fallback.map((p, i) => ({ ...p, ...decided(i) })) })),
      })),
    })),
  );
  await page.reload();
  await expect(page.locator('main [data-testid="gate-platform-decisions"]')).toBeVisible();
  yield '';
  await page.unroute(report);
}

/**
 * A file a repository's gate refuses (R-SIG-074): the fact "Refused here" with its reason and no Download; its section Signatures with
 * the gate's decision and, for the holder of the triage right, **Release for this repository**. The profile's answers changed in the
 * browser: the signed file of the seed, judged by a gate whose anchors do not include the one that knows its signer.
 */
async function* refusedFileWalk(page: Page): AsyncGenerator<string> {
  const item = `**/api/v1/projects/${mainProject}/repositories/${signedFile.repo}/items?**`;
  const report = `**/api/v1/projects/${mainProject}/repositories/${signedFile.repo}/signatures?**`;
  const seen = await gateFor(page, signedFile.repo);
  await reloadWith<'Item'>(page, item, (b) => ({ ...b, signatures: b.signatures && { ...b.signatures, refused: true, refusedReason: 'not_chosen' } }));
  await expect(page.locator('main [data-testid="signature-refused"]')).toBeVisible();
  yield '';
  await page.route(report, (route) =>
    amend<'SignatureFileReport'>(route, (body) => ({
      ...body,
      gate: seen(
        gateView('refused', {
          reason: 'not_chosen',
          anchors: [
            { ref: 'installation/build-server-key', title: 'Build server key', kind: 'public-key', scope: 'installation', removed: false },
            { ref: 'installation/old-build-server', title: null, kind: null, scope: 'installation', removed: true },
          ],
        }),
      ),
    })),
  );
  const { toggle } = sectionHeaded(page, ui('files.signatures', locale));
  await toggle.click();
  await expect(page.locator('main [data-testid="gate-refused"]')).toBeVisible();
  await page.evaluate(() => Promise.all(document.getAnimations().map((a) => a.finished.catch(() => undefined))));
  yield 'details';
  await page.unroute(report);
  await page.unroute(item);
}

/** A digest of 64 hex digits from a text, for the rows below. */
function digestOf(text: string): string {
  let h = 0;
  for (const c of text) h = (h * 31 + c.charCodeAt(0)) >>> 0;
  return h.toString(16).padStart(8, '0').repeat(8);
}

/** Refused downloads of several reasons, long paths, one released (R-SIG-073), answered in the browser: the profile refuses nothing. */
function refusalRows(): Schema<'SignatureRefusal'>[] {
  const at = (h: number): string => new Date(Date.now() - h * 3_600_000).toISOString();
  const row = (
    repository: string,
    format: string,
    path: string,
    pkg: string | null,
    version: string | null,
    reason: Schema<'SignatureRefusal'>['reason'],
    last: number,
    count: number,
    release: Schema<'SignatureRefusal'>['release'] = null,
  ): Schema<'SignatureRefusal'> => ({ repository, format, path, package: pkg, version, sha256: digestOf(path), reason, firstAt: at(last + 70), lastAt: at(last), count, release });
  return [
    row(`${mainProject}/images`, 'oci', 'portal/api/_tags/1.4.0', 'portal/api', '1.4.0', 'untrusted', 0.2, 41),
    row(`${mainProject}/npm-vendor`, 'npm', 'chart-render-kit/-/chart-render-kit-3.5.0.tgz', 'chart-render-kit', '3.5.0', 'missing', 1, 1287),
    row(`${otherProject}/collections`, 'ansible', 'acme/platform/1.3.0/acme-platform-1.3.0.tar.gz', 'acme.platform', '1.3.0', 'blocked', 5, 3),
    row(
      'customer-portal-release-delivery/signed-release-artifacts',
      'generic',
      'releases/customer-portal/2026.11/customer-portal-release-2026.11.3-linux-amd64-with-debug-symbols-and-third-party-licences.tar.gz',
      null,
      null,
      'not_chosen',
      9,
      12,
    ),
    row(`${otherProject}/nuget-internal`, 'nuget', 'acme.logging.abstractions/2.1.0/acme.logging.abstractions.2.1.0.nupkg', 'Acme.Logging.Abstractions', '2.1.0', 'not_checked', 26, 6, {
      reason: 'NuGet author signatures cannot be read yet; checked by hand against the vendor certificate.',
      releasedBy: 'user:noor',
      releasedAt: at(20),
    }),
    row(`${mainProject}/assets`, 'generic', 'tools/cli-1.2.0.tar.gz', null, null, 'invalid', 70, 2),
  ];
}

/**
 * The dashboard's refused downloads (R-SIG-074): rows of every kind of artifact and reason with long paths, one released; the closed
 * section **Releases** opened on a repository with its releases; the dialog of **Release for this repository**. Answered in the browser.
 */
/**
 * Releases of the gates as the API names them (Q-SIG-424): an image by its tag and manifest digest, packages by name and version, a file
 * by its path, one whose repository holds no stored file of it by its digest; the newest first.
 */
function gateReleases(): Schema<'SignatureRelease'>[] {
  const ago = (hours: number): string => new Date(Date.now() - hours * 3_600_000).toISOString();
  return [
    {
      repository: `${mainProject}/images`, format: 'oci', path: 'platform/build-agent/_tags/2026.11.3', package: 'platform/build-agent',
      version: '2026.11.3', sha256: digestOf('platform/build-agent:2026.11.3'),
      reason: 'Hotfix for the release train of 21 November; the signature of the CI job follows with the next build.',
      refusedReason: 'untrusted', releasedBy: 'user:noor', releasedAt: ago(5),
    },
    {
      repository: `${otherProject}/nuget-internal`, format: 'nuget', path: 'acme.logging.abstractions/2.1.0/acme.logging.abstractions.2.1.0.nupkg',
      package: 'Acme.Logging.Abstractions', version: '2.1.0', sha256: digestOf('acme.logging.abstractions/2.1.0/acme.logging.abstractions.2.1.0.nupkg'),
      reason: 'NuGet author signatures cannot be read yet; checked by hand against the vendor certificate.',
      refusedReason: 'not_checked', releasedBy: 'user:ada', releasedAt: ago(20),
    },
    {
      repository: 'customer-portal-release-delivery/signed-release-artifacts', format: 'generic', path: 'tools/portal-cli/4.2.0/portal-cli-linux-amd64.tar.gz',
      package: null, version: null, sha256: digestOf('portal-cli-linux-amd64.tar.gz'),
      reason: 'Released before the gate was switched on: the vendor signs from 4.3.0 on.', refusedReason: 'missing', releasedBy: 'user:noor', releasedAt: ago(30),
    },
    {
      repository: `${otherProject}/nuget-internal`, format: 'nuget', path: null, package: null, version: null, sha256: 'e'.repeat(64),
      reason: 'Released before the gate was switched on: the build agent image of the old pipeline.', refusedReason: 'missing',
      releasedBy: null, releasedAt: ago(6 * 24),
    },
  ];
}

async function* refusalsWalk(page: Page): AsyncGenerator<string> {
  const list = '**/api/v1/signatures/refusals?**';
  const releases = '**/api/v1/signatures/releases?**';
  await page.route(list, (route) => answer<'SignatureRefusalPage'>(route, { items: refusalRows(), nextCursor: null }));
  // The installation's list (Q-SIG-424); filtered by a signer, the first two.
  await page.route(releases, (route) => {
    const signer = new URL(route.request().url()).searchParams.get('signer');
    return answer<'SignatureReleasePage'>(route, { items: signer ? gateReleases().slice(0, 2) : gateReleases(), nextCursor: null });
  });
  await page.reload();
  await expect(page.locator('main [data-testid="signature-refusals"] tbody tr').first()).toBeVisible();
  yield '';
  // By its test ID, not its heading: the walk runs in German too.
  await page.locator('main [data-testid="signature-releases-section"] .toggle').first().click();
  await expect(page.locator('main [data-testid="signature-releases"] tbody tr').first()).toBeVisible();
  await page.evaluate(() => Promise.all(document.getAnimations().map((a) => a.finished.catch(() => undefined))));
  yield 'releases';
  // The link of a block's dialog: the section opens filtered to the signer.
  await page.goto(`/ui/security/signatures?signerKind=fingerprint&signer=${'9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08'}#releases`);
  await expect(page.locator('main [data-testid="signature-releases"] tbody tr').nth(1)).toBeVisible();
  await page.evaluate(() => Promise.all(document.getAnimations().map((a) => a.finished.catch(() => undefined))));
  yield 'releases-signer';
  await page.goto('/ui/security/signatures');
  await expect(page.locator('main [data-testid="signature-refusals"] tbody tr').first()).toBeVisible();
  // The side bar slides in after the load and moves the page: the press waits for it (Q-UI-2584).
  await settleAct(page);
  const release = page.locator('main [data-testid="signature-refusals"] td.actions button').first();
  if ((await release.count()) > 0) {
    await release.click();
    await expect(page.getByRole('dialog')).toBeVisible();
    yield 'release';
    await page.keyboard.press('Escape');
    await expect(page.getByRole('dialog')).toBeHidden();
  }
  await page.unroute(releases);
  await page.unroute(list);
}

/**
 * The client setup of a repository whose gate is on with chosen anchors (R-SIG-074): the line above the snippets, with the anchors for a
 * reader of the full document and without them for a plain reader, whose answer is the reduced view (Q-SIG-228).
 */
async function* gateSetup(page: Page): AsyncGenerator<string> {
  const doc = `**/api/v1/projects/${mainProject}/repositories/${gateRepo}`;
  await reloadWith<'RepositoryRead'>(page, doc, (b) =>
    'signatureGate' in b
      ? { ...b, signatureGate: true }
      : { ...b, signatures: { fetch: b.signatures?.fetch ?? true, onlyVerified: true, anchors: chosenAnchors.slice(0, 3) } },
  );
  await expect(page.locator('main [data-testid="setup-gate"]')).toBeVisible();
  yield '';
  await page.unroute(doc);
}

// ---- States the seed does not hold, answered in the browser ----

/**
 * The key of the session's storage that keeps the Details a walk opened for the page's next load; without it every load of a render
 * shows the screen as a first visit (render.spec.ts).
 */
export const KEEP_OPEN = 'quader-renders.keep-open';

/**
 * A file of a disabled repository (R-UI-193, Q-UI-965): the repository's answer, the full document and the reader's view alike, says
 * that it is disabled, so the file offers no **Download**, no download address and no download with curl, and says why once.
 */
async function* disabledFile(page: Page): AsyncGenerator<string> {
  const doc = `**/api/v1/projects/${mainProject}/repositories/assets`;
  await reloadWith<'Repository'>(page, doc, (b) => ({ ...b, disabled: true }));
  await expect(page.locator('main quader-repository-file')).toBeVisible();
  yield '';
  await page.unroute(doc);
}

/**
 * A remote's stored file whose name another repository claims, as who manages the remote reads it (Q-REPO-739), answered in the browser:
 * the reason in place of the address, no **Download**, and **Delete**.
 */
async function* claimedFile(page: Page): AsyncGenerator<string> {
  const item = `**/api/v1/projects/${mainProject}/repositories/${cachedSources.npmCache}/items?**`;
  await reloadWith<'Item'>(page, item, { notServed: 'claimed' });
  await expect(page.locator('main [data-testid="file-claimed"]')).toBeVisible();
  yield '';
  await page.unroute(item);
}

/**
 * A version that no repository serves (Q-UI-965): every repository that holds it is disabled, or virtual and reaching it only through
 * a disabled member, as the details' `available` says (R-API-029), answered in the browser. The install panel offers no command and
 * names the disabled repository; the **Files** tab offers no **Download** and has no column for it.
 */
async function* disabledVersion(page: Page): AsyncGenerator<string> {
  const details = '**/api/v1/packages/*/versions/1.1.0';
  await reloadWith<'PackageVersion'>(page, details, (b) => ({
    ...b,
    repositories: b.repositories.map((r) => ({ ...r, available: false })),
  }));
  await expect(page.locator('main [data-testid="install-disabled"]')).toBeVisible();
  await expect(page.locator('main quader-install-command')).toHaveCount(0);
  yield '';
  await page.getByRole('tab', { name: ui('pkg.tab.files', locale) }).click();
  await expect(page.locator('main .version-tabs quader-data-table tbody tr').first()).toBeVisible();
  await expect(page.locator('main .version-tabs a[download]')).toHaveCount(0);
  yield 'files';
  await page.unroute(details);
}

/**
 * A version the vulnerability gate blocks (R-VULN-015, Q-UI-1882) in every repository that holds it: the head has no Install and one
 * sentence under the facts says why while the banner "Blocked in" names them. The seed's version is held by one repository, so the case
 * of a block in one of several, where the menu keeps the others, is the unit test's (version-command.spec.ts). The render database
 * blocks no version, so the report is answered in the browser.
 */
async function* blockedVersion(page: Page): AsyncGenerator<string> {
  const report = `**/api/v1/packages/*/versions/${gradedPackage.version}/vulnerabilities`;
  await reloadWith<'VulnerabilityVersionReport'>(page, report, (b) => ({
    ...b,
    repositories: b.repositories.map((r) => ({ ...r, blocked: true, blockReason: 'triage' })),
  }));
  await expect(page.locator('main [data-testid="install-blocked"]')).toBeVisible();
  yield '';
  await page.unroute(report);
}

/**
 * The shared error notice in each of its states (R-UI-042, G5-20), on a list whose read the walk answers in the browser: a refusal for a
 * moment (503) with **Retry**, which stands on the line of the notice's text (R-UI-175); a problem whose code the app does not know, with
 * the server's sentence, the request ID, its **Copy** and the hint to give it to an administrator; and a refusal the app words itself
 * (403), without a button. The list's own state is the data table's.
 */
async function* listUnavailable(page: Page): AsyncGenerator<string> {
  const list = (url: URL): boolean => url.pathname === '/api/v1/repositories';
  const refuse = async (status: number, code: string, detail: string, title: string): Promise<void> => {
    await page.unroute(list);
    await page.route(list, (route) =>
      route.request().method() === 'GET'
        ? problem(route, { type: 'about:blank', title, status, code, detail }, { headers: { 'X-Request-Id': '7f3c9a1e5b2d48c6a0e4f1b9d8c27a65' } })
        : route.fallback(),
    );
    await page.reload();
  };
  await refuse(503, 'database_unavailable', 'The database is not reachable.', 'Service Unavailable');
  await expect(page.locator('main quader-error-notice button', { hasText: ui('error.retry', locale) })).toBeVisible();
  yield '';
  await refuse(
    500,
    'upstream_index_inconsistent',
    'The repository index of web-frontend/npm-internal lists a version whose metadata the store does not hold; the next reconciliation pass repairs it.',
    'Internal Server Error',
  );
  await expect(page.locator('main quader-error-notice .request')).toBeVisible();
  yield 'unknown-code';
  await refuse(403, 'forbidden', 'missing repositories:read', 'Forbidden');
  await expect(page.locator('main quader-error-notice', { hasText: ui('problem.forbidden', locale) })).toBeVisible();
  yield 'forbidden';
  await page.unroute(list);
}

/** The answers of the walk and its notices: the error states are what the screen renders. */
const unavailable = [
  { match: /^GET \/api\/v1\/repositories\?.* answered (503|500|403)$/, why: 'the walk answers the list 503, 500 and 403 to render the error notice\'s states' },
];
const unavailableNotice = [
  {
    match: new RegExp(['error.retry', 'failure.request-id', 'problem.forbidden'].map((id) => opening(ui(id, locale)).source.slice(1)).join('|')),
    why: 'the error states of the list, which the walk renders',
  },
];

/**
 * The *Vulnerabilities* tab of an image its repository refuses while it is not checked (R-VULN-015, R-VULN-016, Q-VULN-272): the notice
 * names what the pull is missing and what happens next: a platform image not scanned yet, one whose scan is tried again, and one whose scan
 * stopped at a bound of the scanning, the longest of the reasons. The render database scans no image, so the report is answered in the browser.
 */
async function* imageNotChecked(page: Page): AsyncGenerator<string> {
  const report = (url: URL): boolean => url.pathname.endsWith('/versions/1.4.0/vulnerabilities');
  const reportOf = (missingData: Schema<'VulnerabilityVersionReport'>['repositories'][number]['missingData'], state: 'pending' | 'failed', errorCode?: string) => (route: Route) =>
    answer<'VulnerabilityVersionReport'>(route, {
      packageId: 'render',
      version: '1.4.0',
      repositories: [
        {
          repository: `${mainProject}/images`,
          evaluation: state === 'failed' ? 'scan_failed' : 'pending_scan',
          blocked: true,
          blockReason: 'missing_data',
          missingData,
          findings: [],
          grade: {
            grade: 'N/A', open: { critical: 0, high: 0, medium: 0, low: 0, none: 0, unknown: 0 }, fixable: 0, checkedAt: null,
            evaluation: state === 'failed' ? 'scan_failed' : 'pending_scan', repository: `${mainProject}/images`,
            state: missingData === 'image_scan_retried' ? 'scan_failed' : state === 'failed' ? 'over_limits' : 'queued', stateSince: state === 'failed' ? null : new Date(Date.now() - 13 * 60_000).toISOString(), stateCode: errorCode ?? null,
          },
          images: [
            { digest: `sha256:${'a1'.repeat(32)}`, platform: 'linux/amd64', state, ...(errorCode ? { errorCode } : {}), scannedAt: null },
            { digest: `sha256:${'b2'.repeat(32)}`, platform: 'linux/arm64', state: 'pending', scannedAt: null },
          ],
        },
      ],
    });
  for (const [missingData, state, errorCode, name] of [
    ['image_not_scanned', 'pending', undefined, 'not-scanned'],
    ['image_scan_retried', 'failed', 'timeout', 'tried-again'],
    ['image_over_limits', 'failed', 'image_too_large', 'over-limits'],
  ] as const) {
    await page.unroute(report);
    await page.route(report, reportOf(missingData, state, errorCode));
    await page.reload();
    await expect(page.locator('quader-package-vulnerabilities .banner-warning')).toBeVisible();
    yield name;
  }
  await page.unroute(report);
}

/** A version's tab Vulnerabilities as it opens, its grade card shown, and no other tab. */
/**
 * An image's facts on the tab Details (formats/oci.md R-OCI-040): the first platform's row opened, with its configuration, environment,
 * labels, layers and history; then the second opened beside it. The rows are found by their place, so the German pass walks the same.
 */
async function* imagePlatformOpened(page: Page): AsyncGenerator<string> {
  const openers = page.locator('main quader-data-table tr:not(.expansion) th button[aria-controls^="platform-"]');
  await expect(openers.first()).toBeVisible();
  await openers.first().click();
  await expect(page.locator('main quader-image-details').first()).toBeVisible();
  yield 'first-platform';
  await openers.nth(1).click();
  await expect(page.locator('main quader-image-details')).toHaveCount(2);
  yield 'two-platforms';
}

/**
 * An index whose platform repeats, answered in the browser from the real one: two Windows images of the same `windows/amd64`, one per
 * Windows Server release, as a Windows image's index names them (the platform's `os.version` tells them apart, which the platform's
 * string does not carry). The server never lists an attestation (`unknown/unknown`) among the platforms (view.go). The rows read
 * "windows/amd64" alike; assistive technology and the buttons tell them apart by their place ("windows/amd64 (2 of 2)"), never by
 * the digest (R-UI-283).
 */
async function* imageRepeatedPlatform(page: Page): AsyncGenerator<string> {
  await reloadWith<'PackageVersion'>(page, `**/versions/${factsImages.tags[0]}`, (b) => {
    const md = { ...(b['metadata'] as Record<string, unknown>) };
    const platforms = (md['platforms'] as Record<string, unknown>[]) ?? [];
    const windows = (n: string) => ({ platform: 'windows/amd64', digest: `sha256:${n.padEnd(64, '0')}`, stored: false });
    md['platforms'] = [...platforms, windows('3a2022'), windows('3a2025')];
    return { ...b, metadata: md };
  });
  const repeated = page.locator('main quader-data-table tbody th quader-hash-details button[aria-label$="(2 of 2)"], main quader-data-table tbody th quader-hash-details button[aria-label$="(2 von 2)"]');
  await expect(repeated).toHaveCount(1);
  yield '';
}

/**
 * An index of more platforms than the page lists (Q-OCI-86080), answered in the browser from the real one: 100 of 240, of which the
 * repository holds seven, as an index of one image for many systems names them. The sentence under the platforms says how many are shown.
 */
async function* imageManyPlatforms(page: Page): AsyncGenerator<string> {
  await reloadWith<'PackageVersion'>(page, `**/versions/${factsImages.tags[0]}`, (b) => {
    const md = { ...(b['metadata'] as Record<string, unknown>) };
    const platforms = (md['platforms'] as Record<string, unknown>[]) ?? [];
    const named = ['linux/arm64', 'linux/riscv64', 'linux/s390x', 'windows/amd64'];
    const others = Array.from({ length: 100 - platforms.length }, (_, i) => ({
      platform: `${named[i % named.length]}/v${Math.floor(i / named.length) + 1}`,
      digest: `sha256:${(i + 1).toString(16).padStart(64, '0')}`,
      stored: false,
    }));
    return { ...b, metadata: { ...md, platforms: [...platforms, ...others], platformsMore: 140, platformsStored: 7 } };
  });
  await expect(page.locator('main [data-testid="platforms-shown"]')).toBeVisible();
  yield '';
}

/** A single image's configuration, layers and history behind the section that opens them (R-OCI-040). */
async function* imageDetailsOpened(page: Page): AsyncGenerator<string> {
  const fold = page.locator('main quader-disclosure.image-details-fold button.toggle');
  await expect(fold).toBeVisible();
  yield 'closed';
  await fold.click();
  await expect(page.locator('main quader-image-details')).toBeVisible();
  yield 'open';
}

/**
 * The page of a reader who may read the version and not the image's config blob (Q-OCI-273): the server leaves out the configurations
 * and the labels' facts, and the opened platform says to whom they are shown.
 */
async function* imageConfigHidden(page: Page): AsyncGenerator<string> {
  await reloadWith<'PackageVersion'>(page, `**/versions/${factsImages.tags[0]}`, (b) => {
    const md = { ...(b['metadata'] as Record<string, unknown>) };
    delete md['configs'];
    delete md['labeled'];
    return { ...b, metadata: md };
  });
  const openers = page.locator('main quader-data-table tr:not(.expansion) th button[aria-controls^="platform-"]');
  await openers.first().click();
  await expect(page.locator('main quader-image-details')).toBeVisible();
  yield '';
}

/** A model's page for a reader who may not read its config (R-OCI-048, Q-OCI-273): no facts, the files by their roles. */
async function* modelConfigHidden(page: Page): AsyncGenerator<string> {
  await reloadWith<'PackageVersion'>(page, `**/versions/${factsModels.kitops.tag}`, (b) => {
    const md = { ...(b['metadata'] as Record<string, unknown>) };
    delete md['configs'];
    delete md['labeled'];
    delete md['modelFacts'];
    return { ...b, metadata: md };
  });
  await expect(page.locator('main [data-testid="model-facts-hidden"]')).toBeVisible();
  yield '';
  await page.goto(page.url().replace('tab=details', 'tab=files'));
  await expect(page.locator('main quader-data-table.image-files')).toBeVisible();
  yield 'files';
}

/** The files in two layers of a model (R-OCI-041): the training code whole; the data set's first page, then its rest. */
async function* layerFiles(page: Page): AsyncGenerator<string> {
  const show = page.locator('main quader-data-table.image-files td.actions button');
  const rows = page.locator('main quader-layer-files tbody tr');
  await show.nth(2).click();
  await expect(rows).toHaveCount(8);
  yield '';
  await show.nth(1).click();
  await expect(rows).toHaveCount(100);
  yield 'long';
  await page.locator('main quader-layer-files .more button').click();
  await expect(rows).toHaveCount(128);
  yield 'whole';
}

async function* vulnerabilitiesTab(page: Page): AsyncGenerator<string> {
  await expect(page.locator('quader-package-vulnerabilities quader-grade-card').first()).toBeVisible();
  yield '';
}

/**
 * The report of a project whose advisory data is stale for one ecosystem and not imported for another (R-VULN-022, Q-UI-966): an
 * administrator reads the banners with their link to the advisory sources; a reader who cannot act on them finds the same facts in
 * the report's closed section **About these counts**, with the coverage line. The database for images is not imported either, and is
 * named as what it is, never as advisory data, in its banner and in the coverage line's part for the repositories of images waiting
 * for it (Q-VULN-273). Five repositories are not covered, for four reasons, which the line lists under it (Q-UI-1870), the longest
 * an ecosystem whose advisory data the installation does not import (Q-VULN-344).
 */
async function* staleAdvisories(page: Page): AsyncGenerator<string> {
  const summary = '**/api/v1/vulnerabilities/summary?**';
  await reloadWith<'VulnerabilitySummary'>(page, summary, (b) => ({
    ...b,
    coverage: {
      ...b.coverage,
      pendingDatabase: 1,
      // Why the repositories are not covered (Q-UI-1870): three reasons, the plural and the singular. The repository's own switch names
      // it, a link to its settings for the administrator and plain text for the plain user; the installation's reason links to the
      // advisory sources for the administrator only (Q-UI-1881); a Debian repository of own suites names itself, a link to it (Q-VULN-346).
      notCovered: 5,
      notCoveredReasons: [
        { state: 'format_not_scanned', count: 2, repositories: [] },
        { state: 'ecosystem_not_imported', count: 1, repositories: [] },
        { state: 'off_repository', count: 1, repositories: [`${mainProject}/npm-internal`] },
        { state: 'no_release', count: 1, repositories: [`${mainProject}/apt-internal`] },
      ],
    },
    data: [
      { ecosystem: 'npm', state: 'complete', stale: true, syncedAt: new Date(Date.now() - 9 * 86_400_000).toISOString() },
      { ecosystem: 'NuGet', state: 'empty', stale: false, syncedAt: null },
      { ecosystem: 'OCI', state: 'empty', stale: false, syncedAt: null },
    ],
  }));
  yield '';
  // The section stands where the report has a coverage line; every width's load is a first visit, so it starts closed.
  const about = page.locator('main quader-disclosure.vuln-about > .disclosure > .heading > button');
  if ((await about.count()) > 0) {
    await expect(about).toHaveAttribute('aria-expanded', 'false');
    await about.click();
    await expect(about).toHaveAttribute('aria-expanded', 'true');
    yield 'about';
  }
  // What the number beside a severity is and what Unknown means, where the list is a table with its headings.
  const help = page.locator('main quader-vulnerability-report thead .help-sign:visible').first();
  if ((await help.count()) > 0) {
    await pinned(page, help);
    yield 'severity-help';
  }
  await page.unroute(summary);
}

/**
 * The audit log with one event opened (R-UI-037): its facts, the time on one line, the copy buttons of its IDs on their lines; then an
 * event of an action without a name of its own and a long key, on a long path, by a user's token, answered in the browser: the key
 * breaks after a dot or an underscore, the actor's kind stands under its name; the event under it has an actor without a name, whose
 * identifier is cut in its column.
 */
async function* auditEvent(page: Page): AsyncGenerator<string> {
  await page.locator('main table.data tbody td a.details-link').first().click();
  await expect(page.locator('main section.detail dl.facts')).toBeVisible();
  yield 'event';
  // The list carries the events the panel shows: its first event becomes the long one.
  // The log reads its rows (R-OPS-055); the two rows replaced are single events.
  const list = (url: URL): boolean => url.pathname === '/api/v1/audit/rows';
  await page.route(list, (route) =>
    amend<'AuditRowList'>(route, (body) => {
      const [first, second] = body.items.map((r) => r.event);
      // The import of advisory data as the job ui-layout met it among the seed's events: an actor without a name, only its identifier,
      // and a target that is a kind and an identifier (vulnerability_source, osv:npm); the log fell to blocks at 1,440 and 1,024 px.
      const nameless = second && {
        ...second,
        action: 'vulnerability.source.imported',
        repository: null,
        path: null,
        project: null,
        resource: { type: 'vulnerability_source', id: 'osv:npm', name: null },
        actor: { ...second.actor, name: null, id: '01a208c6-2bda-776d-a125-d83c6b9ca7ac', type: 'service_account', tokenId: null, authMethod: null },
      };
      const long = first && {
        ...first,
        action: 'storage.object_lock.retention_extended',
        repository: `${longProject}/signed-release-artifacts`,
        path: 'releases/2026/11/customer-portal-installer-with-a-long-name-for-the-windows-build-agents.exe',
        actor: { ...first.actor, type: 'user', authMethod: 'bearer' },
      };
      const rows = long && nameless ? [{ event: long, group: null }, { event: nameless, group: null }, ...body.items.slice(2)] : body.items;
      return { ...body, items: rows };
    }),
  );
  // The log anew, without the event of the address: the first row opens the long one.
  await page.goto('/ui/admin/audit');
  await page.locator('main table.data tbody td a.details-link').first().click();
  await expect(page.locator('main section.detail code.fact-key')).toContainText('storage.object_lock.retention_extended');
  yield 'long-key';
  await page.unroute(list);
}

/**
 * A file's **Details** opened, then the page loaded again: the section is open as the reader left it (R-UI-067, Q-UI-319,
 * Q-UI-967), kept in the browser per user and screen. (The repository page's Details is a tab since Q-UI-1067.)
 */
async function* detailsRemembered(page: Page): AsyncGenerator<string> {
  // The file's own Details, not its section Signatures, which is a closed section of the same look.
  const toggle = page.locator('main quader-disclosure.details > .disclosure').getByRole('button', { name: 'Details', exact: true });
  // Every width's load is a first visit (render.spec.ts): the section starts closed, whatever the width before left open.
  await expect(toggle).toHaveAttribute('aria-expanded', 'false');
  await toggle.click();
  await expect(toggle).toHaveAttribute('aria-expanded', 'true');
  await page.evaluate((keep) => sessionStorage.setItem(keep, '1'), KEEP_OPEN);
  await page.reload();
  await page.waitForLoadState('networkidle');
  await expect(toggle).toHaveAttribute('aria-expanded', 'true');
  yield 'remembered';
}

/**
 * A file's **Details** opened (R-UI-010, Q-UI-1904): who holds which permission on it, for a reader of the policies with each row's
 * **Explain**, for a holder of \`manage\` without it, for a plain reader not at all. Found by its place, so the German pass walks it too.
 */
async function* effectiveOpened(page: Page): AsyncGenerator<string> {
  // The file's own Details, not its section Signatures, which is a closed section of the same look.
  const toggle = page.locator('main quader-disclosure.details > .disclosure').getByRole('button', { name: 'Details', exact: true });
  if ((await toggle.getAttribute('aria-expanded')) !== 'true') await toggle.click();
  await expect(toggle).toHaveAttribute('aria-expanded', 'true');
  await page.waitForLoadState('networkidle');
  const holders = page.locator('main quader-access-holders');
  if ((await holders.count()) > 0) {
    await expect(holders.locator('tbody tr').first()).toBeVisible();
    await holders.scrollIntoViewIfNeeded();
  }
  yield 'details';
}

const all: readonly Kind[] = ['plain', 'power', 'admin'];
/** A signed-out visitor's page asks who is signed in and is told nobody. */
const noSession = [{ match: /^GET \/api\/v1\/auth\/whoami answered 401$/, why: 'an anonymous visitor has no session' }];
const owners: readonly Kind[] = ['power', 'admin'];
const admins: readonly Kind[] = ['admin'];
/** The pinned bubbles of keepCopySection change nothing at 1,024 px that 1,440 and 390 do not show. */
const keepCopyStates: Screen['states'] = Object.fromEntries(
  ['help', 'image-gate', 'no-copy-malware', 'no-copy-vulnerabilities', 'no-copy-signatures'].map((s) => [s, { widths: [1440, 390] }]),
);
/** Who opens the security dashboard: the instance's administrator and its auditor (R-UI-158). */
const auditors: readonly Kind[] = ['admin', 'auditor'];
const P = `/ui/projects/${mainProject}`;
const O = `/ui/projects/${otherProject}`;
/** The widths of a screen whose states an overlay alone changes (`only`, Q-UI-1231). */
const narrowAndWide: readonly number[] = [1440, 390];
/** States an overlay alone changes: at 1,440 and 390 px, in dark at 1,440 px (Q-UI-1172). */
function overlays(...names: readonly string[]): NonNullable<Screen['states']> {
  return Object.fromEntries(names.map((n) => [n, { widths: narrowAndWide, dark: [1440] }]));
}
/** A page's sections opened: at every width, in dark at 1,440 px only; a colour of a section is a colour of the page. */
const sections: NonNullable<Screen['states']> = { sections: { dark: [1440] } };
/** An editor's sections opened, and its save refused by the server: the summary above the form at 1,440 and 390 px. */
const refusedStates: NonNullable<Screen['states']> = { ...sections, ...overlays('refused') };

/** The address of a package page (R-UI-007) and of a version page (R-UI-111, `…/<name>@<version>`). */
const pkg = (base: string, p: { readonly format: string; readonly name: string }): string => `${base}/packages/${p.format}/${p.name}`;
const ver = (base: string, p: { readonly format: string; readonly name: string }, version: string): string => `${pkg(base, p)}@${version}`;
/** The table of a package's versions where its name opens its newest version (R-UI-218, Q-UI-1242). */
const table = (base: string, p: { readonly format: string; readonly name: string }): string => `${pkg(base, p)}/-/versions`;
/**
 * A package's table of versions (R-UI-110): a table from 1,024 px beside the side bar whatever its versions carry (Q-UI-450, the owner's
 * "#114: Option e"), the version's marks and badges wrapping in its cell, its size under it, the grade over the malware scan's word.
 */
const versionList = 'quader-data-table.versions-table';
/** The model of the Hugging Face remote (models.ts). */
const hfModel = { format: 'huggingface', name: model.id, key: model.key } as const;
/** The model of the local Hugging Face repository (models.ts seedLocalModel). */
const hfLocal = { format: 'huggingface', name: localModel.id } as const;
/** The dataset of the Hugging Face remote (models.ts), its package name `datasets/<org>/<name>`. */
const hfDataset = { format: 'huggingface', name: `datasets/${dataset.id}` } as const;
/**
 * The search results' packages and documentation, which say where each hit is in one column (R-UI-098): tables from 1,024 px with the
 * side bar pinned, the packages with the format after the name and the time under the version (Option e, as `packageList`).
 */
const searchHits = 'quader-data-table:has(td.where-cell)';
/**
 * Every list of packages: a project's, the search's packages, a name's page, a repository's images and packages, the Bastion's. A table
 * from 1,024 px beside the side bar, in German too: the format stands after the name, the time under the version, and the cells keep
 * 12 px each side (the owner's "Paketliste bei 1024 px: Option e", 2026-12-05; Q-UI-1702).
 */
const packageList = 'quader-data-table.package-list';
const collectionName = `${ansiblePackage.namespace}.${ansiblePackage.name}`;
const notesName = `${ansibleNotesPackage.namespace}.${ansibleNotesPackage.name}`;

export const screens: readonly Screen[] = [
  // Without a session (Q-UI-125).
  { id: 'login', path: '/ui/login', kinds: ['anonymous'] },
  // The sign-in screen as the guard opens it for a session that has ended (R-UI-004, Q-UI-710): the notice above the providers,
  // and Continue without signing in while the seed makes a project public.
  { id: 'login-session-ended', path: '/ui/login?returnTo=%2Fprojects&ended=1', kinds: ['anonymous'] },
  // The sign-in's states that are the whole screen (R-UI-217): the options loading, and the redirect to the provider by its name.
  { id: 'login-loads', path: '/ui/login', kinds: ['anonymous'], walk: loginLoadsWalk, only: narrowAndWide, de: true },
  // The local administrator's security keys (R-AUTH-048, security-keys.ts): the sign-in's key step (waiting, the browser's refusal, the
  // server's), and the public registration page from the first key to two in one snippet.
  {
    id: 'login-security-key',
    path: '/ui/login?auto_sign_in=false',
    kinds: ['anonymous'],
    walk: loginKeyWalk,
    expected: [...noSession, { match: /^POST \/auth\/local\/login answered 401$/, why: 'the walk answers the sign-in after the key with a refusal' }],
    notices: [{ match: /invalid_credentials/, why: 'the refusal after the key is the state the walk renders' }],
    de: true,
  },
  { id: 'security-key-register', path: '/ui/login/security-key', kinds: ['anonymous'], walk: registerKeyWalk, expected: noSession, de: true },
  { id: 'logged-out', path: '/ui/logged-out', kinds: ['anonymous'] },
  // The approval pages of the command-line login (R-UI-004, R-AUTH-034, R-AUTH-036): npm's, the device grant's and terraform login's, as the
  // plain user who approves a login of their own (cli-login.ts).
  {
    id: 'cli-login',
    path: '/ui/cli-login/expired-or-never-started',
    kinds: ['plain'],
    walk: cliLoginWalk,
    expected: cliLoginExpected,
    notices: [{ match: /./, why: 'a login that is gone and a decision that needs a recent sign-in, the states the walk renders (R-UI-216)' }],
    de: true,
  },
  {
    id: 'device',
    path: '/ui/device',
    kinds: ['plain'],
    walk: deviceWalk,
    expected: cliLoginExpected,
    notices: [{ match: /./, why: 'a wrong code and the limit of wrong codes, the states the walk renders (R-UI-216)' }],
    de: true,
  },
  // The imprint and the privacy notice (R-UI-225, R-UI-226) of the profile's configuration (deploy/ui-dev/config.sh): the imprint in
  // both languages with an address block, a table, links and an image shown as a link; the privacy notice in German only, so the English
  // pass shows the note and the German text. In the shell for a signed-in user and a visitor of the public content, alone for a visitor
  // without it (Q-UI-1421).
  { id: 'legal-imprint', path: '/ui/legal/imprint', kinds: ['anonymous', 'plain'], expected: noSession, de: true },
  { id: 'legal-privacy', path: '/ui/legal/privacy', kinds: ['anonymous', 'plain'], expected: noSession, de: true },
  { id: 'legal-alone', path: '/ui/legal/imprint', kinds: ['anonymous'], expected: noSession, walk: legalAlone, de: true },
  // The legal bar and its drawer (R-UI-226): at the end of a screen in the shell and of the sign-in screen, each page opened in the drawer
  // and the long privacy notice scrolled inside it.
  // The support note left of the legal links (R-UI-226), at every width of the run: one line, or the note above the legal links.
  { id: 'legal-bar', path: '/ui/projects', kinds: ['plain'], walk: legalBar, de: true },
  { id: 'legal-bar-login', path: '/ui/login', kinds: ['anonymous'], expected: noSession, walk: legalBar, de: true },
  { id: 'legal-drawer', path: '/ui/projects', kinds: ['plain'], walk: legalDrawers, only: narrowAndWide, de: true },
  { id: 'legal-drawer-login', path: '/ui/login', kinds: ['anonymous'], expected: noSession, walk: legalDrawers, only: narrowAndWide, de: true },

  // The start and the project's content (Q-UI-129): the plain user's main path.
  { id: 'home', path: '/ui/', kinds: all },
  // The column Size for every reader, the caller's share (R-UI-041, Q-STOR-545); the plain user's in German too, the administrator's is
  // projects-details'.
  { id: 'projects', path: '/ui/projects', kinds: all, widths: [1100], de: ['plain'] },
  // The column Size for the holder of projects:read, and Owners on demand (R-UI-041, Q-UI-1041); in German too (the owner, 2026-12-03).
  { id: 'projects-details', path: '/ui/projects', kinds: auditors, walk: projectDetails, widths: [1100, 1280], de: ['admin'] },
  // The repositories of every project under Your work (R-UI-020, Q-UI-1040, Q-UI-1042): as each kind of user sees them, with the
  // drawer's filters open; the row menu; the rows of upstream with the badge System (R-UI-193); a filter that matches nothing.
  { id: 'all-repositories', path: '/ui/repositories', kinds: all, de: ['admin'], walk: filtersOpen(projectFilter), widths: [1100, 1280] },
  { id: 'all-repositories-menu', path: '/ui/repositories', kinds: ['admin'], walk: rowMenuOpen },
  // The tooltips of a format's icon, a logo's and Quader's own (R-UI-020).
  { id: 'all-repositories-format-tips', path: '/ui/repositories', kinds: ['admin'], walk: formatTips, de: true },
  // The filter by class System: the repository of a system-only format, its class cell System (Q-UI-1203).
  { id: 'all-repositories-system', path: '/ui/repositories?class=system', kinds: ['admin'], de: true },
  { id: 'all-repositories-upstream', path: '/ui/repositories?project=upstream', kinds: admins, de: true, walk: systemRows },
  { id: 'all-repositories-none', path: '/ui/repositories?q=zzqx', kinds: ['plain'] },
  // The search field and its list on the start page; anonymous while the seed makes a project public (R-UI-095).
  { id: 'search-field', path: '/ui/projects', kinds: ['anonymous', ...all], de: ['admin'], walk: searchField, expected: tooMany },
  // The side bar's Recently opened and the project switcher read the search's store (R-UI-096, R-UI-167); an anonymous visitor's
  // start page (R-UI-095).
  { id: 'sidebar-recent', path: '/ui/projects', kinds: ['plain', 'power'], de: ['plain'], walk: frequentPlaces },
  // The auditor's home side bar: the two context titles Your work and Security audit (R-UI-168), at 390 px in the drawer.
  { id: 'sidebar-auditor', path: '/ui/projects', kinds: ['auditor'], de: true, walk: sidebarShown },
  { id: 'projects-anonymous', path: '/ui/projects', kinds: ['anonymous'], expected: tooMany },
  // The assistant's panel of a visitor, the visitors' switch on: nothing prepared that needs a sign-in (R-AGENT-013).
  { id: 'projects-anonymous-assistant', path: '/ui/projects', kinds: ['anonymous'], de: true, walk: assistantVisitor, expected: tooMany },
  // The results page of the search (R-UI-098): every tab with matches, a text without a match, a tab opened by `kind`.
  { id: 'search-results', path: '/ui/search?q=web', kinds: all, de: true },
  // Two letters swapped, of "frontend" and of "format" (Q-UI-13410): the repositories, projects and packages found say why they are listed.
  { id: 'search-results-similar', path: '/ui/search?q=frnotend', kinds: ['plain'], de: true, only: narrowAndWide },
  { id: 'search-results-similar-package', path: '/ui/search?q=fromat&kind=package', kinds: ['plain'], de: true, only: narrowAndWide, tables: searchHits },
  { id: 'search-results-none', path: '/ui/search?q=zzqx', kinds: ['plain'] },
  { id: 'search-results-kind-package', path: '/ui/search?q=acme&kind=package', kinds: all, de: ['plain'], tables: searchHits },
  // The packages found, sorted by grade on the server once its header was chosen (Q-UI-373), the worst first.
  {
    id: 'search-results-packages-by-grade',
    path: '/ui/search?q=seed&kind=package&sort=-grade',
    kinds: ['plain'],
    de: true,
    tables: searchHits,
  },
  // The documentation searched across collections (R-ANS-058): the tab's entries, answered in the browser (namespaces.ts).
  { id: 'search-results-documentation', path: '/ui/search?q=firewall&kind=documentation', kinds: all, walk: documentationHits, de: true },
  // A text the documentation search refuses (R-ANS-058, Q-UI-2410): the tab's own sentence, without Retry.
  {
    id: 'search-results-documentation-refused',
    path: '/ui/search?q=module&kind=documentation',
    kinds: ['plain'],
    walk: documentationRefused,
    de: true,
    expected: [{ match: /^GET \/api\/v1\/search\/documentation\?\S* answered 422$/, why: 'the refusal of a text too broad, the state the walk renders' }],
    notices: [{ match: /./, why: 'the refusal of a text too broad, the state the walk renders' }],
  },
  // The file search (R-UI-015): the tab Files for a text with a hit on every rung of the ladder and its drawer; every copy of one
  // content by its checksum, in three repositories; a long answer with Load more; a text no file matches; a filter that leaves none,
  // with its chips and Clear all filters; and the top bar's field with files under All and under the filter Files.
  { id: 'search-results-files', path: '/ui/search?q=setup&kind=file', kinds: all, walk: fileHits, de: true, tables: searchHits, states: { filters: { widths: [1440, 390] }, 'filters-repository': { widths: [1440, 390] } } },
  // A file of a disabled repository among the hits (Q-UI-2139): marked Disabled, no address and no command in its row (arrivals.ts).
  { id: 'search-results-files-disabled', path: '/ui/search?q=setup&kind=file', kinds: ['plain'], walk: disabledHit, de: true },
  {
    id: 'search-results-files-checksum',
    path: `/ui/search?q=${createHash('sha256').update(sharedBytes).digest('hex')}&kind=file`,
    kinds: ['admin'],
    tables: searchHits,
  },
  { id: 'search-results-files-copies', path: `/ui/search?q=sha256:${installerSha256}&kind=file`, kinds: ['admin'], tables: searchHits },
  { id: 'search-results-files-long', path: '/ui/search?q=icon&kind=file', kinds: ['plain'], de: true, tables: searchHits },
  { id: 'search-results-files-none', path: '/ui/search?q=zzqx&kind=file', kinds: ['plain'], de: true },
  { id: 'search-results-files-filtered', path: '/ui/search?q=setup&kind=file&format=nuget&pathGlob=installers/**', kinds: ['plain'], de: true },
  // A property alone selects files (R-UI-015, Q-UI-2116): its chip and the two files the seed gave it (properties.ts); a value no file
  // carries, the empty answer that names the pair.
  { id: 'search-results-files-property', path: '/ui/search?kind=file&property=qa.status%3Dpassed', kinds: ['plain'], de: true },
  { id: 'search-results-files-property-none', path: '/ui/search?kind=file&property=qa.status%3Dfailed', kinds: ['plain'], de: true },
  { id: 'search-field-files', path: '/ui/projects', kinds: ['plain'], walk: fileSuggestions, de: true },
  // A project's list is a table from 1,024 px, also at 1,100 px with the side bar (R-UI-292, the owner, 2026-12-17), in German too.
  { id: 'repositories', path: `${P}/repositories`, kinds: all, de: ['admin'], walk: filtersOpen(repositoryChips), widths: [1100], tables: 'quader-data-table' },
  // The column Size of a project's list in both languages, sizes from KiB to TiB (R-UI-020; the owner, 2026-12-03); the walk of the
  // list above names its controls in English.
  { id: 'repositories-sizes', path: `${P}/repositories`, kinds: ['admin'], only: narrowAndWide, de: true },
  // A list's error states (G5-20): the shared notice with Retry on its line (R-UI-175), with a request ID and Copy, and a refusal.
  { id: 'repositories-unavailable', path: `${P}/repositories`, kinds: ['plain'], de: true, walk: listUnavailable, expected: unavailable, notices: unavailableNotice },
  // The failures of a repository's page as the shared error notice shows them (R-UI-216): the owner's two 502s as one notice, a
  // gateway's error page, a server not ready, an unknown code, field problems and a rate limit.
  { id: 'repository-failures', path: `${P}/repositories/npm-internal`, kinds: ['plain'], walk: failureStates, expected: failureExpected, notices: failureNotices, de: true },
  { id: 'repositories-long-keys', path: `${O}/repositories`, kinds: all, de: ['admin'], walk: filtersOpen() },
  // The row menus of the lists that have one, open (G5-20): a project's repositories, every project's, a service account's technical
  // tokens, the exposure rules of an endpoint and the registries of upstream.
  { id: 'repositories-menu', path: `${P}/repositories`, kinds: ['power'], walk: rowMenuOpen },
  { id: 'repositories-empty-project', path: `/ui/projects/${emptyProject}/repositories`, kinds: admins },
  // The built-in project with the registries the seed switched on: the administrator sees its system repositories in their
  // section (R-UI-192); the plain user reads the registries that are on and no system repository, so no section. A registry that is off
  // is in no list, the administrator's neither (the owner's Q-UI-2396): its packages and findings neither, and the search does not find
  // `docker-hub`, which the seed leaves off.
  { id: 'repositories-upstream', path: '/ui/projects/upstream/repositories', kinds: ['admin'], walk: systemRepositories, de: true },
  { id: 'repositories-upstream-plain', path: '/ui/projects/upstream/repositories', kinds: ['plain'], de: true },
  { id: 'packages-upstream', path: '/ui/projects/upstream/packages', kinds: ['admin'], de: true },
  { id: 'vulnerabilities-upstream', path: '/ui/projects/upstream/vulnerabilities', kinds: ['admin'] },
  { id: 'search-results-upstream-off', path: '/ui/search?q=docker-hub&kind=repository', kinds: ['admin'] },
  { id: 'repository-npm-local', path: `${P}/repositories/npm-internal`, kinds: all, de: true, tables: repositoryItems },
  // The tab Details, the last of the strip (Q-UI-1067): a local repository's address for downloads by path, a remote's upstream and
  // address, a virtual one's members and its address on a clients' host of its own (endpoints.md Q-EP-65420).
  { id: 'repository-npm-local-details', path: `${P}/repositories/npm-internal/details`, kinds: all, de: true },
  { id: 'repository-oci-remote-details', path: `${O}/repositories/docker-hub-remote/details`, kinds: ['plain', 'admin'], de: true },
  { id: 'repository-npm-virtual-details', path: `${P}/repositories/npm/details`, kinds: ['power'], walk: addressesElsewhere },
  // A local Terraform repository: the host bound to it in the header, or that none is, and its signing key (R-TF-008, R-TF-013).
  { id: 'repository-terraform-details', path: `${O}/repositories/modules/details`, kinds: ['plain'], walk: boundRepository, de: true },
  // Its key rotation, details on demand for whoever manages the repository (R-TF-021): folded, opened, a next key and its promotion.
  { id: 'repository-terraform-keys', path: `${O}/repositories/modules/details`, kinds: ['admin'], walk: keyRotation, de: true },
  { id: 'repository-npm-remote', path: `${P}/repositories/npmjs`, kinds: all, de: true, tables: repositoryItems },
  // The tab Downloads of a remote (R-CUR-018): its queue as the seed left it, then a queue of every state answered in the browser,
  // a failed row opened to its whole failure, and a bulk's rows (downloads.ts). The OCI remote whose tag a probe downloaded has a
  // row of the server's own.
  { id: 'repository-npm-remote-downloads', path: `${P}/repositories/npmjs/downloads`, kinds: all, walk: downloadsWalk, de: true },
  // The tab Downloads of an Ollama remote with failed downloads, each saying why (R-UI-299, downloads-failed.ts): as an administrator,
  // who reads what the upstream wrote as a Maintainer does, and as a Reader, who reads the withheld line (R-CUR-036).
  { id: 'remote-downloads-failed', path: `${O}/repositories/${ollamaRepos.remote}/downloads`, kinds: ['admin', 'plain'], walk: downloadsFailedWalk, de: true },
  // The tab Downloads of a NuGet remote whose files crossed limits of Quader's own, each naming the limit and who raises it, if anyone
  // (R-UI-299, downloads-limits.ts).
  { id: 'remote-downloads-limits', path: `${O}/repositories/nuget-org/downloads`, kinds: ['admin'], walk: downloadsLimitsWalk, de: true },
  // The tab Downloads of a Hugging Face remote after every version of a model was started that its upstream has under another name now
  // (R-CUR-011, downloads-renamed.ts): one row and the run say so, the model's other rows were not tried.
  { id: 'remote-downloads-renamed', path: `${O}/repositories/${hfModel.key}/downloads`, kinds: ['admin'], walk: downloadsRenamedWalk, de: true },
  // The tab Downloads of an Ollama remote while models download (R-CUR-018, the owner's report of 2026-12-21, downloads-running.ts): the
  // column Status says each row's present, a running retry never its earlier failure; Progress shows the bar with and without a whole
  // size, and each figure's tooltip says what it is (R-UI-300).
  { id: 'remote-downloads-running', path: `${O}/repositories/${ollamaRepos.remote}/downloads`, kinds: ['admin'], walk: downloadsRunningWalk, de: true },
  // A failed download says why beyond the tab Downloads (R-UI-299): the tab Upstream's version row with Details, followed to its row;
  // the preview whose versions the upstream did not answer, its failure as stages.
  { id: 'upstream-version-failed', path: `${O}/repositories/${ollamaRepos.remote}/upstream`, kinds: ['power'], walk: upstreamVersionFailedWalk, expected: upstreamExpected, de: true },
  {
    id: 'download-preview-failed',
    path: `${P}/repositories/npmjs/upstream`,
    kinds: ['power'],
    walk: downloadPreviewFailedWalk,
    expected: [...upstreamExpected, ...downloadPreviewFailedExpected],
    de: true,
  },
  // The edit of a download kept in sync (Q-CUR-303), as who manages the repository sees it: overlays, and the saved row under its notice.
  {
    id: 'repository-npm-remote-sync-edit',
    path: `${P}/repositories/npmjs/downloads`,
    kinds: ['power'],
    walk: syncEditWalk,
    states: overlays('menu', 'filled', 'changed', 'refused', 'running', 'paused', 'section', 'loading', 'saved'),
    only: narrowAndWide,
    expected: [
      ...upstreamExpected,
      { match: /^POST \/api\/v1\/projects\/[^/]+\/repositories\/[^/]+\/downloads\/preview answered 422$/, why: 'the walk answers the refusal of a bound to render it at its field' },
    ],
    de: true,
  },
  { id: 'repository-oci-probed-downloads', path: `${O}/repositories/${probedCache.key}/downloads`, kinds: ['power'] },
  // The tab Upstream of a remote (R-CUR-018): as the seed's offline remote opens it, then answered in the browser as an npm remote
  // in mode onlyAllowed with every state (upstream.ts); an OCI remote of ghcr.io that offers only the lookup by name; a Debian remote's
  // suites and its index search; a Docker Hub namespace Docker Hub does not have (Q-CUR-165); and the OCI remote whose upstream is this
  // installation, with the server's own answers. A package's versions keep the form of a table from 1,024 px on (Q-CUR-157).
  // With the menu of an open request, for who decides (states.ts); a version has its switch and no menu (R-CUR-024). What the npm
  // remote's upstream, a reader's mode or the guard refuses is a screen of its own: one walk of both ran into the five minutes of a test
  // on a loaded runner (Q-UI-2380).
  {
    id: 'repository-npm-remote-upstream',
    path: `${P}/repositories/npmjs/upstream`,
    kinds: all,
    walk: withStates(upstreamTabWalk, { search: upstreamRequestMenu }),
    states: overlays('request-menu'),
    expected: upstreamExpected,
    de: true,
    tables: upstreamVersions,
  },
  {
    id: 'repository-npm-remote-upstream-refused',
    path: `${P}/repositories/npmjs/upstream`,
    kinds: all,
    walk: upstreamRefusedWalk,
    expected: upstreamExpected,
    de: true,
    tables: upstreamVersions,
  },
  // The requests as each caller sees their examination (request-waiting.ts, R-CUR-015, Q-CUR-283): the deciders' with an examination
  // stored, running and failed, the asker's with "Waiting for a decision" and nothing of it.
  { id: 'repository-npm-upstream-requests', path: `${P}/repositories/npmjs/upstream`, kinds: ['plain', 'power'], walk: requestWaitingWalk, expected: upstreamExpected, de: true },
  // The same remote for the auditor, who reads the metadata and may download nothing: no act beside a version (Q-CUR-46530).
  { id: 'repository-npm-upstream-auditor', path: `${P}/repositories/npmjs/upstream`, kinds: ['auditor'], walk: upstreamAuditorWalk, expected: upstreamExpected, de: true, tables: upstreamVersions },
  // A refused examination says why by a code the screen words (examination-codes.ts, Q-CUR-284); what an examination found is the
  // deciders' in the findings list and on a version's tab Vulnerabilities too (Q-CUR-283), answered as each caller reads it.
  { id: 'repository-npm-upstream-refusals', path: `${P}/repositories/npmjs/upstream`, kinds: ['power'], walk: refusalCodesWalk, expected: upstreamExpected, de: true },
  { id: 'vulnerabilities-examined', path: `${P}/vulnerabilities`, kinds: ['plain', 'power'], walk: examinedFindingsWalk, de: true, tables: 'quader-vulnerability-report > quader-data-table' },
  { id: 'package-version-examined', path: `${ver(P, gradedPackage, gradedPackage.version)}?tab=vulnerabilities`, kinds: ['plain', 'power'], walk: examinedVersionWalk, de: true, expected: examinedVersionMissing },
  // The loads of R-UI-217 held open (loading.ts): a list's load in the table's place, the busy Search button, an opened row's line, a
  // dialog's line and a page's load, each with the spinner of the mark, in both languages; a held call is not waited for (`isHeld`).
  { id: 'loading-states', path: `${P}/repositories/npmjs/upstream`, kinds: ['power'], walk: loadingWalk, expected: upstreamExpected, de: ['power'], states: { list: { widths: [1440, 390] }, 'search-busy': { widths: [1440, 390] }, package: { widths: [1440, 390] }, preview: { widths: [1440, 390] }, page: { widths: [1440, 390] } } },
  { id: 'repository-oci-upstream-lookup', path: `${O}/repositories/docker-hub-remote/upstream`, kinds: ['power'], walk: upstreamLookupWalk, expected: upstreamExpected, de: true, tables: upstreamVersions },
  // An Ollama remote's lookup by name (formats/ollama.md R-OLL-016): a cloud model, and a model whose tags ollama.com lists.
  // A Composer remote of Packagist (formats/composer.md R-COMPOSER-018, Q-COMPOSER-38, Q-COMPOSER-40): Packagist's search and its hits,
  // a pasted composer require found with its versions as Packagist shows them and a package Packagist does not have.
  { id: 'repository-composer-upstream', path: `${O}/repositories/${composerRepos.remote}/upstream`, kinds: ['power'], walk: upstreamComposerWalk, answers: answerComposer, expected: upstreamGuideExpected, de: true, tables: upstreamVersions },
  // A Composer remote's settings (formats/composer.md R-COMPOSER-021): the format's section with its security advisories; its mirror takes
  // whole names alone (Q-UI-2591).
  { id: 'repository-settings-composer-remote', path: `${O}/repositories/${composerRepos.remote}/settings`, kinds: ['admin'], walk: mirrorOfWholeNames, de: true },
  // A RubyGems remote of rubygems.org (formats/rubygems.md R-GEMS-018, Q-GEMS-50): rubygems.org's search and its hits, a pasted gem install
  // found with its versions as RubyGems writes them and a gem rubygems.org does not have.
  { id: 'repository-rubygems-upstream', path: `${O}/repositories/${rubygemsRepos.remote}/upstream`, kinds: ['power'], walk: upstreamRubyGemsWalk, answers: answerRubyGems, expected: upstreamGuideExpected, de: true, tables: upstreamVersions },
  // A pub remote of pub.dev (formats/pub.md R-PUB-017, Q-PUB-23, Q-PUB-42): pub.dev's search and its hits, a pasted dart pub add found with
  // its versions as pub writes them and a package pub.dev does not have.
  { id: 'repository-pub-upstream', path: `${O}/repositories/${pubRepos.remote}/upstream`, kinds: ['power'], walk: upstreamPubWalk, answers: answerPub, expected: upstreamGuideExpected, de: true, tables: upstreamVersions },
  { id: 'repository-ollama-upstream-lookup', path: `${O}/repositories/${ollamaRepos.remote}/upstream`, kinds: ['power'], walk: upstreamOllamaLookupWalk, expected: upstreamExpected, de: true, tables: upstreamVersions },
  // An upstream without a search (R-CUR-029): the links to the provider's own search, the guide under the field, a name the upstream
  // does not have and one of no shape (a Terraform remote), and the guides of a Go and a Maven remote.
  { id: 'repository-terraform-upstream-guide', path: `${O}/repositories/terraform-registry/upstream`, kinds: ['power'], walk: upstreamTerraformGuideWalk, expected: upstreamGuideExpected, de: true, tables: upstreamVersions },
  { id: 'repository-go-upstream-guide', path: `${O}/repositories/${goRepos.mirror}/upstream`, kinds: ['power'], walk: upstreamGoGuideWalk, expected: upstreamExpected, de: true },
  { id: 'repository-maven-upstream-guide', path: `${O}/repositories/${mavenRepos.central}/upstream`, kinds: ['power'], walk: upstreamMavenGuideWalk, expected: upstreamExpected, de: true },
  // A Conan remote of ConanCenter (formats/conan.md R-CONAN-020, Q-CONAN-59, Q-CONAN-60): the recipe search and its names, a recipe's page
  // on conan.io pasted and found with its versions, and a name ConanCenter does not have.
  { id: 'repository-conan-upstream', path: `${O}/repositories/${conanCenterRepos.remote}/upstream`, kinds: ['power'], walk: upstreamConanWalk, answers: answerConan, expected: upstreamGuideExpected, de: true, tables: upstreamVersions },
  // A CRAN remote of the cloud mirror (formats/cran.md R-CRAN-015, R-CRAN-016): the search of the source index and its names, ggplot2 found
  // with its versions, the archive's included, and a name the mirror does not have.
  { id: 'repository-cran-upstream', path: `${O}/repositories/${cranCloudRepos.remote}/upstream`, kinds: ['power'], walk: upstreamCranWalk, answers: answerCran, expected: upstreamGuideExpected, de: true, tables: upstreamVersions },
  { id: 'repository-oci-upstream-unknown-level', path: `${O}/repositories/docker-hub-remote/upstream`, kinds: ['power'], walk: upstreamUnknownLevelWalk, de: true },
  // The same sentence of an internal registry that is no preset: its host to an administrator, "The upstream" to a Reader (Q-CUR-332).
  { id: 'repository-oci-upstream-unknown-host', path: `${O}/repositories/docker-hub-remote/upstream`, kinds: ['admin', 'plain'], walk: upstreamUnknownHostWalk, de: true },
  { id: 'repository-deb-upstream', path: `${O}/repositories/debian/upstream`, kinds: ['power'], walk: upstreamDebWalk, tables: upstreamVersions, de: true },
  { id: 'repository-deb-upstream-not-indexed', path: `${O}/repositories/debian/upstream`, kinds: ['power'], walk: upstreamNotIndexedWalk, expected: upstreamGuideExpected, de: true },
  { id: 'repository-rpm-upstream-roots', path: `${O}/repositories/${rpmRepos.remote}/upstream`, kinds: ['power'], walk: upstreamRpmRootsWalk, expected: upstreamGuideExpected, de: true },
  { id: 'repository-apk-upstream-directories', path: `${O}/repositories/${apkRepos.alpine}/upstream`, kinds: ['power'], walk: upstreamApkDirectoriesWalk, expected: upstreamGuideExpected, de: true },
  { id: 'repository-oci-upstream-copied', path: `${O}/repositories/docker-hub-remote/upstream`, kinds: ['power'], walk: upstreamCopiedWalk, expected: upstreamExpected, de: true, tables: upstreamVersions },
  { id: 'repository-deb-downloads', path: `${O}/repositories/debian/downloads`, kinds: ['power'], walk: debDownloadsWalk, de: true },
  // A Conda remote's tab Upstream as the server answers it (formats/conda.md R-CONDA-016, ADR-694): the search field with the hint
  // condaIndex, which searches the indexes the remote has read; nothing is asked of conda-forge until a search.
  { id: 'repository-conda-upstream', path: `${O}/repositories/${condaRepos.remote}/upstream`, kinds: ['power'], de: true },
  // An Ansible Galaxy remote's catalogue (R-ANS-047): the hits' tags and signed state, a namespace's downloads at the upstream, an opened
  // collection with its count, tags and signed state (namespaces.ts).
  { id: 'repository-ansible-upstream', path: `${O}/repositories/galaxy/upstream`, kinds: ['power'], walk: galaxyUpstream, answers: answerGalaxy, expected: upstreamExpected, de: true, tables: upstreamVersions },
  // What a package of the upstream tells before a version is stored (R-CUR-028), answered in the browser (upstream-docs.ts): the facts of
  // its newest version, its README of 300 lines (its first 24 rem, then whole), folded in a row of the search, for a reader without the
  // wiki, on a host the repository does not reach, failed and held by a rate limit; NuGet's and a Galaxy collection's, in German too.
  {
    id: 'repository-npm-upstream-readme',
    path: `${P}/repositories/npmjs/upstream`,
    kinds: ['power'],
    walk: upstreamReadmeNpmWalk,
    answers: readmeTab('npm'),
    expected: [...upstreamExpected, ...readmeExpected],
    notices: [{ match: /Internal Server Error \(500\) to the README/, why: 'the walk answers a README that failed to render its state' }],
    de: true,
    tables: upstreamVersions,
  },
  { id: 'repository-nuget-upstream-readme', path: `${O}/repositories/nuget-org/upstream`, kinds: ['power'], walk: upstreamReadmeNuGetWalk, answers: readmeTab('nuget'), expected: upstreamExpected, de: true, tables: upstreamVersions },
  { id: 'repository-ansible-upstream-readme', path: `${O}/repositories/galaxy/upstream`, kinds: ['power'], walk: upstreamReadmeGalaxyWalk, answers: readmeTab('ansible'), expected: upstreamExpected, de: true, tables: upstreamVersions },
  { id: 'repository-oci-upstream-own', path: `${O}/repositories/${remoteCache.key}/upstream`, kinds: ['power', 'admin'], walk: upstreamOwnWalk, tables: upstreamVersions },
  { id: 'repository-npm-virtual', path: `${P}/repositories/npm`, kinds: all, de: true, tables: repositoryItems },
  { id: 'repository-long-key', path: `${P}/repositories/${longNpmKey}`, kinds: all },
  { id: 'repository-generic', path: `${P}/repositories/assets`, kinds: all },
  // The generic remote and virtual repository (formats/generic.md R-GENERIC-031): the remote's stored folder of three files, its tab
  // Upstream with the mode and the path rules alone (Q-UI-2012), its settings with Delivery without the examination; the virtual one's
  // merged root and folder, each entry with the member it comes from (Q-UI-2011); the setup of each.
  { id: 'repository-generic-remote-files', path: `${P}/repositories/${genericClasses.remote}/files/${genericClasses.folder}`, kinds: all, de: ['plain'] },
  { id: 'repository-generic-remote-upstream', path: `${P}/repositories/${genericClasses.remote}/upstream`, kinds: all, walk: genericUpstreamWalk, de: ['power'] },
  { id: 'repository-generic-remote-downloads', path: `${P}/repositories/${genericClasses.remote}/downloads`, kinds: ['power'], walk: genericDownloadsWalk, de: true },
  { id: 'repository-settings-generic-remote', path: `${P}/repositories/${genericClasses.remote}/settings`, kinds: owners, walk: allSections, de: ['admin'] },
  { id: 'repository-generic-virtual', path: `${P}/repositories/${genericClasses.virtual}`, kinds: all, de: ['plain'] },
  { id: 'repository-generic-virtual-folder', path: `${P}/repositories/${genericClasses.virtual}/files/${genericClasses.folder}`, kinds: ['plain'] },
  { id: 'setup-generic-remote', path: `${P}/repositories/${genericClasses.remote}/setup`, kinds: ['plain'] },
  { id: 'setup-generic-virtual', path: `${P}/repositories/${genericClasses.virtual}/setup`, kinds: ['power'] },
  { id: 'new-generic-remote', path: `${P}/repositories/new/generic`, kinds: ['power'], walk: genericRemoteForm, de: true },
  { id: 'new-generic-virtual', path: `${P}/repositories/new/generic`, kinds: ['power'], walk: genericVirtualForm, de: true },
  // The image of twelve images and 26 tags opened (Q-UI-1130): ten rows, the highest version first, its commit tag in the card of its checksums, and
  // the link to all its tags; then the image of six with the signed 1.4.0 (its badge on the row), a main without a version and a tag of
  // 95 characters, in German too.
  { id: 'repository-oci', path: `${P}/repositories/images`, kinds: all, walk: imageOpened('portal/worker', true) },
  // The Pull panel opens at its final size: held with its bars, then answered (R-UI-217's exception, the owner, 2026-12-02).
  { id: 'repository-oci-pull', path: `${P}/repositories/images`, kinds: ['plain'], walk: pullPanelWalk, de: true },
  { id: 'repository-oci-signed', path: `${P}/repositories/images`, kinds: ['plain'], walk: imageOpened('portal/web', false), de: true },
  // Images tagged by their commits (formats/oci.md Q-OCI-356): signing/cosign opened, its versions leading and its commit tags behind the
  // button of each row, a build of commit tags alone named Commit tag, then signing/rekor opened, main first; signing/nightly's latest a commit tag, named Commit tag (R-UI-283);
  // signing/rekor's latest main, older than its builds named by their commit (Q-OCI-357).
  { id: 'repository-oci-commit-tags', path: `${O}/repositories/${commitTagImages.repo}`, kinds: ['plain'], walk: commitImagesOpened, de: true },
  // A Hugging Face model opened in its row (formats/huggingface.md Q-HF-55, models.ts): its commits newest first by their date, never by
  // their hash, the commit no branch names any more and the one fetched by its hash below main's.
  { id: 'repository-huggingface', path: `${O}/repositories/${hfModel.key}`, kinds: ['plain'], walk: rowOpened, de: true },
  // The models of a local Ollama repository (formats/ollama.md R-OLL-018, ollama.ts): a row per tag, named by the model and its tag.
  { id: 'repository-ollama', path: `${O}/repositories/${ollamaRepos.local}`, kinds: ['plain'], de: true, tables: repositoryItems },
  // Its Details: no host is bound to it in the profile.
  { id: 'repository-ollama-details', path: `${O}/repositories/${ollamaRepos.local}/details`, kinds: ['plain'] },
  // The Details of an Ollama remote: the library it caches and its own key with where to add it there (R-OLL-011), for a reader who
  // sees the upstream.
  { id: 'repository-ollama-remote-details', path: `${O}/repositories/${ollamaRepos.remote}/details`, kinds: ['admin'], walk: ollamaRemoteKey, de: true },
  // Its settings: the line of the provider's terms, which the seed confirmed (R-REPO-062).
  { id: 'repository-remote-terms', path: `${O}/repositories/${ollamaRepos.remote}/settings`, kinds: ['admin'], walk: ollamaRemoteTerms, de: true, only: narrowAndWide },
  // Every state of a check by its cause in the list and the opened item (R-VULN-039, Q-UI-1120): a word beside the N/A shield, the
  // sentence as the tooltip; the German words in the narrow cell.
  { id: 'repository-oci-scan-states', path: `${P}/repositories/images`, kinds: ['plain'], walk: scanStatesList, de: true },
  // The grades of R-VULN-038: S to E in the vendored packages, N/A in the internal ones and the images (advisories.ts).
  { id: 'repository-npm-vendor', path: `${P}/repositories/npm-vendor`, kinds: all, walk: rowOpened },
  // Sorted by grade on the server over the whole list (Q-UI-373), the worst first; in German too.
  { id: 'repository-npm-vendor-by-grade', path: `${P}/repositories/npm-vendor?sort=-grade`, kinds: ['plain'], de: true, tables: repositoryItems },
  { id: 'repository-empty', path: `${P}/repositories/scratch`, kinds: all },
  { id: 'repository-oci-remote', path: `${O}/repositories/docker-hub-remote`, kinds: all, tables: repositoryItems },
  // The owner's screen of W-23 (2026-11-19): the public remote of the guidedtraffic images, seen by a visitor. It lists only what
  // was pulled through it, which the seed cannot do (Docker Hub is not reachable for certain): in a fresh database it is the empty
  // state, and the opened rows of `repository-oci` show the same rows with data.
  { id: 'repository-oci-public-remote', path: `${O}/repositories/guidedtraffic`, kinds: ['anonymous', 'plain'], expected: noSession },
  // A public unlisted generic repository (R-GENERIC-018): a visitor reads it by its level and gets the calm sentence instead of a list;
  // the plain user, a reader of the project, lists it.
  {
    id: 'repository-generic-unlisted',
    path: `${O}/repositories/${unlistedFiles.repo}`,
    kinds: ['anonymous', 'plain'],
    expected: [
      ...noSession,
      { match: /^GET \/api\/v1\/projects\/platform\/repositories\/partner-drops\/children\?\S* answered 404$/, why: 'a visitor reads an unlisted repository by its level and lists nothing (R-GENERIC-018)' },
    ],
    de: ['anonymous'],
  },
  // An unlisted remote of files as a reader by its level sees it (R-GENERIC-018, R-CUR-005): no list of files, no tab Upstream, no tab
  // Downloads. The seed's remote with the three answers the server gives such a reader.
  {
    id: 'repository-generic-remote-unlisted',
    path: `${P}/repositories/${genericClasses.remote}`,
    kinds: ['plain'],
    answers: answerUnlistedRemote,
    expected: [{ match: /^GET \/api\/v1\/projects\/[^/]+\/repositories\/[^/]+\/(children|downloads)\?\S* answered 404$/, why: 'who reads an unlisted remote by its level lists neither its files nor its queue (R-GENERIC-018)' }],
    de: true,
  },
  // A remote that cached tags of an image of two platforms (W-24): a known size, a partial one and one that is not known. Its list is a
  // table from 1,024 px (Option e), in German too (repository-oci-cache-description).
  { id: 'repository-oci-cache', path: `${O}/repositories/${remoteCache.key}`, kinds: all, walk: rowOpened, tables: repositoryItems },
  // An image of a remote in mode mirror deleted: the question says the next pass fetches it again and leads to the mirror's settings.
  {
    id: 'files-mirror-delete',
    path: `${O}/repositories/${remoteCache.key}/files/${remoteImage.name}`,
    kinds: ['admin'],
    walk: mirrorDelete,
    states: overlays('delete-asked'),
    de: true,
  },
  // A row opened on a page that starts to scroll by it (R-UI-215, the owner's list of 2026-12-02): no column of the list moves.
  { id: 'repository-oci-cache-expand', path: `${O}/repositories/${remoteCache.key}`, kinds: ['plain'], walk: expandHoldsColumns('quader-repository-items'), only: [1440, 390] },
  // A remote whose tag arrived by a background download after a HEAD of its manifest (W-25, R-REPO-065): listed, the size of the two
  // platforms of its list, partial, and no client download.
  { id: 'repository-oci-probed', path: `${O}/repositories/${probedCache.key}`, kinds: all, walk: rowOpened },
  { id: 'repository-deb', path: `${O}/repositories/${longDebKey}`, kinds: all, tables: repositoryItems },
  // A local apk repository's packages (formats/alpine.md R-APK-022): two names, one in two architecture directories.
  { id: 'repository-apk-local', path: `${O}/repositories/${apkRepos.local}`, kinds: ['power'], tables: repositoryItems },
  // A remote's list after a mirror pass (W-24, Q-UI-1092): the rows a pass stored, answered in the browser (mirror.ts), as a reader.
  { id: 'repository-oci-mirror-filled', path: `${O}/repositories/docker-hub-remote`, kinds: ['plain'], walk: mirrorFilled },
  { id: 'repository-deb-mirror-filled', path: `${O}/repositories/debian`, kinds: ['plain'], walk: mirrorFilled },
  // The panel of a version's commands (Q-UI-1066, Q-UI-1240), hung from its button: a tab per client and Set up client at the row's end,
  // as it opens and with its last tab chosen: an OCI remote's tag (Pull: Docker, Podman), an npm package's version (Install: four
  // tabs), a NuGet package's (three), a Debian package's and an Ansible collection's (one client, its name as the row's label).
  { id: 'repository-oci-cache-menu', path: `${O}/repositories/${remoteCache.key}`, kinds: ['power'], walk: rowCommand, de: true },
  // An image's long description in the list of a remote with downloads (R-UI-275, owner 2026-11-28): cut at two lines with Show more,
  // then opened downward; the columns beside it keep their short values on one line, and the list is a table from 1,024 px.
  {
    id: 'repository-oci-cache-description',
    path: `${O}/repositories/${remoteCache.key}`,
    kinds: ['power'],
    walk: descriptionOpened,
    de: true,
    tables: repositoryItems,
  },
  // The widest list of a repository's packages, Install in German (Installieren) beside the grades and the malware marks: a table from
  // 1,024 px (the owner's "Paketliste bei 1024 px: Option e").
  { id: 'repository-npm-vendor-menu', path: `${P}/repositories/npm-vendor`, kinds: ['plain'], walk: rowCommand, de: true, tables: repositoryItems },
  { id: 'repository-nuget-menu', path: `${O}/repositories/nuget`, kinds: ['plain'], walk: rowCommand, de: true },
  { id: 'repository-deb-menu', path: `${O}/repositories/${longDebKey}`, kinds: ['power'], walk: rowCommand, de: true },
  { id: 'repository-ansible-menu', path: `${O}/repositories/collections`, kinds: ['plain'], walk: rowCommand, de: true },
  { id: 'repository-nuget-virtual', path: `${O}/repositories/nuget`, kinds: all, tables: repositoryItems },
  { id: 'repository-ansible', path: `${O}/repositories/collections`, kinds: all, tables: repositoryItems },
  {
    id: 'repository-ansible-upload',
    path: `${O}/repositories/collections`,
    kinds: owners,
    walk: collectionUpload,
    notices: [{ match: /./, why: 'the refusal of a stored version, which the walk answers in the browser (R-ANS-061, R-UI-216)' }],
    expected: [{ match: /^POST \/api\/ansible\/[^/]+\/collections\/v3\/artifacts\/collections\/ answered 409$/, why: 'the refusal the walk answers' }],
    de: true,
  },
  // Upload collection into a gated repository (Q-ANS-145): the gate's sentence, a signature chosen, the signature added after the import.
  {
    id: 'repository-ansible-upload-gated',
    path: `${O}/repositories/collections`,
    kinds: owners,
    walk: collectionUploadGated,
    de: true,
  },
  // NuGet's Upload package (R-NUGET-006, Q-UI-1364): a package and its symbols, the pushes answered by the walk.
  { id: 'repository-nuget-upload', path: `${O}/repositories/nuget-internal`, kinds: ['power'], walk: nugetUpload, de: true },
  // npm's Upload package (R-NPM-036, Q-UI-1879): a publish and the refusal of other bytes for a stored version, both answered by the walk.
  {
    id: 'repository-npm-upload',
    path: `${P}/repositories/npm-internal`,
    kinds: ['power'],
    walk: npmUpload,
    notices: [{ match: /./, why: 'the refusal of other bytes for a stored version, which the walk shows (R-NPM-008, R-UI-216)' }],
    expected: [{ match: /^PUT \/files\/[^ ]+ answered 409$/, why: 'the refusal the walk shows' }],
    de: true,
  },
  // Helm's Upload chart (formats/helm.md R-HELM-011): an archive and its provenance file, the deploys answered by the walk.
  {
    id: 'repository-helm-upload',
    path: `${O}/repositories/${helmRepos.local}`,
    kinds: ['power'],
    walk: helmUpload,
    expected: [{ match: /^PUT \/files\/[^ ]+\.prov answered 400$/, why: 'the refusal of the provenance file the walk shows' }],
    notices: [{ match: /invalid_provenance/, why: 'the refusal of the provenance file, the state the walk renders' }],
    de: true,
  },
  // Hugging Face's Upload files (formats/huggingface.md R-HF-037): a model's ID, the branch main and three files; the calls answered by the walk.
  { id: 'repository-huggingface-upload', path: `${O}/repositories/${localModel.key}`, kinds: ['power'], walk: hfUpload, de: true },
  // Go's Upload module (formats/go.md R-GO-006): the zip of a tag, its module and version read from its prefix; the deploy answered by the walk.
  { id: 'repository-go-upload', path: `${O}/repositories/${goRepos.local}`, kinds: ['power'], walk: goUpload, de: true },
  // Maven's Upload package (formats/maven.md R-MVN-006): a POM and its files, each file's path shown; the deploys answered by the walk.
  { id: 'repository-maven-upload', path: `${O}/repositories/${mavenRepos.local}`, kinds: ['power'], walk: mavenUpload, de: true },
  // Cargo's publish line where an upload would be (formats/cargo.md R-CARGO-023): cargo publish with the repository's registry and its copy
  // action for one who may publish; a reader sees the crates alone.
  { id: 'repository-cargo-local', path: `${O}/repositories/${cargoRepos.local}`, kinds: ['plain', 'power'], de: true },
  // RubyGems' gem push line beside Upload gem (formats/rubygems.md R-GEMS-024) for one who may push; a reader sees the gems alone. The
  // dialog with rack's .gem chosen and published, the deploy answered by the walk (R-GEMS-011).
  { id: 'repository-rubygems-local', path: `${O}/repositories/${rubygemsRepos.local}`, kinds: ['plain', 'power'], de: true },
  { id: 'repository-rubygems-upload', path: `${O}/repositories/${rubygemsRepos.local}`, kinds: ['power'], walk: gemUpload, de: true },
  // The same repository on a host that takes no publish (Q-EP-25990): a sentence in the place of the upload and its push line.
  { id: 'repository-rubygems-upload-elsewhere', path: `${O}/repositories/${rubygemsRepos.local}`, kinds: ['power'], walk: uploadElsewhere('rubygems'), de: true },
  // A Dart and Flutter repository's packages with the two lines of dart pub publish beside Upload package for one who may publish
  // (formats/pub.md R-PUB-025), a reader's without them; an empty one; the virtual's, whose publish goes to its deploy target; the dialog
  // with an archive chosen, refused and published, the deploy answered by the walk (R-PUB-011).
  { id: 'repository-pub-local', path: `${O}/repositories/${pubRepos.local}`, kinds: ['plain', 'power'], de: true },
  { id: 'repository-pub-empty', path: `${O}/repositories/${pubRepos.empty}`, kinds: ['plain', 'power'], de: true },
  // A Hex local repository's packages, published by path (formats/hex.md R-HEX-011), and an empty one; Upload package beside the
  // mix hex.publish line, with a tarball chosen and published (R-HEX-023); the settings with the signing key (R-HEX-006).
  { id: 'repository-hex-local', path: `${O}/repositories/${hexRepos.local}`, kinds: ['plain', 'power'], de: true },
  { id: 'repository-hex-empty', path: `${O}/repositories/${hexRepos.empty}`, kinds: ['plain', 'power'], de: true },
  { id: 'repository-hex-upload', path: `${O}/repositories/${hexRepos.local}`, kinds: ['power'], walk: hexUploadWalk, de: true },
  { id: 'repository-settings-hex', path: `${O}/repositories/${hexRepos.local}/settings`, kinds: ['admin'], walk: hexSigningKey, de: true },
  { id: 'repository-pub-virtual', path: `${O}/repositories/${pubRepos.virtual}`, kinds: ['power'], de: true },
  { id: 'repository-pub-upload', path: `${O}/repositories/${pubRepos.local}`, kinds: ['power'], walk: pubUploadWalk, de: true },
  // The publish line on a host that serves no packages: the host cargo uses, and that no host takes a publish (endpoints.md Q-EP-64020).
  { id: 'repository-cargo-elsewhere', path: `${O}/repositories/${cargoRepos.local}`, kinds: ['power'], walk: clientsElsewhere('command-host', ['host', 'read-only']), de: true },
  // The virtual repository's, whose publish goes to its deploy target.
  { id: 'repository-cargo-virtual', path: `${O}/repositories/${cargoRepos.virtual}`, kinds: ['power'], de: true },
  // Composer's Upload package (formats/composer.md R-COMPOSER-009, R-COMPOSER-025): the package read from the archive's composer.json, the
  // field Version where it names none; the deploy answered by the walk.
  { id: 'repository-composer-upload', path: `${O}/repositories/${composerRepos.local}`, kinds: ['power'], walk: composerUpload, de: true },
  // A Composer virtual's packages (formats/composer.md R-COMPOSER-019): those of its local member, whose uploads it takes.
  { id: 'repository-composer-virtual', path: `${O}/repositories/${composerRepos.virtual}`, kinds: ['power'], de: true },
  // A Conan virtual's packages (formats/conan.md R-CONAN-021): the local member's and the one the remote member holds.
  { id: 'repository-conan-virtual', path: `${O}/repositories/${conanRepos.virtual}`, kinds: ['power'], de: true },
  // Debian's Upload package (R-DEB-006, Q-DEB-152): a version the seed holds there already, the upload answered by the walk.
  { id: 'repository-deb-upload', path: `${O}/repositories/${longDebKey}`, kinds: ['power'], walk: debUpload, de: true },
  // A project's list of packages is a table from 1,024 px beside the side bar, in German too (the other project's, and this one's
  // sorted by grade and by time): the format after the name, the time under the version (the owner's "Paketliste bei 1024 px:
  // Option e", 2026-12-05). The walk of the chips finds its controls by English words.
  { id: 'packages', path: `${P}/packages`, kinds: all, de: ['admin'], walk: filtersOpen(packageChips), tables: packageList },
  { id: 'packages-other-project', path: `${O}/packages`, kinds: all, walk: filtersOpen(), tables: packageList, de: ['plain'] },
  // A project's packages sorted by grade on the server over the whole list (Q-UI-373), the worst first.
  { id: 'packages-by-grade', path: `${P}/packages?sort=-grade`, kinds: ['plain'], de: true, tables: packageList },
  // Sorted by the time under the version through the header Latest, newest first (Option e: the column Updated is gone).
  { id: 'packages-by-time', path: `${P}/packages?sort=-updatedAt`, kinds: ['plain'], de: true, tables: packageList },
  // A row's Pull or Install of the flat list and of an image's versions, its panel open (R-UI-269).
  { id: 'packages-row-menu', path: `${P}/packages`, kinds: ['plain'], walk: rowCommandFromList, de: true },
  { id: 'package-oci-row-menu', path: pkg(P, ociPackage), kinds: ['plain'], walk: rowCommandFromList, de: true },
  // Finding collections as on Galaxy (R-ANS-057) and the page of a name (R-UI-220), answered in the browser (namespaces.ts): the list
  // filtered by a namespace with its hits' tags and badges; a namespace of forty collections for a reader of the configuration and for a
  // reader of the packages; an npm scope of one package with a long name; an image path several levels deep across every project.
  { id: 'packages-namespace', path: `${O}/packages?format=ansible&namespace=acme`, kinds: all, walk: namespaceList, de: true, tables: packageList },
  { id: 'packages-ansible-find', path: `${O}/packages?format=ansible&q=pip`, kinds: ['plain'], walk: ansibleFind, de: true, tables: packageList },
  { id: 'namespace-ansible', path: `${O}/packages/-/namespaces/ansible/acme`, kinds: ['admin'], walk: namespaceReaderOfConfiguration, de: true, tables: packageList },
  { id: 'namespace-ansible-reader', path: `${O}/packages/-/namespaces/ansible/acme`, kinds: ['plain'], walk: namespaceReaderOfPackages, tables: packageList },
  { id: 'namespace-ansible-upload-elsewhere', path: `${O}/packages/-/namespaces/ansible/acme`, kinds: ['power'], walk: uploadElsewhere('ansible'), de: true, tables: packageList },
  { id: 'namespace-npm-one', path: `${P}/packages/-/namespaces/npm/${longScope}`, kinds: ['power'], walk: namespaceOnePackage, tables: packageList },
  // The scope @acme with npm-internal's reservation and its owners, then who may publish a new name of it (R-UI-220, R-AUTHZ-024).
  {
    id: 'namespace-npm-publishers',
    path: `${P}/packages/-/namespaces/npm/@acme`,
    kinds: owners,
    walk: namespacePublishers,
    de: true,
    tables: 'quader-data-table.publishers',
  },
  // Across every project: the column Project beside the name.
  { id: 'namespace-oci-deep', path: `/ui/namespaces/oci/${deepImagePath}`, kinds: ['plain'], walk: namespaceDeepPath, de: true, tables: packageList },
  // A package of a format that leads with its documentation (R-UI-218: npm, NuGet, Ansible Galaxy) opens its newest version on its
  // documentation, with the switch between the versions and the verb's button in the head; its table of versions is …/-/versions
  // (R-UI-110). An image's, a Debian package's page is its table (R-UI-110). A version's page has its findings, files and details, its
  // command behind the head's button (R-UI-111, Q-UI-1241).
  // A package's owners in its Details (R-API-048): one owner under a reservation with who may publish the next version opened (a holder
  // of manage and an administrator), five owners with long names, and a name published under the reservation, whose owners are the
  // reservation's, as a reader sees them.
  { id: 'package-owners', path: table(P, ownersOne), kinds: owners, walk: ownersPublishers, de: true, tables: 'quader-data-table.publishers' },
  { id: 'package-owners-twelve', path: table(P, ownersOne), kinds: admins, walk: ownersTwelve, de: true, tables: 'quader-data-table.publishers' },
  { id: 'package-owners-many', path: table(P, ownersMany), kinds: ['power'], walk: ownersOpened, de: true },
  { id: 'package-owners-reserved', path: table(P, ownersReserved), kinds: ['plain', 'power'], walk: ownersOpened, de: true },
  // The reader's own line with Why? (R-UI-028): a name the power user owns, and one another team owns (answered in the browser).
  { id: 'package-owners-why', path: table(P, ownersOne), kinds: ['power'], walk: ownVerdictCan, de: true },
  { id: 'package-owners-why-not', path: table(P, ownersOne), kinds: ['power'], walk: ownVerdictCannot, de: true },
  { id: 'package-npm', path: pkg(P, npmPackage), kinds: all, walk: versionHead, de: true },
  { id: 'package-npm-versions', path: table(P, npmPackage), kinds: all, tables: versionList },
  { id: 'package-npm-many', path: table(P, manyVersionsPackage), kinds: all, de: ['admin'], walk: versionsTable, tables: versionList },
  { id: 'package-npm-graded', path: pkg(P, gradedPackage), kinds: all },
  { id: 'package-npm-long-name', path: pkg(P, longNamePackage), kinds: ['plain'], walk: versionHead, de: true },
  // A name of 1,024 characters in the title and in the breadcrumb (R-UI-171, Q-UI-142340): the page's own step, and a step before it.
  { id: 'package-npm-longest-name', path: pkg(P, npmPackage), kinds: ['plain'], walk: longestName, only: narrowAndWide, de: true },
  { id: 'package-version-longest-name', path: ver(P, npmPackage, '1.1.0'), kinds: ['plain'], walk: longestName, only: narrowAndWide },
  // The newest version with a long README (tables, code, an image); a package of thirty versions, the switch bounded at ten; one of
  // pre-releases only; a version held by three repositories, picked in the panel (answered in the browser, version-heads.ts).
  { id: 'package-npm-long-readme', path: pkg(P, npmPackage), kinds: ['plain'], walk: longReadmeHead, de: true },
  { id: 'package-npm-thirty', path: pkg(P, npmPackage), kinds: ['plain'], walk: manyVersionsHead(), de: true },
  { id: 'package-npm-prereleases', path: pkg(P, longNamePackage), kinds: ['plain'], walk: manyVersionsHead(true) },
  { id: 'package-npm-three-repositories', path: pkg(P, npmPackage), kinds: all, walk: threeRepositoriesHead, de: true },
  { id: 'package-oci', path: pkg(P, ociPackage), kinds: all, de: true, tables: versionList },
  // An image whose tags came by different ways (Q-UI-2140): the dates headed Stored, each with Pushed, Copied or Fetched (arrivals.ts).
  { id: 'package-oci-arrivals', path: pkg(P, ociPackage), kinds: ['plain'], walk: imageArrivals, de: true },
  // An image's page of twelve images: every tag in its row, the header's count of tags, the filter by any tag (Q-UI-1130).
  { id: 'package-oci-many', path: pkg(P, { format: 'oci', name: 'portal/worker' }), kinds: ['plain'], walk: imageTagsFiltered, de: true },
  { id: 'package-oci-tags-beyond', path: pkg(P, { format: 'oci', name: 'portal/worker' }), kinds: ['plain'], walk: imageTagBeyond, de: true, tables: versionList },
  // An image of a pipeline that tags each build with its commit (Q-OCI-356): the rows by their versions, the commit tags behind the
  // button, the builds they alone name behind Commit tags (Q-UI-2395); and an image of commit tags alone, which lists them.
  { id: 'package-oci-commit-tags', path: pkg(O, { format: 'oci', name: commitTagImages.named }), kinds: ['plain'], walk: commitBuildsOpened, de: true, tables: versionList },
  { id: 'package-oci-commit-tags-only', path: pkg(O, { format: 'oci', name: commitTagImages.hashesOnly }), kinds: ['plain'], de: true, tables: versionList },
  // An image whose builds named by their commit alone are newer than its branch tag (Q-OCI-357): Latest main, never Commit tag.
  { id: 'package-oci-branch-commit-tags', path: pkg(O, { format: 'oci', name: commitTagImages.branched }), kinds: ['plain'], walk: commitBuildsOpened, de: true, tables: versionList },
  { id: 'package-nuget', path: pkg(O, nugetPackage), kinds: all, walk: versionHead, de: true },
  // The panel Badge of a public package (R-API-087): its three pictures and their snippets, naming the profile's Bastion.
  { id: 'package-nuget-badge', path: pkg(O, nugetPackage), kinds: ['plain'], walk: badgeHead, de: true },
  // The panel where the repository's Bastion shows no pages: the snippets name this installation, answered in the browser.
  { id: 'package-nuget-badge-main', path: pkg(O, nugetPackage), kinds: ['plain'], walk: badgeWithoutBastionPages, only: narrowAndWide },
  { id: 'package-nuget-versions', path: table(O, nugetPackage), kinds: ['plain'], tables: versionList },
  // The widest row of a table of versions (Q-UI-450): the widest signature badge, long grades and the malware states; a table at 1,024 px
  // in German, where it needed 705 px of 697 before its cells kept 12 px each side.
  { id: 'package-nuget-widest-row', path: table(O, nugetPackage), kinds: ['plain'], walk: widestRow, de: ['plain'], tables: versionList },
  // Deprecation (R-API-085, Q-UI-1300 to Q-UI-1302): the banner of each format, the table and the switch with their marks, the act's
  // menu and dialog, the list Packages filtered by it (deprecations.ts).
  { id: 'deprecation-nuget-version', path: ver(O, nugetPackage, nugetPackage.versions[0]), kinds: ['power'], walk: deprecationActs, de: true, states: overlays('install', 'switch', 'acts', 'dialog') },
  { id: 'deprecation-nuget-versions', path: table(O, nugetPackage), kinds: ['plain'], de: true, tables: versionList },
  { id: 'deprecation-npm-version', path: ver(P, longNamePackage, '0.3.0'), kinds: ['power'], walk: deprecationRefused, de: true, states: overlays('install', 'switch', 'acts', 'dialog', 'refused'), expected: [{ match: /^PUT \/api\/v1\/projects\/[^/]+\/repositories\/[^/]+\/packages\/[^/]+\/deprecation answered 422$/, why: 'the save the walk refuses at the message' }] },
  {
    id: 'deprecation-ansible-version',
    path: ver(O, { format: 'ansible', name: `${deprecatedCollection.namespace}.${deprecatedCollection.name}` }, deprecatedCollection.versions[1]),
    kinds: ['power'],
    walk: deprecationActs,
    de: true,
    states: overlays('install', 'switch', 'acts', 'dialog'),
  },
  { id: 'deprecation-packages', path: `${P}/packages?deprecated=true`, kinds: ['plain'], de: true },
  // The mark in the format's word (R-API-085, R-COMPOSER-025): the abandoned Composer package beside the other project's deprecated
  // packages, a search hit of it with the top bar's suggestion, and the deprecated npm package's hit.
  { id: 'deprecation-packages-composer', path: `${O}/packages?deprecated=true`, kinds: ['plain'], de: true },
  { id: 'deprecation-search-composer', path: `/ui/search?q=${encodeURIComponent(composerAbandoned.name)}&kind=package`, kinds: ['plain'], walk: abandonedSuggestion, de: true },
  { id: 'deprecation-search-npm', path: `/ui/search?q=${encodeURIComponent(deprecatedNpm.name)}&kind=package`, kinds: ['plain'], walk: deprecatedHit, de: true },
  // A conversation with the assistant that is longer than one turn takes (R-AGENT-008).
  { id: 'assistant-long', path: '/ui/projects', kinds: ['power'], de: true, walk: assistantLong, expected: assistantLongExpected },
  // The assistant fills a dialog by its map and a settings page by its own hook, opening the dialog and the sections (R-AGENT-011, R-AGENT-014).
  { id: 'assistant-fill-deprecation', path: ver(O, nugetPackage, nugetPackage.versions[0]), kinds: ['power'], de: true, walk: assistantFillsDialog },
  { id: 'assistant-fill-settings', path: `${P}/repositories/assets/settings`, kinds: ['power'], de: true, walk: assistantFillsSettings },
  { id: 'assistant-fill-project', path: '/ui/projects', kinds: ['admin'], de: true, walk: assistantFillsProject },
  // Yank (R-API-085, Q-UI-2016, Q-UI-2019): the banner, the switch's and the table's marks, the head's menu below the deprecation's act,
  // the dialog of the reason and its refusal, answered in the browser while no format of the seed yanks (yanks.ts).
  {
    id: 'yank-npm-version',
    path: ver(P, yankedNpm, yankedNpm.version),
    kinds: ['power'],
    walk: yankActs,
    expected: yankRefused,
    de: true,
    states: overlays('install', 'switch', 'acts', 'dialog', 'refused'),
  },
  { id: 'yank-npm-versions', path: table(P, yankedNpm), kinds: ['plain'], walk: yankedVersions, de: true, tables: versionList },
  // Copy and move (R-UI-013, Q-UI-515, Q-UI-2077, copies.ts): a folder's and a file's menu, the dialog with the target's folders and the
  // path the copy lands at, the dry run's report of files; a version's Copy to… and its report by version; an image's with Advanced
  // open, as OCI renames.
  { id: 'copy-folder', path: `${P}/repositories/assets/files/releases`, kinds: ['power'], walk: folderCopy, de: true, only: narrowAndWide, states: overlays('menu', 'dialog', 'report') },
  { id: 'copy-file-move', path: `${P}/repositories/assets/files/README.md`, kinds: ['power'], walk: fileMove, only: narrowAndWide, states: overlays('menu', 'dialog') },
  {
    id: 'copy-npm-version',
    path: ver(P, npmPackage, '1.1.0'),
    kinds: ['power'],
    walk: versionCopy,
    de: true,
    only: narrowAndWide,
    states: overlays('acts', 'dialog', 'report'),
  },
  {
    id: 'copy-oci-image',
    path: ver(P, { format: 'oci', name: 'portal/api' }, '1.4.0'),
    kinds: ['power'],
    walk: imageCopy,
    de: true,
    only: narrowAndWide,
    states: overlays('advanced', 'report'),
  },
  // An image's build named by its commit alone (Q-OCI-356, copies.ts): the title and the dry run's line name it Commit tag, the hash
  // behind the line's checksums button (R-UI-283).
  {
    id: 'copy-oci-commit-tag',
    path: ver(O, { format: 'oci', name: commitTagImages.named }, commitTagImages.commits[3]),
    kinds: ['power'],
    walk: commitTagCopy,
    de: true,
    only: narrowAndWide,
    states: overlays('dialog', 'report'),
  },
  // A release copied out of the PyPI remote, offline, whose page is past its period (formats/pypi.md Q-PYPI-64, copies.ts): the dry run's
  // report refuses it with pypi_page_stale, at every width and in both schemes.
  { id: 'copy-pypi-page-stale', path: ver(P, pypiProject, pypiProject.version), kinds: ['power'], walk: pypiStaleCopy, de: true },
  // A version copied out of the npm remote before the remote has read it (formats/npm.md Q-NPM-133, Q-UI-2414, copies.ts): the dry run's
  // report says so plainly and leaves Copy on, the copy offers Copy again; at every width, in both schemes.
  { id: 'copy-npm-not-described', path: ver(P, cachedNpm, cachedNpm.version), kinds: ['power'], walk: notDescribedCopy, de: true },
  // Module versions copied out of the Go remote, one of which no checksum database verified (formats/go.md Q-GO-16940, copies.ts): the note
  // under its line in the dry run's report and in the copy's, and the one for who is no owner of the module there
  // (Q-GO-23372), at every width, in both schemes.
  { id: 'copy-go-unverified', path: `${P}/repositories/${goRepos.cache}/files/${goPrefix}`, kinds: ['power'], walk: goUnverifiedCopy, de: true, expected: [
    { match: /^GET \/api\/v1\/projects\/[^/]+\/repositories\/[^/]+\/children\?.* answered 404$/, why: 'the target the dialog opens on does not hold the folder yet, which it offers to create' },
  ] },
  // A chart copied out of the Helm remote whose upstream no longer lists it, without a provenance file (formats/helm.md Q-HELM-15280,
  // copies.ts): the note under its line in the dry run's report and in the copy's, at every width, in both schemes.
  { id: 'copy-helm-provenance', path: ver(P, helmChart, helmChart.version), kinds: ['power'], walk: helmProvenanceCopy, de: true },
  // The trash can (R-UI-014, Q-UI-2076, trash.ts): a repository's with a folder and a taken path, a row's details and the restore that
  // meets the taken path; the images' with an image named by its tag and its checksums; the admin area's with Empty trash can.
  {
    id: 'trash-repository',
    path: `${P}/repositories/assets/trash`,
    kinds: ['power'],
    walk: repositoryTrash,
    de: true,
    tables: 'quader-trash-list',
    expected: [{ match: /^DELETE \/api\/v1\/trash-can\/items\?[^ ]+ answered 403$/, why: 'the permanent removal the walk answers with the refusal of a package of other owners' }],
    notices: [{ match: /package_owned_by_other_owner/, why: 'the refusal of a package of other owners, the state the walk renders' }],
  },
  { id: 'trash-deletion', path: `${P}/repositories/assets/trash`, kinds: ['power'], walk: deletionFiles, de: true, tables: 'quader-trash-deletion' },
  { id: 'trash-image', path: `${P}/repositories/images/trash`, kinds: ['power'], walk: imageTrash, de: true, tables: 'quader-trash-list' },
  // A local Hugging Face repository's with a deleted commit, named by its time, and a model deleted whole (R-UI-283).
  { id: 'trash-huggingface', path: `${O}/repositories/${localModel.key}/trash`, kinds: ['admin'], walk: modelTrash, de: true, tables: 'quader-trash-list' },
  { id: 'trash-admin', path: '/ui/admin/trash', kinds: ['admin'], walk: adminTrash, de: true, tables: 'quader-trash-list', states: { empty: { widths: narrowAndWide, dark: [1440] }, 'purge-failed': { widths: narrowAndWide, dark: narrowAndWide } } },
  { id: 'package-deb', path: pkg(O, debPackage), kinds: all, de: ['plain'], tables: versionList },
  // The cleanup rules (storage.md R-STOR-037 to R-STOR-042, the owner's #82): a repository's tab Cleanup with its rules, scheduled
  // deletions and runs; a rule's page with the question of Delete scheduled versions now, and one with its preview; the editor of npm, of
  // Debian (no order conditions, O3 "a"), of a remote repository (its warning) and of the admin area; the admin area's page with the
  // question of Disable all and its answer (R-API-043); the badge Deletion scheduled with Keep on the version lists of npm, Debian and OCI
  // and on a version's page.
  { id: 'cleanup-tab-npm', path: cleanupTab(mainProject, npmRule.repository), kinds: owners, de: ['power'] },
  { id: 'cleanup-tab-oci', path: cleanupTab(mainProject, ociRule.repository), kinds: ['power'] },
  { id: 'cleanup-tab-deb', path: cleanupTab(otherProject, debRule.repository), kinds: admins },
  {
    id: 'cleanup-rule-npm',
    path: `${cleanupTab(mainProject, npmRule.repository)}/${npmRule.key}`,
    kinds: ['power'],
    walk: executeAsked,
    states: overlays('execute-confirm'),
    de: true,
  },
  { id: 'cleanup-rule-preview', path: `${cleanupTab(mainProject, npmOnceRule.repository)}/${npmOnceRule.key}`, kinds: ['power'], de: true },
  // A run's details with the versions it matched but kept unfolded (R-STOR-042, Q-UI-2136): one group of columns with the scheduled ones.
  { id: 'cleanup-run-kept', path: `${cleanupTab(mainProject, npmRule.repository)}/${npmRule.key}`, kinds: ['power'], walk: runKept, de: true },
  { id: 'cleanup-rule-oci', path: `${cleanupTab(mainProject, ociRule.repository)}/${ociRule.key}`, kinds: ['power'] },
  // A remote Ollama repository's cached tags (R-STOR-039, formats/ollama.md Q-OLL-64, ollama-cleanup.ts): its tab, the rule that marked a
  // tag and the one-time rule's preview, each naming the model's tag and its bytes.
  { id: 'cleanup-tab-ollama-cache', path: cleanupTab(otherProject, ollamaCacheRule.repository), kinds: admins, de: true },
  { id: 'cleanup-rule-ollama-cache', path: `${cleanupTab(otherProject, ollamaCacheRule.repository)}/${ollamaCacheRule.key}`, kinds: admins },
  { id: 'cleanup-rule-ollama-cache-preview', path: `${cleanupTab(otherProject, ollamaCachePreview.repository)}/${ollamaCachePreview.key}`, kinds: admins, de: true },
  // A rule over a Conan repository's recipe revisions (R-STOR-038, Q-CONAN-10510, conan-cleanup.ts): its page with the scheduled ones named
  // by their version and time, and the editor with the condition in Advanced settings.
  { id: 'cleanup-rule-conan', path: `${cleanupTab(mainProject, conanRevisionRule.repository)}/${conanRevisionRule.key}`, kinds: ['power'], de: true },
  { id: 'cleanup-editor-conan', path: `${cleanupTab(mainProject, conanRevisionRule.repository)}/new`, kinds: ['power'], walk: revisionsTicked, de: true },
  { id: 'cleanup-editor-npm', path: `${cleanupTab(mainProject, npmRule.repository)}/new`, kinds: ['power'], walk: editorWalk, states: refusedStates, de: true },
  { id: 'cleanup-editor-deb', path: `${cleanupTab(otherProject, debRule.repository)}/new`, kinds: admins },
  { id: 'cleanup-editor-remote', path: `${cleanupTab(mainProject, 'npmjs')}/new`, kinds: ['power'] },
  // A new rule of a pub repository (formats/pub.md R-PUB-021): beside the common conditions both release lines and Pre-releases only.
  { id: 'cleanup-editor-pub', path: `${cleanupTab(otherProject, pubRepos.local)}/new`, kinds: admins, de: true },
  // A new rule of a CRAN repository (formats/cran.md R-CRAN-025): the release lines, the first three numbers of a version; no pre-release.
  { id: 'cleanup-editor-cran', path: `${cleanupTab(otherProject, cranRepos.local)}/new`, kinds: admins, de: true },
  // A new rule on a remote in mode mirror (R-UI-282, R-REPO-050): the note says the mirror's next pass fetches a removed version again.
  { id: 'cleanup-editor-mirror', path: `${cleanupTab(mainProject, 'npmjs')}/new`, kinds: ['power'], walk: cleanupMirror, de: true },
  { id: 'cleanup-editor-edit', path: `${cleanupTab(mainProject, npmRule.repository)}/${npmRule.key}/edit`, kinds: ['power'] },
  { id: 'cleanup-admin', path: '/ui/admin/cleanup', kinds: admins, walk: disableAllAsked, states: overlays('disable-all-confirm', 'disable-all-done'), de: true },
  { id: 'cleanup-admin-rule', path: `/ui/admin/cleanup/${instanceRule.key}`, kinds: admins },
  { id: 'cleanup-admin-editor', path: '/ui/admin/cleanup/new', kinds: admins, de: true },
  { id: 'cleanup-badge-npm', path: table(P, { format: 'npm', name: npmRule.package }), kinds: ['plain', 'power'], walk: badgeTip, states: overlays('badge-tip'), de: true, tables: versionList },
  { id: 'cleanup-badge-oci', path: pkg(P, { format: 'oci', name: ociRule.image }), kinds: ['power'], tables: versionList },
  { id: 'cleanup-badge-deb', path: pkg(O, debPackage), kinds: ['admin'], de: true, tables: versionList },
  { id: 'cleanup-badge-version', path: ver(P, { format: 'npm', name: npmRule.package }, '2.2.0'), kinds: ['plain', 'power'], de: ['power'] },
  // A package's file carries its version's mark (Q-STOR-803, Q-UI-2153): the tarball's page with the badge that leads to its version and
  // its tooltip, and the folder of the tarballs with the badge beside each marked one.
  { id: 'cleanup-file-npm', path: markedFilePath, kinds: ['plain', 'power'], walk: badgeTip, states: overlays('badge-tip'), de: ['power'] },
  { id: 'cleanup-folder-npm', path: markedFolderPath, kinds: ['plain', 'power'] },
  { id: 'package-ansible', path: pkg(O, { format: 'ansible', name: collectionName }), kinds: all, walk: versionHead, de: true },
  // The head's loads (R-UI-217): the panel while the commands are read, the switch while its versions are.
  { id: 'package-npm-loading', path: pkg(P, npmPackage), kinds: ['plain'], walk: headLoading, de: true },
  { id: 'package-ansible-versions', path: table(O, { format: 'ansible', name: collectionName }), kinds: ['plain'], tables: versionList },
  // A Terraform module's versions and the newest one's details: its archive, size and SHA-256 (R-TF-013).
  { id: 'package-terraform-versions', path: pkg(O, terraformModule), kinds: ['plain'], tables: versionList },
  // A Hugging Face model's commits (formats/huggingface.md R-HF-014, models.ts): newest first by their date, each named by its branches
  // and tags, else as formerly named or by its date, never by its hash (R-UI-283, Q-HF-55), with the size held of its declared size, the
  // newest held in part; its files,
  // stored or not, with the longest name of a quantiser; a commit a moved branch named, its hash and refs in Details; the setup of its
  // remote.
  { id: 'package-huggingface-versions', path: pkg(O, hfModel), kinds: ['plain'], tables: versionList, de: true },
  { id: 'package-version-huggingface-former', path: `${ver(O, hfModel, modelCommits.former)}?tab=details`, kinds: ['plain'], walk: modelRenamed, de: true },
  { id: 'package-version-huggingface-files', path: `${ver(O, hfModel, modelCommits.main)}?tab=files`, kinds: ['plain'], de: true },
  { id: 'package-version-huggingface-held', path: `${ver(O, hfModel, modelCommits.quantized)}?tab=files`, kinds: ['plain'] },
  { id: 'package-version-huggingface-details', path: `${ver(O, hfModel, modelCommits.main)}?tab=details`, kinds: ['plain'] },
  // A commit's model card, the tab it opens on, with the licence, the base model and the task of its front matter on the facts line
  // (R-HF-018, R-HF-019); the model's page above shows the card of the commit main names.
  { id: 'package-version-huggingface-card', path: ver(O, hfModel, modelCommits.main), kinds: ['plain'], de: true },
  // A dataset of the remote (formats/huggingface.md R-HF-049, models.ts): its commits, the convert's named "parquet conversion" and main's
  // earlier one "formerly main", and the card of main; main's commit on its dataset card with the licence, the tasks and the rows, and its
  // commands (hf download --repo-type dataset); the convert's commit, its hash in Details.
  { id: 'package-huggingface-dataset', path: pkg(O, hfDataset), kinds: ['plain'], tables: versionList, de: true },
  { id: 'package-version-huggingface-dataset-card', path: ver(O, hfDataset, datasetCommits.main), kinds: ['plain'], walk: clientHead('datasets'), de: true },
  { id: 'package-version-huggingface-dataset-convert', path: `${ver(O, hfDataset, datasetCommits.convert)}?tab=details`, kinds: ['plain'], de: true },
  // A local model (formats/huggingface.md R-HF-037, models.ts seedLocalModel): its three commits named by their branches and tags or by
  // their summary, and the commit opened by each kind of name.
  { id: 'package-huggingface-local', path: pkg(O, hfLocal), kinds: ['plain'], tables: versionList, walk: hfLocalCommits, de: true },
  // A local commit whose summary is long: the summary wraps, its time stays whole at its end (R-HF-037, R-UI-283).
  { id: 'package-huggingface-local-long', path: pkg(O, hfLocal), kinds: ['plain'], tables: versionList, walk: hfLongSummary, de: true },
  // An Ollama model's tags (formats/ollama.md R-OLL-018): the model's page opens on its sections (facts, template, system prompt, licence,
  // parameters), its Details hold the digest and the layers, its Files name the blobs by their role; a model list shows its children.
  { id: 'package-ollama-versions', path: pkg(O, ollamaModel), kinds: ['plain'], tables: versionList, de: true },
  { id: 'package-version-ollama', path: ver(O, ollamaModel, ollamaModel.tag), kinds: ['plain'], de: true },
  { id: 'package-version-ollama-details', path: `${ver(O, ollamaModel, ollamaModel.tag)}?tab=details`, kinds: ['plain'], de: true },
  { id: 'package-version-ollama-files', path: `${ver(O, ollamaModel, ollamaModel.tag)}?tab=files`, kinds: ['plain'] },
  { id: 'package-version-ollama-list', path: ver(O, ollamaModel, ollamaModel.list), kinds: ['plain'], de: true },
  // A model with more texts than its page reads: their number and the way to its layers; the tag's answer changed in the browser.
  { id: 'package-version-ollama-texts', path: ver(O, ollamaModel, ollamaModel.tag), kinds: ['plain'], walk: ollamaManyTexts, de: true },
  // A cloud model (Q-OLL-66, ollama.ts): where it runs in place of a size, no sections; the tag's answer changed in the browser.
  { id: 'package-version-ollama-cloud', path: ver(O, ollamaModel, ollamaModel.tag), kinds: ['plain'], walk: ollamaCloudModel, de: true },
  // A model an Ollama remote fetched (cached.ts): its tag is a version with the page of a pushed model, its time the fetch's.
  { id: 'package-ollama-remote-versions', path: pkg(O, ollamaCached), kinds: ['plain'], tables: versionList },
  { id: 'package-version-ollama-remote', path: ver(O, ollamaCached, ollamaCached.tag), kinds: ['plain'], de: true },
  // The tag a rule marked (ollama-cleanup.ts): Deletion scheduled in the header, its manifest's properties in Details (storage.md Q-STOR-799).
  { id: 'package-version-ollama-remote-marked', path: `${ver(O, ollamaCached, ollamaCached.tag)}?tab=details`, kinds: ['plain', 'admin'], walk: versionProperties, de: true },
  { id: 'package-version-ollama-remote-files', path: `${ver(O, ollamaCached, ollamaCached.tag)}?tab=files`, kinds: ['plain'] },
  // A PyPI version (formats/pypi.md R-PYPI-021, pypi.ts): its files in words, its facts and dependencies, its README of reStructuredText
  // as written; the version a remote stored from its sdist alone; the yanked version among the versions; the remote's versions in its
  // opened row and its version its upstream yanked (Q-PYPI-63).
  { id: 'package-version-pypi-files', path: `${ver(O, pypiProject, pypiProject.version)}?tab=files`, kinds: ['plain'], walk: checksumsOpened, de: true },
  // A PyPI version's attestations (R-SIG-083, R-PYPI-030): Published from and the sentence of each verdict, the details opened; a file's
  // page with its attestation's badge and its section Signatures.
  { id: 'package-version-pypi-signatures', path: `${ver(O, pypiProject, pypiProject.version)}?tab=signatures`, kinds: ['plain'], de: true, walk: pypiSignatures },
  {
    id: 'files-pypi-attestation',
    path: `${O}/repositories/${pypiRepos.local}/files/packages/${pypiProject.name}/${attestedFiles.wheel}`,
    kinds: ['plain'],
    walk: pypiAttestationFile,
  },
  { id: 'package-version-pypi-details', path: `${ver(O, pypiProject, pypiProject.version)}?tab=details`, kinds: ['plain'], de: true },
  // A version whose texts hold a direction control: each stands as its sign, in the order of its characters (R-UI-14180).
  { id: 'package-version-pypi-turned', path: `${ver(O, pypiProject, pypiProject.turned)}?tab=details`, kinds: ['plain'], de: true },
  { id: 'package-version-pypi-readme', path: `${ver(O, pypiProject, pypiProject.version)}?tab=readme`, kinds: ['plain'] },
  { id: 'package-version-pypi-cached-readme', path: `${ver(P, pypiProject, pypiProject.version)}?tab=readme`, kinds: ['plain'] },
  { id: 'package-pypi-versions', path: pkg(O, pypiProject), kinds: ['plain'], de: true, tables: versionList },
  { id: 'repository-pypi-cache', path: `${P}/repositories/${pypiRepos.cache}`, kinds: ['plain'], walk: rowOpened },
  { id: 'package-version-pypi-cached-yanked', path: ver(P, pypiProject, pypiProject.yanked), kinds: ['plain'], de: true, walk: pypiUpstreamYank },
  // A Helm chart's version (formats/helm.md R-HELM-021, helm.ts): the README first, the chart's facts, maintainers, three dependencies,
  // four images, three of them held here, and the provenance block in the details, its values; the deprecated version with its banner; the signed fixture with its
  // provenance file; the versions with the deprecated one marked.
  { id: 'package-version-helm', path: ver(O, helmChart, helmChart.version), kinds: ['plain'], de: true },
  { id: 'package-version-helm-details', path: `${ver(O, helmChart, helmChart.version)}?tab=details`, kinds: ['plain'], walk: helmChartImages, de: true },
  { id: 'package-version-helm-values', path: `${ver(O, helmChart, helmChart.version)}?tab=values`, kinds: ['plain'] },
  { id: 'package-version-helm-deprecated', path: ver(O, helmChart, helmChart.deprecated), kinds: ['plain', 'power'], de: true },
  { id: 'package-version-helm-signed', path: `${ver(O, helmSigned, helmSigned.version)}?tab=details`, kinds: ['plain'] },
  { id: 'package-helm-versions', path: pkg(O, helmChart), kinds: ['plain'], de: true, tables: versionList },
  // A Go module's version (formats/go.md R-GO-019, go.ts): the README first, the module block with its go and toolchain lines and the
  // go.sum lines as a detail, twelve requirements, one held here and linked; the version a later go.mod retracts, with its rationale; a
  // deprecated module with its banner; the remote's version with its state against the checksum database, as it stands and verified;
  // the module's versions with the retracted one marked and its other major version named.
  { id: 'package-version-go', path: ver(O, goModule, goModule.version), kinds: ['plain'], de: true },
  { id: 'package-version-go-details', path: `${ver(O, goModule, goModule.version)}?tab=details`, kinds: ['plain'], de: true },
  { id: 'package-version-go-retracted', path: ver(O, goModule, goModule.retracted), kinds: ['plain', 'power'], de: true },
  { id: 'package-version-go-deprecated', path: ver(O, goDeprecated, goDeprecated.version), kinds: ['plain'], de: true },
  { id: 'package-version-go-cached-details', path: `${ver(P, goModule, goModule.version)}?tab=details`, kinds: ['plain'] },
  { id: 'package-version-go-verified', path: `${ver(P, goModule, goModule.version)}?tab=details`, kinds: ['plain'], walk: goVerified, de: true },
  { id: 'package-go-versions', path: pkg(O, goModule), kinds: ['plain'], de: true, tables: versionList },
  // A Maven artifact (formats/maven.md R-MVN-021, maven.ts): a release's five files by their names and kinds, its POM's facts, links and
  // licence, the Java line and its dependencies by scope, one held here and linked; a snapshot version's newest build and its eleven
  // earlier builds, ten rows and Show all; the artifact's versions, the snapshot marked. The release's note names the annotation processor
  // of its JAR (R-UI-221).
  { id: 'package-version-maven', path: `${ver(O, mavenArtifact, mavenArtifact.version)}?tab=files`, kinds: ['plain'], de: true },
  { id: 'package-version-maven-details', path: `${ver(O, mavenArtifact, mavenArtifact.version)}?tab=details`, kinds: ['plain'], de: true },
  // An artifact its publisher relocated (formats/maven.md R-MVN-021, Q-MVN-13650): Moved to links to the new coordinates' page.
  { id: 'package-version-maven-moved', path: `${ver(O, mavenMoney, mavenMoney.version)}?tab=details`, kinds: ['plain'], walk: mavenMoved, de: true },
  { id: 'package-version-maven-snapshot', path: `${ver(O, mavenArtifact, mavenArtifact.snapshot)}?tab=files`, kinds: ['plain'], walk: mavenEarlierBuilds, de: true },
  { id: 'package-maven-versions', path: pkg(O, mavenArtifact), kinds: ['plain'], de: true, tables: versionList },
  // A crate's version (formats/cargo.md R-CARGO-023, cargo.ts): the README first; the block Crate with the .crate's checksum as a detail
  // and its copy action, twelve dependencies in Cargo's three tables, one held here and linked, one renamed, one for a target, two
  // optional, one of another registry, and five features with what each enables; the yanked version with its banner; the crate's
  // versions with the yanked one marked.
  { id: 'package-version-cargo', path: ver(O, cargoCrate, cargoCrate.version), kinds: ['plain'], de: true },
  { id: 'package-version-cargo-details', path: `${ver(O, cargoCrate, cargoCrate.version)}?tab=details`, kinds: ['plain'], de: true },
  // The same crate as a remote holds it, yanked and withdrawn upstream (R-CARGO-023, R-REPO-079), answered in the browser.
  { id: 'package-version-cargo-from-remote', path: `${ver(O, cargoCrate, cargoCrate.version)}?tab=details`, kinds: ['plain'], walk: crateFromRemote, only: narrowAndWide },
  { id: 'package-version-cargo-yanked', path: ver(O, cargoCrate, cargoCrate.yanked), kinds: ['plain', 'power'], de: true },
  // A procedural macro: the note under the links says that its code runs in the compiler (R-UI-221).
  { id: 'package-version-cargo-macro', path: ver(O, cargoMacro, cargoMacro.version), kinds: ['plain'], de: true },
  { id: 'package-cargo-versions', path: pkg(O, cargoCrate), kinds: ['plain'], de: true, tables: versionList },
  // A pub version (formats/pub.md R-PUB-026, pub.ts): the README first, then its tabs with the CHANGELOG; the acts in pub's words, and the
  // sentence that names the repository it is retracted in; the details with the SDKs, twelve dependencies of three kinds, one held here and
  // linked, the dev dependencies apart, the SHA-256 as a detail and the license file opened; the retracted version; the discontinued
  // package; a long name without a README; the package's versions, the retracted one marked. The newest version's note names its build
  // hook (R-UI-221).
  { id: 'package-version-pub', path: ver(O, pubPackage, pubPackage.version), kinds: ['plain'], de: true },
  { id: 'package-version-pub-acts', path: ver(O, pubPackage, pubPackage.version), kinds: ['power'], walk: pubActs, de: true },
  { id: 'package-version-pub-details', path: `${ver(O, pubPackage, pubPackage.version)}?tab=details`, kinds: ['plain'], walk: pubLicense, de: true },
  { id: 'package-version-pub-retracted', path: ver(O, pubPackage, pubPackage.retracted), kinds: ['plain'], walk: asOpened, de: true },
  { id: 'package-version-pub-discontinued', path: ver(O, pubDiscontinued, pubDiscontinued.version), kinds: ['plain'], walk: asOpened, de: true },
  { id: 'package-version-pub-long', path: ver(O, pubLongName, pubLongName.version), kinds: ['plain'], walk: asOpened, de: true },
  { id: 'package-pub-versions', path: table(O, pubPackage), kinds: ['plain'], de: true, tables: versionList },
  // A Hex release retired for its security, for one who may publish: the banner, the menu and the dialog in Mix's words, its two files
  // (formats/hex.md R-HEX-013, R-HEX-014).
  { id: 'package-version-hex-retired', path: `${ver(O, hexPackage, hexPackage.retired)}?tab=files`, kinds: ['power'], walk: hexRetired, de: true },
  // A Hex package and its newest release (formats/hex.md R-HEX-023, hex.ts): three releases, the retired one marked; the release's README,
  // which it leads with; its details with Requires, the build tools, the links and twelve requirements, four optional, and the
  // documentation's download; its files with the outer and the inner checksum behind the checksums button (R-UI-283). Then the release
  // the remote hex-cache holds alone, retired upstream.
  { id: 'package-hex', path: pkg(O, hexPackage), kinds: ['plain'], de: true, tables: versionList },
  { id: 'package-version-hex', path: ver(O, hexPackage, hexPackage.version), kinds: ['plain'], de: true },
  { id: 'package-version-hex-details', path: `${ver(O, hexPackage, hexPackage.version)}?tab=details`, kinds: ['plain'], de: true },
  { id: 'package-version-hex-files', path: `${ver(O, hexPackage, hexPackage.version)}?tab=files`, kinds: ['plain'], walk: hexChecksums, de: true },
  { id: 'package-version-hex-cached', path: ver(P, hexCached, hexCached.version), kinds: ['plain'], de: true },
  // A VS Code extension's version a remote stored with Open VSX's signature (formats/vsx.md R-VSX-015, vsx.ts): Origin confirmed by registry
  // and the sentence of a signature that matches its content by the key the remote stored, no trust anchor knowing it; the key's ID and
  // fingerprint in the technical details; the version whose key the registry no longer serves, No key.
  // A VS Code extension's page and its versions (formats/vsx.md R-VSX-025, vsx.ts): portal-tools with its twelve versions, the newest of
  // them a pre-release; 1.4.0 with its readme and icon, then its details: four platforms with their signatures, the publisher verified by
  // the upstream, the pack of three with one blocked, and Block this extension and Block this publisher for an administrator; the version
  // whose key the registry no longer serves; the version the upstream lists no signature of; the extension the upstream deprecates.
  { id: 'package-vsx', path: pkg(O, vsxExtension), kinds: ['plain'], de: true, tables: versionList },
  { id: 'package-version-vsx', path: ver(O, vsxExtension, vsxExtension.signed), kinds: ['plain'], de: true },
  { id: 'package-version-vsx-details', path: `${ver(O, vsxExtension, vsxExtension.signed)}?tab=details`, kinds: ['plain', 'admin'], walk: vsxDetailsWalk, de: true },
  { id: 'package-version-vsx-keyless', path: `${ver(O, vsxExtension, vsxExtension.keyless)}?tab=details`, kinds: ['plain'], de: true },
  { id: 'package-version-vsx-unsigned', path: `${ver(O, vsxExtension, vsxExtension.unsigned)}?tab=details`, kinds: ['plain'], de: true },
  { id: 'package-version-vsx-prerelease', path: ver(O, vsxExtension, vsxExtension.preRelease), kinds: ['plain'], de: true },
  { id: 'package-version-vsx-deprecated', path: ver(O, vsxDeprecated, vsxDeprecated.version), kinds: ['plain'], de: true },
  // The team's own extension (formats/vsx.md R-VSX-034): its versions of the local and of the remote member of the virtual, and one of each.
  { id: 'package-vsx-own', path: pkg(O, vsxOwn), kinds: ['plain'], de: true, tables: versionList },
  { id: 'package-version-vsx-own', path: `${ver(O, vsxOwn, vsxOwn.version)}?tab=details`, kinds: ['plain'], walk: vsxOwnWalk, de: true },
  { id: 'files-vsx-signatures', path: `${O}/repositories/${vsxRepos.remote}/files/${vsxFile(vsxExtension.signed)}`, kinds: ['plain'], de: true, walk: vsxSignatures },
  // A Conan version of each member of the virtual (formats/conan.md R-CONAN-021, conan.ts): the local member's, and the one the remote
  // member fetched through the virtual.
  { id: 'package-version-conan-local', path: ver(O, conanLocalPackage, conanLocalPackage.version), kinds: ['power'], de: true },
  { id: 'package-version-conan-cached', path: ver(O, conanCachedPackage, conanCachedPackage.version), kinds: ['power'], de: true },
  // A Conan version (formats/conan.md R-CONAN-026, R-CONAN-027, conan.ts): its tab Revisions with three recipe revisions named by their
  // time, the newest marked Latest and shown with its recipe files, twelve binaries named by their configuration and an unfinished upload,
  // one binary's package ID and settings opened, then the oldest revision shown; the details with the recipe's facts and eight
  // requirements of four kinds, one held here and linked; a version with its user and channel; a deprecated recipe; the mark of an
  // archive a remote stored unchecked (Q-CONAN-66); the trash can with a recipe revision and a binary named by their time (Q-UI-2432).
  { id: 'package-version-conan', path: `${ver(P, conanRecipe, conanRecipe.version)}?tab=files`, kinds: ['plain'], walk: conanRevisionsWalk, de: true },
  // The same tab as the power user, who may delete in the repository (R-CONAN-015, Q-CONAN-76): Delete on each revision and binary, the
  // revision a signing plugin signed marked (R-CONAN-029, Q-CONAN-77), and the question of a revision's Delete.
  { id: 'package-version-conan-delete', path: `${ver(P, conanRecipe, conanRecipe.version)}?tab=files`, kinds: ['power'], walk: conanDeleteWalk, de: true },
  // A remote's tab Revisions whose upstream no longer lists one recipe revision and one binary (R-REPO-079, Q-CONAN-79, Q-UI-2577): each
  // carries the version's mark No longer upstream; the version's own note stays away.
  { id: 'package-version-conan-gone', path: `${ver(P, conanRecipe, conanRecipe.version)}?tab=files`, kinds: ['plain'], walk: conanGone, de: true },
  { id: 'package-version-conan-details', path: `${ver(P, conanRecipe, conanRecipe.version)}?tab=details`, kinds: ['plain'], de: true },
  { id: 'package-version-conan-channel', path: ver(P, conanChannel, `${conanChannel.version}%2F${conanChannel.channel}`), kinds: ['plain'], de: true },
  { id: 'package-version-conan-deprecated', path: ver(P, conanDeprecated, conanDeprecated.version), kinds: ['plain'], walk: asOpened, de: true },
  { id: 'package-version-conan-unchecked', path: ver(P, conanRecipe, conanRecipe.version), kinds: ['plain'], walk: conanUnchecked, de: true },
  // The version's folders in the repository's files (R-UI-283, Q-UI-143390): a recipe revision by its time, a package by its settings, in
  // the rows, in the path, in the question of a Delete and in the title of a copy; each hash a detail.
  { id: 'files-conan', path: `${P}/repositories/${conanNativeRepos.local}/files/${conanFilesFolder}`, kinds: ['power'], walk: conanFilesWalk, de: true, expected: [
    { match: /^GET \/api\/v1\/projects\/[^/]+\/repositories\/[^/]+\/children\?.* answered 404$/, why: 'the target the dialog opens on does not hold the folder yet, which it offers to create' },
  ] },
  { id: 'trash-conan', path: `${P}/repositories/${conanNativeRepos.local}/trash`, kinds: ['power'], walk: conanTrash, de: true, tables: 'quader-trash-list' },
  // A gem's version (formats/rubygems.md R-GEMS-024, R-GEMS-025, rubygems.ts): nokogiri of three platforms, one of them yanked alone, its details with its runtime
  // dependencies, one only the pure gem declares and one held here and linked, the Ruby and the RubyGems it requires, its platforms and its
  // links; rails with thirteen dependencies; the team's gem with its development dependencies; the yanked version with its banner.
  // A gem's page (formats/rubygems.md R-GEMS-024): its versions newest first, each with the platforms of its files.
  { id: 'package-rubygems-versions', path: pkg(O, rubygemsGem), kinds: ['plain'], de: true, tables: versionList },
  { id: 'package-version-rubygems', path: ver(O, rubygemsGem, rubygemsGem.version), kinds: ['plain'], de: true },
  { id: 'package-version-rubygems-details', path: `${ver(O, rubygemsGem, rubygemsGem.version)}?tab=details`, kinds: ['plain'], de: true },
  // A gem without a ready-built one: the note says that installing it builds a native extension (R-UI-221).
  { id: 'package-version-rubygems-extension', path: ver(O, rubygemsRacc, rubygemsRacc.version), kinds: ['plain'], de: true },
  { id: 'package-version-rubygems-many', path: `${ver(O, rubygemsRails, rubygemsRails.version)}?tab=details`, kinds: ['plain'], de: true },
  { id: 'package-version-rubygems-development', path: `${ver(O, rubygemsTeamGem, rubygemsTeamGem.version)}?tab=details`, kinds: ['plain'], de: true },
  { id: 'package-version-rubygems-yanked', path: ver(O, rubygemsGem, rubygemsGem.yanked), kinds: ['plain'], de: true },
  // A gem whose signature is over SHA-1 (R-GEMS-027, R-SIG-035): the words of a weak algorithm, the gate's banner, the file's fact.
  { id: 'package-version-rubygems-weak', path: `${ver(O, weakGem, weakGem.version)}?tab=signatures`, kinds: ['plain'], walk: weakGemSignature, de: true },
  // A Composer version (formats/composer.md R-COMPOSER-025, composer.ts): the README first; the block Package with the PHP it needs and the
  // archive's SHA-1 as a detail with its copy action, require and require-dev with the platform packages apart, one held here and linked,
  // what it provides, five conflicts and what it suggests; the package's versions.
  { id: 'package-version-composer', path: ver(O, composerPackage, composerPackage.version), kinds: ['plain'], de: true },
  { id: 'package-version-composer-details', path: `${ver(O, composerPackage, composerPackage.version)}?tab=details`, kinds: ['plain'], de: true },
  // A Composer plugin: the note under the links says that its code runs inside Composer (R-UI-221).
  { id: 'package-version-composer-plugin', path: ver(O, composerPlugin, composerPlugin.version), kinds: ['plain'], de: true },
  { id: 'package-composer-versions', path: pkg(O, composerPackage), kinds: ['plain'], de: true, tables: versionList },
  // An abandoned Composer package (formats/composer.md R-COMPOSER-012, R-COMPOSER-025): the banner in Composer's word with the package to use
  // instead; for one who may write, the menu's Change abandonment and Undo abandonment.
  { id: 'package-version-composer-abandoned', path: ver(O, composerAbandoned, composerAbandoned.version), kinds: ['plain', 'power'], de: true },
  // A conda version (formats/conda.md R-CONDA-022, conda.ts): its three files of two subdirs, each with its subdir, its build and its MD5,
  // SHA-256 and SHA-1 behind the checksums button; the details with the subdirs, the links of about.json and twelve depends per build, one
  // held here and linked, a virtual package as text, and two constrains; a remote's file no upstream record named, marked; the versions.
  { id: 'package-version-conda', path: `${ver(O, condaPackage, condaPackage.version)}?tab=files`, kinds: ['plain'], de: true },
  { id: 'package-version-conda-details', path: `${ver(O, condaPackage, condaPackage.version)}?tab=details`, kinds: ['plain'], walk: condaScripts, de: true },
  // A package without a link script says so (R-CONDA-11570).
  { id: 'package-version-conda-no-scripts', path: `${ver(O, { ...condaPackage, name: 'acme-proj' }, '9.5.0')}?tab=details`, kinds: ['plain'], only: [1440, 390], de: true },
  { id: 'package-version-conda-unverified', path: `${ver(O, condaPackage, condaPackage.version)}?tab=files`, kinds: ['plain'], walk: condaUnverified, de: true },
  { id: 'package-conda-versions', path: pkg(O, condaPackage), kinds: ['plain'], de: true, tables: versionList },
  // An R package (formats/cran.md R-CRAN-024, R-CRAN-025, cran.ts): a package of four versions, the newest Current and three Archived; a
  // version's source package and three binaries, each named by its platform and R version with its MD5, SHA-256 and SHA-1 behind the
  // checksums button; its details with the long Description, Requires, the links and twelve dependencies of four kinds, acmegeo held here
  // and linked and three of R's base packages marked; a vendored version with two advisories of OSV's CRAN archive; the one version the
  // remote of CRAN's cloud mirror holds, without a mark, since the remote stores no index (R-CRAN-024).
  { id: 'package-cran-versions', path: pkg(O, cranVersionsPackage), kinds: ['plain'], de: true, tables: versionList },
  { id: 'package-cran-cached', path: pkg(O, cranCloudPackage), kinds: ['plain'], de: true, tables: versionList },
  // A package that two repositories hold in different versions, each its own Current: each mark names its repository (Q-UI-2576).
  { id: 'package-cran-current-in', path: pkg(O, cranCurrentInPackage), kinds: ['plain'], de: true, tables: versionList },
  { id: 'package-version-cran', path: `${ver(O, cranStatsPackage, cranStatsPackage.version)}?tab=files`, kinds: ['plain'], walk: checksumsOpened, de: true },
  { id: 'package-version-cran-details', path: `${ver(O, cranStatsPackage, cranStatsPackage.version)}?tab=details`, kinds: ['plain'], de: true },
  { id: 'package-version-cran-advisories', path: ver(O, cranAdvisoryPackage, cranAdvisoryPackage.version), kinds: ['plain'], de: true },
  // An apk package (formats/alpine.md R-APK-022, apk.ts): a version in two architecture directories, the first file's index checksum and
  // data hash behind its checksums button; its details with the facts and ten dependencies, shared objects and commands unlinked and a
  // conflict marked; its signatures, none in the seed's packages, and that apk checks the local repository's signed index (R-APK-024); the
  // package's two versions.
  { id: 'package-version-apk', path: ver(O, apkPackage, apkPackage.version), kinds: ['plain'], walk: checksumsOpened, de: true },
  { id: 'package-version-apk-details', path: `${ver(O, apkPackage, apkPackage.version)}?tab=details`, kinds: ['plain'], walk: apkScripts, de: true },
  // A package without a script says so (R-APK-11560).
  { id: 'package-version-apk-no-scripts', path: `${ver(O, { ...apkPackage, name: 'acme-config' }, '2.1.0-r0')}?tab=details`, kinds: ['plain'], only: [1440, 390], de: true },
  { id: 'package-version-apk-signatures', path: `${ver(O, apkPackage, apkPackage.version)}?tab=signatures`, kinds: ['plain'], de: true },
  { id: 'package-apk-versions', path: pkg(O, apkPackage), kinds: ['plain'], de: true, tables: versionList },
  // An apk version's card below no release of Alpine and in a remote of OpenWrt (R-APK-023): the sentence of each, the states answered in
  // the browser.
  {
    id: 'package-version-apk-scan-states',
    path: `${ver(O, apkPackage, apkPackage.version)}?tab=vulnerabilities`,
    kinds: ['plain'],
    walk: stateCards('no_release', 'format_not_scanned'),
    de: true,
  },
  { id: 'package-version-terraform-details', path: `${ver(O, terraformModule, terraformModule.versions[1])}?tab=details`, kinds: ['plain'], de: true },
  // The older version is marked as fetched over HTTP without TLS (Q-TF-109, Q-UI-2184): the pill and its sentence under the facts.
  { id: 'package-version-terraform-unencrypted', path: ver(O, terraformModule, terraformModule.versions[0]), kinds: ['plain'], de: true },
  { id: 'package-version-terraform-files', path: `${ver(O, terraformModule, terraformModule.versions[1])}?tab=files`, kinds: ['plain'] },
  // The README at the module's root, read when the version was stored (R-TF-022): a usage block and two tables; the note names the
  // provisioner of the submodule vpc (R-UI-221).
  { id: 'package-version-terraform-readme', path: `${ver(O, terraformModule, terraformModule.versions[1])}?tab=readme`, kinds: ['plain'], de: true },
  // The inputs and outputs its .tf files declare, read and never evaluated (R-TF-022, Q-TF-90): a table that grows the page.
  { id: 'package-version-terraform-inputs', path: `${ver(O, terraformModule, terraformModule.versions[1])}?tab=inputs`, kinds: ['plain'], de: true },
  // Its submodules with the path a client writes, and one submodule's README (R-TF-022, Q-TF-88).
  { id: 'package-version-terraform-submodules', path: `${ver(O, terraformModule, terraformModule.versions[1])}?tab=submodules`, kinds: ['plain'], de: true },
  {
    id: 'package-version-terraform-submodule',
    path: `${ver(O, terraformModule, terraformModule.versions[1])}?tab=submodules&doc=modules%2Fvpc`,
    kinds: ['plain'],
    de: true,
  },
  // A Terraform provider's version: its protocols and the key ID of Quader's signature, and its platforms with both hashes (R-TF-013).
  { id: 'package-version-terraform-provider', path: `${ver(O, terraformProvider, terraformProvider.version)}?tab=details`, kinds: ['plain'], de: true },
  // A provider version's signatures as a remote answers them (R-TF-016): the registry's SHA256SUMS as the zips' covering document.
  {
    id: 'package-version-terraform-provider-signatures',
    path: `${ver(O, terraformProvider, terraformProvider.version)}?tab=signatures`,
    kinds: ['plain'],
    walk: upstreamSignature,
    de: true,
  },
  // A provider version's documentation (R-TF-023): its index by kind and subcategory, and one resource's page.
  { id: 'package-version-terraform-provider-docs', path: `${ver(O, terraformProvider, terraformProvider.version)}?tab=documentation`, kinds: ['plain'], de: true },
  // The documentation as a remote of the OpenTofu Registry fetched it (R-TF-024): its licence, a set fetched in part, one whose fetch stopped.
  {
    id: 'package-version-terraform-provider-docs-fetched',
    path: `${ver(O, terraformProvider, terraformProvider.version)}?tab=documentation`,
    kinds: ['plain'],
    walk: fetchedProviderDocs,
    de: true,
  },
  {
    id: 'package-version-terraform-provider-doc-page',
    path: `${ver(O, terraformProvider, terraformProvider.version)}?tab=documentation&doc=resources%2Fitem`,
    kinds: ['plain'],
    de: true,
  },
  // A collection of thirty versions and 96 entries of documentation: the strip, the switch and the panel in German at 1,024 px too.
  { id: 'package-ansible-thirty', path: pkg(O, { format: 'ansible', name: collectionName }), kinds: ['plain'], walk: manyVersionsHead(), de: true },
  // The head of a version's page per format: the verb's button and its panel (Q-UI-1241).
  { id: 'package-version-oci-head', path: ver(P, ociPackage, '1.4.0'), kinds: ['plain'], walk: versionHead, de: true },
  // A tag's page opened by a commit tag (Q-OCI-356): named Commit tag and its time, the hash behind the button after the other tags.
  { id: 'package-version-oci-commit-tag', path: ver(O, { format: 'oci', name: commitTagImages.named }, commitTagImages.commits[4]), kinds: ['plain'], walk: commitTagsOpened('main quader-page-header'), de: true },
  // The details of a grade (R-UI-091, R-VULN-051, R-VULN-052): an image's tags, one under today's database and one under an older one, an
  // image's version page and a package's, each opened by a tap or the keyboard; the answers are made in the browser (grade-details.ts).
  { id: 'grade-details-versions', path: pkg(P, ociPackage), kinds: ['plain'], walk: gradeDetailsVersions, de: true },
  { id: 'grade-details-image', path: ver(P, ociPackage, '1.4.0'), kinds: ['plain'], walk: gradeDetailsVersion(true), de: true },
  { id: 'grade-details-package', path: ver(P, gradedPackage, gradedPackage.version), kinds: ['plain'], walk: gradeDetailsVersion(false), de: true },
  // An image whose layers hold Java archives says that the scan did not read them (R-VULN-043, Q-VULN-303): on its tab, in the details
  // of the header's grade and of the tab's card, and in the details of its grade in the versions table.
  { id: 'java-archives-image', path: ver(P, ociPackage, '1.4.0'), kinds: ['plain'], walk: javaArchivesVersion, de: true },
  { id: 'java-archives-versions', path: pkg(P, ociPackage), kinds: ['plain'], walk: javaArchivesVersions, de: true },
  // An image that waits or failed, as the administrator: its details say why and lead to Settings › Vulnerability scanning (R-VULN-053).
  { id: 'grade-details-waiting', path: ver(P, ociPackage, '1.4.0'), kinds: admins, walk: gradeDetailsWaiting, de: true },
  // An image's head with its other tags and the panel's pull by digest; a chart's with Helm alone (R-OCI-041, R-OCI-042).
  { id: 'package-version-oci-facts-head', path: ver(P, { format: 'oci', name: factsImages.index }, factsImages.tags[0]), kinds: ['plain'], walk: versionHead, de: true },
  { id: 'package-version-oci-chart-head', path: ver(P, { format: 'oci', name: factsImages.chart }, '0.3.0'), kinds: ['plain'], walk: versionHead, de: true },
  { id: 'package-version-deb-head', path: ver(O, debPackage, debPackage.versions[1]), kinds: ['plain'], walk: versionHead, de: true, expected: debRelationLookups },
  { id: 'package-version-nuget-head', path: ver(O, nugetPackage, nugetPackage.versions[1]), kinds: ['plain'], walk: versionHead, de: true },
  { id: 'package-version-npm', path: ver(P, npmPackage, '1.1.0'), kinds: all, de: true },
  { id: 'package-version-npm-graded', path: ver(P, gradedPackage, gradedPackage.version), kinds: all },
  // A runtime's end of life (R-VULN-038, R-UI-093): the card of an npm version whose Node.js has ended (C), of a NuGet version that targets
  // net6.0, whose own line ended and which .NET 10 runs (not capped, the fact said), and of an Ansible collection whose ansible-core has
  // ended (N/A, the fact beside it); the versions table that says it of one version and not of the other.
  { id: 'package-version-runtime-ended', path: `${ver(P, runtimeEndedPackage, runtimeEndedPackage.version)}?tab=vulnerabilities`, kinds: ['plain'], walk: gradeDetailsVersion(false), de: true },
  { id: 'package-version-runtime-nuget', path: `${ver(O, nugetPackage, nugetPackage.versions[0])}?tab=vulnerabilities`, kinds: ['plain'], walk: gradeDetailsVersion(false), de: true },
  { id: 'package-version-runtime-ansible', path: `${ver(O, { format: 'ansible', name: notesName }, ansibleNotesPackage.versions[0])}?tab=vulnerabilities`, kinds: ['plain'], walk: gradeDetailsVersion(false), de: true },
  // A Helm chart's kubeVersion (Q-VULN-340): the card of the deprecated chart, whose Kubernetes has ended (N/A, the fact beside it).
  { id: 'package-version-runtime-chart', path: `${ver(P, { format: 'oci', name: factsImages.oldChart }, '0.3.0')}?tab=vulnerabilities`, kinds: ['plain'], walk: gradeDetailsVersion(false), de: true },
  { id: 'package-runtime-versions', path: table(P, runtimeEndedPackage), kinds: ['plain'], de: true, tables: versionList },
  { id: 'package-version-npm-many', path: ver(P, manyVersionsPackage, '3.7.0'), kinds: ['plain'] },
  { id: 'package-version-npm-fixed', path: ver(P, { format: 'npm', name: 'xml-stream-parser' }, '0.9.2'), kinds: ['plain'] },
  // A finding rated None (G5-55): its badge on the version's tab of findings.
  { id: 'package-version-npm-none', path: `${ver(P, { format: 'npm', name: 'tiny-colors' }, '1.2.0')}?tab=vulnerabilities`, kinds: ['plain'] },
  { id: 'package-version-npm-long-name', path: ver(P, longNamePackage, '0.4.0'), kinds: ['plain'] },
  // Its repositories disabled: no command, no Download, one sentence (Q-UI-965), as the file of a disabled repository.
  { id: 'package-version-disabled', path: ver(P, npmPackage, '1.1.0'), kinds: ['plain'], de: true, walk: disabledVersion },
  // A version blocked for a vulnerability in one and in every repository that holds it (Q-UI-1882): no Install through a blocking one.
  { id: 'package-version-vuln-blocked', path: ver(P, gradedPackage, gradedPackage.version), kinds: ['plain', 'admin'], walk: blockedVersion, de: ['plain'] },
  // The tab's findings narrowed by a segment of the card's bar (Q-UI-379).
  { id: 'package-version-npm-graded-critical', path: `${ver(P, gradedPackage, gradedPackage.version)}?severity=critical`, kinds: ['plain'] },
  { id: 'package-version-oci', path: ver(P, ociPackage, '1.4.0'), kinds: all, tables: 'quader-data-table.version-files', de: true },
  // A tag copied into its repository, held by three repositories that got it by three ways (Q-UI-2140, arrivals.ts).
  { id: 'package-version-oci-arrivals', path: `${ver(P, ociPackage, '1.4.0')}?tab=details`, kinds: ['plain'], walk: versionArrivals, de: true },
  // An image's facts (formats/oci.md R-OCI-039 to R-OCI-041): six platforms and an attestation, twenty layers each, a configuration of
  // thirty environment entries, labels with addresses and forty steps of history, under three tags; every tab, then the platforms
  // opened; a reader who may not read the config; an image without any annotation; a Helm chart, which is no image.
  { id: 'package-version-oci-facts', path: ver(P, { format: 'oci', name: factsImages.index }, factsImages.tags[0]), kinds: all, tables: 'quader-data-table.version-files', de: true },
  { id: 'package-version-oci-facts-open', path: `${ver(P, { format: 'oci', name: factsImages.index }, factsImages.tags[0])}?tab=details`, kinds: ['plain'], walk: imagePlatformOpened, de: true },
  // An index with two images of the platform windows/amd64: each told apart by its place, never by its digest (R-UI-283).
  { id: 'package-version-oci-facts-repeated', path: `${ver(P, { format: 'oci', name: factsImages.index }, factsImages.tags[0])}?tab=details`, kinds: ['plain'], walk: imageRepeatedPlatform, de: true },
  // An index of more platforms than the page lists: how many it shows of how many (Q-OCI-86080).
  { id: 'package-version-oci-facts-many', path: `${ver(P, { format: 'oci', name: factsImages.index }, factsImages.tags[0])}?tab=details`, kinds: ['plain'], walk: imageManyPlatforms, de: true },
  { id: 'package-version-oci-facts-hidden', path: `${ver(P, { format: 'oci', name: factsImages.index }, factsImages.tags[0])}?tab=details`, kinds: ['plain'], walk: imageConfigHidden },
  { id: 'package-version-oci-bare', path: `${ver(P, { format: 'oci', name: factsImages.bare }, '1.0')}?tab=details`, kinds: ['plain'], walk: imageDetailsOpened, de: true },
  // A Helm chart (R-OCI-042): it opens on its README; its values, its facts, the chart that builds on it (R-API-086); a deprecated chart
  // without a README.
  { id: 'package-version-oci-chart', path: ver(P, { format: 'oci', name: factsImages.chart }, '0.3.0'), kinds: all, de: true },
  { id: 'package-version-oci-chart-used-by', path: `${ver(P, { format: 'oci', name: factsImages.chart }, '0.3.0')}?tab=details`, kinds: ['plain'], de: true },
  { id: 'package-version-oci-chart-deprecated', path: `${ver(P, { format: 'oci', name: factsImages.oldChart }, '0.3.0')}?tab=details`, kinds: ['plain'], de: true },
  // A model (R-OCI-047 to R-OCI-049, R-UI-287): four facts beside the size, the rest in Details, its files by path or by role; a Docker
  // model named by roles, a ModelPack by paths, a KitOps ModelKit by its Kitfile's paths; every tab. A reader who may not read the
  // config reads the kind and the files and is told why the facts are missing. The head's Pull offers the clients of the packaging
  // (R-OCI-050): Model Runner for a Docker model, Model Runner and modctl for a ModelPack, kit for a ModelKit.
  ...(['docker', 'modelpack', 'kitops'] as const).map(
    (k): Screen => ({
      id: `package-version-oci-model-${k}`,
      path: ver(P, { format: 'oci', name: factsModels[k].name }, factsModels[k].tag),
      kinds: ['plain'],
      walk: versionHead,
      tables: 'quader-data-table.image-files',
      de: true,
    }),
  ),
  // The files in a layer that is an uncompressed tar (R-OCI-041): the training code with a link, then a data set of more files than a page.
  { id: 'package-version-oci-layer-files', path: `${ver(P, { format: 'oci', name: factsModels.kitops.name }, factsModels.kitops.tag)}?tab=files`, kinds: ['plain'], walk: layerFiles, de: true },
  { id: 'package-version-oci-model-hidden', path: `${ver(P, { format: 'oci', name: factsModels.kitops.name }, factsModels.kitops.tag)}?tab=details`, kinds: ['plain'], walk: modelConfigHidden, de: true },
  // A build cache (R-OCI-053): its kind, Buildx's two forms of the command and no pull; never the package's latest.
  { id: 'package-version-oci-build-cache', path: ver(P, { format: 'oci', name: ociKinds.cache.name }, ociKinds.cache.tag), kinds: ['plain'], walk: versionHead, de: true },
  // A WebAssembly component (R-OCI-054): wkg's and ORAS's commands; Details with its world, platform, author, time and interfaces.
  { id: 'package-version-oci-wasm', path: ver(P, { format: 'oci', name: ociKinds.component.name }, ociKinds.component.tag), kinds: ['plain'], walk: versionHead, de: true },
  { id: 'package-version-oci-wasm-facts', path: `${ver(P, { format: 'oci', name: ociKinds.component.name }, ociKinds.component.tag)}?tab=details`, kinds: ['plain'], walk: wasmFacts, de: true },
  // A tag's earlier images (R-OCI-058): none for a tag never moved; three, one still tagged; 150, ten shown, then the 100 newest.
  { id: 'package-version-oci-earlier-none', path: ver(P, { format: 'oci', name: earlierImages.moved.name }, earlierImages.moved.still), kinds: ['plain'], walk: earlierImagesNone, de: true },
  { id: 'package-version-oci-earlier', path: ver(P, { format: 'oci', name: earlierImages.moved.name }, earlierImages.moved.tag), kinds: ['plain'], walk: earlierImagesBlock, de: true },
  { id: 'package-version-oci-earlier-many', path: ver(P, { format: 'oci', name: earlierImages.many.name }, earlierImages.many.tag), kinds: ['plain'], walk: earlierImagesAll, de: true },
  // An OCI chart pushed with its .prov (R-OCI-060): Details with its images and its provenance, the signature's badge beside it; the head.
  { id: 'package-version-oci-chart-provenance', path: `${ver(P, { format: 'oci', name: ociKinds.chart.name }, ociKinds.chart.tag)}?tab=details`, kinds: ['plain'], walk: chartProvenance, de: true },
  { id: 'package-version-oci-chart-signed', path: ver(P, { format: 'oci', name: ociKinds.chart.name }, ociKinds.chart.tag), kinds: ['plain'], walk: versionHead, de: true },
  // The repository's list of images and models: a model is marked as one (R-UI-287).
  { id: 'package-oci-models', path: `${P}/repositories/images`, kinds: ['plain'], tables: repositoryItems, de: true },
  // An image refused while it is not checked: the notice names the state of its scan and what happens next (Q-VULN-272).
  { id: 'package-version-oci-not-checked', path: `${ver(P, ociPackage, '1.4.0')}?tab=vulnerabilities`, kinds: ['plain'], walk: imageNotChecked, de: true },
  // An image the render database has no database for images to scan with, in a repository that does not block it: the card says it
  // waits for that database, never for advisory data (Q-VULN-273). The tab alone: the other tabs are package-version-oci's.
  { id: 'package-version-oci-unscanned', path: `${ver(P, ociPackage, '1.4.0')}?tab=vulnerabilities`, kinds: ['plain'], walk: vulnerabilitiesTab, de: true },
  // A failed scan on the card: its class in words, its code under Technical details (Q-UI-1120).
  { id: 'package-version-oci-scan-failed', path: `${ver(P, ociPackage, '1.4.0')}?tab=vulnerabilities`, kinds: ['plain'], walk: scanFailedCard, de: true },
  // The package page's versions, every state in a row, the column kept (Q-UI-1121).
  { id: 'package-oci-scan-states', path: pkg(P, ociPackage), kinds: ['plain'], walk: scanStatesPackage, de: true },
  // The image a remote cached (W-24): its versions, and the tags whose index it holds one platform of and none of, with their platforms.
  // What a visitor without a session reads of the vulnerabilities of a public repository (R-UI-224): a version with open findings (one
  // of them dismissed, which it does not see) and the advisory page its first finding links to; the same version as a plain user reads
  // it; a version without findings; an image that is not checked yet; an image at the end of life of its OS; the repository's list and
  // the package's versions with their grades; a collection, whose format is not checked.
  { id: 'anonymous-version-findings', path: `${ver(O, publicGradedPackage, publicGradedPackage.version)}?tab=vulnerabilities`, kinds: ['anonymous', 'plain'], walk: anonymousFindings, expected: noSession, de: true },
  { id: 'anonymous-version-clean', path: `${ver(O, publicGradedPackage, '2.4.0')}?tab=vulnerabilities`, kinds: ['anonymous'], walk: anonymousCard, expected: noSession },
  { id: 'anonymous-version-image-pending', path: `${ver(O, { format: 'oci', name: `${remoteSource.prefix}/${remoteImage.name}` }, remoteImage.single)}?tab=vulnerabilities`, kinds: ['anonymous'], walk: anonymousCard, expected: noSession, de: true },
  { id: 'anonymous-version-image-eol', path: `${ver(O, { format: 'oci', name: `${remoteSource.prefix}/${remoteImage.name}` }, remoteImage.single)}?tab=vulnerabilities`, kinds: ['anonymous'], walk: anonymousEndOfLife, expected: noSession, de: true },
  { id: 'anonymous-version-ansible', path: `${ver(O, { format: 'ansible', name: collectionName }, ansiblePackage.versions[1])}?tab=vulnerabilities`, kinds: ['anonymous'], expected: noSession },
  { id: 'anonymous-repository-grades', path: `${O}/repositories/npm-open-source`, kinds: ['anonymous'], expected: noSession, de: true },
  { id: 'anonymous-package-grades', path: table(O, publicGradedPackage), kinds: ['anonymous'], expected: noSession, tables: versionList },
  { id: 'package-oci-cache', path: pkg(O, { format: 'oci', name: remoteImage.name }), kinds: all },
  { id: 'package-version-oci-cache-partial', path: `${ver(O, { format: 'oci', name: remoteImage.name }, remoteImage.partial)}?tab=details`, kinds: all },
  // A cached tag a rule marked (storage.md R-STOR-039, Q-STOR-799): Deletion scheduled in the header, its manifest's properties in Details.
  { id: 'package-version-oci-cache-marked', path: `${ver(O, { format: 'oci', name: remoteImage.name }, remoteImage.single)}?tab=details`, kinds: ['plain'], walk: versionProperties, de: true },
  { id: 'package-version-oci-cache-unknown', path: `${ver(O, { format: 'oci', name: remoteImage.name }, remoteImage.unknown)}?tab=details`, kinds: ['plain'] },
  // A cached tag's file is the manifest document it names, with its malware scan, as a local tag's (R-MAL-024, Q-MAL-111).
  {
    id: 'package-version-oci-cache-files',
    path: `${ver(O, { format: 'oci', name: remoteImage.name }, remoteImage.single)}?tab=files`,
    kinds: ['plain'],
    de: true,
    tables: 'quader-data-table.version-files',
  },
  // The tag a background download stored (W-25): its platforms, two stored and one not fetched.
  { id: 'package-version-oci-probed', path: `${ver(O, { format: 'oci', name: remoteImage.name }, probedCache.tag)}?tab=details`, kinds: all },
  { id: 'package-version-nuget', path: ver(O, nugetPackage, nugetPackage.versions[1]), kinds: all },
  // The facts of a version as every format shows them (W-30 G3, R-UI-221, facts.ts): the tab Details of a package of each format whose
  // metadata fills every block, and the table of its versions, so the formats can be put side by side.
  { id: 'package-version-npm-details', path: `${ver(P, factsNpm, factsNpm.version)}?tab=details`, kinds: ['plain'], de: true },
  { id: 'package-version-nuget-details', path: `${ver(O, factsNuget, factsNuget.version)}?tab=details`, kinds: ['plain'], de: true },
  // NuGet complete (W-30 G6, R-NUGET-037 to R-NUGET-039): the head with the icon, the licence file and what a build runs, and the panel's
  // forms of a library, a .NET tool and a template; a package that carries nothing beyond its nuspec.
  { id: 'package-version-nuget-facts-head', path: ver(O, factsNuget, factsNuget.version), kinds: ['plain'], walk: formsHead, de: true },
  { id: 'package-version-nuget-tool-head', path: ver(O, factsNugetTool, factsNugetTool.version), kinds: ['plain'], walk: formsHead, de: true },
  { id: 'package-version-nuget-template-head', path: ver(O, factsNugetTemplate, factsNugetTemplate.version), kinds: ['plain'], walk: formsHead },
  { id: 'package-version-nuget-plain-details', path: `${ver(O, factsNugetPlain, factsNugetPlain.version)}?tab=details`, kinds: ['plain'], de: true },
  // A Chocolatey package and a PowerShell module (R-NUGET-048, R-NUGET-049): the five links and the scripts' note, and the panel of choco
  // alone or of PowerShell alone with its forms.
  { id: 'package-version-nuget-chocolatey-head', path: ver(O, factsChocolatey, factsChocolatey.version), kinds: ['plain'], walk: formsHead, de: true },
  { id: 'package-version-nuget-powershell-head', path: ver(O, factsPowerShellModule, factsPowerShellModule.version), kinds: ['plain'], walk: formsHead, de: true },
  // An icon and a licence file outside their limits (R-NUGET-038, Q-NUGET-195): no picture, no link, the licence file named in Details.
  { id: 'package-version-nuget-outside-limits', path: ver(O, nugetOutsideLimits, nugetOutsideLimits.version), kinds: ['plain'], de: true, expected: nugetReadmeNone },
  { id: 'package-version-nuget-outside-limits-details', path: `${ver(O, nugetOutsideLimits, nugetOutsideLimits.version)}?tab=details`, kinds: ['plain'], de: true, expected: nugetReadmeNone },
  // A licence with the licenseUrl a pack writes beside it (Q-NUGET-196): the file's link and the expression's page, never NuGet's deprecation notice.
  { id: 'package-version-nuget-licence-file-packed', path: ver(O, nugetPackedLicence, nugetPackedLicence.versions[0]), kinds: ['plain'] },
  { id: 'package-version-nuget-licence-expression-packed', path: ver(O, nugetPackedLicence, nugetPackedLicence.versions[1]), kinds: ['plain'] },
  { id: 'package-version-oci-details', path: `${ver(P, factsImage, factsImage.tags[0])}?tab=details`, kinds: ['plain'], de: true },
  { id: 'package-version-deb-details', path: `${ver(O, docsDeb, docsDeb.version)}?tab=details`, kinds: ['plain'], walk: debScripts, de: true, expected: debRelationLookups },
  // A version in three suites: the releases two of them name, one of which has ended (R-VULN-056).
  { id: 'package-version-deb-releases', path: `${ver(O, debPackage, debPackage.versions[1])}?tab=details`, kinds: ['plain'], walk: asOpened, de: true, expected: debRelationLookups },
  // The scripts no seeded file shows (R-DEB-3980): not read yet, not readable, no regular file and an empty one.
  { id: 'package-version-deb-scripts', path: `${ver(O, docsDeb, docsDeb.version)}?tab=details`, kinds: ['plain'], walk: debScriptStates, only: [1440, 390], de: true, expected: debRelationLookups },
  // A relation links only where a repository of the version holds the package (R-UI-221): a mixed group and a name held elsewhere.
  // Its maintainer scripts are the ones without text and the one that lost characters (R-DEB-3980), closed and then open.
  { id: 'package-version-deb-relations', path: `${ver(O, forwarderDeb, forwarderDeb.version)}?tab=details`, kinds: ['plain'], walk: debScripts, de: true, expected: debRelationLookups },
  { id: 'package-version-ansible-details', path: `${ver(O, factsCollection, factsCollection.version)}?tab=details`, kinds: ['plain'], de: true },
  { id: 'package-version-npm-cached-details', path: `${ver(P, cachedNpm, cachedNpm.version)}?tab=details`, kinds: ['plain'] },
  // "Used by" (R-API-086, used-by.ts): a version used by two packages, one used by eighty (the bound and how many more), one used by none
  // (the sentence of a reader of every repository and of one who is not); NuGet's, Debian's and Ansible Galaxy's; the list it leads to.
  { id: 'package-version-npm-used-by', path: `${ver(P, usedByTwo, usedByTwo.version)}?tab=details`, kinds: all, de: true },
  { id: 'package-version-npm-used-by-many', path: `${ver(P, usedByMany, usedByMany.version)}?tab=details`, kinds: ['plain'], de: true },
  { id: 'package-version-npm-used-by-none', path: `${ver(P, usedByNone, usedByNone.version)}?tab=details`, kinds: all, de: true },
  { id: 'package-version-nuget-used-by', path: `${ver(O, nugetPackage, nugetPackage.versions[1])}?tab=details`, kinds: ['plain'], de: true },
  {
    id: 'package-version-ansible-used-by',
    path: `${ver(O, { format: 'ansible', name: `${ansiblePackage.namespace}.${ansiblePackage.name}` }, ansiblePackage.versions[1])}?tab=details`,
    kinds: ['plain'],
    de: true,
  },
  { id: 'packages-depends-on', path: `${P}/packages?format=npm&dependsOn=${encodeURIComponent(usedByMany.name)}`, kinds: ['plain'], de: true },
  { id: 'package-npm-facts-versions', path: table(P, factsNpm), kinds: ['plain'], de: true, tables: versionList },
  { id: 'package-nuget-facts-versions', path: table(O, factsNuget), kinds: ['plain'], de: true, tables: versionList },
  { id: 'package-ansible-facts-versions', path: table(O, factsCollection), kinds: ['plain'], de: true, tables: versionList },
  { id: 'package-oci-facts', path: pkg(P, factsImage), kinds: ['plain'], de: true, tables: versionList },
  { id: 'package-deb-facts', path: pkg(O, docsDeb), kinds: ['plain'], de: true, tables: versionList },
  { id: 'package-version-deb', path: ver(O, debPackage, debPackage.versions[1]), kinds: all, de: true, expected: debRelationLookups },
  // A version a remote cached, described as a published one (R-NPM-050, R-NPM-051, R-DEB-037): the remote alone holds it
  // (cached.ts). npm: the description, the dependencies and links, and the README of its tarball with headings, a table and
  // a code block; Debian: the control paragraph with its relation fields and the coordinate of the index that listed it.
  { id: 'package-version-npm-cached', path: ver(P, cachedNpm, cachedNpm.version), kinds: ['plain'], de: true },
  // A version the remote's upstream no longer offers (R-REPO-079, Q-UI-2196): its mark in the table of versions, the mark and the
  // sentence on its page, and the mark of the remote's entry on Details.
  { id: 'package-npm-upstream-gone', path: table(P, goneNpm), kinds: ['plain'], de: true, tables: versionList },
  { id: 'package-version-unread', path: ver(P, cachedNpm, cachedNpm.version), kinds: ['plain'], walk: versionUnread(cachedNpm.version, { 0: 'npm_too_large' }), de: true },
  {
    id: 'package-version-unread-several',
    path: ver(P, pypiProject, pypiProject.version),
    kinds: ['plain'],
    walk: versionUnread(pypiProject.version, { 1: 'invalid_filename', 6: 'invalid_distribution' }),
    de: true,
  },
  { id: 'package-version-npm-upstream-gone', path: ver(P, goneNpm, goneNpm.gone), kinds: ['plain'], de: true },
  { id: 'package-version-npm-upstream-gone-details', path: `${ver(P, goneNpm, goneNpm.gone)}?tab=details`, kinds: ['plain'], de: true },
  { id: 'package-version-deb-cached', path: ver(P, cachedDeb, cachedDeb.version), kinds: ['plain'], de: true, expected: debRelationLookups },
  { id: 'package-version-deb-cached-files', path: `${ver(P, cachedDeb, cachedDeb.version)}?tab=files`, kinds: ['plain'], expected: debRelationLookups },
  // What a Debian package tells about itself (W-30 G8, R-DEB-038, R-DEB-039): the relations, the long description and the facts on
  // Details, the changelog of thirty entries, the files of two architectures, a list over the bound, and a package file Quader could
  // not read (its reason to whoever reads the configuration).
  { id: 'package-version-deb-docs', path: `${ver(O, docsDeb, docsDeb.version)}?tab=details`, kinds: all, de: true, expected: debRelationLookups },
  { id: 'package-version-deb-changelog', path: `${ver(O, docsDeb, docsDeb.version)}?tab=changelog`, kinds: ['plain'], de: true, expected: debRelationLookups },
  // A -dev package whose documentation directory links to the agent's: its tab Changelog links the agent's page (R-DEB-039). It has no
  // maintainer script: its Details say "none" (R-DEB-3980).
  { id: 'package-version-deb-doclink', path: `${ver(O, docLinkedDeb, docLinkedDeb.version)}?tab=changelog`, kinds: ['plain'], de: true, expected: debRelationLookups },
  { id: 'package-version-deb-files', path: `${ver(O, docsDeb, docsDeb.version)}?tab=files`, kinds: ['plain'], de: true, expected: debRelationLookups },
  { id: 'package-version-deb-many-files', path: `${ver(O, manyFilesDeb, manyFilesDeb.version)}?tab=files`, kinds: ['plain'], expected: debRelationLookups },
  { id: 'package-version-deb-refused', path: `${ver(O, brokenDeb, brokenDeb.version)}?tab=changelog`, kinds: all, walk: debRefused, de: true, expected: debRelationLookups },
  // In German as the plain user: the strip of the most tabs with the longest labels of every format's version page, the one strip of
  // in-place tabs they share (Q-UI-1090: 13 px wider than its place at 1,024 px before its tabs stood closer).
  { id: 'package-version-ansible', path: ver(O, { format: 'ansible', name: collectionName }, ansiblePackage.versions[1]), kinds: all, de: ['plain'] },
  // A collection's version refused for want of a signature (R-SIG-074, Q-ANS-145): Add signature for a publisher, none for a reader.
  {
    id: 'package-version-ansible-signature-add',
    path: `${ver(O, { format: 'ansible', name: collectionName }, ansiblePackage.versions[1])}?tab=files`,
    kinds: ['plain', 'power'],
    walk: signatureAddWalk,
    notices: [{ match: /./, why: 'the refusal of a signature of other content, which the walk answers in the browser (R-SIG-031, R-UI-216)' }],
    expected: [{ match: /^POST \/api\/v1\/projects\/[^/]+\/repositories\/[^/]+\/ansible\/collections\/[^/]+\/versions\/[^/]+\/signatures answered 422$/, why: 'the refusal the walk answers' }],
    de: true,
  },
  // The same version refused by a gated virtual repository only (Q-ANS-145): Add signature at its gate in the tab Signatures.
  {
    id: 'package-version-ansible-signature-add-virtual',
    path: `${ver(O, { format: 'ansible', name: collectionName }, ansiblePackage.versions[1])}?tab=signatures`,
    kinds: ['plain', 'power'],
    walk: signatureAddVirtualWalk,
    de: true,
  },
  // The documentation of a module as the documentation site shows it (R-ANS-048 to R-ANS-050): the contents, the options with their
  // anchors, the highlighted examples; an opened anchor below the page's head; a lookup's terms and its options' configuration.
  {
    id: 'ansible-doc-module',
    path: `${ver(O, { format: 'ansible', name: collectionName }, ansiblePackage.versions[1])}?doc=module/mount_volume`,
    kinds: ['plain'],
    de: true,
    tables: 'quader-ansible-doc-entry quader-data-table',
    walk: docEntry,
  },
  {
    id: 'ansible-doc-anchor',
    path: `${ver(O, { format: 'ansible', name: collectionName }, ansiblePackage.versions[1])}?doc=module/mount_volume#parameter-retry/backoff/seconds`,
    kinds: ['plain'],
    de: true,
    walk: docAnchor,
  },
  {
    id: 'ansible-doc-lookup',
    path: `${ver(O, { format: 'ansible', name: collectionName }, ansiblePackage.versions[1])}?doc=lookup/env_vars`,
    kinds: ['plain'],
    de: true,
    walk: docEntry,
  },
  {
    id: 'ansible-doc-callback',
    path: `${ver(O, { format: 'ansible', name: collectionName }, ansiblePackage.versions[1])}?doc=callback/timer`,
    kinds: ['plain'],
    walk: docEntry,
  },
  // A role's entry points with their tables (R-ANS-052), one opened at the anchor of a nested option; the changelog rendered from
  // changelog.yaml and a second collection's CHANGELOG.md (R-ANS-053). The module's page above holds the fragment's options (R-ANS-051).
  {
    id: 'ansible-doc-role',
    path: `${ver(O, { format: 'ansible', name: collectionName }, ansiblePackage.versions[1])}?doc=role/agent`,
    kinds: ['plain'],
    de: true,
    tables: 'quader-ansible-doc-entry quader-data-table',
    walk: docEntry,
  },
  // A role of a collection a remote read: the upstream's README, and the entry points of the cached archive (R-ANS-052).
  {
    id: 'ansible-doc-role-remote',
    path: `${ver(O, remoteCollection, remoteCollection.version)}?doc=role/agent`,
    kinds: ['plain'],
    de: true,
    tables: 'quader-ansible-doc-entry quader-data-table',
    walk: docEntry,
  },
  // A role of it whose argument specs could not be read: the note in the place of its options, its details opened, and its README.
  {
    id: 'ansible-doc-role-refused',
    path: `${ver(O, remoteCollection, remoteCollection.version)}?doc=role/broker`,
    kinds: ['plain'],
    de: true,
    walk: unreadNote,
  },
  {
    id: 'ansible-doc-role-anchor',
    path: `${ver(O, { format: 'ansible', name: collectionName }, ansiblePackage.versions[1])}?doc=role/agent#parameter-main--agent_tls/protocols`,
    kinds: ['plain'],
    de: true,
    walk: docAnchor,
  },
  {
    id: 'ansible-doc-changelog',
    path: `${ver(O, { format: 'ansible', name: collectionName }, ansiblePackage.versions[1])}?doc=file/changelog`,
    kinds: ['plain'],
    de: true,
    walk: docChangelog,
  },
  {
    id: 'ansible-doc-changelog-md',
    path: `${ver(O, { format: 'ansible', name: notesName }, ansibleNotesPackage.versions[0])}?doc=file/changelog`,
    kinds: ['plain'],
    de: true,
    walk: docChangelog,
  },
  // A version whose documentation is none, as a remote with the fetch off holds one: its README, then its changelog (R-UI-060).
  {
    id: 'ansible-doc-changelog-none',
    path: ver(O, { format: 'ansible', name: notesName }, ansibleNotesPackage.versions[0]),
    kinds: ['plain'],
    de: true,
    walk: docNoneChangelog,
  },
  // A version whose changelog another repository keeps than the one its documentation is of (R-UI-060).
  {
    id: 'ansible-doc-changelog-other',
    path: `${ver(O, { format: 'ansible', name: notesName }, ansibleNotesPackage.versions[0])}?tab=documentation`,
    kinds: ['plain'],
    de: true,
    walk: docChangelogOfAnother,
  },
  // A role a remote read (R-ANS-056, roles.ts): titled by its owner and name, its README first, the role's install command; its facts and
  // the name the rules see on Details; what its archive names there and in the facts line, its entry points on Documentation; its newest
  // version on the package's address and twenty versions in its table; a role the remote's rules block, and one whose archive names nothing.
  { id: 'package-version-ansible-role', path: ver(O, pipRole, pipRole.version), kinds: all, de: ['plain'] },
  { id: 'package-version-ansible-role-details', path: `${ver(O, pipRole, pipRole.version)}?tab=details`, kinds: ['plain'], de: ['plain'] },
  { id: 'package-version-ansible-role-doc', path: `${ver(O, pipRole, pipRole.version)}?tab=documentation`, kinds: ['plain'], de: true, walk: docEntry },
  { id: 'package-ansible-role', path: pkg(O, pipRole), kinds: ['plain'] },
  { id: 'package-ansible-role-versions', path: table(O, pipRole), kinds: ['plain'], tables: versionList },
  { id: 'package-version-ansible-role-blocked', path: ver(O, blockedRole, blockedRole.version), kinds: ['plain'], de: ['plain'] },
  { id: 'package-version-ansible-role-bare', path: ver(O, bareRole, bareRole.version), kinds: ['plain'], de: true },
  { id: 'search-results-roles', path: '/ui/search?q=geerlingguy&kind=package', kinds: ['plain'], de: true, tables: searchHits },
  // The folders and files of a repository on its page (R-UI-010 to R-UI-012, ADR-203): a folder with the Owner's operations, a
  // folder deep in a path of long names, a folder of more than a page, an empty folder, a file and a package format's raw files.
  { id: 'files-folder', path: `${P}/repositories/assets/files/releases/design-system/2.5.0`, kinds: all, de: ['admin'], walk: folderOperations },
  { id: 'files-deep', path: `${P}/repositories/assets/files/${deepFolder}`, kinds: all, de: ['admin'], walk: deepPath },
  { id: 'files-many', path: `${P}/repositories/assets/files/icons/material`, kinds: ['plain'], de: true, walk: manyEntries },
  { id: 'files-empty-folder', path: `${P}/repositories/assets/files/drafts`, kinds: all },
  { id: 'files-file', path: `${P}/repositories/assets/files/README.md`, kinds: all, de: ['admin'], walk: fileView },
  // A path of the address that no repository can hold (R-STOR-016, Q-UI-2410): the server's 400 invalid_path in the page's own sentence,
  // without Retry.
  {
    id: 'files-invalid-path',
    path: `${P}/repositories/assets/files/releases/a%5Cb.zip`,
    kinds: ['plain'],
    de: true,
    expected: [{ match: /^GET \/api\/v1\/projects\/[^/]+\/repositories\/assets\/items\?\S* answered 400$/, why: 'the refusal of the path, the state the screen renders' }],
    notices: [{ match: /./, why: 'the refusal of a path no repository can hold, the state the screen renders' }],
  },
  // The properties of a file, a folder and a version (storage.md R-STOR-020, Q-UI-1840, Q-UI-1841): the block in Details with a
  // collection's keys beside Ansible Galaxy's below ansible., its editor with a set's key taken, a folder's with the box for everything
  // below, a version's tab Details, and a version read through its virtual repository, read only and named by its member.
  {
    id: 'properties-file',
    path: `${O}/repositories/collections/files/${propertiesFile.path}`,
    kinds: admins,
    walk: fileProperties,
    states: overlays('editor'),
    de: true,
  },
  { id: 'properties-folder', path: `${P}/repositories/assets/files/${propertiesFolder.path}`, kinds: admins, walk: folderProperties, states: overlays('editor'), de: true },
  { id: 'properties-version', path: `${ver(O, { format: 'ansible', name: `${ansiblePackage.namespace}.${ansiblePackage.name}` }, ansiblePackage.versions[1])}?tab=details`, kinds: ['plain', 'admin'], walk: versionProperties, de: true },
  {
    id: 'properties-virtual',
    path: `${ver(P, npmPackage, propertiesTarball.version)}?tab=details`,
    kinds: admins,
    walk: virtualProperties,
    expected: [{ match: /^GET \/api\/v1\/projects\/web-frontend\/repositories\/npm-internal\/properties\?\S* answered 404$/, why: "a reader of the virtual repository alone, which the walk answers in the browser" }],
    de: true,
  },
  // Details stays open across a visit (Q-UI-319, Q-UI-967).
  { id: 'file-details-remembered', path: `${P}/repositories/assets/files/README.md`, kinds: ['power'], walk: detailsRemembered },
  // Who holds which permission on a file, in its Details (R-UI-010, Q-UI-1904): the policies' reader, a holder of manage, a plain reader.
  { id: 'files-file-effective', path: `${P}/repositories/assets/files/README.md`, kinds: all, walk: effectiveOpened, de: true },
  // A file of a disabled repository: no Download, no address, one sentence (Q-UI-965).
  { id: 'files-file-disabled', path: `${P}/repositories/assets/files/README.md`, kinds: all, walk: disabledFile },
  // A generic file's commands behind Download (R-GENERIC-017): the panel of the chevron with each client's tab, a file whose name a
  // shell would read as an option and a command, the type its name says, a deployed type that wins, a row's panel, a folder's upload.
  { id: 'files-file-commands', path: `${P}/repositories/assets/files/${genericNotes.folder}/${genericNotes.guessed}`, kinds: ['plain'], walk: fileCommands, de: true },
  {
    id: 'files-file-hostile',
    // Parentheses encoded as the app's own links write them: the router reads a bare one as an outlet.
    path: `${P}/repositories/assets/files/${genericNotes.folder}/${encodeURIComponent(genericNotes.hostile).replace(/\(/g, '%28').replace(/\)/g, '%29')}`,
    kinds: ['plain'],
    walk: fileCommands,
  },
  { id: 'files-file-deployed-type', path: `${P}/repositories/assets/files/${genericNotes.folder}/${genericNotes.deployed}`, kinds: ['plain'] },
  // Share by link (R-UI-278, file-links.ts): a file's page with its links in every state, the caller's and others', the caller's shown again and one created; the act
  // at the end of a file's row and of a version's file in npm, NuGet, Ansible and Debian; a plain user's page, which has none. A file with
  // more links than a page of the list: its first page, the page's end, then every link after Load more.
  { id: 'files-share-link-many', path: manyLinksPage, kinds: ['power'], walk: manyLinks, de: true, only: narrowAndWide },
  // Every link of a repository on its page (Q-UI-104530): in the settings, and under the facts of who may deploy but not read them.
  { id: 'repository-shared-links', path: `${P}/repositories/assets/settings`, kinds: ['power'], walk: repositoryLinks, de: true },
  { id: 'repository-consumer-shared-links', path: `${O}/repositories/downloads/settings`, kinds: ['power'], walk: consumerLinks, answers: answerConsumerLinks, de: true, only: narrowAndWide },
  { id: 'files-share-link', path: linkedFilePage, kinds: owners, walk: shareByLink, de: ['power'] },
  { id: 'files-share-link-plain', path: linkedFilePage, kinds: ['plain'] },
  { id: 'files-share-link-row', path: `${P}/repositories/assets/files/${linkedFile.folder}`, kinds: owners, walk: shareFromRow },
  { id: 'package-version-npm-share-link', path: `${ver(P, npmPackage, '1.1.0')}?tab=files`, kinds: owners, walk: shareFromRow, de: ['power'] },
  { id: 'package-version-nuget-share-link', path: `${ver(O, nugetPackage, nugetPackage.versions[1])}?tab=files`, kinds: admins, walk: shareFromRow },
  {
    id: 'package-version-ansible-share-link',
    path: `${ver(O, { format: 'ansible', name: collectionName }, ansiblePackage.versions[1])}?tab=files`,
    kinds: admins,
    walk: shareFromRow,
  },
  { id: 'package-version-deb-share-link', path: `${ver(O, debPackage, debPackage.versions[1])}?tab=files`, kinds: admins, walk: shareFromRow, expected: debRelationLookups },
  { id: 'files-row-commands', path: `${P}/repositories/assets/files/${genericNotes.folder}`, kinds: ['plain'], walk: rowFileCommands, de: true },
  { id: 'files-folder-upload', path: `${P}/repositories/assets/files/${genericNotes.folder}`, kinds: ['power'], walk: folderUpload, de: true },
  { id: 'files-file-long', path: `${P}/repositories/assets/files/${deepFolder}/sprite-with-every-icon-of-the-design-system-for-the-customer-portal.svg`, kinds: ['plain'] },
  { id: 'files-npm', path: `${P}/repositories/npm-internal/files/@acme/ui-kit/-`, kinds: all },
  // An npm version's file with its Download and its acts, in German too: the longest labels of the row (FU-7's leftover).
  { id: 'files-file-claimed', path: `${P}/repositories/${cachedSources.npmCache}/files/${cachedNpm.name}/-/${cachedNpm.name}-${cachedNpm.version}.tgz`, kinds: ['power'], walk: claimedFile, only: narrowAndWide, de: true },
  { id: 'files-npm-file', path: `${P}/repositories/npm-internal/files/@acme/ui-kit/-/ui-kit-1.1.0.tgz`, kinds: owners, de: true },
  // The files whose names are hashes, by what a person knows (R-UI-283, Q-UI-158560, hash-files.ts): an image's manifests and parts, a
  // model's commits. An Ollama repository's show the same words.
  { id: 'files-oci', path: `${P}/repositories/images/files`, kinds: ['plain'], walk: ociFilesWalk, de: true },
  { id: 'files-huggingface', path: `${O}/repositories/${hfModel.key}/files/models/${model.id}`, kinds: ['plain'], walk: huggingFaceFilesWalk, de: true },
  // A file of a system repository (R-UI-193): what only an administrator reaches.
  {
    id: 'files-system',
    path: `/ui/projects/upstream/repositories/clamav/files/${systemFile}`,
    kinds: admins,
    walk: systemFileView,
    expected: [
      {
        match: /^GET \/api\/v1\/projects\/upstream\/repositories\/clamav\/items\?path=\S+ answered 404$/,
        why: 'the profile stores no signature database: the first load reads the file before the walk routes its answer',
      },
    ],
  },
  // The malware scan's fact of a file and a version (R-MAL-024): what a plain user meets; the same for every kind.
  {
    id: 'files-malware',
    path: `${P}/repositories/assets/files/${quarantine}/customer-portal-installer-with-a-long-name-for-the-windows-build-agents.exe`,
    kinds: ['plain'],
    walk: malwareFiles,
    de: true,
  },
  // The malware mark at every place that lists or shows an artifact (R-UI-255), with its details opened by a tap or the keyboard
  // (R-UI-256): a project's packages, a repository's, a package's versions and an image's tags, a version's header, files and image parts,
  // a remote's index with a platform it never fetched, a folder with every state, a file's page.
  { id: 'malware-marks-packages', path: `${P}/packages?q=acme`, kinds: ['plain'], walk: markedList('[data-state="malware"]'), de: true, tables: packageList, pairs: packageList },
  { id: 'packages-malware-mark', path: `${O}/packages`, kinds: ['plain'], walk: markedNewest, de: true },
  { id: 'malware-marks-repository', path: `${P}/repositories/${malwarePackage.repo}`, kinds: ['plain'], walk: markedList('[data-state="malware"]'), de: true },
  { id: 'malware-marks-versions', path: table(P, malwarePackage), kinds: ['plain'], walk: markedList('[data-age="current"]'), de: true, tables: versionList, pairs: versionList },
  { id: 'malware-marks-image-tags', path: pkg(P, ociPackage), kinds: ['plain'], walk: markedList(), de: true },
  { id: 'malware-marks-version', path: ver(P, malwarePackage, '2.2.0'), kinds: ['plain'], walk: markedVersion, de: true },
  { id: 'malware-marks-image', path: ver(P, { format: 'oci', name: factsImages.index }, factsImages.tags[0]), kinds: ['plain'], walk: markedVersion, de: true },
  // The image's mark with its Technical details opened: the deciding part, a layer known by its digest alone, is named by nothing (R-UI-283).
  { id: 'malware-marks-image-technical', path: ver(P, { format: 'oci', name: factsImages.index }, factsImages.tags[0]), kinds: ['plain'], walk: markedTechnical, de: true },
  {
    id: 'malware-marks-image-partial',
    path: ver(O, { format: 'oci', name: remoteImage.name }, remoteImage.partial),
    kinds: ['plain'],
    walk: markedVersion,
    de: true,
  },
  { id: 'malware-marks-folder', path: `${P}/repositories/assets/files/${quarantine}`, kinds: ['plain'], walk: markedFolder, de: true },
  { id: 'malware-marks-file', path: `${P}/repositories/assets/files/${quarantine}/design-system-2.8.0.tar.gz`, kinds: ['plain'], walk: markedFile, de: true },
  // A model file's page (R-MAL-044): a find of the model check, a file it decided above ClamAV's limits, one ClamAV decided with the
  // model check's word beside it, and a training checkpoint's arguments whose details list the other imports (Q-MAL-148).
  { id: 'malware-marks-model-found', path: `${P}/repositories/assets/files/${quarantine}/${modelFiles.found}`, kinds: ['plain'], walk: markedFile, de: true },
  { id: 'malware-marks-model-large', path: `${P}/repositories/assets/files/${quarantine}/${modelFiles.large}`, kinds: ['plain'], walk: markedFile, de: true },
  { id: 'malware-marks-model-weights', path: `${P}/repositories/assets/files/${quarantine}/${modelFiles.weights}`, kinds: ['plain'], walk: markedFile },
  { id: 'malware-marks-model-training', path: `${P}/repositories/assets/files/${quarantine}/${modelFiles.training}`, kinds: ['plain'], walk: markedFile, de: true },
  { id: 'package-version-malware', path: `${ver(P, malwarePackage, '2.3.0')}?tab=files`, kinds: ['plain'], walk: malwareVersions, tables: 'quader-data-table.version-files' },
  // A version whose Go program passed the scan-size limit (Q-MAL-105, Q-MAL-106): the banner names the limit, the cell its value and,
  // unfolded, the scanner's own name of it and the member; in German too.
  {
    id: 'package-version-malware-limit',
    path: `${ver(P, malwarePackage, '2.4.0-rc.1')}?tab=files`,
    kinds: ['plain'],
    walk: malwareLimitVersion,
    tables: 'quader-data-table.version-files',
    de: true,
  },
  // A file whose malware scan waits, by why (Q-UI-1123): queued with its time, no scanner, no signatures.
  {
    id: 'package-version-malware-waiting',
    path: `${ver(P, malwarePackage, '2.3.0')}?tab=files`,
    kinds: ['plain'],
    walk: malwareWaiting,
    tables: 'quader-data-table.version-files',
    de: true,
  },
  // The signatures at a version, an image and a file (R-SIG-035, R-SIG-024, R-SIG-010): what a plain user meets; the same for every kind.
  {
    id: 'package-version-signatures',
    path: `${ver(P, manyVersionsPackage, signedVersions.public)}?tab=signatures`,
    kinds: ['plain'],
    walk: signatureVersions,
    de: true,
    states: { 'blocked-external': { widths: narrowAndWide } },
  },
  {
    id: 'package-version-signature-check-failed',
    path: `${ver(P, manyVersionsPackage, signedVersions.pending)}?tab=signatures`,
    kinds: ['plain'],
    walk: signatureCheckFailed,
    de: true,
  },
  { id: 'package-version-signatures-files', path: `${ver(P, manyVersionsPackage, signedVersions.public)}?tab=files`, kinds: ['plain'], tables: 'quader-data-table.version-files' },
  // One of the widest signature states in the files' table, **Signed** with "signer blocked" after it, beside the malware
  // scan's state and the download: the table keeps its form at 1,024 px (Q-UI-969, Q-UI-1002), and in German at 390 px the words
  // stay inside the cell (Q-UI-1076).
  {
    id: 'package-version-signatures-untrusted-files',
    path: `${ver(P, manyVersionsPackage, signedVersions.blocked)}?tab=files`,
    kinds: ['plain'],
    walk: untrustedFiles,
    tables: 'quader-data-table.version-files',
    de: true,
  },
  { id: 'package-version-signatures-oci', path: `${ver(P, ociPackage, signedImage.tag)}?tab=signatures`, kinds: ['plain'], de: true, walk: signatureImages },
  // A repository's gate at a version, an image and a file (R-SIG-074): what a plain user meets, and the release for an administrator.
  { id: 'package-version-signature-refused', path: `${ver(P, manyVersionsPackage, signedVersions.none)}?tab=files`, kinds: ['plain', 'admin'], de: ['admin'], walk: refusedVersionWalk },
  { id: 'package-version-signature-gate-oci', path: `${ver(P, ociPackage, signedImage.tag)}?tab=signatures`, kinds: ['plain'], walk: gateImage },
  // A refused image index names each platform's decision, and that a passing platform is still served by its digest (R-SIG-074), to
  // who is told the accepted anchors, a removed one among them.
  { id: 'package-version-signature-gate-oci-refused', path: `${ver(P, ociPackage, signedImage.tag)}?tab=signatures`, kinds: ['admin'], walk: gateImageRefused, de: true },
  { id: 'files-signature-refused', path: `${P}/repositories/${signedFile.repo}/files/${signedFile.folder}/${signedFile.name}`, kinds: ['plain', 'admin'], de: ['admin'], walk: refusedFileWalk },
  { id: 'files-signatures', path: `${P}/repositories/${signedFile.repo}/files/${signedFile.folder}/${signedFile.name}`, kinds: ['plain'], de: true, walk: signatureFile },
  { id: 'vulnerabilities', path: `${P}/vulnerabilities`, kinds: all, de: ['admin'], walk: filtersOpen(findingChips), tables: 'quader-vulnerability-report > quader-data-table' },
  // Stale and missing advisory data: the administrator's banners, the reader's closed section (Q-UI-966); the database for images by
  // its own name (Q-VULN-273).
  { id: 'vulnerabilities-stale', path: `${P}/vulnerabilities`, kinds: ['plain', 'admin'], walk: staleAdvisories, de: true },
  // A filter is a chip beside Filters; the list sorts by Detected at every width, at 390 px from the sort row above its stacked rows (Q-UI-391).
  { id: 'vulnerabilities-filtered', path: `${P}/vulnerabilities?severity=high`, kinds: admins, de: true, walk: sortByDetection, tables: 'quader-vulnerability-report > quader-data-table' },
  // The exploit probability (R-VULN-030, Q-UI-2141): the findings of at least 1 %, the highest first, with the chips of the filter and the
  // sort, the score a line of the severity cell, and the attribution of the source under the list.
  { id: 'vulnerabilities-epss', path: `${P}/vulnerabilities?epssFrom=0.01&sort=-epss`, kinds: admins, de: true, walk: epssFilter, tables: 'quader-vulnerability-report > quader-data-table' },
  { id: 'members', path: `${P}/members`, kinds: all, walk: memberRemoveAsked, states: overlays('remove-confirm') },
  // The security dashboard under Security audit (R-UI-158, R-UI-159): its title, the line of the scope, the counts, the trend, then
  // the list with its one search; the drawer with the projects; the chips; a text in the search; a finding opened from it.
  { id: 'security', path: '/ui/security', kinds: auditors, de: ['admin'], walk: filtersOpen(securityChips), tables: 'quader-vulnerability-report > quader-data-table' },
  { id: 'security-search', path: '/ui/security', kinds: ['auditor'], walk: searched('DEMO-2026-00001') },
  { id: 'security-project', path: `/ui/security?project=${mainProject}`, kinds: ['auditor'], tables: 'quader-vulnerability-report > quader-data-table' },
  // The findings of one repository, the filter Repository set by the address (R-UI-159).
  { id: 'security-repository', path: `/ui/security?repository=${mainProject}/npm-vendor`, kinds: ['auditor'], only: narrowAndWide, tables: 'quader-vulnerability-report > quader-data-table' },
  // The page Malware under Security audit (R-MAL-025, Q-UI-1005): what the auditor assesses and releases; an administrator sees the same.
  { id: 'security-malware', path: '/ui/security/malware', kinds: ['auditor'], walk: malwareFinds, tables: 'quader-malware-finds > quader-data-table', de: true },
  // The find of that Go program and its release (Q-UI-1206): the limit, the false alarm with the manual's page, the scanner's text.
  {
    id: 'security-malware-limit',
    path: '/ui/security/malware?q=MaxScanSize',
    kinds: ['auditor'],
    walk: malwareLimitFind,
    tables: 'quader-malware-finds > quader-data-table',
    de: true,
  },
  // The page Signatures under Security audit (R-SIG-038, Q-UI-1005): invalid signatures and blocked signers; an administrator sees the same.
  { id: 'security-signatures', path: '/ui/security/signatures', kinds: ['auditor'], de: true, walk: signatureFindings, tables: 'quader-signature-findings > quader-data-table', states: { external: { widths: narrowAndWide } } },
  // The refused downloads and the releases of the gates (R-SIG-074), with the release's dialog for both who triage.
  { id: 'security-signature-refusals', path: '/ui/security/signatures', kinds: auditors, walk: refusalsWalk, de: true },
  // Set up client of a repository (R-UI-120): every format and class of the seed, the long keys, and a public repository signed out.
  { id: 'setup-npm-local', path: `${P}/repositories/npm-internal/setup`, kinds: all, walk: setupVerify },
  // Opened on a host that serves no packages (endpoints.md Q-EP-64020): the clients' host, a read-only one, one that
  // takes no token a reader creates, none that can be named.
  { id: 'client-setup-elsewhere', path: `${P}/repositories/npm-internal/setup`, kinds: ['power'], walk: clientsElsewhere('setup-host', ['host', 'read-only', 'no-token', 'nowhere']), de: true },
  { id: 'setup-npm-remote', path: `${P}/repositories/npmjs/setup`, kinds: all },
  { id: 'setup-npm-virtual', path: `${P}/repositories/npm/setup`, kinds: all, walk: setupWalk, de: true },
  // The snippets of a Bastion (R-BAS-007, R-UI-121, R-UI-123): no Publish step, the banner, no explanation. The seed's registration is
  // offered under Install from to who may read the registrations; the others get the Bastion the address names.
  { id: 'setup-npm-bastion', path: `${P}/repositories/npm/setup?bastion=${seededBastion.name}`, kinds: all, de: true },
  { id: 'setup-long-key', path: `${P}/repositories/${longNpmKey}/setup`, kinds: all },
  { id: 'setup-generic', path: `${P}/repositories/assets/setup`, kinds: all, walk: setupVerify },
  // wget's and PowerShell's setup, each with the line that signs it in and its download, check and upload (R-GENERIC-017).
  { id: 'setup-generic-wget', path: `${P}/repositories/assets/setup?client=wget`, kinds: ['power'] },
  { id: 'setup-generic-powershell', path: `${P}/repositories/assets/setup?client=powershell`, kinds: ['power'] },
  { id: 'setup-oci-local', path: `${P}/repositories/images/setup`, kinds: all, walk: setupVerify, de: true },
  // Install from chosen: the image repository distributed through dmz-berlin, its pull on the Bastion's host (Q-UI-1656).
  { id: 'setup-oci-bastion', path: `${P}/repositories/images/setup?client=docker&bastion=${seededBastion.name}`, kinds: all, de: true },
  { id: 'setup-oci-remote', path: `${O}/repositories/docker-hub-remote/setup`, kinds: all },
  // Helm's sign-in to the host, its pull and install by oci:// and its push, and its own sections of the guide opened (R-OCI-042).
  { id: 'setup-oci-chart', path: `${P}/repositories/images/setup?client=helm`, kinds: ['power'], walk: explained, de: true },
  // The clients of models (R-OCI-050): Model Runner's sign-in to the host, its pull and its push of a GGUF; kit's pull and unpack.
  { id: 'setup-oci-model-runner', path: `${P}/repositories/images/setup?client=docker-model`, kinds: ['power'], de: true },
  { id: 'setup-oci-kit', path: `${P}/repositories/images/setup?client=kit`, kinds: ['power'] },
  { id: 'setup-oci-wkg', path: `${P}/repositories/images/setup?client=wkg`, kinds: ['power'], de: true },
  { id: 'setup-nuget', path: `${O}/repositories/nuget/setup`, kinds: all },
  // PowerShell and Chocolatey on the v2 feed (R-NUGET-048): a local repository read without signing in (PowerShellGet's fold), the
  // remote and the virtual one that need a credential.
  { id: 'setup-nuget-powershell-local', path: `${O}/repositories/nuget-internal/setup?client=powershell`, kinds: ['plain', 'anonymous'], expected: noSession, de: true },
  { id: 'setup-nuget-powershell-virtual', path: `${O}/repositories/nuget/setup?client=powershell`, kinds: ['plain'] },
  { id: 'setup-nuget-chocolatey-local', path: `${O}/repositories/nuget-internal/setup?client=chocolatey`, kinds: ['plain'], de: true },
  { id: 'setup-nuget-chocolatey-remote', path: `${O}/repositories/nuget-org/setup?client=chocolatey`, kinds: ['plain'] },
  { id: 'setup-nuget-chocolatey-virtual', path: `${O}/repositories/nuget/setup?client=chocolatey`, kinds: ['plain'] },
  { id: 'setup-deb', path: `${O}/repositories/${longDebKey}/setup`, kinds: all, walk: explained },
  { id: 'setup-ansible-local', path: `${O}/repositories/collections/setup`, kinds: ['anonymous', ...all], expected: noSession },
  { id: 'setup-ansible-remote', path: `${O}/repositories/galaxy/setup`, kinds: all },
  { id: 'setup-ansible-virtual', path: `${O}/repositories/ansible/setup`, kinds: all },
  // A Terraform repository bound to no host: the sentence of how one is bound, and the publish (R-TF-012); then as a bound host answers.
  { id: 'setup-terraform-local', path: `${O}/repositories/modules/setup`, kinds: all, de: true },
  { id: 'setup-terraform-bound', path: `${O}/repositories/modules/setup`, kinds: ['power'], walk: boundSetup, de: true },
  // The same where the host's endpoint does not offer the client's own login: no fold of it (formats/terraform.md Q-TF-35560).
  { id: 'setup-terraform-bound-without-login', path: `${O}/repositories/modules/setup`, kinds: ['power'], walk: boundSetupWithoutLogin, de: true },
  // A remote of the Terraform Registry: the network mirror and the credentials of its host, a provider by its origin address (R-TF-015).
  { id: 'setup-terraform-remote', path: `${O}/repositories/terraform-registry/setup`, kinds: ['power'], de: true },
  // A Hugging Face remote: the endpoint and the token in the environment of hf, huggingface_hub and llama.cpp (formats/huggingface.md R-HF-013).
  { id: 'setup-huggingface', path: `${O}/repositories/${hfModel.key}/setup`, kinds: ['power'], de: true },
  // A local and a virtual one (formats/huggingface.md R-HF-037): hf upload into it, and hf download, through the virtual too.
  { id: 'setup-huggingface-local', path: `${O}/repositories/${localModel.key}/setup`, kinds: ['power'], de: true },
  { id: 'setup-huggingface-virtual', path: `${O}/repositories/${localModel.virtual}/setup`, kinds: ['power'], de: true },
  // The client datasets in each class (formats/huggingface.md R-HF-050): load_dataset with a dataset of the Hub, and of acme with
  // push_to_hub where the repository takes uploads.
  { id: 'setup-huggingface-datasets', path: `${O}/repositories/${hfModel.key}/setup?client=datasets`, kinds: ['power'], de: true },
  { id: 'setup-huggingface-datasets-local', path: `${O}/repositories/${localModel.key}/setup?client=datasets`, kinds: ['power'], de: true },
  { id: 'setup-huggingface-datasets-virtual', path: `${O}/repositories/${localModel.virtual}/setup?client=datasets`, kinds: ['power'] },
  // An Ollama repository bound to no host: the value an administrator adds; then as a bound host answers, with its guide (R-OLL-019).
  { id: 'setup-pypi-local', path: `${O}/repositories/${pypiRepos.local}/setup`, kinds: ['plain', 'power'], de: true },
  { id: 'setup-pypi-remote', path: `${P}/repositories/${pypiRepos.cache}/setup`, kinds: ['power'] },
  // uv on the public local repository: the publish snippet sets the index's credential, which the configure snippet leaves out (R-PYPI-020).
  { id: 'setup-pypi-uv', path: `${O}/repositories/${pypiRepos.local}/setup?client=uv`, kinds: ['power'], de: true },
  // Helm (formats/helm.md R-HELM-020): helm repo add with the token on standard input, the install, and the upload by curl; the push
  // plugin's install and its upload; a remote's snippets without a publish.
  { id: 'setup-helm-local', path: `${O}/repositories/${helmRepos.local}/setup`, kinds: ['plain', 'power'], de: true },
  { id: 'setup-helm-push', path: `${O}/repositories/${helmRepos.local}/setup?client=helm-push`, kinds: ['power'], de: true },
  { id: 'setup-helm-remote', path: `${P}/repositories/${helmRepos.cache}/setup`, kinds: ['power'] },
  // Go (formats/go.md R-GO-018): the token in ~/.netrc, GOPROXY, GONOSUMDB with the prefixes of the repository's modules, the get, and the
  // publish by git archive and curl; a remote's snippets without GONOSUMDB and without a publish; the virtual's GONOSUMDB with the
  // prefix of its local member's modules, its publish to the deploy target, and its guide's section on the claim and the relay.
  { id: 'setup-go-local', path: `${O}/repositories/${goRepos.local}/setup`, kinds: ['plain', 'power'], de: true },
  { id: 'setup-go-remote', path: `${P}/repositories/${goRepos.cache}/setup`, kinds: ['power'] },
  { id: 'setup-go-virtual', path: `${O}/repositories/${goRepos.virtual}/setup`, kinds: ['power'], walk: explained, de: true },
  // Maven and Gradle (formats/maven.md R-MVN-020): settings.xml with the repository in a profile beside Maven Central and the server's
  // token, the dependency, distributionManagement for one who may deploy; the virtual's mirror of every repository and its guide; Gradle's.
  { id: 'setup-maven', path: `${O}/repositories/${mavenRepos.local}/setup`, kinds: ['plain', 'power'], de: true },
  { id: 'setup-maven-virtual', path: `${O}/repositories/${mavenRepos.virtual}/setup`, kinds: ['power'], walk: explained, de: true },
  { id: 'setup-maven-gradle', path: `${O}/repositories/${mavenRepos.virtual}/setup?client=gradle`, kinds: ['power'], de: true },
  // sbt (formats/maven.md R-MVN-030): the credentials file named in global.sbt, the virtual's repositories file with the override and
  // publishTo; the local's resolver in build.sbt beside Maven Central; each with its guide open, the troubleshooting rows of sbt among it.
  { id: 'setup-maven-sbt', path: `${O}/repositories/${mavenRepos.virtual}/setup?client=sbt`, kinds: ['power'], walk: explained, de: true },
  { id: 'setup-maven-sbt-local', path: `${O}/repositories/${mavenRepos.local}/setup?client=sbt`, kinds: ['power'], walk: explained, de: true },
  // Cargo (formats/cargo.md R-CARGO-022): the public local repository's registry in ~/.cargo/config.toml without a login, cargo add with
  // --registry, Cargo.toml's publish and the login before cargo publish for one who may publish; the public remote of crates.io that
  // replaces Cargo's default registry; the internal virtual's replacement, the token on cargo login's standard input, its publish to the
  // deploy target, and its guide.
  { id: 'setup-cargo-local', path: `${O}/repositories/${cargoRepos.local}/setup`, kinds: ['plain', 'power'], de: true },
  { id: 'setup-cargo-remote', path: `${O}/repositories/${cargoRepos.remote}/setup`, kinds: ['power'], de: true },
  { id: 'setup-cargo-virtual', path: `${O}/repositories/${cargoRepos.virtual}/setup`, kinds: ['power'], walk: explained, de: true },
  // Composer (formats/composer.md R-COMPOSER-024): the public local repository added to composer.json without a token, composer require and,
  // for one who may publish, composer archive and curl's upload; the public remote of Packagist that switches packagist.org off; the
  // internal virtual's, whose password Composer asks for, its upload to the deploy target, and its guide.
  { id: 'setup-composer-local', path: `${O}/repositories/${composerRepos.local}/setup`, kinds: ['plain', 'power'], de: true },
  { id: 'setup-composer-remote', path: `${O}/repositories/${composerRepos.remote}/setup`, kinds: ['power'] },
  { id: 'setup-composer-virtual', path: `${O}/repositories/${composerRepos.virtual}/setup`, kinds: ['power'], walk: explained, de: true },
  // RubyGems (formats/rubygems.md R-GEMS-023): the public local repository as a Gemfile's scoped source without a token, bundle add with
  // --source and, for one who may push, the gemspec's allowed_push_host and gem push; the remote of rubygems.org in the Gemfile and as
  // Bundler's mirror, with the token by host; the internal virtual's mirror and token, its push to the deploy target, and its guide; gem's
  // sources of the same virtual, rubygems.org removed.
  { id: 'setup-rubygems-local', path: `${O}/repositories/${rubygemsRepos.local}/setup`, kinds: ['plain', 'power'], de: true },
  { id: 'setup-rubygems-remote', path: `${O}/repositories/${rubygemsRepos.remote}/setup`, kinds: ['power'], de: true },
  { id: 'setup-rubygems-virtual', path: `${O}/repositories/${rubygemsRepos.virtual}/setup`, kinds: ['power'], walk: explained, de: true },
  { id: 'setup-rubygems-gem', path: `${O}/repositories/${rubygemsRepos.virtual}/setup?client=gem`, kinds: ['power'], de: true },
  // Dart and Flutter (formats/pub.md R-PUB-025): the public local repository as the host of one dependency and, for one who may publish,
  // publish_to, the token and dart pub publish; the remote of pub.dev by PUB_HOSTED_URL with the token; the internal virtual's, its publish
  // to the deploy target, and its guide; flutter's of the same virtual.
  { id: 'setup-pub-local', path: `${O}/repositories/${pubRepos.local}/setup`, kinds: ['plain', 'power'], de: true },
  { id: 'setup-pub-remote', path: `${O}/repositories/${pubRepos.remote}/setup`, kinds: ['power'], de: true },
  { id: 'setup-pub-virtual', path: `${O}/repositories/${pubRepos.virtual}/setup`, kinds: ['power'], walk: explained, de: true },
  { id: 'setup-pub-flutter', path: `${O}/repositories/${pubRepos.virtual}/setup?client=flutter`, kinds: ['power'], de: true },
  // A Conan virtual's setup (formats/conan.md R-CONAN-025): the remote over ConanCenter's, the login, install and upload to its deploy target.
  // Set up client of a VS Code extension remote (formats/vsx.md R-VSX-024, R-VSX-005): the public remote with each editor and the guide; a
  // remote that is not public, whose level line is a warning.
  { id: 'setup-vsx-remote', path: `${O}/repositories/${vsxRepos.remote}/setup`, kinds: ['power'], walk: vsxSetupWalk, de: true },
  { id: 'setup-vsx-local', path: `${O}/repositories/${vsxRepos.local}/setup`, kinds: ['power'], walk: vsxPublishSetupWalk, de: true },
  { id: 'setup-vsx-virtual', path: `${O}/repositories/${vsxRepos.virtual}/setup`, kinds: ['power'], walk: vsxPublishSetupWalk, de: true },
  { id: 'setup-vsx-private', path: `${O}/repositories/open-vsx/setup`, kinds: ['power'], de: true },
  { id: 'setup-conan-virtual', path: `${O}/repositories/${conanRepos.virtual}/setup`, kinds: ['power'], de: true },
  // A public Conan local, the remote's upstream (conan.ts): install without a login, the upload with one (formats/conan.md R-CONAN-025).
  { id: 'setup-conan-local', path: `${O}/repositories/${conanRepos.upstream}/setup`, kinds: ['power'], de: true },
  // Conda (formats/conda.md R-CONDA-021): the public local repository as conda's one channel without a token, the install and, for one who
  // may publish, curl's upload; the public remote of conda-forge; the internal virtual's ~/.netrc, its publish to the deploy target, and
  // its guide; pixi's manifest and mirror of the same virtual.
  { id: 'setup-conda-local', path: `${O}/repositories/${condaRepos.local}/setup`, kinds: ['plain', 'power'], de: true },
  { id: 'setup-conda-remote', path: `${O}/repositories/${condaRepos.remote}/setup`, kinds: ['power'], de: true },
  { id: 'setup-conda-virtual', path: `${O}/repositories/${condaRepos.virtual}/setup`, kinds: ['power'], walk: explained, de: true },
  { id: 'setup-conda-pixi', path: `${O}/repositories/${condaRepos.virtual}/setup?client=pixi`, kinds: ['power'], de: true },
  // CRAN (formats/cran.md R-CRAN-023): the public local repository named CRAN without a token, remotes' install and, for one who may
  // upload, curl's upload with the netrc line first; the internal virtual's ~/.netrc, ~/.Rprofile and its upload to the deploy target, and
  // its guide; pak's address with the user and its three options.
  { id: 'setup-cran-local', path: `${O}/repositories/${cranRepos.local}/setup`, kinds: ['plain'], de: true },
  // Hex (formats/hex.md R-HEX-022): Mix's hexpm set to the public local repository with its key file and --no-oauth-exchange, and for one
  // who may publish mix hex.publish; the remote of hex.pm; the internal virtual with the token in HEX_REPOS_KEY and its guide; rebar3's
  // global configuration with the virtual's primary key in its text.
  { id: 'setup-hex-local', path: `${O}/repositories/${hexRepos.local}/setup`, kinds: ['plain', 'power'], de: true },
  { id: 'setup-hex-remote', path: `${O}/repositories/${hexRepos.remote}/setup`, kinds: ['power'], de: true },
  { id: 'setup-hex-virtual', path: `${O}/repositories/${hexRepos.virtual}/setup`, kinds: ['power'], walk: explained, de: true },
  { id: 'setup-hex-rebar3', path: `${O}/repositories/${hexRepos.virtual}/setup?client=rebar3`, kinds: ['power'], de: true },
  { id: 'setup-cran-virtual', path: `${O}/repositories/${cranRepos.virtual}/setup`, kinds: ['power'], walk: explained, de: true },
  { id: 'setup-cran-pak', path: `${O}/repositories/${cranRepos.virtual}/setup?client=pak`, kinds: ['power'], de: true },
  // The setup of apk (formats/alpine.md R-APK-021): Alpine's key and repository line for a local one, the rewrite of Alpine's mirror for
  // a remote and a virtual one, and OpenWrt's list file for the virtual one.
  { id: 'setup-apk-local', path: `${O}/repositories/${apkRepos.local}/setup`, kinds: ['plain', 'power'], walk: explained, de: true },
  { id: 'setup-apk-remote', path: `${O}/repositories/${apkRepos.alpine}/setup`, kinds: ['power'] },
  { id: 'setup-apk-virtual', path: `${O}/repositories/${apkRepos.virtual}/setup`, kinds: ['power'], walk: explained },
  { id: 'setup-apk-openwrt', path: `${O}/repositories/${apkRepos.virtual}/setup?client=apk-openwrt`, kinds: ['power'], de: true },
  { id: 'setup-ollama-local', path: `${O}/repositories/${ollamaRepos.local}/setup`, kinds: ['power'], walk: ollamaSetup, de: true },
  { id: 'setup-ollama-remote', path: `${O}/repositories/${ollamaRepos.remote}/setup`, kinds: ['plain'], de: true },
  // The virtual repository over both: the local snippets by its bound host and the network mirror for the registry's providers (R-TF-020).
  { id: 'setup-terraform-virtual', path: `${O}/repositories/terraform/setup`, kinds: ['power'], de: true },
  // The top bar's search ends on a page of the main area, never in the admin area (Q-UI-390); the field shows the text.
  { id: 'search', path: '/ui/search?q=npm', kinds: all },
  // The registries of upstream and its two system repositories, each of these with the badge System (R-UI-193, Q-UI-902).
  { id: 'search-system', path: '/ui/search?q=upstream', kinds: admins },
  { id: 'search-field-system', path: '/ui/projects', kinds: admins, de: true, walk: systemSuggestions },
  { id: 'search-none', path: '/ui/search?q=no-such-repository', kinds: ['admin'] },
  // Guides (R-UI-124): the formats as tiles, the repositories of a format, the guide of a class without a repository.
  { id: 'guides', path: '/ui/guides', kinds: ['anonymous', ...all], expected: noSession },
  // A format's repositories in the repository list's columns and compact cards (R-UI-292), a table from 1,024 px in German too, where
  // **Sichtbarkeit** breaks at its soft hyphen (Q-UI-2583).
  { id: 'guides-format', path: '/ui/guides/npm', kinds: all, de: ['plain'], tables: 'quader-data-table' },
  // The trail names the format as people read it: Guides / OCI (Docker), not its key (Q-UI-553).
  { id: 'guides-format-oci', path: '/ui/guides/oci', kinds: ['plain'] },
  // ClamAV's definitions: upstream/clamav answers freshclam while the seed's switch is on, so it is listed with Set up client (Q-UI-908).
  { id: 'guides-format-clamav', path: '/ui/guides/clamav', kinds: ['plain', 'admin'] },
  { id: 'guides-format-vsx', path: '/ui/guides/vsx', kinds: ['plain'], de: true },
  { id: 'guides-format-anonymous', path: '/ui/guides/ansible', kinds: ['anonymous'], expected: noSession },
  { id: 'guides-class', path: '/ui/guides/npm/local', kinds: ['plain', 'power'], walk: explained },
  // The same on a host that serves no packages (endpoints.md Q-EP-64020).
  { id: 'guide-elsewhere', path: '/ui/guides/npm/local', kinds: ['plain'], walk: clientsElsewhere('setup-host', ['host', 'nowhere']), de: true },
  { id: 'guide-elsewhere-visitor', path: '/ui/guides/npm/local', kinds: ['anonymous'], walk: clientsElsewhere('setup-host', ['nowhere']), expected: noSession, de: true },
  // The guide of a class whose members are of every format: a generic virtual repository (R-GENERIC-010).
  { id: 'guides-class-generic-virtual', path: '/ui/guides/generic/virtual', kinds: ['plain'], walk: explained },
  // The guide of a class whose snippets are XML files: the address reads <project>/<repository> as written, one mark (Q-UI-2182).
  { id: 'guides-class-maven', path: '/ui/guides/maven/local', kinds: ['plain'], de: true },
  // Cargo's guide of a virtual repository (formats/cargo.md R-CARGO-022): the replacement of crates.io, the token's providers and CI's lines.
  { id: 'guides-class-cargo', path: '/ui/guides/cargo/virtual', kinds: ['plain'], de: true },
  // Composer's guide of a virtual repository (formats/composer.md R-COMPOSER-024): composer.json's repository, Composer's prompt and auth.json,
  // COMPOSER_AUTH in CI, the upload from a tag and the troubleshooting rows.
  { id: 'guides-class-composer', path: '/ui/guides/composer/virtual', kinds: ['plain'], de: true },
  // RubyGems' guide of a virtual repository (formats/rubygems.md R-GEMS-023): the source or the mirror of rubygems.org, the token by host,
  // CI's lines, gem push with allowed_push_host.
  { id: 'guides-class-rubygems', path: '/ui/guides/rubygems/virtual', kinds: ['plain'], walk: explained, de: true },
  // pub's guide of a local repository (formats/pub.md R-PUB-025): the hosted form, the token by a variable's name, CI's lines, publish_to.
  { id: 'guides-class-pub', path: '/ui/guides/pub/local', kinds: ['plain'], walk: explained, de: true },
  // Conda's guide of a local repository (formats/conda.md R-CONDA-021): one channel for conda, mamba and pixi, the token in ~/.netrc.
  { id: 'guides-class-conda', path: '/ui/guides/conda/local', kinds: ['plain'], de: true },
  // The documentation site (R-UI-050, Q-UI-1671), which the backend serves under /docs/ in a tab of its own and which is the same for
  // every reader: its home page, a long page with tables, a section's index and the page of an address it does not have.
  { id: 'docs-home', path: '/docs/', kinds: ['plain'] },
  { id: 'docs-page', path: '/docs/administer/repositories', kinds: ['plain'] },
  { id: 'docs-section', path: '/docs/operate/', kinds: ['plain'] },
  { id: 'docs-not-found', path: '/docs/no/such/page', kinds: ['plain'] },
  // A page with every illustration (R-UI-276): its diagram, its screenshot, its tables, alerts and availability boxes, then the
  // diagram and the screenshot each large in the lightbox.
  { id: 'docs-illustrated', path: '/docs/security/remote-curation', kinds: ['plain'], walk: docsLightbox },
  // A page of the generated reference (Q-UI-1681): its groups closed under their headings, the first one open with its wide table.
  { id: 'docs-reference', path: '/docs/reference/configuration', kinds: ['plain'], walk: docsReferenceGroupOpen },
  // The header's search (Q-UI-1675) open with its results for "token": titles, headings and text, the matches in bold.
  { id: 'docs-search', path: '/docs/', kinds: ['plain'], walk: docsSearch },
  // The user settings (R-UI-029): a page per entry of their side bar.
  { id: 'profile', path: '/ui/user-settings/profile', kinds: all, de: true },
  // The avatar (R-UI-051, avatar.ts): the card with a picture, and the crop dialog with a photo (R-UI-301).
  { id: 'profile-avatar', path: '/ui/user-settings/profile', kinds: ['plain'], walk: avatarCrop, de: true, states: { avatar: { widths: narrowAndWide } } },
  // Where a load stands (R-UI-252, loading.ts): the first screen while the session is read, the Profile page's first load, and its load
  // below the error of a 503, each measured by the check loading-place.
  { id: 'page-loads', path: '/ui/user-settings/profile', kinds: ['plain'], walk: pageLoadWalk, expected: pageLoadExpected, notices: pageLoadNotices, de: true },
  { id: 'profile-tokens', path: '/ui/user-settings/tokens', kinds: all },
  // The user's Ollama keys (R-UI-284, ollama.ts): the power user's two and a revoked one, the form refusing an RSA key; the plain user
  // holds none.
  { id: 'profile-ollama-keys', path: '/ui/user-settings/ollama-keys', kinds: ['power'], walk: ollamaKeysPage, de: true },
  { id: 'profile-ollama-keys-empty', path: '/ui/user-settings/ollama-keys', kinds: ['plain'], de: true },
  // The plain user holds a token (setup.ts): its revoke-all, last on the page behind Advanced.
  { id: 'profile-tokens-advanced', path: '/ui/user-settings/tokens', kinds: ['plain'], de: true, walk: advancedOpen },
  // A token that reads the Debian repository by package: beside its value, the warning that APT, dnf and apk get no index through it
  // (R-AUTHZ-045, renders/states.ts indexWarningToken).
  { id: 'profile-tokens-index-warning', path: '/ui/user-settings/tokens', kinds: ['power'], walk: indexWarningToken, de: true, only: narrowAndWide },
  // A tooltip open over the token's Rotate (Q-UI-1065): the one screen that shows the bubble.
  { id: 'profile-tokens-tooltip', path: '/ui/user-settings/tokens', kinds: ['plain'], walk: tooltipOpen, de: true },
  // The mode, the language, the time format and the shortcuts (R-UI-029, R-API-021).
  { id: 'profile-preferences', path: '/ui/user-settings/preferences', kinds: all, de: true },
  { id: 'profile-sessions', path: '/ui/user-settings/sessions', kinds: all, de: true },
  // Connected accounts at CI providers (R-UI-280): none, one and three accounts with the Disconnect and the paste dialogs, the outcome of
  // a connect; every state at every width and in both schemes, as the package's brief asks.
  { id: 'ci-accounts-none', path: '/ui/user-settings/connected-accounts', kinds: ['power'], walk: accountsNone, de: true },
  { id: 'ci-accounts-one', path: '/ui/user-settings/connected-accounts', kinds: ['power'], walk: accountsOne, de: true },
  { id: 'ci-accounts-three', path: '/ui/user-settings/connected-accounts', kinds: ['power'], walk: accountsThree, de: true },
  { id: 'ci-accounts-outcome', path: '/ui/user-settings/connected-accounts', kinds: ['power'], walk: accountsOutcome, de: true },
  // A user's own usage and limits (R-UI-185).
  { id: 'profile-usage', path: '/ui/user-settings/usage', kinds: all, de: ['admin'], walk: usageDetailWalk },
  { id: 'not-found', path: '/ui/no-such-page', kinds: all },

  // What an Owner of the project maintains, and the settings a reader is offered in the list.
  // The settings page of each class, standard sections open and every detail opened in a second picture (R-UI-087).
  { id: 'repository-settings-npm-local', path: `${P}/repositories/npm-internal/settings`, kinds: all, walk: allSections },
  { id: 'repository-settings-npm-remote', path: `${P}/repositories/npmjs/settings`, kinds: all, walk: remoteSections, de: admins },
  { id: 'repository-settings-npm-remote-mtls', path: `${P}/repositories/npmjs/settings`, kinds: admins, walk: remoteCertificate, de: true },
  {
    id: 'repository-settings-npm-mirror-unbounded',
    path: `${P}/repositories/npmjs/settings`,
    kinds: owners,
    walk: mirrorUnbounded,
  },
  // A mirror's pass stopped by the project's storage quota and by the capacity guard (R-REPO-052, storage.md R-STOR-029).
  { id: 'repository-settings-npm-mirror-storage-bound', path: `${P}/repositories/npmjs/settings`, kinds: ['admin'], walk: mirrorStorageBound, de: true },
  // A mirror's failed packages, each saying why (R-REPO-086, R-UI-299): in the settings and in the consumer view of a holder of manage.
  { id: 'mirror-failures', path: `${P}/repositories/npmjs/settings`, kinds: ['admin', 'plain'], walk: mirrorFailures, de: true },
  // The versions a mirror left out, each with the reason (R-REPO-056, Q-REPO-69110).
  { id: 'mirror-skipped', path: `${O}/repositories/${remoteCache.key}/settings`, kinds: ['admin'], walk: mirrorSkipped, de: true },
  // The section Delivery opened by the tab Upstream's Change (R-CUR-018): the mode, the examination's switch and its days; the
  // remote guidedtraffic delivers only what is allowed.
  { id: 'repository-settings-npm-delivery', path: `${P}/repositories/npmjs/settings#delivery`, kinds: owners },
  { id: 'repository-settings-oci-delivery', path: `${O}/repositories/guidedtraffic/settings#delivery`, kinds: admins },
  // The section Kept in sync of a remote (R-CUR-027): the interval, the pause and the byte bound; editable for who may write the
  // configuration, read-only for the plain user.
  { id: 'repository-settings-npm-syncs', path: `${P}/repositories/npmjs/settings#syncs`, kinds: all, de: true },
  { id: 'repository-settings-npm-virtual', path: `${P}/repositories/npm/settings`, kinds: all, walk: allSections, de: true },
  // A virtual member and the effective order through it (R-REPO-018, Q-UI-2101): npm-team in the members, npm-internal reached through it;
  // a virtual repository that contains npm is not offered.
  { id: 'repository-settings-npm-nested', path: `${P}/repositories/npm/settings`, kinds: admins, walk: nestedMembers, de: true },
  // Explain a path (R-UI-022, Q-UI-2409): the search refused as naming nothing a member stores, without Retry; a package explained.
  {
    id: 'repository-settings-npm-explain',
    path: `${P}/repositories/npm/settings`,
    kinds: admins,
    walk: explainPath,
    de: true,
    expected: [{ match: /^GET \/api\/v1\/projects\/[^/]+\/repositories\/npm\/resolution\?\S* answered 422$/, why: 'the refusal of the search, the state the walk renders' }],
    notices: [{ match: /./, why: 'the refusal of a path that names nothing a member stores, the state the walk renders' }],
  },
  { id: 'repository-settings-generic', path: `${P}/repositories/assets/settings`, kinds: owners, walk: allSections },
  { id: 'repository-settings-generic-advanced', path: `${P}/repositories/assets/settings`, kinds: admins, de: true, walk: advancedOpen },
  // Delete cache of a disabled remote under Advanced (Q-REPO-505): its figure, the question and the job in the button's place.
  { id: 'repository-settings-remote-cache', path: `${P}/repositories/npmjs/settings`, kinds: owners, de: true, walk: deleteRemoteCache },
  // The same for a member whom a policy gives delete and who may not read the settings: Advanced with Delete cache alone (Q-REPO-505).
  { id: 'repository-settings-remote-cache-alone', path: `${P}/repositories/npmjs/settings`, kinds: ['plain'], de: true, walk: deleteRemoteCacheAlone },
  // A well-known registry that is off: its settings offer Delete cache alone under Advanced to whom the server admits (Q-REPO-505).
  { id: 'repository-settings-remote-cache-wellknown', path: '/ui/projects/upstream/repositories/npmjs/settings', kinds: admins, de: true, walk: deleteRemoteCacheWellKnown },
  // The box Unlisted checked, under the level Public (R-GENERIC-018).
  { id: 'repository-settings-generic-unlisted', path: `${O}/repositories/${unlistedFiles.repo}/settings`, kinds: admins, de: true },
  { id: 'repository-settings-oci', path: `${P}/repositories/images/settings`, kinds: all, walk: allSections },
  { id: 'repository-new', path: `${P}/repositories/new`, kinds: owners, walk: chooser, de: ['power'] },
  // The form's address with a system-only format: no form, the sentence and its repository's link, the chooser (Q-UI-1201).
  { id: 'repository-new-system-only', path: `${P}/repositories/new/clamav`, kinds: ['power', 'admin'], de: ['admin'] },
  { id: 'policies', path: `${P}/policies`, kinds: owners },
  { id: 'policy-new', path: `${P}/policies/new`, kinds: owners },
  // A policy of the virtual repository alone is offered no patterns (Q-AUTHZ-452, renders/states.ts virtualOnlyPolicy).
  { id: 'policy-new-virtual-only', path: `${P}/policies/new`, kinds: ['power'], walk: virtualOnlyPolicy, de: true },
  // A package include over the Debian repository: the preview warns that APT, dnf and apk get no index (R-AUTHZ-045,
  // renders/states.ts indexWarningPolicy).
  { id: 'policy-index-warning', path: editorPaths.policy, kinds: ['power'], walk: indexWarningPolicy, de: true, only: narrowAndWide },
  { id: 'project-service-accounts', path: `${P}/service-accounts`, kinds: owners },
  { id: 'project-service-account', path: `${P}/service-accounts/${projectServiceAccount}`, kinds: owners, de: ['admin'], walk: technicalTokens },
  // The project's Owner as an external user issues no technical token and reads why (Q-AUTHZ-428, renders/external-owner.ts).
  { id: 'project-service-account-external', path: `${P}/service-accounts/${projectServiceAccount}`, kinds: ['power'], walk: externalTokens, de: true },
  // A repository's service account and the section of the repository's settings that lists them (R-UI-181).
  { id: 'repository-service-account', path: `${P}/repositories/npm-internal/service-accounts/${repositoryServiceAccount}`, kinds: owners, de: ['admin'], walk: technicalTokens },
  // The section Names (R-UI-087, Q-UI-1730): three claims and a reservation with the person search open, no manual claim, long ID
  // prefixes one of which applies in every virtual repository, and package ownership switched off with a reservation kept from before.
  { id: 'repository-settings-names', path: `${P}/repositories/${namesReserved.repo}/settings`, kinds: owners, walk: namesSearch, de: true },
  { id: 'repository-settings-names-none', path: `${P}/repositories/${namesNone.repo}/settings`, kinds: ['power'], walk: namesOpened, de: true },
  { id: 'repository-settings-names-long', path: `${O}/repositories/${namesLong.repo}/settings`, kinds: admins, walk: namesOpened, de: true },
  { id: 'repository-settings-names-off', path: `${P}/repositories/${namesOff.repo}/settings`, kinds: ['power'], walk: namesOpened, de: true },
  // The names a first publish claimed (Q-UI-143400): the newest in the section, the question of a removal, and the page of all of them.
  { id: 'repository-settings-names-automatic', path: `${P}/repositories/${namesNone.repo}/settings`, kinds: ['power'], walk: namesAutomatic, de: true },
  { id: 'repository-names-claimed', path: `${P}/repositories/${namesNone.repo}/names`, kinds: ['power'], walk: namesAll, de: true, tables: 'quader-data-table' },
  { id: 'repository-settings-service-accounts', path: `${P}/repositories/npm-internal/settings`, kinds: owners, de: ['admin'], walk: repositoryAccounts },
  // The issuers available to projects (R-CI-035): none as seeded, one, three, and the project's mapping suspended (renders/states.ts).
  { id: 'project-ci', path: `${P}/ci`, kinds: owners, walk: projectCiChoices },
  // A project's mapping editor without an issuer in the address: the issuer select and the policy picker (Q-UI-334).
  { id: 'project-ci-mapping-new', path: `${P}/ci/mappings/new`, kinds: owners },
  { id: 'project-settings', path: `${P}/settings`, kinds: owners, de: ['admin'], walk: visibilityOpen },
  // The download limits of a project and of a remote repository, and the project's usage (R-UI-180, R-UI-183, R-UI-184).
  // The main project has no maximum: its read answers 200 with `maximum` null (Q-API-356).
  { id: 'project-settings-limits', path: `${P}/settings`, kinds: owners, de: ['admin'], walk: limitsSectionOpen, tables: 'quader-limit-rules quader-data-table' },
  // The project's trust anchors (R-SIG-037): the Owner's form, a member's read, and the switch off.
  { id: 'project-settings-anchors', path: `${P}/settings`, kinds: [...owners, 'plain'], de: ['admin'], walk: projectAnchors, tables: 'quader-anchor-table > quader-data-table', states: { expired: { widths: narrowAndWide }, suspended: { widths: narrowAndWide } } },
  // The storage quotas (R-STOR-029): Size against a quota near it and over it, the administrator's section, a repository's own quota,
  // the line above a repository's content and an upload the quota refused.
  { id: 'project-settings-quota', path: `${P}/settings`, kinds: [...owners, 'plain'], walk: projectQuota, de: true },
  { id: 'project-settings-quota-reached', path: `/ui/projects/${longProject}/settings`, kinds: admins, walk: projectQuota, de: true },
  { id: 'repository-settings-quota', path: `${P}/repositories/npm-internal/settings`, kinds: owners, walk: repositoryQuota, de: true },
  { id: 'repository-quota-notice', path: `${P}/repositories/npm-internal`, kinds: all, walk: quotaNotice, de: true },
  { id: 'repository-quota-notice-project', path: `/ui/projects/${longProject}/repositories/signed-release-artifacts`, kinds: admins, de: true },
  { id: 'files-upload-quota', path: `${P}/repositories/assets/files`, kinds: ['power'], walk: quotaUpload, de: true, expected: [{ match: /^PUT \/api\/v1\/projects\/[^/]+\/repositories\/assets\/content\/.+ answered 507$/, why: 'the upload the walk answers with a reached storage quota' }] },
  { id: 'repository-settings-limits', path: `${P}/repositories/npmjs/settings`, kinds: owners, de: ['admin'], walk: limitsSectionOpen, tables: 'quader-limit-rules quader-data-table' },
  { id: 'project-usage', path: `${P}/usage`, kinds: owners, de: ['admin'], walk: usageWalk },
  // A project the reader may not see, with no repository it reads there (R-UI-003, Q-UI-1903): "Not found, or no access", never which.
  // A key nobody holds answers as one the reader may not see does (R-AUTHZ-016), so the state is the same for both.
  {
    id: 'project-no-access',
    path: '/ui/projects/payments-ledger/repositories',
    kinds: ['plain'],
    de: true,
    expected: [{ match: /^GET \/api\/v1\/projects\/payments-ledger answered 404$/, why: 'the project the page names is not one the reader sees' }],
  },
  { id: 'project-usage-repository', path: `${P}/usage?repository=npmjs`, kinds: owners, walk: limitsModes },
  { id: 'project-usage-caller', path: `${P}/usage/user/${kinds.power}`, kinds: owners, de: ['admin'], walk: usageDetailWalk },
  { id: 'repository-settings-restricted', path: `${P}/repositories/npm-internal/settings`, kinds: owners, walk: restrictedSettings },
  // The strict repository's section Malware scan (R-MAL-020): its Owner may not switch it off, an administrator may.
  {
    id: 'repository-settings-vulnerabilities',
    path: `${P}/repositories/npm-internal/settings#vulnerabilities`,
    kinds: owners,
    walk: vulnerabilitySection,
    expected: [{ match: /^PATCH \/api\/v1\/projects\/[^/]+\/repositories\/npm-internal answered 403$/, why: 'the weakening refusal the walk answers' }],
    de: true,
  },
  { id: 'repository-settings-malware', path: `${P}/repositories/${malwarePackage.repo}/settings`, kinds: owners, walk: malwareSection, de: true },
  // >>> download-links
  // The repository's section Download links (R-UI-201): the installation's switch off and on, and a format not every client of which checks.
  { id: 'repository-settings-links', path: `${P}/repositories/images/settings`, kinds: owners, walk: downloadLinksSection, de: true },
  // <<< download-links
  // The fetch of a remote's signatures (R-SIG-040): a project's remote, and Docker Hub of the project upstream, an administrator's.
  { id: 'repository-settings-signatures', path: `${P}/repositories/npmjs/settings`, kinds: owners, de: ['admin'], walk: signaturesSection },
  // The gate of a repository (R-SIG-074): off, the question before switching on, any anchor, chosen anchors with a removed one (read-only
  // for the Owner where loosening is not hers), the checks switched off. A Debian repository's section is in repository-settings-deb.
  {
    id: 'repository-settings-signature-gate',
    path: `${P}/repositories/${gateRepo}/settings`,
    kinds: owners,
    walk: gateSection,
    expected: [{ match: /^GET \/api\/v1\/projects\/[^/]+\/repositories\/assets\/signatures\/preview answered 409$/, why: 'the walk answers the preview as an installation whose signature checks are switched off' }],
  },
  { id: 'setup-signature-gate', path: `${P}/repositories/${gateRepo}/setup`, kinds: all, walk: gateSetup },
  { id: 'repository-settings-signatures-docker-hub', path: '/ui/projects/upstream/repositories/docker-hub/settings', kinds: admins, de: true, walk: signaturesSection },
  // The one state of the visibility section that no stored repository shows: the server's answer under each level's group.
  {
    id: 'repository-settings-visibility-refused',
    path: `${P}/repositories/npm-internal/settings`,
    kinds: ['power'],
    de: true,
    walk: visibilityRefused,
    expected: [{ match: /^PATCH \/api\/v1\/projects\/[^/]+\/repositories\/npm-internal answered 422$/, why: 'the save the walk refuses with a field problem at each level' }],
  },

  // The administrator's area (Q-UI-127).
  { id: 'repository-settings-oci-remote', path: `${O}/repositories/docker-hub-remote/settings`, kinds: all, walk: remoteSections },
  // The ceilings a Docker Hub remote without an account starts with (Q-LIM-17251), answered in the browser: the seed sets its own.
  { id: 'repository-settings-oci-remote-start-ceilings', path: `${O}/repositories/docker-hub-remote/settings`, kinds: admins, walk: dockerHubStartCeilings, only: narrowAndWide },
  // Keep a copy of every downloaded artifact (R-REPO-044, Q-UI-2114): free with its help, on an OCI remote then held by its image gate;
  // then each remote passing through, the choices that need a stored copy held (a Hugging Face remote serves over HTTP alone, Q-HF-134).
  {
    id: 'repository-settings-oci-remote-keep-copy',
    path: `${O}/repositories/docker-hub-remote/settings`,
    kinds: admins,
    walk: keepCopySection(`**/api/v1/projects/${otherProject}/repositories/docker-hub-remote`, true),
    states: keepCopyStates,
    de: true,
  },
  {
    id: 'repository-settings-huggingface-remote-keep-copy',
    path: `${O}/repositories/${hfModel.key}/settings`,
    kinds: admins,
    walk: keepCopySection(`**/api/v1/projects/${otherProject}/repositories/${hfModel.key}`),
    states: keepCopyStates,
    de: true,
  },
  // With a path explained whose Docker Hub member is decided by a claim on the image's other name (R-OCI-027).
  {
    id: 'repository-settings-oci-virtual',
    path: `${O}/repositories/containers/settings`,
    kinds: admins,
    walk: withStates(allSections, { sections: explainOfficialImage }),
    states: overlays('explained'),
    de: ['admin'],
  },
  { id: 'repository-settings-deb', path: `${O}/repositories/${longDebKey}/settings`, kinds: admins, walk: allSections, de: true },
  { id: 'repository-settings-nuget-remote', path: `${O}/repositories/nuget-org/settings`, kinds: admins, walk: storedPasswordAddress, de: true },
  // A Terraform remote's stored source keys, asked for again at another address and at a new host of Amazon S3 (Q-REPO-740, Q-TF-120).
  {
    id: 'repository-settings-terraform-remote',
    path: `${O}/repositories/terraform-registry/settings`,
    kinds: ['admin'],
    walk: storedSourceKeys,
    de: true,
    expected: [{ match: /^PATCH \/api\/v1\/projects\/[^/]+\/repositories\/terraform-registry answered 422$/, why: 'the save the walk refuses at the S3 key' }],
  },
  // A Go remote's settings (formats/go.md R-GO-012, R-GO-014): its checksum database and its private module paths among the format's.
  { id: 'repository-settings-go-remote', path: `${P}/repositories/${goRepos.cache}/settings`, kinds: admins, walk: remoteSections, de: true },
  // A Debian remote's upstream keys, each by its user ID and created date, and Replace the keys open (Q-UI-2064).
  {
    id: 'repository-settings-deb-remote',
    path: `${O}/repositories/debian/settings`,
    kinds: admins,
    walk: debRemoteKeys,
    de: true,
    expected: [{ match: /^PATCH \/api\/v1\/projects\/[^/]+\/repositories\/debian answered 422$/, why: 'the save the walk has refused at the keys' }],
  },
  // The section Mirror of an OCI and a Debian remote switched to the mode mirror, with the format's own mirror settings (G5-65).
  { id: 'repository-settings-oci-mirror', path: `${O}/repositories/docker-hub-remote/settings`, kinds: ['admin'], walk: mirrorMode },
  { id: 'repository-settings-deb-mirror', path: `${O}/repositories/debian/settings`, kinds: ['admin'], walk: mirrorMode },
  // The same remotes stored in the mode mirror, a bounded one and one without its bound (section 12, part C; Q-UI-1061).
  // With the menu of Run a pass now (states.ts), once: the Debian remote's is the same.
  {
    id: 'repository-settings-oci-mirror-stored',
    path: `${O}/repositories/docker-hub-remote/settings`,
    kinds: ['admin'],
    walk: withStates(storedMirror, { stored: mirrorRunMenu }),
    states: overlays('run-menu'),
  },
  // A Debian mirror's pass that reads the package indexes, with the help of the line (R-DEB-024).
  { id: 'repository-settings-deb-mirror-indexes', path: `${O}/repositories/debian/settings`, kinds: ['admin'], walk: mirrorReadingIndexes, de: true },
  { id: 'repository-settings-deb-mirror-stored', path: `${O}/repositories/debian/settings`, kinds: ['admin'], walk: storedMirror, de: true },
  { id: 'repository-settings-ansible', path: `${O}/repositories/collections/settings`, kinds: all, walk: allSections },
  { id: 'repository-settings-ansible-remote', path: `${O}/repositories/galaxy/settings`, kinds: admins, walk: remoteSections },
  { id: 'repository-settings-ansible-virtual', path: `${O}/repositories/ansible/settings`, kinds: admins, walk: allSections },
  // The member list of a virtual Debian repository with each remote member's merged release date (R-DEB-030, H-727): a fresh member, one
  // frozen two weeks back, a local member without a date.
  { id: 'repository-settings-deb-virtual', path: `${O}/repositories/apt/settings`, kinds: admins, walk: debMemberDates, de: true },
  // What a virtual Debian repository serves of its remote members (R-DEB-025, Q-UI-128540): the form's field filled from the members, the
  // set's field, and the sentence of a repository that names no suite, on its page and in its settings.
  { id: 'new-deb-virtual-suites', path: `${O}/repositories/new/deb`, kinds: admins, walk: debVirtualForm, de: true, only: narrowAndWide },
  { id: 'new-deb-set', path: `${O}/repositories/new/deb/set`, kinds: admins, walk: debSetForm, de: true, only: narrowAndWide },
  { id: 'repository-deb-unnamed', path: `${O}/repositories/apt`, kinds: admins, walk: debUnnamedPage, de: true, only: narrowAndWide },
  { id: 'repository-settings-deb-unnamed', path: `${O}/repositories/apt/settings`, kinds: admins, walk: debUnnamedSettings, de: true, only: narrowAndWide },
  // The consumer view of a holder of manage who may not read the configuration (R-UI-087): the keys and indexes of a local Debian repository
  // and the tombstones of a local Ansible one under its facts, closed and open; the permission check answered in the browser (manage-panels.ts).
  { id: 'repository-consumer-deb-manage', path: `${O}/repositories/${longDebKey}/settings`, kinds: ['plain'], walk: managePanels(`${otherProject}/${longDebKey}`), de: true },
  // The indexes of a virtual Debian repository in the same view: each suite that stops at a member says why without the member (R-API-090).
  { id: 'repository-consumer-deb-virtual-manage', path: `${O}/repositories/apt/settings`, kinds: ['plain'], walk: debMemberUnnamed, de: true, only: narrowAndWide },
  { id: 'repository-consumer-ansible-manage', path: `${O}/repositories/collections/settings`, kinds: ['plain'], walk: managePanels(`${otherProject}/collections`), de: true },
  // The reindex of a local NuGet repository (R-NUGET-025, Q-NUGET-182, Q-NUGET-183): its section closed and open, the question, the job's
  // progress in place, its outcome, and a reindex another administrator started; for a holder of manage in the consumer view, closed and
  // open.
  {
    id: 'repository-settings-nuget-reindex',
    path: `${O}/repositories/nuget-internal/settings`,
    kinds: admins,
    walk: nugetReindex,
    de: true,
  },
  { id: 'repository-consumer-nuget-manage', path: `${O}/repositories/nuget-internal/settings`, kinds: ['plain'], walk: managePanels(`${otherProject}/nuget-internal`), de: true },
  // The reindex of a local npm repository (R-NPM-035), the same panel as NuGet's: its section open, the question, the job's progress and its outcome
  // with the versions left as stored; for a holder of manage in the consumer view, closed and open.
  { id: 'repository-settings-npm-reindex', path: `${P}/repositories/npm-internal/settings`, kinds: admins, walk: npmReindex, de: true },
  { id: 'repository-consumer-npm-manage', path: `${P}/repositories/npm-internal/settings`, kinds: ['plain'], walk: managePanels(`${mainProject}/npm-internal`), de: true },
  // The same view of a remote npm repository in mode mirror for a holder of manage: the mirror's status with Run a pass now and no Pause;
  // and of a local Ansible repository for a plain reader: the import tasks alone (R-UI-087).
  { id: 'repository-consumer-mirror-manage', path: `${P}/repositories/npmjs/settings`, kinds: ['plain'], walk: managePanels(`${mainProject}/npmjs`), de: true },
  { id: 'repository-consumer-ansible-reader', path: `${O}/repositories/collections/settings`, kinds: ['plain'], walk: managePanels(`${otherProject}/collections`, false), de: true },
  { id: 'admin-dashboard', path: '/ui/admin/dashboard', kinds: admins, walk: dashboardStorage, answers: (page) => answerReleaseCheck(page), de: true },
  // The top bar's Downloads (R-UI-210 to R-UI-212), answered in the browser (upstream-downloads.ts): the button with nothing running,
  // with 3 and with 140 in the main and in the admin area; the panel with five running and 100 finished, the filter set, everything
  // hidden, a refresh that failed and both sections empty; a plain user and a project's Owner get no button.
  { id: 'topbar-downloads', path: '/ui/projects', kinds: auditors, walk: downloadsButtonWalk },
  { id: 'topbar-downloads-admin-area', path: '/ui/admin/dashboard', kinds: admins, walk: downloadsButtonWalk },
  { id: 'topbar-downloads-panel', path: '/ui/projects', kinds: admins, walk: downloadsPanelWalk, expected: downloadsExpected, de: true },
  // An auditor reads who caused a download only where they manage the repository.
  { id: 'topbar-downloads-panel-auditor', path: '/ui/projects', kinds: ['auditor'], walk: downloadsPanelUnnamedWalk },
  // The panel's failed downloads, each saying why in a sentence (R-UI-299).
  { id: 'upstream-downloads-panel-failed', path: '/ui/projects', kinds: ['admin'], walk: downloadsPanelFailedWalk, de: true },
  // The owner's model running in the panel (2026-12-21): its bar with the time left, a bar without a whole size, and the tooltips that
  // say what each value is (R-UI-300).
  { id: 'upstream-downloads-panel-running', path: '/ui/projects', kinds: ['admin'], walk: downloadsPanelRunningWalk, de: true },
  { id: 'topbar-downloads-none', path: '/ui/projects', kinds: ['plain', 'power'] },
  // The admin area's side bar without Projects and Repositories (Q-UI-1040), in the drawer at 390 px.
  { id: 'sidebar-admin', path: '/ui/admin/dashboard', kinds: admins, de: true, walk: adminSidebarShown },
  // The public registries Quader offers (R-UI-187, R-UI-188): the list grouped by format, and a Debian archive's page, the one with
  // the most to lay out (its archive keys). The member editor's placeholder is in repository-settings-oci-virtual.
  { id: 'admin-upstream', path: '/ui/admin/upstream', kinds: admins, de: true, walk: registryPresetsWalk },
  // The section of the installation's registries without any (R-UI-195): the list answered empty by the route.
  { id: 'admin-upstream-presets-empty', path: '/ui/admin/upstream', kinds: ['admin'], de: true, walk: registryPresetsEmpty },
  // The column Status (R-UI-187, the owner of 2026-12-03): every case of its symbols, answered in the browser, and one hint open on hover;
  // where the table would stack, the same cases as cards and one card hovered (Q-UI-2271).
  { id: 'admin-upstream-status', path: '/ui/admin/upstream', kinds: ['admin'], walk: upstreamStatusWalk, de: true },
  // The archives of old releases (formats/debian.md Q-DEB-105280): what Switch all on asks, what an archive's own switch says first, and
  // Switch all on disabled while only registries are off that are switched on in their row.
  { id: 'admin-upstream-old-releases', path: '/ui/admin/upstream', kinds: ['admin'], walk: upstreamOldReleases, de: true, only: narrowAndWide },
  // The row of clamav in System repositories with its switch ClamAV definition updates (R-UI-187, Q-UI-903): on as the seed left it,
  // the question before switching off, and off; in German too, for what each row says in its cell of Clients (Q-UI-1500).
  { id: 'admin-upstream-clamav-row', path: '/ui/admin/upstream', kinds: admins, walk: clamavRow, de: true },
  // The toasts (R-UI-042, Q-UI-1063): one registry switched on, a second whose toast replaces the first's, and the toasts that keep
  // their place beside it, a notice with an action and an error.
  { id: 'admin-upstream-toasts', path: '/ui/admin/upstream', kinds: ['admin'], walk: toastsWalk, de: true },
  { id: 'admin-upstream-registry', path: '/ui/admin/upstream/debian', kinds: admins },
  // A registry whose provider asks every client for a contact address (R-UI-188): the line under its address; the registry above has none.
  { id: 'admin-upstream-registry-contact', path: '/ui/admin/upstream/packagist', kinds: ['admin'], de: true },
  // A registry whose provider attaches terms (R-REPO-062, Q-UI-2322): the mark on the switch's line, its note open, and the dialog
  // its switch opens.
  {
    id: 'admin-upstream-registry-terms',
    path: '/ui/admin/upstream/anaconda-main',
    kinds: ['admin'],
    walk: registryTermsWalk,
    de: true,
    expected: [{ match: /^PUT \/api\/v1\/upstream-repositories\/anaconda-main\/state answered 422$/, why: 'the switch the server refuses until the terms are confirmed' }],
  },
  // Chocolatey's community repository (formats/nuget.md R-NUGET-046): its note is two sentences, the tooltip's and the dialog's longest.
  {
    id: 'admin-upstream-registry-terms-chocolatey',
    path: '/ui/admin/upstream/chocolatey',
    kinds: ['admin'],
    walk: registryTermsWalk,
    de: true,
    expected: [{ match: /^PUT \/api\/v1\/upstream-repositories\/chocolatey\/state answered 422$/, why: 'the switch the server refuses until the terms are confirmed' }],
  },
  // Ollama's library (formats/ollama.md Q-OLL-65): the note says when Quader reads ollama.com and what section 4 of the terms does not allow.
  {
    id: 'admin-upstream-registry-terms-ollama',
    path: '/ui/admin/upstream/ollama',
    kinds: ['admin'],
    walk: registryTermsWalk,
    de: true,
    expected: [{ match: /^PUT \/api\/v1\/upstream-repositories\/ollama\/state answered 422$/, why: 'the switch the server refuses until the terms are confirmed' }],
  },
  // One registry's switch saving (R-UI-217): its spinner in the word's box, nothing in the row or the column moved; in German too.
  { id: 'admin-upstream-busy', path: '/ui/admin/upstream', kinds: ['admin'], walk: upstreamSwitchBusy, only: narrowAndWide, de: true },
  // The size of the cache in Details beside Virtual, on and off (R-UI-188), in German too.
  { id: 'admin-upstream-registry-size', path: '/ui/admin/upstream/docker-hub', kinds: ['admin'], walk: registrySizeWalk, only: narrowAndWide, de: true },
  // The cache of a registry that is off (R-UI-188, Q-REPO-505): what it holds and Delete cache, reached by #cache as the list's symbol
  // leads there; the question; the job deleting it in the button's place. In German too.
  { id: 'admin-upstream-registry-cache', path: '/ui/admin/upstream/nuget-org#cache', kinds: ['admin'], walk: registryCacheWalk, de: true },

  // Docker Hub's account (R-REPO-077, R-UI-188, Q-UI-1160 to Q-UI-1162): none, with the sentence that an account allows more; one the Helm
  // values declare, read-only with its files readable; and one whose Secret is missing on the server, answered in the browser
  // (upstream-accounts.ts).
  { id: 'admin-upstream-docker-hub', path: '/ui/admin/upstream/docker-hub', kinds: auditors, walk: registryAccountWalk, de: true },
  // The offer of an account after the sentence of Docker Hub's limit (Q-UI-1160), as its three kinds of reader read it: the administrator
  // of the well-known registry and its reader, and the writer and the reader of a project's remote of Docker Hub.
  { id: 'upstream-docker-hub-downloads-account', path: '/ui/projects/upstream/repositories/docker-hub/downloads', kinds: auditors, walk: accountOfferWalk, de: true },
  { id: 'repository-docker-hub-downloads-account', path: `${O}/repositories/docker-hub-remote/downloads`, kinds: all, walk: accountOfferWalk, de: true },
  { id: 'admin-upstream-menu', path: '/ui/admin/upstream', kinds: ['admin'], walk: rowMenuOpen },
  // The system repository of the image scanning's database: in use while the scanning reads through it (R-REPO-070, R-VULN-044).
  { id: 'admin-upstream-scanner-trivy', path: '/ui/admin/upstream/scanner-trivy', kinds: admins },
  // ClamAV definition updates on the page of clamav (R-UI-188, Q-UI-903, Q-UI-905): off, the question, on at Public with its fold and the
  // token's disclosure open, on at Internal with an endpoint of the client certificates (R-CLAMAV-010), and on at Internal where the
  // installation allows no public level.
  { id: 'admin-upstream-clamav', path: '/ui/admin/upstream/clamav', kinds: admins, walk: clamavRegistry, de: true },
  // The ClamAV definitions as their reader sees them while the switch is on (R-UI-194, R-CLAMAV-006): the databases with the version in
  // use, a database's versions with their states, a version's files with its members and its details, and the client setup.
  { id: 'clamav-databases', path: '/ui/projects/upstream/repositories/clamav', kinds: ['plain', 'admin'], walk: clamavDatabases, expected: definitionsExpected, de: ['admin'] },
  { id: 'clamav-database', path: '/ui/projects/upstream/packages/clamav/daily', kinds: ['plain', 'admin'], walk: definitionsWith('on'), expected: definitionsExpected },
  { id: 'clamav-version-files', path: '/ui/projects/upstream/packages/clamav/daily@28190?tab=files', kinds: ['plain', 'admin'], walk: definitionsWith('on'), expected: definitionsExpected },
  { id: 'clamav-version-details', path: '/ui/projects/upstream/packages/clamav/daily@28190?tab=details', kinds: ['plain', 'admin'], walk: definitionsWith('on', openChecksums, OUTDATED_DAILY), expected: definitionsExpected },
  // Its client setup as it opens, and with the guide's sections open: the four ways of R-CLAMAV-006 (public, a token, a client
  // certificate on the profile's endpoint that admits one, without freshclam).
  { id: 'clamav-setup', path: '/ui/projects/upstream/repositories/clamav/setup', kinds: ['plain', 'admin'], walk: clamavSetupWalk },
  { id: 'admin-users', path: '/ui/admin/users', kinds: admins, de: true, walk: filtersOpen(userChips) },
  { id: 'admin-user', path: '/ui/admin/users/sam', kinds: admins },
  // The break-glass account: no Advanced action, so the page asks the token list whether it offers Revoke all.
  { id: 'admin-user-break-glass', path: '/ui/admin/users/admin', kinds: admins },
  { id: 'admin-user-advanced', path: '/ui/admin/users/sam', kinds: admins, de: true, walk: advancedOpen },
  // A user's connected accounts at CI providers, metadata only, and an administrator's Disconnect (R-UI-280).
  { id: 'user-ci-accounts', path: '/ui/admin/users/sam', kinds: admins, walk: userAccounts, de: true },
  // The provider connections of the values, read-only (R-CI-037, Q-UI-1693).
  { id: 'ci-providers', path: '/ui/admin/ci?tab=providers', kinds: admins, walk: providerConnections, de: true },
  // A user a binding of the Helm configuration names: Delete unavailable, the reason tapped (Q-AUTHZ-235, R-UI-270).
  { id: 'admin-user-configured', path: '/ui/admin/users/sam', kinds: ['admin'], walk: helmUser, de: true, states: overlays('delete') },
  // A user SCIM provisions (R-UI-024, R-AUTH-039): the note and the read-only fields; disabled by SCIM, Advanced without Enable.
  { id: 'admin-user-scim', path: '/ui/admin/users/sam', kinds: ['admin'], walk: scimUser, de: true },
  { id: 'admin-groups', path: '/ui/admin/groups', kinds: admins, de: true, walk: filtersOpen() },
  { id: 'admin-group', path: `/ui/admin/groups/${group}`, kinds: admins, de: true, walk: principalSearch(ui('group.add-member', locale), 'ad') },
  // A group that marks its members external (R-AUTH-044): the switch on; its member's page names it under the box.
  { id: 'admin-group-external', path: `/ui/admin/groups/${externalGroup}`, kinds: admins },
  // A group a binding of the Helm configuration names: the mark at its role, the name and Delete group unavailable (Q-AUTHZ-235, R-UI-270).
  { id: 'admin-group-configured', path: `/ui/admin/groups/${group}`, kinds: ['admin'], walk: helmGroup, de: true, states: overlays('delete') },
  { id: 'admin-user-external', path: `/ui/admin/users/${externalUser}`, kinds: admins },
  { id: 'admin-service-accounts', path: '/ui/admin/service-accounts', kinds: admins, walk: searched('release') },
  { id: 'admin-service-accounts-assistant', path: '/ui/admin/service-accounts', kinds: admins, walk: assistantSavesServiceAccount },
  { id: 'admin-service-account', path: `/ui/admin/service-accounts/${serviceAccount}`, kinds: admins, de: true, walk: technicalTokens },
  { id: 'admin-service-account-menu', path: `/ui/admin/service-accounts/${serviceAccount}`, kinds: ['admin'], walk: rowMenuOpen },
  // An account a binding of the Helm configuration names: Delete unavailable, the reason tapped (Q-AUTHZ-235, R-UI-270).
  { id: 'admin-service-account-configured', path: `/ui/admin/service-accounts/${serviceAccount}`, kinds: ['admin'], walk: helmServiceAccount, de: true, states: overlays('delete') },
  { id: 'admin-permissions', path: '/ui/admin/permissions', kinds: admins, de: true, walk: filtersOpen() },
  { id: 'admin-permission-new', path: '/ui/admin/permissions/new', kinds: admins },
  // The instance-wide form of the same state (Q-AUTHZ-452), which only an administrator has (renders/states.ts virtualOnlyPolicy).
  { id: 'admin-permission-new-virtual-only', path: '/ui/admin/permissions/new', kinds: ['admin'], walk: virtualOnlyPolicy, de: true },
  { id: 'admin-roles', path: '/ui/admin/roles', kinds: admins, de: true, walk: principalSearch(ui('roles.bind-principal', locale), 'sa') },
  // A binding of the Helm configuration: its Unbind unavailable, the reason tapped (R-UI-270, renders/helm-fixed.ts).
  { id: 'admin-roles-configured', path: '/ui/admin/roles', kinds: admins, walk: helmRoleBinding, de: true, states: overlays('unbind') },
  { id: 'admin-tokens', path: '/ui/admin/tokens', kinds: admins, de: true, walk: filtersOpen() },
  // The usage and the download limits (R-UI-177 to R-UI-184): the administrator changes, the auditor reads.
  { id: 'admin-usage', path: '/ui/admin/usage', kinds: auditors, de: ['admin'], walk: usageWalk },
  { id: 'admin-usage-caller', path: `/ui/admin/usage/user/${kinds.power}`, kinds: auditors, de: ['admin'], walk: usageDetailWalk },
  // A ClamAV installation's certificate subject: its certificates by serial under By credential (R-UI-184, R-LIM-027).
  { id: 'admin-usage-caller-certificate', path: `/ui/admin/usage/certificate/${encodeURIComponent(certificateSubject)}`, kinds: ['admin'] },
  // A blocked anonymous address and a CI project as callers (R-UI-184): the block's notice, a subject without credentials.
  { id: 'admin-usage-caller-blocked', path: `/ui/admin/usage/anonymous/${blockedAddress}`, kinds: admins, walk: limitsModes },
  { id: 'admin-usage-caller-ci', path: `/ui/admin/usage/ci/${ciIssuer}:${ciProject.id}`, kinds: admins },
  { id: 'admin-limits', path: '/ui/admin/limits', kinds: auditors, de: ['admin'], walk: limitRulesWalk, tables: 'quader-limit-rules quader-data-table' },
  { id: 'admin-limits-profiles', path: '/ui/admin/limits/profiles', kinds: auditors, de: true },
  { id: 'admin-limits-profile', path: '/ui/admin/limits/profiles/standard', kinds: auditors, de: true },
  { id: 'admin-limits-profile-unlimited', path: '/ui/admin/limits/profiles/unlimited', kinds: admins },
  { id: 'admin-limits-profile-new', path: '/ui/admin/limits/profiles/new', kinds: admins },
  { id: 'admin-limits-projects', path: '/ui/admin/limits/projects', kinds: auditors },
  { id: 'admin-limits-blocks', path: '/ui/admin/limits/blocks', kinds: auditors },
  // The CI view (R-UI-279): its four tabs as they open, then the pipelines' states: a row opened, its menu, the editor and an inline
  // grant's actions as dialogs, and the empty lists.
  { id: 'admin-ci', path: '/ui/admin/ci', kinds: auditors, de: true },
  { id: 'admin-ci-states', path: '/ui/admin/ci', kinds: admins, walk: ciViewStates, de: true, states: { ...overlays('row-menu', 'editor', 'actions'), discard: { widths: narrowAndWide } } },
  { id: 'admin-ci-issuers', path: '/ui/admin/ci?tab=issuers', kinds: admins, de: true },
  { id: 'admin-ci-new', path: '/ui/admin/ci/new', kinds: admins },
  { id: 'admin-ci-new-assistant', path: '/ui/admin/ci/new', kinds: admins, walk: assistantSavesIssuer, de: true },
  { id: 'admin-ci-issuances', path: '/ui/admin/ci?tab=issuances', kinds: admins, de: true, walk: issuances, states: overlays('detail') },
  // The direct reads from the object store on a registration's card (R-BAS-071), answered in the browser (bastions.ts).
  { id: 'admin-bastions', path: '/ui/admin/bastions', kinds: admins, de: true, walk: bastionsHandover, tables: 'quader-bastion-card quader-data-table' },
  { id: 'admin-bastions-read', path: '/ui/admin/bastions', kinds: ['auditor'], walk: bastionsRead, tables: 'quader-bastion-card quader-data-table' },
  // What a Bastion's replicas read from the object store per connection: working, failing with the store's code, not read yet
  // (R-BAS-075); in German too.
  { id: 'admin-bastions-reads', path: '/ui/admin/bastions', kinds: admins, walk: bastionsReads, de: true, tables: 'quader-bastion-card quader-data-table' },
  // A Bastion's limits, throughput, switches and state on its card, and its limits page (R-UI-240, R-UI-241), answered in the browser and
  // seeded (bastions.ts); in German too.
  { id: 'admin-bastions-limits', path: '/ui/admin/bastions', kinds: admins, walk: bastionLimits, de: true },
  // Several Bastions, each a card that folds; the head's state, the disable's dialog and a declared registration's Delete (W-41, R-UI-240).
  { id: 'admin-bastions-states', path: '/ui/admin/bastions', kinds: admins, walk: bastionStates, de: true },
  // Whether a Bastion's limits are shared: through its Valkey, per replica, its Valkey unreachable or refused (R-BAS-137, Q-UI-1667).
  { id: 'admin-bastions-sharing', path: '/ui/admin/bastions', kinds: admins, walk: bastionSharing, de: true },
  // What the main installation noticed about a Bastion (R-BAS-9350, Q-UI-94880): the folded heads, a card's blocks with their details.
  { id: 'admin-bastions-signs', path: '/ui/admin/bastions', kinds: admins, walk: bastionSigns, de: true },
  // What the web interface of a Bastion does not show up to date (Q-BAS-182335): the folded head, the line and the list with its details.
  { id: 'admin-bastions-failing', path: '/ui/admin/bastions', kinds: admins, walk: bastionFailing, de: true },
  // A Bastion's projects (W-41's C2, Q-UI-1637): the card's section empty and with two, its search, and the page with twelve.
  { id: 'admin-bastions-projects', path: '/ui/admin/bastions', kinds: admins, walk: bastionProjects, de: true, tables: 'quader-bastion-card quader-data-table' },
  { id: 'admin-bastion-projects', path: `/ui/admin/bastions/${seededBastion.name}/projects`, kinds: admins, walk: bastionProjectsPage, de: true },
  {
    id: 'admin-bastion-limits',
    path: `/ui/admin/bastions/${seededBastion.name}/limits`,
    kinds: auditors,
    walk: bastionLimitsPage,
    tables: 'quader-limit-rules quader-data-table',
    de: true,
  },
  // In German too: its card's names are wider, so the surface's list wraps in a narrower column of values (Q-UI-2348).
  // With one that the Helm configuration no longer names (H-58): one sentence over four columns, then its rules and its pool.
  { id: 'admin-endpoints', path: '/ui/admin/endpoints', kinds: admins, walk: endpointNoLongerConfigured, de: true },
  // The endpoint every installation has (R-EP-001).
  { id: 'admin-endpoint', path: '/ui/admin/endpoints/default', kinds: admins, walk: endpointWithoutPageLinks, states: { 'client-certificates': { widths: [1440, 390] } }, de: true },
  { id: 'admin-endpoint-menu', path: '/ui/admin/endpoints/default', kinds: ['admin'], walk: rowMenuOpen },
  // Then a rule whose check says that it holds for one kind of member of a virtual repository only, in German too (R-EP-016).
  {
    id: 'admin-endpoint-rule-new',
    path: '/ui/admin/endpoints/default/rules/new',
    kinds: admins,
    walk: ruleOfOneMember,
    states: { 'one-member-exposed': { widths: [1440, 390] }, 'one-member-hidden': { widths: [1440, 390] } },
    de: true,
  },
  // With a change the server refuses: the summary of its problems above the form (states.ts).
  {
    id: 'admin-endpoint-rule',
    path: `/ui/admin/endpoints/default/rules/${exposureRule}`,
    kinds: admins,
    walk: withStates(advancedOpen, { advanced: ruleRefused }),
    states: { refused: { widths: [1440, 390], dark: [1440] } },
    expected: [{ match: /^(PUT|PATCH) \/api\/v1\/endpoints\/default\/exposure-rules\/\S+ answered 422$/, why: 'the save the walk refuses with problems' }],
  },

  // The creation form of every format with settings in every class (the owner's rules of 2026-11-12, CLAUDE.md).
  ...createForms,
  ...rpmScreens,
  ...terraformCreate,
  ...createStates,
  // The upstream of a remote where it is entered: the presets, the credentials, Test connection, the details (R-UI-082).
  ...upstreams,
  // At 1,280 px too: the log scrolled sideways there (its Source address column).
  { id: 'admin-audit', path: '/ui/admin/audit', kinds: admins, de: true, walk: filtersOpen(auditResource), widths: [1280], tables: 'quader-audit-log quader-data-table' },
  // One event opened: its time on one line at 390 px, the copy buttons of its IDs on their lines (R-UI-037).
  { id: 'admin-audit-event', path: '/ui/admin/audit', kinds: admins, walk: auditEvent, widths: [1280], tables: 'quader-audit-log quader-data-table' },
  // The traces of data keys handed to a Bastion (storage.md R-STOR-096), answered in the browser: the list and one opened.
  { id: 'admin-audit-data-keys', path: '/ui/admin/audit', kinds: admins, walk: auditDataKeys, tables: 'quader-audit-log quader-data-table' },
  // The refused token of a Bastion that was deleted (bastion.md Q-BAS-15533), answered in the browser and opened.
  { id: 'admin-audit-deleted-bastion', path: '/ui/admin/audit', kinds: admins, walk: deletedBastionToken, only: narrowAndWide, tables: 'quader-audit-log quader-data-table' },
  // A sign-in the identity provider refused (R-AUTH-006), answered in the browser and opened: what the provider answered as facts.
  { id: 'admin-audit-sign-in-refused', path: '/ui/admin/audit', kinds: ['admin'], walk: signInRefused, only: narrowAndWide, de: true, tables: 'quader-audit-log quader-data-table' },
  // An act of several items as one row (R-OPS-055, R-OPS-056), answered in the browser: a push of an image of 24 tiny layers closed and
  // opened in place beside its writes, a NuGet push, a delete of a version and of a package, files uploaded into a folder, a pull of an
  // image of 32 items opened, a pull by digest, an npm install of three packages, a pull still going on, a refusal, a file a remote's
  // upstream replaced and events of before;
  // then the log of one pull's events. In the German pass too: the action's words stand whole at 1,440, 1,024 and 390 px (Q-UI-1490).
  { id: 'admin-audit-rows', path: '/ui/admin/audit', kinds: admins, walk: auditRows, tables: 'quader-audit-log quader-data-table', de: true },
  // The events of a local Hugging Face repository as the server wrote them (R-UI-283, models.ts): a commit by "Commit", its files by their
  // names in it, a deletion opened with the hashes of an item.
  { id: 'admin-audit-commit', path: `/ui/admin/audit?repository=${otherProject}%2F${localModel.key}`, kinds: ['admin'], walk: auditCommit, tables: 'quader-audit-log quader-data-table', de: true, only: narrowAndWide },
  // The deletions of a local Conan repository (conan.ts): a file by its name and the recipe, and the search's hits of its recipes' files.
  { id: 'admin-audit-conan', path: `/ui/admin/audit?repository=${mainProject}%2F${conanNativeRepos.local}&action=artifact.deleted`, kinds: ['admin'], walk: auditConan, tables: 'quader-audit-log quader-data-table', de: true, only: narrowAndWide },
  // The search by person, token and address and the strip of the counts (R-UI-037, the owner's review of 2026-12-04), answered in the
  // browser: the day, the month, the search open, a steady month and a burst; then (-chips) a token, an address, a person and a /24 at
  // 30 days and a token and a /24 at 24 hours. Two screens, which the parts of the renders take apart (run 47509819494). Under the admin
  // area as the administrator and under Security audit as the auditor, the same screen.
  // A filter of the address the server does not take (R-UI-216, Q-UI-2585): its 422 in the sentence of a refused read.
  {
    id: 'admin-audit-unknown-filter',
    path: '/ui/admin/audit?outcome=maybe',
    kinds: ['admin'],
    de: true,
    expected: [{ match: /^GET \/api\/v1\/audit\/(rows|timeline)\?\S* answered 422$/, why: 'the refusal of the unknown outcome, the state the screen renders' }],
    notices: [{ match: /./, why: 'the refusal of a filter the server does not take, the state the screen renders' }],
  },
  { id: 'audit-search', path: '/ui/admin/audit', kinds: admins, walk: auditSearch, tables: 'quader-audit-log quader-data-table', de: true },
  { id: 'audit-search-chips', path: '/ui/admin/audit', kinds: admins, walk: auditSearchChips, tables: 'quader-audit-log quader-data-table', de: true },
  { id: 'security-audit-search', path: '/ui/security/audit', kinds: ['auditor'], walk: auditSearch, tables: 'quader-audit-log quader-data-table', de: true },
  { id: 'security-audit-search-chips', path: '/ui/security/audit', kinds: ['auditor'], walk: auditSearchChips, tables: 'quader-audit-log quader-data-table', de: true },
  { id: 'admin-advisory-sources', path: '/ui/admin/advisory-sources', kinds: admins, walk: databaseCommandsOpen, de: true },
  // The auditor reads the sources (settings:read).
  { id: 'admin-advisory-sources-read', path: '/ui/admin/advisory-sources', kinds: ['auditor'] },
  { id: 'admin-system', path: '/ui/admin/system', kinds: admins, de: true, walk: systemScanners },
  // A running job's progress line with its unit in the reader's words (Q-UI-1885): Run now of a task, the job answered as running.
  { id: 'admin-system-job-progress', path: '/ui/admin/system', kinds: admins, walk: runningJob, de: true },
  // A number that does not say what it is by itself carries its sentence (R-UI-300): one screen per shared component, its tooltip opened
  // by the keyboard's focus.
  { id: 'number-tip-header', path: `${P}/members`, kinds: ['plain'], walk: headerCountTip, only: narrowAndWide, de: true },
  {
    id: 'number-tip-tab',
    path: ver(O, { format: 'ansible', name: collectionName }, ansiblePackage.versions[1]),
    kinds: ['plain'],
    walk: tabCountTip,
    only: narrowAndWide,
    de: true,
  },
  { id: 'number-tip-disclosure', path: '/ui/admin/bastions', kinds: admins, walk: disclosureCountTip, only: narrowAndWide, de: true },
  { id: 'number-tip-figure', path: '/ui/admin/dashboard', kinds: admins, walk: figureTip, only: narrowAndWide, de: true },
  // The owner's page (R-UI-277): three roles of several replicas each, their tables and the scanner kinds' on shared column lines.
  { id: 'admin-system-roles', path: '/ui/admin/system', kinds: admins, walk: threeRoles },
  // The workers with what each one does, and the choice of how much at once (R-ARCH-016, Q-UI-2527).
  { id: 'admin-system-workers', path: '/ui/admin/system', kinds: admins, walk: workerLoad, de: true },
  // The auditor reads the replicas and the scanner replicas (settings:read, R-OPS-048).
  { id: 'admin-system-read', path: '/ui/admin/system', kinds: ['auditor'] },
  { id: 'admin-system-jobs', path: '/ui/admin/system/jobs', kinds: admins, de: true },
  { id: 'admin-system-backups', path: '/ui/admin/system/backups', kinds: admins },
  // The verification of the target (R-BAK-019): the seed's findings and failure opened in their rows, then the card after a verification
  // with findings, after a failed one, and on an installation never verified (renders/backups.ts).
  // What is known of the stored backups' signatures, and the refused ones (R-BAK-034, renders/backups.ts).
  { id: 'admin-system-backups-signatures', path: '/ui/admin/system/backups', kinds: ['admin'], walk: backupSignatures, only: narrowAndWide, de: true },
  { id: 'admin-system-backups-verification', path: '/ui/admin/system/backups', kinds: admins, walk: backupVerifications, de: true },
  // In German: the longest word of a heading, "Authentifizierungseinstellungen", which broke inside itself at 390 px (Q-UI-1091).
  { id: 'admin-settings-auth', path: '/ui/admin/settings/auth', kinds: admins, de: true },
  // The assistant's fill of a page that saves a merge patch (R-AGENT-011, R-AGENT-014): two lifetimes in days, marked, the save the user's.
  { id: 'admin-settings-auth-assistant', path: '/ui/admin/settings/auth', kinds: ['admin'], de: true, walk: assistantFillsAuthSettings },
  // The assistant's marks in a grid or a flex row of fields (R-AGENT-014): each line under its own field, with its bar.
  { id: 'admin-user-assistant', path: '/ui/admin/users/sam', kinds: ['admin'], de: true, walk: assistantFillsUser },
  { id: 'admin-group-assistant', path: `/ui/admin/groups/${group}`, kinds: ['admin'], de: true, walk: assistantFillsGroup },
  { id: 'admin-signing-key-assistant', path: '/ui/admin/settings/signatures', kinds: ['admin'], de: true, walk: assistantFillsSigningKey },
  // The profile's Bastion (deploy/ui-dev/bastion.sh) by the path that leads to its card: the page may hold more than one. A fragment
  // would not load the page again at the next width, and the panel would keep the turn of the last.
  { id: 'admin-bastion-assistant', path: '/ui/admin/bastions/ui-dev', kinds: ['admin'], de: true, walk: assistantFillsBastion },
  { id: 'admin-storage-assistant', path: '/ui/admin/settings/storage', kinds: ['admin'], de: true, walk: assistantFillsStorage },
  // The local administrator's keys and the banner of its session (R-AUTH-048): none declared, two, and the page at another host.
  { id: 'admin-settings-auth-keys', path: '/ui/admin/settings/auth', kinds: admins, walk: authSettingsKeysWalk, de: true },
  // The local administrator locked after failed sign-ins (R-UI-032): the status open with the lockout's rule and Unlock.
  { id: 'admin-settings-auth-locked', path: '/ui/admin/settings/auth', kinds: ['admin'], walk: authSettingsLockedWalk, de: true },
  // SCIM provisioning (R-UI-031, R-AUTH-039): Off as the profile is, then on without a token, the token issued and shown once, an issued
  // token with the question of Issue new token, and the token of the Helm configuration with its reason (renders/scim.ts).
  { id: 'admin-settings-auth-scim', path: '/ui/admin/settings/auth', kinds: ['admin'], walk: scimSettings, de: true, states: overlays('replace', 'declared-reason') },
  { id: 'admin-settings-general', path: '/ui/admin/settings/general', kinds: admins, de: true, walk: restrictedLevels },
  {
    id: 'admin-settings-general-theme',
    path: '/ui/admin/settings/general',
    kinds: ['admin'],
    walk: managedTheme,
    de: true,
    only: narrowAndWide,
    states: { managed: { widths: narrowAndWide, dark: narrowAndWide } },
  },
  // The contact address for the public registries that ask for one (R-REPO-11280): none, refused at its field, saved, and folded.
  {
    id: 'admin-settings-general-contact',
    path: '/ui/admin/settings/general',
    kinds: ['admin'],
    walk: contactAddress,
    expected: [{ match: /^PUT \/api\/v1\/system\/upstream-contact answered 422$/, why: 'the walk saves an entry that is no e-mail address' }],
    de: true,
    only: narrowAndWide,
    states: {
      open: { widths: narrowAndWide, dark: narrowAndWide },
      refused: { widths: narrowAndWide, dark: narrowAndWide },
      saved: { widths: narrowAndWide, dark: narrowAndWide },
      folded: { widths: narrowAndWide, dark: narrowAndWide },
    },
  },
  // The malware scanning's page (R-MAL-023): every state of the administrator's, and the auditor's read-only page with the link to the finds.
  { id: 'admin-settings-malware', path: '/ui/admin/settings/malware', kinds: admins, walk: malwareSettings, de: true },
  // Two replicas the controller rests, one for its full disk and one that refused the new signatures, and the scanner's own report
  // (R-MAL-041, R-OPS-048), answered in the browser.
  { id: 'admin-settings-malware-disk', path: '/ui/admin/settings/malware', kinds: admins, walk: malwareDiskFull, only: narrowAndWide, de: true },
  { id: 'admin-settings-malware-read', path: '/ui/admin/settings/malware', kinds: ['auditor'] },
  // The image scanning's page beside it (R-VULN-053): every state of the administrator's, and the auditor's read without Import now.
  { id: 'admin-settings-vulnerabilities', path: '/ui/admin/settings/vulnerabilities', kinds: admins, walk: vulnScanningSettings, de: true },
  { id: 'admin-settings-vulnerabilities-read', path: '/ui/admin/settings/vulnerabilities', kinds: ['auditor'], walk: vulnScanningSettings },
  { id: 'admin-settings-signatures', path: '/ui/admin/settings/signatures', kinds: admins, walk: signatureSettings, tables: 'quader-data-table', de: true, states: { 'anchors-expired': { widths: narrowAndWide }, 'anchor-expiry-tip': { widths: narrowAndWide, dark: [1440] }, 'anchor-suspended': { widths: narrowAndWide } } },
  // >>> download-links
  // Settings › Property sets (storage.md R-STOR-021, Q-UI-1842): the list, a set's editor, and a repository's choice in its settings,
  // every set for whoever may change the choice, an administrator and an Owner alike (Q-UI-1843, Q-STOR-51500).
  { id: 'admin-property-sets', path: '/ui/admin/settings/property-sets', kinds: admins, de: true },
  { id: 'admin-property-set-editor', path: `/ui/admin/settings/property-sets/${buildSet}`, kinds: admins, walk: setEditor, de: true },
  { id: 'repository-settings-property-sets', path: `${P}/repositories/assets/settings`, kinds: owners, walk: repositorySets, de: true },
  // Settings › Outbound proxies (repositories-and-proxy.md R-REPO-037, Q-UI-2080, Q-UI-2081): the list as seeded and with defaults and
  // remotes that name a proxy, a proxy's editor, the new form, and the auditor's read.
  { id: 'admin-outbound-proxies', path: '/ui/admin/settings/outbound-proxies', kinds: admins, walk: proxyList, de: true },
  { id: 'admin-outbound-proxy-editor', path: `/ui/admin/settings/outbound-proxies/${gatewayProxy}`, kinds: admins, walk: proxyEditor, de: true },
  { id: 'admin-outbound-proxy-new', path: '/ui/admin/settings/outbound-proxies/new', kinds: admins, de: true },
  { id: 'admin-outbound-proxies-read', path: '/ui/admin/settings/outbound-proxies', kinds: ['auditor'] },
  { id: 'admin-client-certificates', path: '/ui/admin/settings/client-certificates', kinds: admins, walk: certificateList, de: true },
  { id: 'admin-client-certificate', path: `/ui/admin/settings/client-certificates/${partnerCertificate}`, kinds: admins, walk: certificatePage, de: true },
  { id: 'admin-client-certificate-new', path: '/ui/admin/settings/client-certificates/new', kinds: admins, de: true },
  { id: 'admin-client-certificates-read', path: '/ui/admin/settings/client-certificates', kinds: ['auditor'], walk: certificateList },
  { id: 'admin-assistant', path: '/ui/admin/settings/assistant', kinds: admins, walk: assistantSettings, de: true },
  { id: 'admin-assistant-read', path: '/ui/admin/settings/assistant', kinds: ['auditor'] },
  // What each user used of the assistant (R-AGENT-009, Q-UI-2224): the seed's usage, sorted, and a period without any.
  { id: 'admin-assistant-usage', path: '/ui/admin/settings/assistant/usage', kinds: admins, walk: assistantUsage, de: true, tables: 'quader-data-table.agent-usage' },
  { id: 'admin-settings-storage', path: '/ui/admin/settings/storage', kinds: admins, walk: storagePage, de: true },
  { id: 'admin-settings-storage-links', path: '/ui/admin/settings/storage', kinds: admins, de: true, walk: storageSettings },
  { id: 'admin-settings-storage-read', path: '/ui/admin/settings/storage', kinds: ['auditor'], de: true },
  // The capacity guard (storage.md R-STOR-029, W68-B): unset, set, nearly full with the administrators' notice, full, declared.
  { id: 'admin-settings-storage-capacity', path: '/ui/admin/settings/storage', kinds: admins, walk: storageCapacity, de: true },
  // The global offline mode (R-UI-034, Q-UI-2094): off, the confirmation, on with its reason, on by the configuration.
  { id: 'admin-settings-storage-offline', path: '/ui/admin/settings/storage', kinds: admins, walk: storageOffline, de: true },
  // <<< download-links
  { id: 'admin-settings-signatures-read', path: '/ui/admin/settings/signatures', kinds: ['auditor'], walk: signatureSettingsRead, de: true, states: { external: { widths: narrowAndWide } } },
  // The section Signing identity in each state of R-SIG-056: with the controls of security-settings:write, and read-only.
  { id: 'admin-settings-signing', path: '/ui/admin/settings/signatures', kinds: [...admins, 'auditor'], walk: signingIdentity, de: ['admin'] },
  // A server's failure in the screen's own words, its English text folded under Technical details (R-UI-214): one state each, opened,
  // as the administrator, in English and German (renders/server-texts.ts). A download's preview note is the tab Upstream's walk.
  { id: 'failure-repository-settings', path: `${P}/repositories/npmjs/settings`, kinds: admins, walk: remoteSettingsFailures, de: true },
  { id: 'failure-repository-mirror', path: `${P}/repositories/npmjs/settings`, kinds: admins, walk: mirrorFailure, de: true },
  { id: 'failure-upstream-registry', path: '/ui/admin/upstream/debian', kinds: admins, walk: registryTestFailure, de: true },
  // Test connection of an upstream registry in each answer a person meets, with what the test learned (Q-UI-1225, Q-UI-1226).
  { id: 'upstream-registry-tests', path: '/ui/admin/upstream/docker-hub', kinds: admins, walk: registryTests, de: true },
  { id: 'failure-ci-claim-tester', path: `/ui/admin/ci/${ciIssuer}/test`, kinds: admins, walk: claimTesterFailure, de: true },
  { id: 'failure-ci-issuer-keys', path: `/ui/admin/ci/${ciIssuer}?tab=keys`, kinds: admins, walk: issuerKeysFailure, de: true },
  { id: 'failure-ci-issuers', path: '/ui/admin/ci?tab=issuers', kinds: admins, walk: issuerListFailure, de: true },
  { id: 'failure-system-jobs', path: '/ui/admin/system/jobs', kinds: admins, walk: jobsFailures, de: true },
  { id: 'failure-system-valkey', path: '/ui/admin/system', kinds: admins, walk: valkeyDegraded, de: true },
  // The Valkey card in endpoint and in Sentinel mode (R-HA-056): the Sentinel rows only in Sentinel mode.
  { id: 'admin-system-valkey-modes', path: '/ui/admin/system', kinds: admins, walk: valkeyModes, de: true },
  // The owner's case of 2026-11-30 (R-UI-004, session-end.ts): the session ends while System status is open, on an installation
  // without public content; the dialog over an empty page, then the calm line after "Not now".
  { id: 'session-ended-system', path: '/ui/admin/system', kinds: admins, walk: sessionEndWalk, expected: sessionEndExpected, only: narrowAndWide, de: true },
  // The warning before the session ends (R-UI-002, WCAG 2.2.1): non-modal, under the top bar, over the start page that stays usable.
  { id: 'session-expiry', path: '/ui/projects', kinds: ['plain'], walk: sessionExpiryWalk, de: true },
  // A dialog of the page open when the session ends: it closes, the session's dialog stays over an empty page.
  { id: 'session-ended-dialog', path: '/ui/admin/bastions', kinds: admins, walk: sessionEndDialogWalk, expected: sessionEndExpected, only: narrowAndWide },
  // With public content (the owner, 2026-12-02): "Continue without signing in" leads from System status, which only a signed-in caller
  // has, to the visitor's start page, and from a repository of the public project back to the same screen as a visitor.
  { id: 'session-ended-visitor', path: '/ui/admin/system', kinds: admins, walk: sessionEndVisitorWalk, expected: sessionEndExpected, only: narrowAndWide, de: true },
  { id: 'session-ended-visitor-same', path: `${O}/repositories/npm-open-source`, kinds: admins, walk: sessionEndVisitorSameWalk, expected: sessionEndExpected, only: narrowAndWide },
  { id: 'failure-malware-database', path: '/ui/admin/settings/malware', kinds: admins, walk: malwareDatabaseFailure, de: true },
  { id: 'failure-advisory-sources', path: '/ui/admin/advisory-sources', kinds: admins, walk: advisorySourceFailures, de: true },
  { id: 'failure-signature-root', path: '/ui/admin/settings/signatures', kinds: admins, walk: signatureRootFailure, de: true },
  { id: 'failure-signature-note', path: `${ver(P, manyVersionsPackage, signedVersions.invalid)}?tab=signatures`, kinds: ['plain'], walk: signatureNote, de: true },

  // The page and shell states no walk above opens (states.ts, R-UI-173, R-UI-175, Q-UI-1231 to Q-UI-1233). An overlay is taken at 1,440 and
  // 390 px, in dark at 1,440 px; what a person opens on a page (a section, a page of its own) at every width.
  // The shell's menus and notices, the same for every kind of user: theme, user menu and its language submenu; the maintenance mode and a
  // critical banner above a list; the banner on the sign-in page.
  { id: 'shell-menus', path: '/ui/projects', kinds: ['plain'], walk: shellMenus, only: narrowAndWide, states: overlays('user', 'language', 'scheme-toggled'), de: true },
  { id: 'shell-notices', path: `${P}/repositories`, kinds: ['plain'], walk: shellNotices, only: narrowAndWide, states: overlays('notices'), de: true },
  { id: 'login-notices', path: '/ui/login', kinds: ['anonymous'], walk: loginNotice, only: narrowAndWide, states: overlays('banner') },
  // The page menus of a project's Owner: a repository's More, the saved views of the packages and a view's menu, a CI mapping's row.
  { id: 'owner-menus', path: `${P}/repositories/npm-vendor`, kinds: ['power'], walk: ownerMenus, only: narrowAndWide, states: overlays('repository-more', 'views', 'view-menu', 'mapping-menu') },
  // The admin area's drawers no list walk opens, the owner's person search inside the tokens' drawer, two tokens selected with their
  // question, and the issued CI tokens of one project that a bulk revoke would take, with its question of the seed's one token.
  {
    id: 'admin-lists',
    path: '/ui/admin/system/jobs',
    kinds: ['admin'],
    walk: adminLists,
    only: narrowAndWide,
    states: overlays('jobs-filters', 'backups-filters', 'refusals-filters', 'owner-search', 'tokens-selected', 'tokens-revoke', 'issuances-matching', 'issuances-revoke'),
  },
  // Every closed section and fold of a page opened (R-UI-087's Details on demand): the pages whose sections no other walk opens.
  { id: 'admin-user-sections', path: '/ui/admin/users/sam', kinds: ['admin'], walk: everySection, states: sections },
  { id: 'admin-group-sections', path: `/ui/admin/groups/${group}`, kinds: ['admin'], walk: everySection, states: sections },
  { id: 'profile-sections', path: '/ui/user-settings/profile', kinds: ['admin'], walk: everySection, states: sections },
  { id: 'admin-settings-auth-sections', path: '/ui/admin/settings/auth', kinds: ['admin'], walk: everySection, states: sections, de: true },
  { id: 'admin-settings-general-sections', path: '/ui/admin/settings/general', kinds: ['admin'], walk: everySection, states: sections },
  { id: 'project-settings-sections', path: `${P}/settings`, kinds: ['power'], walk: everySection, states: sections },
  { id: 'admin-endpoint-sections', path: '/ui/admin/endpoints/default', kinds: ['admin'], walk: everySection, states: sections },
  { id: 'admin-ci-new-sections', path: '/ui/admin/ci/new', kinds: ['admin'], walk: everySection, states: sections },
  // The help of "Public issuer" tapped (R-CI-005): its criterion in both schemes, wide and narrow, in German too.
  {
    id: 'admin-ci-new-help',
    path: '/ui/admin/ci/new',
    kinds: ['admin'],
    walk: issuerPublicHelp,
    de: true,
    only: narrowAndWide,
    states: { 'public-help': { widths: narrowAndWide, dark: narrowAndWide } },
  },
  { id: 'repository-settings-ansible-sections', path: `${O}/repositories/collections/settings`, kinds: ['admin'], walk: everySection, states: sections },
  // A Debian repository's signing keys in the states with actions: the next key's certificate, its menu, a promotion that fails.
  {
    id: 'repository-settings-deb-keys',
    path: `${O}/repositories/${longDebKey}/settings`,
    kinds: ['admin'],
    walk: debianKeys,
    states: overlays('key-menu'),
    expected: [{ match: /^POST \/api\/v1\/projects\/[^/]+\/repositories\/[^/]+\/signing-keys\/promote answered 500$/, why: 'the promotion the walk answers as failed' }],
    notices: [{ match: /./, why: "the promotion's failure, which the walk answers in the browser" }],
  },
  // A Debian repository's index with a current, a pending and a failed suite (R-UI-291), answered in the browser: with its rebuild to the
  // administrator, the state alone to the auditor, who reads the configuration and may not manage it.
  { id: 'repository-settings-deb-index', path: `${O}/repositories/${longDebKey}/settings`, kinds: ['admin', 'auditor'], walk: debianIndex, de: true },
  // The suites a Debian remote holds with the end of life of their releases, and one that holds none yet (R-UI-291), answered in the browser.
  { id: 'repository-settings-deb-remote-index', path: `${O}/repositories/debian/settings`, kinds: ['admin'], walk: debianRemoteIndex, de: true },
  // An apk repository's keys, one key file per served key and the key id in the details (R-APK-011), and its index of two architecture
  // directories with their package counts (R-APK-022).
  { id: 'repository-settings-apk-keys', path: `${O}/repositories/${apkRepos.local}/settings`, kinds: ['admin'], walk: apkKeys, de: true },
  { id: 'repository-settings-apk-index', path: `${O}/repositories/${apkRepos.local}/settings`, kinds: ['admin'], walk: apkIndex, de: true },
  // A virtual apk repository merges its members at each request and keeps no index of its own (R-APK-018, Q-REPO-682): its sections
  // have no Indexes.
  { id: 'repository-settings-apk-virtual', path: `${O}/repositories/${apkRepos.virtual}/settings`, kinds: ['admin'], walk: allSections, de: true },
  // The rebuild of a build without an index state (R-UI-291, Q-UI-2407): a virtual Conda and a virtual RubyGems repository, answered in
  // the browser.
  { id: 'repository-settings-conda-index', path: `${O}/repositories/${condaRepos.virtual}/settings`, kinds: ['admin'], walk: indexRebuild(condaRepos.virtual, 'conda-index'), de: true },
  { id: 'repository-settings-rubygems-index', path: `${O}/repositories/${rubygemsRepos.virtual}/settings`, kinds: ['admin'], walk: indexRebuild(rubygemsRepos.virtual, 'rubygems-index'), de: true },
  // The pages of their own that no screen showed: a finding and its advisory, a finding under Security audit, a CI issuer, its claim
  // tester and mappings, a project's claim tester and mapping, a policy of a project and of the installation (seedPoliciesAndMappings).
  { id: 'finding', path: `${P}/vulnerabilities`, kinds: ['power'], walk: findingAndAdvisory },
  // A finding of an RPM remote whose advisory names its CVEs upstream (Q-VULN-391): the row CVEs, answered in the browser.
  { id: 'finding-rpm', path: `${P}/vulnerabilities`, kinds: ['power'], walk: rpmFinding, de: true },
  { id: 'security-finding', path: '/ui/security', kinds: ['auditor'], walk: securityFinding, only: narrowAndWide },
  // A dismissal that ends (R-VULN-031): the dialog's *Dismissed for* on an accepted risk and with a day; the dismissed findings whose status
  // reads *Dismissed until*, and such a finding's page.
  { id: 'finding-dismiss', path: `${P}/vulnerabilities`, kinds: ['admin'], walk: dismissFinding, de: true },
  { id: 'security-dismissed', path: '/ui/security?status=dismissed', kinds: ['auditor'], walk: dismissedFindings, de: true, tables: 'quader-vulnerability-report > quader-data-table' },
  { id: 'admin-ci-issuer', path: `/ui/admin/ci/${ciIssuer}`, kinds: ['admin'] },
  // The delegations of the issuer's mappings (R-CI-023, R-UI-035): the tab with two, the question of Delete, the empty tab, the form of
  // a new one and a narrowing the server refuses; the delegate's page, its editor with a refusal, a new mapping and the claim tester.
  { id: 'admin-ci-delegations', path: `/ui/admin/ci/${ciIssuer}?tab=delegations`, kinds: ['admin'], walk: delegationsTab, de: true, states: overlays('delete') },
  { id: 'admin-ci-delegations-empty', path: `/ui/admin/ci/${bitbucketIssuer}?tab=delegations`, kinds: ['admin'], de: true },
  { id: 'admin-ci-delegation-new', path: `/ui/admin/ci/${ciIssuer}/delegations/new`, kinds: ['admin'], de: true },
  {
    id: 'admin-ci-delegation-refused',
    path: `/ui/admin/ci/${ciIssuer}?tab=delegations`,
    kinds: ['admin'],
    walk: delegationRefused,
    de: true,
    expected: [{ match: /^PUT \/api\/v1\/ci\/issuers\/[^/]+\/delegations\/\S+ answered 409$/, why: 'the narrowing the walk refuses in the browser (Q-CI-96)' }],
    notices: [{ match: /./, why: 'the refused narrowing, the state the walk renders' }],
    states: overlays('refused'),
  },
  { id: 'delegate-ci', path: '/ui/ci', kinds: ['power'], de: true },
  {
    id: 'delegate-ci-editor',
    path: '/ui/ci',
    kinds: ['power'],
    walk: delegateEditor,
    de: true,
    expected: [{ match: /^PUT \/api\/v1\/ci\/issuers\/[^/]+\/mappings\/\S+ answered 403$/, why: 'the save outside the delegation the walk refuses in the browser (R-CI-023)' }],
    notices: [{ match: /./, why: 'the refused save, the state the walk renders' }],
    states: overlays('refused'),
  },
  { id: 'delegate-ci-new', path: '/ui/ci', kinds: ['power'], walk: delegateNew, de: true },
  // The grants that follow the job's subject (R-CI-024, Q-UI-1862 to Q-UI-1864): the disclosure of a new system mapping filled and
  // its save refused at its fields, the public issuer's note, a project's bound alone, the dry run's groups from a claim, an issued
  // token's marker and detail, and the CI view's note (renders/ci-derived.ts).
  {
    id: 'admin-ci-mapping-derived',
    path: `/ui/admin/ci/${privateIssuer}/mappings/new`,
    kinds: ['admin'],
    walk: derivedNew,
    de: true,
    expected: [{ match: /^POST \/api\/v1\/ci\/issuers\/[^/]+\/mappings answered 422$/, why: 'the save the walk refuses in the browser at its fields (R-CI-024)' }],
    notices: [{ match: /./, why: 'the refused save, the state the walk renders' }],
  },
  { id: 'admin-ci-mapping-derived-public', path: editorPaths.systemMapping, kinds: ['admin'], walk: derivedPublic, de: true },
  { id: 'project-ci-mapping-derived', path: editorPaths.projectMapping, kinds: ['admin'], walk: derivedProject, de: true },
  { id: 'admin-ci-test-derived', path: `/ui/admin/ci/${ciIssuer}/test`, kinds: ['admin'], walk: derivedTester, de: true },
  { id: 'admin-ci-issuances-derived', path: '/ui/admin/ci?tab=issuances', kinds: ['admin'], walk: derivedIssuances, de: true },
  { id: 'admin-ci-view-derived', path: '/ui/admin/ci', kinds: ['admin'], walk: derivedView, de: true },
  // A project's CI mappings as its Maintainer writes them (R-CI-019, Q-CI-97): the list with who created each mapping, and the
  // Maintainer's editor bounded by what it holds, its save refused as beyond its own rights (renders/ci-maintainer.ts).
  { id: 'project-ci-maintainer', path: `${P}/ci`, kinds: ['power'], walk: maintainerList, de: true },
  {
    id: 'project-ci-maintainer-editor',
    path: `${P}/ci`,
    kinds: ['power'],
    walk: maintainerEditor,
    de: true,
    expected: [{ match: /^PUT \/api\/v1\/projects\/[^/]+\/ci\/mappings\/\S+ answered 403$/, why: "the save beyond the Maintainer's own rights the walk refuses in the browser (Q-CI-98)" }],
    notices: [{ match: /./, why: 'the refused save, the state the walk renders' }],
    states: overlays('refused'),
  },
  // The project's Owner as an external user writes no mapping: New mapping unavailable with the reason, the editor read-only (Q-AUTHZ-428).
  { id: 'project-ci-external', path: `${P}/ci`, kinds: ['power'], walk: externalMappings, de: true, states: overlays('editor') },
  { id: 'delegate-ci-test', path: '/ui/ci', kinds: ['power'], walk: delegateTester },
  { id: 'admin-ci-issuer-states', path: `/ui/admin/ci/${ciIssuer}`, kinds: ['admin'], walk: issuerStates, states: { ...sections, ...overlays('mapping-menu') } },
  // The issuer as one of the Helm configuration: its mark and Delete issuer unavailable, the reason tapped (R-UI-270, renders/helm-fixed.ts).
  { id: 'admin-ci-issuer-configured', path: `/ui/admin/ci/${ciIssuer}?tab=settings`, kinds: ['admin'], walk: helmIssuer, de: true, states: overlays('delete') },
  { id: 'admin-ci-test', path: `/ui/admin/ci/${ciIssuer}/test`, kinds: ['admin'] },
  { id: 'admin-ci-mapping', path: editorPaths.systemMapping, kinds: ['admin'] },
  // The CI snippet for Terraform (R-CI-027, formats/terraform.md R-TF-009): the token of the bound host and init, then the sentence where
  // no host can be named (endpoints.md Q-EP-65420).
  {
    id: 'admin-ci-mapping-terraform',
    path: editorPaths.systemMapping,
    kinds: ['admin'],
    walk: ciSnippetTerraform,
    de: true,
    expected: [{ match: /^GET \/api\/v1\/ci\/issuers\/[^/]+\/snippets\/.* answered 409$/, why: 'the state nowhere, which the walk answers in the browser' }],
  },
  { id: 'admin-ci-mapping-new', path: `/ui/admin/ci/${ciIssuer}/mappings/new`, kinds: ['admin'] },
  // A new issuer of each CI system (R-UI-035, R-CI-031), and a Bitbucket mapping that writes with the note of R-CI-032 in its editor
  // and in the issuer's list; in German too.
  { id: 'admin-ci-new-systems', path: '/ui/admin/ci/new', kinds: ['admin'], walk: issuerSystems, de: true },
  { id: 'admin-ci-mapping-unconfirmed', path: editorPaths.bitbucketMapping, kinds: ['admin'], de: true },
  { id: 'admin-ci-issuer-unconfirmed', path: `/ui/admin/ci/${bitbucketIssuer}?tab=mappings`, kinds: ['admin'], de: true },
  // What every job of an issuer reads (R-CI-039, R-UI-035): the private issuer's section on as the seed stores it, its editor, its empty
  // grant refused and then corrected, and off (answered in the browser); a public issuer's section, which says why there is none; in German too.
  {
    id: 'admin-ci-issuer-every-job',
    path: `/ui/admin/ci/${privateIssuer}?tab=mappings`,
    kinds: ['admin'],
    walk: everyJobStates,
    de: true,
    expected: [
      { match: /^GET \/api\/v1\/ci\/issuers\/gitlab-onprem\/every-job answered 404$/, why: 'the state off, which the walk answers in the browser' },
      { match: /^PUT \/api\/v1\/ci\/issuers\/gitlab-onprem\/every-job answered 422$/, why: 'the emptied grant the walk saves, refused as the state refused (Q-UI-2578)' },
    ],
  },
  { id: 'admin-ci-issuer-every-job-public', path: `/ui/admin/ci/${ciIssuer}?tab=mappings`, kinds: ['admin'], de: true },
  // The pipeline picker of the mapping editor (R-UI-281, renders/ci-picker.ts): each step at GitHub, an empty search and a second page,
  // the provider's refusals, the connect bounce, and a writing pick on the Bitbucket issuer with the note of R-CI-032; in German too.
  { id: 'admin-ci-picker', path: `/ui/admin/ci/${githubIssuer}/mappings/new`, kinds: ['admin'], walk: pickerSteps, de: true },
  { id: 'admin-ci-picker-empty', path: `/ui/admin/ci/${githubIssuer}/mappings/new`, kinds: ['admin'], walk: pickerEmpty, de: true },
  {
    id: 'admin-ci-picker-errors',
    path: `/ui/admin/ci/${githubIssuer}/mappings/new`,
    kinds: ['admin'],
    walk: pickerErrors,
    de: true,
    expected: [{ match: /^GET \/api\/v1\/users\/me\/ci-accounts\/\S+\/browse\/tenants\S* answered 403$/, why: "GitHub's single sign-on, answered in the browser" }],
    notices: [{ match: /./, why: "the provider's refusal, which the walk answers in the browser" }],
  },
  {
    id: 'admin-ci-picker-bounce',
    path: `/ui/admin/ci/${githubIssuer}/mappings/new`,
    kinds: ['admin'],
    walk: pickerBounce,
    de: true,
    expected: [{ match: /^GET \/api\/v1\/users\/me\/ci-accounts\/\S+\/browse\/tenants\S* answered 409$/, why: 'an access the provider no longer takes, answered in the browser' }],
    notices: [{ match: /./, why: 'connect_required, which the walk answers in the browser' }],
  },
  { id: 'admin-ci-picker-gitlab', path: `/ui/admin/ci/${ciIssuer}/mappings/new`, kinds: ['admin'], walk: pickerGitLab, de: true },
  { id: 'admin-ci-picker-bitbucket', path: editorPaths.bitbucketMapping, kinds: ['admin'], walk: pickerBitbucket, de: true },
  { id: 'admin-ci-picker-setting', path: '/ui/admin/ci/new', kinds: ['admin'], walk: pickerSetting, de: true },
  // The provisioning pipelines (R-CI-040): the auditor reads them without Choose and Remove; the administrator's walk shows the page
  // empty as the seed holds none, then four choices answered in the browser, the dialog's pick at GitHub, More settings and the save's
  // warning.
  { id: 'admin-ci-provisioning', path: '/ui/admin/ci/provisioning', kinds: ['auditor'], de: true },
  {
    id: 'admin-ci-provisioning-rows',
    path: '/ui/admin/ci/provisioning',
    kinds: ['admin'],
    walk: provisioningRows,
    de: true,
    states: overlays('dialog', 'picked', 'more', 'saved'),
  },
  // The pipelines that administer a project (R-CI-041): its Owner's section of the project's CI page, empty as the seed holds none,
  // two choices answered in the browser, one whose Owner left, a job opened, the project's dialog and its pick at GitHub.
  {
    id: 'project-ci-provisioning',
    path: `${P}/ci`,
    kinds: ['power'],
    walk: projectProvisioningRows,
    de: true,
    states: overlays('dialog', 'picked'),
  },
  { id: 'project-ci-test', path: `${P}/ci/test`, kinds: ['power'] },
  // An inline grant over the Debian repository by package: the save's answer warns that APT, dnf and apk get no index (R-AUTHZ-045,
  // renders/states.ts indexWarningMapping).
  { id: 'project-ci-mapping-index-warning', path: editorPaths.projectMapping, kinds: ['power'], walk: indexWarningMapping, de: true, only: narrowAndWide },
  {
    id: 'project-ci-mapping',
    path: editorPaths.projectMapping,
    kinds: ['power'],
    walk: mappingStates,
    states: refusedStates,
    expected: [{ match: /^(PUT|PATCH) \/api\/v1\/projects\/[^/]+\/ci\/mappings\/\S+ answered 422$/, why: 'the save the walk refuses with problems' }],
  },
  {
    id: 'policy',
    path: editorPaths.policy,
    kinds: ['power'],
    walk: policyStates,
    states: refusedStates,
    expected: [{ match: /^PUT \/api\/v1\/projects\/[^/]+\/policies\/\S+ answered 422$/, why: 'the save the walk refuses with problems' }],
    notices: [{ match: /./, why: 'the refused save, which the walk answers in the browser' }],
  },
  { id: 'admin-permission', path: editorPaths.instancePolicy, kinds: ['admin'], walk: openedAndSections, states: sections },
  // Explain access (R-UI-028): the question as it opens, a publish allowed, one refused by the name's owner, a CI mapping's
  // conditional grant and a token's scope; a user's page with Explain access; a project policy with Test this policy beside Save.
  { id: 'explain', path: '/ui/admin/permissions/explain', kinds: ['admin'], walk: explainAnswers, de: true },
  { id: 'admin-user-explain', path: '/ui/admin/users/sam', kinds: ['admin'], walk: userExplainAccess, de: true },
  // The rest of the explainer (Q-UI-1812 to Q-UI-1816): who has access to a repository asked alone; the no-access state of a repository
  // page, a reader's without and an administrator's with Explain access, its 403 answered in the browser; a file's Details at Access; the
  // claim tester's matched mapping with Explain access.
  { id: 'explain-holders', path: holdersPath, kinds: ['admin'], walk: holdersListed, de: true },
  {
    id: 'no-access',
    path: `${P}/repositories/${noAccessKey}`,
    kinds: ['plain', 'admin'],
    walk: noAccessStates,
    de: true,
    expected: [
      { match: new RegExp(`^GET /api/v1/projects/[^/]+/repositories/${noAccessKey}(/\\S*)?(\\?\\S*)? answered (403|404)$`), why: 'the repository no one may read: the state the screen shows' },
    ],
  },
  { id: 'file-access', path: `${P}/repositories/assets/files/README.md`, kinds: ['admin'], walk: fileAccess, de: true },
  { id: 'ci-test-explain', path: `/ui/admin/ci/${ciIssuer}/test`, kinds: ['admin'], walk: testerExplain, de: true },
  { id: 'policy-test', path: editorPaths.policy, kinds: ['admin'], de: true },
  // Delegated policy management (R-AUTHZ-025): the power user, a Developer of the other project, manages the entries of one of its
  // policies (the list answers it that one, the editor lets it change who is in it within its rule), and as the main project's Owner it
  // names a manager by ticking manage.
  { id: 'policy-delegate-list', path: `/ui/projects/${otherProject}/policies`, kinds: ['power'], de: true },
  { id: 'policy-delegate', path: editorPaths.delegatedPolicy, kinds: ['power'], walk: delegateStates, de: true },
  { id: 'policy-manager', path: editorPaths.policy, kinds: ['power'], walk: managerNamed, de: true },
  // The Bastion's web interface (R-UI-230), against the profile's Bastion.
  ...bastionScreens,
];
