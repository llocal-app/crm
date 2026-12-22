import { Component, ViewEncapsulation, afterNextRender, computed, effect, inject, signal, untracked } from '@angular/core';
import { ActivatedRoute, Router, RouterLink } from '@angular/router';
import { Api, refusal } from '../api';
import { num, when } from '../format';
import { Glyph, Late, Status } from '../marks/marks';
import { t } from '../i18n';
import { app } from '../manifest';
import { ImportRun, SetupApi, bytes, send } from '../setup/api';
import { MoveTrack, pulledKinds, stateOf, titleOf, trackOf, vendors } from './track';
import { AgentLine } from '../agent/line';
import { SampleNote } from './sample-note';

/** The systems the CRM pulls from, for the screens that list them. */
export { vendors } from './track';

/** What a run kept in this browser of the file it is taking, so a refreshed page can carry on. */
interface Kept { id: number; name: string; size: number }
const keptKey = () => `${app.id}.import`;

/**
 * Import, where a move begins: the systems the CRM pulls from itself, each a step away; a card
 * to drop a file on, which says the three kinds it takes and sends one in pieces that carry on
 * after a refresh or a dropped connection; then every move so far, each with where it stands.
 */
@Component({
  selector: 'app-setup-import',
  styleUrls: ['./import.css', './pull.css'],
  encapsulation: ViewEncapsulation.None,
  imports: [AgentLine, Glyph, Late, MoveTrack, RouterLink, SampleNote, Status],
  template: `
    <header class="su-head mv-head"><h1>{{ t('setup.page.import', 'Import') }}</h1><a class="btn quiet" routerLink="/setup/export"><app-i m="export" [s]="18" />{{ t('setup.page.export', 'Export') }}</a></header>
    <div class="mv">
      <!-- While sample data is in, the ways in wait where they are, and the note holds the one filled button. -->
      @if (api.cat()?.sample) {<app-sample-note />}
      <!-- A new file’s progress is its card’s own, so nothing comes in above the card it was dropped on; an upload that stopped part-way stands on the move’s track. -->
      @if (paused()) {<app-move-track [steps]="steps()" />}
      <div class="mv-ways" [class.waits]="!!api.cat()?.sample" [attr.inert]="api.cat()?.sample ? '' : null">
        <section class="card" [attr.aria-label]="t('move.ways.pull', 'From another system')">
          <h2>{{ t('move.ways.pull', 'From another system') }}</h2>
          <p class="meta">{{ t('move.ways.pull.what', 'The CRM pulls everything itself, with a key you make there. Each page says what comes across before it asks for one.') }}</p>
          <ul class="pl-from" [attr.aria-label]="t('move.ways.where', 'Where from')">
            @for (v of vendors; track v.id) {
              <li><a [routerLink]="['/setup/import/from', v.id]" [attr.aria-label]="t('pull.title', 'From {name}', { name: v.name })"><b>{{ v.name }}</b><app-i m="go" [s]="16" /></a></li>
            }
          </ul>
          <div class="mv-act"><app-agent-line for="data" /></div>
        </section>
        <section class="card mv-drop" id="drop" [style.min-height.px]="sending() ? tall : null" [class.over]="over()" (dragover)="$event.preventDefault(); over.set(true)" (dragleave)="over.set(false)" (drop)="dropped($event)" [attr.aria-label]="t('move.ways.file', 'From a file')">
          <input #picker type="file" class="sr-only" tabindex="-1" aria-hidden="true" accept=".zip,.csv,.tsv,.txt,.xlsx,.xlsm" (change)="picked(picker)" />
          <h2>{{ t('move.ways.file', 'From a file') }}</h2>
          @if (sending(); as s) {
            <div class="mv-up" role="status" [attr.aria-label]="t('move.sending', 'Sending {name}', { name: s.name })">
              <p><app-i m="doc" [s]="18" /><b>{{ s.name }}</b><span class="meta">{{ t('move.part', '{done} of {total}', { done: bytes(s.at), total: bytes(s.size) }) }}</span></p>
              <span class="mv-bar" role="progressbar" [attr.aria-valuenow]="pct(s.at, s.size)" aria-valuemin="0" aria-valuemax="100"><i [style.width.%]="pct(s.at, s.size)"></i></span>
              <p class="meta"><span class="dots" aria-hidden="true"><i></i><i></i><i></i></span>{{ t('move.sending.keep', 'Sending, a piece at a time. Keep this page open until it is in.') }}</p>
            </div>
          } @else if (paused(); as p) {
            <div class="mv-up" role="status">
              <p><app-i m="doc" [s]="18" /><b>{{ p.file_name }}</b><span class="meta">{{ t('move.paused.sent', '{pct} of {size} is in', { pct: pct(p.received_bytes, p.total_bytes) + '%', size: bytes(p.total_bytes) }) }}</span></p>
              <span class="mv-bar"><i [style.width.%]="pct(p.received_bytes, p.total_bytes)"></i></span>
              @if (sendFailed()) {<app-late>{{ sendFailed() }}</app-late>}
              <p>{{ t('move.paused.pick', 'The upload stopped part-way. Pick the same file again and it carries on from where it was.') }}</p>
            </div>
            <div class="mv-act">
              <button type="button" class="btn primary" (click)="picker.click()"><app-i m="attach" [s]="18" />{{ t('move.paused.again', 'Pick {name} again', { name: p.file_name }) }}</button>
              <button type="button" class="btn quiet" (click)="forget(p)">{{ t('move.paused.over', 'Start over') }}</button>
            </div>
          } @else {
            <ul class="mv-takes">
              <li><b>{{ t('move.takes.export', 'Salesforce’s Data Export') }}</b><span class="meta">{{ t('move.takes.export.what', 'the .zip of CSV files, as Salesforce makes it') }}</span></li>
              <li><b>{{ t('move.takes.sheet', 'A spreadsheet') }}</b><span class="meta">{{ t('move.takes.sheet.what', 'CSV, or Excel with an object a sheet') }}</span></li>
              <li><b>{{ t('move.takes.bundle', 'A bundle') }}</b><span class="meta">{{ t('move.takes.bundle.what', 'the .zip this CRM’s Export makes') }}</span></li>
            </ul>
            @if (refused()) {<app-late>{{ refused() }}</app-late>}
            <div class="mv-act">
              <button type="button" class="btn mv-choose" [class.primary]="!api.cat()?.sample" (click)="picker.click()"><app-i m="attach" [s]="18" />{{ t('move.choose', 'Choose a file') }}</button>
              <span class="meta hide-phone">{{ t('move.or_drop', 'or drop one here') }}</span>
              <app-agent-line for="sheet" />
            </div>
          }
        </section>
      </div>

      @if (failed()) {
        <div class="state" role="alert"><span class="lg"><app-i m="failed" [s]="24" /></span><h2>{{ t('move.list_failed', 'The moves so far didn’t load') }}</h2><p>{{ failed() }}</p><button type="button" class="btn" (click)="load()"><app-i m="refresh" [s]="18" />{{ t('common.try_again', 'Try again') }}</button></div>
      } @else if (!runs()) {
        <div class="sheet" role="status" [attr.aria-label]="t('common.loading', 'Loading')">@for (r of [0, 1]; track r) {<div class="skel-r"><span class="skel sq"></span><span class="skel" [style.width.%]="30 + r * 10"></span><span class="grow"></span><span class="skel" style="width:64px;height:22px"></span></div>}</div>
      } @else if (runs()!.length) {
        <section [attr.aria-label]="t('move.so_far', 'Moves so far')">
          <h2 class="mv-over">{{ t('move.so_far', 'Moves so far') }}</h2>
          <ul class="sheet mv-runs" [attr.aria-label]="t('move.so_far', 'Moves so far')">
            @for (r of runs(); track r.id) {
              @let st = stateOf(r);
              <li>
                <a [routerLink]="['/setup/import', r.id]">
                  <app-i [m]="r.is_pull ? 'repeats' : 'doc'" [s]="20" />
                  <span class="mv-t"><b>{{ titleOf(r) }}</b><span class="meta">{{ said(r) }}</span></span>
                  @if (r.state === 'failed' || r.stuck_job) {<app-late>{{ st[0] }}</app-late>} @else {<app-status [tone]="st[1]">{{ st[0] }}</app-status>}
                  <time class="meta hide-phone">{{ when(r.started_at) }}</time>
                </a>
              </li>
            }
          </ul>
        </section>
      }
    </div>
  `,
})
export class SetupImport {
  protected readonly api = inject(Api);
  private readonly setup = inject(SetupApi);
  private readonly router = inject(Router);
  protected readonly t = t;
  protected readonly bytes = bytes;
  protected readonly when = when;
  protected readonly stateOf = stateOf;
  protected readonly vendors = vendors;
  protected readonly titleOf = titleOf;
  protected readonly runs = signal<ImportRun[] | undefined>(undefined);
  protected readonly failed = signal('');
  protected readonly refused = signal('');
  protected readonly sendFailed = signal('');
  protected readonly over = signal(false);
  protected readonly sending = signal<{ name: string; at: number; size: number } | undefined>(undefined);
  /** The card's height as the file was dropped: while it sends it is no shorter, so the page under the person's hand doesn't move. */
  protected tall = 0;
  /** The upload this browser began and did not finish: picking the same file carries it on. */
  protected readonly paused = computed(() => {
    const kept = this.kept();
    return this.runs()?.find(r => r.id === kept?.id && r.state === 'receiving' && !r.is_reading && !r.pulled && r.received_bytes < r.total_bytes);
  });
  protected readonly steps = computed(() => {
    const s = this.sending(), p = this.paused();
    return trackOf(undefined, undefined, undefined, s ? { sent: s.at, size: s.size } : { paused: !!p });
  });
  private readonly kept = signal<Kept | null>(this.read());

