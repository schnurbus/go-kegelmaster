import { useState } from "react";

/**
 * Runs update while rendering, on the first render and whenever a dep changed.
 *
 * For adjusting the component's own state to new props or context values, e.g.
 * resetting a form when its dialog opens. Unlike an effect, React re-renders
 * before painting, so the outdated state is never visible. update may only set
 * state of the calling component; fetching and other side effects belong in an
 * effect. See https://react.dev/reference/react/useState#storing-information-from-previous-renders
 */
export function useOnChange(deps: readonly unknown[], update: () => void) {
  const [prev, setPrev] = useState<readonly unknown[] | null>(null);
  if (prev === null || deps.some((dep, i) => !Object.is(dep, prev[i]))) {
    setPrev(deps);
    update();
  }
}
