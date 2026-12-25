import { createContext, useContext } from 'react';

/** Opens the Command menu. */
export const OpenCommandMenuContext = createContext<() => void>(() => {});

export function useOpenCommandMenu(): () => void {
  return useContext(OpenCommandMenuContext);
}
