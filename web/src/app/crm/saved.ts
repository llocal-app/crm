import { Component, ElementRef, afterNextRender, computed, inject, input, output, signal, viewChild } from '@angular/core';
import { Api, Rec, refusal } from '../base/api';
import { t } from '../base/i18n';
import { Toasts } from '../ui';
import { Dialog, onward } from '../base/form/form';
import { Face, Glyph, Info, Late } from '../base/marks/marks';
import { Macro, Step, Support } from './support';

/** The case's own words a saved reply can carry, as a person calls them. */
export const mergeFields: [string, string][] = [['Contact.FirstName', 'First name'], ['Contact.Name', 'Full name'], ['Account.Name', 'Account'], ['CaseNumber', 'Case number'], ['Subject', 'Subject'], ['Owner.Name', 'Agent']];
const called = new Map(mergeFields);
/** A saved reply's words as they read: each merge field by its name, in brackets. */
export const worded = (text: string) => text.replace(/\{\{\s*([^{}]+?)\s*\}\}/g, (_, f) => `[${called.get(f) ?? f}]`);

/** What a saved reply sets when it is sent, in a few words: "Priority High · Type Incident · Tag Field service · to Tier 2". */
export function sets(api: Api, m: Macro, teams: Map<number, string>): string {
  const said = (name: string, v: unknown) => `${api.field('case', name)?.label ?? name} ${(name === 'stage_id' ? api.stage(v as number)?.name : api.field('case', name)?.values?.find(x => x.value === v)?.label) ?? v}`;
  return m.actions.flatMap(a =>
    a.do === 'set' ? Object.entries(a.values ?? {}).map(([n, v]) => said(n, v)) : a.do === 'tag' ? [`Tag ${a.tag}`] : a.do === 'assign' ? [`to ${[a.user != null ? api.people().get(a.user) : '', a.team != null ? teams.get(a.team) : ''].filter(Boolean).join(' · ')}`] : [],
  ).join(' · ');
}

/** Who a saved reply is shared with, in words: everyone, a team, or its maker alone. */
export function shared(api: Api, m: Macro, teams: Map<number, string>): string {
  return m.whose === 'everyone' ? t('saved.everyone', 'Everyone') : m.whose === 'team' ? t('saved.team', '{team} team', { team: teams.get(m.team_id!) ?? '' }) : t('saved.yours', 'Only you');
}

/**
 * A saved reply, made and changed where it is used: its name, whose it is, its words with the
 * case's own (the customer's first name, the case's number) as chips, and what it sets when
 * it is sent: fields, a tag, whom the case goes to.
 *
 *   <app-saved-reply [macro]="{ text: 'Hi' }" (saved)="reload()" (closed)="done()" />
 */
