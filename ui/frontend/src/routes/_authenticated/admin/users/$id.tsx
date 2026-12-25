import { useState, useMemo } from 'react';
import { createFileRoute, Link, useNavigate } from '@tanstack/react-router';
import { useAuth } from '@/providers';
import { Card, CardContent, CardHeader, CardTitle, CardDescription } from '@/components/ui/card';
import { Button } from '@/components/ui/button';
import { PageHeader } from '@/components/layout/page-header';
import { Input } from '@/components/ui/input';
import { PasswordInput } from '@/components/ui/password-input';
import { Label } from '@/components/ui/label';
import { Badge } from '@/components/ui/badge';
import { Checkbox } from '@/components/ui/checkbox';
import { Skeleton } from '@/components/ui/skeleton';
import { Alert, AlertDescription } from '@/components/ui/alert';
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from '@/components/ui/alert-dialog';
import { toast } from 'sonner';
import { ArrowLeft, AlertCircle, Loader2, Check, AlertTriangle, Trash2 } from 'lucide-react';
import type { AdminUser, UserDeletionImpact } from '@/types';
import {
  useAdminUser,
  useDateFormat,
  useDeleteAdminUser,
  useResetUserPassword,
  useResetUserTwoFactor,
  useUpdateAdminUser,
  useUserDeletionImpact,
} from '@/hooks';
import { errorText } from '@/api/error-text';
import { MIN_PASSWORD_LENGTH } from '@/lib/password';
import { Trans, useTranslation } from 'react-i18next';

// What the error alert shows: a validation message by its catalog key, or an
// API failure with its per-action fallback, turned into text when rendered.
type PageError =
  | {
      kind: 'invalid';
      key:
        | 'usernameRequired'
        | 'cannotDeactivateSelf'
        | 'editUser.cannotRemoveOwnAdmin'
        | 'editUser.passwordTooShort';
    }
  | {
      kind: 'failed';
      err: unknown;
      fallback:
        | 'editUser.loadFailed'
        | 'editUser.updateFailed'
        | 'editUser.passwordResetFailed'
        | 'editUser.twoFactor.resetFailed'
        | 'editUser.deleteFailed';
    };

type SuccessKey = 'editUser.updated' | 'editUser.passwordResetDetail';

// The deletion impact rows, in the order the dialog lists them.
const IMPACT_ROWS = [
  ['total_games', 'editUser.impact.games'],
  ['total_tags', 'editUser.impact.tags'],
  ['total_import_jobs', 'editUser.impact.importJobs'],
  ['total_export_jobs', 'editUser.impact.exportJobs'],
  ['total_sync_jobs', 'editUser.impact.syncJobs'],
  ['total_sync_configs', 'editUser.impact.syncConfigs'],
  ['total_sessions', 'editUser.impact.sessions'],
] as const satisfies ReadonlyArray<readonly [keyof UserDeletionImpact, string]>;

type UserFormData = Pick<AdminUser, 'username' | 'isActive' | 'isAdmin'>;

function toFormData(user: AdminUser | undefined): UserFormData {
  return {
    username: user?.username ?? '',
    isActive: user?.isActive ?? true,
    isAdmin: user?.isAdmin ?? false,
  };
}

export const Route = createFileRoute('/_authenticated/admin/users/$id')({
  component: EditUserPage,
});

function UserStatusBadges({ user }: { user: AdminUser }) {
  const { t } = useTranslation('admin');
  return (
    <div className="flex flex-wrap gap-1">
      {user.isAdmin && <Badge variant="secondary">{t('role.admin')}</Badge>}
      {!user.isActive ? (
        <Badge variant="destructive">{t('role.inactive')}</Badge>
      ) : !user.isAdmin ? (
        <Badge variant="outline">{t('role.user')}</Badge>
      ) : null}
      {user.twoFactorEnabled && <Badge variant="outline">{t('twoFactorOn')}</Badge>}
    </div>
  );
}

