import { HttpClient } from '@angular/common/http';
import { Service, inject } from '@angular/core';
import { firstValueFrom } from 'rxjs';
import { Api, Catalog, Field, Filter, Section, Value, refusal } from '../api';
import { RunDot } from '../marks/marks-setup';
import { list } from '../format';
import { Args, t } from '../i18n';
import { app } from '../manifest';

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
export interface Role { name: string; title: string; about: string; default?: boolean }
export interface AgentStep { key: string; done: boolean; by?: string; at?: string | null; people?: number; skills: string[] }
export interface AgentSetup { version: string; address: string; skills: string; zip: string; sealing: boolean; key: string; steps: AgentStep[] }
export interface AccessSettings { alone: boolean; people_at: 'llocal' | 'here'; roles: Role[]; people: Member[]; teams: Team[]; objects: ObjectAccess[] }
export interface Need { field: string; is_blocking: boolean }
export interface SetupStage { id: number; name: string; category: string; probability?: number; forecast_category?: string; guidance?: string; stall_days?: number; is_active: boolean; needs?: Need[]; open?: number }
export interface SetupPipeline { id: number; object: string; name: string; is_default?: boolean; is_active: boolean; stages: SetupStage[]; fields?: string[] }
export interface Storage { database_bytes: number; files_bytes: number; files: number; room_bytes: number; objects: { object: string; label: string; count: number }[] }
export interface AuditParts { people: { id: number; name: string }[]; areas: string[] }
export interface AuditLine { id: number; changed_at: string; user_id: number | null; 'user_id.name': string | null; through: string | null; area: string; operation: string; target: string; detail: unknown }
export interface Waiting { id: number; kind: 'field' | 'object'; object: string; name: string; label: string; type?: string; removed_at: string; goes_at: string }
export interface Checked { gives?: string; pos?: number; error?: string; sample?: string | number | boolean; sample_of?: string }
export interface Conversion { in_place: boolean; values: number; lost: number; examples: { value: unknown; count: number }[]; picklist_values?: string[] }
export interface Hours { weekday: number; from_minute: number; to_minute: number }
export interface Company { name: string; currency: string; currency_digits: number; time_zone: string; fiscal_year_month: number; largest_file: number; hours: Hours[] }
export interface FieldSpec {
  object: string; label: string; type: string; name?: string; help?: string; lookup?: string; on_delete?: string; values?: Partial<Value>[]; formula?: string; formula_type?: string;
  rollup?: { fn: string; object: string; lookup: string; field?: string; filter?: string }; default_value?: string; format?: string;
  is_required?: boolean; is_unique?: boolean; is_tracked?: boolean; is_indexed?: boolean; controlling_field?: string;
}
export interface ObjectSpec { label: string; plural_label: string; name_label?: string; name_format?: string; tab?: string }

export interface About { version?: string; revision?: string; built_at?: string; kit?: string }

