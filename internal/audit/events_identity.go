package audit

// The identity events of R-AUTH-041: tokens, users, groups, service accounts and
// the runtime authentication settings. The login events (auth.*, cli_login.*)
// are registered by the login area. The journal flag follows the table of
// R-AUTH-041: an event that removes access or updates an access-bearing object.
// A disable or deletion that revokes a principal's tokens records one
// token.revoked per token besides its own event (Q-AUTH-198).
//
// The data schemas describe Event.Details. No schema has a field for a secret: a
// token value, a hash, a session secret or a password never appears in an event.

// Names of the identity events, for the producers.
const (
	EventTokenCreated       = "token.created"
	EventTokenRotated       = "token.rotated"
	EventTokenRevoked       = "token.revoked"
	EventTokenExpiring      = "token.expiring" //nolint:gosec // G101: an event name, not a credential
	EventTokenRejected      = "token.rejected"
	EventUserCreated        = "user.created"
	EventUserUpdated        = "user.updated"
	EventUserRenamed        = "user.renamed"
	EventUserRenameConflict = "user.rename_conflict"
	EventUserDisabled       = "user.disabled"
	EventUserEnabled        = "user.enabled"
	// EventUserExternalChanged is a change of the external flag of a user (R-AUTH-044): before and after. Setting the flag narrows
	// what the user reads, so the event is journaled (R-AUTH-041).
	EventUserExternalChanged = "user.external_changed"
	EventUserDeleted         = "user.deleted"
	EventUserDormancyWarning = "user.dormancy_warning"
	EventUserAvatarSet       = "user.avatar.set"
	EventUserAvatarRemoved   = "user.avatar.removed"
	EventUserGroupsSynced    = "user.groups.synced"
	// EventUserGroupsClaimMiss records that an identity's group claim went missing, or missing for another reason (outcome
	// warning); EventUserGroupsClaimBack that it is usable again. Neither is written while the state stays (Q-AUTH-400).
	EventUserGroupsClaimMiss = "user.groups.claim_missing"
	EventUserGroupsClaimBack = "user.groups.claim_returned"
	// EventUserGroupsSkipped records that results of a provider's group rules were no valid group name and gave no
	// membership (outcome warning). It is written when an identity's set of skipped results changes to another set that is
	// not empty, not at every sign-in (R-AUTH-008, Q-AUTH-422).
	EventUserGroupsSkipped   = "user.groups.result_skipped"
	EventGroupCreated        = "group.created"
	EventGroupUpdated        = "group.updated"
	EventGroupDeleted        = "group.deleted"
	EventGroupMembersChanged = "group.members.changed"
	// EventGroupExternalChanged is a change of a group's switch that marks its members external (R-AUTH-044): before and after.
	// Turning it on narrows what every member reads, so the event is journaled (R-AUTH-041); the members are not each logged.
	EventGroupExternalChanged = "group.external_changed"
	EventSACreated            = "serviceaccount.created"
	EventSAUpdated            = "serviceaccount.updated"
	EventSADisabled           = "serviceaccount.disabled"
	EventSADeleted            = "serviceaccount.deleted"
	// The technical tokens of a service account (R-AUTH-045): a named line of secrets with a stable ID.
	EventTechnicalTokenCreated = "technicaltoken.created"
	EventTechnicalTokenUpdated = "technicaltoken.updated"
	EventTechnicalTokenDeleted = "technicaltoken.deleted"
	EventSettingsAuthChanged   = "settings.auth.changed"
)

