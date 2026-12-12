/**
 * What every storefront's connection card gets from its store page: the sync
 * config's flags, which the card reads through connectionState.
 */
export interface ConnectionCardProps {
  /** A sign-in is stored. */
  connected: boolean;
  credentialsError: boolean;
  /** This server cannot sign in to or sync the store. */
  disabled: boolean;
  /** The account's display name; empty where the storefront stores none. */
  account?: string;
}
