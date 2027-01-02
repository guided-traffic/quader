package profile

import "github.com/guided-traffic/quader/internal/ci/claims"

// The table of R-CI-031, R-CI-033 and R-CI-034. Every entry names its sources in its fixture.

func gitlab() Profile {
	return Profile{
		ID: KindGitLab, Kind: KindGitLab, Title: "GitLab",
		Hosts: []Host{
			{ID: "gitlab.com", Template: "https://gitlab.com", Public: true},
			{ID: "self-managed", Template: "https://{host}", Param: "host"},
		},
		Roles: claims.Roles{
			TenantID: ref("namespace_id"), RepositoryID: ref("project_id"), RepositoryPath: ref("project_path"),
			Ref: ref("ref"), RefType: ref("ref_type"), Protection: ref("ref_protected"), Environment: ref("environment"),
			RunID: ref("pipeline_id"), JobID: ref("job_id"), ActorID: ref("user_id"), ActorLogin: ref("user_login"),
			Event: ref("pipeline_source"), Workflow: ref("ci_config_ref_uri"), SHA: ref("sha"),
			Fork:    []string{"project_id", "job_project_id", "source_project_id"},
			Mutable: []string{"user_login", "user_email"},
			Job: []string{
				"namespace_path", "job_project_id", "job_project_path", "job_namespace_id", "job_namespace_path",
				"source_project_path", "ref_path", "environment_protected", "deployment_tier", "environment_action", "project_visibility",
			},
			Extra: []string{"runner_id", "runner_environment"},
		},
		PinClaims: []string{"project_id", "namespace_id", "job_project_id", "job_namespace_id"},
		// job_project_id is required so the fork guard can compare it with project_id (R-CI-012, Q-CI-109): a GitLab before
		// 18.4 does not send it, and its fork pipeline in the parent could not be told apart.
		RequiredClaims: []string{
			"iss", "aud", "exp", "iat", "jti", "sub", "project_id", "namespace_id", "project_path", "namespace_path",
			"ref", "ref_type", "ref_protected", "pipeline_source", "pipeline_id", "job_id", "user_id", "user_login", "job_project_id",
		},
		PublicIssuer: true, RefFormat: RefBare, Snippet: "gitlab-ci",
		Suggestions: sugg(
			"project_id", "The project's immutable ID.",
			"namespace_id", "The group's immutable ID.",
			"project_path", "The project's path; follows renames.",
			"namespace_path", "The group's path; follows renames.",
			"ref", "The branch or tag name.",
			"ref_type", "branch or tag.",
			"ref_protected", "true on a protected branch or tag.",
			"environment", "The job's environment.",
			"environment_protected", "true for a protected environment.",
			"pipeline_source", "What started the pipeline: push, web, schedule, merge_request_event, …",
			"job_project_id", "The ID of the project that runs the job.",
			"user_login", "The user who started the pipeline; users can change it.",
			"runner_environment", "gitlab-hosted or self-hosted.",
			"sub", "project_path:…:ref_type:…:ref:…",
		),
		Fixture: fixture("gitlab"),
	}
}

func github() Profile {
	return Profile{
		ID: KindGitHub, Kind: KindGitHub, Title: "GitHub Actions",
		Hosts: []Host{
			{ID: "github.com", Template: "https://token.actions.githubusercontent.com", Public: true},
			{ID: "enterprise-cloud", Template: "https://token.actions.githubusercontent.com/{slug}", Param: "slug"},
			{ID: "ghe.com", Template: "https://token.actions.{subdomain}.ghe.com", Param: "subdomain"},
			{ID: "enterprise-server", Template: "https://{host}/_services/token", Param: "host"},
		},
		Roles: claims.Roles{
			TenantID: ref("repository_owner_id"), RepositoryID: ref("repository_id"), RepositoryPath: ref("repository"),
			Ref: ref("ref"), RefType: ref("ref_type"), Protection: ref("ref_protected"), Environment: ref("environment"),
			RunID: ref("run_id"), JobID: ref("check_run_id"), ActorID: ref("actor_id"), ActorLogin: ref("actor"),
			Event: ref("event_name"), Workflow: ref("workflow_ref"), SHA: ref("sha"),
			// pull_request_target runs with the base repository's identity while it may check out a fork's code (Q-CI-110).
			ForkEvents: []string{"pull_request_target"},
			Mutable:    []string{"actor"},
			Job: []string{
				"repository_owner", "enterprise", "enterprise_id", "repository_visibility", "run_number", "run_attempt",
				"workflow", "job_workflow_ref", "head_ref", "base_ref",
			},
			Extra: []string{"runner_environment"},
		},
		PinClaims: []string{"repository_id", "repository_owner_id", "enterprise_id"},
		RequiredClaims: []string{
			"iss", "sub", "aud", "exp", "iat", "jti", "repository", "repository_id", "repository_owner",
			"repository_owner_id", "ref", "ref_type", "event_name", "run_id",
		},
		SingleUse: true, PublicIssuer: true, RefFormat: RefFull, Snippet: "github-actions",
		Suggestions: sugg(
			"repository_id", "The repository's immutable ID.",
			"repository_owner_id", "The organization's or user's immutable ID.",
			"enterprise_id", "The enterprise's immutable ID.",
			"repository", "owner/name; follows renames.",
			"ref", "The full ref: refs/heads/main, refs/tags/v1.",
			"ref_type", "branch or tag.",
			"ref_protected", "true on a protected branch.",
			"environment", "The job's environment.",
			"event_name", "What started the workflow: push, workflow_dispatch, pull_request, …",
			"job_workflow_ref", "The reusable workflow the job runs.",
			"workflow_ref", "The workflow file and ref.",
			"actor", "The user who started the run; users can change it.",
			"runner_environment", "github-hosted or self-hosted.",
			"sub", "repo:owner/name:…",
		),
		Fixture: fixture("github"),
	}
}

