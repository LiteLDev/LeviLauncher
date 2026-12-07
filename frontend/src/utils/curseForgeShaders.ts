// Shader packs on CurseForge are Java Edition projects: the class "Shaders"
// of the game Minecraft. They run on Bedrock with the mod Arke, so the
// CurseForge market lists them as one more class, and a file installs as the
// package curseforge.com/<id> into Arke's shaderpacks folder after Arke.

// CURSEFORGE_JAVA_GAME_ID is CurseForge's game id of Minecraft (Java).
export const CURSEFORGE_JAVA_GAME_ID = "432";
// CURSEFORGE_SHADERS_CLASS_ID is the class "Shaders" of that game.
export const CURSEFORGE_SHADERS_CLASS_ID = 6552;

// isCurseForgeShader reports whether a CurseForge project is a shader pack.
export const isCurseForgeShader = (
  mod: { gameId?: number; classId?: number } | null | undefined,
): boolean =>
  Number(mod?.gameId) === Number(CURSEFORGE_JAVA_GAME_ID) &&
  Number(mod?.classId) === CURSEFORGE_SHADERS_CLASS_ID;
