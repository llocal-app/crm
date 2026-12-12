import { NgTemplateOutlet } from '@angular/common';
import { Component, computed, effect, inject, input, signal, untracked } from '@angular/core';
import { Router, RouterLink } from '@angular/router';
import { Api, Field, Obj, Section, refusal } from './api';
import { Dialog } from './crm/form';
import { Add, Count, Glyph, Hidden, Info, Needs, Req, Tile } from './crm/marks';
import { Pop } from './crm/pop';
import { ValueOf } from './crm/value';
import { AccessSettings, SetupApi } from './setup-api';
import { FieldPanel } from './setup-field';
import { Rules } from './setup-rules';
import { TypeMark, detail, grouped, kindOf, typeOf } from './setup-types';
import { labelled } from './setup-formula';
import { Toasts, quote } from './ui';
import { t } from './i18n';

type Tab = 'fields' | 'sections' | 'columns' | 'rules';

/** A new custom object: one record's name, several, a name or a number for each record, and whether it is a tab and where. */
@Component({
  selector: 'app-new-object',
  imports: [Dialog, Glyph, Info],
  template: `
    <crm-dialog [open]="true" (closed)="closed()">
      <ng-container head><span class="su-o cu"><crm-i m="custom" [s]="16" /></span><h2>New object</h2></ng-container>
      <form class="dialog-form" (submit)="$event.preventDefault(); make()" novalidate>
        <div class="dialog-body nobj">
          <div class="field"><label for="no-l">One is a</label><input id="no-l" placeholder="Project" [value]="label()" (input)="label.set($any($event.target).value); plural.set(plural() && plural() !== auto() ? plural() : '')" autofocus /></div>
          <div class="field"><label for="no-p">Several are</label><input id="no-p" [placeholder]="auto() || 'Projects'" [value]="plural()" (input)="plural.set($any($event.target).value)" /></div>
          <div class="field"><span class="field-label">Each record has<crm-info text="A name people type, like Kitchen refit; or a number given in order, like P-0001." /></span>
            <div class="seg" role="radiogroup" aria-label="Each record has">
              <button type="button" role="radio" [attr.aria-checked]="!numbered()" [class.on]="!numbered()" (click)="numbered.set(false)">A name</button>
              <button type="button" role="radio" [attr.aria-checked]="numbered()" [class.on]="numbered()" (click)="numbered.set(true)">A number</button>
            </div>
            <input class="mono" aria-label="Number format" [class.held]="!numbered()" [attr.aria-hidden]="!numbered() || null" [tabindex]="numbered() ? 0 : -1" [value]="format() || initials() + '-{0000}'" (input)="format.set($any($event.target).value)" />
          </div>
          <div class="field"><span class="field-label">A tab in</span>
            <div class="seg" role="radiogroup" aria-label="A tab in">
              @for (t of [['sales', 'Sales'], ['service', 'Service'], ['', 'Neither']]; track t[0]) {<button type="button" role="radio" [attr.aria-checked]="tab() === t[0]" [class.on]="tab() === t[0]" (click)="tab.set(t[0])">{{ t[1] }}</button>}
            </div>
          </div>
          @if (problem()) {<p class="form-error" role="alert"><crm-i m="late" [s]="18" />{{ problem() }}</p>}
        </div>
        <footer class="dialog-foot"><button type="button" class="btn quiet" (click)="closed()">Cancel</button><button class="btn primary" [disabled]="!label().trim() || busy()">Make it</button></footer>
      </form>
    </crm-dialog>
  `,
})
export class NewObject {
  private readonly setup = inject(SetupApi);
  private readonly router = inject(Router);
  private readonly toasts = inject(Toasts);
  protected readonly label = signal('');
  protected readonly plural = signal('');
  protected readonly numbered = signal(false);
  /** The number's format, as typed; until it is, the name's initials: Site visit numbers SV-0001. */
  protected readonly format = signal('');
  protected readonly initials = computed(() => (this.label().match(/\p{L}+/gu) ?? ['R']).slice(0, 3).map(w => w[0].toUpperCase()).join(''));
  protected readonly tab = signal('sales');
  protected readonly problem = signal('');
  protected readonly busy = signal(false);
  protected readonly auto = computed(() => (this.label().trim() ? this.label().trim().replace(/y$/, 'ie').replace(/(s|x|ch|sh)$/, '$1e') + 's' : ''));

  protected closed() { this.router.navigate([], { queryParams: { new: null }, queryParamsHandling: 'merge' }); }