export interface Detail {
  [own: string]: any;
  field?: string; value?: unknown; days?: number; hour?: number; minute?: number;
  kinds?: string[]; words?: string[]; at_least?: number;
  fields?: string[]; from?: unknown; cron?: string; since?: boolean; inputs?: FlowInput[];
}
export interface FlowInput { name: string; label: string; kind: 'text' | 'number' | 'date' | 'yes' | 'choice'; choices?: string[]; needed?: boolean }
export interface Way { if?: string; match?: Filter[]; steps: Step[] }
export interface Step {
  [own: string]: any;
  do: string; off?: boolean; list?: boolean; if?: string; on?: string; object?: string; values?: Record<string, unknown>;
  user?: number; owner?: boolean; manager?: boolean; team?: number; role?: string; round?: number; here?: boolean; message?: string; days?: number; hours?: number; until?: string; webhook?: number;
  how?: 'turn' | 'fewest' | 'random'; users?: number[]; person?: boolean; field?: string; address?: string; subject?: string;
  match?: Filter[]; ways?: Way[]; steps?: Step[]; over?: string; where?: Filter[]; sort?: string; most?: number; name?: string; method?: string; path?: string; answer?: boolean;
  holds?: string; open_hours?: boolean; slack?: string; slack_name?: string; slack_private?: boolean; teams?: number; in_slack?: boolean;
  once_per?: 'hour' | 'day' | 'week';
}
export interface FlowSpec {
  id?: number; name: string; object?: string; trigger: string; trigger_detail: Detail; criteria: string; steps: Step[];
  runs?: 'each' | 'once' | 'day' | 'week'; stop_when?: string; run_by?: string[];
  match?: Filter[]; stop_match?: Filter[]; ready?: string; as_person?: boolean; roles?: string[]; alone?: boolean; run_by_teams?: number[]; within?: number[]; holds?: number[]; about?: string;
}
export interface FlowVersion extends FlowSpec { number: number; created_at: string; 'created_by.name': string | null; problems?: Problem[] }
export interface Problem { at: string; text: string }
export interface Flow {
  id: number; name: string; object?: string; within?: number[]; may_change: boolean; may_stop: boolean; template: string | null; is_active: boolean; live_version: number | null; latest_version: number; trigger: string;
  last_run_at: string | null; last_run_state: string | null; last_run_error: string | null; failed_last_day: number; waiting_runs: number; labels?: string[]; broken?: Problem[]; versions?: FlowVersion[];
}
export interface Done {
  step: number; at: string; did?: string; said?: { key: string; args?: Args }; way?: number; unread?: string[]; looped?: boolean; wrong?: boolean; error?: string; fix?: string; ms: number; record_id?: number; waiting?: string; answer?: string; object?: string; name?: string; held?: string;
  delivery_id?: number; sent?: { state: Delivery['state']; tries: number; status: number | null; next_at: string | null };
}
export interface Run {
  id: number; flow_id: number; flow: string; version: number; record_id: number | null; object?: string; name?: string; state: 'running' | 'waiting' | 'done' | 'failed' | 'stopped';
  outcome?: '' | 'done' | 'unmet' | 'nothing' | 'errors' | 'failed' | 'loop' | 'held' | 'stopped'; worked_ms: number;
  next_step: number; step_count: number; wake_at: string | null; approval_id: number | null; error?: string; fix?: string; can_retry: boolean; retry_blocked?: string; started_at: string; ended_at: string | null; steps: Done[]; inner_steps?: number[];
  trigger: string; cause: { hand?: boolean; setup?: { what: string; did: string; name: string }; item?: number; kind?: string; words?: string[]; count?: number; event?: string; [own: string]: any }; changed: string[]; 'started_by.name': string | null;
}
export interface RunLine extends Done { id: number; about_id: number; about_object?: string; about_name?: string }
export interface FlowChange { flow_id?: number; flow: string; did: string; by: string | null; is_active?: boolean; version?: number; address?: string }
export interface Logged { at: string; run?: Run; change?: FlowChange }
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
  failing_since?: string; paused_at?: string; waiting: number; sends: string[]; headers: string[];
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
export interface Made { object: string; field?: string; label: string; value?: string }
export const plainName = (name: string) => {
  const s = name.replace(/__c$/, '').replace(/_/g, ' ').replace(/([a-z])([A-Z])/g, '$1 $2').toLowerCase().trim();
  return s.charAt(0).toUpperCase() + s.slice(1);
};
export interface ImportRun {
  id: number; kind: string; source: string; file_name: string; state: 'receiving' | 'mapping' | 'ready' | 'loading' | 'checking' | 'done' | 'failed' | 'undone';
  is_dry_run: boolean; has_flows_on: boolean; received_bytes: number; total_bytes: number; error?: string; started_at: string; finished_at: string | null;
  is_reading?: boolean; is_undoing?: boolean; undo_until?: string; progress?: ImportTally; share?: number; line?: string;
  phase?: 'records' | 'links' | 'files' | 'setup'; is_tried?: boolean; stuck_job?: number; failed_in?: 'receiving' | 'loading' | 'checking';
  undo?: { removed: number; items: number; files: number; kept: number; line: string; kept_line?: string; stayed?: { object: string; record_id: number; name: string; why: string }[];
    undone_at?: string; restored?: number; touched?: number; made?: Made[]; setup?: number; stays?: Stays[] };
  pulled?: { object: string; label?: string; to?: string; fetched: number; total: number | null; is_done: boolean }[]; waiting?: string; since_at?: string; has_token?: boolean; is_key_refused?: boolean;
  is_pull?: boolean; from?: string; is_day_first?: boolean;
  /** A pull that waits for whoever began it to read what it found, and go on. */
  is_held?: boolean; survey?: unknown;
}
export interface Credentials { address?: string; client_id?: string; secret?: string; email?: string; token?: string }
export interface Match { source_object: string; source_id: string; name: string; record_id: number; record_name: string; from: string; why: 'id' | 'domain' | 'name'; field?: string; is_same: boolean | null }
export interface FieldMap { source: string; to: string; make?: boolean; values?: Record<string, string>; type?: string; label?: string; seen?: string[]; problem?: string; note?: string; adds?: string[]; no_match?: boolean; missing?: string[];
  nearest?: Record<string, string>; by?: string; is_unsure?: boolean }
