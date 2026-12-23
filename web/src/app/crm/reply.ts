import { ChangeDetectorRef, Component, ElementRef, afterRenderEffect, computed, effect, inject, input, output, signal, untracked, viewChild } from '@angular/core';
import { RouterLink } from '@angular/router';
import { Api, Rec, refusal } from '../base/api';
import { Doc, blank, fromText, plain } from '../base/editor/doc';
import { Editor } from '../base/editor/editor';
import { Names } from '../base/editor/names';
import { FileInfo, RecordApi } from '../base/record/api';
import { Toasts } from '../ui';
import { t } from '../base/i18n';
import { first, since } from '../base/format';
import { Add, Face, FileMark, Glyph, Info, Key, Status, Was } from '../base/marks/marks';
import { Pop } from '../base/marks/pop';
import { SavedReply, sets, shared } from './saved';
import { Applied, Links, Macro, Support, practice } from './support';

type Kind = 'reply' | 'note';
interface Draft { kind: Kind; body: string; note?: Doc; cc: string[]; status: string; macro?: { id: number; name: string; applied: Applied }; files: { id: number; name: string }[]; linked?: Linked[] }
/** An article put in as its link: its title, which the reply shows linked; its path goes with it only when sent. */
interface Linked { title: string; url: string }
const address = /^[^\s@,;]+@[^\s@,;]+\.[^\s@,;]+$/;

/**
 * The reply dock at a case's foot. Reply or Note, To and Cc, the text, a saved reply dropped in
 * from its bookmark with what it will set shown before it does, an article found and put in,
 * files, then the status to submit as, each a press away, and Send, which goes on to the next
 * case of the view the agent came from. Where the dock is narrow, and on a phone, the status
 * is Send's second half, which opens the others. What is typed is kept on this device until
 * it is sent. A note is another thing at a glance: the dock turns
 * to the dashed amber paper notes are on.
 *
 *   <app-reply [kase]="rec" [links]="links" [onward]="!!next" (sent)="sent($event)" />
 */
