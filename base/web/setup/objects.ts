import { NgTemplateOutlet } from '@angular/common';
import { Component, computed, effect, inject, input, signal, untracked } from '@angular/core';
import { Router, RouterLink } from '@angular/router';
import { Api, Field, Obj, Section, refusal } from '../api';
import { Dialog } from '../form/form';
import { Add, Count, Glyph, Hidden, Info, Needs, Req, Tile } from '../marks/marks';
import { Pop } from '../marks/pop';
import { ValueOf } from '../list/value';
import { ListApi } from '../list/api';
import { AccessSettings, SetupApi } from './api';
import { FieldPanel } from './field';
import { Rules } from './rules';
import { TypeMark, detail, grouped, kindOf, typeOf } from './types';
import { labelled } from './formula';
import { Toasts } from '../../ui';
import { brief } from '../format';
import { t } from '../i18n';
import { app } from '../manifest';
import { own } from './kind';

type Tab = 'fields' | 'sections' | 'columns' | 'rules';

@Component({
  selector: 'app-new-object',
  imports: [Dialog, Glyph, Info],
  template: `
    <app-dialog [open]="true" (closed)="closed()">
      <ng-container head><span class="su-o cu"><app-i m="custom" [s]="16" /></span><h2>{{ t('setup.object.new', 'New object') }}</h2></ng-container>
      <form class="dialog-form" (submit)="$event.preventDefault(); make()" novalidate>
        <div class="dialog-body nobj">
          <div class="field"><label for="no-l">{{ t('setup.object.one', 'One is a') }}</label><input id="no-l" [placeholder]="t('setup.object.one_like', 'Project')" [value]="label()" (input)="label.set($any($event.target).value); plural.set(plural() && plural() !== auto() ? plural() : '')" autofocus /></div>
          <div class="field"><label for="no-p">{{ t('setup.object.many', 'Several are') }}</label><input id="no-p" [placeholder]="auto() || t('setup.object.many_like', 'Projects')" [value]="plural()" (input)="plural.set($any($event.target).value)" /></div>
          <div class="field"><span class="field-label">{{ t('setup.object.each', 'Each record has') }}<app-info [text]="t('setup.object.each_about', 'A name people type, like Kitchen refit; or a number given in order, like P-0001.')" /></span>
            <div class="seg" role="radiogroup" [attr.aria-label]="t('setup.object.each', 'Each record has')">
              <button type="button" role="radio" [attr.aria-checked]="!numbered()" [class.on]="!numbered()" (click)="numbered.set(false)">{{ t('setup.object.a_name', 'A name') }}</button>
              <button type="button" role="radio" [attr.aria-checked]="numbered()" [class.on]="numbered()" (click)="numbered.set(true)">{{ t('setup.object.a_number', 'A number') }}</button>
            </div>
            <input class="mono" [attr.aria-label]="t('setup.object.format', 'Number format')" [class.held]="!numbered()" [attr.aria-hidden]="!numbered() || null" [tabindex]="numbered() ? 0 : -1" [value]="format() || initials() + '-{0000}'" (input)="format.set($any($event.target).value)" />
          </div>
          <div class="field"><span class="field-label">{{ t('setup.object.tab', 'A tab in') }}</span>
            <div class="seg" role="radiogroup" [attr.aria-label]="t('setup.object.tab', 'A tab in')">
              @for (a of apps; track a.name) {<button type="button" role="radio" [attr.aria-checked]="tab() === a.name" [class.on]="tab() === a.name" (click)="tab.set(a.name)">{{ a.label }}</button>}
            </div>
          </div>
          @if (problem()) {<p class="form-error" role="alert"><app-i m="late" [s]="18" />{{ problem() }}</p>}
        </div>
        <footer class="dialog-foot"><button type="button" class="btn quiet" (click)="closed()">{{ t('common.cancel', 'Cancel') }}</button><button class="btn primary" [disabled]="!label().trim() || busy()">{{ t('report.make_dashboard', 'Make it') }}</button></footer>
      </form>
    </app-dialog>
  `,
})
export class NewObject {
  protected readonly t = t;
  private readonly setup = inject(SetupApi);
  private readonly router = inject(Router);
  private readonly toasts = inject(Toasts);
  protected readonly label = signal('');
  protected readonly plural = signal('');
  protected readonly numbered = signal(false);
  protected readonly format = signal('');
  protected readonly apps = [...Object.entries(app.apps).map(([name, a]) => ({ name, label: a.label() })), { name: '', label: t('setup.object.no_tab', 'Neither') }];
  protected readonly initials = computed(() => (this.label().match(/\p{L}+/gu) ?? ['R']).slice(0, 3).map(w => w[0].toUpperCase()).join(''));
  protected readonly tab = signal(this.apps[0].name);
  protected readonly problem = signal('');
  protected readonly busy = signal(false);
  protected readonly auto = computed(() => (this.label().trim() ? this.label().trim().replace(/y$/, 'ie').replace(/(s|x|ch|sh)$/, '$1e') + 's' : ''));

