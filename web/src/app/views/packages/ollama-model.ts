import { ChangeDetectionStrategy, Component, computed, input } from '@angular/core';
import { NgTemplateOutlet } from '@angular/common';
import { RouterLink } from '@angular/router';
import { encodePath } from '../../api/refs';
import { DataTable, TableColumn } from '../../shared/ui/data-table';
import { HashDetails, checksumsOf, digestFact } from '../../shared/ui/hash-details';
import { formatSize } from '../../features/packages/format-size';
import { ImagePart } from './image-facts';
import { MaskedNote } from './masked-note';
import { layerNames } from './model-layers';

/*
 * An Ollama model on its version's page (formats/ollama.md R-OLL-018, Q-OLL-14): the server reads the tag's manifest, its config and its
 * text layers when the page is shown and sends them in the version's metadata (internal/formats/ollama/view_model.go). The page names a
 * model by its tag and shows what a person reads: the template, the system prompt, the parameters and the licence as text, a list's
 * models by runner and format; every digest is a detail behind its checksums button (R-UI-283). Pure readers, so the rules are tested
 * without a screen.
 */

/** A text layer as the page shows it: at most 256 KiB of it, and its whole size. */
export interface OllamaText {
  readonly role: string;
  readonly text: string;
  readonly size: number;
  readonly truncated: boolean;
  /** The marks a Bastion's catalogue put in the text for the main installation's addresses; 0 at the main installation. */
  readonly masked: number;
  /** The layer's path in the repository, whose content route downloads it whole. */
  readonly path: string;
}

/** One member of the params layer, with its values (Ollama's `stop` has several). */
export interface OllamaParam {
  readonly key: string;
  readonly values: readonly string[];
}

/** A model of a list, as the list names it. */
export interface OllamaChild {
  readonly digest: string;
  readonly mediaType: string;
  readonly runner: string;
  readonly format: string;
}

/** A layer of a model, by the role its media type names. */
export interface OllamaLayer {
  readonly role: string;
  readonly mediaType: string;
  readonly digest: string;
  readonly size: number;
}

/** Where a cloud model runs (formats/ollama.md Q-OLL-66): the host its config names, such as `ollama.com`, and its name there. */
export interface OllamaCloud {
  readonly host: string;
  readonly model: string;
}

/** What the page shows of a tag of an Ollama repository. */
export interface OllamaModel {
  readonly kind: 'model' | 'list';
  /** A cloud model: nothing of it is downloaded, it runs at the host; null for a model that runs where it is pulled. */
  readonly cloud: OllamaCloud | null;
  readonly manifest: { readonly digest: string; readonly mediaType: string; readonly size: number } | null;
  readonly config: { readonly digest: string; readonly size: number } | null;
  readonly layers: readonly OllamaLayer[];
  /** The layers beyond those of `layers`, which the server does not list: a model in safetensors has one per tensor. */
  readonly moreLayers: number;
  readonly children: readonly OllamaChild[];
  readonly texts: readonly OllamaText[];
  /** The text layers beyond those the page reads (at most eight and 1 MiB together), which the tab Files lists. */
  readonly moreTexts: number;
  readonly params: readonly OllamaParam[];
}

type Rec = Readonly<Record<string, unknown>>;

const str = (r: Rec, k: string): string => (typeof r[k] === 'string' ? (r[k] as string) : '');
const num = (r: Rec, k: string): number => (typeof r[k] === 'number' ? (r[k] as number) : 0);
const records = (v: unknown): Rec[] => (Array.isArray(v) ? v.filter((e): e is Rec => typeof e === 'object' && e !== null) : []);
const record = (v: unknown): Rec | null => (typeof v === 'object' && v !== null && !Array.isArray(v) ? (v as Rec) : null);

/** The model of a version's metadata; null for a version of another format, or one whose manifest the server could not read. */
export function ollamaModelOf(metadata: Rec | undefined): OllamaModel | null {
  const kind = metadata?.['kind'];
  if (!metadata || (kind !== 'model' && kind !== 'list')) return null;
  const m = record(metadata['manifest']);
  const c = record(metadata['config']);
  const cloud = record(metadata['cloud']);
  return {
    kind,
    cloud: cloud && str(cloud, 'host') !== '' ? { host: str(cloud, 'host'), model: str(cloud, 'model') } : null,
    manifest: m ? { digest: str(m, 'digest'), mediaType: str(m, 'mediaType'), size: num(m, 'size') } : null,
    config: c ? { digest: str(c, 'digest'), size: num(c, 'size') } : null,
    layers: records(metadata['layers']).map((l) => ({ role: str(l, 'role'), mediaType: str(l, 'mediaType'), digest: str(l, 'digest'), size: num(l, 'size') })),
    moreLayers: num(metadata, 'moreLayers'),
    children: records(metadata['children']).map((l) => ({ digest: str(l, 'digest'), mediaType: str(l, 'mediaType'), runner: str(l, 'runner'), format: str(l, 'format') })),
    texts: records(metadata['texts'])
      .map((t) => ({ role: str(t, 'role'), text: str(t, 'text'), size: num(t, 'size'), truncated: t['truncated'] === true, masked: num(t, 'masked'), path: str(t, 'path') }))
      .filter((t) => t.text.trim() !== ''),
    moreTexts: num(metadata, 'moreTexts'),
    params: records(metadata['params'])
      .map((p) => ({ key: str(p, 'key'), values: Array.isArray(p['values']) ? (p['values'] as unknown[]).filter((v): v is string => typeof v === 'string') : [] }))
      .filter((p) => p.key !== ''),
  };
}

