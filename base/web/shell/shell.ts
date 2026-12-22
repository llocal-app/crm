import { Service, computed, inject, signal } from '@angular/core';
import { Router } from '@angular/router';
import { Api, Obj, Place, Rec } from '../api';
import { t } from '../i18n';
import { Page, app } from '../manifest';
import type { Meaning } from '../marks/marks-shell';

/** A place to go; one of another app's says which, since it opens there. */
export interface Tab { label: string; link: string[]; object?: string; exact?: boolean; app?: string; glyph?: Meaning }

const tabOf = (o: Obj): Tab => { const f = app.objects[o.name]; return { label: f?.label?.() ?? o.plural_label, link: f?.page ?? ['/o', o.name], object: o.name }; };
const pageOf = (p: Page): Tab => ({ label: p.label(), link: p.link, glyph: p.glyph });

const setupLabels: Record<string, () => string> = {
  objects: () => t('setup.page.objects', 'Object Manager'), flows: () => t('setup.page.flows', 'Flows'), pipelines: () => t('setup.page.pipelines', 'Pipelines'),
  access: () => t('setup.page.access', 'Access'), import: () => t('setup.page.import', 'Import'), people: () => t('setup.page.people', 'People'), company: () => t('setup.page.company', 'Company'),
  api: () => t('setup.page.api', 'API and webhooks'), storage: () => t('setup.page.storage', 'Storage'), audit: () => t('setup.page.audit', 'Audit trail'),
  duplicates: () => t('setup.page.duplicates', 'Duplicate rules'), forms: () => t('setup.page.forms', 'Forms'), export: () => t('setup.page.export', 'Export'), about: () => t('setup.page.about', 'About'),
};
const setupGlyphs: Record<string, Meaning> = { flows: 'flow', pipelines: 'adjust' };
/** Setup's pages: the first six are its tabs, the rest are under More. */
const setupPages = () => app.setup.map((p): Tab => { const [name, label] = typeof p === 'string' ? [p, setupLabels[p]] : p; return { label: label(), link: ['/setup', name], glyph: setupGlyphs[name] }; });

/**
 * What the shell holds for every screen: which app is open (Sales, Service or Setup), its
 * tabs, the New form any screen can ask for, and where each place "Search or go to" knows is.
 */
@Service()
export class Shell {
  private readonly api = inject(Api);
  private readonly router = inject(Router);
  readonly app = signal<string>((this.api.browser && localStorage.getItem(`${app.id}.app`)) || '');
  /** The New form, open over whatever screen asked for it. */
  readonly adding = signal<{ object: string; preset?: Rec; stay?: boolean } | undefined>(undefined);

  /** Where removed things wait: in Setup, with the fields and objects beside the records. */
  readonly bin = computed(() => (this.app() === 'setup' ? '/setup/bin' : '/bin'));
  readonly apps = computed(() => [...new Set((this.api.cat()?.tabs ?? []).map(t => t.app))]);
  readonly appName = computed(() => this.nameOf(this.app()));
  /** An app by its name in the person's language. */
  nameOf(name: string) { return name === 'setup' ? t('shell.setup', 'Setup') : (app.apps[name]?.label() ?? name); }
  readonly tabs = computed<Tab[]>(() => {
    const home = (link: string): Tab => ({ label: t('shell.home', 'Home'), link: [link], exact: true });
    if (this.app() === 'setup') return [home('/setup'), ...setupPages().slice(0, 6).filter(p => !(p.link[1] === 'access' && this.api.cat()?.alone))];
    // The company's own objects follow Reports and Dashboards, so a new one moves no tab people know.
    const os = (this.api.cat()?.tabs ?? []).map(x => this.api.object(x.app === this.app() ? x.object : '')!).filter(Boolean), own = (mine: boolean) => os.filter(o => !!o.is_custom === mine).map(tabOf);
    return [home('/'), ...own(false),
      { label: t('shell.reports', 'Reports'), link: ['/reports'], glyph: 'report' }, { label: t('shell.dashboards', 'Dashboards'), link: ['/dashboards'], glyph: 'dashboard' }, ...own(true)];
  });

  /** Under More, after the tabs that do not fit: the app's own order, then every other object of the person's that has a list, each of another app saying which. */
  readonly more = computed<Tab[]>(() => {
    if (this.app() === 'setup') return setupPages().slice(6);
    const cat = this.api.cat(), tabs = new Set(this.tabs().map(t => t.object)), me = this.api.me();
    const os = (cat?.objects ?? []).filter(o => o.kind === 'record' && o.views?.length && !tabs.has(o.name));
    const of = (o: Obj): Tab => { const tab = tabOf(o); return { ...tab, app: tab.link[0] === '/o' ? cat!.tabs.find(x => x.object === o.name)?.app : undefined }; };
    return [...app.more.flatMap(x => {
      if (typeof x !== 'string') return !x.when || x.when(this.api) ? [pageOf(x)] : [];
      if (x === 'duplicates') return me && (me.is_admin || me.roles.includes('manager')) ? [{ label: t('shell.duplicates', 'Duplicates'), link: ['/duplicates'] }] : [];
      return os.filter(o => o.name === x).map(of);
    }), ...os.filter(o => !app.more.includes(o.name)).map(of)];
  });

  open(name: string) {
    this.app.set(name);
    localStorage.setItem(`${app.id}.app`, name);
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
