import { HttpClient } from '@angular/common/http';
import { Service, inject } from '@angular/core';
import { firstValueFrom } from 'rxjs';
import { Api, Catalog, Field, Rec, Section, Value, refusal } from '../api';
import { RunDot } from '../marks/marks-setup';
import { list } from '../format';
import { SkillType } from '../../crm/support';
import { t } from '../i18n';

export interface Rights { create: boolean; read: boolean; edit: boolean; delete: boolean; view_all: boolean; modify_all: boolean }
export interface FieldRef { object: string; field: string; label: string; of: string; type: string; seen_by?: string[] }
export interface ObjectAccess {
  object: string; label: string; default_access: string; parent_field?: string; rights: Record<string, Rights>; fields: Record<string, Record<string, string>>; teams: number[];
  hidden_with: Record<string, Record<string, FieldRef>>;
  worked_from: Record<string, FieldRef[]>;
  others: Record<string, Others>;
}
export interface Others { read: boolean; edit: boolean; delete: boolean }
export interface Member { id: number; name: string; email: string; is_owner: boolean; gone_at: string | null; roles: string[]; teams: number[]; records?: number; seen_at?: string | null }
export interface Team { id: number; name: string; members: number[]; objects: string[] }
export interface RuleSkill { skill: number; minutes?: number }
export interface RoutingRule { id?: number; name: string; criteria: string; skills: RuleSkill[]; is_active: boolean }
export interface Load { id: number; skills: number[]; most_open: number | null; open: number; is_away: boolean }
export interface Routing { skills: SkillType[]; rules: RoutingRule[]; people: Load[] }
export interface Role { name: string; title: string; about: string; default?: boolean }
export interface AgentStep { key: 'data' | 'mail' | 'chat' | 'zoom' | 'team'; done: boolean; by?: string; at?: string | null; people?: number; skills: string[] }
export interface AgentSetup { version: string; address: string; skills: string; zip: string; sealing: boolean; steps: AgentStep[] }
export interface AccessSettings { alone: boolean; people_at: 'llocal' | 'here'; roles: Role[]; people: Member[]; teams: Team[]; objects: ObjectAccess[] }
export interface Need { field: string; is_blocking: boolean }
export interface SetupStage { id: number; name: string; category: string; probability?: number; forecast_category?: string; guidance?: string; stall_days?: number; is_active: boolean; needs?: Need[]; open?: number }
export interface SetupPipeline { id: number; object: string; name: string; is_default?: boolean; is_active: boolean; stages: SetupStage[]; fields?: string[] }
export interface Storage { database_bytes: number; files_bytes: number; files: number; room_bytes: number; objects: { object: string; label: string; count: number }[] }
export interface AuditLine { id: number; changed_at: string; user_id: number | null; 'user_id.name': string | null; through: string | null; area: string; operation: string; target: string; detail: unknown; folded?: boolean }
export interface Waiting { id: number; kind: 'field' | 'object'; object: string; name: string; label: string; type?: string; removed_at: string; goes_at: string }
export interface Checked { gives?: string; pos?: number; error?: string; sample?: string | number | boolean; sample_of?: string }
export interface Conversion { in_place: boolean; values: number; lost: number; examples: { value: unknown; count: number }[]; picklist_values?: string[] }
export interface Hours { weekday: number; from_minute: number; to_minute: number }
export interface Company { name: string; currency: string; currency_digits: number; time_zone: string; fiscal_year_month: number; quote_terms: string; hours: Hours[]; document_address: string; document_phone: string; document_email: string; document_tax_number: string; tax_rate: number; has_logo: boolean }
export interface ScoreRule { id?: number; name: string; criteria: string | null; activity: string | null; points: number; is_active: boolean }
export interface FormField { field: string; label: string; required: boolean }
export interface WebForm { id?: number; name: string; slug: string; object: string; fields: FormField[]; consent_text: string; thanks_text: string; campaign_id: number | null; owner_id?: number | null; owner_team_id?: number | null; is_active: boolean; link?: string; snippet?: string }
export interface FieldSpec {
  object: string; label: string; type: string; name?: string; help?: string; lookup?: string; on_delete?: string; values?: Partial<Value>[]; formula?: string; formula_type?: string;
  rollup?: { fn: string; object: string; lookup: string; field?: string; filter?: string }; default_value?: string; format?: string;
  is_required?: boolean; is_unique?: boolean; is_tracked?: boolean; is_indexed?: boolean; controlling_field?: string;
}
export interface ObjectSpec { label: string; plural_label: string; name_label?: string; name_format?: string; tab?: string }

