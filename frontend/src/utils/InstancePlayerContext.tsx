import React, { createContext, useCallback, useContext, useEffect, useRef, useState } from "react";
import type { ContentRoots } from "bindings/github.com/liteldev/LeviLauncher/internal/types/models";
import { GetContentRoots } from "bindings/github.com/liteldev/LeviLauncher/internal/app/contentservice";
import { GetLocalUserGamertag } from "bindings/github.com/liteldev/LeviLauncher/internal/app/userservice";
import { EMPTY_CONTENT_ROOTS, getPlayerGamertagMap, listPlayers } from "@/utils/content";
import { readSelectedPlayer, saveSelectedPlayer } from "@/utils/selectedPlayer";

function useInstancePlayers(currentVersionName: string) {
  const [roots, setRoots] = useState<ContentRoots>(EMPTY_CONTENT_ROOTS);
  const [players, setPlayers] = useState<string[]>([]);
  const [selectedPlayer, setSelectedPlayer] = useState("");
  const [playerGamertagMap, setPlayerGamertagMap] = useState<Record<string, string>>({});
  const [playersLoading, setPlayersLoading] = useState(true);
  const [playerLoadError, setPlayerLoadError] = useState("");
  const generation = useRef(0);
  const choice = useRef<string | undefined>(undefined);

  const selectPlayer = useCallback((player: string) => {
    choice.current = player;
    setSelectedPlayer(player);
    if (player) saveSelectedPlayer(currentVersionName, player);
  }, [currentVersionName]);

  const refreshPlayers = useCallback(async () => {
    const request = ++generation.current;
    setPlayersLoading(true);
    setPlayerLoadError("");
    try {
      const nextRoots = (currentVersionName && await GetContentRoots(currentVersionName)) || EMPTY_CONTENT_ROOTS;
      if (request !== generation.current) return;
      setRoots(nextRoots);
      const usersRoot = nextRoots.packageType === "uwp" ? "" : nextRoots.usersRoot;
      const list = await listPlayers(usersRoot, true);
      if (request !== generation.current) return;
      setPlayers(list);
      const saved = choice.current ?? readSelectedPlayer(currentVersionName);
      const preferred = list.includes(saved) ? saved : "";
      const fallback = preferred || list[0] || "";
      selectPlayer(fallback);
      setPlayersLoading(false);
      if (!usersRoot || !list.length) {
        setPlayerGamertagMap({});
        return;
      }

      // Name lookup must never override a manual selection made while it was pending.
      const map = await getPlayerGamertagMap(usersRoot).catch(() => ({} as Record<string, string>));
      if (request !== generation.current) return;
      setPlayerGamertagMap(map);
      if (!preferred && list.length > 1) {
        const tag = await GetLocalUserGamertag().catch(() => "");
        if (request !== generation.current || !tag || choice.current !== fallback) return;
        const match = list.find((player) => map[player] === tag);
        if (match) selectPlayer(match);
      }
    } catch (error) {
      if (request !== generation.current) return;
      setPlayerLoadError(String(error));
      setPlayersLoading(false);
    }
  }, [currentVersionName, selectPlayer]);

  useEffect(() => {
    void refreshPlayers();
    return () => { generation.current++; };
  }, [refreshPlayers]);

  return {
    currentVersionName, roots, players, selectedPlayer, selectPlayer,
    playerGamertagMap, playersLoading, playerLoadError, refreshPlayers,
  };
}

const InstancePlayerContext = createContext<ReturnType<typeof useInstancePlayers> | null>(null);

// The management shell keys this provider by instance, independently of page history.
export function InstancePlayerProvider({ instance, children }: React.PropsWithChildren<{ instance: string }>) {
  const value = useInstancePlayers(instance);
  return <InstancePlayerContext.Provider value={value}>{children}</InstancePlayerContext.Provider>;
}

export function useInstancePlayer() {
  const context = useContext(InstancePlayerContext);
  if (!context) throw new Error("useInstancePlayer requires InstancePlayerProvider");
  return context;
}
