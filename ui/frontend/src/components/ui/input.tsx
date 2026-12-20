import * as React from 'react';
import { X } from 'lucide-react';
import { useTranslation } from 'react-i18next';

import { cn } from '@/lib/utils';

const inputClassName =
  'flex h-9 w-full rounded-md border border-input bg-background px-3 py-1.5 text-base file:border-0 file:bg-transparent file:text-sm file:font-medium file:text-foreground placeholder:text-muted-foreground aria-invalid:border-destructive disabled:cursor-not-allowed disabled:opacity-50 md:text-sm';

type InputProps = React.ComponentProps<'input'> & {
  /** Show a ✕ inside the box while it has text; clicking it empties the box. */
  clearable?: boolean;
};

const Input = React.forwardRef<HTMLInputElement, InputProps>(
  ({ className, type, clearable, ...props }, ref) => {
    if (!clearable) {
      return <input type={type} className={cn(inputClassName, className)} ref={ref} {...props} />;
    }
    return <ClearableInput type={type} className={className} forwardedRef={ref} {...props} />;
  },
);
Input.displayName = 'Input';

function ClearableInput({
  className,
  forwardedRef,
  onChange,
  ...props
}: React.ComponentProps<'input'> & { forwardedRef: React.ForwardedRef<HTMLInputElement> }) {
  const { t } = useTranslation('common');
  const inputRef = React.useRef<HTMLInputElement | null>(null);
  // An uncontrolled box has no value prop to read, so track whether it has text.
  const [uncontrolledHasText, setUncontrolledHasText] = React.useState(
    String(props.defaultValue ?? '') !== '',
  );
  const hasText = props.value !== undefined ? String(props.value) !== '' : uncontrolledHasText;

  React.useImperativeHandle(forwardedRef, () => inputRef.current as HTMLInputElement);

  // Empty the box through its own change path, so a controlled parent's
  // onChange sees it: React ignores a value set directly on the element, but
  // not one set through the native setter followed by an input event.
  const clear = () => {
    const input = inputRef.current;
    if (!input) return;
    const setValue = Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')?.set;
    setValue?.call(input, '');
    input.dispatchEvent(new Event('input', { bubbles: true }));
    input.focus();
  };

  return (
    <div className="relative w-full">
      <input
        className={cn(inputClassName, hasText && 'pr-9', className)}
        ref={inputRef}
        onChange={(e) => {
          setUncontrolledHasText(e.target.value !== '');
          onChange?.(e);
        }}
        {...props}
      />
      {hasText && !props.disabled && (
        <button
          type="button"
          onClick={clear}
          aria-label={t('clearSearch')}
          className="absolute right-1 top-1/2 inline-flex h-7 w-7 -translate-y-1/2 items-center justify-center rounded-sm text-muted-foreground hover:bg-accent hover:text-foreground"
        >
          <X className="h-4 w-4" />
        </button>
      )}
    </div>
  );
}

export { Input };
