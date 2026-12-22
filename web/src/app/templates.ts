import { Component, ElementRef, ViewEncapsulation, computed, effect, inject, signal, untracked, viewChild } from '@angular/core';
import { ActivatedRoute, Router, RouterLink } from '@angular/router';
import { Api, Rec, refusal } from './base/api';
import { Dialog } from './base/form/form';
import { Glyph, Info, Tile } from './base/marks/marks';
import { State } from './base/marks/state';
import { insertField, putWords, readWords } from './base/form/words';
import { MailApi, Sequence, Template } from './mail-api';
import { Toasts, quote } from './ui';
import { t } from './base/i18n';

type Editing = Partial<Template> & { name: string; folder: string; object: string; subject: string; body: string };
const objects = ['lead', 'contact', 'account', 'opportunity', 'case'];
/** The fields a template mostly merges, first; the rest follow under More. */
const common = ['first_name', 'last_name', 'name', 'company', 'title', 'account_id', 'amount', 'close_date', 'subject', 'case_number', 'owner_id'];

/**
 * Email templates, in one home for every place that sends one: the composer on a record, a
 * sequence's steps, a flow's mail and a saved reply. Each is edited beside itself as a real
 * record would receive it; a merge field is picked as a chip, and one the record has nothing
 * for shows in the preview as the gap it would leave.
 */