export interface Spread { records: number; scores: [number, number][]; touches: number[]; sampled: boolean }
export interface Scoring { rules: ScoreRule[]; activities: string[]; warm: number; hot: number }
export interface About { version?: string; revision?: string; built_at?: string; kit?: string }

export interface Detail {
  field?: string; value?: unknown; days?: number; hour?: number; minute?: number; form?: number;
  kinds?: string[]; words?: string[]; at_least?: number; metric?: string; warning?: boolean;
}
export interface Step {
  do: string; if?: string; on?: string; object?: string; values?: Record<string, unknown>; template?: number; to?: string;
  user?: number; owner?: boolean; manager?: boolean; team?: number; role?: string; round?: number; message?: string; days?: number; hours?: number; until?: string; webhook?: number;
  how?: 'turn' | 'fewest'; skills?: number[];
  holds?: string; open_hours?: boolean; slack?: string; slack_name?: string; slack_private?: boolean; teams?: number; in_slack?: boolean; sequence?: number;
  once_per?: 'hour' | 'day' | 'week';
}
export interface FlowSpec {
  id?: number; name: string; object?: string; trigger: string; trigger_detail: Detail; criteria: string; steps: Step[];
  runs?: 'each' | 'once' | 'day' | 'week'; stop_when?: string; run_by?: string[];
}
export interface FlowVersion extends FlowSpec { number: number; created_at: string; 'created_by.name': string | null; problems?: string[] }
export interface Flow {
  id: number; name: string; object?: string; template: string | null; is_active: boolean; live_version: number | null; latest_version: number; trigger: string;
  last_run_at: string | null; last_run_state: string | null; last_run_error: string | null; failed_last_day: number; waiting_runs: number; versions?: FlowVersion[];
}
export interface Done {
  step: number; at: string; did?: string; error?: string; fix?: string; ms: number; record_id?: number; waiting?: string; answer?: string; object?: string; name?: string; held?: string;
  delivery_id?: number; sent?: { state: Delivery['state']; tries: number; status: number | null; next_at: string | null };
}
export interface Run {
  id: number; flow_id: number; flow: string; version: number; record_id: number | null; object?: string; name?: string; state: 'running' | 'waiting' | 'done' | 'failed' | 'stopped';
  next_step: number; step_count: number; wake_at: string | null; approval_id: number | null; error?: string; fix?: string; can_retry: boolean; retry_blocked?: string; started_at: string; ended_at: string | null; steps: Done[];
  trigger: string; cause: { hand?: boolean; item?: number; kind?: string; words?: string[]; count?: number; metric?: string; warning?: boolean; form?: number; event?: string }; changed: string[]; 'started_by.name': string | null;
}
export interface Work { runs_by_itself: boolean; ticked_at: string | null; due: number; later: number; gave_up: number; kinds: { what: string; count: number; due: number; next_at: string; ran_at: string | null }[] }
export interface Stuck { id: number; kind: string; what: string; about: string; error: string; tries: number; failed_at: string; clash?: { field: string; plural: string; value: string; records: { id: number; object: string; name: string }[] } }
export interface SlackChannel { id: string; name: string; is_private: boolean; is_shared: boolean }
export interface SlackRoom {
  id: string; kind: 'shared' | 'internal' | 'mpim'; name: string; is_private: boolean; is_member: boolean; reads: boolean;
  account_id: number | null; 'account_id.name': string | null; reason: 'domain' | 'put' | 'off' | null; outside: string[];
  kept: number; read_at: string | null; filling: boolean; error: string; checked_at: string | null;
}
export interface SlackReading { ready: boolean; lacks: string[]; rooms: SlackRoom[] }
export interface AlertLine {
  id: number; record_id: number | null; object: string | null; 'record_id.name': string | null; flow_id: number | null; 'flow_id.name': string | null;
  sent_by: number | null; 'sent_by.name': string | null; through: string | null; to_id: string; to_name: string; state: 'sent' | 'failed' | 'held'; error: string; sent_at: string; slack_url: string | null;
}
export interface AlertLog { lines: AlertLine[]; failed_last_day: number; more: boolean }
export interface Webhook {
  id: number; name: string; url: string; is_active: boolean; created_at: string; used_by?: number; called_at?: string; call_error?: string;
  failing_since?: string; paused_at?: string; waiting: number; sends: string[];
}
export interface Delivery {
  id: number; ref: string; about: string; flow_run_id: number | null; flow_id: number | null; record_id: number | null; object?: string; name?: string;
  state: 'sent' | 'waiting' | 'held' | 'failed'; tries: number; status: number | null; error?: string; created_at: string; tried_at: string | null; next_at: string | null;
}
export interface Mapped { field: string; from?: string; value?: unknown }
export interface InboundSpec { name: string; object: string; mode: 'create' | 'update' | 'upsert'; key_field: string; mapping: Mapped[]; role: string; signature_header: string; secret?: string }
export interface Inbound extends InboundSpec { id: number; created_at: string; arrived_at: string | null; last_day: Record<string, number> | null }
export interface Trial { values: { field: string; label: string; value: unknown; shown: string }[]; outcome: 'made' | 'changed' | 'refused'; record_id?: number; name?: string; said?: { Field: string; Text: string }[] }
export interface Arrival { id: number; arrived_at: string; outcome: 'made' | 'changed' | 'refused'; record_id: number | null; object?: string; name?: string; said?: string; body: string }
export interface MachineKey { id: number; name: string; role: string; hint: string; created_at: string; 'created_by.name': string | null; used_at: string | null }

