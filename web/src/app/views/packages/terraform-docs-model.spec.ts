import { TerraformProviderDocGroup } from '../../api/packages-api';
import { docParam, entryLabel, filterGroups, parseDocParam } from './terraform-docs-model';

const groups: TerraformProviderDocGroup[] = [
  { kind: 'overview', count: 1, subcategories: [{ name: '', entries: [{ slug: 'index', title: 'Provider: Inventory', name: '' }] }] },
  {
    kind: 'resources',
    count: 3,
    subcategories: [
      { name: '', entries: [{ slug: 'tag', title: '', name: 'inventory_tag' }] },
      { name: 'Items', entries: [{ slug: 'item', title: 'inventory_item Resource', name: 'inventory_item' }] },
      { name: 'Storage', entries: [{ slug: 'shelf', title: '', name: 'inventory_shelf' }] },
    ],
  },
];

describe('the documentation of a Terraform provider version', () => {
  it('R-TF-023 a page is addressed by its kind and its slug, and a value that names no page is none', () => {
    expect(docParam('data-sources', 'item')).toBe('data-sources/item');
    expect(parseDocParam('data-sources/item')).toEqual({ kind: 'data-sources', slug: 'item' });
    for (const bad of [undefined, '', 'item', 'resources/', '/item', 'modules/item', 'resources/a/b']) expect(parseDocParam(bad)).toBeNull();
  });

  it('R-TF-023 an entry is named by what a configuration writes, else by its title, else by its slug', () => {
    expect(entryLabel({ slug: 'item', title: 'inventory_item Resource', name: 'inventory_item' })).toBe('inventory_item');
    expect(entryLabel({ slug: 'getting-started', title: 'Getting started', name: '' })).toBe('Getting started');
    expect(entryLabel({ slug: 'index', title: '', name: '' })).toBe('index');
  });

  it('R-TF-023 the filter keeps the entries whose name or subcategory holds every word and drops what it empties', () => {
    expect(filterGroups(groups, '  ')).toEqual(groups);
    expect(filterGroups(groups, 'SHELF')).toEqual([
      { kind: 'resources', count: 1, subcategories: [{ name: 'Storage', entries: [{ slug: 'shelf', title: '', name: 'inventory_shelf' }] }] },
    ]);
    expect(filterGroups(groups, 'items inventory').map((g) => g.subcategories.map((s) => s.name))).toEqual([['Items']]);
    expect(filterGroups(groups, 'provider').map((g) => g.kind)).toEqual(['overview']);
    expect(filterGroups(groups, 'nothing')).toEqual([]);
  });
});
