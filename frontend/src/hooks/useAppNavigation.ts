import { useState, useEffect, useCallback } from "react";
import { useLocation, useNavigate } from "react-router-dom";
import * as minecraft from "bindings/github.com/liteldev/LeviLauncher/internal/app/minecraft";
import { ROUTES } from "@/constants/routes";

type NavLockListener = (locked: boolean) => void;

const navLockReasons = new Set<string>();
const navLockListeners = new Set<NavLockListener>();

// Navigation also locks for prompts and onboarding. Only operations that
// write data should keep the native close button from quitting the app.
const criticalOperations = new Set([
  "install-flow",
  "instance-upgrade",
  "launcher-update",
  "resource-import",
  "content-import",
]);

let activePackageTasks = 0;
export const hasActivePackageTasks = () => activePackageTasks > 0;
let lastBlocked: boolean | undefined;
let closeSync = Promise.resolve();
const syncCloseGuard = () => {
  const blocked =
    activePackageTasks > 0 ||
    [...navLockReasons].some((key) => criticalOperations.has(key));
  if (blocked === lastBlocked) return;
  lastBlocked = blocked;
  // Wails dispatches calls concurrently. A late lock must never overtake
  // its release, including during route changes and StrictMode remounts.
  closeSync = closeSync
    .then(() => minecraft.SetCloseBlocked(blocked))
    .catch((error) => {
      lastBlocked = undefined;
      console.warn("Failed to sync the window close guard", error);
    });
};

// Console sessions can overlap. Background tasks need close protection
// without disabling navigation or relying on the visible session's state.
export const beginPackageTask = () => {
  activePackageTasks++;
  syncCloseGuard();
  return () => {
    activePackageTasks--;
    syncCloseGuard();
  };
};

const emitNavLockChange = () => {
  syncCloseGuard();
  const locked = navLockReasons.size > 0;
  navLockListeners.forEach((listener) => {
    try {
      listener(locked);
    } catch {}
  });
};

export const getNavLockState = (): boolean => navLockReasons.size > 0;

export const subscribeNavLock = (listener: NavLockListener) => {
  navLockListeners.add(listener);
  return () => {
    navLockListeners.delete(listener);
  };
};

export const setNavLockReason = (reason: string, locked: boolean) => {
  const key = String(reason || "app").trim() || "app";
  const hadKey = navLockReasons.has(key);
  if (locked) {
    if (hadKey) return;
    navLockReasons.add(key);
    emitNavLockChange();
    return;
  }
  if (!hadKey) return;
  navLockReasons.delete(key);
  emitNavLockChange();
};

export const setAppNavLock = (locked: boolean) => {
  setNavLockReason("app", locked);
};

export const useAppNavigation = () => {
  const location = useLocation();
  const navigate = useNavigate();

  const [isBeta, setIsBeta] = useState(false);
  const [navLocked, setNavLockedState] = useState<boolean>(() =>
    getNavLockState(),
  );

  const isUpdatingMode = (() => {
    const p = String(location?.pathname || "");
    if (p === ROUTES.updating) return true;
    const h =
      typeof window !== "undefined" ? String(window.location.hash || "") : "";
    return h.startsWith(`#${ROUTES.updating}`);
  })();

  const isOnboardingMode = (() => {
    const p = String(location?.pathname || "");
    if (p === ROUTES.onboarding) return true;
    const h =
      typeof window !== "undefined" ? String(window.location.hash || "") : "";
    return h.startsWith(`#${ROUTES.onboarding}`);
  })();

  const tryNavigate = useCallback(
    (path: string | number) => {
      if (navLocked || isUpdatingMode || isOnboardingMode) return;
      if (
        location.pathname === ROUTES.settings ||
        location.pathname === ROUTES.instanceSettings
      ) {
        try {
          window.dispatchEvent(
            new CustomEvent("ll-try-nav", { detail: { path } }),
          );
          return;
        } catch {}
      }
      navigate(path as any);
    },
    [navLocked, isUpdatingMode, isOnboardingMode, location.pathname, navigate],
  );

  useEffect(() => {
    syncCloseGuard();
    setNavLockedState(getNavLockState());
    return subscribeNavLock(setNavLockedState);
  }, []);

  useEffect(() => {
    setNavLockReason("updating-route", isUpdatingMode);
    return () => {
      if (isUpdatingMode) {
        setNavLockReason("updating-route", false);
      }
    };
  }, [isUpdatingMode]);

  useEffect(() => {
    setNavLockReason("onboarding-route", isOnboardingMode);
    return () => {
      if (isOnboardingMode) {
        setNavLockReason("onboarding-route", false);
      }
    };
  }, [isOnboardingMode]);

  useEffect(() => {
    if (isUpdatingMode) return;
    if (isOnboardingMode) return;
    try {
      const onboarded = localStorage.getItem("ll.onboarded");
      if (!onboarded) {
        navigate(ROUTES.onboarding, { replace: true });
      }
    } catch {}
  }, [isOnboardingMode, isUpdatingMode, location.pathname, navigate]);

  useEffect(() => {
    try {
      minecraft
        ?.GetIsBeta?.()
        .then((v: boolean) => setIsBeta(!!v))
        .catch(() => {});
    } catch {}
  }, []);

  return {
    navLocked,
    setNavLocked: setAppNavLock,
    isBeta,
    isUpdatingMode,
    isOnboardingMode,
    tryNavigate,
    navigate,
  };
};
