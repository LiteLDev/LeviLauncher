import type { Events } from "@wailsio/runtime";

type LaunchPrepareStage = "vcruntime" | "gameinput" | "runtime";

type LaunchEventState = {
  launchRequestActiveRef: { current: boolean };
  loadingDisclosure: { open: () => void; close: () => void };
  failedDisclosure: { open: () => void };
  setLaunchErrorCode: (code: string) => void;
  setLaunchPrepareStage?: (stage: LaunchPrepareStage | null) => void;
  isMac?: () => boolean;
};

export const subscribeToLaunchEvents = (
  events: Pick<typeof Events, "On">,
  {
    launchRequestActiveRef,
    loadingDisclosure,
    failedDisclosure,
    setLaunchErrorCode,
    setLaunchPrepareStage,
    isMac = () => false,
  }: LaunchEventState,
) => {
  const unlisteners: (() => void)[] = [];
  if (setLaunchPrepareStage) {
    unlisteners.push(
      events.On("mc.launch.prepare", ({ data: stage }) => {
        if (!isMac() || !launchRequestActiveRef.current) return;
        if (stage === "vcruntime" || stage === "gameinput" || stage === "runtime") {
          setLaunchPrepareStage(stage);
          loadingDisclosure.open();
        }
      }),
      events.On("mc.launch.process_ready", () => {
        if (isMac()) loadingDisclosure.close();
      }),
    );
  }
  unlisteners.push(
    events.On("mc.launch.start", () => {
      if (!launchRequestActiveRef.current) return;
      setLaunchPrepareStage?.(null);
      loadingDisclosure.open();
    }),
    events.On("mc.launch.window_detected", () => {
      // A window can appear before UWP activation returns. Dismiss the wait
      // dialog now, while leaving completion and failure tracking active.
      loadingDisclosure.close();
    }),
    events.On("mc.launch.done", () => {
      launchRequestActiveRef.current = false;
      loadingDisclosure.close();
    }),
    events.On("mc.launch.failed", (event) => {
      launchRequestActiveRef.current = false;
      loadingDisclosure.close();
      const payload: any = event?.data ?? event;
      const first = Array.isArray(payload) ? payload[0] : payload;
      setLaunchErrorCode(String(first || "") || "ERR_LAUNCH_GAME");
      failedDisclosure.open();
    }),
  );

  return () => {
    for (const unlisten of unlisteners) {
      try {
        unlisten();
      } catch {}
    }
  };
};
