import type { ComponentProps } from 'react';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';

type OneTimeCodeFieldProps = Pick<
  ComponentProps<'input'>,
  'required' | 'autoFocus' | 'disabled'
> & {
  id: string;
  // Must not mention Recovery codes, see below; the hint may.
  label: string;
  hint?: string;
  value: string;
  onChange: (value: string) => void;
};

// The field for a code of Two-factor sign-in, with its label and hint.
export function OneTimeCodeField({
  id,
  label,
  hint,
  value,
  onChange,
  ...props
}: OneTimeCodeFieldProps) {
  const hintId = `${id}-hint`;
  return (
    <div className="space-y-2">
      <Label htmlFor={id}>{label}</Label>
      {/* The input has its own box because Bitwarden fills no code into a field
          whose label or following siblings mention "recovery". */}
      <div>
        <Input
          id={id}
          type="text"
          value={value}
          onChange={(e) => onChange(e.target.value)}
          autoComplete="one-time-code"
          autoCapitalize="none"
          spellCheck={false}
          aria-describedby={hint ? hintId : undefined}
          {...props}
        />
      </div>
      {hint && (
        <p id={hintId} className="text-caption text-muted-foreground">
          {hint}
        </p>
      )}
    </div>
  );
}
