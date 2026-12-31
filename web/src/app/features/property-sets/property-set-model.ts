import type { PropertyDefinition, PropertySet, PropertySetInput, PropertyValueType } from '../../api/properties-api';
import { controlsIn } from '../../shared/direction-marks';
import { VALUE_MAX, keyProblem } from '../properties/property-rules';

/*
 * The editor of a property set (storage.md R-STOR-021) as a draft: the name, the description, the properties in the editor's order with
 * their type, allowed values (one per line in their field) and default, and the repositories the set is offered in. The server checks
 * again (a key below a reserved namespace, the bounds) and its refusal is shown whole.
 */

export const SET_NAME = /^[A-Za-z0-9._-]{1,64}$/;
export const DESCRIPTION_MAX = 1024;
export const DEFINITIONS_MAX = 200;
export const ALLOWED_MAX = 1000;

export interface DefinitionDraft {
  readonly id: number;
  readonly property: string;
  readonly valueType: PropertyValueType;
  /** The allowed values as the field holds them, one per line. */
  readonly allowed: string;
  /** The default, '' for none. */
  readonly defaultValue: string;
}

export interface SetDraft {
  readonly name: string;
  readonly description: string;
  readonly definitions: readonly DefinitionDraft[];
  readonly repositories: readonly string[];
}

export function emptyDraft(): SetDraft {
  return { name: '', description: '', definitions: [], repositories: [] };
}

export function draftOf(set: PropertySet, nextId: () => number): SetDraft {
  return {
    name: set.name,
    description: set.description,
    definitions: set.properties.map((p) => ({
      id: nextId(),
      property: p.property,
      valueType: p.valueType,
      allowed: p.allowedValues.join('\n'),
      defaultValue: p.defaultValue ?? '',
    })),
    repositories: [...set.repositories],
  };
}

/** The allowed values of a definition: one per line, without blank lines, each once. */
export function allowedOf(d: DefinitionDraft): string[] {
  if (d.valueType === 'any') return [];
  return [
    ...new Set(
      d.allowed
        .split('\n')
        .map((v) => v.replace(/\r$/, ''))
        .filter((v) => v.trim() !== ''),
    ),
  ];
}

export function definitionOf(d: DefinitionDraft): PropertyDefinition {
  const allowed = allowedOf(d);
  const def = d.defaultValue === '' || (d.valueType !== 'any' && !allowed.includes(d.defaultValue)) ? null : d.defaultValue;
  return { property: d.property.trim(), valueType: d.valueType, defaultValue: def, allowedValues: allowed };
}

export function inputOf(draft: SetDraft): PropertySetInput {
  return {
    name: draft.name.trim(),
    description: draft.description.trim(),
    properties: draft.definitions.map(definitionOf),
    repositories: [...draft.repositories],
  };
}

/** A problem of the draft, at the field it belongs to: `name`, `description`, `properties`, or `property/<id>`, `allowed/<id>`. */
export interface DraftProblem {
  readonly field: string;
  readonly kind:
    | 'name'
    | 'description'
    | 'too-many'
    | 'key-empty'
    | 'key-long'
    | 'key-character'
    | 'key-space'
    | 'key-reserved'
    | 'key-twice'
    | 'allowed-empty'
    | 'allowed-many'
    | 'value-long'
    | 'value-direction';
}

export function draftProblems(draft: SetDraft, reserved: readonly string[], creating: boolean): DraftProblem[] {
  const out: DraftProblem[] = [];
  if (creating && !SET_NAME.test(draft.name.trim())) out.push({ field: 'name', kind: 'name' });
  if (draft.description.trim().length > DESCRIPTION_MAX) out.push({ field: 'description', kind: 'description' });
  if (draft.definitions.length > DEFINITIONS_MAX) out.push({ field: 'properties', kind: 'too-many' });
  for (const d of draft.definitions) {
    const others = draft.definitions.filter((o) => o.id !== d.id).map((o) => o.property.trim());
    const p = keyProblem(d.property.trim(), reserved, others);
    if (p !== null) out.push({ field: `property/${d.id}`, kind: `key-${p}` });
    const allowed = allowedOf(d);
    if (d.valueType !== 'any' && allowed.length === 0) out.push({ field: `allowed/${d.id}`, kind: 'allowed-empty' });
    if (allowed.length > ALLOWED_MAX) out.push({ field: `allowed/${d.id}`, kind: 'allowed-many' });
    if (allowed.some((v) => v.length > VALUE_MAX) || d.defaultValue.length > VALUE_MAX) out.push({ field: `allowed/${d.id}`, kind: 'value-long' });
    if (allowed.some((v) => controlsIn(v).length > 0)) out.push({ field: `allowed/${d.id}`, kind: 'value-direction' });
  }
  return out;
}

/** Whether two drafts store the same set: the editor's unsaved changes. */
export function sameDraft(a: SetDraft, b: SetDraft): boolean {
  return JSON.stringify(inputOf(a)) === JSON.stringify(inputOf(b));
}

