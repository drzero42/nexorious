import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { toast } from 'sonner';
import { QRCodeSVG } from 'qrcode.react';
import { AlertTriangle, Copy, Loader2, ShieldCheck } from 'lucide-react';
import { Alert, AlertDescription } from '@/components/ui/alert';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { Checkbox } from '@/components/ui/checkbox';
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { PasswordInput } from '@/components/ui/password-input';
import { Skeleton } from '@/components/ui/skeleton';
import { useConfirmTwoFactor, useDisableTwoFactor, useTwoFactorStatus } from '@/hooks';
import * as authApi from '@/api/auth';
import { errorText } from '@/api/error-text';

// The step the dialog is at. Turning on goes password, scan, codes; new
// Recovery codes go newCodes, codes.
type Step =
  | { name: 'password' }
  | { name: 'scan'; setup: authApi.TwoFactorSetup }
  | { name: 'codes'; codes: string[] }
  | { name: 'newCodes' }
  | { name: 'turnOff' };

type SetStep = (step: Step | null) => void;

export function TwoFactorSection() {
  const { t } = useTranslation('profile');
  const { data: status, error } = useTwoFactorStatus();
  const [step, setStep] = useState<Step | null>(null);
  // The Recovery codes are shown once, so Escape or a click beside the dialog
  // does not close them.
  const keepOpen = (e: Event) => {
    if (step?.name === 'codes') e.preventDefault();
  };

  return (
    <Card>
      <CardHeader>
        <CardTitle className="flex items-center gap-2">
          <ShieldCheck className="h-5 w-5" />
          {t('twoFactor.title')}
          {status && (
            <Badge variant={status.enabled ? 'secondary' : 'outline'}>
              {status.enabled ? t('twoFactor.on') : t('twoFactor.off')}
            </Badge>
          )}
        </CardTitle>
        <CardDescription>{t('twoFactor.description')}</CardDescription>
      </CardHeader>
      <CardContent>
        {status ? (
          <div className="flex flex-wrap gap-3">
            {status.enabled ? (
              <>
                <Button variant="outline" onClick={() => setStep({ name: 'newCodes' })}>
                  {t('twoFactor.newCodes')}
                </Button>
                <Button variant="destructive" onClick={() => setStep({ name: 'turnOff' })}>
                  {t('twoFactor.turnOff')}
                </Button>
              </>
            ) : (
              <Button onClick={() => setStep({ name: 'password' })}>{t('twoFactor.turnOn')}</Button>
            )}
          </div>
        ) : error ? (
          <p className="text-sm text-destructive">{errorText(error, t('twoFactor.loadFailed'))}</p>
        ) : (
          <Skeleton className="h-9 w-32" />
        )}
      </CardContent>

      <Dialog open={step !== null} onOpenChange={(open) => !open && setStep(null)}>
        <DialogContent onEscapeKeyDown={keepOpen} onInteractOutside={keepOpen}>
          {step?.name === 'password' && <PasswordStep setStep={setStep} />}
          {step?.name === 'scan' && <ScanStep setup={step.setup} setStep={setStep} />}
          {step?.name === 'codes' && <CodesStep codes={step.codes} setStep={setStep} />}
          {step?.name === 'newCodes' && <NewCodesStep setStep={setStep} />}
          {step?.name === 'turnOff' && <TurnOffStep setStep={setStep} />}
        </DialogContent>
      </Dialog>
    </Card>
  );
}

