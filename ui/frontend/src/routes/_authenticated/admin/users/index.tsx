import { useState, useEffect, useMemo } from 'react';
import { createFileRoute, Link, useNavigate } from '@tanstack/react-router';
import { useAuth } from '@/providers';
import { Card, CardContent, CardHeader, CardTitle, CardDescription } from '@/components/ui/card';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Badge } from '@/components/ui/badge';
import { Skeleton } from '@/components/ui/skeleton';
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select';
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table';
import { Alert, AlertDescription } from '@/components/ui/alert';
import { toast } from 'sonner';
import { Search, UserPlus, Users, AlertCircle, Loader2 } from 'lucide-react';
import * as adminApi from '@/api/admin';
import type { AdminUser } from '@/types';
import { useDateFormat, useMediaQuery } from '@/hooks';
import { errorText } from '@/api/error-text';
import { useTranslation } from 'react-i18next';
import { i18n } from '@/i18n';

export const Route = createFileRoute('/_authenticated/admin/users/')({
  head: () => ({ meta: [{ title: i18n.t('users.pageTitle', { ns: 'admin' }) }] }),
  component: AdminUsersPage,
});

type StatusFilter = 'all' | 'active' | 'inactive' | 'admin';

function UserStatusBadges({ user }: { user: AdminUser }) {
  const { t } = useTranslation('admin');
  return (
    <div className="flex flex-wrap gap-1">
      {user.isAdmin && (
        <Badge className="bg-purple-100 text-purple-800 hover:bg-purple-200 dark:bg-purple-900/30 dark:text-purple-300 dark:hover:bg-purple-900/50">
          {t('role.admin')}
        </Badge>
      )}
      {!user.isActive ? (
        <Badge variant="destructive">{t('role.inactive')}</Badge>
      ) : !user.isAdmin ? (
        <Badge className="bg-green-100 text-green-800 hover:bg-green-200 dark:bg-green-900/30 dark:text-green-300 dark:hover:bg-green-900/50">
          {t('role.user')}
        </Badge>
      ) : null}
    </div>
  );
}

function UsersTableSkeleton() {
  return (
    <div className="space-y-4">
      <div className="flex gap-4">
        <Skeleton className="h-10 w-64" />
        <Skeleton className="h-10 w-40" />
      </div>
      <Card>
        <CardContent className="pt-6">
          <div className="space-y-4">
            {[1, 2, 3, 4, 5].map((i) => (
              <div key={i} className="flex items-center space-x-4">
                <Skeleton className="h-10 w-10 rounded-full" />
                <div className="space-y-2 flex-1">
                  <Skeleton className="h-4 w-32" />
                  <Skeleton className="h-3 w-24" />
                </div>
                <Skeleton className="h-6 w-16" />
                <Skeleton className="h-4 w-32" />
              </div>
            ))}
          </div>
        </CardContent>
      </Card>
    </div>
  );
}