  protected async make() {
    this.busy.set(true);
    try {
      const o = await this.setup.makeObject({ label: this.label().trim(), plural_label: this.plural().trim() || this.auto(), name_format: this.numbered() ? this.format() || `${this.initials()}-{0000}` : undefined, tab: this.tab() || undefined });
      this.toasts.show(`Made ${quote(this.label().trim())}`);
      this.router.navigate(['/setup', 'objects', o.name]);
    } catch (e) {
      this.problem.set(refusal(e).lines[0].text);
    } finally {
      this.busy.set(false);
    }
  }
}

/**
 * Object Manager: the objects down the side (Core, Other, Yours, and New object); for the
 * chosen one its fields, the sections of its page, the columns its lists start with, and its
 * rules. A field opens in the panel beside the list, where a new one is made too.
 */
@Component({
  selector: 'app-setup-objects',
  imports: [Add, Count, FieldPanel, Glyph, Hidden, Info, Needs, NewObject, NgTemplateOutlet, Pop, Req, RouterLink, Rules, Tile, TypeMark, ValueOf],
  template: `
    @if (!api.cat()) {
      <div class="objm" role="status" aria-label="Loading"><div class="om-rail">@for (r of [0, 1, 2, 3, 4]; track r) {<span class="skel" style="height:28px"></span>}</div><div class="sheet">@for (r of [0, 1, 2, 3, 4, 5]; track r) {<div class="skel-r"><span class="skel sq"></span><span class="skel" [style.width.%]="20 + r * 6"></span></div>}</div></div>
    } @else if (!o()) {
      <div class="state"><span class="lg"><crm-i m="objects" [s]="24" /></span><h2>That object isn’t here</h2><p>It may have been removed. A removed object waits 30 days in the Recycle Bin.</p><div class="state-a"><a class="btn primary" routerLink="/setup/objects">All objects</a><a class="btn quiet" routerLink="/setup/bin" [queryParams]="{ tab: 'fields' }">Recycle Bin</a></div></div>
    } @else {
      <div class="objm" [class.paneled]="panel() !== undefined">
        <nav class="om-rail" aria-label="Objects">
          @for (g of groups(); track g.label) {
            @if (g.objects.length) {
              <p class="rail-h">{{ g.label }}</p>
              @for (x of g.objects; track x.name) {
                <a [routerLink]="['/setup', 'objects', x.name]" [queryParams]="{ tab: tab() }" [class.on]="x.name === o()!.name" [attr.aria-current]="x.name === o()!.name ? 'page' : null"><crm-tile [object]="x.name" size="sm" /><span>{{ x.label }}</span></a>
              }
            }
          }
          <a class="newobj" [class.btn]="next() === 'object'" [class.primary]="next() === 'object'" [routerLink]="[]" [queryParams]="{ new: 1 }" queryParamsHandling="merge"><crm-i m="add" [s]="14" [b]="true" />New object</a>
        </nav>

        <div class="om-main">
          <header class="om-head">
            <crm-tile [object]="o()!.name" size="lg" />
            <div><h1>{{ o()!.label }}</h1>@if (person()) {<p class="meta">shared by leads and contacts</p>}</div>
            <span class="grow"></span>
            <button type="button" class="btn quiet sm icon" #om aria-label="Object" aria-haspopup="menu" (click)="omenu.toggle(om)"><crm-i m="more" /></button>
            <crm-pop #omenu role="menu" align="right">
              <button type="button" role="menuitem" (click)="renaming.set(true)"><crm-i m="edit" [s]="18" />Rename</button>
              @if (o()!.is_custom) {<hr /><button type="button" role="menuitem" (click)="removingObject.set(true)"><crm-i m="delete" [s]="18" />Remove</button>}
            </crm-pop>
          </header>
          @if (renaming()) {
            <form class="card rename" (submit)="$event.preventDefault(); rename(rl.value, rp.value)">
              <div class="field"><label for="rn-l">One is a</label><input id="rn-l" #rl [value]="o()!.label" /></div>
              <div class="field"><label for="rn-p">Several are</label><input id="rn-p" #rp [value]="o()!.plural_label" /></div>
              <div class="nf3-f"><button type="button" class="btn quiet" (click)="renaming.set(false)">Cancel</button><button class="btn primary">Save</button></div>
            </form>
          }
          @if (removingObject()) {
            <div class="card rmq" role="alert">
              <p><b>Remove {{ o()!.plural_label }}?</b></p>
              <p class="meta">They leave every screen now and wait 30 days in the Recycle Bin with every record, then go for good. Until then one press brings them back.</p>
              @if (problem()) {<p class="form-error"><crm-i m="late" [s]="18" />{{ problem() }}</p>}
              <div class="nf3-f"><button type="button" class="btn" (click)="removingObject.set(false); problem.set('')">Keep them</button><button type="button" class="btn ink" (click)="removeObject()">Remove</button></div>
            </div>
          }
          <nav class="views om-tabs" [attr.aria-label]="o()!.label">
            @for (t of tabs; track t[0]) {
              <a [routerLink]="[]" [queryParams]="{ tab: t[0], field: null }" queryParamsHandling="merge" [class.on]="tab() === t[0]" [attr.aria-current]="tab() === t[0] ? 'page' : null">{{ t[1] }}@if (t[0] === 'fields') {<crm-count [n]="shownFields().length" />} @else if (t[0] === 'rules' && rules().length) {<crm-count [n]="rules().length" />}</a>
            }
          </nav>

          @switch (tab()) {
            @case ('fields') {
              <div class="fl-bar"><div class="fl-find"><crm-i m="search" [s]="16" /><input type="search" [attr.aria-label]="t('setup.fields.find', 'Find a field')" [placeholder]="t('setup.fields.find_eg', 'Find a field by its label or API name')" [value]="find()" (input)="find.set($any($event.target).value)" />@if (find()) {<button type="button" class="fl-clear" [attr.aria-label]="t('setup.fields.clear_find', 'Show every field')" (click)="find.set('')"><crm-i m="close" [s]="14" /></button>}</div>
              <button type="button" class="btn sm hide-phone newf" [class.primary]="next() === 'field'" (click)="open(null)"><crm-i m="add" [s]="16" />New field</button></div>
              @if (find()) {<p class="meta fl-filtered">{{ t('setup.fields.filtered', 'Showing the fields that match “{typed}”', { typed: find() }) }}</p>}
              <div class="sheet fl" role="table" aria-label="Fields" [class.narrow]="panel() !== undefined" [class.no-u]="!shownFields().some(f => f.is_unique)" [class.no-h]="!shownFields().some(f => hiddenFrom(f) || trouble(f))">
                <div class="fl-head hide-phone" role="row"><span role="columnheader" class="grow">Field</span><span role="columnheader">Required</span><span role="columnheader" class="c-u">Unique</span><span role="columnheader" class="c-hi">History</span><span role="columnheader" class="c-hid">Hidden from</span></div>
                <ul>
                  @for (f of listed(); track f.name) {
                    <li role="row" [class.on]="panel() === f.name" [class.over]="over() === f.name" [draggable]="placed(f.name)" (dragstart)="dragField = f.name" (dragend)="dragField = ''; over.set('')" (dragover)="overField($event, f.name)" (drop)="dropField(f.name)">
                      @if (placed(f.name)) {<button type="button" class="vgrip hide-phone" [attr.aria-label]="'Move ' + f.label + ' with the arrow keys'" (keydown)="fieldKey($event, f.name)"><crm-i m="drag" [s]="14" /></button>} @else {<span class="vgrip hide-phone"></span>}
                      <app-tg [type]="typeOf(f)" />
                      <span class="c-label" role="cell"><button type="button" class="name" (click)="open(f.name)">{{ f.label }}</button><span class="meta" [attr.title]="$any(f).formula ? labelled(o()!.fields, $any(f).formula) : null">{{ kindOf(typeOf(f)).label }}@if (more(f); as m) { · {{ m }}}@if (f.is_custom) { · {{ t('setup.field.custom', 'custom') }}}@if (person() && scope(f); as sc) { · {{ sc.toLowerCase() }} only}@if (!placed(f.name) && sections().length) { · {{ t('setup.fields.off_page', 'not on the page') }}}</span><button type="button" class="api hide-phone" [title]="t('setup.fields.copy_api', 'API name: press to copy it')" [attr.aria-label]="t('setup.fields.copy_api_of', 'Copy the API name {name}', { name: f.name })" (click)="copy(f.name)">{{ f.name }}@if (copied() === f.name) {<span class="api-ok" role="status"><crm-i m="done" [s]="12" [b]="true" />{{ t('setup.field.copied', 'Copied') }}</span>} @else if (copied() === '!' + f.name) {<span class="api-ok no" role="status"><crm-i m="late" [s]="12" [b]="true" />{{ t('setup.field.not_copied', 'Not copied') }}</span>}</button></span>
                      <span class="c-m" role="cell">@if (f.is_required) {<crm-req />} @else if (fromStage(f); as st) {<span class="fromst" [title]="'Required from ' + st + ' on'"><crm-req /><span class="meta hide-phone">from {{ st }}</span></span>} @else if (remindsAt(f); as st) {<span class="fromst rem" [title]="t('setup.fields.reminds_why', '{stage} reminds of it; a move there is not stopped', { stage: st })"><crm-needs kind="reminds"><span class="meta">{{ t('setup.fields.reminds', 'reminder at {stage}', { stage: st }) }}</span></crm-needs></span>}</span>
                      <span class="c-m c-u hide-phone" role="cell">@if (f.is_unique) {<crm-i m="yes" [s]="16" [b]="true" role="img" aria-label="Unique" />}</span>
                      <span class="c-m c-hi hide-phone" role="cell">@if (f.is_tracked) {<crm-i m="history" [s]="16" role="img" aria-label="Keeps history" />}</span>
                      <span class="c-m c-hid" role="cell">@if (hiddenFrom(f); as h) {<crm-hidden><span class="hide-phone">{{ h }}</span></crm-hidden>}@if (trouble(f); as t) {<span class="bad" [title]="t"><crm-i m="failed" [s]="16" /></span>}</span>
                    </li>
                  }
                  @if (!listed().length) {<li class="fl-none meta">{{ t('setup.fields.none', 'No field matches “{typed}”', { typed: find() }) }}</li>}
                  @if (draft(); as d) {
                    <li class="draft"><span class="vgrip hide-phone"></span><app-tg [type]="d.type" /><span class="c-label"><span class="name">{{ d.label || 'New field' }}</span><span class="meta">{{ kindOf(d.type).label }} · not saved</span></span></li>
                  }
                </ul>
              </div>
              <button type="button" class="btn fab only-phone" [class.primary]="next() === 'field'" (click)="open(null)"><crm-i m="add" [s]="18" />New field</button>
            }
            @case ('sections') {
              <div class="secs">
                @for (s of sections(); track $index; let si = $index) {
                  <section class="sheet sec" (dragover)="$event.preventDefault()" (drop)="dropInto(si, -1)">
                    <div class="sec-h"><input class="sec-n" [value]="s.label" [attr.aria-label]="'Section ' + (si + 1) + ' name'" (input)="renameSection(si, $any($event.target).value)" />
                      <button type="button" class="btn quiet sm icon" #sm [attr.aria-label]="'More for the section ' + s.label" aria-haspopup="menu" (click)="secMenu = si; secPop.toggle(sm)"><crm-i m="more" [s]="16" /></button>
                    </div>
                    <ul class="sec-g">
                      @for (name of s.fields; track name; let fi = $index) {
                        <li class="sf" draggable="true" (dragstart)="dragging = { s: si, f: fi }" (dragover)="$event.preventDefault()" (drop)="$event.stopPropagation(); dropInto(si, fi)">
                          <button type="button" class="vgrip" [attr.aria-label]="'Move ' + label(name) + ' with the arrow keys'" (keydown)="moveKey($event, si, fi)"><crm-i m="drag" [s]="14" /></button>
                          <span class="sf-t"><span class="meta">{{ label(name) }}</span><span class="sf-v"><app-tg [type]="type(name)" /><i></i></span></span>
                          <button type="button" class="btn quiet sm icon" #mv [attr.aria-label]="'Move ' + label(name) + ' to another section'" [title]="'Move to another section'" aria-haspopup="menu" (click)="mover.toggle(mv); moving = { s: si, f: fi }"><crm-i m="more" [s]="16" /></button>
                        </li>
                      } @empty {
                        <li class="sf empty"><crm-add>Drop a field</crm-add></li>
                      }
                    </ul>
                  </section>
                }
                <button type="button" class="btn sec-add" (click)="addSection()"><crm-i m="add" [s]="16" />Section</button>
                @if (unplaced().length) {
                  <section class="sec tray" (dragover)="$event.preventDefault()" (drop)="dropInto(-1, -1)">
                    <div class="sec-h"><b>{{ t('setup.sections.tray', '{n, plural, one {# field not on the page} other {# fields not on the page}}', { n: unplaced().length }) }}</b><crm-info text="These fields are kept, and shown nowhere on a record." /></div><p class="meta tray-how">{{ t('setup.sections.tray_how', 'Drag one into a section, or press it to put it at the end of the last.') }}</p>
                    <ul class="chips">@for (name of unplaced(); track name) {<li><button type="button" class="chip" draggable="true" (dragstart)="dragging = { s: -1, f: unplaced().indexOf(name), name }" (click)="place(name)"><crm-i m="add" [s]="12" [b]="true" />{{ label(name) }}</button></li>}</ul>
                  </section>
                }
              </div>
              <crm-pop #mover role="menu">
                <p class="cmenu-h">Move to</p>
                @for (s of sections(); track $index; let si = $index) {<button type="button" role="menuitem" (click)="moveTo(si)">{{ s.label }}</button>}
                <hr /><button type="button" role="menuitem" (click)="moveTo(-1)">Off the page</button>
              </crm-pop>
              <crm-pop #secPop role="menu">
                <button type="button" role="menuitem" (click)="dropSection(secMenu)"><crm-i m="delete" [s]="18" />Remove@if (sections()[secMenu]?.fields?.length; as n) {<span class="meta">{{ n }} {{ n === 1 ? 'field leaves' : 'fields leave' }} the page</span>}</button>
              </crm-pop>
              <ng-container *ngTemplateOutlet="savebar; context: { $implicit: 'sections' }" />
            }
            @case ('columns') {
              <div class="sheet colpic hide-phone" role="table" [attr.aria-label]="'Every list of ' + o()!.plural_label.toLowerCase() + ' starts like this'">
                <ol class="colh" role="row" [style.--n]="columns().length">
                  @for (c of columns(); track c; let i = $index) {
                    <li role="columnheader" draggable="true" (dragstart)="dragCol = i" (dragover)="$event.preventDefault()" (drop)="dropCol(i)">
                      <button type="button" class="vgrip" [attr.aria-label]="'Move ' + label(c) + ' with the arrow keys'" (keydown)="moveCol($event, i)"><crm-i m="drag" [s]="14" /></button>
                      <span class="cl">{{ label(c) }}</span>
                      <button type="button" class="btn quiet sm icon" [attr.aria-label]="'Take ' + label(c) + ' off'" (click)="columns.set(columns().filter(x => x !== c))"><crm-i m="close" [s]="12" [b]="true" /></button>
                    </li>
                  }
                </ol>
                @for (r of sample(); track r['id']) {
                  <div class="colr" role="row" [style.--n]="columns().length">@for (c of columns(); track c) {<span role="cell">@if (fieldOf(c); as f) {<crm-value [object]="o()!.name" [field]="f" [rec]="r" [plain]="true" />}</span>}</div>
                }
              </div>
              <ol class="sheet cols only-phone">
                @for (c of columns(); track c; let i = $index) {
                  <li draggable="true" (dragstart)="dragCol = i" (dragover)="$event.preventDefault()" (drop)="dropCol(i)">
                    <button type="button" class="vgrip" [attr.aria-label]="'Move ' + label(c) + ' with the arrow keys'" (keydown)="moveCol($event, i)"><crm-i m="drag" [s]="16" /></button>
                    <span class="cn">{{ i + 1 }}</span><app-tg [type]="type(c)" /><span class="cl">{{ label(c) }}</span>
                    <button type="button" class="btn quiet sm icon" [attr.aria-label]="'Take ' + label(c) + ' off'" (click)="columns.set(columns().filter(x => x !== c))"><crm-i m="close" [s]="14" [b]="true" /></button>
                  </li>
                }
              </ol>
              <div class="addcols">
                <button type="button" class="btn sm" #ac [disabled]="!addable().length" aria-haspopup="menu" (click)="addPop.toggle(ac)"><crm-i m="add" [s]="16" />Column</button>
                <crm-info [text]="'What every list of ' + o()!.plural_label.toLowerCase() + ' starts with, in order. People can change their own lists; these are where each starts, in the All view.'" />
              </div>
              <crm-pop #addPop role="menu">
                @for (f of addable(); track f.name) {<button type="button" role="menuitem" (click)="columns.set([...columns(), f.name]); addPop.close()"><app-tg [type]="f.type" />{{ f.label }}</button>}
              </crm-pop>
              <ng-container *ngTemplateOutlet="savebar; context: { $implicit: 'columns' }" />
            }
            @case ('rules') {
              <app-rules [object]="o()!" />
            }
          }
        </div>

        @if (panel() !== undefined) {
          <div class="nf3-scrim" (click)="fp.leave()"></div>
          <app-field-panel #fp [object]="o()!" [field]="panelField()" [access]="access()" [draft]="!!kept()" (closed)="close()" (saved)="saved($event)" (drafting)="draft.set($event)" />
        }
      </div>
    }
    @if (adding()) {<app-new-object />}

    <ng-template #savebar let-what>
      @if (dirty() === what) {
        <div class="savebar" role="status">@if (problem()) {<span class="form-error"><crm-i m="late" [s]="16" />{{ problem() }}</span>} @else {<span class="meta">Not saved</span>}
          <button type="button" class="btn quiet" (click)="reset()">Undo</button><button type="button" class="btn primary" (click)="saveLayout(what)">Save</button>
        </div>
      }
    </ng-template>
  `,
})
export class SetupObjects {
  readonly object = input('');
  readonly tabName = input('', { alias: 'tab' });
  readonly fieldName = input('', { alias: 'field' });
  readonly new = input('');
  /** Set by the Undo of a field panel closed with typing in it. */
  readonly kept = input('', { alias: 'draft' });

