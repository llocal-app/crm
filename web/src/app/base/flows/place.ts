import { Injectable, computed, inject, signal } from '@angular/core';
import { AccessSettings, FlowSpec, SetupApi } from '../setup/api';

/** Where the flows on show are kept: Setup, or a place of an app's own, which provides one of these with its page. */
@Injectable({ providedIn: 'root' })
export class FlowPlace {
  private readonly setup = inject(SetupApi);
  readonly root = signal<unknown[]>(['/setup', 'flows']);
  readonly within = signal(0);
  readonly here = computed(() => this.within() > 0);
  /** Who a step may name. */
  access(): Promise<AccessSettings> { return this.setup.access(); }
  to(...more: (string | number)[]) { return [...this.root(), ...more]; }
  mine(spec: FlowSpec) { return this.here() ? spec.within?.length === 1 && spec.within[0] === this.within() : true; }
}
