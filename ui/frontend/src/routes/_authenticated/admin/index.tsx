import { useState, useEffect } from 'react';
import { createFileRoute, Link, useNavigate } from '@tanstack/react-router';
import { useAuth } from '@/providers';
import { Card, CardContent, CardHeader, CardTitle, CardDescription } from '@/components/ui/card';
import { Button } from '@/components/ui/button';
import { Badge } from '@/components/ui/badge';
import { Skeleton } from '@/components/ui/skeleton';
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert';
import { Users, UserPlus, Shield, Gamepad2, CheckCircle, AlertCircle } from 'lucide-react';
import * as adminApi from '@/api/admin';
import type { AdminStatistics } from '@/types';
import { useDateFormat } from '@/hooks';
import { errorText } from '@/api/error-text';
import { useTranslation } from 'react-i18next';
import { i18n } from '@/i18n';

export const Route = createFileRoute('/_authenticated/admin/')({
  head: () => ({ meta: [{ title: i18n.t('dashboard.pageTitle', { ns: 'admin' }) }] }),
  component: AdminDashboardPage,
});

function AdminDashboardSkeleton() {
  return (
    <div className="space-y-6">
      <div>
        <Skeleton className="mb-2 h-8 w-48" />
        <Skeleton className="h-4 w-64" />
      </div>
      <div className="grid grid-cols-1 gap-6 sm:grid-cols-2 lg:grid-cols-4">
        {[1, 2, 3, 4].map((i) => (
          <Skeleton key={i} className="h-32" />
        ))}
      </div>
      <Skeleton className="h-64" />
      <Skeleton className="h-48" />
    </div>
  );
}

