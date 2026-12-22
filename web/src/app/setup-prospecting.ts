import { Component, ViewEncapsulation, computed, inject, signal } from '@angular/core';
import { RouterLink } from '@angular/router';
import { Api, refusal } from './base/api';
import { dayIn } from './base/format';
import { Agent, Glyph, Info } from './base/marks/marks';
import { State } from './base/marks/state';
import { t } from './base/i18n';
import { Playbook, Playbooks, ProspectingApi } from './prospecting-api';
import { Toasts } from './ui';

type Part = 'sells' | 'buyers' | 'problems' | 'proof' | 'tone' | 'never';
/** The playbook's parts, each with what it asks and an example of an answer. */
const parts: { key: Part; label: () => string; hint: () => string }[] = [
  { key: 'sells', label: () => t('playbook.sells', 'What you sell'), hint: () => t('playbook.sells_hint', 'Walk-in coolers and freezers, installed and serviced.') },
  { key: 'buyers', label: () => t('playbook.buyers', 'Who you sell to'), hint: () => t('playbook.buyers_hint', 'Independent restaurants and grocers; owners and kitchen managers.') },
  { key: 'problems', label: () => t('playbook.problems', 'The problems you solve'), hint: () => t('playbook.problems_hint', 'Food lost when a cooler fails; energy bills from old units.') },
  { key: 'proof', label: () => t('playbook.proof', 'Proof points'), hint: () => t('playbook.proof_hint', 'Installed in 140 kitchens since 2015. Named customers who agreed to be named.') },
  { key: 'tone', label: () => t('playbook.tone', 'Tone'), hint: () => t('playbook.tone_hint', 'Plain and friendly, like a neighbour in the trade. No jargon.') },
  { key: 'never', label: () => t('playbook.never', 'Never say'), hint: () => t('playbook.never_hint', 'Prices, delivery dates, competitors by name.') },
];
const blank: Playbook = { sells: '', buyers: '', problems: '', proof: '', tone: '', never: '', sources: [] };

/**
 * Setup's Prospecting: the playbook every rep's agent writes from. An Admin writes it here, in
 * use when saved; or an agent drafts it from the company's own site and the CRM's won deals,
 * and it waits here, with the pages it read, until an Admin approves it.
 */
