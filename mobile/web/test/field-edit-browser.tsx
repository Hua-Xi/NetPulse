import { createRoot } from "react-dom/client";
import FieldTools from "../src/FieldTools";
import { Handoff } from "../src/Handoff";

window.NetPulseNative = { getConnection: () => JSON.stringify({port: location.port, token: "fixture"}) } as typeof window.NetPulseNative;

let finishSubnet: () => void;
class FixtureRequest {
  status = 200;
  url = "";
  responseText = "";
  onload = () => {};
  setRequestHeader() {}
  open(_: string, url: string) { this.url = url; }
  send() {
    if (this.url.endsWith("/subnet")) {
      finishSubnet = () => {
        this.responseText = JSON.stringify({prefix:"192.0.2.0/24", mask:"255.255.255.0", last:"192.0.2.255", addresses:"256", parts:["192.0.2.0/24"]});
        this.onload();
      };
      return;
    }
    if (this.url.endsWith("/project")) {
      this.status = 500;
      this.responseText = JSON.stringify({error: "测试存储不可用"});
    } else this.responseText = "{}";
    this.onload();
  }
}
window.XMLHttpRequest = FixtureRequest as unknown as typeof XMLHttpRequest;
const root = document.getElementById("root")!;
createRoot(root).render(<>
  <FieldTools masked={false}/>
  <Handoff site={{id:"fixture",name:"测试现场",siteNote:""}} masked={false} reports={[]} save={()=>{}}/>
</>);
const wait = async (condition: () => boolean) => {
  for (let i=0; i<100; i++) {
    if (condition()) return;
    await new Promise(resolve => setTimeout(resolve, 20));
  }
  throw Error("等待界面状态超时");
};
function button(label: string) {
  return Array.from(root.querySelectorAll("button")).find(b => b.textContent === label);
}
function fill(input: HTMLInputElement, text: string) {
  Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, "value")!.set!.call(input, text);
  input.dispatchEvent(new Event("input", {bubbles:true}));
}
async function run() {
  await wait(() => !!button("计算子网"));
  const [cidr,bits] = root.querySelectorAll<HTMLInputElement>("section:first-child input");
  fill(cidr,"192.0.2.1/24");
  await wait(() => !button("计算子网")!.disabled);
  button("计算子网")!.click();
  await wait(() => typeof finishSubnet === "function");
  finishSubnet();
  await wait(() => !!button("交给 AI 分析"));
  fill(cidr,"198.51.100.130/25");
  await wait(() => !button("交给 AI 分析") && !root.innerText.includes("地址总数 · 256"));

  button("计算子网")!.click();
  await wait(() => !!button("进行中…"));
  fill(bits,"27");
  finishSubnet();
  await wait(() => !!button("计算子网"));
  if (button("交给 AI 分析") || root.innerText.includes("地址总数 · 256")) throw Error("旧请求覆盖新的子网输入");

  button("编辑")!.click();
  await wait(() => !!button("保存现场"));
  const form = button("保存现场")!.closest("form")!;
  const [name,note] = form.querySelectorAll("input");
  fill(name,"站".repeat(81));
  await wait(() => form.innerText.includes("1–80") && button("保存现场")!.disabled);
  fill(name,"𠮷".repeat(80));
  fill(note,"备".repeat(513));
  await wait(() => form.innerText.includes("512") && button("保存现场")!.disabled);
  fill(note,"备".repeat(512));
  await wait(() => !button("保存现场")!.disabled);
  button("保存现场")!.click();
  await wait(() => form.closest("section")!.innerText.includes("测试存储不可用"));
  if (name.value !== "𠮷".repeat(80)) throw Error("保存失败后丢失草稿");
  document.body.dataset.result = "FIELD_EDIT_PASS";
}
run().catch(err => document.body.dataset.result = String(err));
