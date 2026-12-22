import { HttpClient } from '@angular/common/http';
import { Service, inject } from '@angular/core';
import { firstValueFrom } from 'rxjs';
import { Api, type Rec } from '../../base/api';
import { SkillType } from '../support';

export interface RuleSkill { skill: number; minutes?: number }
export interface RoutingRule { id?: number; name: string; criteria: string; skills: RuleSkill[]; is_active: boolean }
export interface Load { id: number; skills: number[]; most_open: number | null; open: number; is_away: boolean }
export interface Routing { skills: SkillType[]; rules: RoutingRule[]; people: Load[] }
export interface ScoreRule { id?: number; name: string; criteria: string | null; activity: string | null; points: number; is_active: boolean }
export interface FormField { field: string; label: string; required: boolean }
export interface WebForm { id?: number; name: string; slug: string; object: string; fields: FormField[]; consent_text: string; thanks_text: string; campaign_id: number | null; owner_id?: number | null; owner_team_id?: number | null; is_active: boolean; link?: string; snippet?: string }
export interface Spread { records: number; scores: [number, number][]; touches: number[]; sampled: boolean }
export interface Scoring { rules: ScoreRule[]; activities: string[]; warm: number; hot: number }

@Service()
export class CrmSetup {
  private readonly http = inject(HttpClient);
  private readonly api = inject(Api);

  routing() { return firstValueFrom(this.http.get<Routing>('/api/setup/routing')); }
  saveSkillType(k: { id?: number; name: string; is_active?: boolean }) { return firstValueFrom(k.id ? this.http.patch<{ id: number }>(`/api/setup/skills/types/${k.id}`, k) : this.http.post<{ id: number }>('/api/setup/skills/types', k)); }
  saveSkill(k: { id?: number; skill_type_id?: number; name: string; is_active?: boolean; people?: number[] }) { return firstValueFrom(k.id ? this.http.patch<{ id: number }>(`/api/setup/skills/${k.id}`, k) : this.http.post<{ id: number }>('/api/setup/skills', k)); }
  setPersonRouting(person: number, r: { skills: number[]; most_open: number | null }) { return firstValueFrom(this.http.put(`/api/setup/people/${person}/routing`, r)); }
  saveRoutingRule(r: RoutingRule) { return firstValueFrom(r.id ? this.http.patch<{ id: number }>(`/api/setup/routing/rules/${r.id}`, r) : this.http.post<{ id: number }>('/api/setup/routing/rules', r)); }
  removeRoutingRule(id: number) { return firstValueFrom(this.http.delete(`/api/setup/routing/rules/${id}`)); }
  scoring() { return firstValueFrom(this.http.get<Scoring>('/api/setup/scoring')); }
  saveScoring(rules: ScoreRule[], warm?: number, hot?: number) { return firstValueFrom(this.http.put('/api/setup/scoring', { rules, warm, hot })); }
  spread(rules: ScoreRule[]) { return firstValueFrom(this.http.post<Spread>('/api/setup/scoring/spread', { rules })); }
  forms() { return firstValueFrom(this.http.get<WebForm[]>('/api/setup/forms')); }
  saveForm(f: WebForm) { return firstValueFrom(f.id ? this.http.patch<WebForm>(`/api/setup/forms/${f.id}`, f) : this.http.post<WebForm>('/api/setup/forms', f)); }
  removeForm(id: number) { return firstValueFrom(this.http.delete(`/api/setup/forms/${id}`)); }
  setLogo(image: Blob | null) { return firstValueFrom(image ? this.http.put<void>('/api/setup/company/logo', image) : this.http.delete<void>('/api/setup/company/logo')); }
  erasing(object: string, id: number) { return firstValueFrom(this.http.get<{ person: Rec; goes: Record<string, number>; stays: Record<string, number>; kinds: Record<string, number> }>(`/api/records/${object}/${id}/erase`)); }
  erase(object: string, id: number) { return firstValueFrom(this.http.post<{ done: boolean }>(`/api/records/${object}/${id}/erase`, {})).then(done => (this.api.catalog.reload(), done)); }
}

export function banded(s: Spread, warm: number, hot: number) {
  const sum = (from: number, to: number) => s.scores.reduce((n, [score, count]) => n + (score >= from && score < to ? count : 0), 0);
  return { cold: sum(-Infinity, warm), warm: sum(warm, hot), hot: sum(hot, Infinity) };
}

export function columns(s: Spread, by: number, top: number): number[] {
  const out: number[] = Array(Math.floor(top / by) + 1).fill(0);
  for (const [score, count] of s.scores) out[Math.max(0, Math.min(out.length - 1, Math.floor(score / by)))] += count;
  return out;
}