export interface Kinds { records: number; activities: number; files: number }
export interface ImportTally { rows: number; staged: number; made: number; updated: number; unchanged: number; merged: number; skipped: number; refused: number; of: Kinds; done: Kinds }
export interface Made { object: string; field?: string; label: string }
export const plainName = (name: string) => {
  const s = name.replace(/__c$/, '').replace(/_/g, ' ').replace(/([a-z])([A-Z])/g, '$1 $2').toLowerCase().trim();
  return s.charAt(0).toUpperCase() + s.slice(1);
};
export interface ImportRun {
  id: number; kind: 'bundle' | 'spreadsheet' | 'salesforce' | 'hubspot' | 'zendesk' | 'sample'; source: string; file_name: string; state: 'receiving' | 'mapping' | 'ready' | 'loading' | 'checking' | 'done' | 'failed' | 'undone';
  is_dry_run: boolean; has_flows_on: boolean; received_bytes: number; total_bytes: number; error?: string; started_at: string; finished_at: string | null;
  is_reading?: boolean; is_undoing?: boolean; undo_until?: string; progress?: ImportTally; line?: string;
  phase?: 'records' | 'links' | 'files' | 'setup'; is_tried?: boolean; stuck_job?: number; failed_in?: 'receiving' | 'loading' | 'checking';
  undo?: { removed: number; items: number; files: number; kept: number; line: string; kept_line?: string; stayed?: { object: string; record_id: number; name: string; why: 'changed' | 'pointed at' }[];
    undone_at?: string; restored?: number; touched?: number; made?: Made[]; setup?: number };
  pulled?: { object: string; label?: string; to?: string; fetched: number; total: number | null; is_done: boolean }[]; waiting?: string; since_at?: string; has_token?: boolean; is_key_refused?: boolean;
  is_pull?: boolean; from?: string;
}
export type Vendor = 'salesforce' | 'hubspot' | 'zendesk';
export interface Credentials { address?: string; client_id?: string; secret?: string; email?: string; token?: string }
export interface Match { source_object: string; source_id: string; name: string; record_id: number; record_name: string; from: string; why: 'id' | 'domain' | 'name'; field?: string; is_same: boolean | null }
export interface FieldMap { source: string; to: string; make?: boolean; values?: Record<string, string>; type?: string; label?: string; seen?: string[]; problem?: string; note?: string; adds?: string[]; no_match?: boolean; missing?: string[];
  nearest?: Record<string, string>; by?: string }
