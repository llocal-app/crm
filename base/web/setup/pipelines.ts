import { Component, computed, effect, inject, signal, untracked, viewChild } from '@angular/core';
import { Api, refusal } from '../api';
import { Add, Glyph, Info, Likely, Needs, Tile } from '../marks/marks';
import { Pop } from '../marks/pop';
import { SetupApi, SetupPipeline, SetupStage } from './api';
import { Toasts, quote } from '../../ui';
import { t } from '../i18n';

const categories: Record<string, [string, string][]> = {
  opportunity: [['open', 'Open'], ['won', 'Won'], ['lost', 'Lost']],
  case: [['new', 'New'], ['open', 'Open'], ['pending', 'Pending'], ['on_hold', 'On hold'], ['solved', 'Solved'], ['closed', 'Closed']],
};
const forecasts: [string, string][] = [['pipeline', 'Pipeline'], ['best_case', 'Best case'], ['commit', 'Commit'], ['closed', 'Closed'], ['omitted', 'Not forecast']];
const ends = ['won', 'lost', 'solved', 'closed'];
type At = { pi: number; si: number; kind: 'show' | 'need' | 'stage' | 'likely' | 'pipe' | 'stall' };

/**
 * Pipelines, drawn as the path itself and edited where it stands. A stage is a shape on the
 * track: its name; how likely a deal there is, as the disc; how many records are in it now.
 * What it counts as is its colour and its place (the stages that end a record stand apart at
 * the end, won green and lost hollow), and its forecast category is the band over it. What a
 * stage needs before a record moves in hangs under it, as on a record: the bar stops the
 * move, the dot only reminds. Stages move by drag or by the arrow keys on a stage's grip.
 */
