import { inject } from '@angular/core';
import { chip, fieldOf, need, lacks, told, txt } from '../../base/flows/words';
import { parts, t } from '../../base/i18n';
import { add } from '../../base/parts';
import { SetupApi } from '../../base/setup/api';
import { MailApi } from '../../mail-api';
import { CrmSetup } from '../setup/api';
import { Support } from '../support';
import { FormStart, PromiseStart, promises } from './starts';
import { EnrolStep, MailStep, SkillsStep } from './steps';

add('flows', '*', {
  steps: {
    mail: {
      verb: () => t('flow.verb.mail', 'Send'), glyph: 'mail', add: () => t('flow.add.mail', 'Send an email'), before: 'wait', part: MailStep, one: () => t('flow.an_email', 'an email'), load: () => inject(SetupApi).templates(),
      says(s, name, api, object) {
        const o = api.object(object ?? ''), to = s['to'] && o ? fieldOf(api, o, s['to']) : undefined;
        return told({ template: s['template'] ? chip(name(s['template'])) : need(t('flow.need.email', 'Choose an email')), to: to ? chip(to.label) : s['to'] ? { k: 'code', v: s['to'] } : txt(t('flow.says.its_email', 'its email')) }, at => parts('flow.says.mail', '{template} to {to}', at));
      },
    },
    skills: {
      verb: () => t('flow.verb.skills', 'Needs'), glyph: 'skill', add: () => t('flow.add.skills', 'Say what skills it needs'), on: ['case'], before: 'branch', part: SkillsStep, one: () => t('flow.a_skill', 'a skill'),
      load: async () => (await inject(Support).skills(true)).flatMap(k => k.skills.map(s => ({ ...s, group: k.name }))),
      says: (s, name) => (s['skills']?.length ? (s['skills'] as number[]).flatMap((id, i) => [...(i ? [txt(t('flow.and', 'and'))] : []), chip(name(id))]) : [need(t('flow.need.skills', 'Choose skills'))]),
    },
    enrol: {
      verb: () => t('flow.enrol', 'Enrol'), glyph: 'sequence', add: () => t('flow.add_enrol', 'Enrol in a sequence'), on: ['lead', 'contact'], before: 'branch', part: EnrolStep, one: () => t('flow.a_sequence', 'a sequence'), load: () => inject(MailApi).sequences(),
      says: (s, name) => [txt(t('flow.them_in', 'them in')), s['sequence'] ? chip(name(s['sequence'])) : need(t('flow.choose_sequence', 'Choose a sequence'))],
    },
  },
  triggers: {
    form: {
      label: () => t('flow.on.form', 'comes in by a form'), before: 'activity', part: FormStart, one: () => t('flow.need.form', 'a form'), load: async () => (await inject(CrmSetup).forms()).map(f => ({ ...f, id: f.id! })),
      says: (d, name) => told({ form: d['form'] ? chip(name(d['form'])) : lacks(t('flow.need.form', 'a form')) }, at => parts('flow.says.form', 'comes in by {form}', at)),
      why: () => t('flow.why_form', 'It came in by a form.'),
    },
    response_time: {
      label: () => t('flow.on_promise', 'has a promise warn or break'), on: ['case'], before: 'by_hand', part: PromiseStart, one: () => t('flow.any_promise_lower', 'a promise'),
      says: d => [txt(t('flow.has', 'has')), chip(d['metric'] ? promises().find(p => p[0] === d['metric'])![1] : t('flow.any_promise_lower', 'a promise')), txt(d['warning'] ? t('flow.warn', 'about to break') : t('flow.breaks', 'broken'))],
      why: r => t('flow.why_promise', '{metric, select, first_reply {The first reply’s promise} next_reply {The next reply’s promise} other {The resolution’s promise}} {warning, select, yes {warned it was about to break} other {broke}}.', { metric: r.cause?.['metric'] ?? '', warning: r.cause?.['warning'] ? 'yes' : 'no' }),
    },
  },
  fewest: { on: ['case'], about: () => t('flow.how_about', 'Only people of the team who are here, hold every skill the case needs and are under their most open cases at once take part. With nobody, the case waits in the team’s queue, saying what for, and goes to the first who can take it.') },
  async channels() {
    const setup = inject(SetupApi), { apps, teams } = await inject(MailApi).connections(), slack = !!apps?.some(a => a.kind === 'slack' && a.has_secret);
    return { slack, teamsChannels: teams?.channels, slackChannels: slack ? await setup.slackChannels().catch(() => undefined) : undefined };
  },
  words: {
    task: () => t('flow.like.task', 'Call about {name}', { name: '{{Name}}' }),
    merge: () => t('flow.like.merge', '{name} or {other}', { name: '{{Name}}', other: '{{Account.Name}}' }),
    until: () => t('flow.like.until', 'CloseDate - 7'),
    hours: () => t('flow.open_hours_about', 'Business hours: the case’s, or the company’s. An hour is an open hour; a day is an open day, to the same time of day.'),
    counted: () => t('flow.at_least_about', 'Counted on the record’s account, or the record itself when it has none. Left empty, one is enough.'),
  },
});