@Component({
  selector: 'app-reply',
  imports: [Add, Editor, Face, FileMark, Glyph, Info, Key, Pop, RouterLink, SavedReply, Status, Was],
  host: { '[class.dk-note]': 'kind() === "note"' },
  template: `
    @if (over(); as o) {
      <section class="dk done" aria-label="Reply">
        @if (o.into) {<app-i m="merge" [s]="18" /><span class="soft">{{ t('case.merged_into', 'Merged into') }}</span><ng-content select="[merged]" />} @else {<app-i m="done" [s]="18" /><span class="soft">{{ o.closed ? t('case.closed_at', 'Closed {when}', { when: o.since }) : t('case.solved_at', 'Solved {when}', { when: o.since }) }}</span>}
        <span class="grow"></span>
        @if (!o.into) {
          <!-- A new matter from a solved case is a case of its own, linked to this one as its parent. -->
          <button type="button" class="btn quiet" (click)="followUp.emit()"><app-i m="new" [s]="18" />{{ t('case.follow_up', 'Follow-up case') }}</button>
          <button type="button" class="btn" [disabled]="busy()" (click)="reopen()">Reopen</button>
        }
      </section>
    } @else {
      <section class="dk" #dk tabindex="-1" [class.open]="open()" [class.over]="dropping()" [class.hush]="quiet()" aria-label="Reply" (pointerdown)="touched()" (dragover)="drag($event)" (dragleave)="dropping.set(false)" (drop)="drop($event)">
        <div class="dk-top">
          <div class="seg dk-kind" role="radiogroup" aria-label="Reply or note">
            <button type="button" role="radio" [class.on]="kind() === 'reply'" [attr.aria-checked]="kind() === 'reply'" (click)="write('reply')"><app-i m="reply" [s]="16" />Reply</button>
            <button type="button" role="radio" [class.on]="kind() === 'note'" [attr.aria-checked]="kind() === 'note'" (click)="write('note')"><app-i m="internal" [s]="16" />Note</button>
          </div>
          @if (kind() === 'reply') {
            <div class="dk-to">
              <span class="meta">To</span>
              @if (customer(); as c) {<span class="chip" [title]="c.email"><app-face [name]="c.name" size="sm" />{{ c.name }}</span>} @else {<span class="soft">No address</span>}
              @for (a of cc(); track a) {<span class="chip">{{ a }}<button type="button" class="dk-x" [attr.aria-label]="'Remove ' + a" (click)="uncopy(a)"><app-i m="remove" [s]="12" [b]="true" /></button></span>}
              @if (copying()) {
                <input class="chip chipin" #ccin type="email" aria-label="Cc" placeholder="name@company.com" [class.invalid]="!!ccWrong()" (keydown)="ccKey($event, ccin)" (blur)="copy(ccin)" />
              } @else {
                <button type="button" class="dk-cc" (click)="copying.set(true)">Cc</button>
              }
            </div>
          } @else {
            <span class="dk-to soft"><app-i m="internal" [s]="14" />{{ passes() && mended() ? t('case.note_theirs', 'Your team and engineering see this') : t('case.note_ours', 'Only your team sees this') }}
              @if (mended()) {<button type="button" class="chip dk-eng" role="switch" [attr.aria-checked]="passes()" [class.on]="passes()" (click)="passes.set(!passes())"><app-i m="out" [s]="14" />{{ t('case.for_engineering', 'For engineering') }}</button>}
            </span>
          }
        </div>
        @if (ccWrong()) {<p class="field-error" role="alert"><app-i m="late" [s]="14" [b]="true" />{{ ccWrong() }}</p>}
        <div class="dk-w">
          @if (kind() === 'note') {
            <app-editor class="dk-ed" [value]="note()" label="Internal note" [hint]="hint()" [around]="around()" [first]="caret()" (changed)="noted($event)" (focusin)="focused.set(true)" (focusout)="blurred()" (keydown)="key($event)" />
          } @else {
            <textarea class="dk-box" #box rows="1" aria-label="Reply" [placeholder]="hint()" [value]="body()" (input)="typed(box.value)" (keydown)="key($event)" (focus)="focused.set(true)" (blur)="blurred()"></textarea>
          }
        </div>
        @if (macro(); as m) {
          <div class="dk-macro" aria-label="Saved reply in use">
            <app-i m="saved" [s]="16" /><b>{{ m.name }}</b>
            @for (c of changes(); track c.label) {
              <span class="dk-ch"><span class="meta">{{ c.label }}</span>@if (c.old) {<app-was [old]="c.old">{{ c.now }}</app-was>} @else {<b>{{ c.now }}</b>}</span>
            }
            <button type="button" class="dk-x" aria-label="Don’t apply the saved reply" title="Don’t apply" (click)="macro.set(undefined)"><app-i m="remove" [s]="12" [b]="true" /></button>
          </div>
        }
        @if (files().length) {
          <div class="dk-files" aria-label="Files to send">
            @for (f of files(); track f.id) {<span class="chip"><app-file [name]="f.name" />{{ f.name }}<button type="button" class="dk-x" [attr.aria-label]="'Don’t send ' + f.name" (click)="unfile(f.id)"><app-i m="remove" [s]="12" [b]="true" /></button></span>}
          </div>
        }
        @if (linked().length) {
          <div class="dk-files" aria-label="Articles to send">
            <span class="meta">{{ t('case.goes_with', 'Sent with it, as links:') }}</span>
            @for (l of linked(); track l.url) {<span class="chip"><app-i m="knowledge" [s]="14" /><a [href]="l.url" target="_blank" rel="noopener">{{ l.title }}</a><button type="button" class="dk-x" [attr.aria-label]="'Don’t send ' + l.title" (click)="unlink(l.url)"><app-i m="remove" [s]="12" [b]="true" /></button></span>}
          </div>
        }
        @if (wrong()) {<p class="field-error" role="alert"><app-i m="late" [s]="14" [b]="true" />{{ wrong() }}</p>}
        <div class="dk-foot">
          <div class="dk-tools">
            <button type="button" class="kd dk-tool" aria-label="Saved replies" title="Saved replies" aria-haspopup="menu" (click)="openSaved()"><app-i m="saved" [s]="18" /><span>{{ t('case.saved_replies', 'Saved replies') }}</span></button>
            <button type="button" class="kd dk-tool" aria-label="Insert an article" title="Insert an article" aria-haspopup="menu" (click)="openArticles()"><app-i m="knowledge" [s]="18" /><span>{{ t('case.articles', 'Articles') }}</span></button>
            @if (kind() === 'reply') {<button type="button" class="kd" aria-label="Attach a file" title="Attach a file" (click)="pick.click()"><app-i m="attach" [s]="18" /></button>}
          </div>
          <span class="grow"></span>
          <!-- The status it submits as: each a press away where there is room, and the chosen one on Send's second half where there is not. -->
          <div class="dk-st">
            @if (moves()) {<app-was class="dk-from" [old]="kase()['stage_id.name']" [title]="why()" />}
            <div class="dk-as" role="radiogroup" [attr.aria-label]="t('case.submit_as_menu', 'Submit as')" [title]="why()">
              @for (st of statuses(); track st.id) {
                <button type="button" role="radio" [attr.aria-checked]="picked() === st.category" [attr.aria-label]="t('case.submit_as_one', 'Submit as {status}', { status: st.name })" (click)="status.set(st.category)">@if (picked() === st.category) {<app-status [tone]="api.tone(st.id)">{{ st.name }}</app-status>} @else {{{ st.name }}}</button>
              }
            </div>
          </div>
          <div class="dk-go" [class.on]="filled()">
            <button type="button" class="btn dk-send" [class.primary]="filled()" [disabled]="busy()" [attr.aria-label]="label()" (click)="send()"><app-i class="only-phone" m="send" [s]="18" /><span>{{ label() }}</span><app-key>⌘↵</app-key></button>
            <button type="button" class="dk-asb" #asb aria-haspopup="menu" [attr.aria-label]="t('case.submit_as', 'Submit as {status}. Change', { status: chosen()?.name })" [title]="why()" (click)="asPop.toggle(asb)">@if (moves()) {<app-was [old]="kase()['stage_id.name']"><app-status [tone]="api.tone(chosen()?.id ?? 0)">{{ chosen()?.name }}</app-status></app-was>} @else {<app-status [tone]="api.tone(chosen()?.id ?? 0)">{{ chosen()?.name }}</app-status>}<app-i m="opens" [s]="12" [b]="true" /></button>
          </div>
        </div>
        <!-- Where this reply goes, exactly, for this case: by mail to an address, or only to the page the customer reads. -->
        <!-- Under Send, at its end, the other way of sending, a press away: a reply stays on this case, a note goes on to the next. -->
        @if ((kind() === 'reply' && way()) || alt()) {
          <div class="dk-under">
            @if (kind() === 'reply' && way(); as w) {
              <p class="dk-road">
                @if (w.page) {<a [href]="w.page" target="_blank" rel="noopener" [title]="t('case.their_page_open', 'Open the page the customer reads')"><app-i m="web" [s]="14" /><span>{{ w.words }}</span></a>} @else {<app-i m="mail" [s]="14" /><span [title]="w.words">{{ w.words }}</span>}
                @if (w.about) {<app-info [text]="w.about" />}
              </p>
            }
            @if (alt(); as a) {<button type="button" class="btn quiet sm dk-alt" [disabled]="busy()" (click)="send(onwards())">{{ a }}</button>}
          </div>
        }
        <input type="file" hidden multiple #pick aria-label="Files to attach" (change)="attach(pick.files); pick.value = ''" />
      </section>
      <app-pop #asPop role="menu" look="cmenu dk-asp" [label]="t('case.submit_as_menu', 'Submit as')">
        @for (st of statuses(); track st.id) {<button type="button" role="menuitem" [class.on]="picked() === st.category" (click)="status.set(st.category)"><app-status [tone]="api.tone(st.id)">{{ st.name }}</app-status></button>}
        <p class="dk-why">{{ why() }}</p>
      </app-pop>
      <app-pop #savedPop look="pop dk-pop" label="Saved replies" [fits]="true">
        @if (savedPop.open()) {
          <input class="in" type="search" autofocus aria-label="Find a saved reply" placeholder="Find a saved reply" [value]="q()" #sq (input)="q.set(sq.value)" (keydown.enter)="found()[0] && use(found()[0]); found()[0] && savedPop.close()" />
          <div class="dk-list">
            @for (m of found(); track m.id) {
              <div class="dk-row">
                <button type="button" role="menuitem" (click)="use(m)">
                  @if (m.whose === 'mine') {<app-face [name]="api.me()?.name" size="sm" />} @else if (m.whose === 'team') {<app-face [name]="teams().get(m.team_id!) ?? 'Team'" size="sm" [team]="true" />} @else {<app-i m="everyone" [s]="18" [title]="t('case.everyones', 'Everyone’s')" />}
                  <span><span class="t">{{ m.name }}</span><span class="m">@if (sets(api, m, teams()); as s) {{{ t('saved.shared_sets', '{whose} · sets {what}', { whose: shared(api, m, teams()), what: s }) }}} @else {{{ shared(api, m, teams()) }}}</span></span>
                </button>
                @if (m.whose === 'mine' || api.me()?.is_admin) {<button type="button" class="btn quiet sm icon" [attr.aria-label]="'Edit the saved reply ' + m.name" title="Edit" (click)="savedPop.close(false); editing.set(m)"><app-i m="edit" [s]="16" /></button>}
              </div>
            } @empty {
              <p class="dk-none">{{ macros() ? (q() ? 'No saved reply has these words' : 'No saved reply yet') : '' }}</p>
            }
          </div>
          <hr />
          <button type="button" class="dk-new" role="menuitem" (click)="editing.set({ text: text() })"><app-add>{{ written() ? 'Save what is written as a reply' : 'New saved reply' }}</app-add></button>
          <a class="dk-new" role="menuitem" routerLink="/saved-replies" (click)="savedPop.close(false)"><span class="grow">{{ t('case.all_saved', 'All saved replies') }}</span><app-i m="go" [s]="14" [b]="true" /></a>
          <a class="dk-new" role="menuitem" routerLink="/templates" (click)="savedPop.close(false)"><span class="grow">Email templates</span><app-i m="go" [s]="14" [b]="true" /></a>
        }
      </app-pop>
      <app-pop #articlePop look="pop dk-pop" label="Articles">
        @if (articlePop.open()) {
          <input class="in" type="search" autofocus aria-label="Find an article" placeholder="Find an article" [value]="aq()" #iq (input)="seek(iq.value)" />
          <div class="dk-list">
            @if (!aq() && articles().length) {<span class="cmenu-h">Suggested</span>}
            @for (a of articles(); track a['id']) {
              <div class="dk-row">
                <button type="button" role="menuitem" (click)="insert(a, a['visibility'] === 'public' ? 'link' : 'text')">
                  <app-i [m]="a['visibility'] === 'public' ? 'knowledge' : 'internal'" [s]="18" />
                  <span><span class="t">{{ a['title'] }}</span><span class="m">{{ a['visibility'] === 'public' ? t('case.inserts_link', '{category} · inserts its link', { category: a['category'] ?? t('case.help_center', 'Help center') }) : t('case.inserts_text', 'Internal · inserts its text') }}</span></span>
                </button>
                @if (a['visibility'] === 'public') {
                  <button type="button" class="btn quiet sm" role="menuitem" [attr.aria-label]="t('case.insert_text', 'Insert the text of {title}', { title: a['title'] })" (click)="insert(a, 'text')">{{ t('case.as_text', 'As text') }}</button>
                }
              </div>
            } @empty {
              <p class="dk-none">{{ sought() ? (aq() ? 'No article has these words' : 'Type to find an article') : '' }}</p>
            }
          </div>
        }
      </app-pop>
      @if (editing(); as e) {<app-saved-reply [macro]="e" (closed)="editing.set(undefined)" (saved)="made($event)" />}
    }
  `,
})
export class ReplyDock {
  readonly kase = input.required<Rec>();
  readonly links = input<Links>();
  /** Who a reply is to: the case's contact, or the name and address its mail came from. */
  readonly customer = input<{ name: string; email: string }>();
  /** The next case of the view the agent came from, by its number: Send goes on to it, and says so before it is pressed. */
  readonly onward = input('');
  /** An issue linked to the case is the person's to read: a note may be said on it too. */
  readonly mended = input(false);
  /** Something with a confirm of its own is open over the page: Send stands back, plain. */
  readonly quiet = input(false);
  /** Sent: the case as it is now, or none when what was sent gave it to someone else. */
  readonly sent = output<{ kase: Rec | null; stay: boolean; said: '' | Kind }>();
  /** A follow-up case is asked for, from one that is over. */
  readonly followUp = output();
  readonly typing = output<'' | Kind>();
  protected readonly api = inject(Api);
  private readonly records = inject(RecordApi);
  private readonly desk = inject(Support);
  private readonly toasts = inject(Toasts);
  private readonly names = inject(Names);
  private readonly drawn = inject(ChangeDetectorRef);
  private readonly box = viewChild<ElementRef<HTMLTextAreaElement>>('box');
  private readonly editor = viewChild(Editor);
  private readonly dk = viewChild<ElementRef<HTMLElement>>('dk');
  private readonly savedPop = viewChild<Pop>('savedPop');
  private readonly articlePop = viewChild<Pop>('articlePop');
  protected readonly sets = sets;
  protected readonly shared = shared;
  protected readonly practice = practice;
  protected readonly t = t;