@Component({
  selector: 'app-setup-pipelines',
  imports: [Add, Glyph, Info, Likely, Needs, Pop, Tile],
  template: `
    <header class="su-head">
      <h1>Pipelines</h1><app-info text="A stage’s colour and place say what it counts as, the band over it its forecast category, the disc how likely a deal there is. Under a stage is what it needs before a record moves in: with the bar it stops the move, with the dot it only reminds; press one to switch it. A stage’s menu has the rest." />
      <span class="grow"></span>
      @if (objects().length > 1) {
        <div class="seg" role="tablist" aria-label="Object">@for (o of objects(); track o) {<button type="button" role="tab" [attr.aria-selected]="object() === o" [class.on]="object() === o" (click)="object.set(o)"><app-tile [object]="o" size="xs" />{{ api.object(o)?.plural_label }}</button>}</div>
      }
      @if (pipes()) {<button type="button" class="btn pp-new" [class.primary]="!dirty()" (click)="newPipeline()"><app-i m="add" [s]="18" />New pipeline</button>}
    </header>
    @if (failed()) {
      <div class="state" role="alert"><span class="lg"><app-i m="failed" [s]="24" /></span><h2>Pipelines didn’t load</h2><p>{{ failed() }}</p><button type="button" class="btn" (click)="load()"><app-i m="refresh" [s]="18" />Try again</button></div>
    } @else if (!pipes()) {
      <div class="card pp" role="status" aria-label="Loading"><span class="skel" style="width:120px;height:14px"></span><div class="pp-track bone">@for (s of [0, 1, 2, 3, 4, 5]; track s) {<div class="pp-s"><span class="skel pp-seg"></span><span class="skel" style="width:60%"></span></div>}</div></div>
    } @else {
      @for (p of pipes(); track p.id || 'n' + $index; let pi = $index) {
        <section class="card pp" [class.off]="!p.is_active" [attr.aria-label]="p.name">
          <div class="pp-h">
            <input class="pp-n" [value]="p.name" [attr.aria-label]="'Pipeline ' + (pi + 1) + ' name'" (input)="edit(pi, x => (x.name = $any($event.target).value))" />
            <label class="pp-on"><input type="checkbox" role="switch" class="swi" [checked]="p.is_active" [attr.aria-label]="p.name + ' is in use'" (change)="edit(pi, x => (x.is_active = $any($event.target).checked))" /><span>{{ p.is_active ? 'On' : 'Off' }}</span></label>
            @if (p.is_default) {<span class="scope" title="New records start on it">Default</span>}
            <span class="grow"></span>
            <button type="button" class="chip" #sb [title]="'A record on this pipeline shows these fields'" (click)="open(shows, sb, { pi, si: -1, kind: 'show' })">Shows <b>{{ p.fields?.length ? p.fields!.length + (p.fields!.length === 1 ? ' field' : ' fields') : 'every field' }}</b></button>
            @if (!p.is_default) {<button type="button" class="btn quiet sm icon" #pm [attr.aria-label]="'More for ' + p.name" aria-haspopup="menu" (click)="open(pipe, pm, { pi, si: -1, kind: 'pipe' })"><app-i m="more" [s]="16" /></button>}
          </div>
          <ol class="pp-track" [class.path]="isPath()">
            @for (s of p.stages; track s.id || 'n' + $index; let si = $index) {
              <li class="pp-s" [class]="'c-' + s.category" [class.off]="!s.is_active" [class.ends]="si === firstEnd(p)" draggable="true" (dragstart)="drag = { pi, si }" (dragover)="$event.preventDefault()" (drop)="drop(pi, si)">
                @if (si === firstEnd(p)) {<button type="button" class="pp-plus" [attr.aria-label]="'Add a stage to ' + p.name" title="Add a stage" (click)="addStage(pi)"><app-i m="add" [s]="16" [b]="true" /></button>}
                @else if (si > 0 && s.category !== 'won' && s.category !== 'lost') {<button type="button" class="pp-plus" [attr.aria-label]="'Add a stage before ' + s.name" [title]="'Add a stage before ' + s.name" (click)="addStage(pi, si)"><app-i m="add" [s]="16" [b]="true" /></button>}
                @if (isPath()) {<span class="pp-z" [class.first]="zoneStarts(p, si)" [class.last]="zoneEnds(p, si)">@if (zoneStarts(p, si)) {<span>{{ zone(s) }}</span>}</span>}
                <div class="pp-seg">
                  <button type="button" class="vgrip" [attr.aria-label]="'Move ' + s.name + ' with the arrow keys'" (keydown)="moveKey($event, pi, si)"><app-i m="drag" [s]="14" /></button>
                  @if (s.category === 'won' || s.category === 'solved') {<app-i m="done" [s]="16" [b]="true" />}
                  <textarea class="pp-sn" rows="1" [value]="s.name" [attr.aria-label]="'Stage ' + (si + 1)" (keydown.enter)="$event.preventDefault()" (input)="edit(pi, x => (x.stages[si].name = $any($event.target).value))"></textarea>
                  <button type="button" class="btn quiet sm icon" #st [attr.aria-label]="'More for ' + s.name" aria-haspopup="menu" (click)="open(stage, st, { pi, si, kind: 'stage' })"><app-i m="more" [s]="16" /></button>
                </div>
                <div class="pp-m">
                  @if (isPath()) {<button type="button" class="pp-p" #lb [attr.aria-label]="'How likely a deal in ' + s.name + ' is won: ' + (s.probability ?? 0) + '%. Press to change'" (click)="open(likely, lb, { pi, si, kind: 'likely' })"><app-likely [p]="s.probability ?? 0" /></button>}
                  @if (!s.is_active) {<span class="scope">Off</span>} @else if (s.open !== undefined) {<span class="meta">{{ s.open }} {{ counted(s) }}</span>}
                </div>
                @if (isPath() && drops(p, si); as d) {<p class="pp-drop" [title]="d.why"><app-i m="sorted-down" [s]="14" [b]="true" />{{ t('pipelines.less_likely', 'less likely than {stage}', { stage: d.than }) }}</p>}
                @if (s.needs?.length || s.guidance || guiding() === pi + '.' + si) {
                  <ul class="pp-needs">
                    @for (n of s.needs ?? []; track n.field) {
                      <li><button type="button" class="need" [attr.aria-label]="label(n.field) + (n.is_blocking ? ' stops the move. Press to only remind' : ' reminds. Press to stop the move')" (click)="edit(pi, x => (x.stages[si].needs![$index].is_blocking = !n.is_blocking))"><app-needs [kind]="n.is_blocking ? 'blocks' : 'reminds'"><span class="need-t">{{ label(n.field) }}<small class="need-w">{{ n.is_blocking ? t('pipelines.need_required', 'required: stops the move') : t('pipelines.need_reminder', 'reminder only') }}</small></span></app-needs></button>
                        <button type="button" class="chip-x" [attr.aria-label]="'Drop ' + label(n.field)" (click)="edit(pi, x => (x.stages[si].needs = x.stages[si].needs!.filter(y => y.field !== n.field)))"><app-i m="close" [s]="12" [b]="true" /></button></li>
                    }
                    @if (s.guidance || guiding() === pi + '.' + si) {<li><textarea class="pp-g" rows="1" [value]="s.guidance ?? ''" placeholder="What to do here" title="The first line shows under the stage; more lines wait behind its (i)" [attr.aria-label]="'Guidance at ' + s.name" (input)="edit(pi, x => (x.stages[si].guidance = $any($event.target).value))" (blur)="guiding.set('')"></textarea></li>}
                  </ul>
                }
                <button type="button" class="pp-more" #nb [attr.aria-label]="'Add what ' + s.name + ' needs'" (click)="open(fields, nb, { pi, si, kind: 'need' })"><app-add>Needs</app-add></button>
              </li>
            }
            @if (firstEnd(p) < 0) {<li class="pp-s"><button type="button" class="pp-plus last" [attr.aria-label]="'Add a stage to ' + p.name" title="Add a stage" (click)="addStage(pi)"><app-i m="add" [s]="16" [b]="true" /></button></li>}
          </ol>
        </section>
      }
      @if (dirty()) {
        <div class="savebar" role="status">@if (problem()) {<span class="form-error"><app-i m="late" [s]="16" />{{ problem() }}</span>} @else {<span class="meta">Not saved</span>}
          <button type="button" class="btn quiet" (click)="reset()">Undo</button><button type="button" class="btn primary" [disabled]="busy()" (click)="save()">Save</button>
        </div>
      }
    }
    <app-pop #fields role="menu" [label]="'What it needs'">
      @for (f of choosable(); track f.name) {<button type="button" role="menuitem" (click)="choose(f.name)">{{ f.label }}</button>}
    </app-pop>
    <app-pop #shows role="menu" [label]="'Shows'">
      @if (at()?.kind === 'show') {
        <button type="button" role="menuitemcheckbox" [attr.aria-checked]="!now()!.fields?.length" [class.on]="!now()!.fields?.length" (click)="edit(at()!.pi, x => (x.fields = []))">Every field</button><hr />
        @for (f of showable(); track f.name) {<button type="button" role="menuitemcheckbox" [attr.aria-checked]="shown(f.name)" [class.on]="shown(f.name)" (click)="toggleShown(f.name)">@if (shown(f.name)) {<app-i m="yes" [s]="16" [b]="true" />} @else {<span class="nomark"></span>}{{ f.label }}</button>}
      }
    </app-pop>
    <app-pop #pipe role="menu" [label]="'Pipeline'">
      <button type="button" role="menuitem" (click)="makeDefault(at()!.pi)"><app-i m="new" [s]="18" />Start new records here</button>
    </app-pop>
    <app-pop #likely look="pop pp-lk" [label]="'How likely'">
      @if (at()?.kind === 'likely' && here(); as s) {
        <label class="pp-lk-r"><app-likely [p]="s.probability ?? 0" /><input type="range" min="0" max="100" step="5" autofocus [value]="s.probability ?? 0" [attr.aria-label]="'How likely, in percent, at ' + s.name" (input)="edit(at()!.pi, x => (x.stages[at()!.si].probability = +$any($event.target).value))" /></label>
      }
    </app-pop>
    <app-pop #stall look="pop pp-lk" [label]="'Stalls after'">
      @if (at()?.kind === 'stall' && here(); as s) {
        <div class="field"><label for="pp-stall">Days quiet before a deal here stalls</label>
          <input id="pp-stall" type="number" inputmode="numeric" min="1" max="365" autofocus [value]="s.stall_days ?? 14" (input)="edit(at()!.pi, x => (x.stages[at()!.si].stall_days = +$any($event.target).value || undefined))" /></div>
      }
    </app-pop>
    <app-pop #stage role="menu" [label]="'Stage'">
      @if (at()?.kind === 'stage' && here(); as s) {
        <p class="cmenu-h">Counts as</p>
        @for (c of cats(); track c[0]) {<button type="button" role="menuitem" [class.on]="s.category === c[0]" (click)="edit(at()!.pi, x => (x.stages[at()!.si].category = c[0]))"><span class="pp-dot" [class]="'c-' + c[0]"></span>{{ c[1] }}</button>}
        @if (isPath()) {
          <hr /><p class="cmenu-h">Forecast</p>
          @for (c of forecasts; track c[0]) {<button type="button" role="menuitem" [class.on]="s.forecast_category === c[0]" (click)="edit(at()!.pi, x => (x.stages[at()!.si].forecast_category = c[0]))">{{ c[1] }}</button>}
        }
        <hr />
        <button type="button" role="menuitem" (click)="require()"><app-i m="blocks" [s]="18" />Require a field</button>
        <button type="button" role="menuitem" (click)="guide()"><app-i m="note" [s]="18" />{{ s.guidance ? 'Change the guidance' : 'Add guidance' }}</button>
        @if (isPath() && s.category === 'open') {<button type="button" role="menuitem" (click)="stallAt()"><app-i m="slow" [s]="18" />{{ 'Stalls after ' + (s.stall_days ?? 14) + ' days quiet' }}</button>}
        <button type="button" role="menuitem" (click)="toggleStage()"><app-i [m]="s.is_active ? 'close' : 'undo'" [s]="18" />{{ s.is_active ? 'Switch off' : 'Switch on' }}</button>
        <button type="button" role="menuitem" (click)="dropStage()"><app-i m="delete" [s]="18" />Remove</button>
      }
    </app-pop>
  `,
})
export class SetupPipelines {
  protected readonly api = inject(Api);
  private readonly setup = inject(SetupApi);
  private readonly toasts = inject(Toasts);
  protected readonly forecasts = forecasts;
  protected readonly t = t;
  protected readonly object = signal('opportunity');
  protected readonly saved = signal<SetupPipeline[] | undefined>(undefined);
  protected readonly pipes = signal<SetupPipeline[] | undefined>(undefined);
  protected readonly failed = signal('');
  protected readonly problem = signal('');
  protected readonly busy = signal(false);
  protected drag?: { pi: number; si: number };
  /** The pipeline and stage a menu is open for. */
  protected readonly at = signal<At | undefined>(undefined);
  /** The stage whose line of guidance is being written, though it is empty still. */
  protected readonly guiding = signal('');
  private readonly needs = viewChild.required<Pop>('fields');
  private readonly stall = viewChild.required<Pop>('stall');

