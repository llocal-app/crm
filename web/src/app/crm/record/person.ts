import { Component, inject, input, signal } from '@angular/core';
import { RouterLink } from '@angular/router';
import { Api, Rec } from '../../base/api';
import { dayTime, first } from '../../base/format';
import { t } from '../../base/i18n';
import { Glyph } from '../../base/marks/marks';
import type { RelatedList } from '../../base/record/api';
import { Act, Doing, List, RecordView } from '../../base/record/kind';
import type { Item, Reading } from '../../base/talk/kind';
import { Enrolment, MailApi } from '../../mail-api';
import { Toasts } from '../../ui';
import { Running } from './lines';
import { Sold } from './sold';
import { SalesTalk } from './talk';

@Component({
  selector: 'app-in-sequences',
  imports: [Glyph, RouterLink],
  host: { style: 'display:contents' },
  template: `
    @if (kind().enrolments().length) {
      <section class="card seqs" [attr.aria-label]="t('record.sequences', 'Sequences')">
        <div class="card-h"><h2>{{ t('record.sequences', 'Sequences') }}</h2></div>
        @for (n of kind().enrolments(); track n.id) {
          <div class="rel-row seq-row">
            <app-i m="send" [s]="18" />
            <a [routerLink]="['/sequences']" [queryParams]="{ id: n.sequence_id }"><span class="t">{{ n.sequence }}</span><span class="m">{{ at(n) }}</span></a>
            @if (n.state === 'active' && (n.user_id === api.me()?.id || api.admin())) {<button type="button" class="btn quiet sm end" [attr.aria-label]="t('record.sequence_stop_for', 'Stop {sequence} for {name}', { sequence: n.sequence, name: kind().page.title() })" (click)="stop(n)">{{ t('record.sequence_stop', 'Stop') }}</button>}
          </div>
        }
      </section>
    }
  `,
})
class InSequences {
  readonly kind = input.required<Person>();
  protected readonly api = inject(Api);
  protected readonly t = t;

  protected at(n: Enrolment) {
    if (n.state === 'finished') return t('record.sequence_finished', 'Finished, {n, plural, one {# step} other {# steps}}', { n: n.steps });
    if (n.stop_reason === 'booked' && n.meeting) return n.meeting.cancelled ? t('record.sequence_booked_cancelled', 'Booked a meeting at step {at} of {of}, since cancelled', { at: Math.max(1, n.steps_done), of: n.steps })
      : t('record.sequence_booked', 'Booked a meeting for {when} at step {at} of {of}', { when: dayTime(n.meeting.start_at), at: Math.max(1, n.steps_done), of: n.steps });
    if (n.state === 'stopped') return t('record.sequence_stopped', '{why, select, replied {Replied} bounced {Bounced} booked {Booked a meeting} unsubscribed {Unsubscribed} support_mailbox {Its address became a support mailbox} other {Stopped by hand}} at step {at} of {of}', { why: n.stop_reason ?? '', at: Math.max(1, n.steps_done), of: n.steps });
    if (n.held) return t('sequences.held', 'Held: its first mail waits on Prospecting');
    return n.next_at ? t('record.sequence_next', 'Step {at} of {of} · {when}', { at: Math.min(n.steps_done + 1, n.steps), of: n.steps, when: dayTime(n.next_at) }) : t('record.sequence_at', 'Step {at} of {of}', { at: Math.min(n.steps_done + 1, n.steps), of: n.steps });
  }
  protected stop(n: Enrolment) { return this.kind().stop(n, t('record.sequence_stopped_toast', 'Stopped {sequence} for {name}', { sequence: n.sequence, name: this.kind().page.title() })); }
}