  protected readonly kind = signal<Kind>('reply');
  protected readonly body = signal('');
  protected readonly note = signal<Doc | undefined>(undefined);
  protected readonly caret = signal(false);
  protected readonly passes = signal(false);
  protected readonly around = computed(() => this.records.around('case', this.kase()['id']));
  protected readonly cc = signal<string[]>([]);
  protected readonly status = signal('open');
  protected readonly macro = signal<Draft['macro']>(undefined);
  protected readonly files = signal<Draft['files']>([]);
  protected readonly linked = signal<Linked[]>([]);
  protected readonly copying = signal(false);
  protected readonly ccWrong = signal('');
  protected readonly wrong = signal('');
  protected readonly busy = signal(false);
  protected readonly focused = signal(false);
  protected readonly dropping = signal(false);
  protected readonly editing = signal<Partial<Macro> & { text?: string } | undefined>(undefined);
  protected readonly macros = signal<Macro[] | undefined>(undefined);
  protected readonly teams = signal(new Map<number, string>());
  protected readonly q = signal('');
  protected readonly aq = signal('');
  protected readonly articles = signal<Rec[]>([]);
  protected readonly sought = signal(false);
  private idle?: ReturnType<typeof setTimeout>;
  private pressed = false;
  private seeks = 0;

  private readonly key_ = computed(() => `crm.draft.${this.api.me()?.id}.case.${this.kase()['id']}`);
  private readonly category = computed(() => this.api.stage(this.kase()['stage_id'])?.category ?? '');
  /** A case that is over has no dock: one line, and Reopen. A merged one says where it went. */
  protected readonly over = computed(() => {
    const k = this.kase(), c = this.category();
    if (c !== 'solved' && c !== 'closed') return undefined;
    return { into: k['merged_into_id'] as number | null, closed: c === 'closed', since: since(k['closed_at'] ?? k['solved_at']) };
  });
  /** The statuses a case is submitted as: the first stage of each of Open, Pending, On hold and Solved. */
  protected readonly statuses = computed(() => {
    const stages = this.api.cat()?.pipelines.find(p => p.stages.some(s => s.id === this.kase()['stage_id']))?.stages ?? [];
    return ['open', 'pending', 'on_hold', 'solved'].flatMap(c => stages.filter(s => s.is_active && s.category === c).slice(0, 1));
  });
  protected readonly chosen = computed(() => this.statuses().find(s => s.category === this.picked()) ?? this.api.stage(this.kase()['stage_id']));
  /** Where a reply written now goes, in words that name it: mailed to an address and from which, or kept for the customer's page and why. */
  protected readonly way = computed(() => {
    // Who reads it starts a sentence: with no name, the words for the customer start one too.
    const l = this.links(), c = this.customer(), name = first(c?.name ?? '') || t('case.the_customer_starts', 'The customer');
    if (!l) return undefined;
    if (l.mail_system === 'standin') return { page: l.request, words: t('case.way_practice', 'Not mailed: a practice mailbox mails nobody. {name} reads it on their page', { name }), about: practice };
    if (l.mail && c?.email) return { page: '', words: t('case.way_mail', 'Mailed to {to}, from {from}', { to: c.email, from: l.mail }), about: '' };
    return c?.email
      ? { page: l.request, words: t('case.way_page', 'Not mailed: no mailbox is connected. {name} reads it on their page', { name }), about: t('case.not_mailed', 'No mailbox is connected yet, so a reply is not sent by mail. It is kept on the case and the customer reads it on their page.') }
      : { page: l.request, words: t('case.way_no_address', 'Not mailed: they have no address. {name} reads it on their page', { name }), about: t('case.no_address', 'The customer has no address, so a reply is not sent by mail. It is kept on the case and shown on their page.') };
  });
  /** The send moves the case to another status. */
  /** A note leaves a new case New unless another status is picked: only an answer opens it. */
  protected readonly moves = computed(() => this.status() !== this.category() && !(this.kind() === 'note' && this.category() === 'new' && this.status() === 'open'));
  /** The status shown chosen: none of the four while a note leaves a new case New. */
  protected readonly picked = computed(() => (this.moves() || this.kind() === 'reply' ? this.status() : this.category()));
  /** Why the status offered first is the one it is. */
  protected readonly why = computed(() => {
    const status = this.chosen()?.name ?? '', set = this.api.stage(this.macro()?.applied.values['stage_id'])?.category;
    if (set && set === this.status()) return t('case.why_saved', '{status}: the saved reply {name} sets it', { status, name: this.macro()!.name });
    if (this.kind() === 'note' && !this.moves()) return t('case.why_note', 'A note leaves the status as it is');
    if (this.category() === 'new' && this.status() === 'open') return t('case.why_new', 'Open: answering a new case takes it, and it is open from then on');
    return this.moves() ? t('case.why_picked', '{status}: you picked it', { status }) : t('case.why_stays', '{status}: the case stays as it is', { status });
  });
  /** Send is the view's filled button, unless something with a confirm of its own is open over it. */
  protected readonly filled = computed(() => !this.quiet() && !this.editing());
  protected readonly open = computed(() => this.focused() || this.written() || !!this.macro() || !!this.files().length || !!this.linked().length || this.copying());
  protected readonly hint = computed(() => (this.kind() === 'note' ? 'Write an internal note. @ names a colleague' : `Reply to ${first(this.customer()?.name ?? '') || 'the customer'}`));
  /** What is sent: the words, then each article put in as its title and path on a line of its own, which every reader shows as the title, linked. */
  private readonly words = computed(() => [this.body().trim(), this.linked().map(l => `${l.title}: ${l.url}`).join('\n')].filter(Boolean).join('\n\n'));
  private readonly noting = computed<Doc>(() => ({ type: 'doc', content: [
    ...(blank(this.note()) ? [] : this.note()!.content!),
    ...this.linked().map(l => ({ type: 'paragraph', content: [{ type: 'text', text: l.title, marks: [{ type: 'link', attrs: { href: new URL(l.url, location.href).href } }] }] })),
  ] }));
  protected readonly written = computed(() => (this.kind() === 'note' ? !blank(this.note()) : !!this.body().trim()));
  protected readonly text = computed(() => (this.kind() === 'note' ? (this.note()?.content ?? []).map(n => plain(n, a => this.names.called(a))).join('\n\n').trim() : this.body()));
  private readonly some = computed(() => this.written() || !!this.linked().length);
  /** Something to send: words, a saved reply's changes, or another status. A new case read is Open by itself: that alone is nothing to send. */
  protected readonly can = computed(() => this.some() || !!this.macro() || (this.status() !== this.category() && !(this.category() === 'new' && this.status() === 'open')));
  /** Send, or Add note; with nothing written and a status picked, Submit; and where it goes on to, which case. */
  protected readonly label = computed(() => {
    const act = this.act(), next = this.onward();
    return this.onwards() ? t('case.act_next', '{act, select, submit {Submit} note {Add note} other {Send}} and go to {next}', { act, next }) : t('case.act', '{act, select, submit {Submit} note {Add note} other {Send}}', { act });
  });
  private readonly act = computed(() => (!this.some() && this.can() ? 'submit' : this.kind() === 'note' ? 'note' : 'send'));
  /** Sent, it goes on to the view's next case: a reply does, where there is one; a note stays on the case it was written on. */
  readonly onwards = computed(() => !!this.onward() && this.act() !== 'note');
  /** The other way, a press away: staying where Send goes on, going on where a note stays. */
  protected readonly alt = computed(() => {
    const act = this.act(), next = this.onward();
    return !next ? '' : this.onwards() ? t('case.act_stay', '{act, select, submit {Submit} other {Send}} and stay', { act }) : t('case.act_next', '{act, select, submit {Submit} note {Add note} other {Send}} and go to {next}', { act, next });
  });
  /** What the saved reply in use will set when this is sent, each beside what the case has now. */
  protected readonly changes = computed(() => {
    const a = this.macro()?.applied, k = this.kase();
    if (!a) return [];
    const said = (name: string, v: unknown) => (name === 'stage_id' ? this.api.stage(v as number)?.name : this.api.field('case', name)?.values?.find(x => x.value === v)?.label) ?? String(v ?? '');
    const out = Object.entries(a.values).filter(([name, v]) => k[name] !== v).map(([name, v]) => ({ label: this.api.field('case', name)?.label ?? name, old: said(name, k[name]), now: said(name, v) }));
    for (const t of a.tags) out.push({ label: 'Tag', old: '', now: t });
    const to = [a.owner_id != null ? this.api.people().get(a.owner_id) : '', a.owner_team_id != null ? this.teams().get(a.owner_team_id) : ''].filter(Boolean).join(' · ');
    if (to) out.push({ label: 'Owner', old: [k['owner_id.name'], k['owner_team_id.name']].filter(Boolean).join(' · '), now: to });
    return out;
  });
  protected readonly found = computed(() => {
    const q = this.q().trim().toLowerCase();
    return (this.macros() ?? []).filter(m => !q || m.name.toLowerCase().includes(q) || m.actions.some(a => a.text?.toLowerCase().includes(q)));
  });