  protected readonly api = inject(Api);
  private readonly setup = inject(SetupApi);
  private readonly router = inject(Router);
  private readonly toasts = inject(Toasts);
  protected readonly kindOf = kindOf;
  protected readonly typeOf = typeOf;
  protected readonly t = t;
  protected readonly labelled = labelled;
  protected readonly tabs: [Tab, string][] = [['fields', 'Fields'], ['sections', 'Sections'], ['columns', 'Columns'], ['rules', 'Rules']];

  protected readonly access = signal<AccessSettings | undefined>(undefined);
  protected readonly draft = signal<{ label: string; type: string } | undefined>(undefined);
  protected readonly renaming = signal(false);
  protected readonly removingObject = signal(false);
  protected readonly problem = signal('');
  protected readonly sections = signal<Section[]>([]);
  protected readonly columns = signal<string[]>([]);
  /** Three of the object's records, drawn under the columns as the list will draw them. */
  protected readonly sample = signal<Record<string, any>[]>([]);
  protected dragging?: { s: number; f: number; name?: string };
  protected dragField = '';
  protected secMenu = 0;
  /** The field a dragged one would land before. */
  protected readonly over = signal('');
  protected moving?: { s: number; f: number };
  protected dragCol = -1;

  protected readonly groups = computed(() => grouped(this.api.cat()?.objects ?? []));
  protected readonly o = computed<Obj | undefined>(() => this.api.object(this.object() || 'opportunity'));
  protected readonly tab = computed<Tab>(() => (['fields', 'sections', 'columns', 'rules'].includes(this.tabName()) ? (this.tabName() as Tab) : 'fields'));
  protected readonly adding = computed(() => !!this.new());
  protected readonly person = computed(() => ['lead', 'contact'].includes(this.o()?.name ?? ''));
  /** A field's panel: undefined closed, null a new field, or the field's name. */
  protected readonly panel = computed<string | null | undefined>(() => (this.fieldName() === 'new' ? null : this.fieldName() || undefined));
  /** The one filled act, while nothing else is open: New object over the list, New field over an object's fields. */
  protected readonly next = computed(() => (this.panel() !== undefined || this.renaming() || this.removingObject() ? '' : !this.object() ? 'object' : this.tab() === 'fields' ? 'field' : ''));
  protected readonly panelField = computed(() => (this.panel() ? this.o()?.fields.find(f => f.name === this.panel()) : undefined));
  /** The fields an Admin sets up: the record's own, not the ones every record has (who made it, when). */
  protected readonly shownFields = computed(() => {
    const o = this.o(), order = (o?.sections ?? []).flatMap(s => s.fields), at = (f: Field) => (order.includes(f.name) ? order.indexOf(f.name) : order.length + (o?.fields.indexOf(f) ?? 0));
    return (o?.fields ?? []).filter(f => !['created_by', 'created_at', 'updated_by', 'updated_at', 'last_activity_at', 'last_viewed_at'].includes(f.name)).sort((a, b) => at(a) - at(b));
  });
  protected readonly rules = computed(() => (this.o() as { rules?: unknown[] } | undefined)?.rules ?? []);
  protected readonly allView = computed(() => this.o()?.views?.find(v => v.is_standard && v.scope === 'all'));
  protected readonly unplaced = computed(() => {
    const placed = new Set(this.sections().flatMap(s => s.fields));
    return this.shownFields().filter(f => !placed.has(f.name)).map(f => f.name);
  });
  /** What the box over the fields finds: a word of a label, or of an API name. */
  protected readonly find = signal('');
  protected readonly listed = computed(() => {
    const q = this.find().trim().toLowerCase();
    return q ? this.shownFields().filter(f => f.label.toLowerCase().includes(q) || f.name.toLowerCase().includes(q)) : this.shownFields();
  });
  protected readonly addable = computed(() => this.shownFields().filter(f => !this.columns().includes(f.name) && f.type !== 'long_text' && f.type !== 'rich_text'));
  /** Which layout differs from what is saved. */
  protected readonly dirty = computed(() => {
    const o = this.o();
    if (!o) return '';
    if (this.tab() === 'sections' && JSON.stringify(this.sections()) !== JSON.stringify(o.sections ?? [])) return 'sections';
    if (this.tab() === 'columns' && JSON.stringify(this.columns()) !== JSON.stringify(this.allView()?.columns ?? [])) return 'columns';
    return '';
  });

