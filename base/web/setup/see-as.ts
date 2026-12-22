import { Component, computed, effect, inject, input, output, signal, untracked } from '@angular/core';
import { Api, Catalog, Field, Obj, Rec } from '../api';
import { Face, Glyph, Hidden, Status, Tile } from '../marks/marks';
import { ValueOf } from '../list/value';
import { AccessSettings, FieldRef, SetupApi } from './api';
import { parts, slot, t } from '../i18n';

/** Fields in a sentence, each object's together: "Amount, and Opportunity Products’ Total price and Unit price". */
export function refWords(refs: FieldRef[], here: string): string {
  const and = (xs: string[]) => (xs.length < 2 ? xs.join('') : `${xs.slice(0, -1).join(', ')} and ${xs.at(-1)}`);
  const by = new Map<string, FieldRef[]>();
  for (const r of refs) by.set(r.object, [...(by.get(r.object) ?? []), r]);
  return and([...by].map(([object, rs]) => (object === here ? '' : `${rs[0].of}’ `) + and(rs.map(r => r.label.charAt(0) + r.label.slice(1).toLowerCase()))));
}

interface Line { key: string; label: string; of?: string; object: string; field: string; rec?: Rec; hidden: boolean; soon: boolean }

/**
 * See it as, in a field's panel: a real record of the object as one role is given it, with
 * the field, what is worked out from it, and what it is worked out from (on this record and
 * on the records under it), so a figure left showing is seen before anything is saved. What
 * the role is given now comes from the server; what a Save would hide is marked as such.
 */
@Component({
  selector: 'app-see-as',
  imports: [Hidden, Tile, ValueOf],
  template: `
    <div class="sa3" role="radiogroup" aria-label="See it as">
      <span class="meta">See it as</span>
      @for (r of roles(); track r) {<button type="button" class="chip" role="radio" [attr.aria-checked]="role() === r" [class.on]="role() === r" (click)="role.set(role() === r ? '' : r)">{{ title(r) }}</button>}
    </div>
    @if (role()) {
      <div class="sa3-p" role="region" aria-label="Preview">
        @if (!shown()) {
          <div role="status" aria-label="Loading"><span class="skel" style="width:50%"></span><span class="skel" style="width:80%"></span><span class="skel" style="width:70%"></span></div>
        } @else if (shown()!.closed) {
          <p class="meta">{{ t('access.cant_open', '{role} can’t open {plural, lower}', { role: title(role()), plural: object().plural_label }) }}</p>
        } @else if (!shown()!.name) {
          <p class="meta">{{ t('access.reaches_none_with', '{role} reaches no {plural, lower} with {field} yet', { role: title(role()), plural: object().plural_label, field: label() }) }}</p>
        } @else {
          <p class="sa3-h"><crm-tile [object]="object().name" size="xs" /><b>{{ shown()!.name }}</b><span class="meta">as {{ title(role()) }} is given it</span></p>
          <ul class="sa3-l">
            @for (l of shown()!.lines; track l.key) {
              <li [class.soon]="l.soon"><span class="meta">@if (l.of) {{{ l.of }} · }{{ l.label }}</span>
                @if (l.hidden) {<span class="seen-hid"><crm-hidden />{{ t('access.hidden_none', '{role} sees nothing of it, not even its name', { role: title(role()) }) }}</span>} @else if (l.soon) {<span class="sa3-s"><crm-hidden />{{ t('access.hidden_after_save', 'After Save, {role} sees nothing of it, not even its name', { role: title(role()) }) }}</span>} @else if (l.rec && api.field(l.object, l.field); as f) {<b><crm-value [object]="l.object" [field]="f" [rec]="l.rec" [plain]="true" /></b>}
              </li>
            }
          </ul>
        }
      </div>
    }
  `,
})
export class SeeAs {
  readonly object = input.required<Obj>();
  readonly field = input.required<string>();
  readonly access = input.required<AccessSettings>();
  /** What a Save would hide, by role, as "object.field". */
  readonly soon = input<Record<string, string[]>>({});
  protected readonly api = inject(Api);
  private readonly setup = inject(SetupApi);
  protected readonly role = signal('');
  private readonly got = signal<{ name: string; closed?: boolean; lines: Omit<Line, 'soon'>[] } | undefined>(undefined);
  protected readonly t = t;
  protected readonly roles = computed(() => this.access().roles.map(r => r.name).filter(r => r !== 'admin'));
  protected readonly label = computed(() => this.api.field(this.object().name, this.field())?.label.toLowerCase() ?? '');
  protected readonly shown = computed(() => {
    const g = this.got(), soon = this.soon()[this.role()] ?? [];
    return g && { ...g, lines: g.lines.map(l => ({ ...l, soon: !l.hidden && soon.includes(`${l.object}.${l.field}`) })) };
  });
  protected title(r: string) { return this.access().roles.find(x => x.name === r)?.title ?? r; }

