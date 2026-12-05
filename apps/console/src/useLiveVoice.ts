import { useVoiceSettings } from "./useVoiceNotes.ts";

/** Whether live voice is available. Omit the control when all voice modes are off. */
export function useLiveVoice(): boolean | undefined {
  const s = useVoiceSettings();
  if (s && (s.live || s.speak || s.transcribe || s.browser_dictation === true))
    return s.live === true;
}
