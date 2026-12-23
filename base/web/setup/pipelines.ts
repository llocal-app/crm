import { Component, computed, effect, inject, signal, untracked, viewChild } from '@angular/core';
import { Api, refusal } from '../api';
import { Add, Glyph, Info, Likely, Needs, Phrase, Tile } from '../marks/marks';
import { Pop } from '../marks/pop';
import { SetupApi, SetupPipeline, SetupStage } from './api';
import { Typed } from '../form/typed';
import { Toasts } from '../../ui';
import { brief } from '../format';
import { bold, parts, t } from '../i18n';
import { partOf } from '../parts';
import { own } from './kind';

type At = { pi: number; si: number; kind: 'show' | 'need' | 'stage' | 'likely' | 'pipe' | 'stall' };

@Component({
  selector: 'app-setup-pipelines',
  imports: [Add, Glyph, Info, Likely, Needs, Phrase, Pop, Tile, Typed],
  template: `
    <header class="su-head">
      <h1>{{ t('setup.page.pipelines', 'Pipelines') }}</h1><app-info [text]="t('pipelines.about', 'A stage’s colour and place say what it counts as, the band over it its forecast category, the disc how likely a deal there is. Under a stage is what it needs before a record moves in: with the bar it stops the move, with the dot it only reminds; press one to switch it. A stage’s menu has the rest.')" />
      <span class="grow"></span>
      @if (objects().length > 1) {
        <div class="seg" role="tablist" [attr.aria-label]="t('move.object', 'Object')">@for (o of objects(); track o) {<button type="button" role="tab" [attr.aria-selected]="object() === o" [class.on]="object() === o" (click)="object.set(o)"><app-tile [object]="o" size="xs" />{{ api.object(o)?.plural_label }}</button>}</div>
      }
      @if (pipes()) {<button type="button" class="btn pp-new" [class.primary]="!dirty()" (click)="newPipeline()"><app-i m="add" [s]="18" />{{ t('pipelines.new_one', 'New pipeline') }}</button>}
    </header>
    @if (failed()) {
      <div class="state" role="alert"><span class="lg"><app-i m="failed" [s]="24" /></span><h2>{{ t('pipelines.failed', 'Pipelines didn’t load') }}</h2><p>{{ failed() }}</p><button type="button" class="btn" (click)="load()"><app-i m="refresh" [s]="18" />{{ t('common.try_again', 'Try again') }}</button></div>
    } @else if (!pipes()) {
      <div class="card pp" role="status" [attr.aria-label]="t('common.loading', 'Loading')"><span class="skel" style="width:120px;height:14px"></span><div class="pp-track bone">@for (s of [0, 1, 2, 3, 4, 5]; track s) {<div class="pp-s"><span class="skel pp-seg"></span><span class="skel" style="width:60%"></span></div>}</div></div>
    } @else {
      @for (p of pipes(); track p.id || 'n' + $index; let pi = $index) {
        <section class="card pp" [class.off]="!p.is_active" [attr.aria-label]="p.name">
          <div class="pp-h">
            <input class="pp-n" [value]="p.name" [attr.aria-label]="t('pipelines.nth_name', 'Pipeline {n} name', { n: pi + 1 })" (input)="edit(pi, x => (x.name = $any($event.target).value))" />
            <label class="pp-on"><input type="checkbox" role="switch" class="swi" [checked]="p.is_active" [attr.aria-label]="t('pipelines.in_use', '{name} is in use', { name: p.name })" (change)="edit(pi, x => (x.is_active = $any($event.target).checked))" /><span>{{ p.is_active ? t('pipelines.on', 'On') : t('pipelines.off', 'Off') }}</span></label>
            @if (p.is_default) {<span class="scope" [title]="t('pipelines.default_why', 'New records start on it')">{{ t('common.default', 'Default') }}</span>}
            <span class="grow"></span>
            <button type="button" class="chip" #sb [title]="t('pipelines.shows_why', 'A record on this pipeline shows these fields')" (click)="open(shows, sb, { pi, si: -1, kind: 'show' })"><app-phrase [of]="parts('pipelines.shows', 'Shows {fields}', { fields: bold(p.fields?.length ? t('pipelines.fields', '{n, plural, one {# field} other {# fields}}', { n: p.fields!.length }) : t('pipelines.all_fields', 'every field')) })" /></button>
            @if (!p.is_default) {<button type="button" class="btn quiet sm icon" #pm [attr.aria-label]="t('common.more_for', 'More for {name}', { name: p.name })" aria-haspopup="menu" (click)="open(pipe, pm, { pi, si: -1, kind: 'pipe' })"><app-i m="more" [s]="16" /></button>}
          </div>
          <ol class="pp-track" [class.path]="odds()">
            @for (s of p.stages; track s.id || 'n' + $index; let si = $index) {
              <li class="pp-s" [class]="'c-' + s.category" [class.off]="!s.is_active" [class.ends]="si === firstEnd(p)" draggable="true" (dragstart)="drag = { pi, si }" (dragover)="$event.preventDefault()" (drop)="drop(pi, si)">
                @if (si === firstEnd(p)) {<button type="button" class="pp-plus" [attr.aria-label]="t('pipelines.add_to', 'Add a stage to {name}', { name: p.name })" [title]="t('pipelines.add', 'Add a stage')" (click)="addStage(pi)"><app-i m="add" [s]="16" [b]="true" /></button>}
                @else if (si > 0 && !(odds() && kind().ends.includes(s.category))) {<button type="button" class="pp-plus" [attr.aria-label]="t('pipelines.add_before', 'Add a stage before {name}', { name: s.name })" [title]="t('pipelines.add_before', 'Add a stage before {name}', { name: s.name })" (click)="addStage(pi, si)"><app-i m="add" [s]="16" [b]="true" /></button>}
                @if (odds()) {<span class="pp-z" [class.first]="zoneStarts(p, si)" [class.last]="zoneEnds(p, si)">@if (zoneStarts(p, si)) {<span>{{ zone(s) }}</span>}</span>}
                <div class="pp-seg">
                  <button type="button" class="vgrip" [attr.aria-label]="t('common.move_keys', 'Move {name} with the arrow keys', { name: s.name })" (keydown)="moveKey($event, pi, si)"><app-i m="drag" [s]="14" /></button>
                  @if (s.category === kind().done) {<app-i m="done" [s]="16" [b]="true" />}
                  <textarea class="pp-sn" rows="1" [value]="s.name" [attr.aria-label]="t('pipelines.stage_n', 'Stage {n}', { n: si + 1 })" (keydown.enter)="$event.preventDefault()" (input)="edit(pi, x => (x.stages[si].name = $any($event.target).value))"></textarea>
                  <button type="button" class="btn quiet sm icon" #st [attr.aria-label]="t('common.more_for', 'More for {name}', { name: s.name })" aria-haspopup="menu" (click)="open(stage, st, { pi, si, kind: 'stage' })"><app-i m="more" [s]="16" /></button>
                </div>
                <div class="pp-m">
                  @if (odds(); as o) {<button type="button" class="pp-p" #lb [attr.aria-label]="o.press(s.name, s.probability ?? 0)" (click)="open(likely, lb, { pi, si, kind: 'likely' })"><app-likely [p]="s.probability ?? 0" /></button>}
                  @if (!s.is_active) {<span class="scope">{{ t('pipelines.off', 'Off') }}</span>} @else if (s.open !== undefined) {<span class="meta">{{ t('pipelines.count', '{n} {category, lower}', { n: s.open, category: counted(s) }) }}</span>}
                </div>
                @if (odds() && drops(p, si); as d) {<p class="pp-drop" [title]="d.why"><app-i m="sorted-down" [s]="14" [b]="true" />{{ t('pipelines.less_likely', 'less likely than {stage}', { stage: d.than }) }}</p>}
                @if (s.needs?.length || s.guidance || guiding() === pi + '.' + si) {
                  <ul class="pp-needs">
                    @for (n of s.needs ?? []; track n.field) {
                      <li><button type="button" class="need" [attr.aria-label]="n.is_blocking ? t('pipelines.stops_move', '{field} stops the move. Press to only remind', { field: label(n.field) }) : t('pipelines.only_reminds', '{field} reminds. Press to stop the move', { field: label(n.field) })" (click)="edit(pi, x => (x.stages[si].needs![$index].is_blocking = !n.is_blocking))"><app-needs [kind]="n.is_blocking ? 'blocks' : 'reminds'"><span class="need-t">{{ label(n.field) }}<small class="need-w">{{ n.is_blocking ? t('pipelines.need_required', 'required: stops the move') : t('pipelines.need_reminder', 'reminder only') }}</small></span></app-needs></button>
                        <button type="button" class="chip-x" [attr.aria-label]="t('pipelines.drop', 'Drop {name}', { name: label(n.field) })" (click)="edit(pi, x => (x.stages[si].needs = x.stages[si].needs!.filter(y => y.field !== n.field)))"><app-i m="close" [s]="12" [b]="true" /></button></li>
                    }
                    @if (s.guidance || guiding() === pi + '.' + si) {<li><textarea class="pp-g" rows="1" [value]="s.guidance ?? ''" [placeholder]="t('pipelines.guide_like', 'What to do here')" [title]="t('pipelines.guide_why', 'The first line shows under the stage; more lines wait behind its (i)')" [attr.aria-label]="t('pipelines.guide_at', 'Guidance at {stage}', { stage: s.name })" (input)="edit(pi, x => (x.stages[si].guidance = $any($event.target).value))" (blur)="guiding.set('')"></textarea></li>}
                  </ul>
                }
                <button type="button" class="pp-more" #nb [attr.aria-label]="t('pipelines.add_need', 'Add what {stage} needs', { stage: s.name })" (click)="open(fields, nb, { pi, si, kind: 'need' })"><app-add>{{ t('pipelines.needs', 'Needs') }}</app-add></button>
              </li>
            }
            @if (firstEnd(p) < 0) {<li class="pp-s"><button type="button" class="pp-plus last" [attr.aria-label]="t('pipelines.add_to', 'Add a stage to {name}', { name: p.name })" [title]="t('pipelines.add', 'Add a stage')" (click)="addStage(pi)"><app-i m="add" [s]="16" [b]="true" /></button></li>}
          </ol>
        </section>
      }
      @if (dirty()) {
        <div class="savebar" role="status">@if (problem()) {<span class="form-error"><app-i m="late" [s]="16" />{{ problem() }}</span>} @else {<span class="meta">{{ t('common.not_saved', 'Not saved') }}</span>}
          <button type="button" class="btn quiet" (click)="reset()">{{ t('common.undo', 'Undo') }}</button><button type="button" class="btn primary" [disabled]="busy()" (click)="save()">{{ t('common.save', 'Save') }}</button>
        </div>
      }
    }
    <app-pop #fields role="menu" [label]="t('pipelines.what_needs', 'What it needs')">
      @for (f of choosable(); track f.name) {<button type="button" role="menuitem" (click)="choose(f.name)">{{ f.label }}</button>}
    </app-pop>
    <app-pop #shows role="menu" [label]="t('pipelines.shows_label', 'Shows')">
      @if (at()?.kind === 'show') {
        <button type="button" role="menuitemcheckbox" [attr.aria-checked]="!now()!.fields?.length" [class.on]="!now()!.fields?.length" (click)="edit(at()!.pi, x => (x.fields = []))">{{ t('pipelines.every_field', 'Every field') }}</button><hr />
        @for (f of showable(); track f.name) {<button type="button" role="menuitemcheckbox" [attr.aria-checked]="shown(f.name)" [class.on]="shown(f.name)" (click)="toggleShown(f.name)">@if (shown(f.name)) {<app-i m="yes" [s]="16" [b]="true" />} @else {<span class="nomark"></span>}{{ f.label }}</button>}
      }
    </app-pop>
    <app-pop #pipe role="menu" [label]="t('list.pipeline_word', 'Pipeline')">
      <button type="button" role="menuitem" (click)="makeDefault(at()!.pi)"><app-i m="new" [s]="18" />{{ t('pipelines.start_here', 'Start new records here') }}</button>
    </app-pop>
    <app-pop #likely look="pop pp-lk" [label]="t('pipelines.how_likely', 'How likely')">
      @if (at()?.kind === 'likely' && here(); as s) {
        <label class="pp-lk-r"><app-likely [p]="s.probability ?? 0" /><input type="range" min="0" max="100" step="5" autofocus [value]="s.probability ?? 0" [attr.aria-label]="t('pipelines.likely_at', 'How likely, in percent, at {stage}', { stage: s.name })" (input)="edit(at()!.pi, x => (x.stages[at()!.si].probability = +$any($event.target).value))" /></label>
      }
    </app-pop>
    <app-pop #stall look="pop pp-lk" [label]="t('pipelines.stalls_after', 'Stalls after')">
      @if (at()?.kind === 'stall' && here(); as s) {
        <div class="field"><label for="pp-stall">{{ odds()!.stalls() }}</label>
          <input id="pp-stall" type="number" inputmode="numeric" min="1" max="365" autofocus [typed]="s.stall_days ?? 14" (input)="edit(at()!.pi, x => (x.stages[at()!.si].stall_days = +$any($event.target).value || undefined))" /></div>
      }
    </app-pop>
    <app-pop #stage role="menu" [label]="t('board.stage', 'Stage')">
      @if (at()?.kind === 'stage' && here(); as s) {
        <p class="cmenu-h">{{ t('pipelines.counts_as', 'Counts as') }}</p>
        @for (c of cats(); track c.key) {<button type="button" role="menuitem" [class.on]="s.category === c.key" (click)="edit(at()!.pi, x => (x.stages[at()!.si].category = c.key))"><span class="pp-dot" [class]="'c-' + c.key"></span>{{ c.said }}</button>}
        @if (odds(); as o) {
          <hr /><p class="cmenu-h">{{ o.title() }}</p>
          @for (c of o.bands; track c[0]) {<button type="button" role="menuitem" [class.on]="s.forecast_category === c[0]" (click)="edit(at()!.pi, x => (x.stages[at()!.si].forecast_category = c[0]))">{{ c[1]() }}</button>}
        }
        <hr />
        <button type="button" role="menuitem" (click)="require()"><app-i m="blocks" [s]="18" />{{ t('pipelines.require', 'Require a field') }}</button>
        <button type="button" role="menuitem" (click)="guide()"><app-i m="note" [s]="18" />{{ s.guidance ? t('pipelines.guide_change', 'Change the guidance') : t('pipelines.guide_add', 'Add guidance') }}</button>
        @if (odds() && s.category === 'open') {<button type="button" role="menuitem" (click)="stallAt()"><app-i m="slow" [s]="18" />{{ t('pipelines.stalls_in', 'Stalls after {n, plural, one {# day} other {# days}} quiet', { n: s.stall_days ?? 14 }) }}</button>}
        <button type="button" role="menuitem" (click)="toggleStage()"><app-i [m]="s.is_active ? 'close' : 'undo'" [s]="18" />{{ s.is_active ? t('pipelines.switch_off', 'Switch off') : t('pipelines.switch_on', 'Switch on') }}</button>
        <button type="button" role="menuitem" (click)="dropStage()"><app-i m="delete" [s]="18" />{{ t('common.remove', 'Remove') }}</button>
      }
    </app-pop>
  `,
})
export class SetupPipelines {
  protected readonly api = inject(Api);
  private readonly setup = inject(SetupApi);
  private readonly toasts = inject(Toasts);
  protected readonly t = t;
  protected readonly parts = parts;
  protected readonly bold = bold;
  protected readonly object = signal(own().starts.pipelines!);
  protected readonly saved = signal<SetupPipeline[] | undefined>(undefined);
  protected readonly pipes = signal<SetupPipeline[] | undefined>(undefined);
  protected readonly failed = signal('');
  protected readonly problem = signal('');
  protected readonly busy = signal(false);
  protected drag?: { pi: number; si: number };
  protected readonly at = signal<At | undefined>(undefined);
  protected readonly guiding = signal('');
  private readonly needs = viewChild.required<Pop>('fields');
  private readonly stall = viewChild.required<Pop>('stall');

