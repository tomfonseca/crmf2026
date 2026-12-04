import { useEffect, useState } from "react";

// React Query owns cancellation/deduplication. Visibility is reversible: hiding
// a tab must pause timers, not permanently disable the screen.
export function useDevicePolling(active = true) {
  const [visible, setVisible] = useState(
    () => document.visibilityState !== "hidden",
  );
  useEffect(() => {
    const change = () => setVisible(document.visibilityState !== "hidden");
    document.addEventListener("visibilitychange", change);
    return () => document.removeEventListener("visibilitychange", change);
  }, []);
  return active && visible ? 15000 : false;
}
