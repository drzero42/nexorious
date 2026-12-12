import { describe, it, expect } from 'vitest';
import { render, screen } from '@/test/test-utils';
import { cardProps } from '@/test/connection-card-props';
import { SteamConnectionCard } from '../steam-connection-card';
import { GOGConnectionCard } from '../gog-connection-card';
import { HumbleConnectionCard } from '../humble-connection-card';
import { PlaystationStoreConnectionCard } from '../playstation-store-connection-card';

// The server disables only Epic Games Store and Amazon Games today, whose own
// tests cover them; every other card must still show a disabled store as
// unavailable, never as connected, with Disconnect only for a stored sign-in.
describe.each([
  ['Steam', SteamConnectionCard],
  ['GOG', GOGConnectionCard],
  ['Humble Bundle', HumbleConnectionCard],
  ['PlayStation Store', PlaystationStoreConnectionCard],
])('%s card for a store this server cannot sync', (name, Card) => {
  it.each([false, true])('shows it unavailable (sign-in stored: %s)', async (connected) => {
    render(<Card {...cardProps({ connected, disabled: true, account: 'someone' })} />);

    expect(
      await screen.findByText(`${name} sync is disabled on this server.`, { exact: false }),
    ).toBeInTheDocument();
    expect(screen.queryByText(/Connected as/)).not.toBeInTheDocument();
    expect(screen.queryByRole('textbox')).not.toBeInTheDocument();
    expect(screen.queryAllByRole('button', { name: 'Disconnect' })).toHaveLength(connected ? 1 : 0);
  });
});