export interface Needed { field: string; label: string; stage?: string; rows: number }
export interface ObjectMap {
  source: string; to: string; make?: boolean; label?: string; plural?: string; duplicates?: string; fill?: '' | 'replace'; defaults?: Record<string, string>; suggest?: boolean;
  fields: FieldMap[]; count: number; said?: number; unread?: number; problem?: string; note?: string; here?: number; needs?: Needed[]; matched?: 'id' | 'identity';
  not_read?: string;
}
export interface UserMap { source: string; name: string; email?: string; to?: number; is_matched?: boolean; matched_by?: 'email' | 'name'; records: number; is_team?: boolean }
export interface Mapping { objects: ObjectMap[]; users: UserMap[] }
export interface Automation { id?: string; name: string; kind: string; object?: string; does: string; is_active?: boolean; draft?: { kind: string; object: string }; note?: string }
export interface ImportPlan { run: ImportRun; mapping: Mapping; is_kept: boolean; problems: number; rows: number; of: Kinds; need_bytes: number; free_bytes: number; runs_by_itself: boolean; made?: Made[]; not_moved: Automation[]; drafted?: Record<number, string>; earlier?: { source: string; started_at: string }[] }
export interface CheckObject { source: string; object: string; said: number; rows: number; made: number; updated: number; unchanged: number; merged: number; skipped: number; refused: number; came: number; look: number; twice?: number; twice_joined?: number; records: number }
export interface Pair { field: string; label: string; source_field: string; there: unknown; here: unknown; is_same: boolean; there_id?: string; is_kept?: boolean; is_filled?: boolean }
export interface Sampled { object: string; source: string; source_id: string; record_id: number; name: string; fields: Pair[] }
export interface Noted { object: string; source_id: string; name?: string; note: string; to?: string; fields?: string[]; values?: Record<string, unknown> }
export interface Changed { object: string; source: string; source_id: string; record_id?: number; name: string; fields: Pair[] }
export interface Landed { source_id: string; name: string; state: string; record_id?: number; note?: string; row: number }
export interface EmptyLink { source_object: string; source_id: string; name: string; record_id?: number; field: string; to: string }
export interface ImportCheck {
  line: string; is_trial?: boolean; total: number; came: number; records: number; look: number; differ: number; objects: CheckObject[];
  pipeline?: { object: string; stage: string; there: number; here: number; count: number }[]; sums?: { object: string; field: string; label: string; there: number; here: number }[];
  samples?: Sampled[]; owners: { matched: number; of: number }; empty_lookups: number; touched?: number; merged?: Noted[]; refused?: Noted[]; changes?: Changed[]; changed?: number; checked_at: string;
}

@Service()
export class SetupApi {
  private readonly http = inject(HttpClient);
  private readonly api = inject(Api);

  private async changed<T>(call: Promise<T>): Promise<T> {
    const out = await call;
    this.api.catalog.reload();
    return out;
  }

  catalogAs(role: string) { return firstValueFrom(this.http.get<Catalog>('/api/catalog', { params: { as_role: role } })); }
  access() { return firstValueFrom(this.http.get<AccessSettings>('/api/setup/access')); }
  agent() { return firstValueFrom(this.http.get<AgentSetup>('/api/setup/agent')); }
  recordsAs(role: string, object: string, params: Record<string, string>) { return firstValueFrom(this.http.get<{ records: Record<string, any>[] }>(`/api/records/${object}`, { params: role ? { ...params, as_role: role } : params })); }
  relatedAs(role: string, object: string, id: number) { return firstValueFrom(this.http.get<{ object: string; field: string; label: string }[]>(`/api/records/${object}/${id}/related`, { params: { as_role: role } })); }
  setObjectAccess(object: string, body: { default_access?: string; rights?: Record<string, Partial<Rights>> }) { return this.changed(firstValueFrom(this.http.patch(`/api/setup/access/objects/${object}`, body))); }
  setFieldAccess(object: string, field: string, roles: Record<string, string>) { return this.changed(firstValueFrom(this.http.patch(`/api/setup/access/fields/${object}/${field}`, { roles }))); }
  setTeamObjects(team: number, objects: string[]) { return this.changed(firstValueFrom(this.http.patch(`/api/setup/access/teams/${team}`, { objects }))); }