// One step's form: its fields, the error of the last try, and its buttons.
function StepForm({
  title,
  description,
  submitLabel,
  destructive = false,
  canSubmit,
  onSubmit,
  setStep,
  children,
}: {
  title: string;
  description: string;
  submitLabel: string;
  destructive?: boolean;
  canSubmit: boolean;
  onSubmit: () => Promise<void>;
  setStep: SetStep;
  children: React.ReactNode;
}) {
  const { t } = useTranslation('profile');
  const [failure, setFailure] = useState<{ cause: unknown } | null>(null);
  const [isPending, setIsPending] = useState(false);

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setFailure(null);
    setIsPending(true);
    try {
      await onSubmit();
    } catch (cause) {
      setFailure({ cause });
    } finally {
      setIsPending(false);
    }
  };

  return (
    <form onSubmit={handleSubmit}>
      <DialogHeader>
        <DialogTitle>{title}</DialogTitle>
        <DialogDescription>{description}</DialogDescription>
      </DialogHeader>
      <div className="space-y-4 py-4">
        {children}
        {failure && (
          <Alert variant="destructive">
            <AlertDescription>{errorText(failure.cause, t('twoFactor.failed'))}</AlertDescription>
          </Alert>
        )}
      </div>
      <DialogFooter>
        <Button type="button" variant="outline" onClick={() => setStep(null)}>
          {t('cancel', { ns: 'common' })}
        </Button>
        <Button
          type="submit"
          variant={destructive ? 'destructive-solid' : 'default'}
          disabled={!canSubmit || isPending}
        >
          {isPending && <Loader2 className="mr-2 h-4 w-4 animate-spin" />}
          {submitLabel}
        </Button>
      </DialogFooter>
    </form>
  );
}

function PasswordField({ value, onChange }: { value: string; onChange: (v: string) => void }) {
  const { t } = useTranslation('profile');
  return (
    <div className="space-y-2">
      <Label htmlFor="two-factor-password">{t('twoFactor.password')}</Label>
      <PasswordInput
        id="two-factor-password"
        value={value}
        onChange={(e) => onChange(e.target.value)}
        autoComplete="current-password"
      />
    </div>
  );
}

function CodeField({
  label,
  value,
  onChange,
}: {
  label: string;
  value: string;
  onChange: (v: string) => void;
}) {
  return (
    <div className="space-y-2">
      <Label htmlFor="two-factor-code">{label}</Label>
      <Input
        id="two-factor-code"
        value={value}
        onChange={(e) => onChange(e.target.value)}
        autoComplete="one-time-code"
        autoCapitalize="none"
        spellCheck={false}
      />
    </div>
  );
}

function PasswordStep({ setStep }: { setStep: SetStep }) {
  const { t } = useTranslation('profile');
  const [password, setPassword] = useState('');
  return (
    <StepForm
      title={t('twoFactor.setup.title')}
      description={t('twoFactor.setup.passwordDescription')}
      submitLabel={t('twoFactor.setup.continue')}
      canSubmit={password !== ''}
      onSubmit={async () =>
        setStep({ name: 'scan', setup: await authApi.startTwoFactorSetup(password) })
      }
      setStep={setStep}
    >
      <PasswordField value={password} onChange={setPassword} />
    </StepForm>
  );
}

function ScanStep({ setup, setStep }: { setup: authApi.TwoFactorSetup; setStep: SetStep }) {
  const { t } = useTranslation('profile');
  const confirm = useConfirmTwoFactor();
  const [code, setCode] = useState('');
  const [revokeApiKeys, setRevokeApiKeys] = useState(false);
  return (
    <StepForm
      title={t('twoFactor.setup.title')}
      description={t('twoFactor.setup.scanDescription')}
      submitLabel={t('twoFactor.turnOn')}
      canSubmit={code.trim() !== ''}
      onSubmit={async () =>
        setStep({ name: 'codes', codes: await confirm.mutateAsync({ code, revokeApiKeys }) })
      }
      setStep={setStep}
    >
      {/* Inline SVG, since the Content-Security-Policy allows no data: image. Its
          own black on white with a margin, in both themes, is what scanners read. */}
      <QRCodeSVG
        value={setup.uri}
        size={192}
        marginSize={4}
        role="img"
        aria-label={t('twoFactor.setup.qrLabel')}
        className="mx-auto rounded-md"
      />
      <div>
        <p className="text-sm text-muted-foreground">{t('twoFactor.setup.secretHint')}</p>
        <code className="mt-1 block break-all rounded-md border bg-muted/50 p-3 font-mono text-sm">
          {setup.secret}
        </code>
      </div>
      <CodeField label={t('twoFactor.code')} value={code} onChange={setCode} />
      <div className="flex items-start space-x-3">
        <Checkbox
          id="two-factor-revoke-keys"
          checked={revokeApiKeys}
          onCheckedChange={(checked) => setRevokeApiKeys(checked === true)}
          className="mt-0.5"
        />
        <div className="space-y-1">
          <label htmlFor="two-factor-revoke-keys" className="text-sm">
            {t('password.revokeApiKeys')}
          </label>
          <p className="text-xs text-muted-foreground">{t('password.revokeApiKeysHint')}</p>
        </div>
      </div>
    </StepForm>
  );
}