  protected readonly objects = computed(() => [...new Set((this.api.cat()?.pipelines ?? []).map(p => p.object))]);
  protected readonly cats = computed(() => categories[this.object()] ?? categories['opportunity']);
  /** A pipeline with a Won is a path, with odds and a forecast; any other is statuses. */
  protected readonly isPath = computed(() => this.object() !== 'case');
  protected readonly dirty = computed(() => JSON.stringify(this.pipes()) !== JSON.stringify(this.saved()));
  protected readonly now = computed(() => (this.at() ? this.pipes()?.[this.at()!.pi] : undefined));
  protected readonly here = computed(() => this.now()?.stages[this.at()!.si]);
  private readonly settable = computed(() => (this.api.object(this.object())?.fields ?? []).filter(f => !f.is_read_only && f.type !== 'stage' && f.type !== 'formula' && f.type !== 'rollup' && !['created_at', 'updated_at', 'created_by', 'updated_by'].includes(f.name)));
  protected readonly showable = this.settable;
  protected readonly choosable = computed(() => {
    const taken = (this.here()?.needs ?? []).map(n => n.field);
    return this.settable().filter(f => !taken.includes(f.name));
  });

  constructor() {
    effect(() => {
      this.object();
      if (this.api.browser) untracked(() => this.load());
    });
  }

