import { HttpClient } from '@angular/common/http';
import { Component, Service, ViewEncapsulation, computed, effect, inject, input, output, signal, untracked } from '@angular/core';
import { RouterLink } from '@angular/router';
import { firstValueFrom } from 'rxjs';
import { Api, Approval, Field, refusal } from '../api';
import { first, num, since, when } from '../format';
import { Face, Glyph, Late, Status, Tile, Was } from '../marks/marks';
import { Toasts } from '../../ui';

/** The approvals' calls, apart from Api so that only the pages that draw one load them. */
@Service()
export class ApprovalsApi {
  private readonly http = inject(HttpClient);
  /** Those waiting for this person's answer. */
  asked() { return firstValueFrom(this.http.get<Approval[]>('/api/approvals')); }
  /** What a record waits for, or null. */
  async of(object: string, id: number) { return (await firstValueFrom(this.http.get<{ approval: Approval | null }>(`/api/records/${object}/${id}/approval`))).approval; }
  decide(id: number, approve: boolean, comment: string) { return firstValueFrom(this.http.post(`/api/approvals/${id}/${approve ? 'approve' : 'reject'}`, { comment })); }
}

/**
 * Approvals, where people meet them. With no record given: what waits for this person's
 * answer, each a card that says what is being approved without being opened: the flow's own
 * words as its title, who asks, the record with its tile, name and money, and the change that
 * set the flow off, the old value struck beside the new; then a note, Decline and Approve,
 * which is the filled one. With a record: what that record waits for, to whoever may
 * read it. The approver gets the same card; everyone else sees who is asked and since when,
 * and that the record can't be changed until they answer.
 */
@Component({
  selector: 'app-approvals',
  imports: [Face, Glyph, Late, RouterLink, Status, Tile, Was],
  styleUrl: './approvals.css',
  encapsulation: ViewEncapsulation.None,
  template: `
    @for (a of list(); track a.id) {
      @if (small()) {
        <section class="apv small" aria-label="Asked of you">
          <app-face [name]="a['requested_by.name'] ?? a.flow" size="sm" />
          <a class="apv-l" [routerLink]="['/o', a.object, a.record_id]" [title]="a.request ?? ''"><b>{{ first(a['requested_by.name'] ?? a.flow ?? 'A flow') }}</b> asks: <span class="apv-n">{{ a.name || 'a record' }}</span>@for (c of changes(a); track c.label) {<span class="apv-to"> → {{ c.is }}</span>}</a>
          <button type="button" class="btn sm" [disabled]="busy() === a.id" (click)="answer(a, false, '')">Decline</button><button type="button" class="btn sm primary" [disabled]="busy() === a.id" (click)="answer(a, true, '')">Approve</button>
          @if (said()[a.id]; as s) {<app-late>{{ s }}</app-late>}
        </section>
      } @else if (!record() || a.is_yours) {
        <section class="apv" [class.small]="small()" aria-label="Asked of you">
          <p class="apv-h"><app-face [name]="a['requested_by.name'] ?? a.flow" /><span><b>{{ a['requested_by.name'] ?? a.flow ?? 'A flow' }}</b> asks {{ mine(a) ? 'you' : whom(a) }} to approve</span><time class="meta">{{ when(a.requested_at) }}</time></p>
          @if (a.request) {<h3 class="apv-t">{{ a.request }}</h3>}
          @if (!record()) {
            <a class="apv-r" [routerLink]="['/o', a.object, a.record_id]"><app-tile [object]="a.object" size="xs" /><span class="apv-n">{{ a.name || 'A record you can’t open' }}</span>@if (a.figure != null) {<b class="apv-f">{{ api.money(a.figure) }}</b>}</a>
          }
          @if (changes(a); as cs) {
            @if (cs.length) {
              <ul class="apv-c" aria-label="The change it asks about">
                @for (c of cs; track c.label) {<li><span class="meta">{{ c.label }}</span><app-was [old]="c.was">{{ c.is }}</app-was></li>}
              </ul>
            }
          }
          <div class="apv-a"><input #note placeholder="Add a note" [attr.aria-label]="'A note with your answer about ' + (a.name ?? 'this record')" (keydown.enter)="answer(a, true, note.value)" />
            <button type="button" class="btn" [disabled]="busy() === a.id" (click)="answer(a, false, note.value)">Decline</button><button type="button" class="btn primary" [disabled]="busy() === a.id" (click)="answer(a, true, note.value)">Approve</button></div>
          @if (said()[a.id]; as s) {<app-late>{{ s }}</app-late>}
        </section>
      } @else {
        <section class="apv waits" aria-label="Waiting for approval">
          <p class="apv-h"><app-face [name]="whom(a)" [yours]="true" /><span>Waiting for <b>{{ whom(a) }}</b> to approve <span class="meta">since {{ since(a.requested_at) }}</span></span><app-status tone="pending">Needs approval</app-status></p>
          @if (changes(a); as cs) {
            @if (cs.length) {
              <ul class="apv-c" aria-label="The change that waits">
                @for (c of cs; track c.label) {<li><span class="meta">{{ c.label }}</span><app-was [old]="c.was">{{ c.is }}</app-was></li>}
              </ul>
            }
          }
          <p class="apv-w"><app-i m="blocks" [s]="14" />It can’t be changed until {{ a.approver_team_id ? 'one of them answers' : first(whom(a)) + ' answers' }}.</p>
        </section>
      }
    }
  `,
})
export class Approvals {
  /** The record whose approval this is: its object and id. Without one, everything asked of the person. */
  readonly record = input<[string, number]>();
  /** In the bell: one line, who asks and for what, with Decline and Approve; the card is Home's and the record's. */
  readonly small = input(false);
  /** Whether anything waits: the page's own filled button stands back while it does. */
  readonly pending = output<boolean>();
  /** The records whose cards are drawn: the bell leaves out its notice of the same ask. */
  readonly records = output<number[]>();
  protected readonly api = inject(Api);
  private readonly calls = inject(ApprovalsApi);
  private readonly toasts = inject(Toasts);
  protected readonly when = when;
  protected readonly since = since;
  protected readonly first = first;
  private readonly all = signal<Approval[]>([]);
  protected readonly busy = signal(0);
  protected readonly said = signal<Record<number, string>>({});
  protected readonly list = computed(() => this.all());