export interface Needed { field: string; label: string; stage?: string; rows: number }
export interface ObjectMap {
  source: string; to: string; make?: boolean; label?: string; plural?: string; duplicates?: string; fill?: '' | 'replace'; defaults?: Record<string, string>; suggest?: boolean;
  fields: FieldMap[]; count: number; said?: number; unread?: number; problem?: string; note?: string; here?: number; needs?: Needed[]; matched?: 'id' | 'identity';
  not_read?: string; is_spread?: boolean;
}
/** How many of an object an undo leaves. */
export interface Stays { object: string; records: number }
export interface UserMap { source: string; name: string; email?: string; to?: number; is_matched?: boolean; matched_by?: 'email' | 'name'; records: number; is_team?: boolean; has_left?: boolean; is_chosen?: boolean; like?: number }
/** As it was when it was read: sent back once somebody has answered since, it is refused. */
export interface Mapping { objects: ObjectMap[]; users: UserMap[]; as_of?: string }
export interface Automation { id?: string; name: string; kind: string; object?: string; does: string; is_active?: boolean; draft?: { kind: string; object: string }; note?: string }
export interface ImportPlan { run: ImportRun; mapping: Mapping; is_kept: boolean; problems: number; rows: number; of: Kinds; need_bytes: number; free_bytes: number; runs_by_itself: boolean; made?: Made[]; not_moved: Automation[]; drafted?: Record<number, string>; beside?: { name: string; label: string }[]; earlier?: { source: string; started_at: string }[] }
export interface CheckObject { source: string; object: string; said: number; rows: number; made: number; updated: number; unchanged: number; merged: number; skipped: number; refused: number; came: number; look: number; twice?: number; twice_joined?: number; records: number }
export interface Pair { field: string; label: string; source_field: string; there: unknown; here: unknown; is_same: boolean; there_id?: string; is_kept?: boolean; is_filled?: boolean }
export interface Sampled { object: string; source: string; source_id: string; record_id: number; name: string; fields: Pair[] }
export interface Noted { object: string; source_id: string; record_id?: number; name?: string; link?: string; note: string; to?: string; fields?: string[]; values?: Record<string, unknown> }
export interface Changed { object: string; source: string; source_id: string; record_id?: number; name: string; fields: Pair[] }
export interface Landed { source_id: string; name: string; state: string; record_id?: number; note?: string; row: number }
export interface EmptyLink { source_object: string; source_id: string; name: string; record_id?: number; field: string; to: string }
export interface ImportCheck {
  line: string; is_trial?: boolean; total: number; came: number; records: number; look: number; kept_back?: number; left_out?: number; left?: Noted[]; remarks?: string[]; flows?: { id: number; name: string; was_on: boolean; is_on: boolean }[]; outside?: { address: string; from: string[] }[]; own?: unknown; differ: number; objects: CheckObject[];
  pipeline?: { object: string; stage: string; there: number; here: number; count: number }[]; sums?: { object: string; field: string; label: string; there: number; here: number }[];
  samples?: Sampled[]; owners: { matched: number; of: number }; empty_lookups: number; touched?: number; merged?: Noted[]; refused?: Noted[]; changes?: Changed[]; changed?: number; here?: Noted[]; here_count?: number; checked_at: string;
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
  flowsWithout(object: string, field: string) { return firstValueFrom(this.http.get<{ id: number; name: string }[]>(`/api/setup/fields/${object}/${field}/flows`)); }
  removeField(object: string, field: string) { return this.changed(firstValueFrom(this.http.delete(`/api/setup/fields/${object}/${field}`))); }
  restoreField(id: number) { return this.changed(firstValueFrom(this.http.post(`/api/setup/fields/${id}/restore`, {}))); }
  conversion(object: string, field: string, to: string) { return firstValueFrom(this.http.get<Conversion>(`/api/setup/fields/${object}/${field}/type`, { params: { to } })); }
  changeType(object: string, field: string, type: string) { return this.changed(firstValueFrom(this.http.put<Field>(`/api/setup/fields/${object}/${field}/type`, { type }))); }
  saveSections(object: string, sections: Section[]) { return this.changed(firstValueFrom(this.http.put(`/api/setup/sections/${object}`, { sections }))); }
  removed() { return firstValueFrom(this.http.get<Waiting[]>('/api/setup/removed')); }

