import { AlertTriangle } from 'lucide-react';

interface CredentialsErrorBannerProps {
  title: string;
  description: string;
}

/** Warning re-authorization banner shown when stored credentials are invalid. */
export function CredentialsErrorBanner({ title, description }: CredentialsErrorBannerProps) {
  return (
    <div className="flex items-start gap-3 rounded-lg border border-warning/40 bg-warning-muted p-4">
      <AlertTriangle className="h-5 w-5 shrink-0 text-warning" aria-hidden="true" />
      <div className="min-w-0">
        <p className="font-medium text-warning">{title}</p>
        <p className="text-sm text-foreground">{description}</p>
      </div>
    </div>
  );
}
