import { useState, useEffect, useCallback, useRef } from "react";
import * as minecraft from "bindings/github.com/liteldev/LeviLauncher/internal/app/minecraft";
import { setNavLockReason } from "@/hooks/useAppNavigation";
import {
  hasAnalyticsChoiceMade,
  persistAnalyticsChoice,
} from "@/utils/analyticsConsent";
import { useStartupInteractive } from "@/utils/startupState";
import { useAppUpdate } from "@/utils/AppUpdateContext";

interface UseAppModalsOptions {
  isUpdatingMode: boolean;
  isOnboardingMode: boolean;
}

export const useAppModals = ({
  isUpdatingMode,
  isOnboardingMode,
}: UseAppModalsOptions) => {
  const startupInteractive = useStartupInteractive();
  const { checkUpdate: checkAppUpdate, changelogModalOpen } = useAppUpdate();
  const previousOnboardingModeRef = useRef<boolean>(isOnboardingMode);
  const startupFlowArmedRef = useRef<boolean>(true);
  const [termsOpen, setTermsOpen] = useState<boolean>(false);
  const [termsCountdown, setTermsCountdown] = useState<number>(0);
  const [analyticsPromptOpen, setAnalyticsPromptOpen] = useState<boolean>(false);
  const [startupChecksComplete, setStartupChecksComplete] = useState(false);
  const [sponsorLaunchCount, setSponsorLaunchCount] = useState(0);
  const sponsorCheckedRef = useRef(false);

  // Silent startup update check: lights up the bottom-left update badge without
  // popping up a blocking modal.
  const checkUpdate = useCallback(() => {
    void checkAppUpdate({ manual: false })
      .catch(() => {})
      .finally(() => setStartupChecksComplete(true));
  }, [checkAppUpdate]);

  const runPostTermsFlow = useCallback(() => {
    try {
      const onboarded = localStorage.getItem("ll.onboarded");
      if (!onboarded) {
        return;
      }
      if (!hasAnalyticsChoiceMade()) {
        setAnalyticsPromptOpen(true);
        return;
      }
      checkUpdate();
    } catch {}
  }, [checkUpdate]);

  const acceptTerms = useCallback(() => {
    try {
      localStorage.setItem("ll.termsAccepted", "1");
    } catch {}
    setTermsOpen(false);
    runPostTermsFlow();
  }, [runPostTermsFlow]);

  const applyAnalyticsChoice = useCallback(
    (enabled: boolean) => {
      persistAnalyticsChoice(enabled);
      setAnalyticsPromptOpen(false);
      checkUpdate();
    },
    [checkUpdate],
  );

  const acceptAnalytics = useCallback(() => {
    applyAnalyticsChoice(true);
  }, [applyAnalyticsChoice]);

  const declineAnalytics = useCallback(() => {
    applyAnalyticsChoice(false);
  }, [applyAnalyticsChoice]);

  const runStartupModalFlow = useCallback(() => {
    if (!startupFlowArmedRef.current) {
      return;
    }

    startupFlowArmedRef.current = false;

    try {
      const accepted = localStorage.getItem("ll.termsAccepted");
      if (!accepted) {
        setTermsOpen(true);
        return;
      }
      runPostTermsFlow();
    } catch {}
  }, [runPostTermsFlow]);

  useEffect(() => {
    if (!startupInteractive) return;
    if (isUpdatingMode) return;
    if (isOnboardingMode) return;
    runStartupModalFlow();
  }, [
    startupInteractive,
    isUpdatingMode,
    isOnboardingMode,
    runStartupModalFlow,
  ]);

  useEffect(() => {
    const wasOnboardingMode = previousOnboardingModeRef.current;
    previousOnboardingModeRef.current = isOnboardingMode;

    if (!wasOnboardingMode || isOnboardingMode) return;
    if (!startupInteractive) return;
    if (isUpdatingMode) return;
    runStartupModalFlow();
  }, [
    isOnboardingMode,
    isUpdatingMode,
    runStartupModalFlow,
    startupInteractive,
  ]);

  useEffect(() => {
    if (
      !startupInteractive ||
      !startupChecksComplete ||
      isUpdatingMode ||
      isOnboardingMode ||
      termsOpen ||
      analyticsPromptOpen ||
      changelogModalOpen ||
      sponsorCheckedRef.current
    ) {
      return;
    }

    sponsorCheckedRef.current = true;
    minecraft.TakeSponsorPrompt()
      .then((count) => {
        if (Number.isSafeInteger(count) && count > 0) {
          setSponsorLaunchCount(count);
        }
      })
      .catch(() => {});
  }, [
    startupInteractive,
    startupChecksComplete,
    isUpdatingMode,
    isOnboardingMode,
    termsOpen,
    analyticsPromptOpen,
    changelogModalOpen,
  ]);

  const dismissSponsor = useCallback(() => setSponsorLaunchCount(0), []);

  useEffect(() => {
    const modalLocked =
      termsOpen ||
      analyticsPromptOpen ||
      changelogModalOpen ||
      sponsorLaunchCount > 0;
    setNavLockReason("app-modal", modalLocked);
    return () => {
      if (modalLocked) {
        setNavLockReason("app-modal", false);
      }
    };
  }, [termsOpen, analyticsPromptOpen, changelogModalOpen, sponsorLaunchCount]);

  useEffect(() => {
    if (!termsOpen) return;
    setTermsCountdown(10);
    const iv = setInterval(() => {
      setTermsCountdown((v) => (v > 0 ? v - 1 : 0));
    }, 1000);
    return () => clearInterval(iv);
  }, [termsOpen]);

  useEffect(() => {
    try {
      if (changelogModalOpen) {
        document.body.style.overflow = "hidden";
        document.documentElement.style.overflow = "hidden";
        const root = document.getElementById("root");
        if (root) (root as HTMLElement).style.overflow = "hidden";
      } else {
        document.body.style.overflow = "";
        document.documentElement.style.overflow = "";
        const root = document.getElementById("root");
        if (root) (root as HTMLElement).style.overflow = "";
      }
    } catch {}
    return () => {
      try {
        document.body.style.overflow = "";
        document.documentElement.style.overflow = "";
        const root = document.getElementById("root");
        if (root) (root as HTMLElement).style.overflow = "";
      } catch {}
    };
  }, [changelogModalOpen]);

  return {
    termsOpen,
    termsCountdown,
    acceptTerms,
    analyticsPromptOpen,
    acceptAnalytics,
    declineAnalytics,
    sponsorLaunchCount,
    dismissSponsor,
  };
};