  check(object: string, formula: string, gives = '', rule = false) { return firstValueFrom(this.http.post<Checked>('/api/setup/formula', { object, formula, gives, rule })); }
  saveRule(object: string, rule: { id?: number; name: string; criteria: string; message: string; field?: string; is_active?: boolean }) { return this.changed(firstValueFrom(this.http.post<{ id: number }>(`/api/setup/rules/${object}`, rule))); }
  removeRule(id: number) { return this.changed(firstValueFrom(this.http.delete(`/api/setup/rules/${id}`))); }
  tryRule(object: string, criteria: string, id: number) { return firstValueFrom(this.http.post<{ refuses: boolean }>(`/api/setup/rules/${object}/try`, { criteria, id })); }

  pipelines(object: string) { return firstValueFrom(this.http.get<SetupPipeline[]>(`/api/setup/pipelines/${object}`)); }
  savePipeline(p: Partial<SetupPipeline>) { return this.changed(firstValueFrom(this.http.put<{ id: number }>('/api/setup/pipelines', p))); }

  company() { return firstValueFrom(this.http.get<Company>('/api/setup/company')); }
  setCompany(c: Company) { return this.changed(firstValueFrom(this.http.put<Company>('/api/setup/company', c))); }
  storage() { return firstValueFrom(this.http.get<Storage>('/api/setup/storage')); }
  audit(asked = '', before = 0) { return firstValueFrom(this.http.get<AuditLine[]>(`/api/setup/audit?${asked}`, { params: before ? { before } : {} })); }
  auditParts() { return firstValueFrom(this.http.get<AuditParts>('/api/setup/audit/parts')); }
  about() { return firstValueFrom(this.http.get<About>('/api/setup/about')); }