  protected async load() {
    this.failed.set('');
    this.pipes.set(undefined);
    try {
      const p = await this.setup.pipelines(this.object());
      this.saved.set(p);
      this.pipes.set(structuredClone(p));
    } catch (e) {
      this.failed.set(refusal(e).lines[0].text);
    }
  }

  private opener?: HTMLElement;
  protected open(pop: Pop, opener: HTMLElement, at: At) {
    this.at.set(at);
    this.opener = opener;
    pop.toggle(opener);
  }
  /** From a stage's menu: the fields it could need, opened where the menu was. */
  protected require() {
    this.at.update(a => ({ ...a!, kind: 'need' }));
    setTimeout(() => this.needs().show(this.opener!));
  }
  /** From a stage's menu: how many quiet days before a deal there is stalled, opened where the menu was. */
  protected stallAt() {
    this.at.update(a => ({ ...a!, kind: 'stall' }));
    setTimeout(() => this.stall().show(this.opener!));
  }
  protected label(field: string) { return this.api.field(this.object(), field)?.label ?? field; }
  protected reset() { this.problem.set(''); this.pipes.set(structuredClone(this.saved())); }
  /** Where the stages that end a record begin: a new stage goes in before them. */
  /** A stage less likely than an open stage before it: allowed, and marked, since it is most often a slip. */
  protected drops(p: SetupPipeline, si: number) {
    const s = p.stages[si];
    if (s.category !== 'open' || !s.is_active) return undefined;
    const before = p.stages.slice(0, si).filter(x => x.is_active && x.category === 'open' && (x.probability ?? 0) > (s.probability ?? 0)).at(-1);
    return before ? { than: before.name, why: `Less likely than ${before.name} before it (${before.probability}%): a deal’s chance usually rises along the path` } : undefined;
  }

