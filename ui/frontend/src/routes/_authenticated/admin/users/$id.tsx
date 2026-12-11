import { useState, useEffect, useMemo } from 'react';
import { createFileRoute, Link, useNavigate } from '@tanstack/react-router';
import { useAuth } from '@/providers';
import { Card, CardContent, CardHeader, CardTitle, CardDescription } from '@/components/ui/card';
import { Button, buttonVariants } from '@/components/ui/button';
import { PageHeader } from '@/components/layout/page-header';
import { Input } from '@/components/ui/input';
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
import {
  ArrowLeft,
  AlertCircle,
  Loader2,
  Check,
  Eye,
  EyeOff,
  AlertTriangle,
  Trash2,
} from 'lucide-react';
import * as adminApi from '@/api/admin';
import type { AdminUser, UserDeletionImpact } from '@/types';
import { useDateFormat } from '@/hooks';
import { errorText } from '@/api/error-text';
import { Trans, useTranslation } from 'react-i18next';

// What the error alert shows: a validation message by its catalog key, or an
// API failure with its per-action fallback, turned into text when rendered.
type PageError =
  | {
      kind: 'invalid';
      key: 'usernameRequired' | 'cannotDeactivateSelf' | 'editUser.cannotRemoveOwnAdmin';
    }
  | {
      kind: 'failed';
      err: unknown;
      fallback:
        | 'editUser.loadFailed'
        | 'editUser.updateFailed'
        | 'editUser.passwordResetFailed'
        | 'editUser.impactFailed'
        | 'editUser.deleteFailed';
    };