@Component({
  selector: 'app-saved-reply',
  imports: [Dialog, Face, Glyph, Info, Late],
  template: `
    <app-dialog [open]="true" (closed)="closed.emit()">
      <span head class="sv-head"><app-i m="saved" /><h2>{{ macro().id ? 'Saved reply' : 'New saved reply' }}</h2></span>
      <form class="dialog-form" #form (submit)="$event.preventDefault(); save()" (keydown.enter)="onward($event, form)" (keydown.escape)="inList($event)">
        <div class="dialog-body sv">
          @if (wrong()['']; as e) {<p class="form-error" role="alert"><app-i m="late" [s]="18" />{{ e }}</p>}
          <div class="field"><label for="sv-name">Name</label><input id="sv-name" class="in" [class.invalid]="!!wrong()['name']" [value]="name()" #n (input)="name.set(n.value)" autocomplete="off" />
            @if (wrong()['name']; as e) {<p class="field-error" role="alert"><app-late>{{ e }}</app-late></p>}
          </div>
          <div class="field">
            <span class="field-label" id="sv-words">Reply text</span>
            <div class="sv-text in" #ed contenteditable="plaintext-only" role="textbox" aria-multiline="true" aria-labelledby="sv-words" [class.invalid]="!!wrong()['text']" (pointerdown)="tapped($event)" (input)="look()"></div>
            <div class="sv-fields" role="group" aria-label="Put in the case’s own">
              @for (f of fields; track f[0]) {<button type="button" class="mf" [attr.aria-label]="'Put in ' + f[1]" (pointerdown)="$event.preventDefault()" (click)="chip(f[0])">{{ f[1] }}</button>}
            </div>
            <!-- Words typed in braces are not one of the case's own: they reach the customer as typed, which is said before it is saved, with the one meant a press away. -->
            @for (b of braces(); track b.typed) {
              <p class="sv-brace" role="alert"><app-i m="warns" [s]="14" [b]="true" /><span>{{ b.field ? t('saved.brace_meant', '“{typed}” reaches the customer as typed, braces and all.', { typed: b.typed }) : t('saved.brace_none', '“{typed}” isn’t one of the case’s own: it reaches the customer as typed.', { typed: b.typed }) }}</span>
                @if (b.field) {<button type="button" class="btn sm" (pointerdown)="$event.preventDefault()" (click)="mean(b.typed, b.field)">{{ t('saved.brace_put', 'Use {field} instead', { field: fieldName(b.field) }) }}</button>}
              </p>
            }
            @if (braces().length && held()) {<p class="sv-brace soft">{{ t('saved.brace_again', 'Save again to keep it as typed.') }}</p>}
            @if (wrong()['text']; as e) {<p class="field-error" role="alert"><app-late>{{ e }}</app-late></p>}
          </div>
          <div class="field">
            <span class="field-label">When it is sent, set</span>
            <div class="sv-sets">
              @for (f of settable(); track f.name) {
                <label class="chip pickc" [class.on]="values()[f.name] != null">{{ f.label }}<select [attr.aria-label]="f.label" #s (change)="set(f.name, s.value)"><option value="">unchanged</option>@for (v of f.values ?? []; track v.value) {@if (v.is_active) {<option [value]="v.value" [selected]="values()[f.name] === v.value">{{ v.label }}</option>}}</select><app-i m="opens" [s]="12" [b]="true" /></label>
              }
              <label class="chip sv-tag" [class.on]="!!tag().trim()">Tag<input class="chipin" aria-label="Tag" placeholder="none" [value]="tag()" #tg (input)="tag.set(tg.value)" /></label>
              <label class="chip pickc" [class.on]="values()['stage_id'] != null">{{ t('saved.status', 'Status') }}<select [attr.aria-label]="t('saved.status', 'Status')" #st (change)="set('stage_id', st.value ? +st.value : '')"><option value="">unchanged</option>@for (x of statuses(); track x.id) {<option [value]="x.id" [selected]="values()['stage_id'] === x.id">{{ x.name }}</option>}</select><app-i m="opens" [s]="12" [b]="true" /></label>
              @if (!api.cat()?.alone) {
                <label class="chip pickc" [class.on]="user() != null">{{ t('saved.person', 'Person') }}<select [attr.aria-label]="t('saved.person', 'Person')" #pe (change)="user.set(pe.value ? +pe.value : null)"><option value="">unchanged</option>@for (x of people(); track x[0]) {<option [value]="x[0]" [selected]="user() === x[0]">{{ x[1] }}</option>}</select><app-i m="opens" [s]="12" [b]="true" /></label>
              }
              @if (teams().length) {
                <label class="chip pickc" [class.on]="team() != null">Team<select aria-label="Team" #g (change)="team.set(g.value ? +g.value : null)"><option value="">unchanged</option>@for (x of teams(); track x['id']) {<option [value]="x['id']" [selected]="team() === x['id']">{{ x['name'] }}</option>}</select><app-i m="opens" [s]="12" [b]="true" /></label>
              }
            </div>
          </div>
          @if (api.me()?.is_admin && !api.cat()?.alone) {
            <div class="field">
              <span class="field-label">Whose</span>
              <div class="sv-sets">
                <div class="seg" role="radiogroup" aria-label="Whose">
                  @for (w of whoses; track w[0]) {<button type="button" role="radio" [class.on]="whose() === w[0]" [attr.aria-checked]="whose() === w[0]" (click)="whose.set(w[0])">{{ w[1] }}</button>}
                </div>
                @if (whose() === 'team') {
                  <label class="chip pickc on"><select aria-label="Which team’s" #wt (change)="mine.set(+wt.value)">@for (x of teams(); track x['id']) {<option [value]="x['id']" [selected]="mine() === x['id']">{{ x['name'] }}</option>}</select><app-i m="opens" [s]="12" [b]="true" /></label>
                }
              </div>
            </div>
          } @else if (!api.cat()?.alone && !macro().id) {
            <!-- Who may use it, said where it is made: one of the agent's own, shared only by an Admin. -->
            <div class="field"><span class="field-label">{{ t('saved.whose', 'Whose') }}</span><p class="sv-whose"><app-face [name]="api.me()?.name" size="sm" />{{ t('saved.yours', 'Only you') }}<app-info [text]="t('saved.whose_about', 'Only you can use it. An Admin can share a saved reply with a team or with everyone.')" /></p></div>
          }
        </div>
        <footer class="dialog-foot">
          @if (macro().id) {<button type="button" class="btn quiet" (click)="remove()"><app-i m="delete" [s]="18" />Remove</button>}
          <span class="grow"></span>
          <button type="button" class="btn quiet" (click)="closed.emit()">Cancel</button>
          <button class="btn primary" [disabled]="busy()">Save</button>
        </footer>
      </form>
    </app-dialog>
  `,
})
export class SavedReply {
  /** The saved reply to change, or what a new one starts with: text is its words. */
  readonly macro = input.required<Partial<Macro> & { text?: string }>();
  /** Saved: a new one's id, so where it was made can put it in use. */
  readonly saved = output<number | undefined>();
  readonly closed = output();
  protected readonly api = inject(Api);
  private readonly desk = inject(Support);
  private readonly toasts = inject(Toasts);
  private readonly ed = viewChild.required<ElementRef<HTMLElement>>('ed');
  protected readonly fields = mergeFields;
  protected readonly onward = onward;
  protected readonly whoses: ['mine' | 'team' | 'everyone', string][] = [['mine', 'Mine'], ['team', 'A team’s'], ['everyone', 'Everyone’s']];