  protected readonly objects = computed(() => [...new Set((this.api.cat()?.pipelines ?? []).map(p => p.object))]);
  protected readonly kind = computed(() => partOf('stages', this.object())!);
  protected readonly cats = computed(() => this.kind().categories.map(([key, said]) => ({ key, said: said() })));
  protected readonly odds = computed(() => this.kind().odds);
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
  protected require() {
    this.at.update(a => ({ ...a!, kind: 'need' }));
    setTimeout(() => this.needs().show(this.opener!));
  }
  protected stallAt() {
    this.at.update(a => ({ ...a!, kind: 'stall' }));
    setTimeout(() => this.stall().show(this.opener!));
  }
  protected label(field: string) { return this.api.field(this.object(), field)?.label ?? field; }
  protected reset() { this.problem.set(''); this.pipes.set(structuredClone(this.saved())); }
  protected drops(p: SetupPipeline, si: number) {
    const s = p.stages[si];
    if (s.category !== 'open' || !s.is_active) return undefined;
    const before = p.stages.slice(0, si).filter(x => x.is_active && x.category === 'open' && (x.probability ?? 0) > (s.probability ?? 0)).at(-1);
    return before ? { than: before.name, why: this.odds()!.drops(before.name, before.probability ?? 0) } : undefined;
  }