  /** The box over the fields starts empty on each object: a word typed for one never hides another's fields. */
  private readonly objectName = computed(() => this.o()?.name);
  constructor() {
    effect(() => { this.objectName(); untracked(() => this.find.set('')); });
    if (this.api.browser) this.loadAccess();
    effect(() => {
      const o = this.o();
      untracked(() => this.reset(o));
    });
    effect(() => {
      const o = this.o(), fields = this.columns();
      if (this.api.browser && o && this.tab() === 'columns' && o.kind === 'record') this.api.list(o.name, { limit: 3, fields }).then(p => this.sample.set(p.records), () => this.sample.set([]));
    });
  }

  private loadAccess() { this.setup.access().then(a => this.access.set(a), () => this.access.set(undefined)); }

  protected reset(o = this.o()) {
    this.problem.set('');
    this.sections.set(structuredClone(o?.sections ?? []));
    this.columns.set([...(this.allView()?.columns ?? [])]);
  }

  protected open(name: string | null) {
    // What a toast said of the last field is old news once another is opened; one that can still undo stays.
    for (const x of this.toasts.shown()) if (!x.undo) this.toasts.end(x, false);
    this.router.navigate([], { queryParams: { field: name ?? 'new', tab: 'fields', draft: null }, queryParamsHandling: 'merge' });
  }
  protected close() { this.draft.set(undefined); this.router.navigate([], { queryParams: { field: null, draft: null }, queryParamsHandling: 'merge' }); }
  protected saved(name: string) {
    this.loadAccess();
    this.router.navigate([], { queryParams: { field: name, draft: null }, queryParamsHandling: 'merge' });
  }

