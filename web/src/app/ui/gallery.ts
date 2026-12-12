import { Component, computed, inject, signal } from '@angular/core';
import { FormField, FormRoot, form, maxLength, min, required, validate } from '@angular/forms/signals';
import { RouterLink, RouterLinkActive } from '@angular/router';
import {
  AgoPipe, Avatar, BytesPipe, Choices, ClockPipe, CountPipe, DayPipe, Dialog, DurationPipe, Empty, Field, FileButton, FileValue, Icon, MoneyPipe,
  MonthPipe, NumPipe, Period, Problem, Search, Segmented, SignedPipe, Skeleton, Stepper, Thumb, TimePipe, Toasts, Upload, addDays, quote, saving,
  today, weekStart,
} from '.';

// Every building block of the design system, with made-up records, as DESIGN.md shows them:
// each snippet there is copied from this file or from the sample screens. It uses nothing of
// the app's own, and nothing routes to it (the template's screenshot script adds a route to
// see it), but it is built with the app, so every snippet here still builds. Leave it as it is.

type Status = 'Draft' | 'Sent' | 'Paid' | 'Late';

/** A made-up photo: hills under a sun, in one hue. */
const picture = (hue: number) =>
  'data:image/svg+xml,' +
  encodeURIComponent(
    `<svg xmlns="http://www.w3.org/2000/svg" width="1200" height="800" viewBox="0 0 300 200"><defs><linearGradient id="g" x2="0" y2="1"><stop offset="0" stop-color="hsl(${hue} 50% 84%)"/><stop offset="1" stop-color="hsl(${hue} 42% 66%)"/></linearGradient></defs>` +
      `<rect width="300" height="200" fill="url(#g)"/><circle cx="222" cy="58" r="24" fill="hsl(${hue} 70% 94%)"/>` +
      `<path d="M0 200V128l70-52 60 46 54-38 116 86v30z" fill="hsl(${hue} 34% 46%)"/></svg>`,
  );
type Booking = { id: number; day: string; time: string; dog: string; client: string; service: string; minutes: number; status: 'Booked' | 'Done' | 'No-show' };

