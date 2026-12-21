import { Component, computed, input } from '@angular/core';
import { UpstreamCatalogue } from '../../../api/upstream-catalogue-api';
import { EXTERNAL_REL } from '../../packages/package-links';

/** The code of the guide "How to find a package's name" (R-CUR-029, Q-CUR-274). */
export type NameGuide = NonNullable<UpstreamCatalogue['guide']>;
/** A search on the provider's own site (R-CUR-029). */
export type SiteSearch = UpstreamCatalogue['sites'][number];

/** One shape the lookup takes, in words, with an example the screen does not translate. */
export interface NameShape {
  readonly shape: string;
  readonly example: string;
}

/** A guide: where on the provider's page the name stands, in a few plain sentences, and the shapes the lookup takes. */
export interface NameGuideText {
  readonly steps: readonly string[];
  readonly shapes: readonly NameShape[];
}

/**
 * The guide under the lookup of a remote whose upstream has no search, by the code the server sends (R-CUR-029, Q-CUR-274): where the
 * provider's page shows a package's name and the shapes the lookup takes, one example each. Product and site names are not translated.
 */
export function nameGuideText(guide: NameGuide): NameGuideText {
  switch (guide) {
    case 'terraform':
      return {
        steps: [
          $localize`:@@upstream.guide.terraform.open:Open the provider's or the module's page on the registry's site.`,
          $localize`:@@upstream.guide.terraform.copy:Copy the address from its usage example: a provider's source in required_providers, a module's source.`,
        ],
        shapes: [
          {
            shape: $localize`:@@upstream.guide.terraform.provider:A provider`,
            example: 'gitlabhq/gitlab',
          },
          {
            shape: $localize`:@@upstream.guide.terraform.origin:A provider with its registry`,
            example: 'registry.terraform.io/gitlabhq/gitlab',
          },
          {
            shape: $localize`:@@upstream.guide.terraform.module:A module`,
            example: 'terraform-aws-modules/vpc/aws',
          },
        ],
      };
    case 'goModule':
      return {
        steps: [
          $localize`:@@upstream.guide.go.open:Open the package on pkg.go.dev.`,
          $localize`:@@upstream.guide.go.copy:Copy the path after Module at the top of the page: a package inside a module is not looked up on its own.`,
        ],
        shapes: [
          {
            shape: $localize`:@@upstream.guide.go.module:A module path`,
            example: 'github.com/spf13/cobra',
          },
        ],
      };
    case 'maven':
      return {
        steps: [
          $localize`:@@upstream.guide.maven.open:Open the artifact on the repository's site.`,
          $localize`:@@upstream.guide.maven.copy:Copy its groupId and artifactId joined by a colon, as the Gradle dependency shows them; a version after them is left out.`,
        ],
        shapes: [
          {
            shape: $localize`:@@upstream.guide.maven.artifact:An artifact`,
            example: 'org.apache.commons:commons-lang3',
          },
          {
            shape: $localize`:@@upstream.guide.maven.with-version:An artifact with a version`,
            example: 'org.apache.commons:commons-lang3:3.17.0',
          },
        ],
      };
    case 'gradlePlugin':
      return {
        steps: [
          $localize`:@@upstream.guide.gradle.open:Open the plugin on the Gradle Plugin Portal.`,
          $localize`:@@upstream.guide.gradle.copy:Copy the plugin ID from its plugins block; Quader looks up the artifact Gradle resolves the ID through.`,
        ],
        shapes: [
          {
            shape: $localize`:@@upstream.guide.gradle.plugin:A plugin ID`,
            example: 'com.gradleup.shadow',
          },
          {
            shape: $localize`:@@upstream.guide.gradle.artifact:An artifact`,
            example: 'com.gradleup.shadow:com.gradleup.shadow.gradle.plugin',
          },
        ],
      };
    case 'pypi':
      return {
        steps: [
          $localize`:@@upstream.guide.pypi.open:Open the project on pypi.org.`,
          $localize`:@@upstream.guide.pypi.copy:Copy the name from the page's heading or from its pip install command.`,
        ],
        shapes: [
          { shape: $localize`:@@upstream.guide.pypi.project:A project`, example: 'requests' },
          {
            shape: $localize`:@@upstream.guide.pypi.requirement:A project with a version`,
            example: 'requests==2.32.3',
          },
        ],
      };
    case 'ollama':
      return {
        steps: [
          $localize`:@@upstream.guide.ollama.open:Open the model on ollama.com, or on Hugging Face under Use this model.`,
          $localize`:@@upstream.guide.ollama.copy:Copy the name from the ollama run command; a tag after the colon picks one version.`,
        ],
        shapes: [
          {
            shape: $localize`:@@upstream.guide.ollama.library:A model of the library`,
            example: 'llama3.2',
          },
          {
            shape: $localize`:@@upstream.guide.ollama.tag:A model with a tag`,
            example: 'llama3.2:3b',
          },
          {
            shape: $localize`:@@upstream.guide.ollama.namespace:A model of a namespace`,
            example: 'jmorgan/llama3.2',
          },
        ],
      };
    case 'dockerHub':
      return {
        steps: [
          $localize`:@@upstream.guide.docker-hub.open:Open the image on hub.docker.com.`,
          $localize`:@@upstream.guide.docker-hub.copy:Copy the name from the docker pull command; an official image is under library/.`,
        ],
        shapes: [
          {
            shape: $localize`:@@upstream.guide.docker-hub.official:An official image`,
            example: 'library/nginx',
          },
          {
            shape: $localize`:@@upstream.guide.docker-hub.namespace:An image of a namespace`,
            example: 'bitnami/redis',
          },
        ],
      };
    case 'ghcr':
      return {
        steps: [
          $localize`:@@upstream.guide.ghcr.open:Open the package on GitHub, under the owner's Packages.`,
          $localize`:@@upstream.guide.ghcr.copy:Copy the image from the docker pull command; the registry and the tag are left out.`,
        ],
        shapes: [
          {
            shape: $localize`:@@upstream.guide.ghcr.image:An image`,
            example: 'stefanprodan/podinfo',
          },
          {
            shape: $localize`:@@upstream.guide.ghcr.reference:A pull reference`,
            example: 'ghcr.io/stefanprodan/podinfo:6.7.1',
          },
        ],
      };
    case 'gitlab':
      return {
        steps: [
          $localize`:@@upstream.guide.gitlab.open:Open the project on GitLab, then Deploy, Container registry.`,
          $localize`:@@upstream.guide.gitlab.copy:Copy the image's path; the registry and the tag are left out.`,
        ],
        shapes: [
          {
            shape: $localize`:@@upstream.guide.gitlab.project:A project's image`,
            example: 'gitlab-org/gitlab-runner',
          },
          {
            shape: $localize`:@@upstream.guide.gitlab.image:An image below a project`,
            example: 'gitlab-org/gitlab-runner/gitlab-runner-helper',
          },
        ],
      };
    case 'ociImage':
      return {
        steps: [
          $localize`:@@upstream.guide.oci.copy:Copy the image from the registry's pull command; the registry and the tag are left out.`,
        ],
        shapes: [
          {
            shape: $localize`:@@upstream.guide.oci.image:An image`,
            example: 'prometheus/prometheus',
          },
        ],
      };
    case 'npm':
      return {
        steps: [
          $localize`:@@upstream.guide.npm.copy:Copy the name from the npm install command on the package's page, with its scope where it has one.`,
        ],
        shapes: [
          { shape: $localize`:@@upstream.guide.npm.package:A package`, example: 'express' },
          {
            shape: $localize`:@@upstream.guide.npm.scoped:A package of a scope`,
            example: '@types/node',
          },
        ],
      };
    case 'nuget':
      return {
        steps: [
          $localize`:@@upstream.guide.nuget.copy:Copy the ID from the dotnet add package command on the package's page.`,
        ],
        shapes: [
          { shape: $localize`:@@upstream.guide.nuget.package:A package ID`, example: 'Serilog' },
        ],
      };
    case 'galaxy':
      return {
        steps: [
          $localize`:@@upstream.guide.galaxy.copy:Copy the name from the ansible-galaxy collection install command on the collection's page.`,
        ],
        shapes: [
          {
            shape: $localize`:@@upstream.guide.galaxy.collection:A collection`,
            example: 'community.general',
          },
        ],
      };
    case 'cargo':
      return {
        steps: [
          $localize`:@@upstream.guide.cargo.open:Open the crate on crates.io.`,
          $localize`:@@upstream.guide.cargo.copy:Copy the name from the page's heading or from its cargo add command.`,
        ],
        shapes: [{ shape: $localize`:@@upstream.guide.cargo.crate:A crate`, example: 'serde' }],
      };
    case 'composer':
      return {
        steps: [
          $localize`:@@upstream.guide.composer.open:Open the package on packagist.org, or a Drupal project on drupal.org.`,
          $localize`:@@upstream.guide.composer.copy:Paste its composer require command or the page's address, or type the name: vendor and package with a slash between them.`,
        ],
        shapes: [
          { shape: $localize`:@@upstream.guide.composer.package:A package`, example: 'monolog/monolog' },
          {
            shape: $localize`:@@upstream.guide.composer.version:A package with a version`,
            example: 'monolog/monolog:3.8.1',
          },
          {
            shape: $localize`:@@upstream.guide.composer.drupal:A Drupal project's page`,
            example: 'https://www.drupal.org/project/token',
          },
        ],
      };
    case 'rubygems':
      return {
        steps: [
          $localize`:@@upstream.guide.rubygems.open:Open the gem on rubygems.org.`,
          $localize`:@@upstream.guide.rubygems.copy:Copy the name from the page's heading or from its gem install command, as it is written.`,
        ],
        shapes: [{ shape: $localize`:@@upstream.guide.rubygems.gem:A gem`, example: 'rails' }],
      };
    case 'pub':
      return {
        steps: [
          $localize`:@@upstream.guide.pub.open:Open the package on pub.dev.`,
          $localize`:@@upstream.guide.pub.copy:Paste its dart pub add command or the page's address, or type the name as it is written.`,
        ],
        shapes: [
          { shape: $localize`:@@upstream.guide.pub.package:A package`, example: 'http' },
          { shape: $localize`:@@upstream.guide.pub.version:A package with a version`, example: 'http:1.6.0' },
        ],
      };
    case 'conan':
      return {
        steps: [
          $localize`:@@upstream.guide.conan.open:Open the package on ConanCenter, conan.io/center.`,
          $localize`:@@upstream.guide.conan.copy:Copy the name from the page's heading, without the version after the slash.`,
        ],
        shapes: [{ shape: $localize`:@@upstream.guide.conan.package:A package`, example: 'zlib' }],
      };
    case 'vsx':
      return {
        steps: [
          $localize`:@@upstream.guide.vsx.open:Open the extension on open-vsx.org.`,
          $localize`:@@upstream.guide.vsx.copy:Take the namespace and the name from the end of the page's address and join them with a dot.`,
        ],
        shapes: [{ shape: $localize`:@@upstream.guide.vsx.extension:An extension`, example: 'redhat.vscode-yaml' }],
      };
    case 'hex':
      return {
        steps: [
          $localize`:@@upstream.guide.hex.open:Open the package on hex.pm.`,
          $localize`:@@upstream.guide.hex.copy:Copy the name from the page's heading, without the version beside it; it is also the first word of the line for mix.exs.`,
        ],
        shapes: [{ shape: $localize`:@@upstream.guide.hex.package:A package`, example: 'phoenix_html' }],
      };
  }
}

