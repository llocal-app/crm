import { signal } from '@angular/core';
import type { Api } from '../api';
import { t } from '../i18n';

const known = signal<Record<string, string>>({}), wanted = new Map<string, Set<number>>();
const know = (object: string, named: [number, string][]) => known.update(all => ({ ...all, ...Object.fromEntries(named.map(([id, name]) => [`${object}:${id}`, name])) }));
export const knows = (object: string, id: number, name: string) => know(object, [[id, name]]);

/** What a record is called: one not known yet is asked for with whatever else is wanted at that moment, and is … until then. */
export function called(api: Api, object: string, id: number): string {
  if (object === 'user') return api.people().get(id) ?? '';
  const name = known()[`${object}:${id}`];
  if (name === undefined) {
    if (!wanted.size) setTimeout(() => ask(api));
    wanted.set(object, (wanted.get(object) ?? new Set()).add(id));
  }
  return name ?? '…';
}
async function ask(api: Api) {
  const all = [...wanted];
  wanted.clear();
  for (const [object, ids] of all) {
    const page = await api.list(object, { fields: ['name'], filters: [{ field: 'id', op: 'in', value: [...ids] }], limit: 200 }).catch(() => undefined);
    know(object, [...ids].map(id => [id, String(page?.records.find(r => r['id'] === id)?.['name'] ?? t('input.unseen', 'One you can’t see'))]));
  }
}
