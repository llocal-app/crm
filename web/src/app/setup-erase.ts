import { Component, computed, effect, inject, input, signal, untracked } from '@angular/core';
import { Router, RouterLink } from '@angular/router';
import { Api, Rec, refusal } from './base/api';
import { plural } from './base/format';
import { Face, Glyph, Info, Meaning, Tile } from './base/marks/marks';
import { State } from './base/marks/state';
import { SetupApi } from './base/setup/api';
import { t } from './base/i18n';

/** What an erase takes or leaves, one kind a line: its glyph, its count in words, and why, behind an (i). */
interface Kind { key: string; glyph: Meaning; said: (n: number) => string; why?: string }

const goes: Kind[] = [
  { key: 'records', glyph: 'person', said: n => (n > 1 ? 'The contact, and the lead they were' : 'Their record, with its fields') },
  { key: 'addresses', glyph: 'mail', said: n => plural(n, 'email address', 'email addresses') },
  { key: 'email', glyph: 'mail', said: n => t('erase.emails', '{n, plural, one {# email} other {# emails}}', { n }), why: 'Mail between them and the company only: mail someone else outside is on stays.' },
  { key: 'call', glyph: 'call', said: n => t('erase.calls', '{n, plural, one {# call} other {# calls}}', { n }) },
  { key: 'meeting', glyph: 'calendar', said: n => t('erase.meetings', '{n, plural, one {# meeting} other {# meetings}}', { n }) },
  { key: 'other', glyph: 'reply', said: n => t('erase.other_messages', '{n, plural, one {# other message} other {# other messages}}', { n }), why: 'Chats, texts and notes they are on with nobody else from outside.' },
  { key: 'files', glyph: 'attach', said: n => plural(n, 'file', 'files') },
  { key: 'history', glyph: 'history', said: n => plural(n, 'change in their history', 'changes in their history') },
  { key: 'campaigns', glyph: 'campaign', said: n => plural(n, 'campaign membership', 'campaign memberships') },
  { key: 'roles', glyph: 'opp', said: n => t('erase.contact_roles', '{n, plural, one {# contact role on a deal} other {# contact roles on deals}}', { n }) },
  { key: 'forms', glyph: 'web', said: n => plural(n, 'form they sent', 'forms they sent') },
];
const stays: Kind[] = [
  { key: 'messages', glyph: 'reply', said: n => plural(n, 'message someone else outside is on', 'messages someone else outside is on'), why: 'It is that person’s too: it stays, without them on it.' },
  { key: 'cases', glyph: 'case', said: n => plural(n, 'case they raised', 'cases they raised'), why: 'The company’s record of the work: it stays, with nobody named as its customer.' },
  { key: 'deals', glyph: 'opp', said: n => plural(n, 'deal they had a part in', 'deals they had a part in'), why: 'The deal is the company’s: only their part in it goes.' },
];

/**
 * Erasing a person for a privacy request, an Admin's alone: find them; see who they are, what
 * goes for good and what stays and why, counted; type their name to confirm, and the one filled
 * button says whom it erases; then the result, with where its one remaining line is kept.
 */
