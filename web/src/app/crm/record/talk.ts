import { computed, effect, inject, signal, untracked } from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { Router } from '@angular/router';
import { Api, Rec } from '../../base/api';
import { called, dayTime, moment, span, when } from '../../base/format';
import { t } from '../../base/i18n';
import type { Meaning } from '../../base/marks/marks';
import type { RecordView } from '../../base/record/kind';
import { Dial } from '../../base/shell/dial';
import { Filter, Item, Reading, TalkKind, Writing, keyOf, who } from '../../base/talk/kind';
import { Mail, MailApi, Who } from '../../mail-api';
import { SalesApi } from '../../sales-api';
import { Msg, Thread, ThreadView, owed } from '../thread';
import { Beside, Conversation, Later, Unsold } from './lines';
import type { Sold } from './sold';
import { Calling, Drafts, Eventing, Mailing, Tasking } from './writing';

export interface Talking { id: number; name: string; mails: number }

const kinds: Record<string, Meaning> = { call: 'call', meeting: 'meeting', email: 'mail', chat: 'chat', sms: 'chat', form: 'web' };
const waits = (r: Rec) => r['kind'] === 'email' && r['mail']?.delivery === 'waiting' && Date.parse(r['mail'].send_at ?? '') - Date.now() > 90_000;
const at = (r: Rec) => String(r['start_at'] ?? r['mail']?.send_at ?? r['due_date'] ?? '9');
const via = (r: Rec) => r['via'] && { ...r['via'], name: called(r['via'].name) };

export class SalesTalk extends TalkKind {
  override readonly hears = ['*', 'activity', 'task', 'event', 'sequence'];
  readonly drafts: Drafts;
  readonly threads = signal<Thread[]>([]);
  protected readonly api = inject(Api);
  protected readonly mail = inject(MailApi);
  private readonly sales = inject(SalesApi);
  private readonly router = inject(Router);
  private readonly signature = signal<string | undefined>(undefined);

  constructor(page: RecordView, readonly kind: Sold) {
    super(page);
    this.drafts = new Drafts(kind);
    effect(() => {
      const r = this.mail.retaken(), rec = page.rec(), th = r?.reply ? this.threads().find(th => th.thread().items.some(m => m.id === r.reply)) : undefined;
      if (!r || !rec || (r.reply && !th)) return;
      untracked(() => {
        if (!th && r.record !== rec['id']) return void this.router.navigate(['/o', r.object, r.record]);
        if (th) th.reopen(r.reply, r.open); else page.writing.set(r.open ? 'mail' : '');
        this.mail.retaken.set(undefined);
      });
    });
    inject(Dial).called.pipe(takeUntilDestroyed()).subscribe(number => {
      if (page.writing() || !page.may()) return;
      const whose = kind.reached().find(p => p && [p['phone'], p['mobile']].includes(number))?.['id'];
      this.drafts.called.set(kind.people().some(p => p.id === whose) ? whose : 0);
      page.writing.set('call');
    });
    effect(() => { if (!page.writing()) this.drafts.called.set(undefined); });
  }

  override filters(): Filter[] {
    const [note, change] = super.filters();
    return [note, { key: 'mail', word: t('timeline.mail', 'Mail'), glyph: 'mail', kinds: ['email'] }, { key: 'call', word: t('timeline.calls', 'Calls'), glyph: 'call', kinds: ['call'] },
      { key: 'meeting', word: t('timeline.meetings', 'Meetings'), glyph: 'event', kinds: ['meeting', 'event'] }, { key: 'task', word: t('timeline.tasks', 'Tasks'), glyph: 'task', kinds: ['task'] }, change];
  }
  override writes(): Writing[] {
    return [
      { key: 'mail', act: t('composer.write_mail', 'Write an email'), word: t('composer.k_mail', 'Email'), glyph: 'mail', part: Mailing },
      { key: 'call', act: t('composer.log_a_call', 'Log a call'), word: t('composer.k_call', 'Call'), glyph: 'call', part: Calling },
      { key: 'task', act: t('composer.add_a_task', 'Add a task'), word: t('composer.k_task', 'Task'), glyph: 'task', part: Tasking },
      { key: 'event', act: t('composer.add_an_event', 'Add an event'), word: t('composer.k_event', 'Event'), glyph: 'event', part: Eventing },
    ];
  }
  override deleted(i: Item) {
    return i.kind === 'call' ? t('timeline.deleted_call', 'Deleted the call. It’s in the Recycle Bin.') : i.kind === 'meeting' ? t('timeline.deleted_meeting', 'Deleted the meeting. It’s in the Recycle Bin.') : super.deleted(i);
  }
  override clear() {
    super.clear();
    this.drafts.clear();
  }
  override async reads(past: Rec[]) {
    if (this.signature() === undefined && past.some(r => r['mail'])) this.signature.set((await this.mail.signature().catch(() => '')).trim());
  }