  flows(within = 0) { return firstValueFrom(this.http.get<Flow[]>('/api/setup/flows', { params: within ? { within } : {} })); }
  takeFlow(key: string, spec: Partial<FlowSpec>) { return firstValueFrom(this.http.post<Flow>(`/api/setup/flows/ready/${key}`, spec)); }
  removeFlow(id: number) { return firstValueFrom(this.http.delete(`/api/setup/flows/${id}`)); }
  flow(id: number) { return firstValueFrom(this.http.get<Flow>(`/api/setup/flows/${id}`)); }
  saveFlow(spec: FlowSpec) { return firstValueFrom(this.http.post<Flow>('/api/setup/flows', spec)); }
  labelFlow(id: number, labels: string[]) { return firstValueFrom(this.http.put(`/api/setup/flows/${id}/labels`, { labels })); }
  bringFlow(file: Blob, within = 0) { return firstValueFrom(this.http.post<Flow>('/api/setup/flows/file', file, { params: within ? { within } : {}, headers: { 'Content-Type': 'application/json' } })); }
  switchFlow(id: number, on: boolean, version = 0) { return firstValueFrom(this.http.post<Flow>(`/api/setup/flows/${id}/switch`, { on, version })); }
  tryFlow(spec: FlowSpec, record_id: number) { return firstValueFrom(this.http.post<Done[]>('/api/setup/flows/try', { ...spec, record_id })); }
  runs(flow: number, limit = 20) { return firstValueFrom(this.http.get<Run[]>(`/api/setup/flows/${flow}/runs`, { params: { limit } })); }
  flowLog(flow: number, within = 0, outcome = '', before = '', limit = 30) { return firstValueFrom(this.http.get<{ entries: Logged[]; next?: string }>('/api/setup/flows/log', { params: { flow, within, outcome, before, limit } })); }
  runLines(run: number, after = 0) { return firstValueFrom(this.http.get<RunLine[]>(`/api/setup/runs/${run}/lines`, { params: { after } })); }
  flowAddress(id: number) { return firstValueFrom(this.http.post<{ address: string }>(`/api/setup/flows/${id}/address`, {})); }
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
  setHeaders(id: number, headers: { name: string; value?: string }[]) { return firstValueFrom(this.http.put(`/api/setup/webhooks/${id}/headers`, { headers })); }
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
  slackChannels() { return firstValueFrom(this.http.get<SlackChannel[]>('/api/setup/slack/channels')); }
  slackReading() { return firstValueFrom(this.http.get<SlackReading>('/api/setup/slack/reading')); }
  tieSlack(id: string, tie: { account_id: number } | { off: true } | { auto: true }) { return firstValueFrom(this.http.put<SlackRoom>(`/api/setup/slack/reading/${encodeURIComponent(id)}`, tie)); }
  slackAlerts(state: string, before = 0) { return firstValueFrom(this.http.get<AlertLog>('/api/setup/slack/alerts', { params: { ...(state ? { state } : {}), ...(before ? { before } : {}) } })); }

