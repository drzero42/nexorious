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

  it('leaves out storefronts whose platforms are off, but one the filter has until it is deselected', async () => {
    const user = userEvent.setup();
    const steam = { name: 'steam', display_name: 'Steam' };
    const stadia = { name: 'stadia-store', display_name: 'Stadia Store' };
    const ouya = { name: 'ouya-store', display_name: 'Ouya Store' };
    server.use(
      http.get('/api/platforms', () =>
        HttpResponse.json({
          platforms: [
            { name: 'pc-windows', display_name: 'PC', enabled: true, storefronts: [steam] },
            { name: 'google-stadia', display_name: 'S', enabled: false, storefronts: [stadia] },
            { name: 'ouya', display_name: 'Ouya', enabled: false, storefronts: [ouya] },
          ],
        }),
      ),
      http.get('/api/platforms/storefronts', () =>
        HttpResponse.json({ storefronts: [ouya, stadia, steam] }),
      ),
    );
    render(
      <PoolFilterEditor
        poolId="p1"
        initialFilter={{ filters: [{ storefront: ['stadia-store'] }] }}
        open
        onOpenChange={() => {}}
      />,
    );
    await user.click(await screen.findByRole('combobox', { name: /^Storefront/ }));

    expect(await screen.findByRole('checkbox', { name: 'Steam' })).toBeInTheDocument();
    const selected = screen.getByRole('checkbox', { name: 'Stadia Store' });
    expect(selected).toBeChecked();
    expect(screen.queryByRole('checkbox', { name: 'Ouya Store' })).not.toBeInTheDocument();

    await user.click(selected);
    expect(screen.queryByRole('checkbox', { name: 'Stadia Store' })).not.toBeInTheDocument();
  });
});