@Component({
  selector: 'app-setup-prospecting',
  styleUrls: ['./base/agent/agent.css'],
  encapsulation: ViewEncapsulation.None,
  imports: [Agent, Glyph, Info, RouterLink, State],
  styles: `
.pb-waits{display:grid;gap:10px;margin-block-end:var(--space-4);padding:var(--space-4) var(--pad);border-radius:var(--radius-l);background:var(--warn-wash)}
.pb-waits p{display:flex;flex-wrap:wrap;align-items:center;gap:8px;margin:0}
.pb-waits .grow{flex:1}
.pb-pages{display:flex;flex-wrap:wrap;gap:6px;margin:0;padding:0;list-style:none}
.pb-pages a{display:inline-flex;align-items:center;gap:6px;max-width:100%;min-height:32px;padding:0 12px;border-radius:var(--radius-full);background:var(--surface);color:var(--ink);font-size:var(--m);text-decoration:none;overflow:hidden;text-overflow:ellipsis;white-space:nowrap}
.pb-form{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:var(--space-4) var(--space-5);padding:var(--space-5) var(--pad)}
.pb-form textarea{width:100%;min-height:96px;resize:vertical;line-height:1.5}
.pb-form .field-error{margin:0}
.pb-acts{display:flex;flex-wrap:wrap;align-items:center;gap:10px;grid-column:1/-1}
.pb-acts .grow{flex:1}
.pb-use{display:flex;flex-wrap:wrap;align-items:center;gap:8px 12px;margin-block-start:var(--space-4);color:var(--ink-soft)}
@media (max-width:639.98px){
  .pb-form{grid-template-columns:minmax(0,1fr);padding:var(--space-4)}
  .pb-acts .btn{flex:1;min-height:var(--tap)}
  .pb-acts .grow{display:none}
  .pb-pages a{min-height:44px}
}`,
  template: `
    <header class="su-head"><h1>{{ t('setup.page.prospecting', 'Prospecting') }}</h1>
      <crm-info [text]="t('playbook.info', 'The playbook every rep’s AI agent writes its outreach from. Agents leave drafts on each rep’s Prospecting page, and nothing is sent until the rep sends it.')" />
      <button type="button" class="btn quiet" (click)="copy()"><crm-i m="agent" [s]="18" />{{ t('playbook.agent', 'Have your agent draft it') }}</button>
    </header>
    @if (failed(); as said) {
      <div class="card"><crm-state m="failed" tone="bad" [line]="said"><button type="button" class="btn" (click)="load()"><crm-i m="refresh" [s]="18" />{{ t('common.try_again', 'Try again') }}</button></crm-state></div>
    } @else if (!books()) {
      <div class="card pb-form" role="status" [attr.aria-label]="t('common.loading', 'Loading')">@for (w of [1, 2, 3, 4]; track w) {<span class="skel" style="height:96px"></span>}</div>
    } @else {
      @if (books()!.waiting; as w) {
        <section class="pb-waits" [attr.aria-label]="t('playbook.waits', 'A draft waits for you')">
          <p><crm-agent /><b>{{ t('playbook.drafted', 'Your agent drafted this playbook') }}</b><span class="meta">{{ dayIn(w.written_at!) }}</span></p>
          <p class="meta">{{ t('playbook.drafted_how', 'Read it below and change what isn’t right. Agents write from it once you approve it.') }}</p>
          @if (w.sources.length) {<ul class="pb-pages" [attr.aria-label]="t('prospect.pages', 'Pages read')">@for (s of w.sources; track s) {<li><a [href]="s" target="_blank" rel="noopener noreferrer"><crm-i m="out" [s]="14" />{{ s }}</a></li>}</ul>}
        </section>
      }
      <form class="card pb-form" [attr.aria-label]="t('playbook.title', 'Playbook')" (submit)="$event.preventDefault(); save()">
        @for (p of parts; track p.key) {
          <div class="field">
            <label class="field-label" [for]="'pb-' + p.key">{{ p.label() }}</label>
            <textarea [id]="'pb-' + p.key" rows="3" maxlength="2000" [placeholder]="p.hint()" [value]="draft()[p.key]" [class.invalid]="!!said()[p.key]" (input)="set(p.key, $any($event.target).value)"></textarea>
            @if (said()[p.key]; as e) {<p class="field-error" role="alert"><crm-i m="late" [s]="14" [b]="true" />{{ e }}</p>}
          </div>
        }
        <div class="pb-acts">
          @if (said()['']; as e) {<p class="form-error" role="alert"><crm-i m="late" [s]="16" />{{ e }}</p>}
          @if (books()!.in_use; as u) {<span class="meta">{{ t('playbook.in_use', 'In use since {day}', { day: dayIn(u.approved_at!) }) }}</span>}
          <span class="grow"></span>
          @if (books()!.waiting) {
            <button type="button" class="btn" [disabled]="busy()" (click)="decide(false)">{{ t('prospect.discard', 'Discard') }}</button>
            <button type="submit" class="btn primary" [disabled]="busy()"><crm-i m="done" [s]="18" />{{ t('playbook.approve', 'Approve') }}</button>
          } @else {
            <button type="submit" class="btn" [class.primary]="changed()" [disabled]="busy() || !changed()">{{ t('common.save', 'Save') }}</button>
          }
        </div>
      </form>
      <p class="pb-use"><crm-i m="people" [s]="16" />{{ t('playbook.reps', 'Each rep starts their agent from their own Prospecting page.') }}<a class="btn sm quiet" routerLink="/prospecting">{{ t('playbook.open_prospecting', 'Open Prospecting') }}</a></p>
    }
  `,
})
export class SetupProspecting {
  private readonly api = inject(Api);
  private readonly calls = inject(ProspectingApi);
  private readonly toasts = inject(Toasts);
  protected readonly t = t;
  protected readonly dayIn = dayIn;
  protected readonly parts = parts;
  protected readonly books = signal<Playbooks | undefined>(undefined);
  protected readonly failed = signal('');
  protected readonly draft = signal<Playbook>(blank);
  protected readonly said = signal<Record<string, string>>({});
  protected readonly busy = signal(false);
  /** What is written here differs from what is in use, or waits. */
  private readonly from = computed(() => this.books()?.waiting ?? this.books()?.in_use ?? blank);
  protected readonly changed = computed(() => parts.some(p => this.draft()[p.key] !== this.from()[p.key]));

  constructor() {
    if (this.api.browser) this.load();
  }

  protected async load() {
    try {
      this.shown(await this.calls.playbook());
      this.failed.set('');
    } catch (e) {
      this.failed.set(refusal(e).lines[0].text);
    }
  }

  private shown(b: Playbooks) {
    this.books.set(b);
    this.draft.set({ ...(b.waiting ?? b.in_use ?? blank) });
    this.said.set({});
  }

  protected set(key: Part, value: string) { this.draft.update(d => ({ ...d, [key]: value })); }

  /** Saved here it is in use at once, taking the place of a draft that waited; a draft approved as it was keeps whose it was. */
  protected async save() {
    this.busy.set(true);
    try {
      const unchanged = !!this.books()!.waiting && !this.changed();
      this.shown(unchanged ? await this.calls.decide(true) : await this.calls.savePlaybook(this.draft()));
      this.toasts.show(unchanged ? t('playbook.approved', 'Approved: every agent writes from it now') : t('playbook.saved', 'Saved: every agent writes from it now'));
    } catch (e) {
      this.said.set(Object.fromEntries(refusal(e).lines.map(l => [l.field, l.text])));
    } finally {
      this.busy.set(false);
    }
  }

  protected async decide(approve: boolean) {
    this.busy.set(true);
    try {
      this.shown(await this.calls.decide(approve));
      this.toasts.show(t('prospect.discarded', 'Discarded'));
    } catch (e) {
      this.said.set({ '': refusal(e).lines[0].text });
    } finally {
      this.busy.set(false);
    }
  }

  protected copy() {
    const crm = location.origin;
    navigator.clipboard.writeText(t('agent.line.playbook', 'Use the skill at {skill} to draft our prospecting playbook from our website and our won deals in the CRM at {crm}, for me to approve.', { skill: `${crm}/skills/crm-prospecting`, crm }))
      .then(() => this.toasts.show(t('agent.copied', 'Copied. Paste it into your AI agent.')));
  }
}