function AdminDashboardPage() {
  const { t } = useTranslation('admin');
  const { formatDateTime } = useDateFormat();
  const navigate = useNavigate();
  const { user: currentUser } = useAuth();
  const [statistics, setStatistics] = useState<AdminStatistics | null>(null);
  const [isLoading, setIsLoading] = useState(true);
  const [error, setError] = useState<unknown>(null);

  // Check admin access
  useEffect(() => {
    if (currentUser && !currentUser.isAdmin) {
      navigate({ to: '/dashboard', replace: true });
    }
  }, [currentUser, navigate]);

  // Fetch statistics
  useEffect(() => {
    const fetchStatistics = async () => {
      try {
        setIsLoading(true);
        setError(null);
        const stats = await adminApi.getAdminStatistics();
        setStatistics(stats);
      } catch (err) {
        setError(err);
      } finally {
        setIsLoading(false);
      }
    };

    if (currentUser?.isAdmin) {
      fetchStatistics();
    }
  }, [currentUser]);

  // Show nothing while checking auth
  if (!currentUser?.isAdmin) {
    return null;
  }

  if (isLoading) {
    return <AdminDashboardSkeleton />;
  }

  return (
    <div className="space-y-6">
      {/* Header */}
      <div className="border-b pb-5">
        <h1 className="text-3xl font-bold">{t('dashboard.title')}</h1>
        <p className="mt-2 text-muted-foreground">{t('dashboard.subtitle')}</p>
      </div>

      {/* Error Alert */}
      {error != null && (
        <Alert variant="destructive">
          <AlertCircle className="h-4 w-4" />
          <AlertTitle>{t('dashboard.loadErrorTitle')}</AlertTitle>
          <AlertDescription className="flex items-center justify-between">
            <span>{errorText(error, t('dashboard.loadFailed'))}</span>
            <Button variant="outline" size="sm" onClick={() => setError(null)}>
              {t('dismiss')}
            </Button>
          </AlertDescription>
        </Alert>
      )}

      {statistics && (
        <>
          {/* Statistics Cards */}
          <div className="grid grid-cols-1 gap-6 sm:grid-cols-2 lg:grid-cols-4">
            <Card>
              <CardContent className="pt-6">
                <div className="flex items-center gap-4">
                  <div className="rounded-lg bg-blue-100 p-3 dark:bg-blue-900/30">
                    <Users className="h-6 w-6 text-blue-600 dark:text-blue-400" />
                  </div>
                  <div>
                    <p className="text-sm text-muted-foreground">{t('dashboard.totalUsers')}</p>
                    <p className="text-3xl font-bold">{statistics.totalUsers}</p>
                  </div>
                </div>
              </CardContent>
            </Card>

            <Card>
              <CardContent className="pt-6">
                <div className="flex items-center gap-4">
                  <div className="rounded-lg bg-purple-100 p-3 dark:bg-purple-900/30">
                    <Shield className="h-6 w-6 text-purple-600 dark:text-purple-400" />
                  </div>
                  <div>
                    <p className="text-sm text-muted-foreground">{t('dashboard.adminUsers')}</p>
                    <p className="text-3xl font-bold">{statistics.totalAdmins}</p>
                  </div>
                </div>
              </CardContent>
            </Card>

            <Card>
              <CardContent className="pt-6">
                <div className="flex items-center gap-4">
                  <div className="rounded-lg bg-green-100 p-3 dark:bg-green-900/30">
                    <Gamepad2 className="h-6 w-6 text-green-600 dark:text-green-400" />
                  </div>
                  <div>
                    <p className="text-sm text-muted-foreground">{t('dashboard.totalGames')}</p>
                    <p className="text-3xl font-bold">
                      {statistics.totalGames > 0
                        ? statistics.totalGames
                        : t('dashboard.notAvailable')}
                    </p>
                  </div>
                </div>
              </CardContent>
            </Card>

            <Card>
              <CardContent className="pt-6">
                <div className="flex items-center gap-4">
                  <div className="rounded-lg bg-emerald-100 p-3 dark:bg-emerald-900/30">
                    <CheckCircle className="h-6 w-6 text-emerald-600 dark:text-emerald-400" />
                  </div>
                  <div>
                    <p className="text-sm text-muted-foreground">{t('dashboard.systemStatus')}</p>
                    <p className="text-xl font-bold text-green-600 dark:text-green-400">
                      {t('dashboard.healthy')}
                    </p>
                  </div>
                </div>
              </CardContent>
            </Card>
          </div>

          {/* Recent Users */}
          {statistics.recentUsers.length > 0 && (
            <Card>
              <CardHeader>
                <CardTitle>{t('dashboard.recentUsers')}</CardTitle>
                <CardDescription>{t('dashboard.recentUsersDescription')}</CardDescription>
              </CardHeader>
              <CardContent>
                <div className="space-y-4">
                  {statistics.recentUsers.map((user) => (
                    <div
                      key={user.id}
                      className="flex items-center justify-between rounded-lg border p-4"
                    >
                      <div className="flex items-center gap-4">
                        <div className="flex h-10 w-10 items-center justify-center rounded-full bg-muted">
                          <span className="text-sm font-medium">
                            {user.username.charAt(0).toUpperCase()}
                          </span>
                        </div>
                        <div>
                          <div className="flex items-center gap-2">
                            <span className="font-medium">{user.username}</span>
                            {user.isAdmin && (
                              <Badge className="bg-purple-100 text-purple-800 dark:bg-purple-900/30 dark:text-purple-300">
                                {t('role.admin')}
                              </Badge>
                            )}
                            {!user.isActive && (
                              <Badge variant="destructive">{t('role.inactive')}</Badge>
                            )}
                          </div>
                          <p className="text-sm text-muted-foreground">
                            {t('createdAt', { date: formatDateTime(user.createdAt) })}
                          </p>
                        </div>
                      </div>
                      <Button variant="outline" size="sm" asChild>
                        <Link to="/admin/users/$id" params={{ id: user.id }}>
                          {t('view')}
                        </Link>
                      </Button>
                    </div>
                  ))}
                </div>
                <div className="mt-4">
                  <Button variant="outline" className="w-full" asChild>
                    <Link to="/admin/users">{t('dashboard.viewAllUsers')}</Link>
                  </Button>
                </div>
              </CardContent>
            </Card>
          )}

          {/* Quick Actions */}
          <Card>
            <CardHeader>
              <CardTitle>{t('dashboard.quickActions')}</CardTitle>
              <CardDescription>{t('dashboard.quickActionsDescription')}</CardDescription>
            </CardHeader>
            <CardContent>
              <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-4">
                <Button asChild>
                  <Link to="/admin/users/new">
                    <UserPlus className="mr-2 h-4 w-4" />
                    {t('createUser')}
                  </Link>
                </Button>
                <Button variant="outline" asChild>
                  <Link to="/admin/users">
                    <Users className="mr-2 h-4 w-4" />
                    {t('dashboard.manageUsers')}
                  </Link>
                </Button>
              </div>
            </CardContent>
          </Card>
        </>
      )}
    </div>
  );
}