// JSON Schema fragments shared by several events. Every array declares maxItems (R-OPS-014).
const (
	eventSchemaMemberships    = `{"type":"array","maxItems":1000,"items":{"type":"object","properties":{"member":{"type":"string"},"memberId":{"type":"string"},"source":{"type":"string"}},"required":["member","memberId","source"]}}`
	eventSchemaNames          = `{"type":"array","maxItems":1000,"items":{"type":"string"}}`
	eventSchemaScope          = `{"type":"object"}`
	eventSchemaSettingsValues = `{"type":"object","properties":{"patDefaultTTLSeconds":{"type":["integer","null"]},"patMaxTTLSeconds":{"type":["integer","null"]},"satDefaultTTLSeconds":{"type":["integer","null"]},"satMaxTTLSeconds":{"type":["integer","null"]},"expiryNoticeSeconds":{"type":["integer","null"]}}}`
)

func init() {
	token := func(name string, mode Mode, journal Journal, schema string) {
		Register(EventType{Name: name, Category: CategoryToken, Mode: mode, Webhook: true, Journal: journal, Schema: schema})
	}
	ident := func(name string, journal Journal, schema string) {
		Register(EventType{Name: name, Category: CategoryIdentity, Mode: Transactional, Webhook: true, Journal: journal, Schema: schema})
	}

	token(EventTokenCreated, Transactional, NoJournal, `{"type":"object","properties":{`+
		`"type":{"type":"string","enum":["pat","sat","cit","bst","olk"]},"owner":{"type":"string"},"scope":`+eventSchemaScope+`,`+
		`"expiresAt":{"type":["string","null"]},"createdVia":{"type":"string"},"description":{"type":"string"},"derivedFrom":{"type":"string"},`+
		`"technicalToken":{"type":"string"},"rotatedFrom":{"type":"string"},`+
		`"project":{"type":"string"},"bastion":{"type":"string"},"tokenId":{"type":"string"},"ciIssuer":{"type":"string"},"ciMappings":`+eventSchemaNames+`,"ciClaims":{"type":"object"},`+
		`"fingerprint":{"type":"string"}}}`)
	token(EventTokenRotated, Transactional, JournalRevocation, `{"type":"object","properties":{`+
		`"predecessor":{"type":"string"},"overlapSeconds":{"type":"integer"},"predecessorExpiresAt":{"type":["string","null"]}}}`)
	token(EventTokenRevoked, Transactional, JournalRevocation, `{"type":"object","properties":{`+
		`"reason":{"type":"string"},"cascaded":`+eventSchemaNames+`,"owner":{"type":"string"},"project":{"type":"string"},"technicalToken":{"type":"string"},`+
		`"bastion":{"type":"string"},"tokenId":{"type":"string"},"fingerprint":{"type":"string"}}}`)
	token(EventTokenExpiring, Transactional, NoJournal, `{"type":"object","properties":{`+
		`"owner":{"type":"string"},"hint":{"type":"string"},"description":{"type":"string"},"expiresAt":{"type":"string"}}}`)
	token(EventTokenRejected, Async, NoJournal, `{"type":"object","properties":{`+
		`"reason":{"type":"string","enum":["revoked","expired","endpoint_not_accepted"]},"hint":{"type":"string"},"owner":{"type":"string"},`+
		`"refusal":{"type":"string","enum":["token_type","token_binding"]},"tokenType":{"type":"string"}}}`)

	userSource := `"source":{"type":"string","enum":["jit","admin","scim","dormancy","admin-cli"]}`
	ident(EventUserCreated, NoJournal, `{"type":"object","properties":{`+userSource+`,"provider":{"type":"string"}}}`)
	// Every update carries the providers whose pending identity link it removed, an empty list when it removed none: a
	// type that cannot be written without its entry cannot drop a narrowing by a bug (Q-AUTH-205).
	// identitiesAdded names each login an administrator's change added: the provider, and the subject when one was given (Q-AUTHZ-550);
	// originBefore is the origin of an account SCIM took over.
	ident(EventUserUpdated, JournalRevocation, `{"type":"object","properties":{`+userSource+`,"fields":`+eventSchemaNames+`,"originBefore":{"type":"string"},`+
		`"identitiesAdded":{"type":"array","maxItems":100,"items":{"type":"object","required":["provider"],"properties":{"provider":{"type":"string"},"subject":{"type":"string"}}}}}}`)
	ident(EventUserRenamed, NoJournal, `{"type":"object","properties":{`+userSource+`,"from":{"type":"string"},"to":{"type":"string"}}}`)
	ident(EventUserRenameConflict, NoJournal, `{"type":"object","properties":{`+userSource+`,"wanted":{"type":"string"}}}`)
	ident(EventUserDisabled, JournalRevocation, `{"type":"object","properties":{`+userSource+`,`+
		`"reason":{"type":"string"},"note":{"type":"string","maxLength":1024},"tokensRevoked":{"type":"integer"},"sessionsEnded":{"type":"integer"}}}`)
	ident(EventUserEnabled, NoJournal, `{"type":"object","properties":{`+userSource+`}}`)
	ident(EventUserExternalChanged, JournalRevocation, `{"type":"object","properties":{`+userSource+`,`+
		`"before":{"type":"boolean"},"after":{"type":"boolean"}},"required":["before","after"]}`)
	ident(EventUserDeleted, JournalRevocation, `{"type":"object","properties":{`+userSource+`,`+
		`"tokensDeleted":{"type":"integer"},"sessionsEnded":{"type":"integer"},"membershipsDeleted":{"type":"integer"},"identitiesDeleted":{"type":"integer"}}}`)
	// The avatar of a user (R-API-055): the image is the stored icon, named by its digest; no event holds image bytes.
	avatarSource := `"source":{"type":"string","enum":["self","admin"]}`
	ident(EventUserAvatarSet, NoJournal, `{"type":"object","properties":{`+avatarSource+`,"sha256":{"type":"string"},"size":{"type":"integer"},`+avatarChange+`}}`)
	ident(EventUserAvatarRemoved, NoJournal, `{"type":"object","properties":{`+avatarSource+`,"sha256":{"type":"string"}}}`)
	ident(EventUserDormancyWarning, NoJournal, `{"type":"object","properties":{"deadline":{"type":"string"}}}`)
	ident(EventUserGroupsSynced, JournalRevocation, `{"type":"object","properties":{`+
		`"provider":{"type":"string"},"added":`+eventSchemaNames+`,"removed":`+eventSchemaNames+`,"externalAdded":{"type":"boolean"}}}`)
	claimReason := `{"type":"string","enum":["absent","wrong_type","overage"]}`
	onMissing := `"onMissingClaim":{"type":"string","enum":["clear","keep"]}`
	Register(EventType{
		Name: EventUserGroupsClaimMiss, Category: CategoryIdentity, Mode: Transactional, Webhook: true,
		Schema: `{"type":"object","properties":{"provider":{"type":"string"},"reason":` + claimReason + `,"previousReason":` + claimReason + `,` +
			onMissing + `}}`,
	})
	Register(EventType{
		Name: EventUserGroupsClaimBack, Category: CategoryIdentity, Mode: Transactional, Webhook: true,
		Schema: `{"type":"object","properties":{"provider":{"type":"string"},"reason":` + claimReason + `,"missingSince":{"type":"string"},` +
			onMissing + `}}`,
	})
	// skipped holds at most 20 of the names, each cut to 128 characters; count is how many there were.
	Register(EventType{
		Name: EventUserGroupsSkipped, Category: CategoryIdentity, Mode: Transactional, Webhook: true,
		Schema: `{"type":"object","properties":{"provider":{"type":"string"},` +
			`"skipped":{"type":"array","maxItems":20,"items":{"type":"string","maxLength":128}},"count":{"type":"integer"}}}`,
	})

	ident(EventGroupCreated, NoJournal, `{"type":"object","properties":{"origin":{"type":"string"},"autoJoin":{"type":"boolean"},"members":`+eventSchemaNames+`}}`)
	// The entry carries the auto-join flag before and after on every update, not
	// only when the update clears it: clearing it ends the group's grants for the
	// users created afterwards (R-AUTH-019), an unchanged value is a no-op for the
	// replay, and a producer that always supplies the entry cannot drop the
	// narrowing by a bug (Q-AUTH-198, as Q-AUTH-18 for the anonymous switch).
	ident(EventGroupUpdated, JournalRevocation, `{"type":"object","properties":{"fields":`+eventSchemaNames+`}}`)
	// membersExternal is present and true when the group marks its members external (R-AUTH-044): an addition then narrows too, and the
	// deletion makes them internal.
	ident(EventGroupDeleted, JournalRevocation, `{"type":"object","properties":{"membershipsDeleted":{"type":"integer"},"membersExternal":{"type":"boolean"}}}`)
	ident(EventGroupMembersChanged, JournalRevocation, `{"type":"object","properties":{`+
		`"added":`+eventSchemaMemberships+`,"removed":`+eventSchemaMemberships+`,"membersExternal":{"type":"boolean"}}}`)
	ident(EventGroupExternalChanged, JournalRevocation, `{"type":"object","properties":{"before":{"type":"boolean"},"after":{"type":"boolean"}},"required":["before","after"]}`)

	// project is the key of the project of a project or repository service account (Q-AUTHZ-169), absent for a global one;
	// level is instance, project or repository, repository the key of a repository's account (R-AUTH-046); actions are the
	// actions of a repository's account on its repository, on its creation and on a change of them (R-AUTHZ-039).
	// serviceaccount.updated carries the actions before and after in its journal entry, so a restore replays a narrowing of
	// them (R-AUTHZ-031); moved names the account's old and new name when its repository moved to another project.
	saPlace := `"project":{"type":"string"},"level":{"type":"string","enum":["instance","project","repository"]},"repository":{"type":"string"}`
	ident(EventSACreated, NoJournal, `{"type":"object","properties":{"source":{"type":"string"},"admin":{"type":"boolean"},"actions":`+eventSchemaNames+`,`+saPlace+`}}`)
	ident(EventSAUpdated, JournalRevocation, `{"type":"object","properties":{"fields":`+eventSchemaNames+`,"actions":`+eventSchemaNames+`,`+
		`"moved":{"type":"object","properties":{"from":{"type":"string"},"to":{"type":"string"}}},`+saPlace+`}}`)
	ident(EventSADisabled, JournalRevocation, `{"type":"object","properties":{"tokensRevoked":{"type":"integer"},`+saPlace+`}}`)
	ident(EventSADeleted, JournalRevocation, `{"type":"object","properties":{"tokensDeleted":{"type":"integer"},"membershipsDeleted":{"type":"integer"},`+
		`"repositoryDeleted":{"type":"boolean"},`+saPlace+`}}`)

	// The technical tokens of R-AUTH-045: account is the account's reference (sa:…), technicalToken the token's ID, name its
	// name. Its secrets are recorded by token.created and token.revoked, which carry technicalToken too; those are journaled.
	technical := `{"type":"object","properties":{"account":{"type":"string"},"technicalToken":{"type":"string"},"name":{"type":"string"},` +
		`"fields":` + eventSchemaNames + `,"secretsRevoked":{"type":"integer"},` + saPlace + `}}`
	ident(EventTechnicalTokenCreated, NoJournal, technical)
	ident(EventTechnicalTokenUpdated, NoJournal, technical)
	ident(EventTechnicalTokenDeleted, NoJournal, technical)

	// The entry carries the two runtime maxima before and after on every change, not only when the change sets
	// them: an unchanged value is a no-op for the replay comparator (R-AUTH-041), and a producer that always
	// supplies the entry cannot drop a narrowing by a bug (Q-AUTH-18).
	Register(EventType{
		Name: EventSettingsAuthChanged, Category: CategoryConfig, Mode: Transactional, Webhook: true,
		Journal: JournalRevocation, Schema: `{"type":"object","properties":{"before":` + eventSchemaSettingsValues + `,"after":` + eventSchemaSettingsValues + `}}`,
	})
}