  constructor() {
    effect(() => {
      const role = this.role();
      this.field();
      untracked(() => role && this.load(role));
    });
  }

  private async load(role: string) {
    this.got.set(undefined);
    const o = this.object(), name = this.field(), acc = this.access().objects.find(x => x.object === o.name)!;
    const from = acc.worked_from[name] ?? [];
    const derived = Object.entries(acc.worked_from).filter(([, refs]) => refs.some(x => x.object === o.name && x.field === name)).map(([n]) => n);
    const own = [...new Set([name, ...derived, ...from.filter(x => x.object === o.name).map(x => x.field)])];
    const cat = await this.setup.catalogAs(role);
    if (!cat.objects.some(x => x.name === o.name)) return this.got.set({ name: '', closed: true, lines: [] });
    const hid = (object: string) => cat.objects.find(x => x.name === object)?.hidden ?? [];
    // A record the role reaches, one with the field filled in where the role may ask that of it.
    const filled = hid(o.name).includes(name) ? [] : [{ field: name, op: 'not_blank' }];
    const pick = await this.setup.recordsAs(role, o.name, { limit: '1', fields: 'name', filter: JSON.stringify(filled) });
    const id = pick.records[0]?.['id'];
    if (!id) return this.got.set({ name: '', lines: [] });
    const rec = (await this.setup.recordsAs(role, o.name, { limit: '1', fields: ['name', ...own.filter(f => !hid(o.name).includes(f))].join(','), filter: JSON.stringify([{ field: 'id', op: '=', value: id }]) })).records[0] ?? {};
    const lines: Omit<Line, 'soon'>[] = own.map(f => ({ key: f, label: this.api.field(o.name, f)?.label ?? f, object: o.name, field: f, rec, hidden: hid(o.name).includes(f) }));
    const children = [...new Set(from.filter(x => x.object !== o.name).map(x => x.object))];
    if (children.length) {
      const lists = await this.setup.relatedAs(role, o.name, id).catch(() => []);
      for (const child of children) {
        const via = lists.find(l => l.object === child), fields = from.filter(x => x.object === child);
        if (!via) {
          lines.push(...fields.map(x => ({ key: `${child}.${x.field}`, label: x.label, of: x.of, object: child, field: x.field, hidden: true })));
          continue;
        }
        const rows = (await this.setup.recordsAs(role, child, { limit: '3', fields: ['name', ...fields.map(x => x.field).filter(f => !hid(child).includes(f))].join(','), filter: JSON.stringify([{ field: via.field, op: '=', value: id }]) })).records;
        for (const r of rows) lines.push(...fields.map(x => ({ key: `${child}.${r['id']}.${x.field}`, label: x.label, of: `${r['name'] ?? x.of}`, object: child, field: x.field, rec: r, hidden: hid(child).includes(x.field) })));
      }
    }
    this.got.set({ name: String(rec['name'] ?? pick.records[0]['name'] ?? ''), lines });
  }
}

/**
 * See it as, on Access: a real record's page as the server gives it to one of the people who
 * hold the role (named, so "their own" is plain), laid out as that page is (its sections, two
 * fields to a row; one on a phone), each field it may not see the Hidden mark, each it may not
 * change the lock, and only the acts the server would allow on that very record.
 */