@Component({
  selector: 'app-setup-erase',
  imports: [Face, Glyph, Info, RouterLink, State, Tile],
  styles: `
.er{display:grid;grid-template-columns:minmax(0,1fr);gap:var(--space-4);max-width:880px}
.er-who{display:flex;align-items:center;gap:14px;padding:var(--space-5) var(--pad)}
.er-who b{display:block;font-size:var(--h3,18px)}
.er-who>div{min-width:0}.er-who .meta{overflow-wrap:anywhere}.er-who .btn{flex:none}
.er-two{display:grid;grid-template-columns:1fr 1fr;gap:var(--space-4)}
.er-l{padding:var(--space-4) var(--pad)}
.er-l h2{display:flex;align-items:center;gap:8px;margin:0 0 6px;font-size:var(--b)}
.er-l ul{margin:0;padding:0;list-style:none}
.er-l li{display:flex;align-items:center;gap:10px;min-height:40px;border-top:1px solid var(--rule)}
.er-l li:first-child{border-top:0}
.er-l li b{min-width:2ch;font-variant-numeric:tabular-nums}
.er-l li span{flex:1}
.er-goes h2 .i{color:var(--ink)}.er-stays h2 .i{color:var(--good)}
.er-l li.zero{color:var(--ink-mute)}
.er-ok{display:grid;gap:var(--space-3);padding:var(--space-5) var(--pad)}
.er-ok .row{display:flex;flex-wrap:wrap;align-items:center;justify-content:flex-end;gap:var(--space-2)}
.er-ok input{width:100%}
.er-find{display:grid;grid-template-columns:minmax(0,1fr);gap:var(--space-3);padding:var(--space-5) var(--pad)}
.er-find ul{margin:0;padding:0;list-style:none}
.er-find li a{display:flex;align-items:center;gap:10px;min-width:0;min-height:48px;padding:0 8px;border-radius:10px;color:var(--ink)}
.er-find li a>span:not(.meta){flex:none}
.er-find li .meta{min-width:0;overflow:hidden;text-overflow:ellipsis;white-space:nowrap}
.er-find li a:hover{background:var(--wash)}
.er-find li .meta{margin-inline-start:auto}
.er-find,.er{min-width:0}
@media (max-width:639.98px){.er-two{grid-template-columns:1fr}}
`,
  template: `
    <header class="su-head"><h1>Erase a person</h1><crm-info text="For a privacy request. An erase is for good: the Recycle Bin cannot bring anything back. What colleagues wrote on other records stays as they wrote it." /></header>
    <div class="er">
      @if (done(); as d) {
        <crm-state m="done" [line]="d.finished ? d.name + ' is erased.' : d.name + ' is being erased. The rest finishes by itself in a few minutes.'">
          <div class="state-a"><a class="btn" routerLink="/setup/audit">See it in the audit trail</a><button type="button" class="btn" (click)="reset()">Erase someone else</button></div>
        </crm-state>
      } @else if (!object() || !id()) {
        <section class="card er-find" aria-label="Find the person">
          <div class="field"><label for="er-q">Who asked to be erased</label><input id="er-q" type="search" placeholder="A lead or contact’s name or email" autocomplete="off" (input)="look($any($event.target).value)" /></div>
          @if (found(); as f) {
            <ul>
              @for (p of f; track p['id']) {<li><a [routerLink]="[]" [queryParams]="{ object: p['_object'], id: p['id'] }"><crm-face [name]="p['name']" /><span>{{ p['name'] }}</span><span class="meta">{{ p['email'] }}</span><crm-tile [object]="p['_object']" size="xs" /></a></li>}
              @empty {<li class="meta">Nobody by that name or address.</li>}
            </ul>
          }
        </section>
      } @else if (failed(); as f) {
        <crm-state m="failed" tone="bad" [line]="f"><button type="button" class="btn" (click)="reset()">Find someone else</button></crm-state>
      } @else if (about(); as a) {
        <section class="card er-who" aria-label="Who">
          <crm-face [name]="a.person['name']" size="lg" />
          <div><b>{{ a.person['name'] }}</b><span class="meta">{{ whoLine() }}</span></div>
          <span class="grow"></span><a class="btn quiet sm" [routerLink]="['/o', object(), id()]">Open</a>
        </section>
        <div class="er-two">
          <section class="card er-l er-goes" aria-labelledby="er-goes"><h2 id="er-goes"><crm-i m="delete" [s]="18" />Goes for good</h2>
            <ul>@for (k of goes; track k.key) {<li [class.zero]="!gone(a)[k.key]"><crm-i [m]="k.glyph" [s]="16" /><span>{{ k.said(gone(a)[k.key]) }}</span>@if (k.why) {<crm-info [text]="k.why" />}</li>}</ul>
          </section>
          <section class="card er-l er-stays" aria-labelledby="er-stays"><h2 id="er-stays"><crm-i m="done" [s]="18" />Stays</h2>
            <ul>
              @for (k of listed(stays, a.stays); track k.key) {<li><crm-i [m]="k.glyph" [s]="16" /><span>{{ k.said(a.stays[k.key]) }}</span>@if (k.why) {<crm-info [text]="k.why" />}</li>}
              <li><crm-i m="history" [s]="16" /><span>One line in the audit trail that names nobody</span><crm-info text="That an erase was done, by whom and when: the proof the request was answered." /></li>
            </ul>
          </section>
        </div>
        <form class="card er-ok" (submit)="$event.preventDefault(); erase()">
          <div class="field"><label for="er-n">Type {{ a.person['name'] }} to confirm</label><input id="er-n" autocomplete="off" [value]="typed()" (input)="typed.set($any($event.target).value)" /></div>
          @if (problem()) {<p class="form-error" role="alert"><crm-i m="late" [s]="16" />{{ problem() }}</p>}
          <div class="row"><button type="button" class="btn" (click)="reset()">Cancel</button><button class="btn ink" [disabled]="!named() || busy()">{{ 'Erase ' + a.person['name'] }}</button></div>
        </form>
      } @else {
        <section class="card er-who" role="status" aria-label="Loading"><span class="skel sq lg"></span><span class="skel" style="width:40%"></span></section>
      }
    </div>
  `,
})
export class SetupErase {
  readonly object = input<string>();
  readonly id = input<string>();
  private readonly api = inject(Api);
  private readonly setup = inject(SetupApi);
  private readonly router = inject(Router);
  protected readonly goes = goes;
  protected readonly stays = stays;
  protected readonly about = signal<{ person: Rec; goes: Record<string, number>; stays: Record<string, number>; kinds: Record<string, number> } | undefined>(undefined);
  protected readonly failed = signal('');
  protected readonly found = signal<Rec[] | undefined>(undefined);
  protected readonly typed = signal('');
  protected readonly problem = signal('');
  protected readonly busy = signal(false);
  protected readonly done = signal<{ name: string; finished: boolean } | undefined>(undefined);
  protected readonly named = computed(() => this.typed().trim().toLowerCase() === String(this.about()?.person['name'] ?? '').trim().toLowerCase());
  protected readonly whoLine = computed(() => {
    const p = this.about()!.person;
    return [this.api.object(this.object()!)?.label, p['title'], p['account_id.name'] ?? p['company'], p['email']].filter(Boolean).join(' · ');
  });
  private looking = 0;