  protected firstEnd(p: SetupPipeline) { return p.stages.findIndex(s => ends.includes(s.category)); }
  protected counted(s: SetupStage) { return s.category.replace('_', ' '); }
  protected zone(s: SetupStage) { return forecasts.find(f => f[0] === s.forecast_category)?.[1] ?? 'No forecast'; }
  protected zoneStarts(p: SetupPipeline, si: number) { return si === 0 || p.stages[si - 1].forecast_category !== p.stages[si].forecast_category; }
  protected zoneEnds(p: SetupPipeline, si: number) { return si === p.stages.length - 1 || p.stages[si + 1].forecast_category !== p.stages[si].forecast_category; }
  protected shown(field: string) { return !!this.now()?.fields?.includes(field); }
  protected toggleShown(field: string) { this.edit(this.at()!.pi, p => (p.fields = this.shown(field) ? p.fields!.filter(f => f !== field) : [...(p.fields ?? []), field])); }

  protected edit(pi: number, change: (p: SetupPipeline) => void) {
    const next = structuredClone(this.pipes()!);
    change(next[pi]);
    this.pipes.set(next);
    this.problem.set('');
  }

  protected makeDefault(pi: number) {
    const next = structuredClone(this.pipes()!);
    next.forEach((p, i) => (p.is_default = i === pi));
    this.pipes.set(next);
  }