@Component({
  selector: 'app-gallery',
  imports: [
    AgoPipe, Avatar, BytesPipe, Choices, ClockPipe, CountPipe, DayPipe, Dialog, DurationPipe, Empty, Field, FileButton, FormField, FormRoot, Icon,
    MoneyPipe, MonthPipe, NumPipe, Period, Problem, RouterLink, RouterLinkActive, Search, Segmented, SignedPipe, Skeleton, Stepper, Thumb,
    TimePipe, Upload,
  ],
  styles: `
    .part { margin-bottom: var(--space-4); color: var(--ink-mute); font-size: var(--text-sm); font-weight: var(--weight-strong); }
    .demo { padding: var(--space-6); border-radius: var(--radius-xl); background: var(--ground); box-shadow: inset 0 0 0 1px var(--rule); }
    .demo > :last-child { margin-bottom: 0; }
    .demo .page-head > .btn.primary { position: static; min-height: var(--tap); padding: 0 var(--space-4); border-radius: var(--radius); box-shadow: none; }
    .picture { position: static; translate: none; }
    @media (max-width: 639.98px) { .demo { padding: var(--space-4); margin-inline: calc(-1 * var(--space-2)); } }
  `,
  template: `
    <header class="page-head">
      <div>
        <h1>Building blocks</h1>
        <p class="lede">Every part of the design system, as DESIGN.md shows it.</p>
      </div>
    </header>

    <section class="section">
      <h2 class="part">Page head</h2>
      <div class="demo">
        <header class="page-head">
          <div>
            <h1>Orders</h1>
            <p class="lede">Every order this month, newest first.</p>
          </div>
          <div class="actions">
            <button type="button" class="btn">Export</button>
          </div>
          <button type="button" class="btn primary"><ui-icon name="plus" />New order</button>
        </header>
      </div>
    </section>

    <section class="section">
      <h2 class="part">Buttons</h2>
      <div class="demo cluster">
        <button type="button" class="btn primary"><ui-icon name="plus" />New order</button>
        <button type="button" class="btn">Export</button>
        <button type="button" class="btn quiet">Cancel</button>
        <button type="button" class="btn quiet danger"><ui-icon name="trash" />Delete</button>
        <button type="button" class="btn danger">Delete 3 orders</button>
        <button type="button" class="btn small">Adjust</button>
      </div>
    </section>

    <section class="section">
      <h2 class="part">Stat tiles</h2>
      <div class="demo">
        <div class="stats">
          <div class="stat"><span class="stat-label">Open orders</span><span class="stat-value">{{ 12 | num }}</span><span class="stat-note">3 due this week</span></div>
          <div class="stat"><span class="stat-label">Paid this month</span><span class="stat-value">{{ 18420 | money: 'USD' : 0 }}</span><span class="stat-note good">Up 12% on last month</span></div>
          <div class="stat"><span class="stat-label">Late</span><span class="stat-value">{{ 2 | num }}</span><span class="stat-note bad">{{ 342.75 | money }} unpaid</span></div>
          <div class="stat"><span class="stat-label">Best customer</span><span class="stat-value">Hillside</span></div>
        </div>
      </div>
    </section>

    <section class="section">
      <h2 class="part">An agenda, by week</h2>
      <div class="demo">
        <div class="toolbar">
          <ui-period unit="week" [(value)]="week" />
        </div>
        @for (group of days(); track group.day) {
          <section class="section">
            <div class="section-head">
              <h2>{{ group.day | day }}</h2>
              <span class="meta">{{ group.bookings.length | count: 'booking' }}</span>
            </div>
            <ul class="list">
              @for (booking of group.bookings; track booking.id) {
                <li class="row">
                  <span class="row-time">{{ booking.time | clock }}</span>
                  <button type="button" class="row-main">
                    <span class="row-title">{{ booking.dog }}</span>
                    <span class="row-meta"><span>{{ booking.service }}, {{ booking.minutes | duration }}</span><span>{{ booking.client }}</span></span>
                  </button>
                  <span class="row-end">
                    @if (booking.status === 'Booked') {
                      <button type="button" class="btn small" (click)="noShow(booking)">No-show</button>
                    } @else {
                      <span class="badge" [class.good]="booking.status === 'Done'" [class.bad]="booking.status === 'No-show'">{{ booking.status }}</span>
                    }
                  </span>
                </li>
              }
            </ul>
          </section>
        } @empty {
          <ui-empty class="compact" icon="calendar" heading="Nothing booked this week">
            <p>Bookings for these days show here, by day and time.</p>
          </ui-empty>
        }
      </div>
    </section>

    <section class="section">
      <h2 class="part">Search, filter, and rows with an action</h2>
      <div class="demo">
        <div class="toolbar">
          <ui-search label="Search stock" [(value)]="query" />
          <ui-segmented label="Show" [options]="shows" [(value)]="show" />
        </div>
        <ul class="list">
          @for (product of products(); track product.id) {
            <li class="row">
              <a class="row-main" [routerLink]="['/products', product.id]">
                <span class="row-title">{{ product.name }}</span>
                <span class="row-meta"><span>{{ product.supplier }}</span><span>Reorder at {{ product.reorder | num }}</span></span>
              </a>
              <span class="row-end">
                @if (product.count <= product.reorder) {
                  <span class="badge bad">Low</span>
                }
                <ui-stepper [label]="product.name" [value]="product.count" (valueChange)="setCount(product.id, $event)" />
              </span>
            </li>
          }
        </ul>
      </div>
    </section>

    <section class="section">
      <h2 class="part">A history, with changes</h2>
      <div class="demo">
        <ul class="list">
          @for (change of changes; track change.id) {
            <li class="row">
              <div class="row-main">
                <span class="row-title">{{ change.reason }}</span>
                <span class="row-meta"><span>{{ change.by }}</span><span>{{ change.at | ago }}</span></span>
              </div>
              <span class="row-end"><span class="delta" [class.good]="change.change > 0" [class.bad]="change.change < 0">{{ change.change | signed }}</span></span>
            </li>
          }
        </ul>
      </div>
    </section>

    <section class="section">
      <h2 class="part">What people wrote</h2>
      <div class="demo">
        <ul class="list">
          @for (comment of comments; track comment.id) {
            <li class="row">
              <ui-avatar [name]="comment.by" />
              <div class="row-main">
                <span class="row-title">{{ comment.by }}</span>
                <p class="row-text">{{ comment.text }}</p>
                <span class="row-meta"><span>{{ comment.rating }} of 5</span><span>{{ comment.at | ago }}</span></span>
              </div>
            </li>
          }
        </ul>
      </div>
    </section>

    <section class="section">
      <h2 class="part">Table, cards on a phone</h2>
      <div class="demo">
        <div class="table-wrap">
          <table class="table">
            <thead>
              <tr><th>Customer</th><th class="hide-phone">Order</th><th>Status</th><th>Due</th><th class="num">Total</th><th class="actions"><span class="sr-only">Actions</span></th></tr>
            </thead>
            <tbody>
              @for (order of orders; track order.id) {
                <tr>
                  <td data-label="Customer"><a class="cell-link" [routerLink]="['/orders', order.id]">{{ order.customer }}</a></td>
                  <td data-label="Order" class="hide-phone">#{{ order.id }}</td>
                  <td data-label="Status"><span class="badge" [class]="tone[order.status]">{{ order.status }}</span></td>
                  <td data-label="Due">{{ order.due | day }}</td>
                  <td data-label="Total" class="num">{{ order.total | money }}</td>
                  <td class="actions"><button type="button" class="btn small" (click)="toasts.show('Reminder sent')">Remind</button></td>
                </tr>
              }
            </tbody>
          </table>
        </div>
      </div>
    </section>

    <section class="section">
      <h2 class="part">Cards</h2>
      <div class="demo">
        <div class="cards">
          @for (customer of customers; track customer.id) {
            <a class="card" [routerLink]="['/customers', customer.id]">
              <h3>{{ customer.name }}</h3>
              <p>{{ customer.orders | count: 'order' }} this month</p>
              <span class="badge" [class]="tone[customer.status]">{{ customer.status }}</span>
            </a>
          }
        </div>
      </div>
    </section>

    <section class="section">
      <h2 class="part">Badges and notices</h2>
      <div class="demo stack">
        <div class="cluster">
          <span class="badge">Draft</span>
          <span class="badge info">Sent</span>
          <span class="badge good">Paid</span>
          <span class="badge warn">Due soon</span>
          <span class="badge bad">Late</span>
        </div>
        <p class="notice"><ui-icon name="info" />This booking is in the past, so it can’t be moved.</p>
        <p class="notice warn"><ui-icon name="alert" />Only managers can change prices.</p>
      </div>
    </section>

    <section class="section">
      <h2 class="part">Tabs</h2>
      <div class="demo">
        <nav class="tabs" aria-label="Order">
          <a routerLink="/gallery" routerLinkActive="active" ariaCurrentWhenActive="page">Details</a>
          <a routerLink="/gallery/payments" routerLinkActive="active" ariaCurrentWhenActive="page">Payments</a>
          <a routerLink="/gallery/history" routerLinkActive="active" ariaCurrentWhenActive="page">History</a>
          <a routerLink="/gallery/files" routerLinkActive="active" ariaCurrentWhenActive="page">Notes</a>
        </nav>
      </div>
    </section>

    <section class="section">
      <h2 class="part">A form on a page of its own</h2>
      <div class="demo">
        <form class="form" [formRoot]="order">
          <fieldset class="form-section">
            <legend>Order</legend>
            <ui-field label="Customer">
              <select [formField]="order.customer">
                <option value="" disabled>Pick a customer</option>
                @for (customer of customers; track customer.id) {
                  <option [value]="customer.id">{{ customer.name }}</option>
                }
              </select>
            </ui-field>
            <div class="form-row">
              <ui-field label="Day"><input type="date" [formField]="order.day" /></ui-field>
              <ui-field label="Time"><input type="time" [formField]="order.time" /></ui-field>
            </div>
            <div class="form-row">
              <ui-field label="Boxes"><ui-stepper [formField]="order.boxes" /></ui-field>
              <ui-field label="Price" help="In dollars, for each box."><input type="number" step="0.01" [formField]="order.price" /></ui-field>
            </div>
          </fieldset>
          <fieldset class="form-section">
            <legend>Delivery</legend>
            <ui-field label="Days it can come"><ui-choices [options]="weekdays" [formField]="order.days" /></ui-field>
            <ui-field label="Note"><textarea [formField]="order.note" rows="3"></textarea></ui-field>
            <label class="checkbox"><input type="checkbox" [formField]="order.receipt" />Email a receipt</label>
          </fieldset>
          @for (error of order().errors(); track error) {
            <p class="form-error" role="alert"><ui-icon name="alert" />{{ error.message }}</p>
          }
          <div class="form-actions">
            <button type="button" class="btn quiet">Cancel</button>
            <button class="btn primary" [disabled]="order().submitting()">Save order</button>
          </div>
        </form>
      </div>
    </section>

    <section class="section">
      <h2 class="part">A change that can’t be zero</h2>
      <div class="demo">
        <form class="form" [formRoot]="adjust">
          <div class="form-row">
            <ui-field label="Change" help="Less stock is a minus: −3."><input type="number" step="1" [formField]="adjust.change" /></ui-field>
            <ui-field label="Reason"><input [formField]="adjust.reason" autocomplete="off" /></ui-field>
          </div>
        </form>
      </div>
    </section>

    <section class="section">
      <h2 class="part">A record’s facts</h2>
      <div class="demo">
        <dl class="facts">
          <div><dt>Status</dt><dd><span class="badge good">Paid</span></dd></div>
          <div><dt>Due</dt><dd>{{ '2026-12-04' | day }}</dd></div>
          <div><dt>Total</dt><dd class="num">{{ 1284.5 | money }}</dd></div>
          <div><dt>Phone</dt><dd><a href="tel:+15555550147">(555) 555-0147</a></dd></div>
          <div><dt>Email</dt><dd><a href="mailto:orders@hillside.example">orders&#64;hillside.example</a></dd></div>
        </dl>
      </div>
    </section>

    <section class="section">
      <h2 class="part">Photos: in rows, on cards, on a record’s page, as a fact</h2>
      <div class="demo stack">
        <ul class="list">
          @for (product of pictured; track product.id) {
            <li class="row">
              <ui-thumb [src]="product.photo" />
              <a class="row-main" [routerLink]="['/products', product.id]">
                <span class="row-title">{{ product.name }}</span>
                <span class="row-meta"><span>{{ product.supplier }}</span><span>{{ product.price | money }}</span></span>
              </a>
              <span class="row-end"><ui-icon name="chevron-right" /></span>
            </li>
          }
        </ul>
        <div class="cards">
          @for (product of pictured; track product.id) {
            <a class="card" [routerLink]="['/products', product.id]">
              <ui-thumb [src]="product.photo" />
              <h3>{{ product.name }}</h3>
              <p>{{ product.supplier }}</p>
            </a>
          }
        </div>
        <div>
          <a class="photo" [href]="pictured[0].photo" target="_blank"><img [src]="pictured[0].photo" [alt]="'Photo of ' + pictured[0].name" /></a>
          <dl class="facts">
            <div><dt>Label</dt><dd><ui-thumb [src]="pictured[1].photo" /></dd></div>
            <div><dt>Supplier</dt><dd>{{ pictured[1].supplier }}</dd></div>
          </dl>
        </div>
      </div>
    </section>

    <section class="section">
      <h2 class="part">Adding photos and files</h2>
      <div class="demo stack">
        <div class="form">
          <ui-field label="Photo"><ui-upload [(value)]="noPhoto" /></ui-field>
          <ui-field label="Photo"><ui-upload [(value)]="aPhoto" /></ui-field>
          <ui-field label="Receipt"><ui-upload kind="file" [(value)]="aFile" /></ui-field>
        </div>
        <section>
          <div class="section-head">
            <h2>Files</h2>
            <ui-file-button label="Add a file" [send]="addFile" />
          </div>
          <ul class="list">
            @for (file of files(); track file.id) {
              <li class="row" animate.enter="enter" animate.leave="leave">
                <ui-thumb [src]="file.address" [name]="file.name" />
                <a class="row-main" [href]="file.address" [attr.download]="file.name">
                  <span class="row-title">{{ file.name }}</span>
                  <span class="row-meta"><span>{{ file.size | bytes }}</span><span>{{ file.by }}, {{ file.at | ago }}</span></span>
                </a>
                <span class="row-end">
                  <button type="button" class="btn quiet icon" [attr.aria-label]="'Delete ' + file.name" (click)="removeFile(file)"><ui-icon name="trash" /></button>
                </span>
              </li>
            }
          </ul>
        </section>
      </div>
    </section>

    <section class="section">
      <h2 class="part">Empty, loading, failed</h2>
      <div class="demo stack">
        <ui-empty icon="inbox" heading="No orders yet">
          <p>Orders you add show here, newest first.</p>
          <button type="button" class="btn primary"><ui-icon name="plus" />Add the first order</button>
        </ui-empty>
        <ui-skeleton [rows]="3" />
        <ui-problem heading="The orders didn’t load" (retry)="tried.set(tried() + 1)" />
      </div>
    </section>

    <section class="section">
      <h2 class="part">Dialog and toast</h2>
      <div class="demo stack">
        <div class="cluster">
          <button type="button" class="btn" (click)="confirming.set(true)"><ui-icon name="trash" />Clear paid orders</button>
          <button type="button" class="btn" (click)="toasts.show('Saved')">Show a toast</button>
        </div>
        <div class="toast picture"><p>Deleted “Hillside Café, Dec 4”</p><button type="button" class="btn"><ui-icon name="undo" />Undo</button><button type="button" class="btn icon" aria-label="Dismiss"><ui-icon name="close" /></button></div>
      </div>
      <ui-dialog heading="Clear 3 paid orders?" [open]="confirming()" (closed)="confirming.set(false)">
        <div class="dialog-body">
          <p>They go for everyone, with their payments. This can’t be undone.</p>
        </div>
        <footer class="dialog-foot">
          <button type="button" class="btn quiet" (click)="confirming.set(false)">Cancel</button>
          <button type="button" class="btn danger" (click)="confirming.set(false)">Clear 3 orders</button>
        </footer>
      </ui-dialog>
    </section>

    <section class="section">
      <h2 class="part">People, and more of a list</h2>
      <div class="demo stack">
        <div class="cluster">
          <ui-avatar name="Dana Ruiz" size="small" />
          <ui-avatar name="Sam Lee" />
          <ui-avatar name="Priya Natarajan" size="large" />
        </div>
        <div class="more">
          <button type="button" class="btn" (click)="limit.set(limit() + 50)">Show more</button>
          <p class="meta">Showing {{ limit() }} of {{ 120 | num }}</p>
        </div>
      </div>
    </section>

    <section class="section">
      <h2 class="part">Days, times, numbers and counts</h2>
      <div class="demo">
        <dl class="facts">
          <div><dt><code>| day</code></dt><dd>{{ today | day }}, {{ '2026-12-04' | day }}</dd></div>
          <div><dt><code>| day: 'mid'</code></dt><dd>Due {{ today | day: 'mid' }}</dd></div>
          <div><dt><code>| month</code></dt><dd>{{ today | month }}</dd></div>
          <div><dt><code>| clock</code></dt><dd>{{ '14:30' | clock }}</dd></div>
          <div><dt><code>| day</code>, <code>| clock</code></dt><dd>{{ '2026-12-03' | day }}, {{ '14:30' | clock }}</dd></div>
          <div><dt><code>| duration</code></dt><dd>{{ 45 | duration }}, {{ 90 | duration }}</dd></div>
          <div><dt><code>| time</code></dt><dd>At {{ added | time }}</dd></div>
          <div><dt><code>| ago</code></dt><dd>Added {{ added | ago }}</dd></div>
          <div><dt><code>| num</code></dt><dd>{{ 1284.5 | num }}</dd></div>
          <div><dt><code>| money</code></dt><dd>{{ 1284.5 | money }}</dd></div>
          <div><dt><code>| signed</code></dt><dd>{{ 4 | signed }}, {{ -3 | signed }}</dd></div>
          <div><dt><code>| count: 'order'</code></dt><dd>{{ 0 | count: 'order' }}, {{ 1 | count: 'order' }}, {{ 12 | count: 'order' }}</dd></div>
        </dl>
      </div>
    </section>
  `,
})
export class Gallery {
  protected readonly toasts = inject(Toasts);
  protected readonly today = today();
  protected readonly added = new Date(Date.now() - 3 * 3_600_000).toISOString();
  protected readonly tone: Record<Status, string> = { Draft: '', Sent: 'info', Paid: 'good', Late: 'bad' };
  protected readonly orders: { id: number; customer: string; status: Status; due: string; total: number }[] = [
    { id: 1042, customer: 'Hillside Café', status: 'Paid', due: '2026-12-04', total: 1284.5 },
    { id: 1041, customer: 'Northside Print Co.', status: 'Sent', due: '2026-12-01', total: 918 },
    { id: 1040, customer: 'Blue Door Books', status: 'Late', due: '2026-11-20', total: 342.75 },
  ];
  protected readonly customers: { id: number; name: string; orders: number; status: Status }[] = [
    { id: 1, name: 'Hillside Café', orders: 4, status: 'Paid' },
    { id: 2, name: 'Northside Print Co.', orders: 1, status: 'Sent' },
    { id: 3, name: 'Blue Door Books', orders: 2, status: 'Late' },
  ];
  protected readonly changes = [
    { id: 2, reason: 'Rush on Saturday morning', by: 'Sam Lee', at: this.added, change: -3 },
    { id: 1, reason: 'Delivery from Cowboy Roasters', by: 'Dana Ruiz', at: this.added, change: 4 },
  ];

