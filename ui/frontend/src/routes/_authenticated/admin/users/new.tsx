import { useState, useEffect, useMemo } from 'react';
import { createFileRoute, Link, useNavigate } from '@tanstack/react-router';
import { useAuth } from '@/providers';
import { Card, CardContent, CardHeader, CardTitle, CardDescription } from '@/components/ui/card';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Checkbox } from '@/components/ui/checkbox';
import { Alert, AlertDescription } from '@/components/ui/alert';
import { Progress } from '@/components/ui/progress';
import { toast } from 'sonner';
import { ArrowLeft, AlertCircle, Loader2, Eye, EyeOff, UserPlus } from 'lucide-react';
import * as adminApi from '@/api/admin';
import { errorText } from '@/api/error-text';
import { useTranslation } from 'react-i18next';
import { i18n } from '@/i18n';

export const Route = createFileRoute('/_authenticated/admin/users/new')({
  head: () => ({ meta: [{ title: i18n.t('newUser.pageTitle', { ns: 'admin' }) }] }),
  component: CreateUserPage,
});

interface PasswordStrength {
  score: number;
  label: 'weak' | 'medium' | 'strong';
}

// A failed submit: a validation message by its catalog key, or the API
// failure, turned into text when rendered.
type FormError =
  | {
      kind: 'invalid';
      key:
        | 'usernameRequired'
        | 'newUser.usernameTooShort'
        | 'newUser.passwordRequired'
        | 'newUser.passwordsDoNotMatch'
        | 'newUser.passwordTooShort';
    }
  | { kind: 'failed'; err: unknown };

function calculatePasswordStrength(password: string): PasswordStrength {
  let score = 0;

  if (password.length >= 6) score += 1;
  if (password.length >= 8) score += 1;
  if (password.length >= 12) score += 1;
  if (/[A-Z]/.test(password)) score += 1;
  if (/[a-z]/.test(password)) score += 1;
  if (/[0-9]/.test(password)) score += 1;
  if (/[^A-Za-z0-9]/.test(password)) score += 1;

  if (score <= 2) return { score, label: 'weak' };
  if (score <= 4) return { score, label: 'medium' };
  return { score, label: 'strong' };
}

