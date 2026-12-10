/*
 * The answers of the Bastion's own reads under `/ui/data/v1/` that `api/openapi.yaml` does not describe, as the application reads them.
 * They stand in a file without imports so that the walks of the renders answer these reads typed against them (Q-ARCH-1108), as they
 * answer every read of the API against its schema.
 */

/** The answer of `/ui/data/v1/state` (bastion.md R-BAS-118). */
export interface BastionState {
  readonly confirmedAt: string;
  readonly staleAfterSeconds: number;
  readonly stale: boolean;
  readonly docs: boolean;
  /**
   * The switch **Hide repositories** (bastion.md R-BAS-131): the pages name no repository and a project shows its packages alone
   * (api-and-ui.md R-UI-274). Absent from an answer reads as off, the switch's default.
   */
  readonly hideRepositories?: boolean;
  /** The installation's default form of a time (bastion.md R-BAS-128), which every time of the application is written in. */
  readonly timeFormat: string;
}

/** A project as `/ui/data/v1/projects` names it (bastion.md R-BAS-128): its key, display name and description ("" for none). */
export interface BastionProject {
  readonly key: string;
  readonly displayName: string;
  readonly description: string;
}

/**
 * A public repository as `/ui/data/v1/repositories` and `/ui/data/v1/repositories/<project>/<key>` name it (bastion.md R-BAS-129,
 * R-BAS-132): its qualified name and format always; its class and description while the repositories are shown, which the single
 * answer leaves out while they are hidden (R-BAS-131).
 */
export interface PublicRepository {
  readonly name: string;
  readonly format: string;
  readonly class?: string;
  readonly description?: string;
}