class PersonTalk extends SalesTalk {
  constructor(page: RecordView, private readonly person: Person) { super(page, person); }
  override async reads(past: Rec[]) {
    this.person.enrolled();
    await super.reads(past);
  }
  override lines(as: Reading) {
    const { next, past } = super.lines(as);
    return { next: [...this.person.enrolments().filter(n => n.state === 'active').map((n): Item => ({ key: `sequence${n.id}`, id: n.id, kind: 'sequence', glyph: 'send', title: n.sequence, time: '', part: Running, of: n })), ...next], past };
  }
}

export class Person extends Sold {
  private readonly mail = inject(MailApi);
  private readonly toasts = inject(Toasts);
  override readonly talk: PersonTalk = new PersonTalk(this.page, this);
  override readonly leads = false;
  override readonly side = InSequences;
  readonly enrolments = signal<Enrolment[]>([]);
  protected get mine() { return { object: this.page.object(), id: this.page.rec()!['id'] as number }; }

  async enrolled() { const { object, id } = this.mine; this.enrolments.set(await this.mail.enrolments(object, id).catch(() => [])); }
  async stop(n: Enrolment, said: string) {
    try {
      await this.mail.stop(n.id);
      this.toasts.show(said);
      await this.enrolled();
    } catch (e) { this.talk.refused(e); }
  }

  override quiet() { const fields = ['title', 'company']; return { fields: fields.filter(n => this.api.field(this.page.object(), n)), text: this.saying(fields).join(' · ') }; }
  override known() { return ['first_name', 'last_name', 'status']; }
  override reach() { const r = this.page.rec()!; return this.ways(first(String(r['first_name'] ?? r['name'] ?? ''))); }
  override people() { return [{ id: this.mine.id, name: this.page.title() }]; }
  override subject() { return { who_id: this.mine.id }; }

  override menu(): Doing[] {
    const { object, id } = this.mine, may = this.page.may(), out = this.api.field(object, 'has_opted_out_of_email'), r = this.page.rec()!;
    return [
      ...(may ? [{ glyph: 'send' as const, word: t('record.add_to_sequence', 'Add to a sequence'), link: ['/sequences'], query: { people: id } }] : []),
      ...this.fills(),
      ...(may && out ? [{ glyph: 'blocks' as const, word: out.label, on: !!r['has_opted_out_of_email'], run: () => this.optOut(r, out.label) }] : []),
      ...(this.api.admin() ? [{ glyph: 'hidden' as const, word: t('record.erase', 'Erase for a privacy request'), at: 'last' as const, link: ['/setup/erase'], query: { object, id } }] : []),
    ];
  }
  protected fills(): Doing[] { return []; }

  private async optOut(was: Rec, label: string) {
    const field = 'has_opted_out_of_email', on = !was[field], name = this.page.title();
    try {
      this.page.took(await this.api.change(this.page.object(), was['id'], { [field]: on }, { [field]: was[field] ?? false }));
      this.toasts.show(on ? t('record.opted_out', '{label} is on: no mail goes to {name}', { label, name }) : t('record.opted_in', '{label} is off: {name} can be mailed again', { label, name }));
    } catch (e) { this.talk.refused(e); }
  }
}

export class Contact extends Person {
  private readonly parts = signal<Rec[]>([]);

  override async load(rec: Rec) {
    const parts = this.api.object('opportunity_contact_role') ? (await this.api.list('opportunity_contact_role', { filters: [{ field: 'contact_id', op: '=', value: rec['id'] }], fields: ['opportunity_id', 'role'], limit: 5 })).records : [];
    return () => this.parts.set(parts);
  }
  override list(l: RelatedList): List | undefined {
    const list = super.list(l);
    return l.object === 'opportunity_contact_role' ? { ...list!, label: this.api.object('opportunity')?.plural_label ?? list!.label, records: this.parts() } : list;
  }
  override also(acts: Act[]): Act[] {
    const call = acts.some(a => a.filled) ? undefined : this.reach().find(b => b.glyph === 'call');
    return call ? [{ key: 'call', filled: true, glyph: 'call', word: call.label, href: call.href }, ...acts] : acts;
  }
}