  protected readonly name = signal('');
  protected readonly values = signal<Rec>({});
  protected readonly tag = signal('');
  protected readonly team = signal<number | null>(null);
  protected readonly whose = signal<'mine' | 'team' | 'everyone'>('mine');
  protected readonly mine = signal<number | null>(null);
  protected readonly teams = signal<Rec[]>([]);
  protected readonly wrong = signal<Record<string, string>>({});
  protected readonly busy = signal(false);
  /** The picklists of a case a saved reply most often sets. */
  protected readonly settable = computed(() => ['priority', 'type', 'reason'].flatMap(n => this.api.field('case', n) ?? []).filter(f => f.values?.some(v => v.is_active)));
  protected readonly user = signal<number | null>(null);
  /** Words typed in braces that no chip put there, each with the case's own it most likely meant. */
  protected readonly braces = signal<{ typed: string; field?: string }[]>([]);
  /** Save was pressed once with words in braces: the next press keeps them as typed. */
  protected readonly held = signal(false);
  protected readonly t = t;
  /** The statuses a reply is submitted as: what a saved reply may leave the case at. */
  protected readonly statuses = computed(() => ['open', 'pending', 'on_hold', 'solved'].flatMap(c => (this.api.pipeline('case')?.stages ?? []).filter(s => s.is_active && s.category === c).slice(0, 1)));
  protected readonly people = computed(() => [...this.api.people()].sort((a, b) => (a[1] < b[1] ? -1 : 1)));

  constructor() {
    afterNextRender(async () => {
      const m = this.macro(), acts = m.actions ?? [];
      this.name.set(m.name ?? '');
      this.whose.set(m.whose ?? 'mine');
      this.mine.set(m.team_id ?? null);
      this.values.set(Object.assign({}, ...acts.filter(a => a.do === 'set').map(a => a.values)));
      this.tag.set(acts.find(a => a.do === 'tag')?.tag ?? '');
      const to = acts.find(a => a.do === 'assign');
      this.team.set(to?.team ?? null);
      this.user.set(to?.user ?? null);
      this.draw(m.text ?? acts.filter(a => a.do === 'text').map(a => a.text).join('\n\n'));
      this.look();
      if (!this.api.cat()?.alone) {
        this.teams.set((await this.api.list('team', { fields: ['name'], limit: 200 })).records);
        if (this.mine() == null) this.mine.set(this.teams()[0]?.['id'] ?? null);
      }
    });
  }