  makeObject(spec: ObjectSpec) { return this.changed(firstValueFrom(this.http.post<{ name: string }>('/api/setup/objects', spec))); }
  changeObject(object: string, patch: Record<string, string>) { return this.changed(firstValueFrom(this.http.patch(`/api/setup/objects/${object}`, patch))); }
  removeObject(object: string) { return this.changed(firstValueFrom(this.http.delete(`/api/setup/objects/${object}`))); }
  restoreObject(object: string) { return this.changed(firstValueFrom(this.http.post(`/api/setup/objects/${object}/restore`, {}))); }
  makeField(spec: FieldSpec) { return this.changed(firstValueFrom(this.http.post<Field>('/api/setup/fields', spec))); }
  changeField(object: string, field: string, patch: Record<string, unknown>) { return this.changed(firstValueFrom(this.http.patch(`/api/setup/fields/${object}/${field}`, patch))); }
  removeField(object: string, field: string) { return this.changed(firstValueFrom(this.http.delete(`/api/setup/fields/${object}/${field}`))); }
  restoreField(id: number) { return this.changed(firstValueFrom(this.http.post(`/api/setup/fields/${id}/restore`, {}))); }
  conversion(object: string, field: string, to: string) { return firstValueFrom(this.http.get<Conversion>(`/api/setup/fields/${object}/${field}/type`, { params: { to } })); }
  changeType(object: string, field: string, type: string) { return this.changed(firstValueFrom(this.http.put<Field>(`/api/setup/fields/${object}/${field}/type`, { type }))); }
  saveSections(object: string, sections: Section[]) { return this.changed(firstValueFrom(this.http.put(`/api/setup/sections/${object}`, { sections }))); }
  removed() { return firstValueFrom(this.http.get<Waiting[]>('/api/setup/removed')); }

  routing() { return firstValueFrom(this.http.get<Routing>('/api/setup/routing')); }
  saveSkillType(k: { id?: number; name: string; is_active?: boolean }) { return firstValueFrom(k.id ? this.http.patch<{ id: number }>(`/api/setup/skills/types/${k.id}`, k) : this.http.post<{ id: number }>('/api/setup/skills/types', k)); }
  saveSkill(k: { id?: number; skill_type_id?: number; name: string; is_active?: boolean; people?: number[] }) { return firstValueFrom(k.id ? this.http.patch<{ id: number }>(`/api/setup/skills/${k.id}`, k) : this.http.post<{ id: number }>('/api/setup/skills', k)); }
  setPersonRouting(person: number, r: { skills: number[]; most_open: number | null }) { return firstValueFrom(this.http.put(`/api/setup/people/${person}/routing`, r)); }
  saveRoutingRule(r: RoutingRule) { return firstValueFrom(r.id ? this.http.patch<{ id: number }>(`/api/setup/routing/rules/${r.id}`, r) : this.http.post<{ id: number }>('/api/setup/routing/rules', r)); }
  removeRoutingRule(id: number) { return firstValueFrom(this.http.delete(`/api/setup/routing/rules/${id}`)); }

  check(object: string, formula: string, gives = '', rule = false) { return firstValueFrom(this.http.post<Checked>('/api/setup/formula', { object, formula, gives, rule })); }
  saveRule(object: string, rule: { id?: number; name: string; criteria: string; message: string; field?: string; is_active?: boolean }) { return this.changed(firstValueFrom(this.http.post<{ id: number }>(`/api/setup/rules/${object}`, rule))); }
  removeRule(id: number) { return this.changed(firstValueFrom(this.http.delete(`/api/setup/rules/${id}`))); }
  tryRule(object: string, criteria: string, id: number) { return firstValueFrom(this.http.post<{ refuses: boolean }>(`/api/setup/rules/${object}/try`, { criteria, id })); }

  pipelines(object: string) { return firstValueFrom(this.http.get<SetupPipeline[]>(`/api/setup/pipelines/${object}`)); }
  savePipeline(p: Partial<SetupPipeline>) { return this.changed(firstValueFrom(this.http.put<{ id: number }>('/api/setup/pipelines', p))); }

