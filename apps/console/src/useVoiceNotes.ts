import { useEffect, useState } from "react";
import { api } from "./api.ts";
import type { VoiceNotes } from "./voice.ts";

const changed = new EventTarget();

export function forgetVoiceSettings() {
  changed.dispatchEvent(new Event("change"));
}

export function useVoiceSettings() {
  const [settings, setSettings] = useState<Awaited<ReturnType<typeof api.voice>>>();
  useEffect(() => {
    let revision = 0;
    function read(fresh: boolean) {
      const request = ++revision;
      setSettings(undefined);
      void api.voice(fresh).then(
        (value) => {
          if (revision === request) setSettings(value);
        },
        () => {},
      );
    }
    const refresh = () => read(true);
    read(false);
    changed.addEventListener("change", refresh);
    return () => {
      revision++;
      changed.removeEventListener("change", refresh);
    };
  }, []);
  return settings;
}

const browserDictation = () =>
  api.voice(true).then(
    (s) => s.browser_dictation === true,
    () => false,
  );

export function useVoiceNotes(): VoiceNotes | undefined {
  const settings = useVoiceSettings();
  if (!settings) return;
  return {
    maxBytes: settings.max_bytes,
    transcribe: settings.transcribe ? api.transcribeVoice : undefined,
    browserDictation: settings.browser_dictation === true ? browserDictation : undefined,
  };
}