  constructor() {
    // What was being written on this case, on this device, comes back with the case.
    effect(() => {
      const key = this.key_(), category = this.category();
      untracked(() => {
        const d: Partial<Draft> = JSON.parse(localStorage.getItem(key) ?? '{}');
        this.kind.set(d.kind ?? 'reply'); this.body.set(d.body ?? ''); this.note.set(d.note); this.caret.set(false); this.cc.set(d.cc ?? []); this.macro.set(d.macro); this.files.set(d.files ?? []); this.linked.set(d.linked ?? []);
        this.status.set(d.status ?? (category === 'new' ? 'open' : category));
        this.copying.set(!!d.cc?.length);
      });
    });
    effect(() => {
      const d: Draft = { kind: this.kind(), body: this.body(), note: this.note(), cc: this.cc(), status: this.status(), macro: this.macro(), files: this.files(), linked: this.linked() }, key = untracked(this.key_);
      if (untracked(this.busy)) return;
      if (this.written() || d.cc.length || d.macro || d.files.length || d.linked!.length || d.kind === 'note') localStorage.setItem(key, JSON.stringify(d));
      else localStorage.removeItem(key);
    });
    afterRenderEffect(() => {
      this.body(); this.open();
      const box = this.box()?.nativeElement;
      if (!box) return;
      box.style.height = 'auto';
      box.style.height = `${box.scrollHeight}px`;
    });
  }

