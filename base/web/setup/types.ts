import { Component, input } from '@angular/core';
import { Field, Obj } from '../api';
import { Glyph, Meaning } from '../marks/marks';

export interface Kind { type: string; label: string; tg?: string; glyph?: Meaning }

export const common: Kind[] = [
  { type: 'text', label: 'Text', tg: 'Aa' }, { type: 'number', label: 'Number', tg: '#' }, { type: 'currency', label: 'Money', tg: '$' },
  { type: 'date', label: 'Date', glyph: 'date' }, { type: 'picklist', label: 'Picklist', glyph: 'picklist' }, { type: 'checkbox', label: 'Checkbox', glyph: 'checkbox' },
  { type: 'lookup', label: 'Lookup', glyph: 'lookup' }, { type: 'email', label: 'Email', tg: '@' },
];
export const rest: Kind[] = [
  { type: 'long_text', label: 'Long text', tg: '¶' }, { type: 'percent', label: 'Percent', tg: '%' }, { type: 'datetime', label: 'Date and time', glyph: 'calendar' },
  { type: 'master_detail', label: 'Master-detail', glyph: 'lookup' }, { type: 'multi_picklist', label: 'Pick many', glyph: 'bullets' }, { type: 'phone', label: 'Phone', glyph: 'call' }, { type: 'url', label: 'Web address', glyph: 'web' },
  { type: 'rich_text', label: 'Rich text', tg: 'B' }, { type: 'auto_number', label: 'Numbered', tg: '1²' }, { type: 'formula', label: 'Formula', tg: 'ƒ' }, { type: 'rollup', label: 'Roll-up', tg: 'Σ' },
];
const extra: Kind[] = [{ type: 'stage', label: 'Path', glyph: 'adjust' }];
export const kinds = [...common, ...rest, ...extra];
export const kindOf = (type: string): Kind => kinds.find(k => k.type === type) ?? { type, label: type, tg: 'Aa' };
export const typeOf = (f: Field) => (f.type === 'lookup' && f.on_delete === 'cascade' && f.is_required ? 'master_detail' : f.type);

export const gives = [
  { value: 'number', label: 'Number' }, { value: 'currency', label: 'Money' }, { value: 'percent', label: 'Percent' },
  { value: 'text', label: 'Text' }, { value: 'date', label: 'Date' }, { value: 'checkbox', label: 'Yes or no' },
];

export function detail(f: Field & { lookup?: string; formula?: string; format?: string; rollup?: { fn: string; object: string; field?: string } }, label: (o: string) => string, field: (o: string, f: string) => string): string {
  switch (f.type) {
    case 'picklist': case 'multi_picklist': return `${f.values?.filter(v => v.is_active).length ?? 0} values`;
    case 'lookup': return f.lookup ? label(f.lookup) : '';
    case 'formula': return gives.find(g => g.value === f.formula_type)?.label ?? '';
    case 'auto_number': return f.format ?? '';
    case 'stage': return 'set in Pipelines';
    case 'rollup': {
      const r = f.rollup!;
      return r.fn === 'count' ? `Count of ${label(r.object)}` : `${r.fn.charAt(0).toUpperCase() + r.fn.slice(1)} of ${field(r.object, r.field!)}`;
    }
  }
  return '';
}

@Component({
  selector: 'app-tg',
  imports: [Glyph],
  host: { class: 'tg', 'aria-hidden': 'true' },
  template: `@if (kind().glyph; as g) {<app-i [m]="g" [s]="16" />} @else {{{ kind().tg }}}`,
})
export class TypeMark {
  readonly type = input.required<string>();
  protected kind = () => kindOf(this.type());
}

export function grouped(objects: Obj[]) {
  const core = ['lead', 'account', 'contact', 'opportunity', 'case', 'campaign'];
  const records = objects.filter(o => o.kind === 'record' || o.kind === 'detail');
  return [
    { label: 'Core', objects: core.map(n => records.find(o => o.name === n)).filter(o => !!o) },
    { label: 'Other', objects: records.filter(o => !o.is_custom && !core.includes(o.name)) },
    { label: 'Yours', objects: records.filter(o => o.is_custom) },
  ];
}
