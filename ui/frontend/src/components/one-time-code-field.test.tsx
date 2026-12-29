import { describe, it, expect, vi } from 'vitest';
import { render, screen } from '@/test/test-utils';
import { OneTimeCodeField } from './one-time-code-field';

describe('OneTimeCodeField', () => {
  // Bitwarden reads the label and the text following the input inside its
  // parent, and fills no code into a field where either says "recovery".
  it('keeps the hint about Recovery codes away from the input', () => {
    render(
      <OneTimeCodeField
        id="code"
        label="Authenticator code"
        hint="Or one of your Recovery codes."
        value=""
        onChange={vi.fn()}
      />,
    );

    const field = screen.getByLabelText('Authenticator code');
    expect(field).toHaveAttribute('autocomplete', 'one-time-code');
    expect(field).toHaveAccessibleDescription('Or one of your Recovery codes.');
    expect(field.parentElement).not.toHaveTextContent(/recovery/i);
  });
});
