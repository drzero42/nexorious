/** What every storefront's connection card gets from its store page. */
export interface ConnectionCardProps {
  /** A sign-in is stored. */
  connected: boolean;
  /** From the sync config, the one source of the flag on the page. */
  credentialsError: boolean;
  /** The account's display name; empty where the storefront stores none. */
  account?: string;
  onConnectionChange: () => void;
}