function CreateUserPage() {
  const { t } = useTranslation('admin');
  const navigate = useNavigate();
  const { user: currentUser } = useAuth();

  const [username, setUsername] = useState('');
  const [password, setPassword] = useState('');
  const [confirmPassword, setConfirmPassword] = useState('');
  const [isAdmin, setIsAdmin] = useState(false);
  const [showPassword, setShowPassword] = useState(false);
  const [showConfirmPassword, setShowConfirmPassword] = useState(false);
  const [isLoading, setIsLoading] = useState(false);
  const [error, setError] = useState<FormError | null>(null);

  // Derived values
  const passwordStrength = useMemo(() => calculatePasswordStrength(password), [password]);
  const passwordsMatch = password && confirmPassword && password === confirmPassword;

  // Check admin access
  useEffect(() => {
    if (currentUser && !currentUser.isAdmin) {
      navigate({ to: '/dashboard', replace: true });
    }
  }, [currentUser, navigate]);

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError(null);

    // Validation
    if (!username.trim()) {
      setError({ kind: 'invalid', key: 'usernameRequired' });
      return;
    }

    if (username.trim().length < 3) {
      setError({ kind: 'invalid', key: 'newUser.usernameTooShort' });
      return;
    }

    if (!password) {
      setError({ kind: 'invalid', key: 'newUser.passwordRequired' });
      return;
    }

    if (password !== confirmPassword) {
      setError({ kind: 'invalid', key: 'newUser.passwordsDoNotMatch' });
      return;
    }

    if (password.length < 6) {
      setError({ kind: 'invalid', key: 'newUser.passwordTooShort' });
      return;
    }

    setIsLoading(true);

    try {
      await adminApi.createUser({
        username: username.trim(),
        password,
        is_admin: isAdmin,
      });
      toast.success(t('newUser.created'));
      navigate({ to: '/admin/users' });
    } catch (err) {
      setError({ kind: 'failed', err });
    } finally {
      setIsLoading(false);
    }
  };

  // Show loading state
  if (!currentUser?.isAdmin) {
    return null;
  }

  const canSubmit =
    username.trim().length >= 3 && password.length >= 6 && passwordsMatch && !isLoading;

  return (
    <div className="space-y-6">
      {/* Header */}
      <div className="flex items-center gap-4">
        <Button variant="ghost" size="icon" asChild>
          <Link to="/admin/users" aria-label={t('backToUsersLabel')}>
            <ArrowLeft className="h-4 w-4" />
          </Link>
        </Button>
        <div>
          <nav className="flex items-center gap-2 text-sm text-muted-foreground mb-1">
            <Link to="/admin/users" className="hover:text-foreground">
              {t('userManagement')}
            </Link>
            <span>/</span>
            <span>{t('createUser')}</span>
          </nav>
          <h1 className="text-2xl font-bold flex items-center gap-2">
            <UserPlus className="h-6 w-6" />
            {t('newUser.title')}
          </h1>
          <p className="text-muted-foreground">{t('newUser.subtitle')}</p>
        </div>
      </div>

      <div className="grid gap-6 lg:grid-cols-3">
        {/* Main Form */}
        <div className="lg:col-span-2">
          <Card>
            <CardHeader>
              <CardTitle>{t('newUser.detailsTitle')}</CardTitle>
              <CardDescription>{t('newUser.detailsDescription')}</CardDescription>
            </CardHeader>
            <CardContent>
              {error && (
                <Alert variant="destructive" className="mb-6">
                  <AlertCircle className="h-4 w-4" />
                  <AlertDescription>
                    {error.kind === 'invalid'
                      ? t(error.key)
                      : errorText(error.err, t('newUser.createFailed'))}
                  </AlertDescription>
                </Alert>
              )}

              <form onSubmit={handleSubmit} className="space-y-6">
                {/* Username */}
                <div>
                  <Label htmlFor="username">
                    {t('newUser.username')} <span className="text-destructive">*</span>
                  </Label>
                  <Input
                    id="username"
                    type="text"
                    value={username}
                    onChange={(e) => setUsername(e.target.value)}
                    placeholder={t('newUser.usernamePlaceholder')}
                    className="mt-1"
                    disabled={isLoading}
                    autoComplete="username"
                  />
                  <p className="mt-1 text-xs text-muted-foreground">{t('newUser.usernameHint')}</p>
                </div>

                {/* Password */}
                <div className="grid gap-4 sm:grid-cols-2">
                  <div>
                    <Label htmlFor="password">
                      {t('newUser.password')} <span className="text-destructive">*</span>
                    </Label>
                    <div className="relative mt-1">
                      <Input
                        id="password"
                        type={showPassword ? 'text' : 'password'}
                        value={password}
                        onChange={(e) => setPassword(e.target.value)}
                        placeholder={t('newUser.passwordPlaceholder')}
                        className="pr-10"
                        disabled={isLoading}
                        autoComplete="new-password"
                      />
                      <button
                        type="button"
                        onClick={() => setShowPassword(!showPassword)}
                        className="absolute inset-y-0 right-0 flex items-center pr-3"
                        aria-label={showPassword ? t('hidePassword') : t('showPassword')}
                      >
                        {showPassword ? (
                          <EyeOff className="h-4 w-4 text-muted-foreground" />
                        ) : (
                          <Eye className="h-4 w-4 text-muted-foreground" />
                        )}
                      </button>
                    </div>

                    {/* Password Strength Meter */}
                    {password && (
                      <div className="mt-2 space-y-1">
                        <div className="flex items-center gap-2">
                          <Progress
                            value={(passwordStrength.score / 7) * 100}
                            className="h-2 flex-1"
                          />
                          <span className="text-xs text-muted-foreground">
                            {t(`newUser.strength.${passwordStrength.label}`)}
                          </span>
                        </div>
                      </div>
                    )}
                  </div>

                  <div>
                    <Label htmlFor="confirmPassword">
                      {t('newUser.confirmPassword')} <span className="text-destructive">*</span>
                    </Label>
                    <div className="relative mt-1">
                      <Input
                        id="confirmPassword"
                        type={showConfirmPassword ? 'text' : 'password'}
                        value={confirmPassword}
                        onChange={(e) => setConfirmPassword(e.target.value)}
                        placeholder={t('newUser.confirmPasswordPlaceholder')}
                        className={`pr-10 ${
                          confirmPassword
                            ? passwordsMatch
                              ? 'border-green-500'
                              : 'border-destructive'
                            : ''
                        }`}
                        disabled={isLoading}
                        autoComplete="new-password"
                      />
                      <button
                        type="button"
                        onClick={() => setShowConfirmPassword(!showConfirmPassword)}
                        className="absolute inset-y-0 right-0 flex items-center pr-3"
                        aria-label={showConfirmPassword ? t('hidePassword') : t('showPassword')}
                      >
                        {showConfirmPassword ? (
                          <EyeOff className="h-4 w-4 text-muted-foreground" />
                        ) : (
                          <Eye className="h-4 w-4 text-muted-foreground" />
                        )}
                      </button>
                    </div>
                    {confirmPassword && !passwordsMatch && (
                      <p className="mt-1 text-xs text-destructive">
                        {t('newUser.passwordsDoNotMatch')}
                      </p>
                    )}
                  </div>
                </div>

                {/* Admin Role */}
                <div className="flex items-start space-x-3 p-4 bg-muted/50 rounded-lg">
                  <Checkbox
                    id="isAdmin"
                    checked={isAdmin}
                    onCheckedChange={(checked) => setIsAdmin(checked === true)}
                    disabled={isLoading}
                  />
                  <div>
                    <label htmlFor="isAdmin" className="font-medium text-sm cursor-pointer">
                      {t('newUser.adminUser')}
                    </label>
                    <p className="text-xs text-muted-foreground">{t('newUser.adminUserHint')}</p>
                  </div>
                </div>

                {/* Form Actions */}
                <div className="flex justify-end gap-3 pt-4 border-t">
                  <Button
                    type="button"
                    variant="outline"
                    onClick={() => navigate({ to: '/admin/users' })}
                    disabled={isLoading}
                  >
                    {t('cancel', { ns: 'common' })}
                  </Button>
                  <Button type="submit" disabled={!canSubmit}>
                    {isLoading && <Loader2 className="mr-2 h-4 w-4 animate-spin" />}
                    {t('createUser')}
                  </Button>
                </div>
              </form>
            </CardContent>
          </Card>
        </div>

        {/* Requirements Info Box */}
        <div className="hidden lg:block">
          <Card>
            <CardHeader>
              <CardTitle className="text-sm">{t('newUser.requirements')}</CardTitle>
            </CardHeader>
            <CardContent className="space-y-4">
              <div>
                <h4 className="text-xs font-semibold uppercase text-muted-foreground mb-2">
                  {t('newUser.username')}
                </h4>
                <ul className="space-y-1 text-xs text-muted-foreground">
                  <li>{t('newUser.usernameRules.length')}</li>
                  <li>{t('newUser.usernameRules.characters')}</li>
                  <li>{t('newUser.usernameRules.noSpaces')}</li>
                  <li>{t('newUser.usernameRules.unique')}</li>
                </ul>
              </div>

              <div>
                <h4 className="text-xs font-semibold uppercase text-muted-foreground mb-2">
                  {t('newUser.password')}
                </h4>
                <ul className="space-y-1 text-xs text-muted-foreground">
                  <li>{t('newUser.passwordRules.length')}</li>
                  <li>{t('newUser.passwordRules.uppercase')}</li>
                  <li>{t('newUser.passwordRules.number')}</li>
                  <li>{t('newUser.passwordRules.special')}</li>
                </ul>
              </div>

              <div>
                <h4 className="text-xs font-semibold uppercase text-muted-foreground mb-2">
                  {t('newUser.adminPrivileges')}
                </h4>
                <ul className="space-y-1 text-xs text-muted-foreground">
                  <li>{t('newUser.adminRules.users')}</li>
                  <li>{t('newUser.adminRules.settings')}</li>
                  <li>{t('newUser.adminRules.platforms')}</li>
                </ul>
              </div>
            </CardContent>
          </Card>
        </div>
      </div>
    </div>
  );
}