  erasing(object: string, id: number) { return firstValueFrom(this.http.get<{ person: Rec; goes: Record<string, number>; stays: Record<string, number>; kinds: Record<string, number> }>(`/api/records/${object}/${id}/erase`)); }
  erase(object: string, id: number) { return this.changed(firstValueFrom(this.http.post<{ done: boolean }>(`/api/records/${object}/${id}/erase`, {}))); }
  company() { return firstValueFrom(this.http.get<Company>('/api/setup/company')); }
  setLogo(image: Blob | null) { return firstValueFrom(image ? this.http.put<void>('/api/setup/company/logo', image) : this.http.delete<void>('/api/setup/company/logo')); }
  setCompany(c: Company) { return this.changed(firstValueFrom(this.http.put<Company>('/api/setup/company', c))); }
  storage() { return firstValueFrom(this.http.get<Storage>('/api/setup/storage')); }
  audit(before = 0) { return firstValueFrom(this.http.get<AuditLine[]>('/api/setup/audit', { params: before ? { before } : {} })); }
  scoring() { return firstValueFrom(this.http.get<Scoring>('/api/setup/scoring')); }
  saveScoring(rules: ScoreRule[], warm?: number, hot?: number) { return firstValueFrom(this.http.put('/api/setup/scoring', { rules, warm, hot })); }
  spread(rules: ScoreRule[]) { return firstValueFrom(this.http.post<Spread>('/api/setup/scoring/spread', { rules })); }
  about() { return firstValueFrom(this.http.get<About>('/api/setup/about')); }

  flows() { return firstValueFrom(this.http.get<Flow[]>('/api/setup/flows')); }
  flow(id: number) { return firstValueFrom(this.http.get<Flow>(`/api/setup/flows/${id}`)); }
  saveFlow(spec: FlowSpec) { return firstValueFrom(this.http.post<Flow>('/api/setup/flows', spec)); }
  switchFlow(id: number, on: boolean, version = 0) { return firstValueFrom(this.http.post<Flow>(`/api/setup/flows/${id}/switch`, { on, version })); }
  tryFlow(spec: FlowSpec, record_id: number) { return firstValueFrom(this.http.post<Done[]>('/api/setup/flows/try', { ...spec, record_id })); }
  runs(flow: number, limit = 20) { return firstValueFrom(this.http.get<Run[]>(`/api/setup/flows/${flow}/runs`, { params: { limit } })); }
  retryRun(id: number) { return firstValueFrom(this.http.post<Run>(`/api/setup/runs/${id}/retry`, {})); }
  work() { return firstValueFrom(this.http.get<Work>('/api/setup/work')); }
  runNow() { return firstValueFrom(this.http.post<{ worked: number; more: boolean }>('/api/setup/work/run', {})); }
  gaveUp() { return firstValueFrom(this.http.get<Stuck[]>('/api/setup/jobs')); }
  retryJob(id: number) { return firstValueFrom(this.http.post(`/api/setup/jobs/${id}/retry`, {})); }
  templates() { return firstValueFrom(this.http.get<{ id: number; name: string; object?: string }[]>('/api/setup/templates')); }
  webhooks() { return firstValueFrom(this.http.get<Webhook[]>('/api/setup/webhooks')); }
  saveWebhook(name: string, url: string) { return firstValueFrom(this.http.post<{ id: number; secret: string }>('/api/setup/webhooks', { name, url })); }
  removeWebhook(id: number) { return firstValueFrom(this.http.delete(`/api/setup/webhooks/${id}`)); }
  deliveries(hook: number, before?: number) { return firstValueFrom(this.http.get<Delivery[]>(`/api/setup/webhooks/${hook}/deliveries`, { params: before ? { before, limit: 20 } : { limit: 20 } })); }
  resend(id: number) { return firstValueFrom(this.http.post(`/api/setup/deliveries/${id}/resend`, {})); }
  startWebhook(id: number) { return firstValueFrom(this.http.post(`/api/setup/webhooks/${id}/start`, {})); }
  sendChanges(id: number, objects: string[]) { return firstValueFrom(this.http.post<{ flows: number[] }>(`/api/setup/webhooks/${id}/changes`, { objects })); }
  inbound() { return firstValueFrom(this.http.get<Inbound[]>('/api/setup/inbound')); }
  saveInbound(spec: InboundSpec, id?: number) { return firstValueFrom(id ? this.http.put<{ id: number }>(`/api/setup/inbound/${id}`, spec) : this.http.post<{ id: number; address: string }>('/api/setup/inbound', spec)); }
  removeInbound(id: number) { return firstValueFrom(this.http.delete(`/api/setup/inbound/${id}`)); }
  newAddress(id: number) { return firstValueFrom(this.http.post<{ id: number; address: string }>(`/api/setup/inbound/${id}/address`, {})); }
  inboundLog(id: number, before?: number) { return firstValueFrom(this.http.get<Arrival[]>(`/api/setup/inbound/${id}/log`, { params: before ? { before, limit: 20 } : { limit: 20 } })); }
  tryInbound(spec: InboundSpec, sample: unknown) { return firstValueFrom(this.http.post<Trial>('/api/setup/inbound/try', { ...spec, sample })); }
  keys() { return firstValueFrom(this.http.get<MachineKey[]>('/api/setup/keys')); }
  makeKey(name: string, role: string) { return firstValueFrom(this.http.post<{ id: number; key: string; api: string }>('/api/setup/keys', { name, role })); }
  revokeKey(id: number) { return firstValueFrom(this.http.delete(`/api/setup/keys/${id}`)); }
  shown(code: string) { return firstValueFrom(this.http.post<{ secret: string; api: string }>(`/api/setup/shown/${code}`, {})); }
  forms() { return firstValueFrom(this.http.get<WebForm[]>('/api/setup/forms')); }
  slackChannels() { return firstValueFrom(this.http.get<SlackChannel[]>('/api/setup/slack/channels')); }
  slackReading() { return firstValueFrom(this.http.get<SlackReading>('/api/setup/slack/reading')); }
  tieSlack(id: string, tie: { account_id: number } | { off: true } | { auto: true }) { return firstValueFrom(this.http.put<SlackRoom>(`/api/setup/slack/reading/${encodeURIComponent(id)}`, tie)); }
  slackAlerts(state: string, before = 0) { return firstValueFrom(this.http.get<AlertLog>('/api/setup/slack/alerts', { params: { ...(state ? { state } : {}), ...(before ? { before } : {}) } })); }
  saveForm(f: WebForm) { return firstValueFrom(f.id ? this.http.patch<WebForm>(`/api/setup/forms/${f.id}`, f) : this.http.post<WebForm>('/api/setup/forms', f)); }
  removeForm(id: number) { return firstValueFrom(this.http.delete(`/api/setup/forms/${id}`)); }