  protected label(name: string) { return this.o()?.fields.find(f => f.name === name)?.label ?? name; }
  protected fieldOf(name: string) { return this.o()?.fields.find(f => f.name === name); }
  protected type(name: string) { return this.o()?.fields.find(f => f.name === name)?.type ?? 'text'; }
  protected more(f: Field) { return detail(f, o => this.api.object(o)?.label ?? o, (o, n) => this.api.field(o, n)?.label ?? n); }
  protected scope(f: Field) {
    const other = this.api.object(this.o()!.name === 'lead' ? 'contact' : 'lead');
    return other?.fields.some(x => x.id === f.id) ? '' : this.o()!.name === 'lead' ? 'Leads' : 'Contacts';
  }
  /** The roles a field is kept from: set so, or hidden with a field it is worked out from ("Sales with Amount"), as the engine keeps it. */
  protected hiddenFrom(f: Field) {
    const acc = this.access()?.objects.find(x => x.object === this.o()!.name), title = (r: string) => r.charAt(0).toUpperCase() + r.slice(1);
    const set = Object.entries(acc?.fields[f.name] ?? {}).filter(([, a]) => a === 'hidden').map(([r]) => title(r));
    const by = new Map<string, string[]>();
    for (const [r, w] of Object.entries(acc?.hidden_with?.[f.name] ?? {})) by.set(w.label, [...(by.get(w.label) ?? []), title(r)]);
    return [...set, ...[...by].map(([label, rs]) => `${rs.join(', ')} with ${label}`)].join(', ');
  }
  protected trouble(f: Field) { return f.problem || (f as { broken?: string }).broken || ''; }
  /** The stage from which the field must be filled in before a record moves there: a need that stops the move, as Pipelines draws it. */
  protected fromStage(f: Field) { return this.needAt(f, true); }
  /** The stage that only reminds of the field: a need that does not stop the move. */
  protected remindsAt(f: Field) { return this.needAt(f, false); }
  private needAt(f: Field, blocking: boolean) {
    const p = this.api.pipeline(this.o()!.name);
    return p?.stages.find(s => (s as { needs?: { field: string; is_blocking: boolean }[] }).needs?.some(n => n.field === f.name && !!n.is_blocking === blocking))?.name ?? '';
  }
  /** Which API name was just copied, or marked `!` where the browser refused it: said beside it, for two seconds. */
  protected readonly copied = signal('');
  protected async copy(name: string) {
    const said = await navigator.clipboard.writeText(name).then(() => name, () => '!' + name);
    this.copied.set(said);
    setTimeout(() => this.copied() === said && this.copied.set(''), 2000);
  }

