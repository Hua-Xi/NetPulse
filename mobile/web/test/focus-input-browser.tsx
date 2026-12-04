import { keepFocusedInputVisible } from "../src/focusInput";

const root = document.getElementById("root")!;
const nav = document.createElement("nav");
nav.setAttribute("aria-label", "主导航");
nav.style.cssText = "position:fixed;left:0;right:0;bottom:0;height:44px";
document.body.appendChild(nav);

const field = document.createElement("input");
field.style.cssText = "display:block;margin:200px 0 120px;height:30px";
root.appendChild(field);

const stop = keepFocusedInputVisible();
const settle = () => new Promise(resolve => setTimeout(resolve, 250));

(async () => {
  field.focus({ preventScroll: true });
  await settle();
  if (field.getBoundingClientRect().bottom > nav.getBoundingClientRect().top - 8)
    throw Error("输入框仍遮在底部导航栏下");

  nav.style.height = "56px";
  window.dispatchEvent(new Event("resize"));
  await settle();
  if (field.getBoundingClientRect().bottom > nav.getBoundingClientRect().top - 8)
    throw Error("页面缩小后未重新定位焦点");

  const pane = document.createElement("section");
  pane.style.cssText = "overflow-y:auto;height:100px";
  field.style.margin = "160px 0 40px";
  pane.appendChild(field);
  root.appendChild(pane);
  window.scrollTo(0, 0);
  field.focus({ preventScroll: true });
  await settle();
  if (field.getBoundingClientRect().bottom > pane.getBoundingClientRect().bottom - 8)
    throw Error("内层滚动区未显示输入框");

  document.body.dataset.result = "FOCUS_INPUT_PASS";
})().catch(error => {
  document.body.dataset.result = error.message;
}).finally(stop);
