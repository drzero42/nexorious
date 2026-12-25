import { createFileRoute, useNavigate } from '@tanstack/react-router';
import { useState, useEffect } from 'react';
import { useTranslation } from 'react-i18next';
import { useAuth } from '@/providers';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardDescription, CardHeader } from '@/components/ui/card';
import { Input } from '@/components/ui/input';
import { PasswordInput } from '@/components/ui/password-input';
import { Label } from '@/components/ui/label';
import { Alert, AlertDescription } from '@/components/ui/alert';
import { ApiErrorException } from '@/api/client';
import { i18n } from '@/i18n';

export const Route = createFileRoute('/_public/login')({
  head: () => ({ meta: [{ title: i18n.t('login.pageTitle', { ns: 'shell' }) }] }),
  component: LoginPage,
});

function LoginPage() {
  const { t } = useTranslation('shell');
  const navigate = useNavigate();
  const { login, loginWithCode, isAuthenticated, isLoading, error, clearError } = useAuth();
  const [username, setUsername] = useState('');
  const [password, setPassword] = useState('');
  // Set once the password was right and the code is still to come.
  const [pendingToken, setPendingToken] = useState<string | null>(null);
  const [code, setCode] = useState('');
  const [isSubmitting, setIsSubmitting] = useState(false);

  // Redirect if already authenticated
  useEffect(() => {
    if (isAuthenticated && !isLoading) {
      navigate({ to: '/games', replace: true });
    }
  }, [isAuthenticated, isLoading, navigate]);

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    clearError();
    setIsSubmitting(true);

    try {
      const pending = await login(username, password);
      if (pending) {
        setPendingToken(pending);
        setPassword('');
      } else {
        navigate({ to: '/games' });
      }
    } catch {
      // Error is handled by auth provider
    } finally {
      setIsSubmitting(false);
    }
  };

  const handleCodeSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!pendingToken) return;
    clearError();
    setIsSubmitting(true);

    try {
      await loginWithCode(pendingToken, code);
      navigate({ to: '/games' });
    } catch (err) {
      // Error is handled by auth provider
      if (err instanceof ApiErrorException && err.code === 'pending_login_expired') {
        setPendingToken(null);
      }
    } finally {
      setCode('');
      setIsSubmitting(false);
    }
  };

  const backToPassword = () => {
    clearError();
    setPendingToken(null);
    setCode('');
  };

  // Show loading state while checking authentication
  if (isLoading) {
    return (
      <Card className="w-full max-w-sm">
        <CardContent className="flex items-center justify-center p-6">
          <div className="text-muted-foreground">{t('loading', { ns: 'common' })}</div>
        </CardContent>
      </Card>
    );
  }

  // Don't render the form if already authenticated (redirect is happening)
  if (isAuthenticated) {
    return null;
  }

  return (
    <Card className="w-full max-w-sm">
      <CardHeader className="items-center space-y-2 text-center">
        <img src="/logo.svg" alt="" className="h-14 w-14" />
        <h1 className="text-heading-xl">{t('appName')}</h1>
        <CardDescription>
          {pendingToken ? t('login.codeDescription') : t('login.description')}
        </CardDescription>
      </CardHeader>
      <CardContent>
        {error && (
          <Alert variant="destructive" className="mb-4">
            <AlertDescription>{error}</AlertDescription>
          </Alert>
        )}
        {pendingToken ? (
          <form onSubmit={handleCodeSubmit} className="space-y-4">
            <div className="space-y-2">
              <Label htmlFor="code">{t('login.code')}</Label>
              <Input
                id="code"
                type="text"
                value={code}
                onChange={(e) => setCode(e.target.value)}
                required
                autoComplete="one-time-code"
                autoCapitalize="none"
                spellCheck={false}
                autoFocus
                aria-describedby="code-hint"
                disabled={isSubmitting}
              />
              <p id="code-hint" className="text-caption text-muted-foreground">
                {t('login.codeHint')}
              </p>
            </div>

            <Button type="submit" className="w-full" disabled={isSubmitting || !code.trim()}>
              {isSubmitting ? t('login.submitting') : t('login.submit')}
            </Button>
            <Button type="button" variant="ghost" className="w-full" onClick={backToPassword}>
              {t('login.back')}
            </Button>
          </form>
        ) : (
          <form onSubmit={handleSubmit} className="space-y-4">
            <div className="space-y-2">
              <Label htmlFor="username">{t('login.username')}</Label>
              <Input
                id="username"
                type="text"
                placeholder={t('login.usernamePlaceholder')}
                value={username}
                onChange={(e) => setUsername(e.target.value)}
                required
                autoComplete="username"
                autoFocus
                disabled={isSubmitting}
              />
            </div>

            <div className="space-y-2">
              <Label htmlFor="password">{t('login.password')}</Label>
              <PasswordInput
                id="password"
                placeholder={t('login.passwordPlaceholder')}
                value={password}
                onChange={(e) => setPassword(e.target.value)}
                required
                autoComplete="current-password"
                disabled={isSubmitting}
              />
            </div>

            <Button
              type="submit"
              className="w-full"
              disabled={isSubmitting || !username || !password}
            >
              {isSubmitting ? t('login.submitting') : t('login.submit')}
            </Button>
          </form>
        )}
      </CardContent>
    </Card>
  );
}