  protected readonly pictured = [
    { id: 1, name: 'Espresso beans, 1 kg', supplier: 'Cowboy Roasters', price: 24, photo: picture(28) },
    { id: 2, name: 'Oat milk, 1 l', supplier: 'Valley Foods', price: 3.5, photo: picture(200) },
    { id: 3, name: '12 oz cups', supplier: 'Valley Foods', price: 0.12, photo: '' },
  ];
  protected readonly noPhoto = signal<FileValue>(null);
  protected readonly aPhoto = signal<FileValue>(picture(140));
  protected readonly aFile = signal<FileValue>(new File([new Uint8Array(248_000)], 'Quote 2026-118.pdf', { type: 'application/pdf' }));
  protected readonly files = signal([
    { id: 1, name: 'Quote 2026-118.pdf', size: 248_000, by: 'Dana Ruiz', at: this.added, address: 'files/quote.pdf' },
    { id: 2, name: 'Broken sign.jpg', size: 412_000, by: 'Sam Lee', at: this.added, address: picture(10) },
  ]);
  protected readonly addFile = async (file: File) => {
    await new Promise(done => setTimeout(done, 600));
    this.files.update(all => [...all, { id: all.length + 1, name: file.name, size: file.size, by: 'Dana Ruiz', at: new Date().toISOString(), address: URL.createObjectURL(file) }]);
  };

