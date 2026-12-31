import { useEffect } from "react";

/**
 * Loads data on mount and whenever load changes; null loads nothing. load must
 * be stable (useCallback) and may set state only after its first await: a
 * loading flag belongs in useOnChange, so it is visible from the first render.
 *
 * react-hooks/set-state-in-effect also reports async functions that set state
 * after an await. Keeping the effect here avoids that false alarm per page.
 */
export function useLoad(load: (() => Promise<void>) | null) {
  useEffect(() => {
    void load?.();
  }, [load]);
}