  protected firstEnd(p: SetupPipeline) { return p.stages.findIndex(s => this.kind().ends.includes(s.category)); }
  protected counted(s: SetupStage) { return this.cats().find(c => c.key === s.category)?.said ?? s.category; }
  protected zone(s: SetupStage) { return (this.odds()!.bands.find(b => b[0] === s.forecast_category)?.[1] ?? this.odds()!.no)(); }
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
      const at = before ?? this.firstEnd(p), { middle } = this.kind().fresh();
      const stage: SetupStage = { id: 0, name: t('pipelines.stage_n', 'Stage {n}', { n: p.stages.length + 1 }), category: '', is_active: true, needs: [], ...middle };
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
    const { first, last } = this.kind().fresh(), stages = [first, ...last].map(stage => ({ id: 0, is_active: true, needs: [], ...stage }) as SetupStage);
    this.pipes.set([...this.pipes()!, { id: 0, object: this.object(), name: t('pipelines.new_one', 'New pipeline'), is_active: true, stages, fields: [] }]);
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
      this.toasts.show(t('pipelines.saved', 'Saved the “{object, lower}” pipelines', { object: brief(this.api.object(this.object())!.label) }));
      await this.load();
    } catch (e) {
      this.problem.set(refusal(e).lines[0].text);
    } finally {
      this.busy.set(false);
    }
  }
}
