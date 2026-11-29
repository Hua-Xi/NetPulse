import { maskAddresses } from "./sharePrivacy";

export type WallTile = {
  name: string;
  ip: string;
  captured: string;
  jpeg: string;
  message: string;
};

export function createMosaic(count: number, size: number, masked: boolean) {
  if (![4, 9, 16].includes(size) || count < 1 || count > 128)
    throw new Error("请先抓取这一页的画面");
  const cols = Math.sqrt(size),
    width = 480,
    height = 330;
  const canvas = document.createElement("canvas");
  canvas.width = cols * width;
  canvas.height = Math.ceil(count / cols) * height;
  const context = canvas.getContext("2d");
  if (!context) throw new Error("浏览器无法合成图片");
  const ctx = context;
  const styles = getComputedStyle(document.documentElement);
  const color = (key: string) => styles.getPropertyValue(key).trim();
  ctx.fillStyle = color("--canvas");
  ctx.fillRect(0, 0, canvas.width, canvas.height);
  async function add(tiles: WallTile[], offset: number) {
    await Promise.all(
      tiles.map(async (tile, n) => {
        const index = offset + n;
        const x = (index % cols) * width,
          y = Math.floor(index / cols) * height;
        let online = false;
        if (tile.jpeg) {
          const img = new Image();
          img.src = tile.jpeg;
          try {
            await img.decode();
            const scale = Math.min((width - 8) / img.width, 252 / img.height);
            const w = img.width * scale,
              h = img.height * scale;
            ctx.drawImage(img, x + (width - w) / 2, y + (252 - h) / 2, w, h);
            online = true;
          } catch {
            /* A failed tile still carries its point and capture time. */
          }
        }
        const safe = (s: string) => (masked ? maskAddresses(s) : s);
        ctx.fillStyle = color("--surface");
        ctx.fillRect(x + 2, y + 253, width - 4, height - 257);
        ctx.fillStyle = color("--ink");
        ctx.font = 'bold 19px "Microsoft YaHei UI", sans-serif';
        ctx.fillText(safe(tile.name || tile.ip), x + 12, y + 279, width - 24);
        ctx.fillStyle = color(online ? "--accent" : "--warning");
        ctx.font = '15px "Microsoft YaHei UI", sans-serif';
        ctx.fillText(
          safe(
            [tile.ip, online ? "在线" : "未取得画面", tile.captured].join(
              " · ",
            ),
          ),
          x + 12,
          y + 309,
          width - 24,
        );
      }),
    );
  }
  return { add, encode: () => canvas.toDataURL("image/png").split(",")[1] };
}

export async function mosaic(tiles: WallTile[], size: number, masked: boolean) {
  const image = createMosaic(tiles.length, size, masked);
  await image.add(tiles, 0);
  return image.encode();
}