  imports() { return firstValueFrom(this.http.get<ImportRun[]>('/api/setup/imports')); }
  startImport(file_name: string, total_bytes: number) { return firstValueFrom(this.http.post<ImportRun>('/api/setup/imports', { file_name, total_bytes })); }
  piece(id: number, offset: number, body: Blob) { return firstValueFrom(this.http.put<ImportRun>(`/api/setup/imports/${id}/upload`, body, { params: { offset } })); }
  importPlan(id: number) { return firstValueFrom(this.http.get<ImportPlan>(`/api/setup/imports/${id}`)); }
  saveMapping(id: number, m: Mapping) { return this.changed(firstValueFrom(this.http.put<ImportPlan>(`/api/setup/imports/${id}/mapping`, m))); }
  lookAt(id: number, m: Mapping) { return firstValueFrom(this.http.post<ImportPlan>(`/api/setup/imports/${id}/look`, m)); }
  handWaiting(id: number, person: string, to: number) { return firstValueFrom(this.http.put<ImportPlan>(`/api/setup/imports/${id}/owners`, { person, to })); }
  owned(id: number, person: string) { return firstValueFrom(this.http.get<Noted[]>(`/api/setup/imports/${id}/owned`, { params: { person } })); }
  rows(id: number, object: string, after = 0) { return firstValueFrom(this.http.get<Landed[]>(`/api/setup/imports/${id}/rows`, { params: { object, after } })); }
  emptyLinks(id: number) { return firstValueFrom(this.http.get<EmptyLink[]>(`/api/setup/imports/${id}/empty-links`)); }
  setSource(id: number, source: string) { return firstValueFrom(this.http.put<ImportPlan>(`/api/setup/imports/${id}/source`, { source })); }
  retryRow(id: number, n: Noted, values: Record<string, unknown>) { return firstValueFrom(this.http.post<ImportCheck>(`/api/setup/imports/${id}/retry`, { source_object: n.object, source_id: n.source_id, values })); }
  loadImport(id: number, dry_run: boolean, flows_on: boolean) { return firstValueFrom(this.http.post<ImportRun>(`/api/setup/imports/${id}/load`, { dry_run, flows_on })); }
  importCheck(id: number) { return firstValueFrom(this.http.get<ImportCheck>(`/api/setup/imports/${id}/report`, { params: { samples: 'all' } })); }
  recheckImport(id: number) { return firstValueFrom(this.http.post<ImportCheck>(`/api/setup/imports/${id}/check`, {})); }
  undoImport(id: number) { return firstValueFrom(this.http.post<ImportRun>(`/api/setup/imports/${id}/undo`, {})); }
  forgetImport(id: number) { return firstValueFrom(this.http.delete(`/api/setup/imports/${id}`)); }
  canPull() { return firstValueFrom(this.http.get<{ can_keep_keys: boolean }>('/api/setup/pulls')); }
  startPull(from: Vendor, c: Credentials) { return firstValueFrom(this.http.post<ImportRun>('/api/setup/pulls', { from, ...c })); }
  pullAgain(id: number) { return firstValueFrom(this.http.post<ImportRun>(`/api/setup/imports/${id}/again`, {})); }
  finishImport(id: number) { return firstValueFrom(this.http.post<ImportRun>(`/api/setup/imports/${id}/finish`, {})); }
  matches(id: number) { return firstValueFrom(this.http.get<Match[]>(`/api/setup/imports/${id}/matches`)); }
  decideMatch(id: number, m: Match, is_same: boolean) { return firstValueFrom(this.http.put<Match[]>(`/api/setup/imports/${id}/matches`, { source_object: m.source_object, source_id: m.source_id, record_id: m.record_id, is_same })); }
  draftRebuild(id: number) { return this.changed(firstValueFrom(this.http.post<ImportPlan>(`/api/setup/imports/${id}/drafts`, {}))); }
  workOnce() { return firstValueFrom(this.http.post<{ more: boolean }>('/api/work', {})); }
}