  /** Puts the caret in the box, to write a reply or a note: R and N. */
  focus(kind: Kind) { this.write(kind); }

  protected write(kind: Kind) {
    if (kind !== this.kind()) {
      const words = this.text();
      this.body.set(kind === 'reply' ? words : '');
      this.note.set(kind === 'note' && words ? fromText(words) : undefined);
    }
    this.kind.set(kind);
    this.wrong.set('');
    if (this.written()) this.typing.emit(kind);
    this.start();
  }
  private start() {
    this.caret.set(true);
    this.drawn.detectChanges();
    if (this.kind() === 'note') this.editor()?.focus(); else this.box()?.nativeElement.focus();
  }

  protected typed(words: string) { this.body.set(words); this.told(); }
  protected noted(doc: Doc) { this.note.set(doc); this.told(); }
  private told() {
    this.wrong.set('');
    this.typing.emit(this.written() ? this.kind() : '');
    clearTimeout(this.idle);
    this.idle = setTimeout(() => this.typing.emit(''), 6000);
  }

  /** Leaving the box for one of the dock's own controls keeps the dock open: only leaving the dock folds it. */
  protected blurred() {
    setTimeout(() => !this.pressed && !this.dk()?.nativeElement.contains(document.activeElement) && this.focused.set(false), 150);
  }
  protected touched() {
    this.pressed = true;
    setTimeout(() => (this.pressed = false), 500);
  }