@Component({
  selector: 'app-templates',
  styleUrls: ['./crm/mail.css', './crm/mailpages.css'],
  encapsulation: ViewEncapsulation.None,
  imports: [Dialog, Glyph, Info, RouterLink, State, Tile],
  template: `
    <header class="mp-head">
      @if (editing()) {<button type="button" class="btn quiet sm icon only-phone" aria-label="All templates" (click)="close()"><crm-i m="back" [s]="18" /></button>}
      <h1>Templates</h1><crm-info text="A template is words you send often. Its merge fields are filled from the record each time: a lead’s first name, a deal’s amount. Put one in a folder to share it with everyone." />
      <span class="grow"></span>
      @if (list()?.length) {<button type="button" class="btn" [class.hide-phone]="!!editing()" (click)="start()"><crm-i m="add" [s]="18" />New template</button>}
    </header>
    @if (failed(); as text) {
      <div class="card"><crm-state m="failed" tone="bad" [line]="text"><button type="button" class="btn" (click)="load()"><crm-i m="refresh" [s]="18" />Try again</button></crm-state></div>
    } @else if (!list()) {
      <div class="card mp-bone" role="status" aria-label="Loading">@for (w of [40, 64, 52]; track w) {<span class="skel" [style.width.%]="w"></span>}</div>
    } @else if (!list()!.length && !editing()) {
      <div class="card"><crm-state m="saved" line="Words you send often, written once"><button type="button" class="btn primary" (click)="start()"><crm-i m="add" [s]="18" />New template</button></crm-state></div>
    } @else {
      <div class="tp" [class.editing]="!!editing()">
        <nav class="card tp-list" aria-label="Templates">
          @for (g of groups(); track g.folder) {
            <p class="tp-f">@if (g.folder === standard) {<crm-i m="crm" [s]="14" />Standard} @else if (g.folder) {<crm-i m="people" [s]="14" />{{ g.folder }}} @else {<crm-i m="person" [s]="14" />Mine}</p>
            @for (t of g.templates; track t.id) {
              <button type="button" class="tp-t" [class.on]="t.id === editing()?.id" [attr.aria-current]="t.id === editing()?.id ? 'true' : null" (click)="open(t)">
                @if (t.object) {<crm-tile [object]="t.object" size="xs" />} @else {<span class="tp-any"><crm-i m="saved" [s]="14" /></span>}
                <span class="tp-n"><b>{{ t.name }}</b><span class="meta">@for (p of mail.parts(t.subject); track $index) {@if (p.field) {<span class="mf fill">{{ p.text }}</span>} @else {{{ p.text }}}}</span></span>
              </button>
            }
          }
        </nav>
        @if (editing(); as t) {
          <div class="seg tp-tabs only-phone" role="tablist" aria-label="Template"><button type="button" role="tab" [attr.aria-selected]="!previewing()" [class.on]="!previewing()" (click)="previewing.set(false)">Edit</button><button type="button" role="tab" [attr.aria-selected]="previewing()" [class.on]="previewing()" (click)="previewing.set(true)">Preview</button></div>
          <form class="card tp-edit" [class.away]="previewing()" aria-label="Template" (submit)="$event.preventDefault(); save()">
            <label class="tp-namebox" [class.invalid]="!!errors()['name']"><input class="tp-name" aria-label="Name" placeholder="Name it" maxlength="120" [value]="t.name" #n (input)="set({ name: n.value })" /><crm-i m="edit" [s]="16" /></label>
            @if (errors()['name']; as e) {<p class="field-error" role="alert"><crm-i m="late" [s]="14" [b]="true" />{{ e }}</p>}
            <div class="tp-row">
              <span class="seg" role="radiogroup" aria-label="Who uses it">
                <button type="button" role="radio" [attr.aria-checked]="!shared()" [class.on]="!shared()" (click)="shared.set(false); set({ folder: '' })"><crm-i m="person" [s]="16" />Only me</button>
                <button type="button" role="radio" [attr.aria-checked]="shared()" [class.on]="shared()" (click)="shared.set(true); set({ folder: t.folder || folders()[0] || 'Shared' })"><crm-i m="people" [s]="16" />Everyone</button>
              </span>
              @if (shared()) {<label class="chip pickc tp-folder"><span class="meta">Folder</span><input aria-label="Folder" placeholder="Its name" list="tp-folders" maxlength="120" [value]="t.folder" #f (input)="set({ folder: f.value })" /></label><datalist id="tp-folders">@for (x of folders(); track x) {<option [value]="x"></option>}</datalist>}
            </div>
            <div class="tp-row" role="group" aria-label="Whose fields it merges">
              <span class="tp-l" aria-hidden="true">Merges from</span>
              @for (o of objects(); track o.name) {<button type="button" class="chip" [class.on]="t.object === o.name" [attr.aria-pressed]="t.object === o.name" (click)="set({ object: t.object === o.name ? '' : o.name })"><crm-tile [object]="o.name" size="xs" />{{ o.label }}</button>}
              <button type="button" class="tp-none" [class.on]="!t.object" [attr.aria-pressed]="!t.object" (click)="set({ object: '' })">No merge fields</button><crm-info [text]="noMergeWhy" />
            </div>
            @if (usedBy().length) {<p class="tp-used"><span class="meta">Sent by</span>@for (s of usedBy(); track s.id) {<a class="chip" routerLink="/sequences" [queryParams]="{ id: s.id }" [title]="'The sequence ' + s.name"><crm-i m="then" [s]="14" /><span>{{ s.name }}</span></a>}</p>}
            <div class="tp-sl"><span class="tp-l" aria-hidden="true">Subject</span><div class="tp-s" #subject role="textbox" aria-label="Subject" contenteditable="plaintext-only" data-ph="What the mail is about" [class.invalid]="!!errors()['subject']" (focus)="last = 'subject'" (keydown.enter)="$event.preventDefault()" (input)="typed()"></div></div>
            @if (errors()['subject']; as e) {<p class="field-error" role="alert"><crm-i m="late" [s]="14" [b]="true" />{{ e }}</p>}
            <div class="ml-b tp-b" #body role="textbox" aria-multiline="true" aria-label="Words" contenteditable="plaintext-only" data-ph="Write it once" [class.invalid]="!!errors()['body']" (focus)="last = 'body'" (input)="typed()"></div>
            @if (errors()['body'] || errors()['']; as e) {<p class="field-error" role="alert"><crm-i m="late" [s]="14" [b]="true" />{{ e }}</p>}
            <p class="meta tp-plain">A link pasted in is a link in the mail. Files are added when the mail is written.</p>
            @if (t.object) {
              <div class="tp-ins" role="group" aria-label="Put in a merge field"><span class="tp-strip">
                @for (f of fields().slice(0, 6); track f.name) {<button type="button" class="mf fill" (pointerdown)="$event.preventDefault()" (click)="insert(f.name)">{{ f.label }}</button>}
                @if (fields().length > 6) {<label class="chip pickc"><select aria-label="More merge fields" #more (change)="insert(more.value); more.value = ''"><option value="">More</option>@for (f of fields().slice(6); track f.name) {<option [value]="f.name">{{ f.label }}</option>}</select><crm-i m="opens" [s]="12" [b]="true" /></label>}
              </span></div>
            }
            <div class="tp-foot">
              @if (t.id && (t.is_mine || api.admin())) {<button type="button" class="btn quiet sm" (click)="removing.set(true)"><crm-i m="delete" [s]="16" />Delete</button>}
              <span class="grow"></span>
              <button type="button" class="btn quiet" (click)="close()">Close</button>
              <button class="btn" [class.primary]="dirty()" [disabled]="busy() || !dirty()">{{ t.id ? 'Save' : 'Save template' }}</button>
            </div>
          </form>
          <section class="card tp-prev" [class.away]="!previewing()" aria-label="Preview">
            <div class="tp-as">
              @if (t.object && records().length) {
                <span class="meta">As</span>
                <label class="chip pickc"><crm-tile [object]="t.object" size="xs" /><select aria-label="Preview as" #pa (change)="record.set(+pa.value)">@for (r of records(); track r['id']) {<option [value]="r['id']" [selected]="r['id'] === record()">{{ r['name'] }}</option>}</select><crm-i m="opens" [s]="12" [b]="true" /></label>
              } @else if (t.object) {
                <span class="meta">No {{ noun(t.object) }} to try it on yet</span>
              } @else {
                <span class="meta">As it is written</span>
              }
              @if (gaps()) {<span class="tp-gaps" [title]="'This record has nothing for ' + gaps() + ' of its merge fields'"><span class="mf">{{ gaps() }} empty</span></span>}
            </div>
            <div class="tp-mail">
              <dl class="tp-hd"><dt>From</dt><dd>{{ api.me()?.name }}</dd><dt>To</dt><dd>{{ to() || '—' }}</dd></dl>
              <p class="tp-ms" #psubject></p><div class="tp-mb" #pbody></div>
            </div>
          </section>
        }
      </div>
    }
    <crm-dialog [open]="removing()" (closed)="removing.set(false)">
      <h2 head>Delete {{ quote(editing()?.name ?? '') }}?</h2>
      <div class="dialog-body"><p>Mail already sent from it stays as it is.</p></div>
      <footer class="dialog-foot"><button type="button" class="btn quiet" (click)="removing.set(false)">Cancel</button><button type="button" class="btn primary" (click)="remove()">Delete</button></footer>
    </crm-dialog>
  `,
})
export class Templates {
  /** What No merge fields means: said behind its (i), since its name alone was not enough. */
  protected readonly noMergeWhy = t('templates.no_merge_why', 'The same words for everyone: no name or company is filled in. It can then be used from any record, and in any sequence.');
  protected readonly api = inject(Api);
  protected readonly mail = inject(MailApi);
  private readonly toasts = inject(Toasts);
  private readonly router = inject(Router);
  private readonly route = inject(ActivatedRoute);
  private readonly subjectEl = viewChild<ElementRef<HTMLElement>>('subject');
  private readonly bodyEl = viewChild<ElementRef<HTMLElement>>('body');
  private readonly psubject = viewChild<ElementRef<HTMLElement>>('psubject');
  private readonly pbody = viewChild<ElementRef<HTMLElement>>('pbody');
  protected readonly quote = quote;

