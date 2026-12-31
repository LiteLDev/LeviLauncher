import { System } from "@wailsio/runtime";
import { OpenedContentFiles } from "@/hooks/useOpenedContentFiles";
import { Spinner, ToastProvider } from "@heroui/react";

import "./polyfills/wails";
import { Navigate, Route, Routes } from "react-router-dom";
import React, { useEffect, useState, Suspense, lazy } from "react";

import { GlobalNavbar } from "@/components/GlobalNavbar";
import { GameSignInNotice } from "@/components/GameSignInNotice";
import { Sidebar } from "@/components/Sidebar";
import { InstanceManageShell } from "@/components/InstanceSidebar";
import { TopBar } from "@/components/TopBar";
import { NavigationFrame } from "@/components/NavigationFrame";
import { TermsModal } from "@/components/TermsModal";
import { AnalyticsConsentModal } from "@/components/AnalyticsConsentModal";
import { useTranslation } from "react-i18next";
import { VersionStatusProvider } from "@/utils/VersionStatusContext";
import { CurseForgeProvider } from "@/utils/CurseForgeContext";
import { LeviLaminaProvider } from "@/utils/LeviLaminaContext";
import * as minecraft from "bindings/github.com/liteldev/LeviLauncher/internal/app/minecraft";
import { useTheme } from "next-themes";
import { KeybindingProvider, useKeybinding } from "@/utils/KeybindingContext";
import { NavigationHistoryProvider } from "@/utils/NavigationHistoryContext";
import { useThemeManager } from "@/utils/useThemeManager";
import { DownloadsProvider } from "@/utils/DownloadsContext";
import { PackageTaskConsoleProvider } from "@/utils/PackageTaskConsoleContext";
import { DiagnosticsProvider } from "@/utils/DiagnosticsContext";
import { AppUpdateProvider, useAppUpdate } from "@/utils/AppUpdateContext";
import { CurrentVersionProvider } from "@/utils/CurrentVersionContext";
import { CornerActions } from "@/components/CornerActions";
import { CurrentResourcePackagesProvider } from "@/utils/resourcePackages";
import { ModIntelligenceProvider } from "@/utils/ModIntelligenceContext";
import { useLayoutMode } from "@/hooks/useLayoutMode";
import { useAnimations } from "@/hooks/useAnimations";
import { useBackgroundImage } from "@/hooks/useBackgroundImage";
import { useBackgroundAppearance } from "@/hooks/useBackgroundAppearance";
import { BackgroundLayers } from "@/components/BackgroundLayers";
import { BackgroundContext } from "@/utils/BackgroundContext";
import { useDocumentAppearance } from "@/hooks/useDocumentAppearance";
import { useThemeColors } from "@/hooks/useThemeColors";
import { useAppNavigation } from "@/hooks/useAppNavigation";
import { useAppModals } from "@/hooks/useAppModals";
import { useDeepLinks } from "@/hooks/useDeepLinks";
import { useTitleBarDoubleClick } from "@/hooks/useTitleBarDoubleClick";
import { ROUTES } from "@/constants/routes";
import { OverlayBoundary } from "@/components/OverlayBoundary";
import { HooksConfirmModal } from "@/components/HooksConfirmModal";
import { markStartupVisualReady } from "@/utils/startupState";

