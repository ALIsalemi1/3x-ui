// Run with node from the repository root after installing frontend dependencies.
// Render Persian shaping and static artwork at build time, without server fonts.
const fs = require("node:fs");
const { chromium } = require("../../../../frontend/node_modules/playwright");
const font = (name) =>
  fs.readFileSync("frontend/src/assets/fonts/" + name + "-wght-normal.woff2").toString("base64");
async function main() {
  const browser = await chromium.launch({ channel: "chrome" });
  try {
    const page = await browser.newPage();
    for (const fa of [true, false]) {
      const result = await page.evaluate(
        async ({ fa, fonts }) => {
          for (const [name, data] of Object.entries(fonts)) {
            const face = new FontFace(name, "url(data:font/woff2;base64," + data + ")", {
              weight: "100 900",
            });
            document.fonts.add(await face.load());
          }
          const canvas = document.createElement("canvas");
          canvas.width = 1080;
          canvas.height = 1540;
          const c = canvas.getContext("2d");
          const white = "#f3f8ff",
            muted = "#adc5dd",
            mint = "#53e7c2",
            blue = "#76c6ff",
            gold = "#ffc66c",
            red = "#ff7783",
            gray = "#758da5";
          const x = (n) => (fa ? 1080 - n : n);
          const pick = (a, b) => (fa ? a : b);
          function text(s, X, y, size, color = white, weight = 700, align = "center", dir = "ltr") {
            c.direction = dir;
            c.fillStyle = color;
            c.textAlign = align;
            c.textBaseline = "middle";
            c.font = weight + " " + size + "px Manrope,Vazir,sans-serif";
            c.fillText(s, X, y);
          }
          function box(X, y, w, h, r, color) {
            c.fillStyle = color;
            c.beginPath();
            c.roundRect(X, y, w, h, r);
            c.fill();
          }
          function dot(X, y, r, color) {
            c.beginPath();
            c.arc(X, y, r, 0, Math.PI * 2);
            c.fillStyle = color;
            c.fill();
          }
          box(0, 0, 1080, 1540, 0, "#081423");
          const glow = c.createRadialGradient(x(884), 126, 0, x(884), 126, 520);
          glow.addColorStop(0, "#12505d");
          glow.addColorStop(1, "#0c2036");
          box(0, 0, 1080, 260, 0, glow);
          c.save();
          c.beginPath();
          c.rect(0, 0, 1080, 260);
          c.clip();
          c.translate(x(884), 130);
          for (let i = -16; i <= 16; i++)
            for (let j = -6; j <= 6; j++) dot(i * 23, j * 23, 1.5, "#8fdaf638");
          for (const r of [45, 87, 130, 172, 212]) {
            c.beginPath();
            c.arc(0, 0, r, 0, Math.PI * 2);
            c.strokeStyle = "#7edce34a";
            c.lineWidth = 2;
            c.stroke();
          }
          for (let i = 0; i < 100; i++) {
            c.beginPath();
            c.moveTo(0, 0);
            c.arc(0, 0, 172, -0.58 - i * 0.012, -0.58 - (i + 1) * 0.012, true);
            c.fillStyle = "rgba(70,255,209," + 0.55 * (1 - i / 100) + ")";
            c.fill();
          }
          c.beginPath();
          c.moveTo(0, 0);
          c.lineTo(144, -94);
          c.strokeStyle = mint;
          c.stroke();
          for (const [a, b] of [
            [0, 0],
            [95, -62],
            [-70, 52],
            [-33, -84],
            [74, 79],
          ]) {
            dot(a, b, 17, "#64ffd825");
            c.shadowColor = mint;
            c.shadowBlur = 18;
            dot(a, b, 7, "#adfff2");
            c.shadowBlur = 0;
          }
          c.restore();
          const start = pick("right", "left");
          text("S A L E M I   /   R A D A R", x(56), 52, 25, mint, 800, start);
          text(pick("کیفیت سرویس‌ها", "Service quality"), x(54), 123, 66, white, 850, start);
          text(
            pick("آخرین بررسی به وقت تهران", "Last check in Tehran"),
            x(56),
            209,
            32,
            muted,
            600,
            start,
          );
          const groups = [
            ["DE", "آلمان", "Germany", [1, 2, 0, 3, 4, 5]],
            ["AL", "آلبانی", "Albania", [1, 2, 0]],
            ["FI", "فنلاند", "Finland", [1, 2, 0]],
          ];
          let top = 284;
          for (const [code, faName, enName, rows] of groups) {
            const height = 92 + rows.length * 72;
            box(26, top, 1028, height, 30, "#253f57");
            box(28, top + 2, 1024, height - 4, 28, "#102339");
            box(28, top + 2, 1024, 78, [28, 28, 0, 0], "#19334d");
            const h = top + 42;
            box(x(92) - 37, h - 23, 74, 46, 12, "#27506e");
            text(code, x(92), h, 27, "#a1e2ff", 850);
            text(pick(faName, enName), x(147), h, 36, white, 800, start);
            text(pick("تأخیر", "Latency"), x(416), h, 30, muted);
            text(pick("پایداری", "Uptime"), x(642), h, 30, muted);
            text(pick("۶۰ دقیقهٔ اخیر", "Last 60 min"), x(888), h, 30, muted);
            rows.forEach((v, i) => {
              const y = top + 116 + i * 72;
              if (i) box(56, y - 36, 968, 2, 1, "#1d364d");
              const n = String(v > 2 ? v - 2 : v);
              const name =
                v === 0
                  ? pick("اوتباند", "Outbound")
                  : pick(
                      (v > 2 ? "مستقیم " : "تونل ") + String.fromCharCode(1776 + Number(n)),
                      (v > 2 ? "Direct " : "Tunnel ") + n,
                    );
              text(name, x(106), y, 35, white, 650, start, pick("rtl", "ltr"));
            });
            top += height + 20;
          }
          const keys = [
            [mint, "برقرار", "Online"],
            [gold, "اختلال", "Partial"],
            [red, "قطع", "Failed"],
            [gray, "غیرفعال", "Disabled"],
            ["#465d75", "بدون داده", "No data"],
          ];
          keys.forEach(([color, a, b], i) => {
            const offset = pick([72, 263, 470, 632, 866], [48, 235, 425, 617, 848])[i];
            dot(x(offset), 1500, 10, color);
            if (color === gray) dot(x(offset), 1500, 6, "#081423");
            text(pick(a, b), x(offset + 23), 1500, 29, muted, 650, start);
          });
          const png = () => canvas.toDataURL().split(",")[1];
          const bg = png();
          canvas.width = 760;
          canvas.height = 64;
          Array.from("0123456789.:%–").forEach((ch, i) =>
            text(ch, 24 + i * 48, 32, 36, white, 800),
          );
          text("ms", 714, 32, 27, blue, 700);
          return [bg, png()];
        },
        { fa, fonts: { Vazir: font("vazirmatn-arabic"), Manrope: font("manrope-latin") } },
      );
      for (const i of fa ? [0, 1] : [0])
        fs.writeFileSync(
          __dirname + "/" + (i ? "digits" : fa ? "fa" : "en") + ".png",
          Buffer.from(result[i], "base64"),
        );
    }
  } finally {
    await browser.close();
  }
}
main().catch((e) => {
  console.error(e);
  process.exitCode = 1;
});
