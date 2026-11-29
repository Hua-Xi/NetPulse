const setting = "netpulse.voice.zh";
const messages = {
  cableDown: "寻线目标断开了",
  cableUp: "寻线目标已恢复",
  roam: "无线接入点已切换",
  sentinel: "检测到插线，正在检查有线网络",
  loss: "同轴探测出现异常，请查看四条曲线",
};
export type VoiceEvent = keyof typeof messages;
let last = -Infinity;
const heard = new Map<VoiceEvent, number>();
export function voiceEnabled() {
  try {
    return localStorage.getItem(setting) === "on";
  } catch {
    return false;
  }
}
export function enableVoice(on: boolean) {
  try {
    localStorage.setItem(setting, on ? "on" : "off");
    const engine = window.speechSynthesis;
    if (on) engine?.getVoices();
    else {
      engine?.cancel();
      heard.clear();
      last = -Infinity;
    }
  } catch {
    /* Some offline WebViews do not expose a speech service. */
  }
}
export function announce(key: VoiceEvent) {
  if (!Object.prototype.hasOwnProperty.call(messages, key) || !voiceEnabled())
    return;
  try {
    const engine = window.speechSynthesis;
    const now = performance.now();
    if (
      !engine ||
      engine.speaking ||
      now - last < 1400 ||
      now - (heard.get(key) ?? -Infinity) < 8000
    )
      return;
    const choices = engine
      .getVoices()
      .filter((v) => v.localService && /^zh(?:[-_]|$)/i.test(v.lang));
    const voice =
      choices.find((v) => /^zh[-_](CN|Hans)/i.test(v.lang)) || choices[0];
    if (!voice) return;
    const utterance = new SpeechSynthesisUtterance(messages[key]);
    utterance.voice = voice;
    utterance.lang = voice.lang;
    engine.speak(utterance);
    last = now;
    heard.set(key, now);
  } catch {
    /* Visual event indicators remain available. */
  }
}