  protected key(e: KeyboardEvent) {
    if (e.key === 'Enter' && (e.metaKey || e.ctrlKey)) {
      e.preventDefault();
      return void this.send(e.shiftKey === this.onwards());
    }
    if (e.key === 'Escape') {
      e.stopPropagation();
      (document.activeElement as HTMLElement).blur();
    }
  }

  /** Words put where the caret is, a blank line from what is already written. */
  private put(text: string) {
    if (this.kind() === 'note') return this.editor()!.add(fromText(text));
    const box = this.box()!.nativeElement, at = this.focused() ? box.selectionStart : this.body().length;
    const before = this.body().slice(0, at), after = this.body().slice(this.focused() ? box.selectionEnd : at), gap = before.trim() && !before.endsWith('\n\n') ? (before.endsWith('\n') ? '\n' : '\n\n') : '';
    this.body.set(before + gap + text + after);
    queueMicrotask(() => {
      box.focus();
      box.setSelectionRange((before + gap + text).length, (before + gap + text).length);
    });
  }

  // ---- To and Cc.
  protected ccKey(e: KeyboardEvent, input: HTMLInputElement) {
    if (e.key === 'Enter' || e.key === ',' || e.key === ' ' || e.key === 'Tab') {
      if (!input.value.trim() && e.key === 'Tab') return;
      e.preventDefault();
      this.copy(input);
    } else if (e.key === 'Backspace' && !input.value) this.cc.update(all => all.slice(0, -1));
    else if (e.key === 'Escape') { e.stopPropagation(); input.value = ''; this.ccWrong.set(''); this.copying.set(!!this.cc().length); }
  }
  protected copy(input: HTMLInputElement) {
    const a = input.value.trim().toLowerCase();
    if (!a) return void (this.ccWrong.set(''), this.copying.set(!!this.cc().length));
    if (!address.test(a)) return this.ccWrong.set(`${a} is not an email address.`);
    this.ccWrong.set('');
    this.cc.update(all => (all.includes(a) ? all : [...all, a]));
    input.value = '';
  }
  protected uncopy(a: string) { this.cc.update(all => all.filter(x => x !== a)); }

