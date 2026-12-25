import { describe, it, expect, vi, beforeEach } from 'vitest';
import userEvent from '@testing-library/user-event';
import { render, screen, waitFor } from '@/test/test-utils';
import { ApiErrorException } from '@/api/client';
import * as authApi from '@/api/auth';
import { TwoFactorSection } from './two-factor-section';

vi.mock('@/api/auth', () => ({
  getTwoFactorStatus: vi.fn(),
  startTwoFactorSetup: vi.fn(),
  confirmTwoFactor: vi.fn(),
  disableTwoFactor: vi.fn(),
  createRecoveryCodes: vi.fn(),
}));

const codes = ['AAAA-AAAA-AAAA-AAAA', 'BBBB-BBBB-BBBB-BBBB'];
const wrongCode = new ApiErrorException('incorrect', 400, undefined, 'two_factor_code_incorrect');

async function open(enabled: boolean, button: string) {
  vi.mocked(authApi.getTwoFactorStatus).mockResolvedValue({ enabled });
  const user = userEvent.setup();
  render(<TwoFactorSection />);
  await user.click(await screen.findByRole('button', { name: button }));
  return user;
}

async function openSetup() {
  vi.mocked(authApi.startTwoFactorSetup).mockResolvedValue({
    secret: 'GEZDGNBVGY3TQOJQ',
    uri: 'otpauth://totp/Nexorious:alice?secret=GEZDGNBVGY3TQOJQ&issuer=Nexorious',
  });
  const user = await open(false, 'Turn on');
  await user.type(screen.getByLabelText('Current password'), 'pw');
  await user.click(screen.getByRole('button', { name: 'Continue' }));
  await screen.findByText('GEZDGNBVGY3TQOJQ');
  return user;
}

describe('TwoFactorSection', () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it('turns on with the password, the QR code and a valid code, then shows the Recovery codes', async () => {
    vi.mocked(authApi.confirmTwoFactor).mockResolvedValue(codes);
    const user = await openSetup();
    expect(authApi.startTwoFactorSetup).toHaveBeenCalledWith('pw');

    // Inline SVG: the Content-Security-Policy allows no data: image.
    const qr = screen.getByRole('img', { name: 'QR code for your authenticator app' });
    expect(qr.tagName.toLowerCase()).toBe('svg');

    vi.mocked(authApi.getTwoFactorStatus).mockResolvedValue({ enabled: true });
    await user.type(screen.getByLabelText('Authenticator code'), '123456');
    await user.click(screen.getByRole('button', { name: 'Turn on' }));

    expect(authApi.confirmTwoFactor).toHaveBeenCalledWith('123456', false);
    for (const code of codes) expect(await screen.findByText(code)).toBeInTheDocument();
    // Shown once: Escape does not close them.
    await user.keyboard('{Escape}');
    expect(screen.getByText(codes[0])).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'I have saved them' }));
    await waitFor(() => expect(screen.queryByText(codes[0])).not.toBeInTheDocument());
    expect(await screen.findByRole('button', { name: 'Turn off' })).toBeInTheDocument();
  });

  // Bitwarden takes a field with "twofactor" in its id, hyphens removed, for a
  // code field and does not fill the password in.
  it.each([
    [false, 'Turn on'],
    [true, 'Turn off'],
    [true, 'New Recovery codes'],
  ])('lets a password manager fill the password (on: %s, %s)', async (enabled, button) => {
    await open(enabled, button);
    const field = screen.getByLabelText('Current password');
    expect(field).toHaveAttribute('autocomplete', 'current-password');
    expect(field.id.replace(/[^a-z]/gi, '')).not.toMatch(/twofactor/i);
  });

  it('can revoke the API keys when turning on', async () => {
    vi.mocked(authApi.confirmTwoFactor).mockResolvedValue(codes);
    const user = await openSetup();
    await user.click(screen.getByLabelText('Also revoke all my API keys'));
    await user.type(screen.getByLabelText('Authenticator code'), '123456');
    await user.click(screen.getByRole('button', { name: 'Turn on' }));
    expect(authApi.confirmTwoFactor).toHaveBeenCalledWith('123456', true);
  });

  it('stays in the setup after a wrong code', async () => {
    vi.mocked(authApi.confirmTwoFactor).mockRejectedValue(wrongCode);
    const user = await openSetup();
    await user.type(screen.getByLabelText('Authenticator code'), '000000');
    await user.click(screen.getByRole('button', { name: 'Turn on' }));
    expect(
      await screen.findByText('The code is incorrect, or was already used.'),
    ).toBeInTheDocument();
    expect(screen.getByText('GEZDGNBVGY3TQOJQ')).toBeInTheDocument();
  });

  it('turns off with the password and a code', async () => {
    vi.mocked(authApi.disableTwoFactor).mockResolvedValue(undefined);
    const user = await open(true, 'Turn off');
    await user.type(screen.getByLabelText('Current password'), 'pw');
    await user.type(screen.getByLabelText('Authenticator code or Recovery code'), codes[0]);
    vi.mocked(authApi.getTwoFactorStatus).mockResolvedValue({ enabled: false });
    await user.click(screen.getByRole('button', { name: 'Turn off' }));
    expect(authApi.disableTwoFactor).toHaveBeenCalledWith('pw', codes[0]);
    expect(await screen.findByRole('button', { name: 'Turn on' })).toBeInTheDocument();
  });

  it('shows new Recovery codes for the password and a code', async () => {
    vi.mocked(authApi.createRecoveryCodes).mockRejectedValueOnce(wrongCode);
    vi.mocked(authApi.createRecoveryCodes).mockResolvedValue(codes);
    const user = await open(true, 'New Recovery codes');
    await user.type(screen.getByLabelText('Current password'), 'pw');
    await user.type(screen.getByLabelText('Authenticator code or Recovery code'), '123456');
    const submit = screen.getByRole('button', { name: 'Create new codes' });
    await user.click(submit);
    expect(
      await screen.findByText('The code is incorrect, or was already used.'),
    ).toBeInTheDocument();
    await user.click(submit);
    expect(authApi.createRecoveryCodes).toHaveBeenLastCalledWith('pw', '123456');
    expect(await screen.findByText(codes[1])).toBeInTheDocument();
  });
});