  protected readonly list = signal<Template[] | undefined>(undefined);
  protected readonly failed = signal('');
  protected readonly editing = signal<Editing | undefined>(undefined);
  private readonly saved = signal('');
  protected readonly shared = signal(false);
  protected readonly previewing = signal(false);
  protected readonly removing = signal(false);
  protected readonly busy = signal(false);
  protected readonly errors = signal<Record<string, string>>({});
  private readonly sequences = signal<Sequence[]>([]);
  protected readonly records = signal<Rec[]>([]);
  protected readonly record = signal(0);
  /** How many merge fields the record previewed has nothing for. */
  protected readonly gaps = signal(0);
  protected last: 'subject' | 'body' = 'body';
  private drawn = 0;

  protected readonly objects = computed(() => objects.flatMap(n => this.api.object(n) ?? []));
  /** Whose fields the template being written merges: its records are read once, not at every key. */
  private readonly of = computed(() => this.editing()?.object);
  protected readonly folders = computed(() => [...new Set((this.list() ?? []).map(t => t.folder).filter(Boolean))]);
  /** The person's own first, then each shared folder, then the ones the CRM came with, which are in no folder and nobody's. */
  protected readonly standard = '\u0000';
  protected readonly groups = computed(() => ['', ...this.folders(), this.standard].map(folder => ({ folder, templates: this.list()!.filter(t => (t.folder || (t.is_mine ? '' : this.standard)) === folder) })).filter(g => g.templates.length));
  protected readonly dirty = computed(() => !!this.editing() && JSON.stringify(this.editing()) !== this.saved());
  protected readonly fields = computed(() => {
    const o = this.api.object(this.editing()?.object ?? '');
    const all = (o?.fields ?? []).filter(f => !o!.hidden.includes(f.name) && !['long_text', 'rollup'].includes(f.type) && !f.name.startsWith('is_') && !f.name.endsWith('_at'));
    return [...common.flatMap(n => all.find(f => f.name === n) ?? []), ...all.filter(f => !common.includes(f.name))];
  });
  /** Who the preview's mail goes to: the record it is filled from. */
  protected readonly to = computed(() => this.records().find(r => r['id'] === this.record())?.['name'] as string | undefined);
  protected readonly usedBy = computed(() => this.sequences().filter(s => s.steps.some(x => x.email_template_id === this.editing()?.id)));