  protected removeFile(file: { id: number; name: string }) {
    this.files.update(all => all.filter(f => f.id !== file.id));
    this.toasts.show(`Deleted ${quote(file.name)}`);
  }

  protected readonly comments = [
    { id: 1, by: 'Priya Natarajan', rating: 5, at: this.added, text: 'The best thing we read this year. The middle drags a little, but the last fifty pages are worth it.' },
    { id: 2, by: 'Sam Lee', rating: 3, at: this.added, text: 'Slow for me.' },
  ];

  private readonly stock = signal([
    { id: 1, name: 'Espresso beans, 1 kg', supplier: 'Cowboy Roasters', count: 2, reorder: 4 },
    { id: 2, name: 'Oat milk, 1 l', supplier: 'Valley Foods', count: 18, reorder: 12 },
    { id: 3, name: '12 oz cups', supplier: 'Valley Foods', count: 340, reorder: 200 },
  ]);
  protected readonly shows = [
    { value: 'all', label: 'All' },
    { value: 'low', label: 'Low' },
  ] as const;
  protected readonly show = signal<'all' | 'low'>('all');
  protected readonly query = signal('');
  protected readonly products = computed(() =>
    this.stock().filter(p => (this.show() === 'all' || p.count <= p.reorder) && p.name.toLowerCase().includes(this.query().trim().toLowerCase())),
  );

