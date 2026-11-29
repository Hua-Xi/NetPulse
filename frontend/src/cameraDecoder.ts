type Packet = {
  codec: string;
  key: boolean;
  timestamp: number;
  data: string;
  fps: number;
  mbps: number;
  dropped: number;
  error?: string;
};
export async function playLocalCamera(
  url: string,
  canvas: HTMLCanvasElement,
  signal: AbortSignal,
  stats: (v: string) => void,
) {
  const target = new URL(url);
  if (
    target.protocol !== "http:" ||
    target.hostname !== "127.0.0.1" ||
    !target.port
  )
    throw Error("看图服务没有返回本机地址");
  const response = await fetch(url, {
    signal,
    cache: "no-store",
    credentials: "omit",
    referrerPolicy: "no-referrer",
  });
  if (!response.ok || !response.body) throw Error("看图连接已关闭");
  const reader = response.body.getReader();
  const ctx = canvas.getContext("2d");
  if (!ctx) {
    await reader.cancel();
    throw Error("浏览器无法显示视频");
  }
  function draw(image: CanvasImageSource, width: number, height: number) {
    if (signal.aborted || !width || !height) return;
    const scale = Math.min(1, 1280 / width, 900 / height);
    const w = Math.round(width * scale),
      h = Math.round(height * scale);
    if (canvas.width !== w || canvas.height !== h) {
      canvas.width = w;
      canvas.height = h;
    }
    ctx!.drawImage(image, 0, 0, w, h);
  }
  let decoder: VideoDecoder | undefined,
    codec = "",
    lastStats = 0,
    needKey = true,
    decodeError = false;
  const utf8 = new TextDecoder();
  let pending = "";
  try {
    while (!signal.aborted) {
      const part = await reader.read();
      if (decodeError) throw Error("这台电脑无法解码这路视频");
      if (part.done) break;
      pending += utf8.decode(part.value, { stream: true });
      if (pending.length > 12 * 1024 * 1024) throw Error("视频帧超过大小上限");
      for (
        let index = pending.indexOf("\n");
        index >= 0;
        index = pending.indexOf("\n")
      ) {
        const raw = pending.slice(0, index);
        pending = pending.slice(index + 1);
        if (!raw) continue;
        const p: Packet = JSON.parse(raw);
        if (p.error) throw Error(p.error);
        const bytes = Uint8Array.from(atob(p.data), (c) => c.charCodeAt(0));
        if (p.codec === "jpeg") {
          const image = await createImageBitmap(
            new Blob([bytes], { type: "image/jpeg" }),
          );
          try {
            draw(image, image.width, image.height);
          } finally {
            image.close();
          }
        } else {
          if (!("VideoDecoder" in globalThis))
            throw Error("当前 WebView2 没有视频解码接口");
          if (codec !== p.codec) {
            if (decoder && decoder.state !== "closed") decoder.close();
            const config = { codec: p.codec, optimizeForLatency: true };
            if (!(await VideoDecoder.isConfigSupported(config)).supported)
              throw Error("当前电脑不支持这路视频编码");
            decoder = new VideoDecoder({
              output: (frame) => {
                try {
                  draw(frame, frame.displayWidth, frame.displayHeight);
                } finally {
                  frame.close();
                }
              },
              error: () => {
                decodeError = true;
                void reader.cancel().catch(() => {});
              },
            });
            decoder.configure(config);
            codec = p.codec;
            needKey = true;
          }
          if (decoder!.decodeQueueSize > 12) {
            decoder!.reset();
            decoder!.configure({ codec, optimizeForLatency: true });
            needKey = true;
          }
          if (needKey && !p.key) continue;
          decoder!.decode(
            new EncodedVideoChunk({
              type: p.key ? "key" : "delta",
              timestamp: p.timestamp,
              data: bytes,
            }),
          );
          needKey = false;
        }
        if (performance.now() - lastStats > 300) {
          stats(p.fps + " FPS · " + p.mbps + " Mbps · 丢帧 " + p.dropped);
          lastStats = performance.now();
        }
      }
    }
    if (!signal.aborted) throw Error("实时视频已中断");
  } finally {
    if (decoder && decoder.state !== "closed") decoder.close();
    await reader.cancel().catch(() => {});
    reader.releaseLock();
  }
}