/**
 * A model's content on the Files tab as an image's part (R-OLL-018): its config and its layers in the manifest's order, each named by the
 * role its media type names (Weights (GGUF), Chat template, Parameters, License); null for a list, whose models the tab Model names.
 */
export function ollamaPart(m: OllamaModel | null): ImagePart | null {
  if (!m || m.kind !== 'model' || !m.manifest) return null;
  const blob = (digest: string, mediaType: string, size: number) => ({ digest, mediaType, size, path: '', pathCut: false });
  const layers = m.layers.map((l) => blob(l.digest, l.mediaType, l.size));
  return {
    digest: m.manifest.digest,
    platform: null,
    manifestSize: null,
    config: m.config ? blob(m.config.digest, '', m.config.size) : null,
    layers,
    layerNames: layerNames(layers, new Map()),
    moreLayers: m.moreLayers,
    configuration: null,
  };
}

/**
 * The download of a layer of the model on the content route the server named for its tag file (R-UI-001): the route's base with the
 * layer's path; null where the tag's address is no content route or the layer names no path.
 */
export function blobDownload(tagFileUrl: string | null, path: string): string | null {
  const base = /^(.*\/content\/)/.exec(tagFileUrl ?? '')?.[1];
  return base && path !== '' ? base + encodePath(path) : null;
}

/** The sentence of a cloud model on its page (Q-UI-2388): where it runs, and that nothing of it is downloaded. */
export function cloudText(c: OllamaCloud): string {
  return $localize`:@@pkg.ollama.cloud:Cloud model: runs at ${c.host}:host:, nothing to download.`;
}

/** The heading of a text layer's section, by its role. */
export function textHeading(role: string): string {
  switch (role) {
    case 'template':
      return $localize`:@@pkg.ollama.section.template:Template`;
    case 'system':
      return $localize`:@@pkg.ollama.section.system:System prompt`;
    case 'license':
      return $localize`:@@pkg.ollama.section.license:License`;
  }
  return role;
}

/** A list's model by what it is for: "llamacpp, GGUF", "MLX (safetensors)"; the runner alone, or the format alone, where the list names one. */
export function childName(c: OllamaChild): string {
  const known: Record<string, string> = { gguf: 'GGUF', safetensors: 'Safetensors' };
  if (c.runner === 'mlx' && c.format.toLowerCase() === 'safetensors') return 'MLX (safetensors)';
  return [c.runner, known[c.format.toLowerCase()] ?? c.format].filter((s) => s !== '').join(', ') || $localize`:@@pkg.ollama.child-unnamed:A model the list names no runner of`;
}

/**
 * The sections of a model on its tab **Model** (R-OLL-018): the template, the system prompt, the parameters as a table of their members
 * and the licences, each as text and never as markup; a text above 256 KiB says that it is cut and links its download, and the texts
 * beyond the bound of the page are named by their number. A list's tab lists its models by runner and format, each digest behind its
 * checksums button.
 */
