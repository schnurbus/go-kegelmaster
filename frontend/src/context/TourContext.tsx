import type { ReactNode } from "react";
import { createContext, useCallback, useContext, useMemo, useRef, useState } from "react";
import { useNavigate } from "react-router-dom";

type TourContextValue = {
  /** Zählt manuelle Starts hoch, damit ein schon geöffnetes Dashboard den Start bemerkt. */
  manualRequest: number;
  /** „Rundgang erneut starten“: öffnet das Dashboard und startet den Rundgang, unabhängig vom Merker. */
  restartTour: () => void;
  /**
   * Liefert true, wenn ein manueller Start ansteht, und verbraucht ihn.
   * Das Dashboard fragt das beim Einhängen ab: Kommt der Neustart von einer
   * anderen Seite, ist der Zähler beim Einhängen schon erhöht.
   */
  takeManualRequest: () => boolean;
};

const TourContext = createContext<TourContextValue | undefined>(undefined);

export function TourProvider({ children }: { children: ReactNode }) {
  const navigate = useNavigate();
  const [manualRequest, setManualRequest] = useState(0);
  const pendingRef = useRef(false);

  const restartTour = useCallback(() => {
    pendingRef.current = true;
    navigate("/app");
    setManualRequest((n) => n + 1);
  }, [navigate]);

  const takeManualRequest = useCallback(() => {
    const pending = pendingRef.current;
    pendingRef.current = false;
    return pending;
  }, []);

  const value = useMemo(
    () => ({ manualRequest, restartTour, takeManualRequest }),
    [manualRequest, restartTour, takeManualRequest],
  );
  return <TourContext.Provider value={value}>{children}</TourContext.Provider>;
}

export function useTour() {
  const ctx = useContext(TourContext);
  if (!ctx) {
    throw new Error("useTour must be used within TourProvider");
  }
  return ctx;
}
