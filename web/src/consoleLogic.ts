// Terminal text is rendered by React as text. Strip terminal control sequences for mobile display.
export function cleanConsoleText(value: string): string {
  return value
    .replace(/\x1b\[[0-?]*[ -/]*[@-~]/g, "")
    .replace(/[\u0000-\u0008\u000b\u000c\u000e-\u001f\u007f]/g, "")
    .replace(/\r\n?/g, "\n");
}
export function mergeConsoleText(previous: string, chunk: string) {
  return (previous + chunk).slice(-65536);
}
export function vaultKey(host: string, port: number, user: string) {
  return "ssh:" + host.trim().toLowerCase() + ":" + port + ":" + user;
}
