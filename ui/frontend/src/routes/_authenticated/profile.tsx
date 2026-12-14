import { useState, useEffect, useCallback, useMemo } from 'react';
import { createFileRoute, useNavigate } from '@tanstack/react-router';
import { useQueryClient } from '@tanstack/react-query';
import { useAuth } from '@/providers';
import type { TFunction } from 'i18next';
import { Trans, useTranslation } from 'react-i18next';
import { useCollectionStats, clearLibraryViews } from '@/hooks';
import { PageHeader } from '@/components/layout/page-header';
import { Card, CardContent, CardHeader, CardTitle, CardDescription } from '@/components/ui/card';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Checkbox } from '@/components/ui/checkbox';
import { Label } from '@/components/ui/label';
import { Alert, AlertDescription } from '@/components/ui/alert';
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog';
import { Progress } from '@/components/ui/progress';
import { Skeleton } from '@/components/ui/skeleton';
import { toast } from 'sonner';
import { Eye, EyeOff, Check, X, Loader2, AlertCircle, User, Trash2 } from 'lucide-react';
import * as authApi from '@/api/auth';
import * as gamesApi from '@/api/games';
import { NotificationsSection } from '@/components/notifications/notifications-section';
import { ApiKeysSection } from '@/components/api-keys/api-keys-section';
import { PreferencesSection } from '@/components/profile/preferences-section';
import { errorText } from '@/api/error-text';
import { MIN_PASSWORD_LENGTH } from '@/lib/password';
import { i18n } from '@/i18n';
import { cn } from '@/lib/utils';

export const Route = createFileRoute('/_authenticated/profile')({
  head: () => ({ meta: [{ title: i18n.t('pageTitle', { ns: 'profile' }) }] }),
  component: ProfilePage,
});

// The word typed to confirm clearing the library. It is compared against the
// input, so it is the same in every language.
const CLEAR_CONFIRM_WORD = 'DELETE';

const strongMarkup = { strong: <strong /> };

interface PasswordStrength {
  score: number;
  level: 'weak' | 'medium' | 'strong';
  color: string;
}

type UsernameError = 'tooShort' | 'taken' | 'checkFailed';

// A password-form failure: a validation rule that failed, or the error the
// server returned. Turned into text when rendered.
type PasswordFailure =
  | { kind: 'validation'; reason: 'required' | 'mismatch' | 'tooShort' | 'unchanged' }
  | { kind: 'api'; err: unknown };

function passwordFailureText(failure: PasswordFailure | null, t: TFunction<'profile'>): string {
  if (!failure) return '';
  if (failure.kind === 'api') return errorText(failure.err, t('password.changeFailed'));
  return t(`password.errors.${failure.reason}`, { min: MIN_PASSWORD_LENGTH });
}

function calculatePasswordStrength(password: string): PasswordStrength {
  let score = 0;

  if (password.length >= MIN_PASSWORD_LENGTH) score += 1;
  if (password.length >= 12) score += 1;
  if (/[A-Z]/.test(password)) score += 1;
  if (/[a-z]/.test(password)) score += 1;
  if (/[0-9]/.test(password)) score += 1;
  if (/[^A-Za-z0-9]/.test(password)) score += 1;

  if (score <= 2) return { score, level: 'weak', color: 'bg-destructive' };
  if (score <= 4) return { score, level: 'medium', color: 'bg-warning' };
  return { score, level: 'strong', color: 'bg-success' };
}

function ProfilePageSkeleton() {
  return (
    <div className="space-y-6">
      <div>
        <Skeleton className="mb-2 h-8 w-48" />
        <Skeleton className="h-4 w-64" />
      </div>
      <Card className="max-w-2xl">
        <CardHeader>
          <Skeleton className="h-6 w-40" />
        </CardHeader>
        <CardContent className="space-y-4">
          <Skeleton className="h-10 w-full" />
          <Skeleton className="h-10 w-full" />
          <Skeleton className="h-10 w-32" />
        </CardContent>
      </Card>
    </div>
  );
}

