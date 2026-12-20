import * as React from 'react';
import { useTranslation } from 'react-i18next';
import { Eye, EyeOff } from 'lucide-react';

import { Input } from '@/components/ui/input';
import { cn } from '@/lib/utils';

type PasswordInputProps = Omit<React.ComponentProps<'input'>, 'type'> & {
  // What the field holds, which words the toggle uses: a password or a key.
  variant?: 'password' | 'secret';
};

const LABEL_KEYS = {
  password: { show: 'visibility.showPassword', hide: 'visibility.hidePassword' },
  secret: { show: 'visibility.showKey', hide: 'visibility.hideKey' },
} as const;

// A hidden input with a toggle that shows what was typed. The value is hidden
// again when its form is submitted or reset, and when the field unmounts.
const PasswordInput = React.forwardRef<HTMLInputElement, PasswordInputProps>(
  ({ className, variant = 'password', disabled, ...props }, ref) => {
    const { t } = useTranslation('common');
    const [visible, setVisible] = React.useState(false);
    const inputRef = React.useRef<HTMLInputElement>(null);
    React.useImperativeHandle(ref, () => inputRef.current as HTMLInputElement, []);

    React.useEffect(() => {
      const form = inputRef.current?.form;
      if (!form) return;
      const hide = () => setVisible(false);
      form.addEventListener('submit', hide);
      form.addEventListener('reset', hide);
      return () => {
        form.removeEventListener('submit', hide);
        form.removeEventListener('reset', hide);
      };
    }, []);
    const Icon = visible ? EyeOff : Eye;
    const label = t(LABEL_KEYS[variant][visible ? 'hide' : 'show']);

    return (
      <div className="relative">
        <Input
          ref={inputRef}
          type={visible ? 'text' : 'password'}
          className={cn('pr-10', className)}
          disabled={disabled}
          {...props}
        />
        {/* A plain button: the ghost icon Button is as tall as the input and would not fit inside it. */}
        <button
          type="button"
          disabled={disabled}
          aria-pressed={visible}
          aria-label={label}
          onClick={() => setVisible((v) => !v)}
          className="absolute inset-y-0 right-0 flex items-center rounded-md px-3 text-muted-foreground hover:text-foreground disabled:pointer-events-none disabled:opacity-50"
        >
          <Icon className="h-4 w-4" aria-hidden="true" />
        </button>
      </div>
    );
  },
);
PasswordInput.displayName = 'PasswordInput';

export { PasswordInput };
