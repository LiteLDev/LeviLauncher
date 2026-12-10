import { Button, Chip } from "@heroui/react";
import { useMemo, useState } from "react";
import { useTranslation } from "react-i18next";
import { LuChevronDown, LuDownload, LuFileDigit } from "react-icons/lu";
import { isGameVersionCompatible, type PackageFileInfo } from "@/utils/content";
import { getIntlLocale } from "@/utils/intlLocale";
import { compareVersions } from "@/utils/version";

export type FileGameVersionState = {
  file: PackageFileInfo;
  supportedGameVersions: string[];
  hasLLRequirement: boolean;
  /** The ranges of the client game the version depends on (none: any game). */
  gameRanges?: string[];
};

type Props = {
  files: FileGameVersionState[];
  packageName: string;
  mappingReady: boolean;
  mappingAvailable: boolean;
  installDisabled: boolean;
  onInstall: (version: string) => void;
  /** A dependency key's display name (`<id>[#<variant>]` → the mod's name), when known. */
  dependencyName?: (key: string) => string;
};

const ALL = "all";

/** " · Released <date>", or nothing when the index has no (or an unparsable) date. */
function ReleasedOn({ released }: { released?: string }) {
  const { t } = useTranslation();
  if (!released) return null;
  const date = new Date(released);
  if (Number.isNaN(date.getTime())) return null;
  return (
    <>
      {" · "}
      <time dateTime={released}>
        {t("catalog.files.released_on", {
          // A bare "YYYY-MM-DD" parses as UTC midnight; keep it from shifting a day.
          date: date.toLocaleDateString(
            getIntlLocale(),
            /^\d{4}-\d{2}-\d{2}$/.test(released) ? { timeZone: "UTC" } : {},
          ),
        })}
      </time>
    </>
  );
}