function ProfilePage() {
  const { t } = useTranslation('profile');
  const { user, logout } = useAuth();

  // Username state — initialized directly from user since the route guard
  // ensures user is non-null before this component renders.
  const [newUsername, setNewUsername] = useState(user?.username ?? '');
  const [isCheckingUsername, setIsCheckingUsername] = useState(false);
  const [usernameAvailable, setUsernameAvailable] = useState<boolean | null>(null);
  const [usernameError, setUsernameError] = useState<UsernameError | null>(null);
  const [isSubmittingUsername, setIsSubmittingUsername] = useState(false);

  // Password state
  const [currentPassword, setCurrentPassword] = useState('');
  const [newPassword, setNewPassword] = useState('');
  const [confirmPassword, setConfirmPassword] = useState('');
  const [showCurrentPassword, setShowCurrentPassword] = useState(false);
  const [showNewPassword, setShowNewPassword] = useState(false);
  const [showConfirmPassword, setShowConfirmPassword] = useState(false);
  const [revokeApiKeys, setRevokeApiKeys] = useState(false);
  const [passwordFailure, setPasswordFailure] = useState<PasswordFailure | null>(null);
  const [isSubmittingPassword, setIsSubmittingPassword] = useState(false);

  // Derived values
  const passwordStrength = useMemo(() => calculatePasswordStrength(newPassword), [newPassword]);
  const passwordsMatch = newPassword && confirmPassword && newPassword === confirmPassword;

  const { data: stats } = useCollectionStats();
  const navigate = useNavigate();
  const queryClient = useQueryClient();

  // Clear library state
  const [isClearDialogOpen, setIsClearDialogOpen] = useState(false);
  const [clearConfirmText, setClearConfirmText] = useState('');
  const [isClearing, setIsClearing] = useState(false);

  const handleClearLibrary = async () => {
    setIsClearing(true);
    try {
      const result = await gamesApi.clearLibrary();
      // Drop the cached Library so /games renders empty immediately, not from stale data.
      clearLibraryViews(queryClient);
      toast.success(t('library.cleared', { count: result.deleted }));
      setIsClearDialogOpen(false);
      setClearConfirmText('');
      void navigate({ to: '/games' });
    } catch (err) {
      toast.error(errorText(err, t('clearDialog.failed')));
    } finally {
      setIsClearing(false);
    }
  };

  // Debounced username availability check
  const checkUsername = useCallback(
    async (username: string) => {
      if (!username || !user || username === user.username) {
        setUsernameAvailable(null);
        setUsernameError(null);
        return;
      }

      if (username.length < 3) {
        setUsernameAvailable(false);
        setUsernameError('tooShort');
        return;
      }

      setIsCheckingUsername(true);
      try {
        const result = await authApi.checkUsernameAvailability(username);
        setUsernameAvailable(result.available);
        setUsernameError(result.available ? null : 'taken');
      } catch {
        setUsernameAvailable(false);
        setUsernameError('checkFailed');
      } finally {
        setIsCheckingUsername(false);
      }
    },
    [user],
  );

  // Debounce username check
  useEffect(() => {
    if (!user) return;

    const timeout = setTimeout(() => {
      checkUsername(newUsername);
    }, 500);

    return () => clearTimeout(timeout);
  }, [newUsername, checkUsername, user]);

  const handleUsernameSubmit = async () => {
    if (!newUsername || newUsername === user?.username || !usernameAvailable) {
      return;
    }

    setIsSubmittingUsername(true);
    try {
      await authApi.changeUsername(newUsername);
      toast.success(t('account.updated'));
      // After username change, we need to re-login since the session might be invalidated
      setTimeout(() => {
        void logout();
      }, 1500);
    } catch (err) {
      toast.error(errorText(err, t('account.updateFailed')));
    } finally {
      setIsSubmittingUsername(false);
    }
  };

  const handlePasswordSubmit = async () => {
    setPasswordFailure(null);

    // Validation
    if (!currentPassword || !newPassword || !confirmPassword) {
      setPasswordFailure({ kind: 'validation', reason: 'required' });
      return;
    }

    if (newPassword !== confirmPassword) {
      setPasswordFailure({ kind: 'validation', reason: 'mismatch' });
      return;
    }

    if (newPassword.length < MIN_PASSWORD_LENGTH) {
      setPasswordFailure({ kind: 'validation', reason: 'tooShort' });
      return;
    }

    if (currentPassword === newPassword) {
      setPasswordFailure({ kind: 'validation', reason: 'unchanged' });
      return;
    }

    setIsSubmittingPassword(true);
    try {
      await authApi.changePassword(currentPassword, newPassword, revokeApiKeys);
      toast.success(t('password.changed'));
      setTimeout(() => {
        void logout();
      }, 1500);
    } catch (err) {
      setPasswordFailure({ kind: 'api', err });
    } finally {
      setIsSubmittingPassword(false);
    }
  };

  const resetPasswordForm = () => {
    setCurrentPassword('');
    setNewPassword('');
    setConfirmPassword('');
    setRevokeApiKeys(false);
    setPasswordFailure(null);
  };

  if (!user) {
    return <ProfilePageSkeleton />;
  }

  const passwordError = passwordFailureText(passwordFailure, t);

  const isUsernameChanged = newUsername !== user.username;
  const canSubmitUsername =
    isUsernameChanged && usernameAvailable === true && !isSubmittingUsername;
  const canSubmitPassword =
    currentPassword &&
    newPassword &&
    confirmPassword &&
    passwordsMatch &&
    newPassword.length >= MIN_PASSWORD_LENGTH &&
    currentPassword !== newPassword &&
    !isSubmittingPassword;

  return (
    <div className="space-y-6">
      <PageHeader title={t('header.title')} description={t('header.description')} />

      <div className="max-w-[720px] space-y-6">
        {/* Main Content */}
        <div className="space-y-6">
          {/* Account Information Section */}
          <Card>
            <CardHeader>
              <CardTitle className="flex items-center gap-2">
                <User className="h-5 w-5" />
                {t('account.title')}
              </CardTitle>
              <CardDescription>{t('account.description')}</CardDescription>
            </CardHeader>
            <CardContent className="space-y-4">
              {/* Current Username Display */}
              <div>
                <Label>{t('account.currentUsername')}</Label>
                <div className="mt-1 flex h-9 items-center rounded-md border bg-muted/50 px-3 text-sm font-medium">
                  {user.username}
                </div>
              </div>

              {/* New Username Input */}
              <div>
                <Label htmlFor="newUsername">{t('account.newUsername')}</Label>
                <div className="relative mt-1">
                  <Input
                    id="newUsername"
                    type="text"
                    value={newUsername}
                    onChange={(e) => setNewUsername(e.target.value)}
                    placeholder={t('account.newUsernamePlaceholder')}
                    aria-describedby={cn(
                      'newUsername-rules',
                      (usernameError || usernameAvailable === true) && 'newUsername-status',
                    )}
                    className={
                      usernameAvailable === true
                        ? 'border-success pr-10'
                        : usernameAvailable === false
                          ? 'border-destructive pr-10'
                          : 'pr-10'
                    }
                  />
                  <div className="absolute inset-y-0 right-0 flex items-center pr-3">
                    {isCheckingUsername && (
                      <Loader2 className="h-5 w-5 animate-spin text-muted-foreground" />
                    )}
                    {!isCheckingUsername && usernameAvailable === true && (
                      <Check className="h-5 w-5 text-success" />
                    )}
                    {!isCheckingUsername && usernameAvailable === false && (
                      <X className="h-5 w-5 text-destructive" />
                    )}
                  </div>
                </div>
                {usernameError && (
                  <p id="newUsername-status" className="mt-2 text-sm text-destructive">
                    {t(`account.errors.${usernameError}`)}
                  </p>
                )}
                {usernameAvailable === true && (
                  <p id="newUsername-status" className="mt-2 text-sm text-success">
                    {t('account.available')}
                  </p>
                )}
                <ul
                  id="newUsername-rules"
                  className="mt-2 space-y-0.5 text-caption text-muted-foreground"
                >
                  <li>{t('requirements.usernameLength')}</li>
                  <li>{t('requirements.usernameCharacters')}</li>
                  <li>{t('requirements.usernameNoSpaces')}</li>
                  <li>{t('requirements.usernameUnique')}</li>
                </ul>
              </div>

              {/* Update Username Button */}
              <Button onClick={handleUsernameSubmit} disabled={!canSubmitUsername}>
                {isSubmittingUsername && <Loader2 className="mr-2 h-4 w-4 animate-spin" />}
                {t('account.update')}
              </Button>
            </CardContent>
          </Card>

          {/* Password & Security Section */}
          <Card>
            <CardHeader>
              <CardTitle>{t('password.title')}</CardTitle>
              <CardDescription>{t('password.description')}</CardDescription>
            </CardHeader>
            <CardContent className="space-y-4">
              {/* Current Password */}
              <div>
                <Label htmlFor="currentPassword">{t('password.current')}</Label>
                <div className="relative mt-1">
                  <Input
                    id="currentPassword"
                    type={showCurrentPassword ? 'text' : 'password'}
                    value={currentPassword}
                    onChange={(e) => setCurrentPassword(e.target.value)}
                    placeholder={t('password.currentPlaceholder')}
                    className="pr-10"
                  />
                  <button
                    type="button"
                    onClick={() => setShowCurrentPassword(!showCurrentPassword)}
                    className="absolute inset-y-0 right-0 flex items-center pr-3"
                    aria-label={
                      showCurrentPassword ? t('password.hideCurrent') : t('password.showCurrent')
                    }
                  >
                    {showCurrentPassword ? (
                      <EyeOff className="h-5 w-5 text-muted-foreground" />
                    ) : (
                      <Eye className="h-5 w-5 text-muted-foreground" />
                    )}
                  </button>
                </div>
              </div>

              {/* New Password */}
              <div>
                <Label htmlFor="newPassword">{t('password.new')}</Label>
                <div className="relative mt-1">
                  <Input
                    id="newPassword"
                    type={showNewPassword ? 'text' : 'password'}
                    value={newPassword}
                    onChange={(e) => setNewPassword(e.target.value)}
                    placeholder={t('password.newPlaceholder')}
                    aria-describedby={cn(
                      'newPassword-rules',
                      newPassword && 'newPassword-strength',
                    )}
                    className="pr-10"
                  />
                  <button
                    type="button"
                    onClick={() => setShowNewPassword(!showNewPassword)}
                    className="absolute inset-y-0 right-0 flex items-center pr-3"
                    aria-label={showNewPassword ? t('password.hideNew') : t('password.showNew')}
                  >
                    {showNewPassword ? (
                      <EyeOff className="h-5 w-5 text-muted-foreground" />
                    ) : (
                      <Eye className="h-5 w-5 text-muted-foreground" />
                    )}
                  </button>
                </div>

                {/* Password Strength Meter */}
                {newPassword && (
                  <div className="mt-2 space-y-1">
                    <div className="flex items-center gap-2">
                      <Progress value={(passwordStrength.score / 6) * 100} className="h-2 flex-1" />
                      <span id="newPassword-strength" className="text-sm text-muted-foreground">
                        {t(`password.strength.${passwordStrength.level}`)}
                      </span>
                    </div>
                  </div>
                )}
                <ul
                  id="newPassword-rules"
                  className="mt-2 space-y-0.5 text-caption text-muted-foreground"
                >
                  <li>{t('requirements.passwordLength', { min: MIN_PASSWORD_LENGTH })}</li>
                  <li>{t('requirements.passwordUppercase')}</li>
                  <li>{t('requirements.passwordNumber')}</li>
                  <li>{t('requirements.passwordSpecial')}</li>
                </ul>
              </div>

              {/* Confirm New Password */}
              <div>
                <Label htmlFor="confirmPassword">{t('password.confirm')}</Label>
                <div className="relative mt-1">
                  <Input
                    id="confirmPassword"
                    type={showConfirmPassword ? 'text' : 'password'}
                    value={confirmPassword}
                    onChange={(e) => setConfirmPassword(e.target.value)}
                    placeholder={t('password.confirmPlaceholder')}
                    aria-describedby={
                      confirmPassword && !passwordsMatch ? 'confirmPassword-error' : undefined
                    }
                    className={
                      confirmPassword
                        ? passwordsMatch
                          ? 'border-success pr-10'
                          : 'border-destructive pr-10'
                        : 'pr-10'
                    }
                  />
                  <button
                    type="button"
                    onClick={() => setShowConfirmPassword(!showConfirmPassword)}
                    className="absolute inset-y-0 right-0 flex items-center pr-3"
                    aria-label={
                      showConfirmPassword ? t('password.hideConfirm') : t('password.showConfirm')
                    }
                  >
                    {showConfirmPassword ? (
                      <EyeOff className="h-5 w-5 text-muted-foreground" />
                    ) : (
                      <Eye className="h-5 w-5 text-muted-foreground" />
                    )}
                  </button>
                </div>
                {confirmPassword && !passwordsMatch && (
                  <p id="confirmPassword-error" className="mt-2 text-sm text-destructive">
                    {t('password.mismatch')}
                  </p>
                )}
              </div>

              <div className="flex items-start space-x-3">
                <Checkbox
                  id="revokeApiKeys"
                  checked={revokeApiKeys}
                  onCheckedChange={(checked) => setRevokeApiKeys(checked === true)}
                  className="mt-0.5"
                />
                <div className="space-y-1">
                  <label htmlFor="revokeApiKeys" className="text-sm">
                    {t('password.revokeApiKeys')}
                  </label>
                  <p className="text-xs text-muted-foreground">{t('password.revokeApiKeysHint')}</p>
                </div>
              </div>

              {/* Error Message */}
              {passwordError && (
                <Alert variant="destructive">
                  <AlertCircle className="h-4 w-4" />
                  <AlertDescription>{passwordError}</AlertDescription>
                </Alert>
              )}

              {/* Buttons */}
              <div className="flex gap-3">
                <Button
                  onClick={handlePasswordSubmit}
                  disabled={!canSubmitPassword}
                  variant="destructive"
                >
                  {isSubmittingPassword && <Loader2 className="mr-2 h-4 w-4 animate-spin" />}
                  {t('password.change')}
                </Button>
                <Button onClick={resetPasswordForm} variant="outline" type="button">
                  {t('cancel', { ns: 'common' })}
                </Button>
              </div>
            </CardContent>
          </Card>

          {/* Preferences Section */}
          <PreferencesSection />

          {/* Notifications Section */}
          <NotificationsSection />

          {/* API Keys Section */}
          <ApiKeysSection />
        </div>

        {/* Danger Zone */}
        <Card className="border-destructive/40">
          <CardHeader>
            <CardTitle className="flex items-center gap-2 text-destructive">
              <Trash2 className="h-5 w-5" />
              {t('dangerZone.title')}
            </CardTitle>
            <CardDescription>{t('dangerZone.description')}</CardDescription>
          </CardHeader>
          <CardContent>
            <div className="flex items-center justify-between">
              <div>
                <p className="font-medium">{t('dangerZone.clearLibrary')}</p>
                <p className="text-sm text-muted-foreground">
                  {t('dangerZone.clearLibraryDescription')}
                </p>
              </div>
              <Button variant="destructive" onClick={() => setIsClearDialogOpen(true)}>
                {t('dangerZone.clearLibrary')}
              </Button>
            </div>
          </CardContent>
        </Card>
      </div>

      <Dialog
        open={isClearDialogOpen}
        onOpenChange={(open) => {
          if (!open) {
            setIsClearDialogOpen(false);
            setClearConfirmText('');
          }
        }}
      >
        <DialogContent>
          <DialogHeader>
            <DialogTitle>{t('clearDialog.title')}</DialogTitle>
            <DialogDescription>
              {stats?.totalGames === undefined ? (
                <Trans
                  t={t}
                  i18nKey="clearDialog.descriptionUnknownCount"
                  components={strongMarkup}
                />
              ) : (
                <Trans
                  t={t}
                  i18nKey="clearDialog.description"
                  count={stats.totalGames}
                  components={strongMarkup}
                />
              )}
            </DialogDescription>
          </DialogHeader>
          <div className="space-y-2">
            <p className="text-sm text-muted-foreground">
              <Trans
                t={t}
                i18nKey="clearDialog.confirmPrompt"
                values={{ word: CLEAR_CONFIRM_WORD }}
                components={strongMarkup}
              />
            </p>
            <Input
              value={clearConfirmText}
              onChange={(e) => setClearConfirmText(e.target.value)}
              placeholder={t('clearDialog.confirmPlaceholder', { word: CLEAR_CONFIRM_WORD })}
              autoComplete="off"
            />
          </div>
          <DialogFooter>
            <Button
              variant="outline"
              onClick={() => {
                setIsClearDialogOpen(false);
                setClearConfirmText('');
              }}
            >
              {t('cancel', { ns: 'common' })}
            </Button>
            <Button
              variant="destructive-solid"
              disabled={clearConfirmText !== CLEAR_CONFIRM_WORD || isClearing}
              onClick={handleClearLibrary}
            >
              {isClearing ? (
                <>
                  <Loader2 className="mr-2 h-4 w-4 animate-spin" />
                  {t('clearDialog.clearing')}
                </>
              ) : (
                t('clearDialog.clear')
              )}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  );
}