func bitbucket() Profile {
	return Profile{
		ID: KindBitbucket, Kind: KindBitbucket, Title: "Bitbucket Pipelines",
		Hosts: []Host{
			{ID: "bitbucket.org", Template: "https://api.bitbucket.org/2.0/workspaces/{workspace}/pipelines-config/identity/oidc", Param: "workspace"},
		},
		Roles: claims.Roles{
			TenantID: ref("workspaceUuid"), RepositoryID: ref("repositoryUuid"), Ref: ref("branchName"),
			RunID: ref("pipelineRunUuid"), JobID: ref("stepUuid"), Workflow: ref("pipelineUuid"),
		},
		PinClaims:          []string{"repositoryUuid", "workspaceUuid"},
		RequiredClaims:     []string{"iss", "aud", "exp", "iat", "sub", "workspaceUuid", "repositoryUuid"},
		PublicIssuer:       true,
		ToleratedAudiences: []string{"ari:cloud:bitbucket::workspace/*"},
		RefFormat:          RefBare, Snippet: "bitbucket-pipelines",
		Suggestions: sugg(
			"repositoryUuid", "The repository's immutable UUID, with braces.",
			"workspaceUuid", "The workspace's immutable UUID, with braces.",
			"branchName", "The branch name.",
			"pipelineUuid", "The pipeline.",
			"sub", "{repositoryUuid}:{stepUuid}",
		),
		Fixture: fixture("bitbucket"),
	}
}

func forgejo() Profile {
	return Profile{
		ID: "forgejo", Kind: KindGeneric, Title: "Forgejo and Codeberg",
		Hosts: []Host{
			{ID: "codeberg.org", Template: "https://codeberg.org/api/actions", Public: true},
			{ID: "self-managed", Template: "https://{host}/api/actions", Param: "host"},
		},
		Roles: claims.Roles{
			TenantID: ref("repository_owner_id"), RepositoryID: ref("repository_id"), RepositoryPath: ref("repository"),
			Ref: ref("ref"), RefType: ref("ref_type"), Protection: ref("ref_protected"), RunID: ref("run_id"),
			ActorID: ref("actor_id"), ActorLogin: ref("actor"), Event: ref("event_name"), Workflow: ref("workflow_ref"), SHA: ref("sha"),
			// As on GitHub (Q-CI-110).
			ForkEvents: []string{"pull_request_target"},
			Mutable:    []string{"actor"},
			Job:        []string{"repository_owner", "run_number", "run_attempt", "workflow", "base_ref"},
		},
		PinClaims:      []string{"repository_id", "repository_owner_id"},
		RequiredClaims: []string{"iss", "aud", "exp", "iat", "sub", "repository_id", "repository_owner_id", "ref", "ref_type", "event_name"},
		PublicIssuer:   true, RefFormat: RefFull,
		Suggestions: sugg(
			"repository_id", "The repository's immutable ID.",
			"repository_owner_id", "The owner's immutable ID.",
			"ref", "The full ref: refs/heads/main.",
			"ref_protected", "true on a protected branch.",
			"event_name", "What started the run.",
		),
		Fixture: fixture("forgejo"),
	}
}

func jenkins() Profile {
	return Profile{
		ID: "jenkins", Kind: KindGeneric, Title: "Jenkins",
		Hosts: []Host{{ID: "self-managed", Template: "https://{host}/oidc", Param: "host"}},
		Roles: claims.Roles{
			RepositoryID: ref("sub"), RepositoryPath: ref("job_name"), Ref: ref("branch"), RunID: ref("build_number"),
		},
		PinClaims:      []string{},
		RequiredClaims: []string{"iss", "aud", "exp", "iat", "sub", "branch", "build_number"},
		RefFormat:      RefBare,
		Suggestions: sugg(
			"sub", "The job's URL.",
			"job_name", "The job's full name, from the recommended claim template.",
			"branch", "The branch, from the recommended claim template.",
		),
		Fixture: fixture("jenkins"),
	}
}