  // ---- A saved reply: its words go into the box now; what it sets waits for Send, shown as a chip.
  // Each menu hangs over the dock, never on it: what is being written stays in sight.
  protected async openSaved() {
    this.q.set('');
    if (!this.savedPop()!.open()) {
      if (!this.macros()) this.macros.set(await this.desk.macros());
      if (!this.teams().size && !this.api.cat()?.alone) this.teams.set(new Map((await this.api.list('team', { fields: ['name'], limit: 200 })).records.map(t => [t['id'], t['name']])));
    }
    this.savedPop()!.toggle(this.dk()!.nativeElement);
  }
  /** A saved reply just made here goes into the reply being written: what it sets as its chip, and its words where they are not written already. */
  protected async made(id: number | undefined) {
    const written = this.text().trim();
    this.editing.set(undefined);
    this.macros.set(undefined);
    if (id == null) return;
    const m = (await this.desk.macros()).find(x => x.id === id);
    if (m) await this.use(m, !written || !m.actions.some(a => a.do === 'text' && a.text?.trim() === written));
  }
  protected async use(m: Macro, words = true) {
    try {
      const applied = await this.desk.applied(this.kase()['id'], m.id);
      if (applied.text && words) this.put(applied.text);
      const acts = Object.keys(applied.values).length || applied.tags.length || applied.owner_id != null || applied.owner_team_id != null;
      this.macro.set(acts ? { id: m.id, name: m.name, applied } : undefined);
      const to = this.api.stage(applied.values['stage_id'])?.category;
      if (to && this.statuses().some(s => s.category === to)) this.status.set(to);
    } catch (e) {
      this.toasts.show(refusal(e).lines[0].text);
    }
  }

