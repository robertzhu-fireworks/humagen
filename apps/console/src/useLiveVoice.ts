import { useVoiceSettings } from "./useVoiceNotes.ts";

/** True when the server can accept a duplex connection. */
export function useLiveVoice(): boolean | undefined {
  return useVoiceSettings()?.live;
}
