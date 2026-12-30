import { connectionState } from '@/components/sync/connection/connection-state';

interface Flags {
  connected?: boolean;
  credentialsError?: boolean;
  account?: string;
}

/** A connection card's props as its store page builds them from the config's flags. */
export function cardProps({ connected = false, credentialsError = false, account }: Flags = {}) {
  return { state: connectionState({ connected, credentialsError }), connected, account };
}