@Component({
  selector: 'quader-ollama-model',
  imports: [DataTable, HashDetails, MaskedNote, NgTemplateOutlet, RouterLink],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    @if (model(); as m) {
      @if (m.kind === 'list') {
        <h2 i18n="@@pkg.ollama.children">Models of this list</h2>
        <p class="hint" i18n="@@pkg.ollama.children-hint">Ollama picks the one its runner reads.</p>
        <quader-data-table [caption]="childrenCaption" [columns]="childColumns" [empty]="m.children.length === 0" data-testid="ollama-children">
          @for (c of m.children; track c.digest) {
            <tr>
              <th scope="row"
                ><span translate="no">{{ name(c) }}</span><quader-hash-details [hashes]="[digest(c.digest)]" [label]="checksumsOf(name(c))"
              /></th>
              <td class="media-type" translate="no">{{ c.mediaType }}</td>
            </tr>
          }
        </quader-data-table>
      } @else {
        @for (t of before(); track t.path) {
          <ng-container *ngTemplateOutlet="textSection; context: { $implicit: t }" />
        }
        @if (m.params.length > 0) {
          <h2 i18n="@@pkg.ollama.section.params">Parameters</h2>
          <quader-data-table [caption]="paramsCaption" [columns]="paramColumns" [empty]="false" data-testid="ollama-params">
            @for (p of m.params; track p.key) {
              <tr>
                <th scope="row" translate="no"><code>{{ p.key }}</code></th>
                <!-- A member with several values (Ollama's stop) stands one value a line: the cell wraps by design (R-UI-171). -->
                <td translate="no" class="wrap">
                  @for (v of p.values; track $index) {
                    <code class="param-value">{{ v }}</code>
                  }
                </td>
              </tr>
            }
          </quader-data-table>
        }
        @for (t of licenses(); track t.path) {
          <ng-container *ngTemplateOutlet="textSection; context: { $implicit: t }" />
        }
        @if (m.moreTexts > 0) {
          <p class="hint" data-testid="ollama-more-texts">
            <ng-container i18n="@@pkg.ollama.texts-more">{m.moreTexts, plural, =1 {1&nbsp;more text of this model is not shown here.} other {{{ m.moreTexts }}&nbsp;more texts of this model are not shown here.}}</ng-container
            >&ngsp;<a [routerLink]="[]" [queryParams]="{ tab: 'files' }" queryParamsHandling="merge" i18n="@@pkg.ollama.texts-files">Layers in the tab Files</a>
          </p>
        } @else if (m.texts.length === 0 && m.params.length === 0) {
          <p class="hint" data-testid="ollama-no-texts" i18n="@@pkg.ollama.no-texts">This model has no template, system prompt, parameters or license.</p>
        }
      }
      <ng-template #textSection let-t>
        <h2>{{ heading(t.role) }}</h2>
        <quader-masked-note [count]="t.masked" />
        <pre class="ollama-text" translate="no" [attr.data-testid]="'ollama-' + t.role">{{ t.text }}</pre>
        @if (t.truncated) {
          <p class="hint" data-testid="ollama-text-cut">
            <ng-container i18n="@@pkg.ollama.text-cut">Shown are the first {{ shown(t) }} of {{ size(t.size) }}.</ng-container>
            @if (download(t.path); as href) {
              &ngsp;<a [href]="href" download i18n="@@pkg.ollama.text-download">Download it whole</a>
            }
          </p>
        }
      </ng-template>
    }
  `,
  styles: `
    :host {
      display: block;
    }
    h2:first-child {
      margin-block-start: 0;
    }
    /* A template or a licence is read as written: its lines kept, a long line broken rather than pushing the page out (R-UI-215). */
    .ollama-text {
      margin: 0 0 var(--quader-space-4);
      padding: var(--quader-space-3);
      border: 1px solid var(--quader-border);
      border-radius: var(--quader-radius-m);
      background: var(--quader-surface-variant);
      white-space: pre-wrap;
      overflow-wrap: anywhere;
      font-family: var(--quader-font-mono);
    }
    .param-value {
      display: block;
      overflow-wrap: anywhere;
    }
    .hint {
      color: var(--quader-text-muted);
    }
  `,
})
export class OllamaModelSections {
  /** The version's metadata. */
  readonly metadata = input.required<Rec>();
  /**
   * The address of the version's tag file as the server sent it (`contentUrl`, R-UI-001): a cut text's layer is downloaded from the same
   * content route; null, or an address of another route (a Bastion's), offers no download.
   */
  readonly tagFileUrl = input<string | null>(null);

  protected readonly model = computed(() => ollamaModelOf(this.metadata()));
  /** The template and the system prompt stand before the parameters, the licences after them. */
  protected readonly before = computed(() => (this.model()?.texts ?? []).filter((t) => t.role !== 'license'));
  protected readonly licenses = computed(() => (this.model()?.texts ?? []).filter((t) => t.role === 'license'));

  protected readonly heading = textHeading;
  protected readonly name = childName;
  protected readonly digest = digestFact;
  protected readonly checksumsOf = checksumsOf;
  protected readonly size = formatSize;
  protected shown(t: OllamaText): string {
    return formatSize(new TextEncoder().encode(t.text).length);
  }
  protected download(path: string): string | null {
    return blobDownload(this.tagFileUrl(), path);
  }

  protected readonly childrenCaption = $localize`:@@pkg.ollama.children-caption:Models of this list by runner and format`;
  protected readonly paramsCaption = $localize`:@@pkg.ollama.params-caption:Parameters of this model`;
  protected readonly childColumns: readonly TableColumn[] = [
    { id: 'model', label: $localize`:@@pkg.ollama.col.model:Model` },
    { id: 'mediaType', label: $localize`:@@pkg.image.media-type:Media type` },
  ];
  protected readonly paramColumns: readonly TableColumn[] = [
    { id: 'key', label: $localize`:@@pkg.ollama.col.param:Parameter`, width: '10rem' },
    { id: 'value', label: $localize`:@@pkg.ollama.col.value:Value`, prefer: true },
  ];
}