type SuccessKey = 'editUser.updated' | 'editUser.passwordResetDetail';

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
  const { t } = useTranslation('admin');
  const { formatDateTime } = useDateFormat();
  const navigate = useNavigate();
  const { id: userId } = Route.useParams();
  const { user: currentUser } = useAuth();

  const [user, setUser] = useState<AdminUser | null>(null);
  const [isLoading, setIsLoading] = useState(true);
  const [isSaving, setIsSaving] = useState(false);
  const [error, setError] = useState<PageError | null>(null);
  const [successKey, setSuccessKey] = useState<SuccessKey | null>(null);

  // Form state
  const [formData, setFormData] = useState({
    username: '',
    isActive: true,
    isAdmin: false,
  });
  const [originalData, setOriginalData] = useState({
    username: '',
    isActive: true,
    isAdmin: false,
  });

  // Password reset state
  const [showPasswordReset, setShowPasswordReset] = useState(false);
  const [newPassword, setNewPassword] = useState('');
  const [showNewPassword, setShowNewPassword] = useState(false);
  const [revokeApiKeys, setRevokeApiKeys] = useState(false);

  // Delete state
  const [showDeleteDialog, setShowDeleteDialog] = useState(false);
  const [deletionStep, setDeletionStep] = useState(1);
  const [deletionImpact, setDeletionImpact] = useState<UserDeletionImpact | null>(null);
  const [isDeletionImpactLoading, setIsDeletionImpactLoading] = useState(false);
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

  // Check admin access
  useEffect(() => {
    if (currentUser && !currentUser.isAdmin) {
      navigate({ to: '/dashboard', replace: true });
    }
  }, [currentUser, navigate]);

  // Fetch user
  useEffect(() => {
    const fetchUser = async () => {
      try {
        setIsLoading(true);
        setError(null);
        const fetchedUser = await adminApi.getUserById(userId);
        setUser(fetchedUser);
        const data = {
          username: fetchedUser.username,
          isActive: fetchedUser.isActive,
          isAdmin: fetchedUser.isAdmin,
        };
        setFormData(data);
        setOriginalData(data);
      } catch (err) {
        setError({ kind: 'failed', err, fallback: 'editUser.loadFailed' });
      } finally {
        setIsLoading(false);
      }
    };

    if (currentUser?.isAdmin && userId) {
      fetchUser();
    }
  }, [currentUser, userId]);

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
      setIsSaving(true);
      setError(null);
      setSuccessKey(null);

      const updatedUser = await adminApi.updateUser(user.id, {
        username: formData.username.trim(),
        is_active: formData.isActive,
        is_admin: formData.isAdmin,
      });

      setUser(updatedUser);
      const data = {
        username: updatedUser.username,
        isActive: updatedUser.isActive,
        isAdmin: updatedUser.isAdmin,
      };
      setFormData(data);
      setOriginalData(data);
      setSuccessKey('editUser.updated');
      toast.success(t('editUser.updated'));

      setTimeout(() => setSuccessKey(null), 3000);
    } catch (err) {
      setError({ kind: 'failed', err, fallback: 'editUser.updateFailed' });
    } finally {
      setIsSaving(false);
    }
  };

  // Handle password reset
  const handlePasswordReset = async () => {
    if (!user || !newPassword.trim()) return;

    try {
      setIsSaving(true);
      setError(null);

      await adminApi.resetUserPassword(user.id, newPassword.trim(), revokeApiKeys);

      setSuccessKey('editUser.passwordResetDetail');
      toast.success(t('editUser.passwordReset'));
      setNewPassword('');
      setRevokeApiKeys(false);
      setShowPasswordReset(false);

      setTimeout(() => setSuccessKey(null), 5000);
    } catch (err) {
      setError({ kind: 'failed', err, fallback: 'editUser.passwordResetFailed' });
    } finally {
      setIsSaving(false);
    }
  };

  // Handle delete
  const startDeletion = async () => {
    if (!user) return;

    setShowDeleteDialog(true);
    setDeletionStep(1);
    setUsernameConfirmation('');

    try {
      setIsDeletionImpactLoading(true);
      const impact = await adminApi.getUserDeletionImpact(user.id);
      setDeletionImpact(impact);
    } catch (err) {
      setError({ kind: 'failed', err, fallback: 'editUser.impactFailed' });
      setShowDeleteDialog(false);
    } finally {
      setIsDeletionImpactLoading(false);
    }
  };

  const confirmDeletion = async () => {
    if (!user || !deletionImpact || usernameConfirmation !== user.username) return;

    try {
      setIsSaving(true);
      await adminApi.deleteUser(user.id);
      toast.success(t('editUser.deleted'));
      navigate({ to: '/admin/users' });
    } catch (err) {
      setError({ kind: 'failed', err, fallback: 'editUser.deleteFailed' });
      setIsSaving(false);
    }
  };

  const cancelDeletion = () => {
    setShowDeleteDialog(false);
    setDeletionStep(1);
    setDeletionImpact(null);
    setUsernameConfirmation('');
  };

  const resetForm = () => {
    setFormData({ ...originalData });
    setError(null);
    setSuccessKey(null);
  };

  // Show loading state
  if (!currentUser?.isAdmin) {
    return null;
  }

  if (isLoading) {
    return <EditUserSkeleton />;
  }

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
              {error.kind === 'invalid' ? t(error.key) : errorText(error.err, t(error.fallback))}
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
                      <div className="relative mt-1">
                        <Input
                          id="newPassword"
                          type={showNewPassword ? 'text' : 'password'}
                          value={newPassword}
                          onChange={(e) => setNewPassword(e.target.value)}
                          placeholder={t('editUser.newPasswordPlaceholder')}
                          className="pr-10"
                        />
                        <button
                          type="button"
                          onClick={() => setShowNewPassword(!showNewPassword)}
                          className="absolute inset-y-0 right-0 flex items-center pr-3"
                          aria-label={showNewPassword ? t('hidePassword') : t('showPassword')}
                        >
                          {showNewPassword ? (
                            <EyeOff className="h-4 w-4 text-muted-foreground" />
                          ) : (
                            <Eye className="h-4 w-4 text-muted-foreground" />
                          )}
                        </button>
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
                        disabled={!newPassword.trim() || isSaving}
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
                          <div className="flex justify-between">
                            <span>{t('editUser.impact.games')}</span>
                            <span className="font-medium text-destructive tabular-nums">
                              {deletionImpact.total_games}
                            </span>
                          </div>
                          <div className="flex justify-between">
                            <span>{t('editUser.impact.tags')}</span>
                            <span className="font-medium text-destructive tabular-nums">
                              {deletionImpact.total_tags}
                            </span>
                          </div>
                          <div className="flex justify-between">
                            <span>{t('editUser.impact.importJobs')}</span>
                            <span className="font-medium text-destructive tabular-nums">
                              {deletionImpact.total_import_jobs}
                            </span>
                          </div>
                          <div className="flex justify-between">
                            <span>{t('editUser.impact.exportJobs')}</span>
                            <span className="font-medium text-destructive tabular-nums">
                              {deletionImpact.total_export_jobs}
                            </span>
                          </div>
                          <div className="flex justify-between">
                            <span>{t('editUser.impact.syncJobs')}</span>
                            <span className="font-medium text-destructive tabular-nums">
                              {deletionImpact.total_sync_jobs}
                            </span>
                          </div>
                          <div className="flex justify-between">
                            <span>{t('editUser.impact.syncConfigs')}</span>
                            <span className="font-medium text-destructive tabular-nums">
                              {deletionImpact.total_sync_configs}
                            </span>
                          </div>
                          <div className="flex justify-between">
                            <span>{t('editUser.impact.sessions')}</span>
                            <span className="font-medium text-destructive tabular-nums">
                              {deletionImpact.total_sessions}
                            </span>
                          </div>
                        </div>
                        <Alert variant="warning">
                          <AlertTriangle className="h-4 w-4" />
                          <AlertDescription>{t('editUser.impact.warning')}</AlertDescription>
                        </Alert>
                      </>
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
                  className={buttonVariants({ variant: 'destructive-solid' })}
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
