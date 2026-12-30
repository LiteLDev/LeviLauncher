import { DownloadIndicator } from "@/components/DownloadIndicator";
import { LauncherUpdateBadge } from "@/components/LauncherUpdateBadge";

interface CornerActionsProps {
  navLocked: boolean;
  tryNavigate: (path: string | number) => void;
  floating?: boolean;
}

export function CornerActions({ navLocked, tryNavigate, floating }: CornerActionsProps) {
  const buttonClass = floating
    ? "size-10 rounded-full"
    : "size-12 rounded-xl [@media(max-height:560px)]:h-10";

  const actions = (
    <>
      <LauncherUpdateBadge disabled={navLocked} buttonClass={buttonClass} />
      <DownloadIndicator
        navLocked={navLocked}
        tryNavigate={tryNavigate}
        buttonClass={buttonClass}
      />
    </>
  );

  if (!floating) return actions;

  return (
    <div className="fixed bottom-4 left-4 z-[70] flex flex-col items-center gap-1 rounded-full border border-border/70 bg-overlay p-1 shadow-md wails-no-drag">
      {actions}
    </div>
  );
}
