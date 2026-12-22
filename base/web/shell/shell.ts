import { Service, computed, inject, signal } from '@angular/core';
import { Router } from '@angular/router';
import { Api, Obj, Place, Rec } from '../api';
import { t } from '../i18n';

/** A place to go; one of another app's says which, since it opens there. */
export interface Tab { label: string; link: string[]; object?: string; exact?: boolean; app?: string }

/** The objects whose place is a screen of their own rather than their list. */
const pages: Record<string, string[]> = { task: ['/tasks'], event: ['/calendar'] };
/** A place known by another name than its records': articles are Knowledge. */
const places: Record<string, () => string> = { article: () => t('shell.knowledge', 'Knowledge') };
const tabOf = (o: Obj): Tab => ({ label: places[o.name]?.() ?? o.plural_label, link: pages[o.name] ?? ['/o', o.name], object: o.name });

/** Setup's pages: the first six are its tabs, the rest are under More, before the Recycle Bin. Each label is read when it is shown, in the person's language. */
export const setupPages: [string, () => string][] = [
  ['objects', () => t('setup.page.objects', 'Object Manager')], ['flows', () => t('setup.page.flows', 'Flows')], ['pipelines', () => t('setup.page.pipelines', 'Pipelines')],
  ['access', () => t('setup.page.access', 'Access')], ['connections', () => t('setup.page.connections', 'Connections')], ['import', () => t('setup.page.import', 'Import')], ['people', () => t('setup.page.people', 'People')], ['company', () => t('setup.page.company', 'Company')],
  ['api', () => t('setup.page.api', 'API and webhooks')], ['capture', () => t('setup.page.capture', 'Activity capture')],
  ['storage', () => t('setup.page.storage', 'Storage')], ['audit', () => t('setup.page.audit', 'Audit trail')], ['scoring', () => t('setup.page.scoring', 'Lead scoring')], ['prospecting', () => t('setup.page.prospecting', 'Prospecting')], ['duplicates', () => t('setup.page.duplicates', 'Duplicate rules')],
  ['forms', () => t('setup.page.forms', 'Forms')], ['promises', () => t('setup.page.promises', 'Response times')], ['hours', () => t('setup.page.hours', 'Business hours')], ['mail', () => t('setup.page.mail', 'Support mail')], ['skills', () => t('setup.page.skills', 'Skills')],
  ['export', () => t('setup.page.export', 'Export')], ['about', () => t('setup.page.about', 'About')],
];
const setupTab = ([name, label]: [string, () => string]): Tab => ({ label: label(), link: ['/setup', name] });

/**
 * What the shell holds for every screen: which app is open (Sales, Service or Setup), its
 * tabs, the New form any screen can ask for, and where each place "Search or go to" knows is.
 */
@Service()
export class Shell {
  private readonly api = inject(Api);
  private readonly router = inject(Router);
  readonly app = signal<string>((this.api.browser && localStorage.getItem('crm.app')) || '');
  /** The New form, open over whatever screen asked for it. */
  readonly adding = signal<{ object: string; preset?: Rec; stay?: boolean } | undefined>(undefined);

  /** Where removed things wait: in Setup, with the fields and objects beside the records. */
  readonly bin = computed(() => (this.app() === 'setup' ? '/setup/bin' : '/bin'));
  readonly apps = computed(() => [...new Set((this.api.cat()?.tabs ?? []).map(t => t.app))]);
  readonly appName = computed(() => this.nameOf(this.app()));
  /** An app by its name in the person's language. */
  nameOf(app: string) { return ({ sales: () => t('app.sales', 'Sales'), service: () => t('app.service', 'Service'), setup: () => t('shell.setup', 'Setup') } as Record<string, () => string>)[app]?.() ?? app; }
  readonly tabs = computed<Tab[]>(() => {
    const home = (link: string): Tab => ({ label: t('shell.home', 'Home'), link: [link], exact: true });
    if (this.app() === 'setup') return [home('/setup'), ...setupPages.slice(0, 6).filter(([name]) => !(name === 'access' && this.api.cat()?.alone)).map(setupTab)];
    // The company's own objects follow Reports and Dashboards, so a new one moves no tab people know.
    const os = (this.api.cat()?.tabs ?? []).map(x => this.api.object(x.app === this.app() ? x.object : '')!).filter(Boolean), own = (mine: boolean) => os.filter(o => !!o.is_custom === mine).map(tabOf);
    return [home('/'), ...own(false),
      { label: t('shell.reports', 'Reports'), link: ['/reports'] }, { label: t('shell.dashboards', 'Dashboards'), link: ['/dashboards'] }, ...own(true)];
  });

