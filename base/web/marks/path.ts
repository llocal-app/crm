import type { Api } from '../api';
import { app } from '../manifest';

// How far a value is along the path of an object that goes by a picklist, for the mark beside it.
export function valueDashes(api: Api, object: string, value: string): readonly [number, number] | 'won' | 'lost' {
  const path = app.objects[object]!.path!, values = (api.field(object, path.field)?.values ?? []).filter(v => v.is_active);
  if (values.find(v => v.value === value)?.meaning === 'converted') return 'won';
  const lost = lostValue(api, object), open = values.filter(v => v.meaning !== 'converted' && v.value !== lost);
  return [value === lost ? 0 : open.findIndex(v => v.value === value) + 1, open.length];
}
export function lostValue(api: Api, object: string) {
  const path = app.objects[object]!.path!;
  return api.field(object, path.field)?.values?.find(v => v.value.toLowerCase() === path.lost.value)?.value;
}
