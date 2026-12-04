// SPDX-License-Identifier: GPL-3.0-only

const clearance = 8;

function scrollDelta(rect: DOMRect, top: number, bottom: number): number {
  if (bottom <= top) return 0;
  // Tall textareas keep their first line visible in a short landscape window.
  if (rect.top < top || rect.height > bottom - top) return rect.top - top;
  return Math.max(0, rect.bottom - bottom);
}

function reveal(input: HTMLInputElement | HTMLTextAreaElement) {
  for (let parent = input.parentElement; parent && parent !== document.body; parent = parent.parentElement) {
    if (parent.scrollHeight <= parent.clientHeight ||
        !/^(auto|scroll)$/.test(window.getComputedStyle(parent).overflowY)) continue;
    const top = parent.getBoundingClientRect().top + parent.clientTop;
    parent.scrollTop += scrollDelta(input.getBoundingClientRect(), top + clearance, top + parent.clientHeight - clearance);
  }
  const nav = document.querySelector('nav[aria-label="主导航"]');
  const navTop = nav && nav.getBoundingClientRect().height > 0 ? nav.getBoundingClientRect().top : window.innerHeight;
  const bottom = Math.min(window.innerHeight, navTop) - clearance;
  const delta = scrollDelta(input.getBoundingClientRect(), clearance, bottom);
  const scroller = document.scrollingElement || document.body;
  if (delta) scroller.scrollTop += delta;
}

export function keepFocusedInputVisible(): () => void {
  let timer = 0;
  function schedule() {
    window.clearTimeout(timer);
    const input = document.activeElement;
    if (!(input instanceof HTMLTextAreaElement || input instanceof HTMLInputElement &&
          /^(text|password|search|url|tel|email|number)$/.test(input.type)) || input.readOnly) return;
    timer = window.setTimeout(() => {
      if (document.activeElement === input) reveal(input);
    }, 150);
  }

  document.addEventListener("focus", schedule, true);
  window.addEventListener("resize", schedule);
  return () => {
    document.removeEventListener("focus", schedule, true);
    window.removeEventListener("resize", schedule);
    window.clearTimeout(timer);
  };
}