/** The address of a site's search with the lookup field's text as its query where the site takes one; null for no https address. */
export function siteHref(site: SiteSearch, text: string): string | null {
  let u: URL;
  try {
    u = new URL(site.url);
  } catch {
    return null;
  }
  if (u.protocol !== 'https:') return null;
  const q = text.trim();
  if (site.query && q !== '') u.searchParams.set(site.query, q);
  return u.toString();
}

/** The words of a site's search link: "Search on pkg.go.dev", "Search providers on registry.terraform.io". The host is not translated. */
export function siteLinkText(site: SiteSearch): string {
  let host = site.url;
  try {
    host = new URL(site.url).host;
  } catch {
    // the address as it is
  }
  switch (site.kind) {
    case 'providers':
      return $localize`:@@upstream.site.providers:Search providers on ${host}:host:`;
    case 'modules':
      return $localize`:@@upstream.site.modules:Search modules on ${host}:host:`;
    default:
      return $localize`:@@upstream.site.packages:Search on ${host}:host:`;
  }
}

/**
 * The searches of the provider's own site (R-CUR-029): each a link that opens in a new tab with what the field holds as its query, one
 * after the other with a dot between them.
 */
@Component({
  selector: 'quader-upstream-site-links',
  template: `
    <span class="dot-separated" data-testid="upstream-site-links">
      @for (l of links(); track l.href) {
        <span
          ><a class="external-link" [href]="l.href" [attr.rel]="rel" target="_blank"
            >{{ l.text }}<span class="material-icons" aria-hidden="true">open_in_new</span
            ><span class="visually-hidden" i18n="@@pkg.meta.external">(opens another site)</span></a
          ></span
        >
      }
    </span>
  `,
})
export class UpstreamSiteLinks {
  readonly sites = input.required<readonly SiteSearch[]>();
  /** The text the search carries: what the lookup field holds. */
  readonly text = input('');
  protected readonly rel = EXTERNAL_REL;
  protected readonly links = computed(() =>
    this.sites().flatMap((s) => {
      const href = siteHref(s, this.text());
      return href ? [{ href, text: siteLinkText(s) }] : [];
    }),
  );
}