  // ---- An article: its link for a public one, or its words.
  protected async openArticles() {
    if (!this.articlePop()!.open()) await this.seek('');
    this.articlePop()!.toggle(this.dk()!.nativeElement);
  }
  protected async seek(q: string) {
    this.aq.set(q);
    const mine = ++this.seeks, words = q.trim() || String(this.kase()['subject'] ?? '').split(/\s+/).filter(w => w.length > 3).slice(0, 3).join(' ');
    let got = words ? (await this.desk.articles(words)).records : [];
    // Suggestions come from the subject: any of its words will do.
    if (!q.trim() && !got.length) for (const w of words.split(' ')) got = [...got, ...(await this.desk.articles(w, 3)).records.filter(r => !got.some(g => g['id'] === r['id']))];
    if (mine !== this.seeks) return;
    this.articles.set(got.slice(0, 6));
    this.sought.set(true);
  }
  protected async insert(a: Rec, how: 'link' | 'text') {
    try {
      const got = await this.desk.insert(a['id']);
      if (how === 'text' || !got.url) return this.put(got.text);
      const url = got.url;
      this.linked.update(all => (all.some(l => l.url === url) ? all : [...all, { title: got.title, url }]));
    } catch (e) {
      this.toasts.show(refusal(e).lines[0].text);
    }
  }

  // ---- Files: kept on the case as they are picked, and sent with the reply.
  protected drag(e: DragEvent) {
    if (this.kind() !== 'reply' || !e.dataTransfer?.types.includes('Files')) return;
    e.preventDefault();
    this.dropping.set(true);
  }
  protected drop(e: DragEvent) {
    if (!this.dropping()) return;
    e.preventDefault();
    this.dropping.set(false);
    this.attach(e.dataTransfer?.files ?? null);
  }
  protected async attach(list: FileList | null) {
    for (const file of [...(list ?? [])]) {
      try {
        const f: FileInfo = await this.records.addFile('case', this.kase()['id'], file);
        this.files.update(all => [...all, { id: f.id, name: f.name }]);
      } catch (e) {
        this.toasts.show(`${file.name}: ${refusal(e).lines[0].text}`);
      }
    }
  }
  protected unlink(url: string) { this.linked.update(all => all.filter(l => l.url !== url)); }
  protected unfile(id: number) { this.files.update(all => all.filter(f => f.id !== id)); }

  /** Submits as a status and goes on: the keys for people who never touch the mouse. */
  sendAs(category: string, stay = false) {
    if (this.over() || !this.statuses().some(s => s.category === category)) return;
    this.status.set(category);
    this.send(stay);
  }

  /** One act: the reply or note, the status, the saved reply's fields. While it is on its way nothing can send it twice. */
  async send(stay = !this.onwards()) {
    if (this.busy() || this.over()) return;
    // With nothing to send it says so where the words go, and puts the caret there.
    if (!this.can()) {
      this.wrong.set(this.kind() === 'note' ? t('case.write_note', 'Write the note, or pick another status.') : t('case.write_reply', 'Write the reply, or pick another status.'));
      return this.start();
    }
    const kind = this.some() ? this.kind() : '', body = kind === 'note' ? this.noting() : this.words(), id = this.kase()['id'] as number, reply = kind === 'reply';
    this.busy.set(true);
    this.wrong.set('');
    try {
      const got = await this.desk.submit(id, {
        kind, body, passes: (kind === 'note' && this.passes() && this.mended()) || undefined, status: this.moves() ? this.status() : '', macro_id: this.macro()?.id,
        // Answering a case nobody has takes it.
        values: reply && this.kase()['owner_id'] == null && !this.api.cat()?.alone ? { owner_id: this.api.me()!.id } : undefined,
        cc: reply ? this.cc() : [], file_ids: reply ? this.files().map(f => f.id) : [],
      });
      localStorage.removeItem(this.key_());
      this.body.set(''); this.note.set(undefined); this.passes.set(false); this.cc.set([]); this.macro.set(undefined); this.files.set([]); this.linked.set([]); this.kind.set('reply'); this.copying.set(false);
      this.typing.emit('');
      (document.activeElement as HTMLElement).blur();
      this.focused.set(false);
      this.sent.emit({ kase: got.case, stay, said: kind });
    } catch (e) {
      this.wrong.set(refusal(e).lines.map(l => l.text).join(' '));
    } finally {
      this.busy.set(false);
    }
  }

  protected async reopen() {
    this.busy.set(true);
    try {
      this.sent.emit({ kase: (await this.desk.submit(this.kase()['id'], { status: 'open' })).case, stay: true, said: '' });
    } catch (e) {
      this.toasts.show(refusal(e).lines.map(l => l.text).join(' '));
    } finally {
      this.busy.set(false);
    }
  }
}