  protected closed() { this.router.navigate([], { queryParams: { new: null }, queryParamsHandling: 'merge' }); }

  protected async make() {
    this.busy.set(true);
    try {
      const o = await this.setup.makeObject({ label: this.label().trim(), plural_label: this.plural().trim() || this.auto(), name_format: this.numbered() ? this.format() || `${this.initials()}-{0000}` : undefined, tab: this.tab() || undefined });
      this.toasts.show(t('setup.object.made', 'Made “{name}”', { name: brief(this.label().trim()) }));
      this.router.navigate(['/setup', 'objects', o.name]);
    } catch (e) {
      this.problem.set(refusal(e).lines[0].text);
    } finally {
      this.busy.set(false);
    }
  }
}

@Component({
  selector: 'app-setup-objects',
  imports: [Add, Count, FieldPanel, Glyph, Hidden, Info, Needs, NewObject, NgTemplateOutlet, Pop, Req, RouterLink, Rules, Tile, TypeMark, ValueOf],
  template: `
    @if (!api.cat()) {
      <div class="objm" role="status" [attr.aria-label]="t('common.loading', 'Loading')"><div class="om-rail">@for (r of [0, 1, 2, 3, 4]; track r) {<span class="skel" style="height:28px"></span>}</div><div class="sheet">@for (r of [0, 1, 2, 3, 4, 5]; track r) {<div class="skel-r"><span class="skel sq"></span><span class="skel" [style.width.%]="20 + r * 6"></span></div>}</div></div>
    } @else if (!o()) {
      <div class="state"><span class="lg"><app-i m="objects" [s]="24" /></span><h2>{{ t('setup.object.missing', 'That object isn’t here') }}</h2><p>{{ t('setup.object.missing_why', 'It may have been removed. A removed object waits 30 days in the Recycle Bin.') }}</p><div class="state-a"><a class="btn primary" routerLink="/setup/objects">{{ t('setup.object.all', 'All objects') }}</a><a class="btn quiet" routerLink="/setup/bin" [queryParams]="{ tab: 'fields' }">{{ t('route.bin', 'Recycle Bin') }}</a></div></div>
    } @else {
      <div class="objm" [class.paneled]="panel() !== undefined">
        <nav class="om-rail" [attr.aria-label]="t('launcher.objects', 'Objects')">
          @for (g of groups(); track g.label) {
            @if (g.objects.length) {
              <p class="rail-h">{{ g.label }}</p>
              @for (x of g.objects; track x.name) {
                <a [routerLink]="['/setup', 'objects', x.name]" [queryParams]="{ tab: tab() }" [class.on]="x.name === o()!.name" [attr.aria-current]="x.name === o()!.name ? 'page' : null"><app-tile [object]="x.name" size="sm" /><span>{{ x.label }}</span></a>
              }
            }
          }
          <a class="newobj" [class.btn]="next() === 'object'" [class.primary]="next() === 'object'" [routerLink]="[]" [queryParams]="{ new: 1 }" queryParamsHandling="merge"><app-i m="add" [s]="14" [b]="true" />{{ t('setup.object.new', 'New object') }}</a>
        </nav>

        <div class="om-main">
          <header class="om-head">
            <app-tile [object]="o()!.name" size="lg" />
            <div><h1>{{ o()!.label }}</h1>@if (shared(); as s) {<p class="meta">{{ t('setup.object.shared', 'shared by {objects, lower}', { objects: s.label() }) }}</p>}</div>
            <span class="grow"></span>
            <button type="button" class="btn quiet sm icon" #om [attr.aria-label]="t('move.object', 'Object')" aria-haspopup="menu" (click)="omenu.toggle(om)"><app-i m="more" /></button>
            <app-pop #omenu role="menu" align="right">
              <button type="button" role="menuitem" (click)="renaming.set(true)"><app-i m="edit" [s]="18" />{{ t('common.rename', 'Rename') }}</button>
              @if (o()!.is_custom) {<hr /><button type="button" role="menuitem" (click)="removingObject.set(true)"><app-i m="delete" [s]="18" />{{ t('common.remove', 'Remove') }}</button>}
            </app-pop>
          </header>
          @if (renaming()) {
            <form class="card rename" (submit)="$event.preventDefault(); rename(rl.value, rp.value)">
              <div class="field"><label for="rn-l">{{ t('setup.object.one', 'One is a') }}</label><input id="rn-l" #rl [value]="o()!.label" /></div>
              <div class="field"><label for="rn-p">{{ t('setup.object.many', 'Several are') }}</label><input id="rn-p" #rp [value]="o()!.plural_label" /></div>
              <div class="nf3-f"><button type="button" class="btn quiet" (click)="renaming.set(false)">{{ t('common.cancel', 'Cancel') }}</button><button class="btn primary">{{ t('common.save', 'Save') }}</button></div>
            </form>
          }
          @if (removingObject()) {
            <div class="card rmq" role="alert">
              <p><b>{{ t('common.remove', 'Remove') }} {{ o()!.plural_label }}?</b></p>
              <p class="meta">{{ t('setup.object.remove_why', 'They leave every screen now and wait 30 days in the Recycle Bin with every record, then go for good. Until then one press brings them back.') }}</p>
              @if (problem()) {<p class="form-error"><app-i m="late" [s]="18" />{{ problem() }}</p>}
              <div class="nf3-f"><button type="button" class="btn" (click)="removingObject.set(false); problem.set('')">{{ t('setup.object.keep', 'Keep them') }}</button><button type="button" class="btn ink" (click)="removeObject()">{{ t('common.remove', 'Remove') }}</button></div>
            </div>
          }
          <nav class="views om-tabs" [attr.aria-label]="o()!.label">
            @for (t of tabs; track t[0]) {
              <a [routerLink]="[]" [queryParams]="{ tab: t[0], field: null }" queryParamsHandling="merge" [class.on]="tab() === t[0]" [attr.aria-current]="tab() === t[0] ? 'page' : null">{{ t[1] }}@if (t[0] === 'fields') {<app-count [n]="shownFields().length" />} @else if (t[0] === 'rules' && rules().length) {<app-count [n]="rules().length" />}</a>
            }
          </nav>

          @switch (tab()) {
            @case ('fields') {
              <div class="fl-bar"><div class="fl-find"><app-i m="search" [s]="16" /><input type="search" [attr.aria-label]="t('setup.fields.find', 'Find a field')" [placeholder]="t('setup.fields.find_eg', 'Find a field by its label or API name')" [value]="find()" (input)="find.set($any($event.target).value)" />@if (find()) {<button type="button" class="fl-clear" [attr.aria-label]="t('setup.fields.clear_find', 'Show every field')" (click)="find.set('')"><app-i m="close" [s]="14" /></button>}</div>
              <button type="button" class="btn sm hide-phone newf" [class.primary]="next() === 'field'" (click)="open(null)"><app-i m="add" [s]="16" />{{ t('setup.field.new', 'New field') }}</button></div>
              @if (find()) {<p class="meta fl-filtered">{{ t('setup.fields.filtered', 'Showing the fields that match “{typed}”', { typed: find() }) }}</p>}
              <div class="sheet fl" role="table" [attr.aria-label]="t('formula.fields', 'Fields')" [class.narrow]="panel() !== undefined" [class.no-u]="!shownFields().some(f => f.is_unique)" [class.no-h]="!shownFields().some(f => hiddenFrom(f) || trouble(f))">
                <div class="fl-head hide-phone" role="row"><span role="columnheader" class="grow">{{ t('formula.field', 'Field') }}</span><span role="columnheader">{{ t('marks.required', 'Required') }}</span><span role="columnheader" class="c-u">{{ t('setup.fields.unique', 'Unique') }}</span><span role="columnheader" class="c-hi">{{ t('setup.fields.history', 'History') }}</span><span role="columnheader" class="c-hid">{{ t('setup.fields.hidden_from', 'Hidden from') }}</span></div>
                <div role="rowgroup">
                  @for (f of listed(); track f.name) {
                    <div role="row" class="fl-r" [class.on]="panel() === f.name" [class.over]="over() === f.name" [draggable]="placed(f.name)" (dragstart)="dragField = f.name" (dragend)="dragField = ''; over.set('')" (dragover)="overField($event, f.name)" (drop)="dropField(f.name)">
                      @if (placed(f.name)) {<button type="button" class="vgrip hide-phone" [attr.aria-label]="t('common.move_keys', 'Move {name} with the arrow keys', { name: f.label })" (keydown)="fieldKey($event, f.name)"><app-i m="drag" [s]="14" /></button>} @else {<span class="vgrip hide-phone"></span>}
                      <app-tg [type]="typeOf(f)" />
                      <span class="c-label" role="cell"><button type="button" class="name" (click)="open(f.name)">{{ f.label }}</button><span class="meta" [attr.title]="$any(f).formula ? labelled(o()!.fields, $any(f).formula) : null">{{ kindOf(typeOf(f)).label }}@if (more(f); as m) { · {{ m }}}@if (f.is_custom) { · {{ t('setup.field.custom', 'custom') }}}@if (shared() && !sharedField(f)) { · {{ t('setup.object.only', '{objects, lower} only', { objects: o()!.plural_label }) }}}@if (!placed(f.name) && sections().length) { · {{ t('setup.fields.off_page', 'not on the page') }}}</span><button type="button" class="api hide-phone" [title]="t('setup.fields.copy_api', 'API name: press to copy it')" [attr.aria-label]="t('setup.fields.copy_api_of', 'Copy the API name {name}', { name: f.name })" (click)="copy(f.name)">{{ f.name }}@if (copied() === f.name) {<span class="api-ok" role="status"><app-i m="done" [s]="12" [b]="true" />{{ t('setup.field.copied', 'Copied') }}</span>} @else if (copied() === '!' + f.name) {<span class="api-ok no" role="status"><app-i m="late" [s]="12" [b]="true" />{{ t('setup.field.not_copied', 'Not copied') }}</span>}</button></span>
                      <span class="c-m" role="cell">@if (f.is_required) {<app-req />} @else if (fromStage(f); as st) {<span class="fromst" [title]="t('setup.fields.from_stage', 'Required from {stage} on', { stage: st })"><app-req /><span class="meta hide-phone">{{ t('setup.fields.from', 'from {stage}', { stage: st }) }}</span></span>} @else if (remindsAt(f); as st) {<span class="fromst rem" [title]="t('setup.fields.reminds_why', '{stage} reminds of it; a move there is not stopped', { stage: st })"><app-needs kind="reminds"><span class="meta">{{ t('setup.fields.reminds', 'reminder at {stage}', { stage: st }) }}</span></app-needs></span>}</span>
                      <span class="c-m c-u hide-phone" role="cell">@if (f.is_unique) {<app-i m="yes" [s]="16" [b]="true" role="img" [attr.aria-label]="t('setup.fields.unique', 'Unique')" />}</span>
                      <span class="c-m c-hi hide-phone" role="cell">@if (f.is_tracked) {<app-i m="history" [s]="16" role="img" [attr.aria-label]="t('setup.fields.keeps', 'Keeps history')" />}</span>
                      <span class="c-m c-hid" role="cell">@if (hiddenFrom(f); as h) {<app-hidden><span class="hide-phone">{{ h }}</span></app-hidden>}@if (trouble(f); as t) {<span class="bad" [title]="t"><app-i m="failed" [s]="16" /></span>}</span>
                    </div>
                  }
                  @if (!listed().length) {<div role="row" class="fl-r fl-none meta"><span role="cell">{{ t('setup.fields.none', 'No field matches “{typed}”', { typed: find() }) }}</span></div>}
                  @if (draft(); as d) {
                    <div class="fl-r draft"><span class="vgrip hide-phone"></span><app-tg [type]="d.type" /><span class="c-label"><span class="name">{{ d.label || t('setup.field.new', 'New field') }}</span><span class="meta">{{ t('setup.fields.draft', '{type} · not saved', { type: kindOf(d.type).label }) }}</span></span></div>
                  }
                </div>
              </div>
              <button type="button" class="btn fab only-phone" [class.primary]="next() === 'field'" (click)="open(null)"><app-i m="add" [s]="18" />{{ t('setup.field.new', 'New field') }}</button>
            }
            @case ('sections') {
              <div class="secs">
                @for (s of sections(); track $index; let si = $index) {
                  <section class="sheet sec" (dragover)="$event.preventDefault()" (drop)="dropInto(si, -1)">
                    <div class="sec-h"><input class="sec-n" [value]="s.label" [attr.aria-label]="t('setup.sections.name', 'Section {n} name', { n: si + 1 })" (input)="renameSection(si, $any($event.target).value)" />
                      <button type="button" class="btn quiet sm icon" #sm [attr.aria-label]="t('setup.sections.more', 'More for the section {name}', { name: s.label })" aria-haspopup="menu" (click)="secMenu = si; secPop.toggle(sm)"><app-i m="more" [s]="16" /></button>
                    </div>
                    <ul class="sec-g">
                      @for (name of s.fields; track name; let fi = $index) {
                        <li class="sf" draggable="true" (dragstart)="dragging = { s: si, f: fi }" (dragover)="$event.preventDefault()" (drop)="$event.stopPropagation(); dropInto(si, fi)">
                          <button type="button" class="vgrip" [attr.aria-label]="t('common.move_keys', 'Move {name} with the arrow keys', { name: label(name) })" (keydown)="moveKey($event, si, fi)"><app-i m="drag" [s]="14" /></button>
                          <span class="sf-t"><span class="meta">{{ label(name) }}</span><span class="sf-v"><app-tg [type]="type(name)" /><i></i></span></span>
                          <button type="button" class="btn quiet sm icon" #mv [attr.aria-label]="t('setup.sections.move_one', 'Move {name} to another section', { name: label(name) })" [title]="t('setup.sections.move', 'Move to another section')" aria-haspopup="menu" (click)="mover.toggle(mv); moving = { s: si, f: fi }"><app-i m="more" [s]="16" /></button>
                        </li>
                      } @empty {
                        <li class="sf empty"><app-add>{{ t('setup.sections.drop', 'Drop a field') }}</app-add></li>
                      }
                    </ul>
                  </section>
                }
                <button type="button" class="btn sec-add" (click)="addSection()"><app-i m="add" [s]="16" />{{ t('audit.section', 'Section') }}</button>
                @if (unplaced().length) {
                  <section class="sec tray" (dragover)="$event.preventDefault()" (drop)="dropInto(-1, -1)">
                    <div class="sec-h"><b>{{ t('setup.sections.tray', '{n, plural, one {# field not on the page} other {# fields not on the page}}', { n: unplaced().length }) }}</b><app-info [text]="t('setup.sections.tray_about', 'These fields are kept, and shown nowhere on a record.')" /></div><p class="meta tray-how">{{ t('setup.sections.tray_how', 'Drag one into a section, or press it to put it at the end of the last.') }}</p>
                    <ul class="chips">@for (name of unplaced(); track name) {<li><button type="button" class="chip" draggable="true" (dragstart)="dragging = { s: -1, f: unplaced().indexOf(name), name }" (click)="place(name)"><app-i m="add" [s]="12" [b]="true" />{{ label(name) }}</button></li>}</ul>
                  </section>
                }
              </div>
              <app-pop #mover role="menu">
                <p class="cmenu-h">{{ t('record.move_to', 'Move to') }}</p>
                @for (s of sections(); track $index; let si = $index) {<button type="button" role="menuitem" (click)="moveTo(si)">{{ s.label }}</button>}
                <hr /><button type="button" role="menuitem" (click)="moveTo(-1)">{{ t('setup.sections.off', 'Off the page') }}</button>
              </app-pop>
              <app-pop #secPop role="menu">
                <button type="button" role="menuitem" (click)="dropSection(secMenu)"><app-i m="delete" [s]="18" />{{ t('common.remove', 'Remove') }}@if (sections()[secMenu]?.fields?.length; as n) {<span class="meta">{{ t('setup.sections.leave', '{n, plural, one {# field leaves} other {# fields leave}} the page', { n }) }}</span>}</button>
              </app-pop>
              <ng-container *ngTemplateOutlet="savebar; context: { $implicit: 'sections' }" />
            }
            @case ('columns') {
              <div class="sheet colpic hide-phone" role="table" [attr.aria-label]="t('setup.columns.every', 'Every list of {objects, lower} starts like this', { objects: o()!.plural_label })">
                <ol class="colh" role="row" [style.--n]="columns().length">
                  @for (c of columns(); track c; let i = $index) {
                    <li role="columnheader" draggable="true" (dragstart)="dragCol = i" (dragover)="$event.preventDefault()" (drop)="dropCol(i)">
                      <button type="button" class="vgrip" [attr.aria-label]="t('common.move_keys', 'Move {name} with the arrow keys', { name: label(c) })" (keydown)="moveCol($event, i)"><app-i m="drag" [s]="14" /></button>
                      <span class="cl">{{ label(c) }}</span>
                      <button type="button" class="btn quiet sm icon" [attr.aria-label]="t('setup.columns.off', 'Take {name} off', { name: label(c) })" (click)="columns.set(columns().filter(x => x !== c))"><app-i m="close" [s]="12" [b]="true" /></button>
                    </li>
                  }
                </ol>
                @for (r of sample(); track r['id']) {
                  <div class="colr" role="row" [style.--n]="columns().length">@for (c of columns(); track c) {<span role="cell">@if (fieldOf(c); as f) {<app-value [object]="o()!.name" [field]="f" [rec]="r" [plain]="true" />}</span>}</div>
                }
              </div>
              <ol class="sheet cols only-phone">
                @for (c of columns(); track c; let i = $index) {
                  <li draggable="true" (dragstart)="dragCol = i" (dragover)="$event.preventDefault()" (drop)="dropCol(i)">
                    <button type="button" class="vgrip" [attr.aria-label]="t('common.move_keys', 'Move {name} with the arrow keys', { name: label(c) })" (keydown)="moveCol($event, i)"><app-i m="drag" [s]="16" /></button>
                    <span class="cn">{{ i + 1 }}</span><app-tg [type]="type(c)" /><span class="cl">{{ label(c) }}</span>
                    <button type="button" class="btn quiet sm icon" [attr.aria-label]="t('setup.columns.off', 'Take {name} off', { name: label(c) })" (click)="columns.set(columns().filter(x => x !== c))"><app-i m="close" [s]="14" [b]="true" /></button>
                  </li>
                }
              </ol>
              <div class="addcols">
                <button type="button" class="btn sm" #ac [disabled]="!addable().length" aria-haspopup="menu" (click)="addPop.toggle(ac)"><app-i m="add" [s]="16" />{{ t('setup.columns.one', 'Column') }}</button>
                <app-info [text]="t('setup.columns.about', 'What every list of {objects, lower} starts with, in order. People can change their own lists; these are where each starts, in the All view.', { objects: o()!.plural_label })" />
              </div>
              <app-pop #addPop role="menu">
                @for (f of addable(); track f.name) {<button type="button" role="menuitem" (click)="columns.set([...columns(), f.name]); addPop.close()"><app-tg [type]="f.type" />{{ f.label }}</button>}
              </app-pop>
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
        <div class="savebar" role="status">@if (problem()) {<span class="form-error"><app-i m="late" [s]="16" />{{ problem() }}</span>} @else {<span class="meta">{{ t('common.not_saved', 'Not saved') }}</span>}
          <button type="button" class="btn quiet" (click)="reset()">{{ t('common.undo', 'Undo') }}</button><button type="button" class="btn primary" (click)="saveLayout(what)">{{ t('common.save', 'Save') }}</button>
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
  readonly kept = input('', { alias: 'draft' });

  protected readonly api = inject(Api);
  private readonly setup = inject(SetupApi);
  private readonly lists = inject(ListApi);
  private readonly router = inject(Router);
  private readonly toasts = inject(Toasts);
  protected readonly kindOf = kindOf;
  protected readonly typeOf = typeOf;
  protected readonly t = t;
  protected readonly labelled = labelled;
  protected readonly tabs: [Tab, string][] = [['fields', t('formula.fields', 'Fields')], ['sections', t('record.sections', 'Sections')], ['columns', t('list.columns', 'Columns')], ['rules', t('audit.part_rules', 'Rules')]];

  protected readonly access = signal<AccessSettings | undefined>(undefined);
  protected readonly draft = signal<{ label: string; type: string } | undefined>(undefined);
  protected readonly renaming = signal(false);
  protected readonly removingObject = signal(false);
  protected readonly problem = signal('');
  protected readonly sections = signal<Section[]>([]);
  protected readonly columns = signal<string[]>([]);
  protected readonly sample = signal<Record<string, any>[]>([]);
  protected dragging?: { s: number; f: number; name?: string };
  protected dragField = '';
  protected secMenu = 0;
  protected readonly over = signal('');
  protected moving?: { s: number; f: number };
  protected dragCol = -1;

  protected readonly groups = computed(() => grouped(this.api.cat()?.objects ?? []));
  protected readonly o = computed<Obj | undefined>(() => this.api.object(this.object() || own().starts.objects));
  protected readonly tab = computed<Tab>(() => (['fields', 'sections', 'columns', 'rules'].includes(this.tabName()) ? (this.tabName() as Tab) : 'fields'));
  protected readonly adding = computed(() => !!this.new());
  protected readonly shared = computed(() => (own().shared?.on.includes(this.o()?.name ?? '') ? own().shared : undefined));
  protected readonly panel = computed<string | null | undefined>(() => (this.fieldName() === 'new' ? null : this.fieldName() || undefined));
  protected readonly next = computed(() => (this.panel() !== undefined || this.renaming() || this.removingObject() ? '' : !this.object() ? 'object' : this.tab() === 'fields' ? 'field' : ''));
  protected readonly panelField = computed(() => (this.panel() ? this.o()?.fields.find(f => f.name === this.panel()) : undefined));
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
  protected readonly find = signal('');
  protected readonly listed = computed(() => {
    const q = this.find().trim().toLowerCase();
    return q ? this.shownFields().filter(f => f.label.toLowerCase().includes(q) || f.name.toLowerCase().includes(q)) : this.shownFields();
  });
  protected readonly addable = computed(() => this.shownFields().filter(f => !this.columns().includes(f.name) && f.type !== 'long_text' && f.type !== 'rich_text'));
  protected readonly dirty = computed(() => {
    const o = this.o();
    if (!o) return '';
    if (this.tab() === 'sections' && JSON.stringify(this.sections()) !== JSON.stringify(o.sections ?? [])) return 'sections';
    if (this.tab() === 'columns' && JSON.stringify(this.columns()) !== JSON.stringify(this.allView()?.columns ?? [])) return 'columns';
    return '';
  });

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
  protected sharedField(f: Field) { return this.shared()!.on.every(o => this.api.object(o)?.fields.some(x => x.id === f.id) ?? true); }
  protected hiddenFrom(f: Field) {
    const acc = this.access()?.objects.find(x => x.object === this.o()!.name), title = (r: string) => r.charAt(0).toUpperCase() + r.slice(1);
    const set = Object.entries(acc?.fields[f.name] ?? {}).filter(([, a]) => a === 'hidden').map(([r]) => title(r));
    const by = new Map<string, string[]>();
    for (const [r, w] of Object.entries(acc?.hidden_with?.[f.name] ?? {})) by.set(w.label, [...(by.get(w.label) ?? []), title(r)]);
    return [...set, ...[...by].map(([label, rs]) => `${rs.join(', ')} with ${label}`)].join(', ');
  }
  protected trouble(f: Field) { return f.problem || (f as { broken?: string }).broken || ''; }
  protected fromStage(f: Field) { return this.needAt(f, true); }
  protected remindsAt(f: Field) { return this.needAt(f, false); }
  private needAt(f: Field, blocking: boolean) {
    const p = this.api.pipeline(this.o()!.name);
    return p?.stages.find(s => (s as { needs?: { field: string; is_blocking: boolean }[] }).needs?.some(n => n.field === f.name && !!n.is_blocking === blocking))?.name ?? '';
  }
  protected readonly copied = signal('');
  protected async copy(name: string) {
    const said = await navigator.clipboard.writeText(name).then(() => name, () => '!' + name);
    this.copied.set(said);
    setTimeout(() => this.copied() === said && this.copied.set(''), 2000);
  }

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
      this.toasts.show(t('setup.sections.moved', 'Moved “{name}”', { name: brief(this.label(name)) }), { undo: () => this.setup.saveSections(o.name, was) });
    } catch (e) {
      this.toasts.show(refusal(e).lines[0].text);
    }
  }

  private sectioned(change: (s: Section[]) => void) {
    const next = structuredClone(this.sections());
    change(next);
    this.sections.set(next);
  }
  protected renameSection(i: number, label: string) { this.sectioned(s => (s[i].label = label)); }
  protected addSection() { this.sectioned(s => s.push({ label: t('setup.sections.nth', 'Section {n}', { n: s.length + 1 }), fields: [] })); }
  protected dropSection(i: number) { this.sectioned(s => s.splice(i, 1)); }
  protected place(name: string) { this.sectioned(s => (s.length ? s[s.length - 1].fields.push(name) : s.push({ label: t('record.details', 'Details'), fields: [name] }))); }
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
      else await this.lists.saveView(this.o()!.name, { ...this.allView()!, columns: this.columns() });
      this.toasts.show(what === 'sections' ? t('setup.sections.saved', 'Saved the sections') : t('setup.columns.saved', 'Saved the columns'));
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
      this.toasts.show(t('setup.object.waits', '“{name}” wait 30 days in the Recycle Bin', { name: brief(o.plural_label) }), { undo: () => this.setup.restoreObject(o.name) });
      this.router.navigate(['/setup', 'objects']);
    } catch (e) {
      this.problem.set(refusal(e).lines[0].text);
    }
  }
}