  protected choose(field: string) {
    const a = this.at()!;
    this.edit(a.pi, p => (p.stages[a.si].needs = [...(p.stages[a.si].needs ?? []), { field, is_blocking: true }]));
  }
  protected guide() {
    const a = this.at()!;
    this.guiding.set(a.pi + '.' + a.si);
    setTimeout(() => document.querySelectorAll('.pp')[a.pi]?.querySelectorAll<HTMLElement>('.pp-s')[a.si]?.querySelector<HTMLElement>('.pp-g')?.focus(), 50);
  }

  protected addStage(pi: number, before?: number) {
    this.edit(pi, p => {
      const at = before ?? this.firstEnd(p), path = this.isPath();
      const stage: SetupStage = { id: 0, name: `Stage ${p.stages.length + 1}`, category: 'open', probability: path ? 50 : undefined, forecast_category: path ? 'pipeline' : undefined, is_active: true, needs: [] };
      p.stages.splice(at < 0 ? p.stages.length : at, 0, stage);
    });
  }
  protected toggleStage() { const a = this.at()!; this.edit(a.pi, p => (p.stages[a.si].is_active = !p.stages[a.si].is_active)); }
  protected dropStage() { const a = this.at()!; this.edit(a.pi, p => p.stages.splice(a.si, 1)); }

  protected drop(pi: number, si: number) {
    const from = this.drag;
    this.drag = undefined;
    if (!from || from.pi !== pi || from.si === si) return;
    this.edit(pi, p => p.stages.splice(si, 0, p.stages.splice(from.si, 1)[0]));
  }
  protected moveKey(e: KeyboardEvent, pi: number, si: number) {
    const to = e.key === 'ArrowLeft' || e.key === 'ArrowUp' ? si - 1 : e.key === 'ArrowRight' || e.key === 'ArrowDown' ? si + 1 : -1;
    if (to < 0 || to >= this.pipes()![pi].stages.length) return;
    e.preventDefault();
    this.drag = { pi, si };
    this.drop(pi, to);
    setTimeout(() => document.querySelectorAll('.pp')[pi]?.querySelectorAll<HTMLElement>('.pp-s .vgrip')[to]?.focus());
  }

  protected newPipeline() {
    const path = this.isPath();
    const first: SetupStage = { id: 0, name: path ? 'Prospecting' : 'New', category: path ? 'open' : 'new', probability: path ? 10 : undefined, forecast_category: path ? 'pipeline' : undefined, is_active: true, needs: [] };
    const last: SetupStage[] = path
      ? [{ id: 0, name: 'Won', category: 'won', probability: 100, forecast_category: 'closed', is_active: true, needs: [] }, { id: 0, name: 'Lost', category: 'lost', probability: 0, forecast_category: 'omitted', is_active: true, needs: [] }]
      : [{ id: 0, name: 'Solved', category: 'solved', is_active: true, needs: [] }, { id: 0, name: 'Closed', category: 'closed', is_active: true, needs: [] }];
    this.pipes.set([...this.pipes()!, { id: 0, object: this.object(), name: 'New pipeline', is_active: true, stages: [first, ...last], fields: [] }]);
    setTimeout(() => {
      const name = [...document.querySelectorAll<HTMLInputElement>('.pp-n')].at(-1);
      name?.focus();
      name?.select();
    });
  }

  protected async save() {
    this.busy.set(true);
    this.problem.set('');
    try {
      for (const [i, p] of this.pipes()!.entries()) {
        if (JSON.stringify(p) === JSON.stringify(this.saved()?.[i])) continue;
        await this.setup.savePipeline({ ...p, id: p.id || undefined, stages: p.stages.map(({ open, ...s }) => ({ ...s, id: s.id || undefined })) as SetupStage[] });
      }
      this.toasts.show(`Saved the ${quote(this.api.object(this.object())?.label.toLowerCase() ?? '')} pipelines`);
      await this.load();
    } catch (e) {
      this.problem.set(refusal(e).lines[0].text);
    } finally {
      this.busy.set(false);
    }
  }
}
