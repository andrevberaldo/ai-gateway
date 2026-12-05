import { useEffect, useRef, useState } from "react";

const THRESHOLD = 72;
const MAX = 110;
// Areas with their own touch gestures, where a pull must not refresh the page.
const IGNORE = ".react-flow, .MuiModal-root, .MuiDrawer-root, [role=dialog]";

/**
 * Pull down at the top of the page to refresh (phones). Returns how far the
 * user has pulled (0 to MAX px) and whether a refresh is running.
 */
export function usePullToRefresh(onRefresh: () => Promise<unknown>, enabled: boolean) {
  const [pull, setPull] = useState(0);
  const [refreshing, setRefreshing] = useState(false);
  const start = useRef<number | null>(null);
  const pullRef = useRef(0);
  const busy = useRef(false);

  useEffect(() => {
    if (!enabled) return;
    const onStart = (e: TouchEvent) => {
      const target = e.target as Element | null;
      if (busy.current || window.scrollY > 0 || e.touches.length !== 1 || target?.closest(IGNORE)) return;
      start.current = e.touches[0].clientY;
    };
    const onMove = (e: TouchEvent) => {
      if (start.current === null) return;
      const dy = e.touches[0].clientY - start.current;
      if (dy <= 0 || window.scrollY > 0) {
        pullRef.current = 0;
        setPull(0);
        return;
      }
      // Resistance: the indicator moves slower than the finger.
      pullRef.current = Math.min(MAX, dy * 0.5);
      setPull(pullRef.current);
    };
    const onEnd = () => {
      if (start.current === null) return;
      start.current = null;
      const trigger = pullRef.current >= THRESHOLD * 0.75;
      pullRef.current = 0;
      setPull(0);
      if (!trigger) return;
      busy.current = true;
      setRefreshing(true);
      void onRefresh().finally(() => {
        busy.current = false;
        setRefreshing(false);
      });
    };
    window.addEventListener("touchstart", onStart, { passive: true });
    window.addEventListener("touchmove", onMove, { passive: true });
    window.addEventListener("touchend", onEnd);
    window.addEventListener("touchcancel", onEnd);
    return () => {
      window.removeEventListener("touchstart", onStart);
      window.removeEventListener("touchmove", onMove);
      window.removeEventListener("touchend", onEnd);
      window.removeEventListener("touchcancel", onEnd);
    };
  }, [enabled, onRefresh]);

  return { pull, refreshing, ready: pull >= THRESHOLD * 0.75 };
}