  private readonly bookings = signal<Booking[]>([
    { id: 1, day: today(), time: '09:00', dog: 'Biscuit', client: 'Maria Lopez', service: 'Full groom', minutes: 90, status: 'Done' },
    { id: 2, day: today(), time: '11:30', dog: 'Pepper', client: 'Maria Lopez', service: 'Bath', minutes: 45, status: 'Booked' },
    { id: 3, day: addDays(today(), 1), time: '14:00', dog: 'Moose', client: 'Tom Whitaker', service: 'Nail trim', minutes: 15, status: 'Booked' },
  ]);
  protected readonly week = signal(weekStart(today()));
  protected readonly days = computed(() => {
    const end = addDays(this.week(), 7);
    const shown = this.bookings()
      .filter(b => b.day >= this.week() && b.day < end)
      .sort((a, b) => (a.day + a.time).localeCompare(b.day + b.time));
    return [...new Set(shown.map(b => b.day))].map(day => ({ day, bookings: shown.filter(b => b.day === day) }));
  });

  protected readonly limit = signal(50);
  protected readonly tried = signal(0);
  protected readonly confirming = signal(false);

  protected readonly weekdays = ['Mon', 'Tue', 'Wed', 'Thu', 'Fri'];
  private readonly draft = signal({ customer: '', day: '', time: '', boxes: 1, price: null as number | null, days: ['Mon'], note: '', receipt: true });
  protected readonly order = form(
    this.draft,
    o => {
      required(o.customer, { message: 'Pick the customer.' });
      required(o.day, { message: 'Pick the day it is for.' });
      min(o.boxes, 1);
      required(o.price, { message: 'Give the price of a box.' });
      min(o.price, 0);
      maxLength(o.note, 2000);
    },
    { submission: saving(async () => this.toasts.show('Saved')) },
  );

  private readonly change = signal({ change: 0 as number | null, reason: '' });
  protected readonly adjust = form(this.change, a => {
    required(a.change, { message: 'Enter the change, like 4 or -3.' });
    validate(a.change, ({ value }) => (value() === 0 ? { kind: 'zero', message: 'Enter a change other than 0.' } : undefined));
    required(a.reason, { message: 'Say why the count changed.' });
  });

  constructor() {
    this.order.price().markAsTouched();
    this.adjust.change().markAsTouched();
  }

  protected setCount(id: number, count: number | null) {
    this.stock.update(all => all.map(p => (p.id === id ? { ...p, count: count ?? 0 } : p)));
  }

  protected noShow(booking: Booking) {
    this.bookings.update(all => all.map(b => (b.id === booking.id ? { ...b, status: 'No-show' } : b)));
  }
}