function AdminUsersPage() {
  const { t } = useTranslation('admin');
  const { formatDateTime } = useDateFormat();
  const navigate = useNavigate();
  const { user: currentUser } = useAuth();
  // Switch between card and table layouts in JS (single tree) rather than
  // mounting both and toggling with CSS — matches the `sm` (640px) breakpoint.
  const isMobile = useMediaQuery('(max-width: 639px)');
  const [users, setUsers] = useState<AdminUser[]>([]);
  const [isLoading, setIsLoading] = useState(true);
  const [error, setError] = useState<unknown>(null);
  const [searchQuery, setSearchQuery] = useState('');
  const [statusFilter, setStatusFilter] = useState<StatusFilter>('all');
  const [togglingUserId, setTogglingUserId] = useState<string | null>(null);

  // Check admin access
  useEffect(() => {
    if (currentUser && !currentUser.isAdmin) {
      navigate({ to: '/dashboard', replace: true });
    }
  }, [currentUser, navigate]);

  // Fetch users
  useEffect(() => {
    const fetchUsers = async () => {
      try {
        setIsLoading(true);
        setError(null);
        const fetchedUsers = await adminApi.getUsers();
        setUsers(fetchedUsers);
      } catch (err) {
        setError(err);
      } finally {
        setIsLoading(false);
      }
    };

    if (currentUser?.isAdmin) {
      fetchUsers();
    }
  }, [currentUser]);

  // Filter users
  const filteredUsers = useMemo(() => {
    return users.filter((user) => {
      const matchesSearch = user.username.toLowerCase().includes(searchQuery.toLowerCase());

      switch (statusFilter) {
        case 'active':
          return matchesSearch && user.isActive;
        case 'inactive':
          return matchesSearch && !user.isActive;
        case 'admin':
          return matchesSearch && user.isAdmin;
        default:
          return matchesSearch;
      }
    });
  }, [users, searchQuery, statusFilter]);

  // Toggle user status
  const handleToggleUserStatus = async (user: AdminUser) => {
    // Prevent self-deactivation
    if (user.id === currentUser?.id) {
      toast.error(t('cannotDeactivateSelf'));
      return;
    }

    try {
      setTogglingUserId(user.id);
      const updatedUser = await adminApi.updateUser(user.id, { is_active: !user.isActive });
      setUsers((prev) => prev.map((u) => (u.id === user.id ? updatedUser : u)));
      toast.success(updatedUser.isActive ? t('users.activated') : t('users.deactivated'));
    } catch (err) {
      const errorMessage = errorText(err, t('users.toggleFailed'));
      toast.error(errorMessage);
    } finally {
      setTogglingUserId(null);
    }
  };

  const clearFilters = () => {
    setSearchQuery('');
    setStatusFilter('all');
  };

  // Show loading state
  if (!currentUser?.isAdmin) {
    return null;
  }

  if (isLoading) {
    return (
      <div className="space-y-6">
        <div className="flex items-center justify-between">
          <div>
            <Skeleton className="h-8 w-48 mb-2" />
            <Skeleton className="h-4 w-96" />
          </div>
          <Skeleton className="h-10 w-32" />
        </div>
        <UsersTableSkeleton />
      </div>
    );
  }

  return (
    <div className="space-y-6">
      {/* Header */}
      <div className="flex items-center justify-between">
        <div>
          <h1 className="text-2xl font-bold flex items-center gap-2">
            <Users className="h-6 w-6" />
            {t('userManagement')}
          </h1>
          <p className="text-muted-foreground">{t('users.subtitle')}</p>
        </div>
        <Button asChild>
          <Link to="/admin/users/new">
            <UserPlus className="mr-2 h-4 w-4" />
            {t('createUser')}
          </Link>
        </Button>
      </div>

      {/* Error Alert */}
      {error != null && (
        <Alert variant="destructive">
          <AlertCircle className="h-4 w-4" />
          <AlertDescription className="flex items-center justify-between">
            <span>{errorText(error, t('users.loadFailed'))}</span>
            <Button variant="outline" size="sm" onClick={() => setError(null)}>
              {t('dismiss')}
            </Button>
          </AlertDescription>
        </Alert>
      )}

      {/* Search and Filters */}
      <Card>
        <CardContent className="pt-6">
          <div className="flex flex-col sm:flex-row gap-4">
            <div className="relative flex-1">
              <Search className="absolute left-3 top-1/2 -translate-y-1/2 h-4 w-4 text-muted-foreground" />
              <Input
                placeholder={t('users.searchPlaceholder')}
                value={searchQuery}
                onChange={(e) => setSearchQuery(e.target.value)}
                className="pl-9"
              />
            </div>
            <Select value={statusFilter} onValueChange={(v) => setStatusFilter(v as StatusFilter)}>
              <SelectTrigger className="w-full sm:w-48">
                <SelectValue placeholder={t('users.filterPlaceholder')} />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value="all">{t('users.filter.all')}</SelectItem>
                <SelectItem value="active">{t('users.filter.active')}</SelectItem>
                <SelectItem value="inactive">{t('users.filter.inactive')}</SelectItem>
                <SelectItem value="admin">{t('users.filter.admin')}</SelectItem>
              </SelectContent>
            </Select>
            <div className="flex items-center text-sm text-muted-foreground">
              {t('users.showing', { shown: filteredUsers.length, total: users.length })}
            </div>
          </div>
        </CardContent>
      </Card>

      {/* Users Table */}
      <Card>
        <CardHeader>
          <CardTitle>{t('users.listTitle', { count: filteredUsers.length })}</CardTitle>
          <CardDescription>{t('users.listDescription')}</CardDescription>
        </CardHeader>
        <CardContent>
          {filteredUsers.length === 0 ? (
            <div className="text-center py-12">
              <p className="text-muted-foreground">
                {searchQuery || statusFilter !== 'all' ? t('users.noMatches') : t('users.noUsers')}
              </p>
              {(searchQuery || statusFilter !== 'all') && (
                <Button variant="link" onClick={clearFilters} className="mt-2">
                  {t('users.clearFilters')}
                </Button>
              )}
            </div>
          ) : isMobile ? (
            /* Mobile Card View */
            <div className="space-y-4">
              {filteredUsers.map((user) => (
                <div key={user.id} className="bg-muted/50 rounded-lg p-4">
                  <div className="flex items-center justify-between">
                    <div className="flex items-center gap-3">
                      <div className="h-10 w-10 rounded-full bg-muted flex items-center justify-center">
                        <span className="text-sm font-medium">
                          {user.username.charAt(0).toUpperCase()}
                        </span>
                      </div>
                      <div>
                        <p className="font-medium">{user.username}</p>
                        <UserStatusBadges user={user} />
                      </div>
                    </div>
                    <Button variant="link" asChild>
                      <Link to="/admin/users/$id" params={{ id: user.id }}>
                        {t('view')}
                      </Link>
                    </Button>
                  </div>
                  <p className="text-xs text-muted-foreground mt-3">
                    {t('createdAt', { date: formatDateTime(user.createdAt) })}
                  </p>
                </div>
              ))}
            </div>
          ) : (
            /* Desktop Table View */
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>{t('users.columns.user')}</TableHead>
                  <TableHead>{t('users.columns.status')}</TableHead>
                  <TableHead>{t('users.columns.created')}</TableHead>
                  <TableHead>{t('users.columns.lastUpdated')}</TableHead>
                  <TableHead className="text-right">{t('users.columns.actions')}</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {filteredUsers.map((user) => (
                  <TableRow key={user.id}>
                    <TableCell>
                      <div className="flex items-center gap-3">
                        <div className="h-10 w-10 rounded-full bg-muted flex items-center justify-center">
                          <span className="text-sm font-medium">
                            {user.username.charAt(0).toUpperCase()}
                          </span>
                        </div>
                        <div>
                          <p className="font-medium">{user.username}</p>
                          <p className="text-xs text-muted-foreground">
                            {t('users.shortId', { id: user.id.substring(0, 8) })}
                          </p>
                        </div>
                      </div>
                    </TableCell>
                    <TableCell>
                      <UserStatusBadges user={user} />
                    </TableCell>
                    <TableCell className="text-sm text-muted-foreground">
                      {formatDateTime(user.createdAt)}
                    </TableCell>
                    <TableCell className="text-sm text-muted-foreground">
                      {formatDateTime(user.updatedAt)}
                    </TableCell>
                    <TableCell className="text-right">
                      <div className="flex justify-end gap-2">
                        <Button variant="link" size="sm" asChild>
                          <Link to="/admin/users/$id" params={{ id: user.id }}>
                            {t('view')}
                          </Link>
                        </Button>
                        <Button
                          variant="ghost"
                          size="sm"
                          onClick={() => handleToggleUserStatus(user)}
                          disabled={togglingUserId === user.id || user.id === currentUser?.id}
                        >
                          {togglingUserId === user.id ? (
                            <Loader2 className="h-4 w-4 animate-spin" />
                          ) : user.isActive ? (
                            t('users.deactivate')
                          ) : (
                            t('users.activate')
                          )}
                        </Button>
                      </div>
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          )}
        </CardContent>
      </Card>
    </div>
  );
}