  // ---- The fields' order is the order of the record's page: a drag here moves the field there, saved at once.
  protected placed(name: string) { return (this.o()?.sections ?? []).some(s => s.fields.includes(name)); }
  protected overField(e: Event, name: string) {
    if (!this.dragField || !this.placed(name)) return;
    e.preventDefault();
    this.over.set(name);
  }
  protected dropField(before: string) {
    const name = this.dragField;
    this.dragField = '';
    this.over.set('');
    if (name && name !== before) this.moveField(name, before, false);
  }
  protected fieldKey(e: KeyboardEvent, name: string) {
    if (e.key !== 'ArrowUp' && e.key !== 'ArrowDown') return;
    e.preventDefault();
    const order = this.shownFields().filter(f => this.placed(f.name)).map(f => f.name), to = order[order.indexOf(name) + (e.key === 'ArrowUp' ? -1 : 1)];
    if (to) this.moveField(name, to, e.key === 'ArrowDown').then(() => setTimeout(() => document.querySelectorAll<HTMLElement>('.fl li .vgrip')[this.shownFields().findIndex(f => f.name === name)]?.focus()));
  }
  private async moveField(name: string, beside: string, after: boolean) {
    const o = this.o()!, was = o.sections ?? [], sections = structuredClone(was).map(s => ({ ...s, fields: s.fields.filter(f => f !== name) }));
    const to = sections.find(s => s.fields.includes(beside))!;
    to.fields.splice(to.fields.indexOf(beside) + (after ? 1 : 0), 0, name);
    try {
      await this.setup.saveSections(o.name, sections);
      this.toasts.show(`Moved ${quote(this.label(name))}`, { undo: () => this.setup.saveSections(o.name, was) });
    } catch (e) {
      this.toasts.show(refusal(e).lines[0].text);
    }
  }