  constructor() {
    if (!this.api.browser) return;
    effect(() => {
      this.record();
      if (this.api.cat()) untracked(() => this.load());
    });
    const stop = this.api.onChange(object => (object === 'notification' || object === '*' || object === this.record()?.[0]) && this.load());
    effect(onCleanup => onCleanup(stop));
  }

  private async load() {
    const r = this.record();
    const got = await (r ? this.calls.of(r[0], r[1]).then(a => (a ? [a] : [])) : this.calls.asked()).catch(() => this.all());
    this.all.set(got);
    this.pending.emit(got.length > 0);
    this.records.emit(got.map(a => a.record_id));
  }

  /** The change that set the flow off, field by field, in the words a record shows. */
  protected changes(a: Approval) {
    return Object.entries(a.changed ?? {}).flatMap(([name, [was, is]]) => {
      const f = this.api.field(a.object, name);
      return f ? [{ label: f.label, was: this.say(f, was), is: this.say(f, is) }] : [];
    });
  }
  private say(f: Field, v: any): string {
    if (v === null || v === undefined || v === '') return 'Empty';
    const kind = this.api.kind(f);
    if (f.type === 'stage') return this.api.stage(v)?.name ?? String(v);
    if (kind === 'currency') return this.api.money(v);
    if (kind === 'percent') return `${v}%`;
    if (kind === 'number') return num(v);
    if (kind === 'checkbox') return v ? 'Yes' : 'No';
    if (kind === 'date' || kind === 'datetime') return when(v);
    if (Array.isArray(v)) return v.map(x => f.values?.find(o => o.value === x)?.label ?? x).join(', ');
    return f.values?.find(o => o.value === v)?.label ?? String(v);
  }

  /** Whose answer it waits for: a person, or anyone in a team. */
  protected whom(a: Approval) { return a.approver_team_id ? `someone in ${a['approver_team_id.name']}` : a['approver_id.name'] ?? this.api.people().get(a.approver_id ?? 0) ?? 'its approver'; }
  protected mine(a: Approval) { return a.approver_id === this.api.me()?.id || (a.approver_team_id != null && !!this.api.me()?.teams?.includes(a.approver_team_id)); }

  protected async answer(a: Approval, approve: boolean, note: string) {
    this.busy.set(a.id);
    try {
      await this.calls.decide(a.id, approve, note.trim());
      this.all.update(all => all.filter(x => x.id !== a.id));
      this.pending.emit(this.all().length > 0);
      this.records.emit(this.all().map(x => x.record_id));
      this.toasts.show(approve ? 'Approved' : 'Declined');
    } catch (e) {
      this.said.update(s => ({ ...s, [a.id]: refusal(e).lines[0].text }));
      if (refusal(e).status === 409 || refusal(e).status === 404) this.load();
    } finally {
      this.busy.set(0);
    }
  }
}
