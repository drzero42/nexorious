import { describe, it, expect, vi, afterEach } from 'vitest';
import { render, screen } from '@/test/test-utils';
import { followBrowserLanguage, i18n } from '@/i18n';
import { Route } from './login';

vi.mock('@/providers', () => ({
  useAuth: () => ({
    login: vi.fn(),
    isAuthenticated: false,
    isLoading: false,
    error: null,
    clearError: vi.fn(),
  }),
}));

describe('login page language', () => {
  afterEach(async () => {
    vi.restoreAllMocks();
    await i18n.changeLanguage('en');
  });

  it('is in Spanish for a browser set to any Spanish region', async () => {
    vi.spyOn(navigator, 'languages', 'get').mockReturnValue(['es-MX', 'en']);
    // Signed out, the interface follows the browser.
    followBrowserLanguage();

    const Page = Route.options.component as React.ComponentType;
    render(<Page />);

    expect(await screen.findByRole('button', { name: 'Iniciar sesión' })).toBeInTheDocument();
    expect(screen.getByLabelText('Contraseña')).toBeInTheDocument();
    expect(document.documentElement.lang).toBe('es');
  });
});

describe('login page heading', () => {
  it('has exactly one h1, naming the app', () => {
    const Page = Route.options.component as React.ComponentType;
    render(<Page />);

    const headings = screen.getAllByRole('heading', { level: 1 });
    expect(headings).toHaveLength(1);
    expect(headings[0]).toHaveTextContent('Nexorious');
  });
});
