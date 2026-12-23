import { HttpClient } from '@angular/common/http';
import { Component, Service, ViewEncapsulation, computed, effect, inject, input, output, signal, untracked } from '@angular/core';
import { RouterLink } from '@angular/router';
import { firstValueFrom } from 'rxjs';
import { Api, Approval, Field, refusal } from '../api';
import { first, flowNamed, num, since, when } from '../format';
import { Face, Glyph, Late, Phrase, Status, Tile, Was } from '../marks/marks';
import { Toasts } from '../../ui';
import { bold, parts, t } from '../i18n';

@Service()
export class ApprovalsApi {
  private readonly http = inject(HttpClient);
  asked() { return firstValueFrom(this.http.get<Approval[]>('/api/approvals')); }
  async of(object: string, id: number) { return (await firstValueFrom(this.http.get<{ approval: Approval | null }>(`/api/records/${object}/${id}/approval`))).approval; }
  decide(id: number, approve: boolean, comment: string) { return firstValueFrom(this.http.post(`/api/approvals/${id}/${approve ? 'approve' : 'reject'}`, { comment }, { keepalive: true })); }
}

@Component({
  selector: 'app-approvals',
  imports: [Face, Glyph, Late, Phrase, RouterLink, Status, Tile, Was],
  styleUrl: './approvals.css',
  encapsulation: ViewEncapsulation.None,
  template: `
    @for (a of list(); track a.id) {
      @if (small()) {
        <section class="apv small" [attr.aria-label]="t('approval.asked', 'Asked of you')">
          <app-face [name]="a['requested_by.name'] ?? a.flow" size="sm" />
          <a class="apv-l" [routerLink]="['/o', a.object, a.record_id]">@if (who(a); as by) {<app-phrase [of]="parts('approval.asks', '{who} asks:', { who: bold(a['requested_by.name'] ? first(by) : by) })" />} @else {{{ t('approval.for_you', 'For you to approve:') }}}{{ ' ' }}<span class="apv-n">{{ a.subject || a.name || t('approval.a_record', 'a record') }}</span>@for (c of changes(a); track c.label) {<span class="apv-to">{{ a.request ? '' : ' · ' + c.label + ' ' + c.was }} → {{ c.is }}</span>}@if (a.request) {<span class="apv-q">{{ a.request }}</span>}</a>
          @if (why() === a.id) {
            <input #note class="apv-why" autofocus [placeholder]="t('approval.why', 'Why? Whoever asked reads it')" [attr.aria-label]="t('approval.why', 'Why? Whoever asked reads it')" (keydown.enter)="answer(a, false, note.value)" />
            <button type="button" class="btn sm" (click)="why.set(0)">{{ t('common.cancel', 'Cancel') }}</button><button type="button" class="btn sm primary" (click)="answer(a, false, note.value)">{{ t('approval.decline', 'Decline') }}</button>
          } @else {
            <button type="button" class="btn sm" [disabled]="busy() === a.id" (click)="answer(a, false, '')">{{ t('approval.decline', 'Decline') }}</button><button type="button" class="btn sm primary" [disabled]="busy() === a.id" (click)="answer(a, true, '')">{{ t('approval.approve', 'Approve') }}</button>
          }
          @if (said()[a.id]; as s) {<app-late>{{ s }}</app-late>}
        </section>
      } @else if (!record() || a.is_yours) {
        <section class="apv" [class.small]="small()" [attr.aria-label]="t('approval.asked', 'Asked of you')">
          <p class="apv-h"><app-face [name]="a['requested_by.name'] ?? a.flow" /><span><app-phrase [of]="!who(a) ? parts('approval.waits_you', 'It waits for your approval') : mine(a) ? parts('approval.asks_you', '{who} asks you to approve', { who: bold(who(a)) }) : parts('approval.asks_whom', '{who} asks {whom} to approve', { who: bold(who(a)), whom: whom(a) })" /></span><time class="meta">{{ when(a.requested_at) }}</time></p>
          @if (a.request) {<h3 class="apv-t">{{ a.request }}</h3>}
          @if (!record()) {
            <a class="apv-r" [routerLink]="['/o', a.object, a.record_id]"><app-tile [object]="a.object" size="xs" /><span class="apv-n">{{ a.subject || a.name || t('approval.no_open', 'A record you can’t open') }}</span>@if (a.figure != null) {<b class="apv-f">{{ api.money(a.figure) }}</b>}</a>
          }
          @if (changes(a); as cs) {
            @if (cs.length) {
              <ul class="apv-c" [attr.aria-label]="t('approval.change', 'The change it asks about')">
                @for (c of cs; track c.label) {<li><span class="meta">{{ c.label }}</span><app-was [old]="c.was">{{ c.is }}</app-was></li>}
              </ul>
            }
          }
          <div class="apv-a"><input #note [placeholder]="why() === a.id ? t('approval.why', 'Why? Whoever asked reads it') : t('closing.add_note', 'Add a note')" [attr.aria-label]="t('approval.note', 'A note with your answer about {name}', { name: a.name ?? t('approval.this_record', 'this record') })" (keydown.enter)="answer(a, true, note.value)" />
            <button type="button" class="btn" [disabled]="busy() === a.id" (click)="answer(a, false, note.value); why() === a.id && note.focus()">{{ t('approval.decline', 'Decline') }}</button><button type="button" class="btn primary" [disabled]="busy() === a.id" (click)="answer(a, true, note.value)">{{ t('approval.approve', 'Approve') }}</button></div>
          @if (said()[a.id]; as s) {<app-late>{{ s }}</app-late>}
        </section>
      } @else {
        <section class="apv waits" [attr.aria-label]="t('approval.waiting', 'Waiting for approval')">
          <p class="apv-h"><app-face [name]="whom(a)" [yours]="true" /><span><app-phrase [of]="parts('approval.waiting_for', 'Waiting for {whom} to approve', { whom: bold(whom(a)) })" />&ngsp;<span class="meta">{{ t('approval.since', 'since {when}', { when: since(a.requested_at) }) }}</span></span><app-status tone="pending">{{ t('approval.needs', 'Needs approval') }}</app-status></p>
          @if (changes(a); as cs) {
            @if (cs.length) {
              <ul class="apv-c" [attr.aria-label]="t('approval.held_change', 'The change that waits')">
                @for (c of cs; track c.label) {<li><span class="meta">{{ c.label }}</span><app-was [old]="c.was">{{ c.is }}</app-was></li>}
              </ul>
            }
          }
          <p class="apv-w"><app-i m="blocks" [s]="14" />{{ a.approver_team_id ? t('approval.held_team', 'It can’t be changed until one of them answers.') : t('approval.held', 'It can’t be changed until {name} answers.', { name: first(whom(a)) }) }}</p>
        </section>
      }
    }
  `,
})
export class Approvals {
  protected readonly t = t;
  readonly record = input<[string, number]>();
  readonly small = input(false);
  readonly pending = output<boolean>();
  readonly records = output<number[]>();
  protected readonly api = inject(Api);
  private readonly calls = inject(ApprovalsApi);
  private readonly toasts = inject(Toasts);
  protected readonly when = when;
  protected readonly since = since;
  protected readonly first = first;
  protected readonly bold = bold;
  protected readonly parts = parts;
  private readonly all = signal<Approval[]>([]);
  protected readonly busy = signal(0);
  protected readonly said = signal<Record<number, string>>({});
  // One whose Decline was pressed and has still to say why, and those declined that may yet be taken back.
  protected readonly why = signal(0);
  private readonly held = signal<number[]>([]);
  protected readonly list = computed(() => this.all().filter(a => !this.held().includes(a.id)));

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