function CodesStep({ codes, setStep }: { codes: string[]; setStep: SetStep }) {
  const { t } = useTranslation('profile');
  const handleCopy = async () => {
    try {
      await navigator.clipboard.writeText(codes.join('\n'));
      toast.success(t('twoFactor.codes.copied'));
    } catch {
      // No clipboard, e.g. over plain HTTP: the codes can be selected.
      toast.error(t('twoFactor.codes.copyFailed'));
    }
  };
  return (
    <>
      <DialogHeader>
        <DialogTitle>{t('twoFactor.codes.title')}</DialogTitle>
        <DialogDescription>{t('twoFactor.codes.description')}</DialogDescription>
      </DialogHeader>
      <Alert variant="warning">
        <AlertTriangle className="h-4 w-4" />
        <AlertDescription>{t('twoFactor.codes.warning')}</AlertDescription>
      </Alert>
      <ul className="grid gap-2 rounded-md border bg-muted/50 p-3 font-mono text-sm sm:grid-cols-2">
        {codes.map((code) => (
          <li key={code}>{code}</li>
        ))}
      </ul>
      <DialogFooter>
        <Button type="button" variant="outline" onClick={handleCopy}>
          <Copy className="mr-2 h-4 w-4" />
          {t('twoFactor.codes.copy')}
        </Button>
        <Button type="button" onClick={() => setStep(null)}>
          {t('twoFactor.codes.done')}
        </Button>
      </DialogFooter>
    </>
  );
}

function NewCodesStep({ setStep }: { setStep: SetStep }) {
  const { t } = useTranslation('profile');
  const [password, setPassword] = useState('');
  const [code, setCode] = useState('');
  return (
    <StepForm
      title={t('twoFactor.newCodes')}
      description={t('twoFactor.newCodesDescription')}
      submitLabel={t('twoFactor.newCodesSubmit')}
      canSubmit={password !== '' && code.trim() !== ''}
      onSubmit={async () =>
        setStep({ name: 'codes', codes: await authApi.createRecoveryCodes(password, code) })
      }
      setStep={setStep}
    >
      <PasswordField value={password} onChange={setPassword} />
      <CodeField label={t('twoFactor.anyCode')} value={code} onChange={setCode} />
    </StepForm>
  );
}

function TurnOffStep({ setStep }: { setStep: SetStep }) {
  const { t } = useTranslation('profile');
  const disable = useDisableTwoFactor();
  const [password, setPassword] = useState('');
  const [code, setCode] = useState('');
  return (
    <StepForm
      title={t('twoFactor.turnOffTitle')}
      description={t('twoFactor.turnOffDescription')}
      submitLabel={t('twoFactor.turnOff')}
      destructive
      canSubmit={password !== '' && code.trim() !== ''}
      onSubmit={async () => {
        await disable.mutateAsync({ currentPassword: password, code });
        toast.success(t('twoFactor.turnedOff'));
        setStep(null);
      }}
      setStep={setStep}
    >
      <PasswordField value={password} onChange={setPassword} />
      <CodeField label={t('twoFactor.anyCode')} value={code} onChange={setCode} />
    </StepForm>
  );
}