// Lazy load pages
const LauncherPage = lazy(() =>
  import("@/pages/LauncherPage").then((m) => ({ default: m.LauncherPage })),
);
const DownloadManagerPage = lazy(() =>
  import("@/pages/DownloadManagerPage").then((m) => ({
    default: m.DownloadManagerPage,
  })),
);
const DownloadPage = lazy(() =>
  import("@/pages/DownloadPage").then((m) => ({ default: m.DownloadPage })),
);
const SettingsPage = lazy(() =>
  import("@/pages/SettingsPage").then((m) => ({ default: m.SettingsPage })),
);
const InstanceSelectPage = lazy(() =>
  import("@/pages/InstanceSelectPage").then((m) => ({
    default: m.InstanceSelectPage,
  })),
);
const InstanceSettingsPage = lazy(() => import("@/pages/InstanceSettingsPage"));
const ModsPage = lazy(() => import("@/pages/ModsPage"));
const UpdatingPage = lazy(() => import("@/pages/UpdatingPage"));
const ContentPage = lazy(() => import("@/pages/ContentPage"));
const PackagesPage = lazy(() => import("@/pages/PackagesPage"));
const ResourceItemPage = lazy(() => import("@/pages/ResourceItemPage"));
const WorldsListPage = lazy(() => import("@/pages/WorldsListPage"));
const WorldLevelDatEditorPage = lazy(
  () => import("@/pages/WorldLevelDatEditorPage"),
);
const ResourcePacksPage = lazy(() => import("@/pages/ResourcePacksPage"));
const BehaviorPacksPage = lazy(() => import("@/pages/BehaviorPacksPage"));
const SkinPacksPage = lazy(() => import("@/pages/SkinPacksPage"));
const ScreenshotsPage = lazy(() => import("@/pages/ScreenshotsPage"));
const InstallPage = lazy(() => import("@/pages/InstallPage"));
const AboutPage = lazy(() => import("@/pages/AboutPage"));
const OnboardingPage = lazy(() => import("@/pages/OnboardingPage"));
const CurseForgePage = lazy(() => import("@/pages/CurseForgePage"));
const CurseForgeModPage = lazy(() => import("@/pages/CurseForgeModPage"));
const ModCatalogPage = lazy(() => import("@/pages/ModCatalogPage"));
const ModPackagePage = lazy(() => import("@/pages/ModPackagePage"));
const ServersPage = lazy(() => import("@/pages/ServersPage"));
const UpdateModal = lazy(() =>
  import("@/components/UpdateModal").then((module) => ({
    default: module.UpdateModal,
  })),
);
const SponsorModal = lazy(() =>
  import("@/components/SponsorModal").then((module) => ({
    default: module.SponsorModal,
  })),
);

const ModalLoadingFallback = ({ label }: { label: string }) => (
  <div
    aria-atomic="true"
    aria-live="polite"
    className="fixed inset-0 z-[100] flex items-center justify-center bg-black/20 launcher-material-blur"
    role="status"
  >
    <div className="flex flex-col items-center gap-2">
      <Spinner />
      <span>{label}</span>
    </div>
  </div>
);

const StartupContentReady = ({ ready }: { ready: boolean }) => {
  useEffect(() => {
    if (!ready) {
      return;
    }

    let secondFrame = 0;
    const firstFrame = window.requestAnimationFrame(() => {
      secondFrame = window.requestAnimationFrame(() => {
        markStartupVisualReady();
      });
    });

    return () => {
      window.cancelAnimationFrame(firstFrame);
      if (secondFrame) {
        window.cancelAnimationFrame(secondFrame);
      }
    };
  }, [ready]);

  return null;
};

const GlobalShortcuts = ({
  tryNavigate,
}: {
  tryNavigate: (path: string | number) => void;
}) => {
  const { register, unregister } = useKeybinding();
  const { t } = useTranslation();

  useEffect(() => {
    register(
      "go-back",
      "Escape",
      (e) => {
        e.preventDefault();
        tryNavigate(-1);
      },
      t("nav.back"),
    );

    return () => {
      unregister("go-back");
    };
  }, [register, unregister, tryNavigate, t]);

  return null;
};

