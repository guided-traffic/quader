import { TerraformProviderDocEntry, TerraformProviderDocGroup, TerraformProviderDocKind } from '../../api/packages-api';

/** The index shows its filter from this many pages on; a shorter list is read at a glance (R-TF-023). */
export const FILTER_MIN_PAGES = 12;

/** The heading of a kind of page, the registries' categories in the reader's language. */
export function kindLabel(kind: TerraformProviderDocKind): string {
  switch (kind) {
    case 'overview':
      return $localize`:@@tfdocs.kind.overview:Overview`;
    case 'guides':
      return $localize`:@@tfdocs.kind.guides:Guides`;
    case 'resources':
      return $localize`:@@tfdocs.kind.resources:Resources`;
    case 'data-sources':
      return $localize`:@@tfdocs.kind.data-sources:Data sources`;
    case 'ephemeral-resources':
      return $localize`:@@tfdocs.kind.ephemeral-resources:Ephemeral resources`;
    case 'list-resources':
      return $localize`:@@tfdocs.kind.list-resources:List resources`;
    case 'actions':
      return $localize`:@@tfdocs.kind.actions:Actions`;
    case 'functions':
      return $localize`:@@tfdocs.kind.functions:Functions`;
  }
}

/** What a link of the index says: the name a configuration writes (`aws_s3_bucket`), else the page's title, else its slug. */
export function entryLabel(e: TerraformProviderDocEntry): string {
  return e.name || e.title || e.slug;
}

/** The value of the query parameter `doc` of a page: `<kind>/<slug>`. */
export function docParam(kind: TerraformProviderDocKind, slug: string): string {
  return `${kind}/${slug}`;
}

const KINDS: readonly TerraformProviderDocKind[] = [
  'overview',
  'guides',
  'resources',
  'data-sources',
  'ephemeral-resources',
  'list-resources',
  'actions',
  'functions',
];

/** The page a `doc` parameter names, or null for a value that names none. */
export function parseDocParam(doc: string | undefined): { kind: TerraformProviderDocKind; slug: string } | null {
  if (!doc) return null;
  const i = doc.indexOf('/');
  if (i <= 0 || i === doc.length - 1) return null;
  const kind = doc.slice(0, i) as TerraformProviderDocKind;
  const slug = doc.slice(i + 1);
  return KINDS.includes(kind) && !slug.includes('/') ? { kind, slug } : null;
}

/**
 * The groups whose entries hold every word of the filter in their label or their subcategory, case ignored; a group or a subcategory
 * left without an entry goes. An empty filter keeps all of them.
 */
export function filterGroups(groups: readonly TerraformProviderDocGroup[], text: string): TerraformProviderDocGroup[] {
  const words = text.toLowerCase().split(/\s+/).filter((w) => w !== '');
  if (words.length === 0) return [...groups];
  const out: TerraformProviderDocGroup[] = [];
  for (const g of groups) {
    const subcategories = g.subcategories
      .map((s) => ({
        name: s.name,
        entries: s.entries.filter((e) => {
          const hay = `${entryLabel(e)} ${e.title} ${s.name}`.toLowerCase();
          return words.every((w) => hay.includes(w));
        }),
      }))
      .filter((s) => s.entries.length > 0);
    const count = subcategories.reduce((n, s) => n + s.entries.length, 0);
    if (count > 0) out.push({ kind: g.kind, count, subcategories });
  }
  return out;
}
