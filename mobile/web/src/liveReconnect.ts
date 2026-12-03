// SPDX-License-Identifier: GPL-3.0-only
export const maxReconnects = 3;
export const reconnectDelay = 3000;

export function liveReconnect(
  scheduleTimer: (callback: () => void, delay: number) => number,
  cancelTimer: (token: number) => void,
) {
  let timer: number | undefined;
  let attempted = 0;
  return {
    schedule(run: () => void) {
      if (timer !== undefined) return attempted;
      if (attempted === maxReconnects) return 0;
      attempted++;
      timer = scheduleTimer(() => {
        timer = undefined;
        run();
      }, reconnectDelay);
      return attempted;
    },
    reset() {
      if (timer !== undefined) cancelTimer(timer);
      timer = undefined;
      attempted = 0;
    },
  };
}
