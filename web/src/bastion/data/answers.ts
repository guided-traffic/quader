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
  /** The installation's theme (bastion.md R-BAS-128, api-and-ui.md R-UI-294), `cold` or `warm`, which the application shows. */
  readonly theme: string;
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

/**
 * The catalogue's document of the main installation's formats, `/ui/data/v1/formats` (bastion.md R-BAS-103, R-BAS-129, Q-BAS-590): every
 * format in the server's order with what a visitor's page reads of it, the members of `GET /api/v1/formats` of the same names.
 */
export interface CatalogueFormats {
  readonly formats: readonly CatalogueFormat[];
}

/** One format of {@link CatalogueFormats}: its key and name, its clients by the id a set-up document is named by, and its facts. */
export interface CatalogueFormat {
  readonly name: string;
  readonly displayName: string;
  readonly classes: readonly string[];
  readonly clients: readonly { readonly id: string; readonly displayName: string }[];
  readonly patternSubject: string;
  readonly packageNames: boolean;
  readonly systemOnly: boolean;
  readonly namespaces: { readonly kind: string; readonly separator: string; readonly marker: string; readonly nested: boolean } | null;
  readonly signatureKinds: readonly { readonly name: string; readonly role: string }[];
  readonly vulnerabilityScanning: boolean;
  readonly wiki: boolean;
}