  override lines(as: Reading) {
    const next = [...this.next()], lines = this.threaded(as), due = lines.filter(i => i.part && owed(i.of as ThreadView));
    for (const r of (this.past() ?? []).filter(waits)) next.splice(next.filter(x => at(x) <= at(r)).length, 0, r);
    return { next: [...due, ...next.map(r => this.line(r, as, true))], past: lines.filter(i => !due.includes(i)) };
  }
  private readonly due = computed(() => this.threaded().find(i => i.part && owed(i.of as ThreadView))?.of as ThreadView | undefined);
  owed() { return this.due()?.items.at(-1)!.who; }
  answer() { this.threads().find(th => owed(th.thread()))?.answer(); }

  readonly talking = computed<Talking[]>(() => {
    const found = new Map<number, Talking>();
    for (const r of this.past() ?? []) {
      const mail = r['mail'] as Mail | undefined;
      for (const w of mail ? new Map([...(mail.from ? [mail.from] : []), ...mail.to, ...mail.cc].map(w => [w.contact_id, w])).values() : []) {
        if (w.contact_id) found.set(w.contact_id, { id: w.contact_id, name: w.name, mails: (found.get(w.contact_id)?.mails ?? 0) + 1 });
      }
    }
    return [...found.values()].sort((a, b) => b.mails - a.mails);
  });

  private threaded(as?: Reading): Item[] {
    const past = this.past() ?? [], out: Item[] = [], threads = new Map<number, ThreadView>(), going = new Set(past.filter(waits).map(r => r['conversation_id'] as number));
    for (const r of past) {
      if (waits(r)) continue;
      if (r['kind'] !== 'email' || !r['mail']) { if (as) out.push(this.line(r, as)); continue; }
      const conversation = r['conversation_id'] as number, time = moment(r['at']), fresh = !!as?.fresh(r);
      let thread = threads.get(conversation);
      if (!thread) {
        thread = { conversation, subject: r['subject'] ?? '', items: [], reason: r['reason'] ?? '', via: via(r), time, going: going.has(conversation) };
        threads.set(conversation, thread);
        out.push({ key: `thread${conversation}`, id: conversation, kind: 'email', glyph: 'mail', title: '', time, part: Conversation, of: thread });
      }
      thread.items.unshift(this.msg(r, fresh));
      out.find(i => i.of === thread)!.fresh ||= fresh;
    }
    return out;
  }

  private msg(r: Rec, fresh = false): Msg {
    const mail = r['mail'] as Mail, out = r['direction'] === 'out', me = this.api.me(), from = mail.from?.name || mail.from?.address || '', signature = this.signature();
    const mine = out && (r['created_by'] === me?.id || mail.from?.user_id === me?.id), ours = (r['created_by.name'] as string | null) ?? from;
    const said = String(r['body'] ?? '').trimEnd(), body = mine && signature && said.endsWith(signature) ? said.slice(0, -signature.length).trimEnd() : said;
    return { id: r['id'], out, who: mine ? t('timeline.you', 'You') : (out ? ours : from) || t('timeline.someone', 'Someone'), face: mine ? me!.name : out ? ours : from, at: r['at'], time: moment(r['at']), body, url: r['url'] ?? undefined, mail, fresh };
  }

