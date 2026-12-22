import { NgComponentOutlet, NgTemplateOutlet } from '@angular/common';
import { Component, ElementRef, Injector, afterNextRender, computed, effect, inject, input, output, signal, untracked, ViewEncapsulation } from '@angular/core';
import { RouterLink } from '@angular/router';
import { BytesPipe, Toasts } from '../../ui';
import { Api, Field, Rec, Tag, refusal } from '../api';
import { draftOf, drafted } from '../editor/draft';
import { RichField } from '../editor/field';
import { InputOf } from '../form/input';
import { brief, lower, when } from '../format';
import { t } from '../i18n';
import { ValueOf } from '../list/value';
import { Add, Count, Face, FileMark, Glyph, Hidden, Info, Late, Meaning, StageMark, Status, Tile } from '../marks/marks';
import { FileInfo, RecordApi } from './api';
import { freshFields } from './fresh';
import { AboutKind, List } from './kind';

@Component({
  selector: 'app-about',
  encapsulation: ViewEncapsulation.None,
  styles: `
.fe-c{display:grid;gap:10px;margin-top:8px;padding:10px 12px;border-radius:12px;background:var(--warn-wash)}
.fe-v{display:grid;grid-template-columns:auto minmax(0,1fr);align-items:baseline;gap:6px 12px;margin:0}
.fe-v dt{color:var(--ink-mute);font-size:var(--m);font-weight:var(--weight-strong)}
.fe-v dd{display:flex;flex-wrap:wrap;align-items:center;gap:4px 8px;min-width:0;margin:0;overflow-wrap:anywhere}
.fe-v dd b{font-weight:var(--weight-strong)}
.fe-v .meta{display:inline-flex;align-items:center;gap:6px}
.fe-b{display:flex;gap:6px}`,
  imports: [Add, BytesPipe, Count, Face, FileMark, Glyph, Hidden, Info, InputOf, Late, NgComponentOutlet, NgTemplateOutlet, RichField, RouterLink, StageMark, Status, Tile, ValueOf],
  host: { class: 'about' },
  template: `
    @let r = rec();
    @let ob = o();
    @if (sections().length || tags().length || followers().length) {
      <section class="card ab" [attr.aria-label]="t('record.details', 'Details')">
        @if (!all()) {
          @if (facts().length) {
            <dl class="fl">@for (f of facts(); track f.name) {<ng-container *ngTemplateOutlet="row; context: { $implicit: f }" />}</dl>
          }
          @for (f of prose(); track f.name) {
            @if (api.kind(f) === 'rich_text') {
              <app-rich-field class="ab-rich" [object]="ob.name" [rec]="r" [field]="f" [may]="can(f)" [open]="editing() === f.name" [fold]="320" (saved)="saved.emit($event)" (closed)="cancel()" />
            } @else if (editing() === f.name) {
              <div class="fact-e"><label [for]="'e-' + f.name">{{ f.label }}</label><ng-container *ngTemplateOutlet="ed; context: { $implicit: f }" /></div>
            } @else {
              <p class="ab-p" [class.can]="can(f)" [title]="f.label" (dblclick)="dbl(f)" (click)="tap(f)"><app-value [object]="ob.name" [field]="f" [rec]="r" [long]="true" /><ng-container *ngTemplateOutlet="byAgent; context: { $implicit: f }" />@if (can(f)) {<button type="button" class="pen" [attr.aria-label]="t('table.edit', 'Edit {field, lower}', { field: f.label })" (click)="edit(f)"><app-i m="edit" [s]="12" [b]="true" /></button>}</p>
            }
          }
          @if (offering().length || editingAdd()) {
            <div class="adds">
              @for (f of offering(); track f.name) {
                @if (editing() === f.name) {
                  <div class="fact-e"><label [for]="'e-' + f.name">{{ f.label }}</label><ng-container *ngTemplateOutlet="ed; context: { $implicit: f }" /></div>
                } @else {
                  <button type="button" class="addb" (click)="edit(f)"><app-add>{{ f.label }}</app-add></button>
                }
              }
            </div>
          }
        } @else {
          @for (sec of sections(); track sec.label) {
            @if (shown(sec.fields).length || unfolded().has(sec.label)) {
              <h3 class="fl-h">{{ sec.label }}</h3>
              <dl class="fl">@for (f of shown(sec.fields); track f.name) {<ng-container *ngTemplateOutlet="row; context: { $implicit: f, sec: sec.label }" />}</dl>
              @if (lacking(sec.fields).length) {
                <div class="adds">@for (f of lacking(sec.fields); track f.name) {<button type="button" class="addb" (click)="edit(f)"><app-add>{{ f.label }}</app-add></button>}</div>
              }
            } @else {
              <div class="adds"><button type="button" class="addb" (click)="unfoldSection(sec.label)"><app-add>{{ sec.label }}</app-add></button></div>
            }
          }
        }
        @if (kind().facts; as part) {<ng-container *ngComponentOutlet="part; inputs: { kind: kind() }" />}
        <div class="ab-f">
          @for (g of tags(); track g.name) {
            <span class="chip tagc">{{ g.name }}@if (may()) {<button type="button" [attr.aria-label]="t('about.remove_tag', 'Remove the tag {name}', { name: g.name })" (click)="untag(g.name)"><app-i m="remove" [s]="12" [b]="true" /></button>}</span>
          }
          @if (may()) {
            @if (tagging()) {
              <input class="chip chipin" #tg [attr.aria-label]="t('about.tag', 'Tag')" [placeholder]="t('about.tag', 'Tag')" list="ab-tags" (keydown.enter)="tag(tg.value); tg.value = ''" (keydown.escape)="$event.stopPropagation(); tagging.set(false)" (blur)="tag(tg.value); tagging.set(false)" (input)="suggest(tg.value)" />
              <datalist id="ab-tags">@for (g of known(); track g.name) {<option [value]="g.name"></option>}</datalist>
            } @else {
              <button type="button" class="addb" (click)="startTag()"><app-add>{{ t('about.tag', 'Tag') }}</app-add></button>
            }
            @if (calm() && !files().length) {<button type="button" class="addb" (click)="pick.click()"><app-add>{{ t('about.file', 'File') }}</app-add></button>}
          }
          <span class="grow"></span>
          @if (followers().length) {
            <span class="flw" [attr.aria-label]="t('about.followed_by', 'Followed by {names}', { names: followerNames() })" [title]="t('about.following_names', 'Following: {names}', { names: followerNames() })"><span class="meta">{{ t('about.following', 'Following') }}</span><span class="avs lap">@for (p of followers().slice(0, 4); track p.id) {<app-face [name]="p.name" size="sm" />}</span></span>
          }
          @if (sections().length) {
            <button type="button" class="morefields" [attr.aria-expanded]="all()" (click)="all.set(!all())"><app-i [m]="all() ? 'folds' : 'opens'" [s]="12" [b]="true" />{{ all() ? t('about.fewer', 'Fewer') : t('about.all_fields', 'All fields') }}</button>
          }
        </div>
      </section>
    }

    @if (lists(); as cards) {
      @for (l of cards; track l.key) {
        @if (l.part; as part) {<ng-container *ngComponentOutlet="part; inputs: { kind: kind() }" />}
        @else if (l.count || l.foot || l.none) {
          <section class="card" [attr.aria-label]="l.label">
            @if (!l.count && l.none; as none) {
              <div class="card-h"><h2>{{ l.label }}</h2></div>
              <div class="rel-row rel-empty"><app-face [name]="null" /><span class="t meta">{{ none.word }}</span>@if (addable(l)) {<button type="button" class="btn sm" (click)="add(l)"><app-i m="add" [s]="16" />{{ none.act }}</button>}</div>
            } @else {
              <div class="card-h"><h2>@if (l.all) {<a [routerLink]="['/o', l.object]" [queryParams]="allOf(l)">{{ l.label }}</a>} @else {{{ l.label }}}@if (l.count) {<app-count [n]="l.count" />}</h2>@if (l.sum != null) {<b class="rel-sum">{{ api.money(l.sum) }}</b>}@if (addable(l)) {<button type="button" class="btn quiet sm icon" [attr.aria-label]="t('list.new_one', 'New {object, lower}', { object: api.object(l.object)!.label })" (click)="add(l)"><app-i m="add" /></button>}</div>
            }
            @for (c of l.records; track c['id']) {<ng-container *ngTemplateOutlet="rowT; context: { $implicit: kind().row(l, c), l: l, c: c }" />}
            @if (l.fold; as fold) {
              @let shown = unfold() ?? !l.records.length;
              <button type="button" class="rel-row rel-fold" [attr.aria-expanded]="shown" (click)="unfold.set(!shown)"><span class="t">{{ fold.word }}</span><app-count [n]="fold.count" /><span class="grow"></span><app-i [m]="shown ? 'folds' : 'opens'" [s]="12" [b]="true" /></button>
              @if (shown) {@for (c of fold.records; track c['id']) {<ng-container *ngTemplateOutlet="rowT; context: { $implicit: kind().row(l, c), l: l, c: c, over: true }" />}}
            }
            @if (l.foot; as part) {<ng-container *ngComponentOutlet="part; inputs: { kind: kind() }" />}
            @if (l.count > l.records.length) {<a class="rel-row rel-all" [routerLink]="['/o', l.object]" [queryParams]="allOf(l)">{{ t('about.all_n', 'All {n, number}', { n: l.count }) }}<app-i m="go" [s]="14" [b]="true" /></a>}
          </section>
        }
      }
      @if (files().length) {
        <section class="card" [attr.aria-label]="t('about.files', 'Files')">
          <div class="card-h"><h2>{{ t('about.files', 'Files') }}<app-count [n]="files().length" /></h2>@if (may()) {<button type="button" class="btn quiet sm icon" [attr.aria-label]="t('about.add_file', 'Add a file')" (click)="pick.click()"><app-i m="add" /></button>}</div>
          @for (f of files(); track f.id) {
            <div class="rel-row"><app-file [name]="f.name" /><a [href]="'/api/files/' + f.id" target="_blank" rel="noopener"><span class="t">{{ f.name }}</span></a><span class="end meta">{{ f.size | bytes }}</span>
              @if (may()) {<button type="button" class="rel-x" [attr.aria-label]="t('about.remove', 'Remove {name}', { name: f.name })" (click)="removeFile(f)"><app-i m="remove" [s]="12" [b]="true" /></button>}
            </div>
          }
        </section>
      }
      @if (empties(cards).length || (may() && !files().length && !calm())) {
        <section class="card rel-none" [attr.aria-label]="t('about.add', 'Add')">
          @for (l of empties(cards); track l.key) {<button type="button" class="addb" (click)="add(l)"><app-add>{{ l.add ?? l.label }}</app-add></button>}
          @if (may() && !files().length && !calm()) {<button type="button" class="addb" (click)="pick.click()"><app-add>{{ t('about.files', 'Files') }}</app-add></button>}
        </section>
      }
    } @else {
      <section class="card skel-c" role="status" [attr.aria-label]="t('common.loading', 'Loading')"><span class="skel" [style.width.%]="30"></span><span class="skel" [style.width.%]="70"></span><span class="skel" [style.width.%]="55"></span></section>
    }
    <input type="file" hidden multiple #pick [attr.aria-label]="t('about.files_to_add', 'Files to add')" (change)="addFiles(pick.files); pick.value = ''" />

    <ng-template #row let-f let-sec="sec">
      <div class="fl-r" [class.can]="can(f)" [class.long]="isLong(f)" [class.reach]="!!glyphOf(f)" (dblclick)="!whole(f) && dbl(f)" (click)="editing() !== f.name && !whole(f) && tap(f)">
        @if (!(isLong(f) && f.label === sec)) {<dt>@if (editing() === f.name) {<label [for]="'e-' + f.name">{{ f.label }}</label>} @else {{{ f.label }}}@if (f.help) {<app-info [text]="f.help" />}</dt>}
        <dd>
          @if (f.type === 'rich_text') {
            <app-rich-field [object]="ob.name" [rec]="r" [field]="f" [may]="can(f)" [open]="editing() === f.name" (saved)="saved.emit($event)" (closed)="cancel()" />
          } @else if (editing() === f.name) {
            <ng-container *ngTemplateOutlet="ed; context: { $implicit: f }" />
          } @else {
            @if (api.kind(f) === 'checkbox' && can(f)) {
              <button type="button" role="switch" class="sw" [class.on]="!!r[f.name]" [attr.aria-checked]="!!r[f.name]" [attr.aria-label]="f.label" (click)="$event.stopPropagation(); edit(f)"></button>
            } @else {
              @if (chipped(f) && api.kind(f) !== 'checkbox') {<span>{{ said(f, r) }}</span>} @else {<app-value [object]="ob.name" [field]="f" [rec]="r" [long]="true" />}
              <ng-container *ngTemplateOutlet="byAgent; context: { $implicit: f }" />
              @if (can(f)) {<button type="button" class="pen" [attr.aria-label]="t('table.edit', 'Edit {field, lower}', { field: f.label })" (click)="edit(f)"><app-i m="edit" [s]="12" [b]="true" /></button>}
            }
          }
          @if (f.problem) {<app-late>{{ f.problem }}</app-late>}
        </dd>
      </div>
    </ng-template>
    <ng-template #byAgent let-f>@if (kind().spark(f.name); as part) {<ng-container *ngComponentOutlet="part; inputs: { kind: kind(), field: f.name }" />}</ng-template>
    <ng-template #rowT let-w let-l="l" let-c="c" let-over="over">
      @if (w.reach) {
        <div class="rel-row"><app-face [name]="w.face" /><a [routerLink]="w.link"><span class="t">{{ w.title }}</span>@if (w.meta) {<span class="m">{{ w.meta }}</span>}</a>
          @for (b of w.reach; track b.href) {<a class="rbtn" [href]="b.href" [attr.aria-label]="b.label" [title]="b.about"><app-i [m]="b.glyph" [s]="16" /></a>}
        </div>
      } @else {
        <a class="rel-row" [class.landed]="w.lit" [class.closed]="over" [routerLink]="w.link">
          @if (w.face) {<app-face [name]="w.face" />} @else if (w.tile) {<app-tile [object]="w.tile" size="sm" />}
          <div><span class="t">{{ w.title }}</span>@if (w.stage; as st) {<span class="m stage"><app-stage [n]="st.n" />{{ st.word }}@if (over && st.day) {<span> · {{ st.day }}</span>}</span>} @else if (w.meta) {<span class="m">{{ w.meta }}</span>}</div>
          @if (w.role) {<span class="role" [title]="w.role.about">{{ w.role.word }}</span>}
          @if (w.status) {<app-status [tone]="w.status.tone">{{ w.status.word }}</app-status>}
          @if (w.end != null) {<span class="end">{{ w.end }}</span>} @else if (w.hidden) {<app-hidden />}
          @if (w.value; as f) {<span class="end"><app-value [object]="l.object" [field]="f" [rec]="c" [bare]="true" [plain]="true" /></span>}
        </a>
      }
    </ng-template>
    <ng-template #ed let-f>
      <div class="fe" (keydown.escape)="$event.stopPropagation(); cancel()" (focusout)="left($event)" >
        <app-input [object]="ob.name" [field]="f" [rec]="draft()" [for]="'e-' + f.name" [invalid]="!!error()" (changed)="typed($event)" (done)="save()" />
        @if (theirs()) {
          <div class="fe-c" role="alert" [title]="error()">
            <span class="sr-only">{{ error() }}</span>
            <dl class="fe-v">
              <dt>{{ t('about.yours', 'Yours') }}</dt><dd>{{ textOf(draft(), f.name) || t('timeline.empty', 'empty') }}</dd>
              <dt>{{ t('about.theirs', 'Theirs') }}</dt><dd><b>{{ textOf(theirs()!, f.name) || t('timeline.empty', 'empty') }}</b>@if (theirs()!['updated_by.name']; as who) {<span class="meta"><app-face [name]="who" size="sm" />{{ who }} · {{ when(theirs()!['updated_at']) }}</span>}</dd>
            </dl>
            <span class="fe-b"><button type="button" class="btn sm primary" [attr.aria-label]="theirWord()" (click)="useTheirs()">{{ t('about.use_theirs', 'Use theirs') }}</button><button type="button" class="btn sm" (click)="save()">{{ t('about.keep_mine', 'Keep mine') }}</button></span>
          </div>
        } @else if (error()) {<p class="field-error" role="alert"><app-i m="late" [s]="14" [b]="true" />{{ error() }}</p>}
      </div>
    </ng-template>
  `,
})
export class About {
  readonly kind = input.required<AboutKind>();
  protected readonly object = computed(() => this.kind().page.object());
  protected readonly rec = computed(() => this.kind().page.rec()!);
  readonly head = input(new Set<string>());
  readonly asked = input<string[]>([]);
  readonly tick = input(0);
  readonly calm = input(false);
  readonly saved = output<Rec>();
  readonly asking = output<boolean>();
  protected readonly api = inject(Api);
  private readonly records = inject(RecordApi);
  private readonly toasts = inject(Toasts);
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef);
  private readonly injector = inject(Injector);
  protected readonly lower = lower;
  protected readonly t = t;
  protected readonly unfold = signal<boolean | undefined>(undefined);

  protected readonly o = computed(() => this.api.object(this.object())!);
  protected readonly may = computed(() => this.kind().page.may());
  protected readonly all = signal(false);
  protected readonly editing = signal('');
  protected readonly draft = signal<Rec>({});
  protected readonly error = signal('');
  protected readonly theirs = signal<Rec | undefined>(undefined);
  private base: Rec = {};
  protected readonly files = signal<FileInfo[]>([]);
  protected readonly tags = signal<Tag[]>([]);
  protected readonly known = signal<Tag[]>([]);
  protected readonly tagging = signal(false);
  protected readonly followers = signal<{ id: number; name: string }[]>([]);
  protected readonly followerNames = computed(() => this.followers().map(p => p.name).join(', '));
  protected readonly touch = this.api.browser && matchMedia('(pointer: coarse)').matches;

  protected readonly sections = computed(() => {
    const o = this.o(), r = this.rec(), alone = !!this.api.cat()?.alone;
    return (o.sections ?? []).map(sec => ({ label: sec.label, fields: sec.fields.flatMap(n => o.fields.filter(f => f.name === n && !this.head().has(n) && !n.startsWith('has_manual_') && !(alone && (n.startsWith('owner_') || /_by$/.test(n))) && (this.has(r, f) || this.can(f)))) })).filter(sec => sec.fields.length);
  });
  protected readonly facts = computed(() => (this.sections()[0]?.fields ?? []).filter(f => !this.isLong(f) && !f.name.startsWith('owner_') && (this.has(this.rec(), f) || this.editing() === f.name) && !this.adds().includes(f)));
  protected readonly prose = computed(() => this.sections().flatMap(sec => sec.fields).filter(f => this.isLong(f) && (this.has(this.rec(), f) || this.editing() === f.name)));
  protected readonly adds = computed(() => (this.sections()[0]?.fields ?? []).filter(f => !this.has(this.rec(), f) && this.can(f) && !f.name.startsWith('owner_') && this.api.kind(f) !== 'checkbox' && !this.isLong(f) && !/_reason$|^lost_to$/.test(f.name) && !this.asked().includes(f.name)));
  protected readonly editingAdd = computed(() => this.adds().some(f => f.name === this.editing()) || this.fresh().some(f => f.name === this.editing()));
  private readonly fresh = computed(() => { const names = freshFields(this.object()); return this.sections().flatMap(sec => sec.fields).filter(f => names.includes(f.name) && !this.has(this.rec(), f) && this.can(f)); });
  protected readonly offering = computed(() => [...new Set([...this.adds().slice(0, 3), ...this.fresh()])]);
  protected readonly unfolded = signal(new Set<string>());
  protected unfoldSection(label: string) { this.unfolded.update(s => new Set(s).add(label)); }
  protected shown(fields: Field[]) { return fields.filter(f => this.has(this.rec(), f) || this.editing() === f.name); }
  protected lacking(fields: Field[]) { return fields.filter(f => !this.has(this.rec(), f) && this.editing() !== f.name && this.can(f) && !this.asked().includes(f.name) && (this.closed() || !/_reason$|^lost_to$/.test(f.name))); }
  private readonly closed = computed(() => this.api.closed(this.object(), this.rec()));
  protected readonly theirWord = computed(() => {
    const f = this.o().fields.find(x => x.name === this.editing()), v = this.theirs()?.[this.editing()];
    return f && !f.values && f.type !== 'lookup' && (typeof v === 'string' || typeof v === 'number') && String(v).length <= 24 ? t('about.use', 'Use {value}', { value: String(v) }) : t('about.use_theirs', 'Use theirs');
  });

  protected readonly lists = computed(() => { const related = this.kind().page.related(); return related && this.kind().lists(related); });

  constructor() {
    effect(() => {
      const object = this.object(), id = this.rec()['id'] as number;
      this.tick();
      untracked(async () => {
        const [files, tags, followers] = await Promise.all([this.records.files(object, id), this.records.tags(object, id), this.records.followers(object, id)]);
        this.files.set(files); this.tags.set(tags); this.followers.set(followers);
      });
    });
    effect(() => this.asking.emit(!!this.theirs()));
    effect(() => {
      this.object(); this.id();
      untracked(() => { this.editing.set(''); this.all.set(false); this.tagging.set(false); this.unfolded.set(new Set()); this.unfold.set(undefined); });
    });
  }
  private readonly id = computed(() => this.rec()['id'] as number);
  protected readonly when = when;
  protected textOf(r: Rec, name: string) { return this.valueOf(r, name); }
  private valueOf(r: Rec, name: string) { const v = r[name + '.name'] ?? r[name]; return v == null ? '' : String(v); }

  protected has(r: Rec, f: Field) { const v = r[f.name]; return (this.api.kind(f) === 'rich_text' && !!drafted(draftOf(this.api, this.object(), r['id'], f.name))) || v != null && v !== '' && !(Array.isArray(v) && !v.length) && !(this.api.kind(f) === 'checkbox' && !v); }
  protected can(f: Field) { return this.api.editable(this.o(), f, this.rec()); }
  protected whole(f: Field) { return ['checkbox', 'rich_text'].includes(this.api.kind(f)); }
  protected isLong(f: Field) { return ['long_text', 'rich_text'].includes(this.api.kind(f)); }
  protected glyphOf(f: Field): Meaning | undefined { const k = this.api.kind(f); return k === 'phone' ? 'call' : k === 'email' ? 'mail' : k === 'url' ? 'web' : k === 'checkbox' ? 'yes' : undefined; }
  protected chipped(f: Field) { return ['picklist', 'multi_picklist', 'checkbox'].includes(this.api.kind(f)) && f.name !== 'priority'; }
  protected said(f: Field, r: Rec) {
    const v = r[f.name];
    if (this.api.kind(f) === 'checkbox') return f.label;
    return (Array.isArray(v) ? v : [v]).map(x => this.kind().word(f.values?.find(o => o.value === x)?.label ?? x)).join(', ');
  }

  protected edit(f: Field) {
    this.base = this.rec();
    if (this.api.kind(f) === 'checkbox') {
      this.draft.set({ ...this.rec(), [f.name]: !this.rec()[f.name] });
      this.editing.set(f.name);
      return void this.save();
    }
    this.draft.set({ ...this.rec() });
    this.error.set('');
    this.theirs.set(undefined);
    this.editing.set(f.name);
    if (this.api.kind(f) !== 'rich_text') this.focus();
  }

  private focus() {
    afterNextRender(() => {
      const el = this.host.nativeElement.querySelector<HTMLInputElement>('.fe :is(input, select, textarea, [contenteditable])');
      el?.focus();
      if (el?.select && !['checkbox', 'date', 'datetime-local'].includes(el.type)) el.select();
    }, { injector: this.injector });
  }

  protected cancel() { this.editing.set(''); }
  protected dbl(f: Field) { if (this.can(f) && this.editing() !== f.name) this.edit(f); }
  protected tap(f: Field) { if (this.touch && this.can(f) && !this.glyphOf(f)) this.edit(f); }

  protected typed(change: Rec) { this.draft.update(d => ({ ...d, ...change })); }

  protected left(e: FocusEvent) {
    const to = e.relatedTarget as HTMLElement | null;
    if (!(e.currentTarget as HTMLElement).contains(to) && !to?.closest('.cpop')) this.save();
  }

  protected async save() {
    const name = this.editing(), was = this.theirs() ?? this.base, now = this.draft();
    if (!name) return;
    this.editing.set('');
    if (JSON.stringify(now[name] ?? null) === JSON.stringify(was[name] ?? null)) return;
    this.saved.emit({ ...this.rec(), [name]: now[name], [name + '.name']: now[name + '.name'], [name + '.object']: now[name + '.object'] });
    try {
      this.saved.emit(await this.api.change(this.object(), was['id'], { [name]: now[name] ?? null }, { [name]: was[name] ?? null }));
      this.theirs.set(undefined);
      this.kind().page.load();
    } catch (e) {
      const told = refusal(e);
      const fresh = told.status === 409 ? await this.api.get(this.object(), was['id']) : was;
      this.saved.emit(fresh);
      this.theirs.set(told.status === 409 ? fresh : undefined);
      this.draft.set({ ...fresh, [name]: now[name], [name + '.name']: now[name + '.name'] });
      this.editing.set(name);
      this.error.set(told.lines.map(l => l.text).join(' '));
      this.focus();
    }
  }

  protected useTheirs() {
    this.theirs.set(undefined);
    this.editing.set('');
  }

  protected addable(l: List) { return !l.of && !!this.api.object(l.object)?.may.create && this.may(); }
  protected empties(lists: List[]) { return lists.filter(l => !l.count && !l.foot && !l.part && !l.none && l.object !== this.object() && this.addable(l)); }
  protected async add(l: List) {
    try { await this.kind().add(l); } catch (e) { this.toasts.show(refusal(e).lines.map(x => x.text).join(' ')); }
  }

  protected allOf(l: List) {
    const of = l.of ?? this.rec();
    return { scope: 'all', f: JSON.stringify([{ field: l.field, op: '=', value: of['id'], name: of[l.of ? 'name' : (this.o().name_field ?? 'name')] }]) };
  }

  protected async addFiles(files: FileList | null) {
    for (const file of Array.from(files ?? [])) {
      try {
        const got = await this.records.addFile(this.object(), this.id(), file);
        this.files.update(all => [got, ...all]);
      } catch (e) {
        this.toasts.show(refusal(e).lines.map(l => l.text).join(' '));
      }
    }
  }

  protected removeFile(f: FileInfo) {
    this.files.update(all => all.filter(x => x.id !== f.id));
    this.toasts.show(t('about.removed', 'Removed “{name}”', { name: brief(f.name) }), { undo: () => this.files.update(all => [f, ...all]), commit: () => this.records.removeFile(f.id) });
  }

  protected startTag() {
    this.tagging.set(true);
    this.suggest('');
    afterNextRender(() => this.host.nativeElement.querySelector<HTMLElement>('.ab-f input')?.focus(), { injector: this.injector });
  }

  protected async suggest(typed: string) { this.known.set((await this.records.tagNames(typed)).filter(t => !this.tags().some(x => x.name === t.name))); }

  protected async tag(name: string) {
    if (!name.trim() || this.tags().some(t => t.name === name.trim())) return;
    try { this.tags.set(await this.records.tag(this.object(), this.id(), name)); } catch (e) { this.toasts.show(refusal(e).lines.map(l => l.text).join(' ')); }
  }

  protected async untag(name: string) {
    this.tags.update(all => all.filter(t => t.name !== name));
    try { this.tags.set(await this.records.untag(this.object(), this.id(), name)); } catch (e) { this.toasts.show(refusal(e).lines.map(l => l.text).join(' ')); }
  }
}