  constructor() {
    this.load().then(() => {
      const id = +(this.route.snapshot.queryParamMap.get('id') ?? 0), t = this.list()?.find(x => x.id === id);
      if (t) this.open(t);
      else if (this.route.snapshot.queryParamMap.has('new')) this.start();
      else if (this.list()?.length && matchMedia('(min-width: 640px)').matches) this.open(this.groups()[0].templates[0]);
    });
    this.mail.sequences().then(s => this.sequences.set(s), () => undefined);
    // The boxes are drawn when a template is opened; typing never redraws them, so the caret stays.
    effect(() => {
      const t = this.editing(), subject = this.subjectEl()?.nativeElement, body = this.bodyEl()?.nativeElement;
      if (!t || !subject || !body) return;
      untracked(() => {
        if (this.drawn === (t.id ?? -1) && subject.childNodes.length + body.childNodes.length) return;
        this.drawn = t.id ?? -1;
        putWords(subject, t.subject, this.chip);
        putWords(body, t.body, this.chip);
      });
    });
    // The records a template of this object can be tried on.
    effect(() => {
      const object = this.of();
      untracked(async () => {
        const got = object && this.api.object(object) ? (await this.api.list(object, { limit: 6, fields: ['name'] }).catch(() => ({ records: [] }))).records : [];
        this.records.set(got);
        this.record.set(got[0]?.['id'] ?? 0);
      });
    });
    // The preview follows every change, a moment after it.
    effect(onCleanup => {
      const t = this.editing(), record = this.record(), subject = this.psubject()?.nativeElement, body = this.pbody()?.nativeElement;
      if (!t || !subject || !body) return;
      const wait = setTimeout(async () => {
        const d = record ? await this.mail.draft({ record_id: record, subject: t.subject, body: t.body }).catch(() => undefined) : undefined;
        const gap = (token: string) => ({ label: this.mail.fieldLabel(token), title: 'This record has nothing for it' });
        putWords(subject, d?.subject ?? t.subject, record ? gap : this.chip);
        putWords(body, d?.body ?? t.body, record ? gap : this.chip);
        this.gaps.set(d?.unfilled.length ?? 0);
      }, 250);
      onCleanup(() => clearTimeout(wait));
    });
  }

  private readonly chip = (token: string) => ({ label: this.mail.fieldLabel(token), title: 'Filled from the record when it is sent', fill: true });
  protected noun(object: string) { return (this.api.object(object)?.label ?? object).toLowerCase(); }

  protected async load() {
    this.failed.set('');
    try {
      this.list.set(await this.mail.templates());
    } catch (e) {
      this.failed.set(refusal(e).lines[0].text);
    }
  }

  protected open(t: Template) { this.edit({ ...t }); }
  protected start() { this.edit({ name: '', folder: '', object: 'contact', subject: '', body: '' }); }
  private edit(t: Editing) {
    this.drawn = NaN;
    this.errors.set({});
    this.previewing.set(false);
    this.shared.set(!!t.folder);
    this.saved.set(JSON.stringify(t));
    this.editing.set(t);
    this.router.navigate([], { queryParams: t.id ? { id: t.id } : {}, replaceUrl: true });
  }
  protected close() {
    this.editing.set(undefined);
    this.router.navigate([], { queryParams: {}, replaceUrl: true });
  }
  protected set(change: Partial<Editing>) {
    this.errors.set({});
    this.editing.update(t => ({ ...t!, ...change }));
  }
  protected typed() { this.set({ subject: readWords(this.subjectEl()!.nativeElement), body: readWords(this.bodyEl()!.nativeElement) }); }
  /** A merge field goes in where the caret last stood, in the subject or the words. */
  protected insert(field: string) {
    if (!field) return;
    const token = this.mail.token(this.editing()!.object, field), box = (this.last === 'subject' ? this.subjectEl() : this.bodyEl())!.nativeElement;
    insertField(box, token, this.chip(token));
    this.typed();
  }

  protected async save() {
    const t = this.editing()!;
    if (this.busy()) return;
    this.busy.set(true);
    try {
      const made = await this.mail.saveTemplate({ ...t, folder: this.shared() ? t.folder.trim() : '' });
      await this.load();
      const now = this.list()!.find(x => x.id === made.id);
      if (now) { this.saved.set(JSON.stringify(now)); this.drawn = now.id; this.editing.set({ ...now }); this.router.navigate([], { queryParams: { id: now.id }, replaceUrl: true }); }
      this.toasts.show('Saved');
    } catch (e) {
      const errors: Record<string, string> = {};
      for (const line of refusal(e).lines) {
        const key = ['name', 'subject', 'body'].includes(line.field) ? line.field : '';
        errors[key] = errors[key] ? `${errors[key]} ${line.text}` : line.text;
      }
      this.errors.set(errors);
    } finally {
      this.busy.set(false);
    }
  }

  protected async remove() {
    this.removing.set(false);
    try {
      await this.mail.removeTemplate(this.editing()!.id!);
      this.close();
      await this.load();
    } catch (e) {
      this.toasts.show(refusal(e).lines.map(l => l.text).join(' '));
    }
  }
}
