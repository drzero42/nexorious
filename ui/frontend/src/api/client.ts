import { config } from '@/lib/env';

/**
 * A failed API call. `message` is the server's English message; `code` and
 * `params` are there when the server sent a coded error (internal/apierror),
 * for `errorText` to look up in the `errors` catalog.
 */
export class ApiErrorException extends Error {
  constructor(
    public override message: string,
    public status: number,
    public details?: unknown,
    public code?: string,
    public params?: Record<string, unknown>,
  ) {
    super(message);
    this.name = 'ApiErrorException';
  }
}

export interface ApiCallOptions extends RequestInit {
  params?: Record<string, string | number | boolean | undefined>;
}

function buildUrl(
  path: string,
  params?: Record<string, string | number | boolean | undefined>,
): string {
  const baseUrl = `${config.apiUrl}${path.startsWith('/') ? path : `/${path}`}`;
  if (!params) return baseUrl;
  const searchParams = new URLSearchParams();
  Object.entries(params).forEach(([key, value]) => {
    if (value !== undefined) {
      searchParams.append(key, String(value));
    }
  });
  const queryString = searchParams.toString();
  return queryString ? `${baseUrl}?${queryString}` : baseUrl;
}

// Maps a backend app_state (see internal/migrate AppState.String) to the page a
// running SPA must hard-navigate to. Document loads are redirected server-side
// via 302, but an already-loaded tab never issues a document request, so the
// gates return a 503 with this app_state instead and the client navigates here.
const APP_STATE_REDIRECTS: Record<string, string> = {
  db_unavailable: '/db-error',
  restore_failed: '/db-error',
  db_version_unsupported: '/db-error',
  needs_migration: '/migrate',
  migrating: '/migrate',
  migration_failed: '/migrate',
  needs_setup: '/setup',
};

// If the response is an app-state 503 (issue #771), hard-navigate the tab to the
// matching page so it self-heals instead of trying to JSON.parse an HTML page.
// Clones the response so the body remains readable for downstream error handling.
async function maybeRedirectForAppState(response: Response): Promise<void> {
  if (response.status !== 503) return;
  let appState: string | undefined;
  try {
    const data = (await response.clone().json()) as { app_state?: unknown };
    if (typeof data?.app_state === 'string') appState = data.app_state;
  } catch {
    return;
  }
  if (!appState) return;
  const target = APP_STATE_REDIRECTS[appState];
  if (target && window.location.pathname !== target) {
    window.location.assign(target);
  }
}

async function handleApiError(response: Response): Promise<never> {
  let errorDetails: unknown;
  let errorMessage = `HTTP ${response.status}: ${response.statusText}`;
  let code: string | undefined;
  let params: Record<string, unknown> | undefined;
  try {
    errorDetails = await response.json();
    if (typeof errorDetails === 'object' && errorDetails !== null) {
      const details = errorDetails as Record<string, unknown>;
      if (typeof details.detail === 'string') errorMessage = details.detail;
      else if (typeof details.error === 'string') errorMessage = details.error;
      else if (typeof details.message === 'string') errorMessage = details.message;
      if (typeof details.code === 'string') code = details.code;
      if (typeof details.params === 'object' && details.params !== null) {
        params = details.params as Record<string, unknown>;
      }
    }
  } catch {
    // use default message
  }
  throw new ApiErrorException(errorMessage, response.status, errorDetails, code, params);
}

// Sends the request with the session cookie and, on a non-OK response, sends a
// signed-out tab to the login page, follows an app-state 503, and throws the
// server's error.
async function fetchOrThrow(url: string, init: RequestInit): Promise<Response> {
  const response = await fetch(url, { ...init, credentials: 'include' });
  if (!response.ok) {
    if (response.status === 401 && window.location.pathname !== '/login') {
      window.location.replace('/login');
    }
    await maybeRedirectForAppState(response);
    await handleApiError(response);
  }
  return response;
}

export async function apiCall(path: string, options: ApiCallOptions = {}): Promise<Response> {
  const { params, ...fetchOptions } = options;
  return fetchOrThrow(buildUrl(path, params), {
    ...fetchOptions,
    headers: {
      'Content-Type': 'application/json',
      ...(fetchOptions.headers as Record<string, string>),
    },
  });
}

function readJson<T>(response: Response): Promise<T> {
  if (response.status === 204) return Promise.resolve(undefined as T);
  return response.json();
}

function sendJson(method: 'POST' | 'PUT' | 'PATCH') {
  return <T = unknown>(
    path: string,
    data?: unknown,
    options?: Omit<ApiCallOptions, 'method' | 'body'>,
  ): Promise<T> =>
    apiCall(path, {
      ...options,
      method,
      body: data ? JSON.stringify(data) : undefined,
    }).then((r) => readJson<T>(r));
}

export const api = {
  get: <T = unknown>(path: string, options?: Omit<ApiCallOptions, 'method'>): Promise<T> =>
    apiCall(path, { ...options, method: 'GET' }).then((r) => r.json()),
  post: sendJson('POST'),
  put: sendJson('PUT'),
  patch: sendJson('PATCH'),
  delete: <T = void>(path: string, options?: Omit<ApiCallOptions, 'method'>): Promise<T> =>
    apiCall(path, { ...options, method: 'DELETE' }).then((r) => readJson<T>(r)),
};

export async function apiUploadFile<T>(
  path: string,
  file: File,
  extraFields?: Record<string, string>,
  method: 'POST' | 'PUT' = 'POST',
): Promise<T> {
  const formData = new FormData();
  formData.append('file', file);
  if (extraFields) {
    for (const [key, value] of Object.entries(extraFields)) {
      formData.append(key, value);
    }
  }
  const response = await fetchOrThrow(buildUrl(path), { method, body: formData });
  return response.json();
}

export async function apiDownloadFile(path: string): Promise<{ blob: Blob; filename: string }> {
  const response = await fetchOrThrow(buildUrl(path), { method: 'GET' });
  const contentDisposition = response.headers.get('Content-Disposition');
  let filename = 'download';
  if (contentDisposition) {
    const filenameMatch = contentDisposition.match(/filename="?([^";\n]+)"?/);
    if (filenameMatch) filename = filenameMatch[1];
  }
  const blob = await response.blob();
  return { blob, filename };
}