/** The shapes the lookup takes, one per line with its example (R-CUR-029): in the guide, and under a name of no shape the lookup reads. */
@Component({
  selector: 'quader-upstream-name-shapes',
  template: `
    <ul class="shapes" data-testid="upstream-name-shapes">
      @for (s of shapes(); track s.example) {
        <li>
          {{ s.shape }}:
          <code translate="no">
            @for (part of s.parts; track $index) {
              <span>{{ part }}</span
              ><wbr />
            }
          </code>
        </li>
      }
    </ul>
  `,
  styles: `
    .shapes {
      margin: 0;
      padding-inline-start: var(--quader-space-5);
    }
    code {
      overflow-wrap: anywhere;
    }
  `,
})
export class UpstreamNameShapes {
  readonly guide = input.required<NameGuide>();
  /** Each example cut after its slashes and colons, so that a narrow screen wraps it there and not inside a name. */
  protected readonly shapes = computed(() =>
    nameGuideText(this.guide()).shapes.map((s) => ({ ...s, parts: s.example.split(/(?<=[/:])/) })),
  );
}

/** The guide's text inside its disclosure (R-CUR-029): the steps as a paragraph, then the shapes with their examples. */
@Component({
  selector: 'quader-upstream-name-guide',
  imports: [UpstreamNameShapes],
  template: `
    <div class="guide" data-testid="upstream-name-guide">
      <p class="steps">{{ steps() }}</p>
      <p class="shapes-lead" i18n="@@upstream.guide.shapes">The lookup takes:</p>
      <quader-upstream-name-shapes [guide]="guide()" />
    </div>
  `,
  styles: `
    .guide {
      max-inline-size: var(--quader-settings-measure);
    }
    .steps,
    .shapes-lead {
      margin: 0 0 var(--quader-space-2);
    }
  `,
})
export class UpstreamNameGuide {
  readonly guide = input.required<NameGuide>();
  protected readonly steps = computed(() => nameGuideText(this.guide()).steps.join(' '));
}