function AppContent() {
  const { t } = useTranslation();
  const { resolvedTheme } = useTheme();
  const { themeMode } = useThemeManager();
  const appUpdate = useAppUpdate();

  // The tray menu is built in Go, which has no access to the resolved
  // language, so the rendered labels are pushed down on every change.
  useEffect(() => {
    minecraft.SetTrayLabels(t("common.show_launcher"), t("common.quit_launcher"));
  }, [t]);

  // Extracted hooks
  const { layoutMode } = useLayoutMode();
  const { disableAnimations } = useAnimations();
  const { themeColorsReady } = useThemeColors(resolvedTheme);
  const background = useBackgroundImage();
  const { backgroundReady } = background;
  const { profiles } = useBackgroundAppearance();
  const appearanceMode = resolvedTheme === "dark" ? "dark" : "light";
  const appearance = profiles[appearanceMode];
  const hasWallpaper = Boolean(background.bgData) && background.backgroundOpacity > 0;
  useDocumentAppearance(hasWallpaper, appearance, appearanceMode, background.backgroundBrightness, background.backgroundBlur, background.backgroundOpacity);

  const {
    navLocked,
    isBeta,
    isUpdatingMode,
    isOnboardingMode,
    tryNavigate,
    navigate,
  } = useAppNavigation();

  const {
    termsOpen,
    termsCountdown,
    acceptTerms,
    analyticsPromptOpen,
    acceptAnalytics,
    declineAnalytics,
    sponsorLaunchCount,
    dismissSponsor,
  } = useAppModals({
    isUpdatingMode,
    isOnboardingMode,
  });

  // Counter/refresh for LauncherPage
  const [count, setCount] = useState(0);
  const refresh = () => {
    setCount((prevCount) => prevCount + 1);
  };

  // Prevent file drag/drop on document
  useEffect(() => {
    const isFileDrag = (e: DragEvent) => {
      try {
        const types = e?.dataTransfer?.types;
        if (!types) return false;
        return Array.from(types).includes("Files");
      } catch {
        return false;
      }
    };
    const onDocDragOverCapture = (e: DragEvent) => {
      if (isFileDrag(e)) {
        e.preventDefault();
        try {
          (e.dataTransfer as any).dropEffect = "copy";
        } catch {}
      }
    };
    const onDocDropCapture = (e: DragEvent) => {
      if (isFileDrag(e)) {
        e.preventDefault();
      }
    };
    document.addEventListener("dragover", onDocDragOverCapture, true);
    document.addEventListener("drop", onDocDropCapture, true);
    return () => {
      document.removeEventListener("dragover", onDocDragOverCapture, true);
      document.removeEventListener("drop", onDocDropCapture, true);
    };
  }, []);

  // Prevent image drag
  useEffect(() => {
    const onDragStartCapture = (e: DragEvent) => {
      try {
        const target = e.target;
        if (target instanceof HTMLImageElement) {
          e.preventDefault();
        }
      } catch {}
    };
    document.addEventListener("dragstart", onDragStartCapture, true);
    return () => {
      document.removeEventListener("dragstart", onDragStartCapture, true);
    };
  }, []);

  const effectiveNavLocked = navLocked || isUpdatingMode || isOnboardingMode;
  // Locked in the same states as the maximize button (WindowControls).
  useTitleBarDoubleClick(effectiveNavLocked && !isOnboardingMode);
  // levimc:// links wait while navigation is locked or a first-run
  // modal (terms, analytics) still needs an answer.
  useDeepLinks(
    effectiveNavLocked || termsOpen || analyticsPromptOpen,
    tryNavigate,
  );

  return (
    <BackgroundContext.Provider value={background}>
    <KeybindingProvider>
      <CurrentVersionProvider>
        <ModIntelligenceProvider>
        <CurrentResourcePackagesProvider>
          <GlobalShortcuts tryNavigate={tryNavigate} />
          <OpenedContentFiles blocked={effectiveNavLocked || termsOpen || analyticsPromptOpen} />
          <VersionStatusProvider>
            <DownloadsProvider>
              <LeviLaminaProvider>
                <CurseForgeProvider>
                  <NavigationHistoryProvider>
                    <DiagnosticsProvider>
                    <PackageTaskConsoleProvider>
                      <ToastProvider
                        placement="top"
                        className="wails-no-drag z-[120] top-20"
                      />

                      <div
                        data-wallpaper-active={hasWallpaper ? "true" : undefined}
                        data-readability={appearance.readability ? "true" : undefined}
                        style={
                          {
                             "--content-pt": "4.5rem",
                          } as React.CSSProperties
                        }
                        className={`app-backdrop relative isolate w-full h-dvh flex ${
                          layoutMode === "sidebar" ? "flex-row" : "flex-col"
                        } overflow-x-hidden bg-background text-foreground ${appUpdate.changelogModalOpen ? "overflow-y-hidden" : ""}`}
                      >
                        <BackgroundLayers background={background} mode={appearanceMode} />
                        {layoutMode === "navbar" ? (
                          <GlobalNavbar
                            isBeta={isBeta}
                            navLocked={effectiveNavLocked}
                            themeMode={themeMode}
                            isOnboardingMode={isOnboardingMode}
                            tryNavigate={tryNavigate}
                          />
                        ) : (
                          <>
                            <NavigationFrame />
                            <Sidebar
                              showCornerActions={!isOnboardingMode && !isUpdatingMode}
                              navLocked={effectiveNavLocked}
                              themeMode={themeMode}
                              tryNavigate={tryNavigate}
                            />
                            <TopBar
                              navLocked={effectiveNavLocked}
                              isOnboardingMode={isOnboardingMode}
                              tryNavigate={tryNavigate}
                            />
                          </>
                        )}
                        <OverlayBoundary />

                        <main
                          id="main-content"
                          tabIndex={-1}
                          className={`w-full flex-1 min-h-0 overflow-hidden ${
                            layoutMode === "sidebar" ? "pl-14" : ""
                          }`}
                        >
                          <InstanceManageShell
                            navLocked={effectiveNavLocked}
                            tryNavigate={tryNavigate}
                          >
                            <Suspense
                              fallback={
                                <div className="w-full h-full flex items-center justify-center">
                                  <Spinner size="lg" />
                                </div>
                              }
                            >
                              <Routes>
                              <Route
                                path={ROUTES.home}
                                element={
                                  <LauncherPage
                                    refresh={refresh}
                                    count={count}
                                  />
                                }
                              />
                              <Route
                                path={ROUTES.download}
                                element={<DownloadPage />}
                              />
                              <Route
                                path={ROUTES.downloadTasks}
                                element={<DownloadManagerPage />}
                              />
                              <Route
                                path={ROUTES.install}
                                element={<InstallPage />}
                              />
                              <Route
                                path={ROUTES.settings}
                                element={<SettingsPage />}
                              />
                              <Route
                                path={ROUTES.instances}
                                element={
                                  <InstanceSelectPage refresh={refresh} />
                                }
                              />
                              <Route
                                path={ROUTES.instanceSettings}
                                element={<InstanceSettingsPage />}
                              />
                              <Route
                                path={ROUTES.mods}
                                element={<ModsPage />}
                              />
                              <Route
                                path={ROUTES.curseForge}
                                element={<CurseForgePage />}
                              />
                              <Route
                                path={ROUTES.curseForgeMod}
                                element={<CurseForgeModPage />}
                              />
                              <Route path={ROUTES.modCatalog} element={<ModCatalogPage />} />
                              <Route
                                path={ROUTES.modPackage}
                                element={<ModPackagePage />}
                              />
                              <Route
                                path={ROUTES.updating}
                                element={<UpdatingPage />}
                              />
                              <Route
                                path={ROUTES.onboarding}
                                element={<OnboardingPage />}
                              />
                              <Route
                                path={ROUTES.content}
                                element={<ContentPage />}
                              />
                              <Route
                                path={ROUTES.contentPackages}
                                element={<PackagesPage />}
                              />
                              <Route
                                path={ROUTES.contentWorlds}
                                element={<WorldsListPage />}
                              />
                              <Route
                                path={ROUTES.contentWorldEditor}
                                element={<WorldLevelDatEditorPage />}
                              />
                              <Route
                                path={ROUTES.contentItem}
                                element={<ResourceItemPage />}
                              />
                              <Route
                                path={ROUTES.contentResourcePacks}
                                element={<ResourcePacksPage />}
                              />
                              <Route
                                path={ROUTES.contentBehaviorPacks}
                                element={<BehaviorPacksPage />}
                              />
                              <Route
                                path={ROUTES.contentSkinPacks}
                                element={<SkinPacksPage />}
                              />
                              <Route
                                path={ROUTES.contentScreenshots}
                                element={<ScreenshotsPage />}
                              />
                              <Route
                                path={ROUTES.contentServers}
                                element={<ServersPage />}
                              />
                              <Route
                                path={ROUTES.about}
                                element={<AboutPage />}
                              />
                              <Route
                                path="*"
                                element={<Navigate to={ROUTES.home} replace />}
                              />
                            </Routes>
                            <StartupContentReady
                              ready={themeColorsReady && backgroundReady}
                            />
                            </Suspense>
                          </InstanceManageShell>
                        </main>

                        <GameSignInNotice />
                        <TermsModal
                          isOpen={
                            termsOpen && !isOnboardingMode && !isUpdatingMode
                          }
                          countdown={termsCountdown}
                          onAccept={acceptTerms}
                        />

                        <AnalyticsConsentModal
                          isOpen={
                            analyticsPromptOpen &&
                            !isOnboardingMode &&
                            !isUpdatingMode
                          }
                          onEnable={acceptAnalytics}
                          onKeepDisabled={declineAnalytics}
                        />

                        {sponsorLaunchCount > 0 &&
                        !isOnboardingMode &&
                        !isUpdatingMode ? (
                          <Suspense
                            fallback={
                              <ModalLoadingFallback
                                label={t("common.loading")}
                              />
                            }
                          >
                            <SponsorModal
                              launchCount={sponsorLaunchCount}
                              onDismiss={dismissSponsor}
                            />
                          </Suspense>
                        ) : null}

                        {!isOnboardingMode &&
                        !isUpdatingMode &&
                        layoutMode === "navbar" ? (
                          <CornerActions
                            floating
                            navLocked={effectiveNavLocked}
                            tryNavigate={tryNavigate}
                          />
                        ) : null}

                        {appUpdate.changelogModalOpen &&
                        !isOnboardingMode &&
                        !isUpdatingMode ? (
                          <Suspense
                            fallback={
                              <ModalLoadingFallback
                                label={t("common.loading")}
                              />
                            }
                          >
                            <UpdateModal
                              isOpen
                              version={appUpdate.version}
                              body={appUpdate.body}
                              loading={
                                appUpdate.phase === "downloading" ||
                                appUpdate.phase === "applying"
                              }
                              primaryLabel={
                                appUpdate.phase === "ready"
                                  ? t(System.IsMac() ? "app_update.actions.open_installer_mac" : "app_update.actions.restart_and_update")
                                  : t("app_update.actions.update")
                              }
                              onDismiss={appUpdate.closeChangelogModal}
                              onIgnore={appUpdate.ignoreUpdate}
                              onUpdate={() => {
                                appUpdate.closeChangelogModal();
                                if (appUpdate.phase === "ready") {
                                  void appUpdate.applyUpdate();
                                } else {
                                  void appUpdate.startDownload();
                                }
                              }}
                            />
                          </Suspense>
                        ) : null}
                        <HooksConfirmModal />
                      </div>
                    </PackageTaskConsoleProvider>
                    </DiagnosticsProvider>
                  </NavigationHistoryProvider>
                </CurseForgeProvider>
              </LeviLaminaProvider>
            </DownloadsProvider>
          </VersionStatusProvider>
        </CurrentResourcePackagesProvider>
        </ModIntelligenceProvider>
      </CurrentVersionProvider>
    </KeybindingProvider>
    </BackgroundContext.Provider>
  );
}

function App() {
  return (
    <AppUpdateProvider>
      <AppContent />
    </AppUpdateProvider>
  );
}

export default App;
