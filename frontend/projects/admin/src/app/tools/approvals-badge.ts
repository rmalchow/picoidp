import { Injectable, inject, signal } from '@angular/core';
import { ToolsApi } from './tools-api';

/**
 * The number of approvals waiting for the caller: sign-ups and membership requests together, as GET /api/approvals
 * counts them. Zero when the caller decides neither. One shared instance (root): the side navigation shows `count`,
 * and the approvals page calls `refresh()` after it decides something, so both read the same number. A failed read
 * keeps the last known count.
 */
@Injectable({ providedIn: 'root' })
export class ApprovalsBadge {
  private readonly api = inject(ToolsApi);

  /** What waits for the caller: sign-ups plus membership requests, 0 when the caller decides neither. */
  readonly count = signal(0);

  /** Re-reads the pending count from the server. */
  async refresh(): Promise<void> {
    try {
      const a = await this.api.approvals();
      this.count.set(a.approver ? a.signups + a.requests : 0);
    } catch {
      // Keep the count already shown.
    }
  }
}
