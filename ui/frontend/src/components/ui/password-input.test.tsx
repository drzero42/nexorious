import { describe, it, expect, vi } from 'vitest';
import { render, screen } from '@/test/test-utils';
import userEvent from '@testing-library/user-event';
import { PasswordInput } from './password-input';

describe('PasswordInput', () => {
  it('shows the value when the toggle is pressed and hides it when pressed again', async () => {
    const user = userEvent.setup();
    render(<PasswordInput aria-label="Password" />);

    const input = screen.getByLabelText('Password');
    expect(input).toHaveAttribute('type', 'password');
    const toggle = screen.getByRole('button', { name: 'Show password' });
    expect(toggle).toHaveAttribute('type', 'button');
    expect(toggle).toHaveAttribute('aria-pressed', 'false');

    await user.click(toggle);
    expect(input).toHaveAttribute('type', 'text');
    expect(screen.getByRole('button', { name: 'Hide password' })).toHaveAttribute(
      'aria-pressed',
      'true',
    );

    await user.click(screen.getByRole('button', { name: 'Hide password' }));
    expect(input).toHaveAttribute('type', 'password');
  });

  it('labels the toggle of a secret field as a key', async () => {
    const user = userEvent.setup();
    render(<PasswordInput aria-label="API key" variant="secret" />);

    await user.click(screen.getByRole('button', { name: 'Show key' }));

    expect(screen.getByRole('button', { name: 'Hide key' })).toBeInTheDocument();
  });

  it('does not submit the form when the toggle is pressed, but Enter in the field does', async () => {
    const user = userEvent.setup();
    const onSubmit = vi.fn((e: { preventDefault: () => void }) => e.preventDefault());
    render(
      <form onSubmit={onSubmit}>
        <PasswordInput aria-label="Password" />
      </form>,
    );

    await user.click(screen.getByRole('button', { name: 'Show password' }));
    expect(onSubmit).not.toHaveBeenCalled();

    await user.type(screen.getByLabelText('Password'), 'hunter2{Enter}');
    expect(onSubmit).toHaveBeenCalledTimes(1);
  });

  it('hides the value again when its form is submitted', async () => {
    const user = userEvent.setup();
    render(
      <form onSubmit={(e) => e.preventDefault()}>
        <PasswordInput aria-label="Password" />
        <button type="submit">Save</button>
      </form>,
    );

    await user.click(screen.getByRole('button', { name: 'Show password' }));
    await user.click(screen.getByRole('button', { name: 'Save' }));

    expect(screen.getByLabelText('Password')).toHaveAttribute('type', 'password');
    expect(screen.getByRole('button', { name: 'Show password' })).toHaveAttribute(
      'aria-pressed',
      'false',
    );
  });

  it('hides the value again when its form is reset', async () => {
    const user = userEvent.setup();
    render(
      <form>
        <PasswordInput aria-label="Password" />
        <button type="reset">Clear</button>
      </form>,
    );

    await user.click(screen.getByRole('button', { name: 'Show password' }));
    await user.click(screen.getByRole('button', { name: 'Clear' }));

    expect(screen.getByLabelText('Password')).toHaveAttribute('type', 'password');
  });

  it('disables the toggle while the field is disabled', () => {
    render(<PasswordInput aria-label="Password" disabled />);

    expect(screen.getByRole('button', { name: 'Show password' })).toBeDisabled();
  });
});