  protected changes(a: Approval) {
    return Object.entries(a.changed ?? {}).flatMap(([name, [was, is]]) => {
      const f = this.api.field(a.object, name);
      return f ? [{ label: f.label, was: this.say(f, was), is: this.say(f, is) }] : [];
    });
  }
  private say(f: Field, v: any): string {
    if (v === null || v === undefined || v === '') return t('same.empty', 'Empty');
    const kind = this.api.kind(f);
    if (f.type === 'stage') return this.api.stage(v)?.name ?? String(v);
    if (kind === 'currency') return this.api.money(v);
    if (kind === 'percent') return `${v}%`;
    if (kind === 'number') return num(v);
    if (kind === 'checkbox') return v ? t('common.yes', 'Yes') : t('common.no', 'No');
    if (kind === 'date' || kind === 'datetime') return when(v);
    if (Array.isArray(v)) return v.map(x => f.values?.find(o => o.value === x)?.label ?? x).join(', ');
    return f.values?.find(o => o.value === v)?.label ?? String(v);
  }

  protected who(a: Approval) { return a['requested_by.name'] ?? (a.flow ? flowNamed(a.flow) : ''); }
  protected whom(a: Approval) { return a.approver_team_id ? t('approval.someone_in', 'someone in {team}', { team: a['approver_team_id.name'] }) : a['approver_id.name'] ?? this.api.people().get(a.approver_id ?? 0) ?? t('approval.approver', 'its approver'); }
  protected mine(a: Approval) { return a.approver_id === this.api.me()?.id || (a.approver_team_id != null && !!this.api.me()?.teams?.includes(a.approver_team_id)); }

  protected async answer(a: Approval, approve: boolean, note: string) {
    if (!approve && !note.trim() && this.why() !== a.id) return this.why.set(a.id);
    this.why.set(0);
    if (this.small() && !approve) {
      this.held.update(ids => [...ids, a.id]);
      return this.toasts.show(t('approval.declined', 'Declined'), { undo: () => this.held.update(ids => ids.filter(id => id !== a.id)), commit: () => this.calls.decide(a.id, false, note.trim()) });
    }
    this.busy.set(a.id);
    try {
      await this.calls.decide(a.id, approve, note.trim());
      this.all.update(all => all.filter(x => x.id !== a.id));
      this.pending.emit(this.all().length > 0);
      this.records.emit(this.all().map(x => x.record_id));
      this.toasts.show(approve ? t('timeline.approved', 'Approved') : t('approval.declined', 'Declined'));
    } catch (e) {
      this.said.update(s => ({ ...s, [a.id]: refusal(e).lines[0].text }));
      if (refusal(e).status === 409 || refusal(e).status === 404) this.load();
    } finally {
      this.busy.set(0);
    }
  }
}