  keptFrom() { return firstValueFrom(this.http.get<{ kept: number }>('/api/setup/export/kept')).then(r => r.kept); }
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
  loadImport(id: number, dry_run: boolean, flows_on: boolean, keep_on: number[], mapping?: Mapping) { return firstValueFrom(this.http.post<ImportRun>(`/api/setup/imports/${id}/load`, { dry_run, flows_on, keep_on, mapping })); }
  stopImport(id: number) { return firstValueFrom(this.http.post<ImportRun>(`/api/setup/imports/${id}/stop`, {})); }
  readDays(id: number, day_first: boolean) { return firstValueFrom(this.http.put<ImportRun>(`/api/setup/imports/${id}/days`, { day_first })); }
  importCheck(id: number) { return firstValueFrom(this.http.get<ImportCheck>(`/api/setup/imports/${id}/report`, { params: { samples: 'all' } })); }
  recheckImport(id: number) { return firstValueFrom(this.http.post<ImportCheck>(`/api/setup/imports/${id}/check`, {})); }
  undoLeaves(id: number) { return firstValueFrom(this.http.get<Stays[]>(`/api/setup/imports/${id}/undo`)); }
  undoImport(id: number) { return firstValueFrom(this.http.post<ImportRun>(`/api/setup/imports/${id}/undo`, {})); }
  forgetImport(id: number) { return firstValueFrom(this.http.delete(`/api/setup/imports/${id}`)); }
  canPull() { return firstValueFrom(this.http.get<{ can_keep_keys: boolean }>('/api/setup/pulls')); }
  startPull(from: string, c: Credentials) { return firstValueFrom(this.http.post<ImportRun>('/api/setup/pulls', { from, ...c })); }
  /** Reads what is there from the start again, as after a project was restored here. */
  lookAgain(id: number) { return firstValueFrom(this.http.post<ImportRun>(`/api/setup/imports/${id}/look-again`, {})); }
  goOn(id: number, chosen: Record<string, string>) { return firstValueFrom(this.http.post<ImportRun>(`/api/setup/imports/${id}/go`, { chosen })); }
  peopleListed(id: number, list: Blob) { return firstValueFrom(this.http.post<ImportPlan>(`/api/setup/imports/${id}/people`, list)); }
  pullAgain(id: number) { return firstValueFrom(this.http.post<ImportRun>(`/api/setup/imports/${id}/again`, {})); }
  finishImport(id: number) { return firstValueFrom(this.http.post<ImportRun>(`/api/setup/imports/${id}/finish`, {})); }
  matches(id: number) { return firstValueFrom(this.http.get<Match[]>(`/api/setup/imports/${id}/matches`)); }
  decideMatch(id: number, m: Match, is_same: boolean) { return firstValueFrom(this.http.put<Match[]>(`/api/setup/imports/${id}/matches`, { source_object: m.source_object, source_id: m.source_id, record_id: m.record_id, is_same })); }
  draftRebuild(id: number) { return this.changed(firstValueFrom(this.http.post<ImportPlan>(`/api/setup/imports/${id}/drafts`, {}))); }
  loadSample() { return this.changed(firstValueFrom(this.http.post('/api/setup/sample', {}))); }
  async removeSample() {
    const run = await firstValueFrom(this.http.delete<{ is_undoing?: boolean }>('/api/setup/sample'));
    this.api.recent.set([]);
    localStorage.removeItem(`${app.id}.recent`);
    this.api.catalog.reload();
    return !run.is_undoing;
  }
  linkSample() { return firstValueFrom(this.http.post<{ linked: number }>('/api/setup/sample/link', {})); }
  mails(purpose: string) { return firstValueFrom(this.http.get<{ people: boolean; outside: boolean }>(`/api/mails/${purpose}`)); }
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

export const skipped = (d: { did?: string }) => /^Skipped/.test(d.did ?? '');

/** How a run ended, or what it is at, and whether something went wrong. */
export function runEnded(how: string | null): [string, boolean] {
  return ({
    failed: [t('alerts.failed', 'Failed'), true], errors: [t('flow.end.errors', 'Some errors'), true], loop: [t('flow.end.loop', 'A loop'), true], held: [t('flow.end.held', 'Held back'), true],
    stopped: [t('flow.stopped', 'Stopped'), false], nothing: [t('flow.end.nothing', 'Nothing to do'), false], unmet: [t('flow.end.unmet', 'Its If wasn’t met'), false],
    waiting: [t('move.said.held', 'Waiting'), false], running: [t('setup.run.running', 'Running'), false],
  } as Record<string, [string, boolean]>)[how ?? ''] ?? [t('common.done', 'Done'), false];
}

export function runDots(r: Run): RunDot[] {
  const dots: RunDot[] = Array(r.step_count).fill(''), did = r.outcome === 'nothing' ? 'skip' : 'ok';
  for (const n of r.inner_steps ?? []) dots[n] = did;
  for (const d of r.steps) if (d.step >= 0 && d.step < dots.length) dots[d.step] = d.error || d.wrong ? 'bad' : skipped(d) || d.held !== undefined ? 'skip' : did;
  const at = r.steps.at(-1)?.step === r.next_step && !!r.steps.at(-1)?.waiting ? r.next_step : r.next_step - 1;
  if (r.state === 'waiting' && at >= 0) dots[at] = 'now';
  if (r.state === 'running' && r.next_step < dots.length) dots[r.next_step] = 'now';
  return dots;
}

export function stepsSaid(can: boolean[]) {
  const verbs = [t('access.verb_see', 'see'), t('access.verb_create', 'create'), t('access.verb_change', 'change'), t('access.verb_delete', 'delete')];
  return can.every(Boolean) ? t('access.cell_all', 'everything') : can.some(Boolean) ? list(verbs.filter((_, i) => can[i])) : t('access.cell_none', 'nothing');
}
