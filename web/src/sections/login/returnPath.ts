const KEY = 'agartha.return-path';

// Only pages of Agartha. Browsers read // and /\ as the start of another host.
const isPage = (path: string) => /^\/(?![/\\])/.test(path) && !/^\/login\b/.test(path);

/**
 * Remembers the page to open after signing in. The tab keeps it while the browser is away at a
 * sign-in service, and unlike an address in a link, others can't choose it.
 */
export function rememberPage(path: string) {
  try {
    if (isPage(path)) sessionStorage.setItem(KEY, path);
  } catch {
    // Without storage, signing in leads to the home page.
  }
}

export function forgetPage() {
  try {
    sessionStorage.removeItem(KEY);
  } catch {
    // Then there is nothing to forget either.
  }
}

/** Returns the page to open after signing in, once. */
export function takePage(): string {
  try {
    const path = sessionStorage.getItem(KEY) ?? '/';
    forgetPage();
    return isPage(path) ? path : '/';
  } catch {
    return '/';
  }
}
