import { HttpClient } from '@angular/common/http';
import { Service, inject } from '@angular/core';
import { firstValueFrom } from 'rxjs';
import { t } from './base/i18n';
import { Meaning } from './base/marks/marks';
import { RunDot } from './base/marks/marks-setup';

export type ProspectState = 'researching' | 'waiting' | 'sent' | 'replied' | 'discarded' | 'skipped';
export type Cue = 'waiting' | 'form' | 'booked' | 'quote' | 'replied' | 'stalled' | 'new_at_account' | 'untouched' | 'quiet';

/** One person a rep's agent works, as their Prospecting page shows them. */
export interface Prospect {
  id: number; person_id: number; object: string; name: string; title: string | null; company: string | null; to: string | null;
  state: ProspectState; cue: Cue | null; why: string; found: string; sources: string[]; subject: string; body: string; language: string;
  reply_to: number | null; sequence: string | null; sequence_id: number | null; stopped: string | null;
  user_id: number; through: string | null; created_at: string; updated_at: string; decided_at: string | null; url: string;
}
export interface Prospects { owner_id: number; playbook: boolean; counts: Partial<Record<ProspectState, number>>; people: Prospect[] }
export interface Playbook {
  id?: number; sells: string; buyers: string; problems: string; proof: string; tone: string; never: string; sources: string[];
  written_by?: number; written_through?: string; written_at?: string; approved_by?: number; approved_at?: string;
}
export interface Playbooks { in_use: Playbook | null; waiting: Playbook | null }
export interface SentOutreach { sent: number[]; refused: { id: number; why: string }[] }

/** Prospecting's calls, apart from Api so that only its pages load them. */
@Service()
export class ProspectingApi {
  private readonly http = inject(HttpClient);
  page(owner?: number) { return firstValueFrom(this.http.get<Prospects>('/api/prospecting', { params: owner ? { owner } : {} })); }
  change(id: number, subject: string, body: string) { return firstValueFrom(this.http.put(`/api/prospecting/${id}`, { subject, body })); }
  send(ids: number[]) { return firstValueFrom(this.http.post<SentOutreach>('/api/prospecting/send', { ids })); }
  discard(id: number) { return firstValueFrom(this.http.post(`/api/prospecting/${id}/discard`, {})); }
  playbook() { return firstValueFrom(this.http.get<Playbooks>('/api/prospecting/playbook')); }
  savePlaybook(p: Playbook) { return firstValueFrom(this.http.put<Playbooks>('/api/prospecting/playbook', p)); }
  decide(approve: boolean) { return firstValueFrom(this.http.post<Playbooks>('/api/prospecting/playbook/decide', { approve })); }
}

/** Each state in words, its place on the path (researched, drafted, sent, answered) and its colour's tone. */
export const states: Record<ProspectState, { word: () => string; dots: RunDot[]; tone: string }> = {
  researching: { word: () => t('prospect.state.researching', 'Researching'), dots: ['now', '', '', ''], tone: 'open' },
  waiting: { word: () => t('prospect.state.waiting', 'Waiting for you'), dots: ['ok', 'ok', 'now', ''], tone: 'new' },
  sent: { word: () => t('prospect.state.sent', 'Sent'), dots: ['ok', 'ok', 'ok', ''], tone: 'solved' },
  replied: { word: () => t('prospect.state.replied', 'Replied'), dots: ['ok', 'ok', 'ok', 'end'], tone: 'solved' },
  skipped: { word: () => t('prospect.state.skipped', 'Skipped'), dots: ['ok', 'skip', '', ''], tone: 'closed' },
  discarded: { word: () => t('prospect.state.discarded', 'Discarded'), dots: ['ok', 'ok', 'stop', ''], tone: 'closed' },
};
export const stateOrder: ProspectState[] = ['waiting', 'researching', 'sent', 'replied', 'skipped', 'discarded'];

/** Why now, in a few words, with its mark. */
export const cues: Record<Cue, { word: () => string; m?: Meaning }> = {
  waiting: { word: () => t('prospect.cue.waiting', 'Waits on your reply'), m: 'reply' },
  form: { word: () => t('prospect.cue.form', 'Sent a form'), m: 'web' },
  booked: { word: () => t('prospect.cue.booked', 'Booked a meeting'), m: 'booking' },
  quote: { word: () => t('prospect.cue.quote', 'Looked at a quote'), m: 'quote' },
  replied: { word: () => t('prospect.cue.replied', 'Wrote lately'), m: 'mail' },
  stalled: { word: () => t('prospect.cue.stalled', 'Their deal stalled') },
  new_at_account: { word: () => t('prospect.cue.new', 'New at an account with an open deal'), m: 'people' },
  untouched: { word: () => t('prospect.cue.untouched', 'Not contacted yet'), m: 'person' },
  quiet: { word: () => t('prospect.cue.quiet', 'Gone quiet') },
};

/** The line that hands prospecting to the person's own AI agent. */
export const prospectLine = (crm: string, skills = `${crm}/skills`) =>
  t('agent.line.prospect', 'Use the skill at {skill} to work my leads and contacts in the CRM at {crm} as a prospecting agent: research each, and leave me a short email to send.', { skill: `${skills}/crm-prospecting`, crm });