function EditUserSkeleton() {
  return (
    <div className="space-y-6">
      <div className="flex items-center gap-4">
        <Skeleton className="h-6 w-6" />
        <div>
          <Skeleton className="h-8 w-64 mb-2" />
          <Skeleton className="h-4 w-96" />
        </div>
      </div>
      <Card className="max-w-2xl">
        <CardHeader>
          <Skeleton className="h-6 w-40" />
        </CardHeader>
        <CardContent className="space-y-6">
          <Skeleton className="h-16 w-full" />
          <Skeleton className="h-10 w-full" />
          <Skeleton className="h-10 w-full" />
          <Skeleton className="h-10 w-32" />
        </CardContent>
      </Card>
    </div>
  );
}

function EditUserPage() {
  const { id: userId } = Route.useParams();
  const { data: user, isLoading, error: loadError } = useAdminUser(userId);

  if (isLoading) {
    return <EditUserSkeleton />;
  }

  // Keyed by user, so the form starts from the loaded user's values.
  return <EditUserForm key={userId} userId={userId} user={user} loadError={loadError} />;
}

function EditUserForm({
  userId,
  user,
  loadError,
}: {
  userId: string;
  user: AdminUser | undefined;
  loadError: Error | null;
}) {
  const { t } = useTranslation('admin');
  const { formatDateTime } = useDateFormat();
  const navigate = useNavigate();
  const { user: currentUser } = useAuth();
  const updateUser = useUpdateAdminUser();
  const resetPassword = useResetUserPassword();
  const deleteUser = useDeleteAdminUser();
  const resetTwoFactor = useResetUserTwoFactor();
  const isSaving =
    updateUser.isPending ||
    resetPassword.isPending ||
    resetTwoFactor.isPending ||
    deleteUser.isPending;

  const [error, setError] = useState<PageError | null>(
    loadError ? { kind: 'failed', err: loadError, fallback: 'editUser.loadFailed' } : null,
  );
  const [successKey, setSuccessKey] = useState<SuccessKey | null>(null);

  // Form state
  const [formData, setFormData] = useState(() => toFormData(user));
  const [originalData, setOriginalData] = useState(() => toFormData(user));

  // Password reset state
  const [showPasswordReset, setShowPasswordReset] = useState(false);
  const [newPassword, setNewPassword] = useState('');
  const [revokeApiKeys, setRevokeApiKeys] = useState(false);

  const [showTwoFactorDialog, setShowTwoFactorDialog] = useState(false);

  // Delete state
  const [showDeleteDialog, setShowDeleteDialog] = useState(false);
  const [deletionStep, setDeletionStep] = useState(1);
  const impactQuery = useUserDeletionImpact(userId, showDeleteDialog);
  const deletionImpact = impactQuery.data;
  // The counts are refetched each time the dialog opens; old ones are not shown.
  const isDeletionImpactLoading = impactQuery.isFetching;
  const [usernameConfirmation, setUsernameConfirmation] = useState('');

  // Derived values
  const isEditingSelf = useMemo(() => currentUser?.id === userId, [currentUser, userId]);
  const hasChanges = useMemo(
    () =>
      formData.username !== originalData.username ||
      formData.isActive !== originalData.isActive ||
      formData.isAdmin !== originalData.isAdmin,
    [formData, originalData],
  );

  // Handle save
  const handleSave = async () => {
    if (!user || !hasChanges) return;

    // Validate form
    if (!formData.username.trim()) {
      setError({ kind: 'invalid', key: 'usernameRequired' });
      return;
    }

    // Check for self-modification restrictions
    if (isEditingSelf) {
      if (!formData.isActive) {
        setError({ kind: 'invalid', key: 'cannotDeactivateSelf' });
        return;
      }
      if (!formData.isAdmin) {
        setError({ kind: 'invalid', key: 'editUser.cannotRemoveOwnAdmin' });
        return;
      }
    }

    try {
      setError(null);
      setSuccessKey(null);

      const updatedUser = await updateUser.mutateAsync({
        id: user.id,
        data: {
          username: formData.username.trim(),
          is_active: formData.isActive,
          is_admin: formData.isAdmin,
        },
      });

      const data = toFormData(updatedUser);
      setFormData(data);
      setOriginalData(data);
      setSuccessKey('editUser.updated');
      toast.success(t('editUser.updated'));

      setTimeout(() => setSuccessKey(null), 3000);
    } catch (err) {
      setError({ kind: 'failed', err, fallback: 'editUser.updateFailed' });
    }
  };

  // Handle password reset
  const handlePasswordReset = async () => {
    if (!user || !newPassword) return;

    if (newPassword.length < MIN_PASSWORD_LENGTH) {
      setError({ kind: 'invalid', key: 'editUser.passwordTooShort' });
      return;
    }

    try {
      setError(null);

      await resetPassword.mutateAsync({
        id: user.id,
        newPassword,
        revokeApiKeys,
      });

      setSuccessKey('editUser.passwordResetDetail');
      toast.success(t('editUser.passwordReset'));
      setNewPassword('');
      setRevokeApiKeys(false);
      setShowPasswordReset(false);

      setTimeout(() => setSuccessKey(null), 5000);
    } catch (err) {
      setError({ kind: 'failed', err, fallback: 'editUser.passwordResetFailed' });
    }
  };

  const handleTwoFactorReset = async () => {
    if (!user) return;
    try {
      setError(null);
      await resetTwoFactor.mutateAsync(user.id);
      toast.success(t('editUser.twoFactor.resetDone'));
    } catch (err) {
      setError({ kind: 'failed', err, fallback: 'editUser.twoFactor.resetFailed' });
    } finally {
      setShowTwoFactorDialog(false);
    }
  };

  // Handle delete
  const startDeletion = () => {
    if (!user) return;

    setShowDeleteDialog(true);
    setDeletionStep(1);
    setUsernameConfirmation('');
  };

  const confirmDeletion = async () => {
    if (!user || !deletionImpact || usernameConfirmation !== user.username) return;

    try {
      await deleteUser.mutateAsync(user.id);
      toast.success(t('editUser.deleted'));
      navigate({ to: '/admin/users' });
    } catch (err) {
      setError({ kind: 'failed', err, fallback: 'editUser.deleteFailed' });
    }
  };

  const cancelDeletion = () => {
    setShowDeleteDialog(false);
    setDeletionStep(1);
    setUsernameConfirmation('');
  };

  const resetForm = () => {
    setFormData({ ...originalData });
    setError(null);
    setSuccessKey(null);
  };

  return (
    <div className="space-y-6">
      <PageHeader
        back={
          <Button variant="ghost" size="sm" asChild>
            <Link to="/admin/users">
              <ArrowLeft className="h-4 w-4" />
              {t('backToUsersLabel')}
            </Link>
          </Button>
        }
        title={user ? t('editUser.title', { username: user.username }) : t('editUser.notFound')}
        description={
          user && (
            <>
              {t('editUser.idAndCreated', { id: user.id, date: formatDateTime(user.createdAt) })}
              {isEditingSelf && (
                <span className="ml-2 text-primary font-medium">{t('editUser.thisIsYou')}</span>
              )}
            </>
          )
        }
      />

      {/* Error Alert */}
      {error && (
        <Alert variant="destructive">
          <AlertCircle className="h-4 w-4" />
          <AlertDescription className="flex items-center justify-between">
            <span>
              {error.kind === 'invalid'
                ? t(error.key, { min: MIN_PASSWORD_LENGTH })
                : errorText(error.err, t(error.fallback))}
            </span>
            <Button variant="outline" size="sm" onClick={() => setError(null)}>
              {t('dismiss')}
            </Button>
          </AlertDescription>
        </Alert>
      )}

      {/* Success Alert */}
      {successKey && (
        <Alert variant="success">
          <Check className="h-4 w-4" />
          <AlertDescription>{t(successKey)}</AlertDescription>
        </Alert>
      )}

      {user ? (
        <div className="grid gap-6 lg:grid-cols-2">
          {/* User Information Card */}
          <Card>
            <CardHeader>
              <CardTitle>{t('editUser.infoTitle')}</CardTitle>
              <CardDescription>{t('editUser.infoDescription')}</CardDescription>
            </CardHeader>
            <CardContent className="space-y-6">
              {/* Current Status Display */}
              <div className="p-4 bg-muted/50 rounded-lg">
                <div className="flex items-center gap-4">
                  <div className="h-12 w-12 rounded-full bg-muted flex items-center justify-center">
                    <span className="text-lg font-medium">
                      {user.username.charAt(0).toUpperCase()}
                    </span>
                  </div>
                  <div>
                    <p className="font-medium text-lg">{user.username}</p>
                    <UserStatusBadges user={user} />
                    <p className="text-sm text-muted-foreground mt-1">
                      {t('editUser.lastUpdated', { date: formatDateTime(user.updatedAt) })}
                    </p>
                  </div>
                </div>
              </div>

              {/* Username Input */}
              <div>
                <Label htmlFor="username">{t('editUser.username')}</Label>
                <Input
                  id="username"
                  value={formData.username}
                  onChange={(e) => setFormData((prev) => ({ ...prev, username: e.target.value }))}
                  className="mt-1"
                />
              </div>

              {/* Account Status */}
              <div className="space-y-4">
                <Label>{t('editUser.accountStatus')}</Label>

                <div className="flex items-center space-x-3">
                  <Checkbox
                    id="isActive"
                    checked={formData.isActive}
                    onCheckedChange={(checked) =>
                      setFormData((prev) => ({ ...prev, isActive: checked === true }))
                    }
                    disabled={isEditingSelf}
                  />
                  <label
                    htmlFor="isActive"
                    className={`text-sm ${isEditingSelf ? 'text-muted-foreground' : ''}`}
                  >
                    {t('editUser.isActive')}
                    {isEditingSelf && (
                      <span className="text-xs ml-2">{t('editUser.cannotModifyOwnStatus')}</span>
                    )}
                  </label>
                </div>

                <div className="flex items-center space-x-3">
                  <Checkbox
                    id="isAdmin"
                    checked={formData.isAdmin}
                    onCheckedChange={(checked) =>
                      setFormData((prev) => ({ ...prev, isAdmin: checked === true }))
                    }
                    disabled={isEditingSelf}
                  />
                  <label
                    htmlFor="isAdmin"
                    className={`text-sm ${isEditingSelf ? 'text-muted-foreground' : ''}`}
                  >
                    {t('editUser.isAdmin')}
                    {isEditingSelf && (
                      <span className="text-xs ml-2">{t('editUser.cannotModifyOwnAdmin')}</span>
                    )}
                  </label>
                </div>
              </div>

              {/* Form Actions */}
              <div className="flex gap-3 pt-4 border-t">
                <Button onClick={handleSave} disabled={!hasChanges || isSaving}>
                  {isSaving && <Loader2 className="mr-2 h-4 w-4 animate-spin" />}
                  {t('editUser.saveChanges')}
                </Button>
                <Button variant="outline" onClick={resetForm} disabled={!hasChanges || isSaving}>
                  {t('editUser.reset')}
                </Button>
              </div>
            </CardContent>
          </Card>

          {/* Account Actions Card */}
          <Card>
            <CardHeader>
              <CardTitle>{t('editUser.actionsTitle')}</CardTitle>
              <CardDescription>{t('editUser.actionsDescription')}</CardDescription>
            </CardHeader>
            <CardContent className="space-y-6">
              {/* Password Reset */}
              <div className="border rounded-lg p-4">
                <h2 className="font-medium mb-2">{t('editUser.resetPassword')}</h2>
                <p className="text-sm text-muted-foreground mb-4">
                  {t('editUser.resetPasswordHint')}
                </p>

                {showPasswordReset ? (
                  <div className="space-y-3">
                    <div>
                      <Label htmlFor="newPassword">{t('editUser.newPassword')}</Label>
                      <div className="mt-1">
                        <PasswordInput
                          id="newPassword"
                          autoComplete="new-password"
                          value={newPassword}
                          onChange={(e) => setNewPassword(e.target.value)}
                          placeholder={t('editUser.newPasswordPlaceholder')}
                        />
                      </div>
                    </div>
                    <div className="flex items-start space-x-3">
                      <Checkbox
                        id="revokeApiKeys"
                        checked={revokeApiKeys}
                        onCheckedChange={(checked) => setRevokeApiKeys(checked === true)}
                        disabled={isSaving}
                        className="mt-0.5"
                      />
                      <div className="space-y-1">
                        <label htmlFor="revokeApiKeys" className="text-sm">
                          {t('editUser.revokeApiKeys')}
                        </label>
                        <p className="text-xs text-muted-foreground">
                          {t('editUser.revokeApiKeysHint')}
                        </p>
                      </div>
                    </div>
                    <div className="flex gap-3">
                      <Button
                        variant="secondary"
                        onClick={handlePasswordReset}
                        disabled={!newPassword || isSaving}
                      >
                        {isSaving && <Loader2 className="mr-2 h-4 w-4 animate-spin" />}
                        {t('editUser.resetPassword')}
                      </Button>
                      <Button
                        variant="outline"
                        onClick={() => {
                          setShowPasswordReset(false);
                          setNewPassword('');
                          setRevokeApiKeys(false);
                        }}
                        disabled={isSaving}
                      >
                        {t('cancel', { ns: 'common' })}
                      </Button>
                    </div>
                  </div>
                ) : (
                  <Button variant="secondary" onClick={() => setShowPasswordReset(true)}>
                    {t('editUser.resetPassword')}
                  </Button>
                )}
              </div>

              {/* Two-factor sign-in */}
              <div className="border rounded-lg p-4">
                <h2 className="font-medium mb-2">{t('editUser.twoFactor.title')}</h2>
                <p className="text-sm text-muted-foreground">
                  {!user.twoFactorEnabled
                    ? t('editUser.twoFactor.off')
                    : isEditingSelf
                      ? t('editUser.twoFactor.onSelf')
                      : t('editUser.twoFactor.on')}
                </p>
                {user.twoFactorEnabled && !isEditingSelf && (
                  <Button
                    variant="outline"
                    className="mt-4"
                    onClick={() => setShowTwoFactorDialog(true)}
                    disabled={isSaving}
                  >
                    {t('editUser.twoFactor.reset')}
                  </Button>
                )}
              </div>

              {/* Delete User */}
              {!isEditingSelf && (
                <div className="border border-destructive/50 rounded-lg p-4">
                  <h2 className="font-medium text-destructive mb-2">{t('editUser.deleteUser')}</h2>
                  <p className="text-sm text-muted-foreground mb-4">
                    {t('editUser.deleteUserHint')}
                  </p>
                  <Button variant="destructive" onClick={startDeletion} disabled={isSaving}>
                    <Trash2 className="mr-2 h-4 w-4" />
                    {t('editUser.deleteUser')}
                  </Button>
                </div>
              )}
            </CardContent>
          </Card>
        </div>
      ) : (
        /* User Not Found */
        <Card className="max-w-md">
          <CardContent className="pt-6">
            <div className="text-center py-12">
              <h2 className="text-lg font-medium mb-2">{t('editUser.notFound')}</h2>
              <p className="text-muted-foreground mb-4">
                {t('editUser.notFoundDetail', { id: userId })}
              </p>
              <Button asChild>
                <Link to="/admin/users">{t('editUser.backToUsers')}</Link>
              </Button>
            </div>
          </CardContent>
        </Card>
      )}

      <AlertDialog open={showTwoFactorDialog} onOpenChange={setShowTwoFactorDialog}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>
              {t('editUser.twoFactor.confirmTitle', { username: user?.username })}
            </AlertDialogTitle>
            <AlertDialogDescription>
              {t('editUser.twoFactor.confirmDescription')}
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel>{t('cancel', { ns: 'common' })}</AlertDialogCancel>
            <AlertDialogAction
              onClick={(e) => {
                e.preventDefault();
                void handleTwoFactorReset();
              }}
              disabled={resetTwoFactor.isPending}
            >
              {resetTwoFactor.isPending && <Loader2 className="mr-2 h-4 w-4 animate-spin" />}
              {t('editUser.twoFactor.reset')}
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>

      {/* Delete Confirmation Dialog */}
      <AlertDialog open={showDeleteDialog} onOpenChange={setShowDeleteDialog}>
        <AlertDialogContent>
          {deletionStep === 1 ? (
            <>
              <AlertDialogHeader>
                <AlertDialogTitle className="flex items-center gap-2">
                  <AlertTriangle className="h-5 w-5 text-destructive" />
                  {t('editUser.deleteTitle', { username: user?.username })}
                </AlertDialogTitle>
                <AlertDialogDescription asChild>
                  <div className="space-y-4">
                    {isDeletionImpactLoading ? (
                      <div className="flex justify-center py-4">
                        <Loader2 className="h-8 w-8 animate-spin text-destructive" />
                      </div>
                    ) : deletionImpact ? (
                      <>
                        <p>{t('editUser.deleteIntro')}</p>
                        <div className="bg-destructive-muted border border-destructive/40 rounded-md p-4 space-y-2 text-sm text-foreground">
                          {IMPACT_ROWS.map(([field, labelKey]) => (
                            <div key={field} className="flex justify-between">
                              <span>{t(labelKey)}</span>
                              <span className="font-medium text-destructive tabular-nums">
                                {deletionImpact[field]}
                              </span>
                            </div>
                          ))}
                        </div>
                        <Alert variant="warning">
                          <AlertTriangle className="h-4 w-4" />
                          <AlertDescription>{t('editUser.impact.warning')}</AlertDescription>
                        </Alert>
                      </>
                    ) : impactQuery.error ? (
                      <Alert variant="destructive">
                        <AlertCircle className="h-4 w-4" />
                        <AlertDescription>
                          {errorText(impactQuery.error, t('editUser.impactFailed'))}
                        </AlertDescription>
                      </Alert>
                    ) : null}
                  </div>
                </AlertDialogDescription>
              </AlertDialogHeader>
              <AlertDialogFooter>
                <AlertDialogCancel onClick={cancelDeletion}>
                  {t('cancel', { ns: 'common' })}
                </AlertDialogCancel>
                <Button
                  variant="destructive-solid"
                  onClick={() => setDeletionStep(2)}
                  disabled={isDeletionImpactLoading || !deletionImpact}
                >
                  {t('editUser.continue')}
                </Button>
              </AlertDialogFooter>
            </>
          ) : (
            <>
              <AlertDialogHeader>
                <AlertDialogTitle>{t('editUser.finalTitle')}</AlertDialogTitle>
                <AlertDialogDescription asChild>
                  <div className="space-y-4">
                    <p>
                      <Trans
                        t={t}
                        i18nKey="editUser.finalPrompt"
                        values={{ username: user?.username }}
                        components={{ strong: <strong /> }}
                      />
                    </p>
                    <Input
                      value={usernameConfirmation}
                      onChange={(e) => setUsernameConfirmation(e.target.value)}
                      placeholder={t('editUser.confirmPlaceholder')}
                    />
                    <Alert variant="destructive">
                      <AlertTriangle className="h-4 w-4" />
                      <AlertDescription>{t('editUser.finalWarning')}</AlertDescription>
                    </Alert>
                  </div>
                </AlertDialogDescription>
              </AlertDialogHeader>
              <AlertDialogFooter>
                <AlertDialogCancel onClick={() => setDeletionStep(1)}>
                  {t('editUser.back')}
                </AlertDialogCancel>
                <AlertDialogAction
                  onClick={confirmDeletion}
                  disabled={isSaving || usernameConfirmation !== user?.username}
                  variant="destructive-solid"
                >
                  {isSaving && <Loader2 className="mr-2 h-4 w-4 animate-spin" />}
                  {t('editUser.deleteUser')}
                </AlertDialogAction>
              </AlertDialogFooter>
            </>
          )}
        </AlertDialogContent>
      </AlertDialog>
    </div>
  );
}
