import { createElement } from "react";
import { flushSync } from "react-dom";
import { createRoot } from "react-dom/client";

const host = document.getElementById("mount");
const root = createRoot(host);
const render = view => flushSync(() => root.render(view));
// Take the requested prop from the test document, as an API client would.
const raw = host.dataset.rawProp;
const marker = '<em id="fixture-raw">literal markup</em>';
function check(value, message) {
  if (!value) throw new Error(message);
}
function blocked() {
  check(!document.querySelector("#fixture-raw"), "markup created a DOM node");
  check(!host.firstChild.hasAttribute(raw), "markup descriptor became an attribute");
}
try {
  render(createElement("article", { [raw]: { __html: marker } }));
  blocked();
  render(createElement("article", { [raw]: { __html: marker + " updated" } }));
  blocked();
  render(createElement("article", { title: "ordinary attribute" }, marker));
  check(host.firstChild.textContent === marker && host.firstChild.title === "ordinary attribute", "normal text or attributes failed");
  render(createElement("article", { [raw]: { __html: marker } }, createElement("b", null, "visible child")));
  blocked();
  check(host.querySelector("b")?.textContent === "visible child", "ordinary React children failed");
  render(createElement("svg", null, createElement("g", { [raw]: { __html: '<circle id="fixture-raw" />' } })));
  check(!document.querySelector("#fixture-raw") && host.querySelector("g"), "SVG raw markup was applied");
  document.body.dataset.check = "passed";
} catch (error) {
  document.body.dataset.check = String(error);
}
