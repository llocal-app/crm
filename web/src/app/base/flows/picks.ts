import { Injector, Service, computed, inject, runInInjectionContext, signal } from '@angular/core';
import { Api } from '../api';
import { t } from '../i18n';
import { AccessSettings, SetupApi, Webhook } from '../setup/api';
import { FlowPlace } from './place';
import { Channels, Choice, own, ownCondition, ownStep, ownTrigger } from './kinds';
import { Names, slackName } from './words';

export interface Picks extends Partial<Channels> { mails?: { people: boolean; outside: boolean }; access?: AccessSettings; webhooks: Webhook[]; own: Record<string, Choice[]>; places?: Choice[]; held?: Choice[] }

@Service()
export class FlowPicks {
  private readonly api = inject(Api);
  private readonly setup = inject(SetupApi);
  private readonly injector = inject(Injector);
  private readonly place = inject(FlowPlace);
  readonly picks = signal<Picks>({ webhooks: [], own: {} });
  readonly names = computed<Names>(() => {
    const p = this.picks(), a = p.access;
    return {
      user: id => a?.people.find(x => x.id === id)?.name ?? this.api.people().get(id) ?? (a ? t('audit.someone', 'Someone gone') : t('flow.someone', 'someone')),
      team: id => a?.teams.find(x => x.id === id)?.name ?? (a ? t('flow.gone_team', 'A team that is gone') : t('flow.a_team', 'a team')),
      role: name => a?.roles.find(x => x.name === name)?.title ?? name,
      webhook: id => p.webhooks.find(x => x.id === id)?.name ?? t('flow.an_address', 'an address'),
      own: kind => id => p.own[kind]?.find(x => x.id === id)?.name ?? (ownStep(kind) ?? ownTrigger(kind) ?? ownCondition(kind))!.one!(),
      teams: id => p.teamsChannels?.find(x => x.id === id)?.name ?? t('flow.a_teams_channel', 'a Teams channel'),
      slack: (id, named) => slackName(p.slackChannels, id, named),
    };
  });

  /** What is set up in another tab is here once this one is looked at again. */
  loadOnReturn() { addEventListener('focus', () => this.load(), { once: true }); }
  headed(hook: number, headers: string[]) { this.picks.update(p => ({ ...p, webhooks: p.webhooks.map(h => (h.id === hook ? { ...h, headers } : h)) })); }
  load() {
    const got = (more: Partial<Picks>) => this.picks.update(p => ({ ...p, ...more })), none = () => {};
    this.place.access().then(access => got({ access }), none);
    this.setup.mails('flow').then(mails => got({ mails }), none);
    if (!this.place.here() || this.api.admin()) this.setup.webhooks().then(webhooks => got({ webhooks }), none);
    runInInjectionContext(this.injector, () => {
      for (const [name, its] of [...Object.entries(own().steps), ...Object.entries(own().triggers), ...Object.entries(own().conditions ?? {})]) its.load?.().then(all => got({ own: { ...this.picks().own, [name]: all } }), none);
      own().channels?.().then(got, none);
      own().kept?.places().then(places => got({ places }), none);
      own().kept?.held().then(held => got({ held }), none);
    });
  }
}