  // ---- Sections, by drag, by the arrow keys, or by "Move to".
  private sectioned(change: (s: Section[]) => void) {
    const next = structuredClone(this.sections());
    change(next);
    this.sections.set(next);
  }
  protected renameSection(i: number, label: string) { this.sectioned(s => (s[i].label = label)); }
  protected addSection() { this.sectioned(s => s.push({ label: `Section ${s.length + 1}`, fields: [] })); }
  protected dropSection(i: number) { this.sectioned(s => s.splice(i, 1)); }
  protected place(name: string) { this.sectioned(s => (s.length ? s[s.length - 1].fields.push(name) : s.push({ label: 'Details', fields: [name] }))); }
  private take(s: Section[], from: { s: number; f: number; name?: string }) { return from.s < 0 ? from.name! : s[from.s].fields.splice(from.f, 1)[0]; }
  protected dropInto(si: number, fi: number) {
    const from = this.dragging;
    this.dragging = undefined;
    if (!from) return;
    this.sectioned(s => {
      const name = this.take(s, from);
      if (si < 0) return;
      const at = fi < 0 ? s[si].fields.length : from.s === si && from.f < fi ? fi - 1 : fi;
      s[si].fields.splice(at, 0, name);
    });
  }
  protected moveTo(si: number) {
    const from = this.moving!;
    this.sectioned(s => {
      const name = this.take(s, from);
      if (si >= 0) s[si].fields.push(name);
    });
  }
  protected moveKey(e: KeyboardEvent, si: number, fi: number) {
    if (e.key !== 'ArrowUp' && e.key !== 'ArrowDown') return;
    e.preventDefault();
    const up = e.key === 'ArrowUp';
    let to = { s: si, f: up ? fi - 1 : fi + 1 };
    this.sectioned(s => {
      if (to.f < 0) to = si > 0 ? { s: si - 1, f: s[si - 1].fields.length } : { s: si, f: 0 };
      else if (to.f >= s[si].fields.length) to = si < s.length - 1 ? { s: si + 1, f: 0 } : { s: si, f: fi };
      const [name] = s[si].fields.splice(fi, 1);
      s[to.s].fields.splice(to.f, 0, name);
    });
    setTimeout(() => document.querySelectorAll<HTMLElement>('.secs .sec')[to.s]?.querySelectorAll<HTMLElement>('.vgrip')[to.f]?.focus());
  }