  private line(r: Rec, as: Reading, next = false): Item {
    const me = this.api.me(), here = this.page.rec()!['id'], line = { key: keyOf(r), id: r['id'], kind: r['kind'], fresh: as.fresh(r) };
    const about = r['what_id'] != null && r['what_id'] !== here && this.api.object(r['what_id.object']) ? { id: r['what_id'], object: r['what_id.object'], name: called(r['what_id.name']) } : undefined;
    if (waits(r)) {
      const m = this.msg(r), to = m.mail.to.map(w => w.name || w.address);
      return { ...line, glyph: 'send', title: r['subject'] || t('mail.no_subject', 'No subject'), tail: to.length ? t('mail.to', 'to {who}', { who: to[0] }) : '', time: t('mail.goes', 'Goes {when}', { when: dayTime(m.mail.send_at!, true) }), part: Later, of: m };
    }
    if (r['kind'] === 'task') {
      const whom = r['who_id'] != null && r['who_id'] !== here ? String(r['who_id.name'] ?? '') : '', type = String(r['type'] ?? ''), glyph = kinds[type.toLowerCase()];
      return { ...line, glyph: glyph ?? 'task', title: r['subject'], link: ['/o', 'task', r['id']], via: about, who: next && whom && !String(r['subject']).includes(whom.split(' ')[0]) ? whom : undefined,
        sort: glyph && (this.api.field('task', 'type')?.values?.find(v => v.value === type)?.label ?? type), time: next ? when(r['due_date']) : moment(r['at']), overdue: !!r['overdue'],
        by: next || this.api.cat()?.alone ? undefined : who(r['owner_id.name'], r['owner_id'], me?.id), tick: () => this.sales.complete(r['id']) };
    }
    if (r['kind'] === 'event') {
      const length = span((Date.parse(r['end_at']) - Date.parse(r['start_at'])) / 60_000), day = dayTime(r['start_at']);
      return { ...line, glyph: 'event', title: r['subject'], link: ['/o', 'event', r['id']], via: about, who: next && r['who_id'] !== here ? r['who_id.name'] : undefined, time: next ? day : `${day} · ${length}`,
        meta: next ? [length, ...(r['location'] ? [r['location']] : [])] : undefined, beside: Beside, of: { event: { url: r['meeting_url'] ?? null } } };
    }
    if (r['kind'] === 'change' && r['event'] === 'meeting') {
      const [was, ...words] = String(r['old_value']).split(' '), to = r['new_value'] as string | null, page = words.join(' ');
      return { ...line, glyph: 'event', time: moment(r['at']), title: page, whole: true, label: to ? t('timeline.meeting_moved', '{page} moved', { page }) : t('timeline.meeting_cancelled', '{page} cancelled', { page }),
        old: to ? dayTime(was) : undefined, now: dayTime(to ?? was), by: r['changed_by'] != null ? who(r['changed_by.name'], r['changed_by'], me?.id) : t('timeline.by_booker', 'By the customer, from their booking link') };
    }
    const base = as.view(r, next);
    if (r['kind'] === 'change') return base;
    const came = (r['attended'] as Who[] | null) ?? undefined, from = r['from'] as Who | undefined, chat = r['kind'] === 'chat', mine = chat ? !!from?.user_id && from.user_id === me?.id : !!came?.some(w => w.user_id === me?.id);
    const outside = chat ? (from && !from.user_id ? from : undefined) : came?.find(w => !w.user_id && w.address.includes('@')), taken = r['created_by'] == null && this.page.may() && (!!me?.is_admin || mine);
    if (chat) {
      return { ...base, glyph: 'chat', own: false, title: mine ? t('timeline.you', 'You') : from?.name || from?.address || t('timeline.someone', 'Someone'), quiet: r['subject'] ? t('timeline.in_channel', 'in {channel}', { channel: r['subject'] }) : undefined,
        by: undefined, time: moment(r['at']), files: r['attached'] ?? [], beside: r['url'] ? Beside : undefined, more: taken ? Unsold : undefined, of: { slack: r['url'], outside: outside?.address.includes('@') ? outside : undefined } };
    }
    return { ...base, glyph: kinds[r['kind']] ?? 'note', own: base.own && ['note', 'call', 'meeting'].includes(r['kind']), internal: r['kind'] === 'note' && r['via']?.object === 'case', tail: r['outcome'] ? String(r['outcome']).toLowerCase() : undefined,
      beside: came ? Beside : undefined, more: r['kind'] === 'meeting' && came && taken ? Unsold : undefined, of: { came, outside } };
  }
}