  // ---- Its words: text, with each of the case's own a chip that is put in and taken out whole.
  private mark(field: string) {
    const s = document.createElement('span');
    s.className = 'mf';
    s.contentEditable = 'false';
    s.dataset['f'] = field;
    s.textContent = called.get(field) ?? field;
    return s;
  }
  private draw(text: string) {
    this.ed().nativeElement.replaceChildren(...text.split(/(\{\{[^{}]+\}\})/).filter(Boolean).map(part => {
      const m = /^\{\{\s*([^{}]+?)\s*\}\}$/.exec(part);
      return m ? this.mark(m[1]) : document.createTextNode(part);
    }));
  }
  private read(node: Node = this.ed().nativeElement): string {
    return [...node.childNodes].map(n => (n.nodeType === Node.TEXT_NODE ? n.nodeValue!.replaceAll('\u200b', '') : n instanceof HTMLElement && n.dataset['f'] ? `{{${n.dataset['f']}}}` : n.nodeName === 'BR' ? '\n' : (n.nodeName === 'DIV' ? '\n' : '') + this.read(n))).join('');
  }
  /** The caret at the end of the words, where a chip may be last: a place to type after it, which reading leaves out. */
  private toEnd() {
    const el = this.ed().nativeElement, sel = getSelection()!;
    if (el.lastChild?.nodeType !== Node.TEXT_NODE) el.append('\u200b');
    el.focus();
    sel.selectAllChildren(el);
    sel.collapseToEnd();
  }
  /** A press anywhere in the box that is not on its words puts the caret after them. */
  protected tapped(e: PointerEvent) {
    const el = this.ed().nativeElement, words = document.createRange();
    words.selectNodeContents(el);
    if (e.target !== el || el.textContent && e.clientY <= words.getBoundingClientRect().bottom) return;
    e.preventDefault();
    this.toEnd();
  }
  /** Escape in one of its lists leaves the list, never the whole form. */
  protected inList(e: Event) {
    if ((e.target as HTMLElement).tagName !== 'SELECT') return;
    e.preventDefault();
    e.stopPropagation();
    (e.target as HTMLElement).blur();
  }
  protected fieldName(field: string) { return called.get(field) ?? field; }
  /** Finds words typed in braces, `{first name}`, which only a chip makes one of the case's own. */
  protected look() {
    const plain = (x: string) => x.toLowerCase().replace(/[^\p{L}\p{N}]/gu, '');
    const typed = [...new Set([...this.read().matchAll(/(?<!\{)\{([^{}\n]{1,40})\}(?!\})/g)].map(m => m[0]))];
    this.braces.set(typed.map(b => ({ typed: b, field: mergeFields.find(([key, label]) => [label, key, key.split('.').pop()!].some(x => plain(x) === plain(b)))?.[0] })));
    if (!typed.length) this.held.set(false);
  }
  /** Puts the case's own in where it was typed in braces. */
  protected mean(typed: string, field: string) {
    const walk = document.createTreeWalker(this.ed().nativeElement, NodeFilter.SHOW_TEXT);
    for (let n = walk.nextNode(); n; n = walk.nextNode()) {
      const at = n.nodeValue!.indexOf(typed);
      if (at < 0) continue;
      const range = document.createRange();
      range.setStart(n, at);
      range.setEnd(n, at + typed.length);
      range.deleteContents();
      range.insertNode(this.mark(field));
      break;
    }
    this.look();
  }
  protected chip(field: string) {
    const el = this.ed().nativeElement, sel = getSelection()!;
    if (!sel.rangeCount || !el.contains(sel.anchorNode)) this.toEnd();
    const range = sel.getRangeAt(0), mark = this.mark(field), after = document.createTextNode('\u200b');
    range.deleteContents();
    range.insertNode(after);
    range.insertNode(mark);
    range.setStart(after, 1);
    range.collapse(true);
    sel.removeAllRanges();
    sel.addRange(range);
  }

  protected set(name: string, value: string | number) {
    this.values.update(v => {
      const { [name]: _, ...rest } = v;
      return value ? { ...rest, [name]: value } : rest;
    });
  }

  protected async save() {
    if (this.braces().length && !this.held()) return void this.held.set(true);
    const text = this.read().trim(), values = this.values(), tag = this.tag().trim();
    const actions: Step[] = [...(text ? [{ do: 'text' as const, text }] : []), ...(Object.keys(values).length ? [{ do: 'set' as const, values }] : []), ...(tag ? [{ do: 'tag' as const, tag }] : []),
      ...(this.team() != null || this.user() != null ? [{ do: 'assign' as const, ...(this.team() != null ? { team: this.team()! } : {}), ...(this.user() != null ? { user: this.user()! } : {}) }] : [])];
    this.busy.set(true);
    try {
      const got = await this.desk.saveMacro({ id: this.macro().id, name: this.name().trim(), whose: this.whose(), team_id: this.whose() === 'team' ? this.mine() : null, actions });
      this.toasts.show(t('saved.saved', 'Saved the reply “{name}”', { name: this.name().trim() }));
      this.saved.emit(this.macro().id ? undefined : got.id);
    } catch (e) {
      // The server names a step by its place: the words are the first.
      this.wrong.set(Object.fromEntries(refusal(e).lines.map(l => [l.field === 'name' ? 'name' : l.field === 'actions' || (l.field === 'actions.0' && text) ? 'text' : '', l.field === 'actions' ? 'Write its words, or set something.' : l.text])));
    } finally {
      this.busy.set(false);
    }
  }

  protected async remove() {
    try {
      await this.desk.removeMacro(this.macro().id!);
      this.toasts.show(`Removed the saved reply “${this.macro().name}”`);
      this.saved.emit(undefined);
    } catch (e) {
      this.toasts.show(refusal(e).lines[0].text);
    }
  }
}
