/*
 * The names of the CI systems, their hosts and the values a host's issuer URL takes, in the screen's language (R-UI-035,
 * R-UI-214). The profiles of `GET /api/v1/ci/profiles` name them by ID; a product's own name stays as it is written.
 */

/** The CI system of a kind. */
export function ciKindLabel(kind: string): string {
  switch (kind) {
    case 'gitlab':
      return 'GitLab';
    case 'github':
      return 'GitHub Actions';
    case 'bitbucket':
      return 'Bitbucket Pipelines';
    default:
      return $localize`:@@ci.system.other:Other CI system`;
  }
}

/** The page title of a new issuer of a kind: it names the thing (CLAUDE.md, "New GitHub issuer"). */
export function ciNewIssuerTitle(kind: string): string {
  switch (kind) {
    case 'gitlab':
      return $localize`:@@ci.create.heading-gitlab:New GitLab issuer`;
    case 'github':
      return $localize`:@@ci.create.heading-github:New GitHub issuer`;
    case 'bitbucket':
      return $localize`:@@ci.create.heading-bitbucket:New Bitbucket issuer`;
    default:
      return $localize`:@@ci.create.heading-generic:New issuer of another CI system`;
  }
}

/** A recipe of a generic issuer; `title` is the server's name for a recipe this screen does not know. */
export function ciRecipeLabel(id: string, title: string): string {
  switch (id) {
    case 'forgejo':
      return 'Forgejo, Codeberg';
    case 'jenkins':
      return 'Jenkins';
    case 'circleci':
      return 'CircleCI';
    case 'buildkite':
      return 'Buildkite';
    case 'entra':
      return $localize`:@@ci.recipe.entra:Azure DevOps through Microsoft Entra`;
    case 'kubernetes':
      return $localize`:@@ci.recipe.kubernetes:Kubernetes service accounts (Tekton, Argo Workflows)`;
    default:
      return title;
  }
}

/** A host of a profile. */
export function ciHostLabel(id: string): string {
  switch (id) {
    case 'self-managed':
      return $localize`:@@ci.host.self-managed:Your own instance`;
    case 'enterprise-cloud':
      return $localize`:@@ci.host.enterprise-cloud:Enterprise Cloud with its own issuer`;
    case 'ghe.com':
      return $localize`:@@ci.host.ghe:Enterprise Cloud with data residency (GHE.com)`;
    case 'enterprise-server':
      return $localize`:@@ci.host.enterprise-server:Enterprise Server`;
    case 'cluster':
      return $localize`:@@ci.host.cluster:Your cluster`;
    default:
      return id;
  }
}

/** The value a host's issuer URL takes. */
export function ciParamLabel(param: string): string {
  switch (param) {
    case 'host':
      return $localize`:@@ci.param.host:Host name`;
    case 'slug':
      return $localize`:@@ci.param.slug:Enterprise slug`;
    case 'subdomain':
      return $localize`:@@ci.param.subdomain:Subdomain`;
    case 'workspace':
      return $localize`:@@ci.param.workspace:Workspace`;
    case 'organization':
      return $localize`:@@ci.param.organization:Organization ID`;
    case 'tenant':
      return $localize`:@@ci.param.tenant:Tenant ID`;
    default:
      return param;
  }
}