export const piece = 8 << 20;

export async function send(setup: SetupApi, file: File, run: ImportRun, progress: (r: ImportRun) => void): Promise<ImportRun> {
  let tries = 0;
  while (run.received_bytes < run.total_bytes) {
    const at = run.received_bytes;
    try {
      run = await setup.piece(run.id, at, file.slice(at, Math.min(at + piece, file.size)));
      tries = 0;
      progress(run);
    } catch (e) {
      const said = refusal(e);
      const there = /The upload is at (\d+) bytes/.exec(said.lines[0].text);
      if (said.status === 409 && there) {
        run = { ...run, received_bytes: Number(there[1]) };
        continue;
      }
      if (said.status >= 400 && said.status < 500 && said.status !== 408) throw e;
      if (++tries > 4) throw e;
      await new Promise(done => setTimeout(done, 500 * tries));
    }
  }
  return run;
}

export const used = (s: Storage) => s.database_bytes + s.files_bytes;
export const share = (s: Storage) => (s.room_bytes ? Math.min(100, Math.round((used(s) / s.room_bytes) * 100)) : 0);
export const near = (s: Storage) => s.room_bytes > 0 && used(s) >= s.room_bytes / 100;

export function bytes(n: number): string {
  const units = ['bytes', 'KB', 'MB', 'GB', 'TB'];
  let i = 0;
  while (n >= 1000 && i < units.length - 1) (n /= 1000), i++;
  return `${i ? (n < 10 ? n.toFixed(1) : Math.round(n)) : n} ${units[i]}`;
}

export function runDots(r: Run): RunDot[] {
  const dots: RunDot[] = Array(r.step_count).fill('');
  for (const d of r.steps) if (d.step >= 0 && d.step < dots.length) dots[d.step] = d.error ? 'bad' : d.did?.startsWith('Skipped') || d.held !== undefined ? 'skip' : 'ok';
  const at = r.steps.at(-1)?.step === r.next_step && !!r.steps.at(-1)?.waiting ? r.next_step : r.next_step - 1;
  if (r.state === 'waiting' && at >= 0) dots[at] = 'now';
  if (r.state === 'running' && r.next_step < dots.length) dots[r.next_step] = 'now';
  return dots;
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

export function stepsSaid(can: boolean[]) {
  const verbs = [t('access.verb_see', 'see'), t('access.verb_create', 'create'), t('access.verb_change', 'change'), t('access.verb_delete', 'delete')];
  return can.every(Boolean) ? t('access.cell_all', 'everything') : can.some(Boolean) ? list(verbs.filter((_, i) => can[i])) : t('access.cell_none', 'nothing');
}

export function zoneName(zone: string): string {
  return new Intl.DateTimeFormat('en-US', { timeZone: zone, timeZoneName: 'longGeneric' }).formatToParts().find(p => p.type === 'timeZoneName')!.value;
}
