import { Component, computed, effect, inject, input, linkedSignal, output, untracked, viewChild } from '@angular/core';
import { Api, Field, Filter, Obj } from '../api';
import { either, list } from '../format';
import { t } from '../i18n';
import { Glyph } from '../marks/marks';
import { Pop } from '../marks/pop';
import { knows } from './called';
import { FlowDraft } from './draft';
import { own } from './kinds';
import { valueSaid, valuesOf } from './lines';

interface Offer { value: unknown; label: string; of?: string }

/** The values a field is compared with or given, picked from what it may hold. */
@Component({
  selector: 'app-choose',
  imports: [Glyph, Pop],
  styleUrl: './choose.css',
  template: `
    <button type="button" class="chip fc" [class.need]="!values().length && !none()" [class.invalid]="invalid()" #b aria-haspopup="dialog" [attr.aria-label]="label() + (values().length ? ': ' + said() : '')" (click)="pop.toggle(b)"><span>{{ said() || none() || t('flow.need.value', 'a value') }}</span><app-i m="opens" [s]="12" [b]="true" /></button>
    <app-pop #pop look="pop" role="dialog" [label]="label()">
      @if (pop.open()) {
        <div class="fc-p">
          @if (!fixed() || fixed()!.length > 9) {<input autofocus autocomplete="off" [placeholder]="t('input.find', 'Find')" [attr.aria-label]="t('input.find', 'Find')" #q (input)="typed.set(q.value)" (keydown.enter)="$event.preventDefault(); offered()[0] && tick(offered()[0], pop)" />}
          <div class="fc-l" role="group" [attr.aria-label]="label()">
            @for (o of offered(); track o.value) {<label><input [type]="one() ? 'radio' : 'checkbox'" [name]="uid" [checked]="values().includes(o.value)" (change)="tick(o, pop)" /><span>{{ o.label }}</span>@if (o.of) {<small class="meta">{{ o.of }}</small>}</label>}
            @empty {@if (found()) {<p class="meta">{{ t('input.none', 'No match') }}</p>}}
          </div>
        </div>
      }
    </app-pop>
  `,
})
export class Choose {
  readonly object = input.required<Obj>();
  readonly field = input.required<Field>();
  readonly values = input<unknown[]>([]);
  readonly label = input('');
  readonly none = input('');
  readonly one = input(false);
  readonly invalid = input(false);
  /** Whether all of those picked are meant, or any. */
  readonly all = input(false);
  readonly changed = output<unknown[]>();
  private readonly api = inject(Api);
  private readonly draft = inject(FlowDraft, { optional: true });
  private readonly pop = viewChild(Pop);
  protected readonly t = t;
  protected readonly uid = 'fc' + Math.random().toString(36).slice(2, 7);
  /** What is looked for goes with the field, and as the list closes. */
  protected readonly typed = linkedSignal({ source: () => [this.field(), this.pop()?.open()], computation: () => '' });
  protected readonly found = linkedSignal<Field, Offer[] | undefined>({ source: this.field, computation: () => undefined });
  protected readonly said = computed(() => (this.all() ? list : either)(this.values().map(v => valueSaid(this.api, this.field(), v))));
  protected readonly fixed = computed<Offer[] | undefined>(() => valuesOf(this.api, this.object(), this.field()) ?? (this.field().lookup === 'user' ? [...this.api.people()].map(([value, label]) => ({ value, label })) : undefined));
  protected readonly offered = computed<Offer[]>(() => {
    const q = this.typed().trim().toLowerCase(), all = this.fixed() ?? this.found() ?? [];
    const held = this.fixed() || q ? [] : this.values().filter(v => !all.some(o => o.value === v)).map(value => ({ value, label: valueSaid(this.api, this.field(), value) }));
    return [...held, ...(this.fixed() && q ? all.filter(o => o.label.toLowerCase().includes(q)) : all)];
  });

  constructor() {
    let turn = 0;
    effect(() => {
      const object = this.field().lookup, q = this.typed().trim(), mine = ++turn;
      if (!object || this.fixed() || !this.pop()?.open()) return;
      untracked(() => setTimeout(async () => {
        if (mine !== turn) return;
        const found = await this.find(object, q).catch(() => []);
        if (mine === turn) this.found.set(found);
      }, q ? 150 : 0));
    });
  }

  private async find(object: string, q: string): Promise<Offer[]> {
    const o = this.api.object(object), kept = own().kept, within = this.draft?.spec()?.within ?? [], title = o?.title_field;
    const place = !kept ? undefined : object === kept.object ? 'id' : o?.fields.find(f => f.lookup === kept.object && f.name === kept.object + '_id')?.name;
    if (q && !(place && within.length)) return (await this.api.names(object, q)).map(h => ({ value: h.id, label: h.name, of: h.title }));
    // What belongs to no place is there for every one of them.
    const filters = place && within.length ? [{ field: place, op: 'or', value: [{ field: place, op: 'in', value: within }, { field: place, op: 'blank' }] } as Filter] : [];
    const page = await this.api.list(object, { fields: ['name', ...(title ? [title] : []), ...(place ? [place] : [])], sort: title ? ['-id'] : ['name'], limit: 50, q: q || undefined, filters });
    return page.records.map(r => ({ value: r['id'], label: String(r['name'] ?? ''), of: title ? r[title] : within.length !== 1 ? r[place + '.name'] : undefined }));
  }

  protected tick(o: Offer, pop: Pop) {
    if (this.field().lookup && this.field().lookup !== 'user') knows(this.field().lookup!, Number(o.value), o.label);
    if (this.one()) pop.close(false);
    this.changed.emit(this.one() ? [o.value] : this.values().includes(o.value) ? this.values().filter(v => v !== o.value) : [...this.values(), o.value]);
  }
}
