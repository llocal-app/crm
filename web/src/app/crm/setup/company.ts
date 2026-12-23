import { Component, computed, inject, input, signal } from '@angular/core';
import { refusal } from '../../base/api';
import { t } from '../../base/i18n';
import { Typed } from '../../base/form/typed';
import { Glyph, Info } from '../../base/marks/marks';
import type { Company } from '../../base/setup/api';
import type { SetupCompany } from '../../base/setup/company';
import { CrmSetup } from './api';

interface Quoting extends Company { quote_terms: string; tax_rate: number; document_address: string; document_phone: string; document_email: string; document_tax_number: string; has_logo: boolean }

@Component({
  selector: 'app-company-quotes',
  imports: [Glyph, Info, Typed],
  host: { style: 'display:contents' },
  template: `
    <section class="card co" [attr.aria-label]="t('company.quotes', 'Quotes')">
      <div class="field"><label for="co-t">{{ t('audit.quote_terms', 'Quote terms') }}<app-info [text]="t('company.terms_about', 'Every new quote starts with these terms, and its page shows them under the totals. A quote can change its own.')" /></label>
        <textarea id="co-t" rows="5" [placeholder]="t('company.terms_like', 'Prices hold until the date above. Half is due with the order.')" [value]="c().quote_terms" (input)="page().set({ quote_terms: $any($event.target).value })"></textarea>
      </div>
      <div class="field"><label for="co-r">{{ t('company.tax_rate', 'Sales tax') }}<app-info [text]="t('company.tax_rate_about', 'Every quote adds it on its lines. A customer or a line marked tax exempt pays none, and its quote says so. A quote already sent keeps the tax it was sent with.')" /></label>
        <span class="co-pct"><input id="co-r" inputmode="decimal" [typed]="c().tax_rate" [class.invalid]="page().said() === 'tax_rate'" (input)="page().set({ tax_rate: +$any($event.target).value.replace(',', '.') })" /><span aria-hidden="true">%</span></span>
      </div>
    </section>
    <section class="card co" aria-labelledby="co-d">
      <p class="field-label" id="co-d">{{ t('company.documents', 'On documents') }}<app-info [text]="t('company.documents_about', 'What every quote is signed with: your mark, your address as you write it, how to reach you, and your registration or tax number.')" /></p>
      <div class="co-logo">
        <span class="co-mark">@if (c().has_logo) {<img [src]="'/api/setup/company/logo?v=' + logoAt()" [alt]="t('company.logo', 'Logo')" />} @else {<b>{{ (c().name || '?').slice(0, 1).toUpperCase() }}</b>}</span>
        <label class="btn sm">{{ c().has_logo ? t('company.logo_change', 'Change logo') : t('company.logo_add', 'Add a logo') }}<input type="file" accept="image/png,image/jpeg,image/webp,image/gif" hidden (change)="logo($any($event.target).files?.[0]); $any($event.target).value = ''" /></label>
        @if (c().has_logo) {<button type="button" class="btn quiet sm" (click)="logo(null)">{{ t('company.logo_remove', 'Remove') }}</button>}
        @if (logoSaid()) {<span class="form-error" role="alert"><app-i m="late" [s]="16" />{{ logoSaid() }}</span>}
      </div>
      <div class="field"><label for="co-a">{{ t('company.address', 'Address') }}</label><textarea id="co-a" rows="3" [value]="c().document_address" [class.invalid]="page().said() === 'document_address'" (input)="page().set({ document_address: $any($event.target).value })"></textarea></div>
      <div class="field"><label for="co-p">{{ t('company.phone', 'Phone') }}</label><input id="co-p" type="tel" [value]="c().document_phone" (input)="page().set({ document_phone: $any($event.target).value })" /></div>
      <div class="field"><label for="co-e">{{ t('company.email', 'Email') }}</label><input id="co-e" type="email" [value]="c().document_email" [class.invalid]="page().said() === 'document_email'" (input)="page().set({ document_email: $any($event.target).value })" /></div>
      <div class="field"><label for="co-x">{{ t('company.tax_number', 'Registration or tax number') }}</label><input id="co-x" [value]="c().document_tax_number" (input)="page().set({ document_tax_number: $any($event.target).value })" /></div>
    </section>
  `,
})
export class CompanyQuotes {
  readonly page = input.required<SetupCompany>();
  private readonly setup = inject(CrmSetup);
  protected readonly t = t;
  protected readonly c = computed(() => this.page().c() as Quoting);
  protected readonly logoSaid = signal('');
  protected readonly logoAt = signal(Date.now());
  protected async logo(file: File | null | undefined) {
    if (file === undefined) return;
    this.logoSaid.set('');
    try {
      await this.setup.setLogo(file);
      this.logoAt.set(Date.now());
      for (const sig of [this.page().c, this.page().saved]) sig.update(c => ({ ...c!, has_logo: !!file }));
    } catch (e) {
      this.logoSaid.set(refusal(e).lines[0].text);
    }
  }
}
