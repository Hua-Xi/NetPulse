import type { ResultReport } from "./shareReport";

function wrap(ctx: CanvasRenderingContext2D, text: string, width: number) {
  const lines: string[] = [];
  let line = "";
  for (const char of text) {
    if (char === "\n" || (line && ctx.measureText(line + char).width > width)) {
      lines.push(line);
      line = "";
    }
    if (char !== "\n") line += char;
  }
  if (line) lines.push(line);
  return lines;
}
export function renderResultImage(r: ResultReport) {
  const width = 960,
    left = 38,
    area = width - 2 * left;
  const canvas = document.createElement("canvas");
  canvas.width = width;
  const ctx = canvas.getContext("2d");
  if (!ctx) throw Error("当前环境无法创建结果图片");
  const font = (size: number, bold = false) => {
    ctx.font =
      (bold ? "600 " : "") +
      size +
      'px "Microsoft YaHei UI","Segoe UI",sans-serif';
  };
  font(18);
  const intro = [r.scope, r.conclusion, r.evidence, r.next].flatMap((s) =>
    wrap(ctx, s, area),
  );
  const top = 120 + intro.length * 27,
    waveHeight = r.wave.length ? 116 : 0;
  const cellWidth = area / Math.max(1, r.columns.length);
  font(15);
  const layouts: { lines: string[][]; height: number }[] = [];
  let rowHeight = 0;
  for (const row of r.rows) {
    const lines = row.map((cell) => wrap(ctx, cell, cellWidth - 15));
    const height = Math.max(1, ...lines.map((v) => v.length)) * 21 + 13;
    if (top + waveHeight + rowHeight + height + 160 > 16000) break;
    layouts.push({ lines, height });
    rowHeight += height;
  }
  canvas.height = top + waveHeight + rowHeight + 132;
  ctx.fillStyle = "#f4f7f7";
  ctx.fillRect(0, 0, width, canvas.height);
  ctx.fillStyle = "#142630";
  ctx.fillRect(0, 0, width, 82);
  font(26, true);
  ctx.fillStyle = "#f5ffff";
  ctx.fillText(r.title, left, 38);
  font(15);
  ctx.fillStyle = "#b3cace";
  ctx.fillText("NetPulse 网脉   ·   " + r.at, left, 66);
  font(18);
  ctx.fillStyle = "#233f46";
  intro.forEach((s, i) => ctx.fillText(s, left, 113 + i * 27));
  let y = top;
  if (r.wave.length) {
    const h = 70;
    ctx.fillStyle = "#e0e9eb";
    ctx.fillRect(left, y, area, h);
    const max = r.wave.reduce<number>((n, v) => Math.max(n, v || 0), 1);
    // Draw each pixel column's min/max envelope so short spikes survive downsampling.
    for (let col = 0; col < Math.min(r.wave.length, area); col++) {
      const n = Math.min(r.wave.length, area),
        start = Math.floor((col * r.wave.length) / n),
        end = Math.floor(((col + 1) * r.wave.length) / n);
      let min = max,
        peak = 0,
        received = 0,
        loss = false;
      for (let i = start; i < end; i++) {
        const v = r.wave[i];
        if (v === null) {
          loss = true;
          continue;
        }
        min = Math.min(min, v);
        peak = Math.max(peak, v);
        received++;
      }
      const x = left + (col * area) / n;
      if (received) {
        ctx.fillStyle = "#15705d";
        ctx.fillRect(
          x,
          y + h - 2 - (peak / max) * (h - 4),
          Math.max(1, area / n - 1),
          Math.max(2, ((peak - min) / max) * (h - 4)),
        );
      }
      if (loss) {
        ctx.fillStyle = "#b42f3d";
        ctx.fillRect(x, y + h - 4, Math.max(1, area / n - 1), 4);
      }
    }
    font(14);
    ctx.fillStyle = "#40565e";
    ctx.fillText(
      "往返耗时 0–" + Number(max.toFixed(2)) + " ms   ·   红标为未响应",
      left,
      y + h + 21,
    );
    y += waveHeight;
  }
  ctx.fillStyle = "#d7e5e2";
  ctx.fillRect(left, y, area, 35);
  font(15, true);
  ctx.fillStyle = "#203a42";
  r.columns.forEach((label, i) =>
    ctx.fillText(label, left + i * cellWidth + 7, y + 23),
  );
  y += 35;
  layouts.forEach(({ lines, height }, index) => {
    ctx.fillStyle = index % 2 ? "#f2f7f7" : "#ffffff";
    ctx.fillRect(left, y, area, height);
    ctx.fillStyle = "#162e36";
    font(15);
    lines.forEach((parts, col) =>
      parts.forEach((s, i) =>
        ctx.fillText(s, left + col * cellWidth + 7, y + 22 + i * 21),
      ),
    );
    y += height;
  });
  ctx.fillStyle = "#48626a";
  font(15);
  ctx.fillText(
    layouts.length === r.rows.length
      ? "明细 " + r.rows.length + " 条"
      : "长图显示 " +
          layouts.length +
          " / " +
          r.rows.length +
          " 条，完整明细见 A4 验收单。",
    left,
    y + 34,
  );
  const url = canvas.toDataURL("image/png");
  if (!url.startsWith("data:image/png;base64,")) throw Error("图片生成失败");
  return url.slice(url.indexOf(",") + 1);
}
