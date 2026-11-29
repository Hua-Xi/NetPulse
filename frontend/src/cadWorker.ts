/// <reference types="vite/client" />
import { LibreDwg, createModule } from "@mlightcad/libredwg-web";
import wasmURL from "../node_modules/@mlightcad/libredwg-web/wasm/libredwg-web.wasm?url";
import { parseDXF } from "./cad";
self.onmessage = async (e: MessageEvent<ArrayBuffer>) => {
  try {
    const response = await fetch(wasmURL);
    if (!response.ok) throw Error();
    const wasmBinary = await response.arrayBuffer();
    const module = await createModule({ wasmBinary });
    const data = LibreDwg.createByWasmInstance(module).dwg_write_dxf(e.data);
    if (!data || data.length > 4 * 1024 * 1024) throw Error();
    self.postMessage({ drawing: parseDXF(new TextDecoder().decode(data)) });
  } catch {
    self.postMessage({
      error:
        "此 DWG 无法转换或超出上限，请先另存为 DXF 格式后拖入即可全离线渲染",
    });
  }
};