func circleci() Profile {
	return Profile{
		ID: "circleci", Kind: KindGeneric, Title: "CircleCI",
		Hosts: []Host{{ID: "circleci.com", Template: "https://oidc.circleci.com/org/{organization}", Param: "organization"}},
		Roles: claims.Roles{
			TenantID: ref("oidc.circleci.com/org-id"), RepositoryID: ref("oidc.circleci.com/project-id"),
			RepositoryPath: ref("oidc.circleci.com/checkout-source"), Ref: ref("oidc.circleci.com/checkout-ref"),
			RunID: ref("oidc.circleci.com/pipeline-id"), JobID: ref("oidc.circleci.com/job-id"), Workflow: ref("oidc.circleci.com/workflow-id"),
			SubjectActor: "user",
			Job:          []string{"oidc.circleci.com/ssh-rerun", "oidc.circleci.com/context-ids", "oidc.circleci.com/config-source", "oidc.circleci.com/config-ref"},
		},
		PinClaims:      []string{"oidc.circleci.com/project-id", "oidc.circleci.com/org-id"},
		RequiredClaims: []string{"iss", "aud", "exp", "iat", "sub", "oidc.circleci.com/org-id", "oidc.circleci.com/project-id"},
		PublicIssuer:   true, RefFormat: RefFull,
		Suggestions: sugg(
			"oidc.circleci.com/project-id", "The project's immutable ID.",
			"oidc.circleci.com/checkout-ref", "The full ref: refs/heads/main.",
			"oidc.circleci.com/ssh-rerun", "true when a person has a shell in the job; a write mapping should require false.",
			"oidc.circleci.com/context-ids", "The contexts the job uses.",
		),
		Fixture: fixture("circleci"),
	}
}

func buildkite() Profile {
	return Profile{
		ID: "buildkite", Kind: KindGeneric, Title: "Buildkite",
		Hosts: []Host{{ID: "buildkite.com", Template: "https://agent.buildkite.com", Public: true}},
		Roles: claims.Roles{
			TenantID: ref("organization_id"), RepositoryID: ref("pipeline_id"), RepositoryPath: ref("pipeline_slug"),
			Ref: ref("build_branch"), RunID: ref("build_id"), JobID: ref("job_id"), Event: ref("build_source"), SHA: ref("build_commit"),
			Job:   []string{"organization_slug", "build_number", "build_tag", "step_key"},
			Extra: []string{"agent_id", "runner_environment"},
		},
		PinClaims:      []string{"pipeline_id", "organization_id"},
		RequiredClaims: []string{"iss", "aud", "exp", "iat", "sub", "jti", "organization_id", "pipeline_id", "build_branch"},
		SingleUse:      true, PublicIssuer: true, RefFormat: RefBare,
		Suggestions: sugg(
			"pipeline_id", "The pipeline's immutable ID.",
			"organization_id", "The organization's immutable ID.",
			"build_branch", "The branch.",
			"build_source", "What started the build: ui, api, webhook, trigger_job, schedule.",
		),
		Fixture: fixture("buildkite"),
	}
}

func entra() Profile {
	return Profile{
		ID: "entra", Kind: KindGeneric, Title: "Azure DevOps via Microsoft Entra",
		Hosts: []Host{{ID: "login.microsoftonline.com", Template: "https://login.microsoftonline.com/{tenant}/v2.0", Param: "tenant"}},
		Roles: claims.Roles{
			TenantID: ref("tid"), RepositoryID: ref("oid"), Identity: []claims.ClaimRef{ref("oid")},
			Job: []string{"azp", "idtyp", "ver"},
		},
		PinClaims:        []string{"oid", "azp", "tid"},
		RequiredClaims:   []string{"iss", "aud", "exp", "iat", "sub", "tid", "oid", "azp"},
		AudienceRequired: true,
		RefFormat:        RefBare,
		Suggestions: sugg(
			"oid", "The service principal's immutable object ID.",
			"azp", "The client application's ID.",
			"tid", "The tenant's ID.",
		),
		Fixture: fixture("entra"),
	}
}

func kubernetes() Profile {
	ns := ref("kubernetes.io", "namespace")
	sa := ref("kubernetes.io", "serviceaccount", "uid")
	return Profile{
		ID: "kubernetes", Kind: KindGeneric, Title: "Kubernetes service accounts (Tekton, Argo Workflows)",
		Hosts: []Host{{ID: "cluster", Template: "https://{host}", Param: "host"}},
		Roles: claims.Roles{
			TenantID: ns, RepositoryID: sa, RepositoryPath: ref("sub"), Identity: []claims.ClaimRef{ns, sa},
		},
		PinClaims:      []string{},
		RequiredClaims: []string{"iss", "aud", "exp", "iat", "sub", "kubernetes.io"},
		RefFormat:      RefBare,
		Suggestions: sugg(
			"kubernetes.io", "The namespace, the service account and the pod, as a path: kubernetes.io → namespace.",
			"sub", "system:serviceaccount:<namespace>:<name>",
		),
		Fixture: fixture("kubernetes"),
	}
}
