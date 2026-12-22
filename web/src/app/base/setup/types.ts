import { Component, input } from '@angular/core';
import { Field, Obj } from '../api';
import { Glyph, Meaning } from '../marks/marks';
import { t } from '../i18n';
import type { Said } from '../manifest';
import { own } from './kind';

export interface Kind { type: string; label: string; tg?: string; glyph?: Meaning }
const named = (type: string, said: Said, look: Pick<Kind, 'tg' | 'glyph'>): Kind => ({ type, get label() { return said(); }, ...look });

export const common = [
  named('text', () => t('setup.type.text', 'Text'), {}), named('number', () => t('setup.type.number', 'Number'), { tg: '#' }), named('currency', () => t('setup.type.money', 'Money'), { tg: '$' }),
  named('date', () => t('setup.type.date', 'Date'), { glyph: 'date' }), named('picklist', () => t('setup.type.picklist', 'Picklist'), { glyph: 'picklist' }), named('checkbox', () => t('setup.type.checkbox', 'Checkbox'), { glyph: 'checkbox' }),
  named('lookup', () => t('setup.type.lookup', 'Lookup'), { glyph: 'lookup' }), named('email', () => t('setup.type.email', 'Email'), { tg: '@' }),
];
export const rest = [
  named('long_text', () => t('setup.type.long_text', 'Long text'), { tg: '¶' }), named('percent', () => t('setup.type.percent', 'Percent'), { tg: '%' }), named('datetime', () => t('setup.type.datetime', 'Date and time'), { glyph: 'calendar' }),
  named('master_detail', () => t('setup.type.master_detail', 'Master-detail'), { glyph: 'lookup' }), named('multi_picklist', () => t('setup.type.pick_many', 'Pick many'), { glyph: 'bullets' }), named('phone', () => t('setup.type.phone', 'Phone'), { glyph: 'call' }), named('url', () => t('setup.type.url', 'Web address'), { glyph: 'web' }),
  named('rich_text', () => t('setup.type.rich_text', 'Rich text'), { tg: 'B' }), named('auto_number', () => t('setup.type.numbered', 'Numbered'), { tg: '1²' }), named('formula', () => t('setup.type.formula', 'Formula'), { tg: 'ƒ' }), named('rollup', () => t('setup.type.rollup', 'Roll-up'), { tg: 'Σ' }),
];
export const kinds = [...common, ...rest, named('stage', () => t('setup.type.path', 'Path'), { glyph: 'adjust' })];
export const kindOf = (type: string): Kind => kinds.find(k => k.type === type) ?? { type, label: type };
export const typeOf = (f: Field) => (f.type === 'lookup' && f.on_delete === 'cascade' && f.is_required ? 'master_detail' : f.type);

export const gives = () => [
  { value: 'number', label: t('setup.type.number', 'Number') }, { value: 'currency', label: t('setup.type.money', 'Money') }, { value: 'percent', label: t('setup.type.percent', 'Percent') },
  { value: 'text', label: t('setup.type.text', 'Text') }, { value: 'date', label: t('setup.type.date', 'Date') }, { value: 'checkbox', label: t('setup.type.yes_no', 'Yes or no') },
];

const most: Record<string, (field: string) => string> = {
  sum: field => t('setup.type.sum_of', 'Sum of {field}', { field }), min: field => t('setup.type.min_of', 'Least of {field}', { field }), max: field => t('setup.type.max_of', 'Most of {field}', { field }), avg: field => t('setup.type.avg_of', 'Average of {field}', { field }),
};

export function detail(f: Field & { lookup?: string; formula?: string; format?: string; rollup?: { fn: string; object: string; field?: string } }, label: (o: string) => string, field: (o: string, f: string) => string): string {
  switch (f.type) {
    case 'picklist': case 'multi_picklist': return t('setup.type.values', '{n, plural, one {# value} other {# values}}', { n: f.values?.filter(v => v.is_active).length ?? 0 });
    case 'lookup': return f.lookup ? label(f.lookup) : '';
    case 'formula': return gives().find(g => g.value === f.formula_type)?.label ?? '';
    case 'auto_number': return f.format ?? '';
    case 'stage': return t('setup.type.in_pipelines', 'set in Pipelines');
    case 'rollup': {
      const r = f.rollup!;
      return r.fn === 'count' ? t('setup.type.count_of', 'Count of {objects}', { objects: label(r.object) }) : most[r.fn](field(r.object, r.field!));
    }
  }
  return '';
}

@Component({
  selector: 'app-tg',
  imports: [Glyph],
  host: { class: 'tg', 'aria-hidden': 'true' },
  template: `@if (kind().glyph; as g) {<app-i [m]="g" [s]="16" />} @else {{{ kind().tg ?? t('setup.type.letters', 'Aa') }}}`,
})
export class TypeMark {
  readonly type = input.required<string>();
  protected kind = () => kindOf(this.type());
  protected readonly t = t;
}

export function grouped(objects: Obj[]) {
  const { core } = own();
  const records = objects.filter(o => o.kind === 'record' || o.kind === 'detail');
  return [
    { label: t('setup.group_core', 'Core'), objects: core.map(n => records.find(o => o.name === n)).filter(o => !!o) },
    { label: t('setup.group_other', 'Other'), objects: records.filter(o => !o.is_custom && !core.includes(o.name)) },
    { label: t('setup.group_yours', 'Yours'), objects: records.filter(o => o.is_custom) },
  ];
}
