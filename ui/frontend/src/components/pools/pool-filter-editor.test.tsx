import { describe, it, expect } from 'vitest';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { render, screen } from '@/test/test-utils';
import { server } from '@/test/mocks/server';
import { PoolFilterEditor } from './pool-filter-editor';

describe('PoolFilterEditor', () => {
  it('leaves out platforms that are off, but one the filter has until it is deselected', async () => {
    const user = userEvent.setup();
    server.use(
      http.get('/api/platforms', () =>
        HttpResponse.json({
          platforms: [
            { name: 'pc-windows', display_name: 'PC (Windows)', enabled: true },
            { name: 'xbox', display_name: 'Xbox', enabled: false },
            { name: 'nintendo-64', display_name: 'Nintendo 64', enabled: false },
          ],
        }),
      ),
    );
    render(
      <PoolFilterEditor
        poolId="p1"
        initialFilter={{ filters: [{ platform: ['xbox'] }] }}
        open
        onOpenChange={() => {}}
      />,
    );
    await user.click(await screen.findByRole('combobox', { name: /^Platform/ }));

    expect(await screen.findByRole('checkbox', { name: 'PC (Windows)' })).toBeInTheDocument();
    const xbox = screen.getByRole('checkbox', { name: 'Xbox' });
    expect(xbox).toBeChecked();
    expect(screen.queryByRole('checkbox', { name: 'Nintendo 64' })).not.toBeInTheDocument();

    await user.click(xbox);
    expect(screen.queryByRole('checkbox', { name: 'Xbox' })).not.toBeInTheDocument();
  });
});