  /**
   * Under More, after the tabs that do not fit, in one order whatever app is open: the forecast,
   * the calendar, campaigns, products and price books, mail's own places, then every other
   * object of the person's that has a list, each of another app saying which.
   */
  readonly more = computed<Tab[]>(() => {
    if (this.app() === 'setup') return setupPages.slice(6).map(setupTab);
    const cat = this.api.cat(), tabs = new Set(this.tabs().map(t => t.object)), first = ['event', 'campaign', 'product', 'price_book'];
    const os = (cat?.objects ?? []).filter(o => o.kind === 'record' && o.views?.length && !tabs.has(o.name));
    const forecast: Tab[] = this.api.object('opportunity') ? [{ label: t('shell.forecast', 'Forecast'), link: ['/forecast'] }] : [];
    // Mail's own places, for whoever writes to leads or contacts.
    const mail: Tab[] = this.api.object('lead')?.may.create || this.api.object('contact')?.may.create ? [{ label: t('shell.prospecting', 'Prospecting'), link: ['/prospecting'] }, { label: t('shell.sequences', 'Sequences'), link: ['/sequences'] }, { label: t('shell.templates', 'Templates'), link: ['/templates'] }, { label: t('shell.booking', 'Booking pages'), link: ['/booking'] }] : [];
    // Only a list opens in another app (a page of its own, as Tasks, opens where the person is), and only that says which.
    const of = (o: Obj): Tab => { const tab = o.name === 'event' ? { label: t('shell.calendar', 'Calendar'), link: ['/calendar'], object: o.name } : tabOf(o); return { ...tab, app: tab.link[0] === '/o' ? cat!.tabs.find(x => x.object === o.name)?.app : undefined }; };
    // Duplicates, where a manager and an Admin look for them: beside the forecast.
    const me = this.api.me(), same: Tab[] = me && (me.is_admin || me.roles.includes('manager')) ? [{ label: t('shell.duplicates', 'Duplicates'), link: ['/duplicates'] }] : [];
    return [...forecast, ...same, ...first.flatMap(n => os.filter(o => o.name === n)).map(of), ...mail, ...os.filter(o => !first.includes(o.name)).map(of)];
  });

  open(app: string) {
    this.app.set(app);
    localStorage.setItem('crm.app', app);
  }

  new(object: string, preset?: Rec, stay = false) {
    this.adding.set({ object, preset, stay });
  }

  /** The people of this company are kept at llocal, which answers this address on the app's own host. */
  address(p: Place): string | null {
    return p.kind === 'people' ? '/_llocal/app?tab=people' : null;
  }

  go(p: Place) {
    switch (p.kind) {
      case 'object': return this.router.navigate(['/o', p.name]);
      case 'bin': return this.router.navigate(['/bin']);
      case 'page': return this.router.navigate(['/' + p.name]);
      case 'app': this.open(p.name); return this.router.navigate([p.name === 'setup' ? '/setup' : '/']);
      case 'setup':
        this.open('setup');
        return ['fields', 'sections', 'columns', 'rules'].includes(p.name) ? this.router.navigate(['/setup', 'objects'], { queryParams: { tab: p.name } }) : this.router.navigate(['/setup', p.name]);
      case 'person':
        this.open('setup');
        return this.router.navigate(['/setup', 'people', p.name]);
      default: return this.router.navigate(['/']);
    }
  }
}
