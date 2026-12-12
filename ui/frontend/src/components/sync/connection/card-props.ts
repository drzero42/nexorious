import type { StorefrontConnectionState } from './connection-state';

/** What every storefront's connection card gets from its store page. */
export interface ConnectionCardProps {
  /** The Connection's state, which the page reads once through connectionState. */
  state: StorefrontConnectionState;
  /** A sign-in is stored, whatever its state. */
  connected: boolean;
  /** The account's display name; empty where the storefront stores none. */
  account?: string;
}