  // ---- Columns.
  protected dropCol(i: number) {
    const from = this.dragCol;
    this.dragCol = -1;
    if (from < 0 || from === i) return;
    const c = [...this.columns()];
    c.splice(i, 0, c.splice(from, 1)[0]);
    this.columns.set(c);
  }
  protected moveCol(e: KeyboardEvent, i: number) {
    const to = e.key === 'ArrowUp' ? i - 1 : e.key === 'ArrowDown' ? i + 1 : -1;
    if (to < 0 || to >= this.columns().length) return;
    e.preventDefault();
    this.dragCol = i;
    this.dropCol(to);
    setTimeout(() => document.querySelectorAll<HTMLElement>('.cols .vgrip')[to]?.focus());
  }

  protected async saveLayout(what: string) {
    this.problem.set('');
    try {
      if (what === 'sections') await this.setup.saveSections(this.o()!.name, this.sections());
      else await this.api.saveView(this.o()!.name, { ...this.allView()!, columns: this.columns() });
      this.toasts.show(what === 'sections' ? 'Saved the sections' : 'Saved the columns');
    } catch (e) {
      this.problem.set(refusal(e).lines[0].text);
    }
  }

  protected async rename(label: string, plural: string) {
    try {
      await this.setup.changeObject(this.o()!.name, { label: label.trim(), plural_label: plural.trim() });
      this.renaming.set(false);
    } catch (e) {
      this.toasts.show(refusal(e).lines[0].text);
    }
  }

  protected async removeObject() {
    const o = this.o()!;
    try {
      await this.setup.removeObject(o.name);
      this.removingObject.set(false);
      this.toasts.show(`${quote(o.plural_label)} wait 30 days in the Recycle Bin`, { undo: () => this.setup.restoreObject(o.name) });
      this.router.navigate(['/setup', 'objects']);
    } catch (e) {
      this.problem.set(refusal(e).lines[0].text);
    }
  }
}
