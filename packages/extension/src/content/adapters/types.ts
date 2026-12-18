import { MessageInput, PlatformId } from '../../shared/types';

export interface PlatformAdapter {
  readonly platform: PlatformId;
  readonly name: string;
  readonly urlPatterns: RegExp[];
  /** Preferred CSS selectors for the active chat composer input box */
  readonly inputSelectors?: string[];
  match(url: URL): boolean;
  /**
   * Optional DOM-level verification for host pages that share a URL with non-AI views
   * (e.g. Google Search switching into AI Mode dynamically without udm=50 in URL).
   */
  matchDom?(url: URL, doc: Document): boolean;
  /**
   * Extracts an explicit, platform-assigned conversation ID from the URL/route.
   * Returns null when on a homepage or unassigned new-chat route (e.g. chatgpt.com/, claude.ai/new).
   */
  getExplicitConversationId(url: URL, doc?: Document): string | null;
  /**
   * Returns explicit conversation ID if present, otherwise a deterministic fallback ID.
   */
  getConversationId(url: URL, doc: Document): string | null;
  getTitle(doc: Document, messages?: MessageInput[]): string;
  getModel?(doc: Document): string;
  extractMessages(doc: Document): Promise<MessageInput[]>;
  isStreaming(doc: Document): boolean;
}