  constructor() {
    if (this.api.browser) this.load();
    // Sample data in or out, from here or anywhere, changes the moves so far.
    let sampled: number | undefined;
    effect(() => {
      const now = this.api.cat()?.sample;
      if (sampled !== undefined && now !== sampled) untracked(() => this.load());
      sampled = now;
    });
    // Sent here to drop a file: the place to drop it is brought to hand, its button ready.
    const route = inject(ActivatedRoute);
    afterNextRender(() => {
      if (route.snapshot.fragment !== 'drop') return;
      document.getElementById('drop')?.scrollIntoView({ block: 'center' });
      document.querySelector<HTMLElement>('#drop .mv-choose')?.focus();
    });
  }
  protected pct(at: number, size: number) { return size ? Math.min(100, Math.round((at / size) * 100)) : 0; }
  /** Where a move stands, in a line: its check's, or what it is doing, or what it waits for. */
  protected said(r: ImportRun) {
    const file = r.kind === 'spreadsheet' ? r.file_name : '';
    const line = r.state === 'failed' ? r.error ?? '' : r.stuck_job ? t('move.stuck', 'It stopped part-way')
      : r.state === 'undone' && r.undo ? t('move.said.undone', '{n, plural, =0 {No record removed} one {# record removed} other {# records removed}}', { n: r.undo.removed }) : r.line ? r.line
      : r.state === 'receiving' && r.pulled ? (r.waiting || t('move.said.pulled', '{n, plural, one {# record pulled so far} other {# records pulled so far}}', { n: pulledKinds(r)[1].records }))
      : r.state === 'receiving' && r.is_reading ? t('move.reading.rows', '{n, plural, one {# row so far} other {# rows so far}}', { n: r.progress?.rows ?? 0 })
      : r.state === 'receiving' ? t('move.paused.sent', '{pct} of {size} is in', { pct: this.pct(r.received_bytes, r.total_bytes) + '%', size: bytes(r.total_bytes) })
      : r.state === 'mapping' ? t('move.said.to_map', 'Read, and ready to look over')
      : r.progress ? t('move.load.records', '{done} of {total, plural, one {# record} other {# records}}', { done: num(r.progress.done.records), total: r.progress.of.records }) : '';
    return file && line ? t('move.said.file', '{file} · {line}', { file, line }) : file || line;
  }
  protected async load() {
    this.failed.set('');
    try {
      this.runs.set(await this.setup.imports());
    } catch (e) {
      this.failed.set(refusal(e).lines[0].text);
    }
  }
  protected dropped(e: DragEvent) {
    e.preventDefault();
    this.over.set(false);
    const file = e.dataTransfer?.files[0];
    if (file) this.take(file);
  }
  protected picked(input: HTMLInputElement) {
    const file = input.files?.[0];
    input.value = '';
    if (file) this.take(file);
  }
  /** Sends a file: on from where it was when it is the one this browser began, else as a new run. */
  private async take(file: File) {
    this.refused.set('');
    this.sendFailed.set('');
    const kept = this.kept(), paused = this.paused();
    const same = kept && paused && kept.name === file.name && kept.size === file.size;
    try {
      let run = same ? paused! : await this.setup.startImport(file.name, file.size);
      this.keep({ id: run.id, name: file.name, size: file.size });
      this.tall = document.getElementById('drop')!.offsetHeight;
      this.sending.set({ name: file.name, at: run.received_bytes, size: file.size });
      run = await send(this.setup, file, run, r => this.sending.set({ name: file.name, at: r.received_bytes, size: file.size }));
      this.keep(null);
      this.router.navigate(['/setup/import', run.id]);
    } catch (e) {
      const said = refusal(e).lines.map(l => l.text).join(' ');
      this.sending.set(undefined);
      if (this.kept()) this.sendFailed.set(said);
      else this.refused.set(said);
      await this.load();
    }
  }
  protected async forget(r: ImportRun) {
    await this.setup.forgetImport(r.id).catch(() => undefined);
    this.keep(null);
    await this.load();
  }
  private read(): Kept | null {
    try {
      return this.api.browser ? (JSON.parse(localStorage.getItem(keptKey()) ?? 'null') as Kept | null) : null;
    } catch {
      return null;
    }
  }
  private keep(k: Kept | null) {
    this.kept.set(k);
    try {
      if (k) localStorage.setItem(keptKey(), JSON.stringify(k));
      else localStorage.removeItem(keptKey());
    } catch {
      // Storage may be closed to this page; the upload still goes, it just can't carry on after a refresh.
    }
  }
}