@Component({
  selector: 'app-see-page',
  imports: [Face, Glyph, Hidden, Status, Tile, ValueOf],
  template: `
    <section class="seen" aria-label="Preview">
      <p class="seen-h"><crm-status tone="new">Preview</crm-status>
        @if (seen().me.name; as who) {<span class="seen-who" [title]="t('access.read_as', 'Read as {person}, with {role} alone', { person: who, role: title() })">@for (p of parts('access.seen_through', 'A record as {role} is given it, read by {person}', { role: slot('role'), person: slot('person') }); track $index) {@if (p.slot === 'role') {<b>{{ title() }}</b>} @else if (p.slot) {<span class="seen-p"><crm-face [name]="who" size="sm" />{{ who }}</span>} @else {<span>{{ p.text }}</span>}}</span>}
        @else {<span>A record as <b>{{ title() }}</b> is given it</span><span class="seen-who meta">{{ t('access.held_by_nobody', 'Nobody holds it yet') }}</span>}
        <span class="grow"></span><button type="button" class="btn sm" (click)="left.emit()">Leave</button></p>
      <div class="seen-o" role="tablist" aria-label="Which object">
        @for (o of objects(); track o.name) {<button type="button" role="tab" class="chip" [class.on]="picked() === o.name" [attr.aria-selected]="picked() === o.name" (click)="pick(o.name)"><crm-tile [object]="o.name" size="xs" />{{ o.plural_label }}</button>}
      </div>
      <div class="seen-whose" role="radiogroup" [attr.aria-label]="t('access.whose_record', 'Whose record')">
        <button type="button" class="chip" role="radio" [class.on]="whose() === 'own'" [attr.aria-checked]="whose() === 'own'" (click)="whose.set('own')"><crm-i m="person" [s]="14" />{{ t('access.preview_own', 'One of their own') }}</button>
        <button type="button" class="chip" role="radio" [class.on]="whose() === 'other'" [attr.aria-checked]="whose() === 'other'" (click)="whose.set('other')"><crm-i m="people" [s]="14" />{{ t('access.preview_other', 'A colleague’s') }}</button>
      </div>
      @if (page(); as p) {
        @if (!p.rec) {
          <p class="seen-none meta">@if (whose() !== 'other') {{{ t('access.reaches_none', '{role} reaches no {plural, lower} yet', { role: title(), plural: p.o.plural_label }) }}} @else if (p.exists) {{{ t('access.cant_open_others', '{role} can’t open a colleague’s {plural, lower}: they don’t see them at all, so they can’t change or delete them either.', { role: title(), plural: p.o.plural_label }) }}} @else {{{ t('access.no_others', 'No colleague has {plural, lower} yet.', { plural: p.o.plural_label }) }}}</p>
        } @else {
          <article class="seen-pg" [attr.aria-label]="p.o.label + ' ' + p.rec['name'] + ' as ' + title() + ' sees it'">
            <header class="seen-hd"><crm-tile [object]="p.o.name" /><h3>{{ p.rec['name'] }}</h3>@if (p.rec['owner_id.name']; as owner) {<span class="seen-owner">{{ t('access.owned_by', 'Owned by {person}', { person: owner }) }}</span>}<span class="grow"></span>
              <span class="seen-acts">@if (p.rec['_may']?.change) {<span class="btn sm" aria-disabled="true"><crm-i m="edit" [s]="16" />Edit</span>} @else {<span class="meta">Can’t change it</span>}
              @if (p.rec['_may']?.delete) {<span class="btn sm quiet" aria-disabled="true">Delete</span>} @else {<span class="meta">{{ t('access.cant_delete', 'Can’t delete it') }}</span>}</span>
            </header>
            @for (s of p.sections; track s.label) {
              <h4>{{ s.label }}</h4>
              <dl class="seen-f">
                @for (f of s.fields; track f.name) {
                  <div [class.gone]="p.as.hidden.includes(f.name)"><dt>{{ f.label }}</dt><dd>@if (p.as.hidden.includes(f.name)) {<span class="seen-hid"><crm-hidden />{{ t('access.hidden_none', '{role} sees nothing of it, not even its name', { role: title() }) }}</span>} @else {<crm-value [object]="p.o.name" [field]="f" [rec]="p.rec" [long]="true" [plain]="true" />@if (p.as.read_only.includes(f.name) && p.rec['_may']?.change) {<span class="meta"> read-only</span>}}</dd></div>
                }
              </dl>
            }
          </article>
        }
      } @else {
        <div class="seen-pg" role="status" aria-label="Reading a record as this role"><span class="skel" style="width:40%;height:24px"></span>@for (r of [0, 1, 2, 3]; track r) {<span class="skel" [style.width.%]="30 + r * 12"></span>}</div>
      }
    </section>
  `,
})
export class SeePage {
  readonly role = input.required<string>();
  readonly title = input.required<string>();
  /** The catalog as the server gives it to the role. */
  readonly seen = input.required<Catalog>();
  readonly left = output();
  private readonly api = inject(Api);
  private readonly setup = inject(SetupApi);
  protected readonly picked = signal('');
  protected readonly t = t;
  protected readonly parts = parts;
  protected readonly slot = slot;
  protected readonly page = signal<{ o: Obj; as: Obj; sections: { label: string; fields: Field[] }[]; rec?: Rec; exists?: boolean } | undefined>(undefined);
  /** Whose record the page is: the first the role reaches, until one the person owns or a colleague's is asked for. */
  protected readonly whose = signal<'' | 'own' | 'other'>('');
  /** What the role meets that has a page: Admin's catalog lays it out, the role's says what it may. */
  protected readonly objects = computed(() => this.seen().objects.filter(o => o.kind === 'record' && this.api.object(o.name)?.sections?.length));