export function ModVersionList({
  files,
  packageName,
  mappingReady,
  mappingAvailable,
  installDisabled,
  onInstall,
  dependencyName,
}: Props) {
  const { t } = useTranslation();
  const [selectedGame, setSelectedGame] = useState(ALL);
  const games = useMemo(
    () =>
      Array.from(
        new Set(files.flatMap((state) => state.supportedGameVersions)),
      ).sort((a, b) => compareVersions(b, a)),
    [files],
  );
  const activeGame = games.includes(selectedGame) ? selectedGame : ALL;

  const groups = useMemo(() => {
    const result = new Map<
      string,
      {
        key: string;
        game: string;
        llRanges: string[];
        gameRanges: string[];
        hasLLRequirement: boolean;
        files: FileGameVersionState[];
      }
    >();
    for (const state of files) {
      const llRanges = [...new Set(state.file.llDependencyRanges)].sort();
      const gameRanges = [...new Set(state.gameRanges || [])].sort();
      // Keep unmapped and dependency-free releases visible without inventing compatibility.
      const targets = state.supportedGameVersions.length
        ? state.supportedGameVersions
        : [""];
      for (const game of targets) {
        if (activeGame !== ALL && game !== activeGame && state.hasLLRequirement)
          continue;
        // A release for the client game alone runs on the games of its ranges.
        if (
          activeGame !== ALL &&
          !state.hasLLRequirement &&
          gameRanges.length > 0 &&
          !isGameVersionCompatible(activeGame, gameRanges)
        )
          continue;
        const key = JSON.stringify([game, llRanges, game ? [] : gameRanges]);
        let group = result.get(key);
        if (!group) {
          group = {
            key,
            game,
            llRanges,
            gameRanges: game ? [] : gameRanges,
            hasLLRequirement: state.hasLLRequirement,
            files: [],
          };
          result.set(key, group);
        }
        group.files.push(state);
      }
    }
    return Array.from(result.values()).sort((a, b) => {
      if (a.game !== b.game) {
        if (!a.game) return 1;
        if (!b.game) return -1;
        return compareVersions(b.game, a.game);
      }
      return compareVersions(b.files[0].file.version, a.files[0].file.version);
    });
  }, [files, activeGame]);

  const gameLabel = (group: (typeof groups)[number]) => {
    if (group.game) return `Minecraft ${group.game}`;
    if (!group.hasLLRequirement && group.gameRanges.length > 0)
      return `Minecraft ${group.gameRanges.join(", ")}`;
    if (!group.hasLLRequirement)
      return t("catalog.files.game_versions_unrestricted");
    if (!mappingReady) return t("common.loading");
    return t(
      mappingAvailable
        ? "catalog.files.game_versions_unknown"
        : "catalog.files.game_versions_unavailable",
    );
  };

  if (!files.length) {
    return (
      <div className="flex flex-col items-center py-12 text-muted border border-dashed border-border rounded-xl">
        <LuFileDigit size={40} className="mb-4" aria-hidden="true" />
        <p>{t("common.no_results")}</p>
      </div>
    );
  }

  return (
    <div
      className="min-w-0 space-y-4"
      aria-label={t("catalog.files.table_aria_label")}
    >
      <div
        role="group"
        aria-label={t("catalog.files.game_versions_label")}
        className="flex flex-wrap gap-2"
      >
        {[ALL, ...games].map((game) => (
          <Button
            key={game}
            size="sm"
            variant={activeGame === game ? "primary" : "ghost"}
            aria-pressed={activeGame === game}
            onPress={() => setSelectedGame(game)}
          >
            {game === ALL ? t("catalog.game_all_versions") : game}
          </Button>
        ))}
      </div>
      <div key={activeGame} className="space-y-3">
        {groups.map((group, index) => (
          <details
            key={group.key}
            open={index === 0}
            className="group/version overflow-hidden rounded-xl border border-border bg-surface/40"
          >
            <summary className="flex cursor-pointer list-none items-center gap-3 p-4 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-brand-500 [&::-webkit-details-marker]:hidden">
              <div className="min-w-0 flex-1">
                <h3 className="text-sm font-semibold text-foreground">
                  {gameLabel(group)}
                </h3>
                {group.llRanges.length > 0 && (
                  <p className="mt-1 text-xs text-muted break-words">
                    LeviLamina {group.llRanges.join(", ")}
                  </p>
                )}
              </div>
              <span className="text-xs text-muted">
                {t("catalog.files.version_count", { count: group.files.length })}
              </span>
              <LuChevronDown
                aria-hidden="true"
                className="shrink-0 transition-transform group-open/version:rotate-180"
              />
            </summary>
            <ul className="divide-y divide-border border-t border-border px-3">
              {group.files.map(({ file, hasLLRequirement }) => (
                <li
                  key={file.version}
                  className="flex items-start gap-3 py-3 sm:items-center"
                >
                  <span className="mt-1 rounded-lg bg-surface-secondary p-2 text-muted sm:mt-0">
                    <LuFileDigit size={20} aria-hidden="true" />
                  </span>
                  <div className="min-w-0 flex-1">
                    <p className="flex flex-wrap items-center gap-2 text-sm font-medium text-foreground break-words">
                      <span>
                        {packageName} {file.version}
                      </span>
                      {file.prerelease ? (
                        <Chip size="sm" variant="soft" color="warning">
                          <Chip.Label>{t("catalog.files.prerelease")}</Chip.Label>
                        </Chip>
                      ) : null}
                      {file.modpack ? (
                        <Chip size="sm" variant="soft" color="accent">
                          <Chip.Label>{t("catalog.files.modpack")}</Chip.Label>
                        </Chip>
                      ) : null}
                    </p>
                    <p className="mt-1 text-xs text-muted break-words">
                      {file.llDependencyRanges.length
                        ? `LeviLamina ${file.llDependencyRanges.join(", ")}`
                        : t("catalog.files.game_versions_unrestricted")}
                      <ReleasedOn released={file.released} />
                    </p>
                    {Object.keys(file.otherDependencies).length > 0 && (
                      <details className="mt-1 text-xs text-muted">
                        <summary className="w-fit cursor-pointer rounded focus-visible:outline-2 focus-visible:outline-brand-500">
                          {t("catalog.files.dependencies_count", {
                            count: Object.keys(file.otherDependencies).length,
                          })}
                        </summary>
                        <ul className="mt-1 space-y-1">
                          {Object.entries(file.otherDependencies).map(
                            ([name, range]) => (
                              <li key={name} className="break-all">
                                {dependencyName ? (
                                  <span title={name}>{dependencyName(name)}</span>
                                ) : (
                                  name
                                )}
                                : {range}
                              </li>
                            ),
                          )}
                        </ul>
                      </details>
                    )}
                  </div>
                  <Button
                    size="sm"
                    variant="secondary"
                    className="shrink-0"
                    aria-label={`${t("catalog.files.install")} ${packageName} ${file.version}`}
                    isDisabled={
                      installDisabled || (hasLLRequirement && !mappingAvailable)
                    }
                    onPress={() => onInstall(file.version)}
                  >
                    <LuDownload aria-hidden="true" />
                    {t("catalog.files.install")}
                  </Button>
                </li>
              ))}
            </ul>
          </details>
        ))}
      </div>
    </div>
  );
}
