import { WritableSignal, untracked } from '@angular/core';
import { Figure, Figures, LimitProfile } from '../../api/limits-api';
import type { FillField } from '../../shared/agent-fill-map';
import { FigureTexts } from './figure-fields';
import { FIGURES, fromField, toField } from './figures';

/**
 * The eleven figure fields as the assistant's fill reaches them (R-AGENT-011), by the member `<prefix>.<figure>` of the input: a
 * figure as the API counts it (requests, bytes), null for unlimited, written into its field as the field shows it (MB, GB). Against a
 * profile (`base`) a figure that differs from the profile's becomes an override, as typing it does; `open` opens the fields' disclosure.
 */
export function figureFills(
  prefix: string,
  texts: WritableSignal<FigureTexts>,
  options: { readonly overridden?: WritableSignal<ReadonlySet<Figure>>; readonly base?: () => Figures | null; readonly open?: () => void } = {},
): Map<string, FillField> {
  const out = new Map<string, FillField>();
  for (const f of FIGURES) {
    out.set(`${prefix}.${f}`, {
      read: () => {
        const read = fromField(f, texts()[f]);
        return read.ok ? read.value : texts()[f];
      },
      write: (v) => {
        const text = v === null ? '' : typeof v === 'number' && Number.isFinite(v) ? toField(f, v) : null;
        if (text === null || !fromField(f, text).ok) return 'a whole number of at least 1 as the API counts it (requests, bytes), or null for unlimited';
        options.open?.();
        texts.set({ ...untracked(texts), [f]: text });
        const overridden = options.overridden;
        if (overridden) {
          const next = new Set(untracked(overridden));
          if (v === (untracked(() => options.base?.())?.[f] ?? null)) next.delete(f);
          else next.add(f);
          overridden.set(next);
        }
        return null;
      },
    });
  }
  return out;
}

/** A profile of those the form read, chosen as its select does (`choose`: the fields take the profile's figures). */
export function profileFill(key: () => string, profiles: () => readonly LimitProfile[] | null, choose: (key: string) => void): FillField {
  return {
    read: () => key(),
    write: (v) => {
      const keys = (untracked(profiles) ?? []).map((p) => p.key);
      if (typeof v !== 'string' || !keys.includes(v)) return keys.length > 0 ? `the key of a profile, one of ${keys.join(', ')}` : 'a profile once the form has read them';
      choose(v);
      return null;
    },
  };
}
