import { inject } from '@angular/core';
import { chip, fieldOf, lacks, lasting, need, quoted, told, txt, whom } from '../../base/flows/words';
import { parts, t } from '../../base/i18n';
import { add } from '../../base/parts';
import { SetupApi } from '../../base/setup/api';
import { MailApi } from '../../mail-api';
import { CrmSetup } from '../setup/api';
import { Support } from '../support';
import { FormStart, IssueStart, PromiseStart, issueTo, promises } from './starts';
import { EscalateStep } from './escalate-step';
import { EnrolStep, MailStep, SkillsStep, TaskStep } from './steps';

add('flows', '*', {
  steps: {
    task: {
      verb: () => t('flow.verb.task', 'Create'), glyph: 'task', add: () => t('flow.add.task', 'Create a task'), before: 'set', part: TaskStep, one: () => t('flow.a_task', 'a task'), fresh: { owner: true },
      says(s, { names, api, object: o, brief }) {
        const object = o?.label.toLowerCase() ?? '', who = whom(s, names);
        if (brief) return told({ whom: who }, at => parts('flow.says.task_brief', 'a task for {whom} tied to this {object}', { ...at, object }));
        const subject = s.message ? quoted(api, o, s.message) : [need(t('flow.need.subject', 'Say what the task is'))];
        const due = chip(s.days ? t('flow.says.in_time', 'in {time}', { time: lasting(s.days) }) : t('flow.says.same_day', 'the same day'));
        return told({ subject, whom: who, due }, at => parts('flow.says.task', 'a task {subject} for {whom} due {due} tied to this {object}', { ...at, object }));
      },
    },
    mail: {
      verb: () => t('flow.verb.mail', 'Send'), glyph: 'mail', add: () => t('flow.add.mail', 'Send an email'), before: 'wait', group: 'people', part: MailStep, one: () => t('flow.an_email', 'an email'), load: () => inject(SetupApi).templates(),
      says(s, { name, api, object: o }) {
        const to = s['to'] && o ? fieldOf(api, o, s['to']) : undefined;
        return told({ template: s['template'] ? chip(name(s['template'])) : need(t('flow.need.email', 'Choose an email')), to: to ? chip(to.label) : s['to'] ? { k: 'code', v: s['to'] } : txt(t('flow.says.its_email', 'its email')) }, at => parts('flow.says.mail', '{template} to {to}', at));
      },
    },
    skills: {
      verb: () => t('flow.verb.skills', 'Needs'), glyph: 'skill', add: () => t('flow.add.skills', 'Say what skills it needs'), on: ['case'], before: 'branch', group: 'records', part: SkillsStep, one: () => t('flow.a_skill', 'a skill'),
      load: async () => (await inject(Support).skills(true)).flatMap(k => k.skills.map(s => ({ ...s, group: k.name }))),
      says: (s, { name }) => (s['skills']?.length ? (s['skills'] as number[]).flatMap((id, i) => [...(i ? [txt(t('flow.and', 'and'))] : []), chip(name(id))]) : [need(t('flow.need.skills', 'Choose skills'))]),
    },
    escalate: {
      verb: () => t('escalate.go', 'Escalate'), glyph: 'out', add: () => t('flow.add.escalate', 'Escalate it'), on: ['case'], app: 'projects', before: 'branch', group: 'records', part: EscalateStep, one: () => t('flow.a_project', 'a project'),
      says: s => [txt(t('flow.it_to', 'it to')), s['project'] ? chip(s['project']) : need(t('flow.need.project', 'Choose a project'))],
    },
    enrol: {
      verb: () => t('flow.enrol', 'Enrol'), glyph: 'sequence', add: () => t('flow.add_enrol', 'Enrol in a sequence'), on: ['lead', 'contact'], before: 'branch', group: 'people', part: EnrolStep, one: () => t('flow.a_sequence', 'a sequence'), load: () => inject(MailApi).sequences(),
      says: (s, { name }) => [txt(t('flow.them_in', 'them in')), s['sequence'] ? chip(name(s['sequence'])) : need(t('flow.choose_sequence', 'Choose a sequence'))],
    },
  },
  triggers: {
    form: {
      label: () => t('flow.on.form', 'comes in by a form'), glyph: 'note', group: 'outside', before: 'activity', part: FormStart, one: () => t('flow.need.form', 'a form'), load: async () => (await inject(CrmSetup).forms()).map(f => ({ ...f, id: f.id! })),
      says: (d, { name }) => told({ form: d['form'] ? chip(name(d['form'])) : lacks(t('flow.need.form', 'a form')) }, at => parts('flow.says.form', 'comes in by {form}', at)),
      why: () => t('flow.why_form', 'It came in by a form.'),
    },
    response_time: {
      label: () => t('flow.on_promise', 'has a promise warn or break'), glyph: 'promise', group: 'time', on: ['case'], before: 'by_hand', part: PromiseStart, one: () => t('flow.any_promise_lower', 'a promise'),
      says: d => [txt(t('flow.has', 'has')), chip(d['metric'] ? promises().find(p => p[0] === d['metric'])![1] : t('flow.any_promise_lower', 'a promise')), txt(d['warning'] ? t('flow.warn', 'about to break') : t('flow.breaks', 'broken'))],
      why: r => t('flow.why_promise', '{metric, select, first_reply {The first reply’s promise} next_reply {The next reply’s promise} other {The resolution’s promise}} {warning, select, yes {warned it was about to break} other {broke}}.', { metric: r.cause?.['metric'] ?? '', warning: r.cause?.['warning'] ? 'yes' : 'no' }),
    },
    issue_moved: {
      label: () => t('flow.on.issue_moved', 'has a linked issue move on'), glyph: 'link', group: 'outside', on: ['case'], app: 'projects', before: 'by_hand', part: IssueStart, one: () => t('flow.an_issue', 'an issue'),
      says: d => (d['to'] ? told({ to: chip(issueTo().find(x => x[0] === d['to'])![1]) }, at => parts('flow.says.issue_moved', 'has a linked issue become {to}', at)) : [txt(t('flow.on.issue_moved', 'has a linked issue move on'))]),
      why: () => t('flow.why_issue_moved', 'An issue linked to it moved on.'),
    },
    issue_released: {
      label: () => t('flow.on.issue_released', 'has its fix released'), glyph: 'done', group: 'outside', on: ['case'], app: 'projects', before: 'by_hand', one: () => t('flow.a_fix', 'a fix'),
      says: () => [txt(t('flow.on.issue_released', 'has its fix released'))], why: () => t('flow.why_issue_released', 'A release brought out an issue linked to it.'),
    },
  },
  fewest: { on: ['case'], about: () => t('flow.how_about', 'Only people of the team who are here, hold every skill the case needs and are under their most open cases at once take part. With nobody, the case waits in the team’s queue, saying what for, and goes to the first who can take it.') },
  async channels() {
    const setup = inject(SetupApi), { apps, teams } = await inject(MailApi).connections(), slack = !!apps?.some(a => a.kind === 'slack' && a.has_secret);
    return { slack, teamsChannels: teams?.channels, slackChannels: slack ? await setup.slackChannels().catch(() => undefined) : undefined };
  },
  words: {
    merge: () => t('flow.like.merge', '{name} or {other}', { name: '{{Name}}', other: '{{Account.Name}}' }),
    until: () => t('flow.like.until', 'CloseDate - 7'),
    hours: () => t('flow.open_hours_about', 'Business hours: the case’s, or the company’s. An hour is an open hour; a day is an open day, to the same time of day.'),
    counted: () => t('flow.at_least_about', 'Counted on the record’s account, or the record itself when it has none. Left empty, one is enough.'),
  },
});