  /** Until a chip is pressed, the page shown is the first the role reaches a record of: a deal's, if it reaches one. */
  private auto = true;

  constructor() {
    effect(() => {
      const objects = this.objects();
      this.auto = true;
      untracked(() => this.picked.set((objects.find(o => o.name === 'opportunity') ?? objects[0])?.name ?? ''));
    });
    effect(() => {
      const name = this.picked(), role = this.role(), whose = this.whose();
      untracked(() => name && this.load(role, name, whose));
    });
  }
  protected pick(name: string) {
    this.auto = false;
    this.picked.set(name);
  }

  private async load(role: string, name: string, whose: '' | 'own' | 'other') {
    this.page.set(undefined);
    const o = this.api.object(name)!, as = this.seen().objects.find(x => x.name === name)!, me = this.seen().me.id;
    const owner = JSON.stringify(me && whose ? [{ field: 'owner_id', op: whose === 'own' ? '=' : '!=', value: me }] : []);
    const sections = o.sections!.map(s => ({ label: s.label, fields: s.fields.map(f => this.api.field(name, f)).filter((f): f is Field => !!f) })).filter(s => s.fields.length);
    const fields = [...new Set(['name', ...sections.flatMap(s => s.fields.map(f => f.name)).filter(f => !as.hidden.includes(f))])];
    const rec = (await this.setup.recordsAs(role, name, { limit: '1', fields: [...fields, 'owner_id.name'].join(','), filter: owner })).records[0];
    // A colleague's the role can't open: said so only where one exists.
    const exists = !rec && whose === 'other' && (await this.setup.recordsAs('', name, { limit: '1', fields: 'name', filter: owner })).records.length > 0;
    // The page as it reads: what holds a value, and every field kept from the role; a section with neither is left out.
    const shown = rec ? sections.map(s => ({ ...s, fields: s.fields.filter(f => as.hidden.includes(f.name) || (rec[f.name] != null && rec[f.name] !== '' && rec[f.name] !== false)) })).filter(s => s.fields.length) : sections;
    if (this.picked() !== name || this.role() !== role || this.whose() !== whose) return;
    const next = this.objects().filter(x => x.name !== 'opportunity').find((_, i, all) => i > all.findIndex(y => y.name === name));
    if (!rec && this.auto && !whose && next) return this.picked.set(next.name);
    this.auto = false;
    this.page.set({ o, as, sections: shown, rec, exists });
  }
}