  constructor() {
    effect(() => {
      const object = this.object(), id = this.id();
      untracked(async () => {
        this.about.set(undefined); this.failed.set(''); this.typed.set(''); this.problem.set('');
        if (!object || !id) return;
        try {
          this.about.set(await this.setup.erasing(object, +id));
        } catch (e) {
          this.failed.set(refusal(e).lines[0].text);
        }
      });
    });
  }

  /** What goes, every kind counted, nothing left unsaid: messages by their kind, mail, calls and meetings apart. */
  protected gone(a: { goes: Record<string, number>; kinds: Record<string, number> }): Record<string, number> {
    const { email = 0, call = 0, meeting = 0 } = a.kinds;
    return { ...a.goes, email, call, meeting, other: a.goes['messages'] - email - call - meeting };
  }
  /** What an erase would touch, of one side, with nothing of a kind left out. */
  protected listed(kinds: Kind[], counts: Record<string, number>) { return kinds.filter(k => counts[k.key]); }

  protected async look(q: string) {
    const mine = ++this.looking;
    if (q.trim().length < 2) return this.found.set(undefined);
    const [contacts, leads] = await Promise.all(['contact', 'lead'].map(o => this.api.list(o, { q, fields: ['name', 'email'], limit: 8 }).then(p => p.records.map(r => ({ ...r, _object: o })))));
    if (mine === this.looking) this.found.set([...contacts, ...leads]);
  }

  protected async erase() {
    if (!this.named()) return;
    const name = String(this.about()!.person['name']);
    this.busy.set(true);
    this.problem.set('');
    try {
      const got = await this.setup.erase(this.object()!, +this.id()!);
      this.api.forget(+this.id()!);
      this.done.set({ name, finished: got.done });
    } catch (e) {
      this.problem.set(refusal(e).lines.map(l => l.text).join(' '));
    } finally {
      this.busy.set(false);
    }
  }

  protected reset() {
    this.done.set(undefined);
    this.found.set(undefined);
    this.router.navigate(['/setup/erase']);
  }
}
