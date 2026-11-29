import { useEffect, useState } from "react";
import { EventsOn } from "../wailsjs/runtime/runtime";
import { announce, enableVoice, voiceEnabled, type VoiceEvent } from "./speech";
export function VoiceToggle() {
  const [on, set] = useState(voiceEnabled);
  useEffect(() => {
    try {
      return EventsOn("field:voice", (kind: VoiceEvent) => announce(kind));
    } catch {
      return;
    }
  }, []);
  return (
    <button
      aria-pressed={on}
      title="使用本机中文语音播报断线、漫游、插线和丢包"
      onClick={() => {
        enableVoice(!on);
        set(voiceEnabled());
      }}
    >
      语音播报{on ? "开" : "关"}
    </button>
  );
}
