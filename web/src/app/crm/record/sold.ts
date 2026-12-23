import { MailApi } from '../../mail-api';
import { Component, computed, effect, inject, input, signal, untracked } from '@angular/core';
import { Rec } from '../../base/api';
import { daysTo, first, when } from '../../base/format';
import { t } from '../../base/i18n';
import { ListApi } from '../../base/list/api';
import type { RelatedList } from '../../base/record/api';
import { Act, List, RecordKind, RecordView, Way } from '../../base/record/kind';
import { SalesApi } from '../../sales-api';
import { does, listed } from './rows';
import { SalesTalk } from './talk';

export interface Named { id: number; name: string }

@Component({
  selector: 'app-open-tasks',
  template: `@if (kind().open().length) {<label class="hand-tasks"><input type="checkbox" [checked]="kind().moves()" (change)="kind().moves.set(!kind().moves())" />{{ t('record.hand_tasks', '{n, plural, one {Hand over its open task too} other {Hand over its # open tasks too}}', { n: kind().open().length }) }}</label>}`,
})
class OpenTasks {
  readonly kind = input.required<Sold>();
  protected readonly t = t;
}

export class Sold extends RecordKind {
  private readonly many = inject(ListApi);
  protected readonly sales = inject(SalesApi);
  protected readonly mail = inject(MailApi);
  override readonly talk: SalesTalk = new SalesTalk(this.page, this);
  override readonly along = OpenTasks;
  readonly open = signal<number[]>([]);
  readonly moves = signal(true);
  private readonly person = signal<Rec | undefined>(undefined);
  private readonly task = computed(() => {
    const n = this.page.next(), task = n?.overdue ?? n?.next_task;
    return task?.['due_date'] && daysTo(task['due_date']) <= 0 ? task : undefined;
  });

  constructor(page: RecordView) {
    super(page);
    effect(() => {
      const task = this.task(), who = task?.['who_id'] as number | undefined;
      if (!who || who === page.rec()?.['id'] || !this.api.object(task!['who_id.object'])) return;
      untracked(async () => { if (this.person()?.['id'] !== who) this.person.set(await this.api.get(task!['who_id.object'], who, ['first_name', 'name', 'phone', 'mobile', 'email'])); });
    });
  }

  people(): Named[] {
    const r = this.page.rec()!, one = r['contact_id'] != null ? [{ id: r['contact_id'], name: r['contact_id.name'] }] : [];
    return [...one, ...(this.page.related()?.find(l => l.object === 'opportunity_contact_role')?.records ?? []).map(x => ({ id: x['contact_id'], name: x['contact_id.name'] }))];
  }
  reached(): (Rec | undefined)[] { return [this.page.rec(), this.person()]; }
  subject(): Rec { return { what_id: this.page.rec()!['id'] }; }

  override word(value: unknown) { return does(value); }
  override stalls(span: string, days: number) { return t('record.quiet_why', 'No call, mail, meeting or note for {span}. At this stage a deal stalls after {n, plural, one {# day} other {# days}}.', { span, n: days }); }
  override list(l: RelatedList): List | undefined { return listed(l, super.list(l)!); }

  protected ways(name: string, ring = t('record.call', 'Call {name}', { name })): Way[] {
    const r = this.page.rec()!, phone = r['phone'] || r['mobile'], call = t('record.call', 'Call {name}', { name }), mail = t('record.email', 'Email {name}', { name });
    return [
      ...(phone ? [{ href: `tel:${phone}`, glyph: 'call' as const, word: t('record.call_word', 'Call'), label: call, long: ring, short: call, title: String(phone) }] : []),
      ...(r['email'] ? [{ href: `mailto:${r['email']}`, glyph: 'mail' as const, ...(this.page.writing() !== 'mail' && this.mail.unfinished(r['id']) ? { word: t('record.unfinished', 'Unfinished letter'), label: t('record.unfinished', 'Unfinished letter'), long: t('record.unfinished', 'Unfinished letter'), short: t('record.unfinished_short', 'Unfinished') } : { word: t('record.email_word', 'Email'), label: mail, long: mail, short: mail }), title: String(r['email']), run: this.page.may() ? () => this.page.writing.set('mail') : undefined }] : []),
    ];
  }

  override due(): Act | undefined {
    const wrote = this.talk.owed(), task = this.task(), r = this.page.rec();
    if (wrote && this.page.may()) return { key: 'reply', filled: true, glyph: 'reply', word: t('record.reply_to', 'Reply to {name}', { name: first(wrote) }), run: () => this.talk.answer() };
    if (!task) return undefined;
    const who = task['who_id'] === r?.['id'] ? r : this.person()?.['id'] === task['who_id'] ? this.person() : undefined, name = first(String(who?.['first_name'] ?? task['who_id.name'] ?? '')), phone = who?.['phone'] || who?.['mobile'];
    const act = { key: 'task', filled: true, about: `${task['subject']} · ${when(task['due_date'])}` }, type = String(task['type']).toLowerCase();
    if (type === 'call' && phone) return { ...act, glyph: 'call', word: t('record.call', 'Call {name}', { name }), href: `tel:${phone}` };
    if (type === 'email' && this.page.may()) return { ...act, glyph: 'mail', word: name ? t('record.email', 'Email {name}', { name }) : t('record.write_email', 'Write the email'), run: () => this.page.writing.set('mail') };
    return { ...act, glyph: 'task', word: String(task['subject']), link: ['/o', 'task', task['id']] };
  }

  override handing() {
    const r = this.page.rec()!, [[field, value]] = Object.entries(this.subject());
    this.open.set([]);
    this.moves.set(true);
    if (this.api.object('task') && r['owner_id'] != null) this.api.list('task', { scope: 'all', fields: ['subject'], limit: 200, filters: [{ field, op: '=', value }, { field: 'completed_at', op: 'blank' }, { field: 'owner_id', op: '=', value: r['owner_id'] }] })
      .then(p => this.open.set(p.records.map(x => x['id'])), () => this.open.set([]));
  }
  override hand() {
    const tasks = this.moves() ? this.open() : [];
    return async (owner: number) => { if (tasks.length) await this.many.bulk('task', tasks, { values: { owner_id: owner } }); };
  }
}
