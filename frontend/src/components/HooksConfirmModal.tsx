import React from "react";
import { useTranslation } from "react-i18next";
import { Events } from "@wailsio/runtime";
import { AnswerHooksConfirmation } from "bindings/github.com/liteldev/LeviLauncher/internal/app/minecraft";
import { UnifiedModal } from "@/components/UnifiedModal";

/** Emitted by the backend (internal/pkgmgr, EventPackageHooksConfirm). */
const HOOKS_CONFIRM_EVENT = "package_hooks_confirm";

type HookConfirmation = {
  identity: string;
  version: string;
  uninstall: boolean;
  commands: string[];
};

type HooksConfirmRequest = {
  requestId: string;
  packages: HookConfirmation[];
};

/**
 * Asks whether to run the hook commands of packages installed (or
 * uninstalled) for the first time, or whose commands changed, as lip does.
 * Yes runs them and remembers them for the instance; no skips them and the
 * package operation goes on.
 */
export const HooksConfirmModal: React.FC = () => {
  const { t } = useTranslation();
  const [queue, setQueue] = React.useState<HooksConfirmRequest[]>([]);

  React.useEffect(() => {
    const off = Events.On(HOOKS_CONFIRM_EVENT, (event: any) => {
      const data = (event?.data ?? event) as HooksConfirmRequest;
      if (!data?.requestId) return;
      setQueue((q) => [...q, { requestId: data.requestId, packages: data.packages ?? [] }]);
    });
    return () => off();
  }, []);

  const current = queue[0];
  const answer = (yes: boolean) => {
    if (!current) return;
    void AnswerHooksConfirmation(current.requestId, yes).catch(() => { });
    setQueue((q) => q.slice(1));
  };

  return (
    <UnifiedModal
      size="wide"
      isOpen={Boolean(current)}
      onOpenChange={(open) => {
        if (!open) answer(false);
      }}
      isDismissable={false}
      scrollBehavior="inside"
      type="warning"
      title={t("packages.hooks_confirm.title")}
      contentKey={current?.requestId}
      onConfirm={() => answer(true)}
      confirmText={t("packages.hooks_confirm.run")}
      onCancel={() => answer(false)}
      cancelText={t("packages.hooks_confirm.skip")}
    >
      <div className="flex flex-col gap-3 text-sm">
        <p>{t("packages.hooks_confirm.body")}</p>
        {current?.packages.map((p) => (
          <div key={`${p.identity}@${p.version}:${p.uninstall}`} className="flex flex-col gap-1">
            <p className="font-medium break-all">
              {p.identity} {p.version}
              {p.uninstall ? ` (${t("packages.hooks_confirm.uninstall")})` : ""}
            </p>
            <pre className="whitespace-pre-wrap break-all rounded-md bg-surface-secondary px-3 py-2 font-mono text-xs">
              {p.commands.join("\n")}
            </pre>
          </div>
        ))}
        <p className="text-xs text-muted dark:text-zinc-400">
          {t("packages.hooks_confirm.hint")}
        </p>
      </div>
    </UnifiedModal>
  );
};
