import { Button } from "@heroui/react";
import { useTranslation } from "react-i18next";

type Props = {
  count: number;
  task?: { outer: { current: number; total: number } | null };
  onPress: () => void;
};

export function UpdateAllButton({ count, task, onPress }: Props) {
  const { t } = useTranslation();
  if (task) {
    const { current, total } = task.outer ?? { current: 1, total: 1 };
    return (
      <span
        role="status"
        className="inline-flex h-8 items-center text-[13px] text-muted font-normal tabular-nums"
      >
        {t("common.updating")} {current} / {total}
      </span>
    );
  }
  if (!count) return null;
  return (
    <Button
      size="sm"
      variant="primary"
      className="h-8 rounded-lg px-3 text-[13px] font-medium"
      onPress={onPress}
    >
      {t("mods.update_all_button")} ({count})
    </Button>
  );
}
