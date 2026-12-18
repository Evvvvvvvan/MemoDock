import { execFileSync } from 'node:child_process';
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import zlib from 'node:zlib';

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const ASSETS_DIR = path.resolve(__dirname, '..', 'assets');
fs.mkdirSync(ASSETS_DIR, { recursive: true });

// --- Minimal Zero-Dependency PNG Encoder (RGBA 8-bit) ---
const CRC_TABLE = new Uint32Array(256);
for (let n = 0; n < 256; n++) {
  let c = n;
  for (let k = 0; k < 8; k++) {
    c = (c & 1) ? (0xedb88320 ^ (c >>> 1)) : (c >>> 1);
  }
  CRC_TABLE[n] = c >>> 0;
}

function crc32(buf) {
  let c = 0xffffffff;
  for (let i = 0; i < buf.length; i++) {
    c = CRC_TABLE[(c ^ buf[i]) & 0xff] ^ (c >>> 8);
  }
  return (c ^ 0xffffffff) >>> 0;
}

function makeChunk(type, data) {
  const typeBuf = Buffer.from(type, 'ascii');
  const lenBuf = Buffer.alloc(4);
  lenBuf.writeUInt32BE(data.length, 0);
  const crcBuf = Buffer.alloc(4);
  crcBuf.writeUInt32BE(crc32(Buffer.concat([typeBuf, data])), 0);
  return Buffer.concat([lenBuf, typeBuf, data, crcBuf]);
}

function encodePng(width, height, rgba) {
  const stride = width * 4;
  const raw = Buffer.alloc((stride + 1) * height);
  for (let y = 0; y < height; y++) {
    raw[y * (stride + 1)] = 0; // filter None
    rgba.copy(raw, y * (stride + 1) + 1, y * stride, (y + 1) * stride);
  }
  const ihdr = Buffer.alloc(13);
  ihdr.writeUInt32BE(width, 0);
  ihdr.writeUInt32BE(height, 4);
  ihdr[8] = 8; // bit depth
  ihdr[9] = 6; // RGBA
  ihdr[10] = 0;
  ihdr[11] = 0;
  ihdr[12] = 0;

  const compressed = zlib.deflateSync(raw, { level: 9 });
  return Buffer.concat([
    Buffer.from([137, 80, 78, 71, 13, 10, 26, 10]),
    makeChunk('IHDR', ihdr),
    makeChunk('IDAT', compressed),
    makeChunk('IEND', Buffer.alloc(0)),
  ]);
}

// --- SDF Geometry Primitives (in normalized coordinates, -1..1 or 0..1) ---
function clamp(v, lo = 0, hi = 1) {
  return v < lo ? lo : v > hi ? hi : v;
}

function smoothstep(edge0, edge1, x) {
  const t = clamp((x - edge0) / (edge1 - edge0), 0, 1);
  return t * t * (3 - 2 * t);
}

function lerp(a, b, t) {
  return a + (b - a) * t;
}

// Continuous Apple-style squircle SDF (approximate signed distance)
function sdSquircle(x, y, halfSize, power = 4.8) {
  const ax = Math.abs(x) / halfSize;
  const ay = Math.abs(y) / halfSize;
  const r = Math.pow(Math.pow(ax, power) + Math.pow(ay, power), 1 / power);
  return (r - 1) * halfSize;
}

function sdRoundedBox(px, py, cx, cy, hw, hh, r) {
  const dx = Math.abs(px - cx) - (hw - r);
  const dy = Math.abs(py - cy) - (hh - r);
  const out = Math.hypot(Math.max(dx, 0), Math.max(dy, 0));
  const inside = Math.min(Math.max(dx, dy), 0);
  return out + inside - r;
}

function sdCircle(px, py, cx, cy, r) {
  return Math.hypot(px - cx, py - cy) - r;
}

function sdSegment(px, py, ax, ay, bx, by) {
  const pax = px - ax;
  const pay = py - ay;
  const bax = bx - ax;
  const bay = by - ay;
  const h = clamp((pax * bax + pay * bay) / (bax * bax + bay * bay), 0, 1);
  return Math.hypot(pax - bax * h, pay - bay * h);
}

// Rounded U-shaped dock cradle (bottom-arc + vertical arms with smooth rounded ends)
function sdDockCradle(px, py, cx, cy, halfW, armTopY, bottomY, cornerR, thickness) {
  // Construct outer box minus inner top opening, simplified via exact U-path distance:
  // Path goes from (-halfW, armTopY) -> (-halfW, bottomY - cornerR) -> bottom arc -> (+halfW, bottomY - cornerR) -> (+halfW, armTopY)
  const x = Math.abs(px - cx);
  const y = py - cy;
  const innerX = halfW - cornerR;
  const arcCenterY = bottomY - cornerR;

  let dPath;
  if (y < arcCenterY) {
    // Closest to vertical arm segment (halfW, armTopY) -> (halfW, arcCenterY)
    dPath = sdSegment(x, y, halfW, armTopY, halfW, arcCenterY);
  } else if (x <= innerX) {
    // Closest to flat bottom segment (0, bottomY) -> (innerX, bottomY)
    dPath = Math.abs(y - bottomY);
  } else {
    // Corner quarter-circle centered at (innerX, arcCenterY) with radius cornerR
    const dCenter = Math.hypot(x - innerX, y - arcCenterY);
    dPath = Math.abs(dCenter - cornerR);
  }
  return dPath - thickness * 0.5;
}

// Four-pointed precision star / spark SDF
function sdSpark(px, py, cx, cy, radius) {
  const x = Math.abs(px - cx) / radius;
  const y = Math.abs(py - cy) / radius;
  // Superellipse with p = 0.55 creates a razor-crisp Apple/Linear four-point spark
  const p = 0.58;
  const val = Math.pow(Math.pow(x, p) + Math.pow(y, p), 1 / p);
  return (val - 1) * radius * 0.55;
}

// Alpha-over compositing (premultiplied-safe straight RGBA)
function blendOver(dst, srcR, srcG, srcB, srcA) {
  if (srcA <= 0) return dst;
  const a = clamp(srcA, 0, 1);
  const outA = a + dst[3] * (1 - a);
  if (outA <= 1e-6) return [0, 0, 0, 0];
  const r = (srcR * a + dst[0] * dst[3] * (1 - a)) / outA;
  const g = (srcG * a + dst[1] * dst[3] * (1 - a)) / outA;
  const b = (srcB * a + dst[2] * dst[3] * (1 - a)) / outA;
  return [r, g, b, outA];
}

// --- Render 1024x1024 Original MemoDock App Icon ---
function renderAppIcon(size = 1024) {
  const rgba = Buffer.alloc(size * size * 4);
  const aa = 1.35 / size; // crisp anti-alias width in normalized units

  for (let py = 0; py < size; py++) {
    const ny = ((py + 0.5) / size) * 2 - 1; // -1 .. +1
    for (let px = 0; px < size; px++) {
      const nx = ((px + 0.5) / size) * 2 - 1; // -1 .. +1
      let col = [0, 0, 0, 0];

      // 1. Soft macOS ambient drop shadow under squircle (smooth zero-cutoff fade)
      const shadowDist = sdSquircle(nx, ny - 0.032, 0.805, 4.9);
      if (shadowDist < 0.18) {
        const falloff = 1 - smoothstep(0.0, 0.18, Math.max(shadowDist, 0));
        const shadowAlpha = Math.exp(-Math.max(shadowDist + 0.01, 0) * 22) * falloff * 0.30;
        col = blendOver(col, 6, 10, 28, shadowAlpha);
      }

      // 2. Main macOS squircle base (824x824 inside 1024x1024 => halfSize ~0.805)
      const baseD = sdSquircle(nx, ny, 0.805, 4.9);
      const baseAlpha = 1 - smoothstep(-aa, aa, baseD);
      if (baseAlpha > 0.001) {
        // Deep refined obsidian-indigo linear gradient + soft luminous aurora
        const gradT = clamp((nx * 0.38 + ny * 0.62 + 0.95) / 1.9, 0, 1);
        let bgR = lerp(17, 37, gradT);
        let bgG = lerp(24, 34, gradT);
        let bgB = lerp(58, 96, gradT);

        // Top-left indigo luminous glow
        const glow1 = Math.exp(-((nx + 0.42) ** 2 + (ny + 0.52) ** 2) * 2.4);
        bgR += glow1 * 62;
        bgG += glow1 * 74;
        bgB += glow1 * 165;

        // Bottom-right serene cyan-blue harbor reflection
        const glow2 = Math.exp(-((nx - 0.48) ** 2 + (ny - 0.56) ** 2) * 2.8);
        bgR += glow2 * 18;
        bgG += glow2 * 112;
        bgB += glow2 * 158;

        // Subtle center dark depth to make foreground glass pop
        const centerVignette = Math.exp(-(nx * nx + ny * ny) * 1.4);
        bgR = lerp(bgR, bgR * 0.92, centerVignette * 0.25);
        bgG = lerp(bgG, bgG * 0.95, centerVignette * 0.25);

        col = blendOver(col, clamp(bgR, 0, 255), clamp(bgG, 0, 255), clamp(bgB, 0, 255), baseAlpha);

        // 3. Subtle concentric harbor grid / radar rings (very low opacity)
        const ringDist = Math.abs(Math.hypot(nx, ny + 0.06) - 0.58);
        const ringA = (1 - smoothstep(0, 0.006, ringDist)) * 0.055 * baseAlpha;
        if (ringA > 0.001) {
          col = blendOver(col, 165, 195, 255, ringA);
        }

        // 4. Inner glass specular rim highlight on top & subtle border around squircle
        const rimBand = 1 - smoothstep(0.0, 0.016, Math.abs(baseD + 0.008));
        const topSpec = clamp((-ny + 0.55) * 0.8, 0.12, 1.0);
        col = blendOver(col, 224, 236, 255, rimBand * topSpec * 0.26 * baseAlpha);

        // 5. Back memory card (layered frosted glass, slightly higher & narrower)
        const backCardShadow = sdRoundedBox(nx, ny - 0.025, 0, -0.27, 0.28, 0.16, 0.075);
        if (backCardShadow < 0.09) {
          col = blendOver(col, 5, 9, 26, Math.exp(-Math.max(backCardShadow, 0) * 26) * 0.28 * baseAlpha);
        }
        const backCardD = sdRoundedBox(nx, ny, 0, -0.27, 0.275, 0.155, 0.072);
        const backCardA = (1 - smoothstep(-aa, aa, backCardD)) * baseAlpha;
        if (backCardA > 0.001) {
          const ct = clamp((ny + 0.44) / 0.34, 0, 1);
          col = blendOver(col, lerp(138, 108, ct), lerp(164, 134, ct), lerp(255, 245, ct), backCardA * 0.36);
          const rim = 1 - smoothstep(0, 0.012, Math.abs(backCardD + 0.006));
          col = blendOver(col, 235, 244, 255, rim * 0.34 * backCardA);
        }

        // 6. Front primary memory card (bright frosted glass capsule moored inside the dock)
        const cardShadow = sdRoundedBox(nx, ny - 0.032, 0, -0.055, 0.355, 0.225, 0.092);
        if (cardShadow < 0.12) {
          col = blendOver(col, 4, 8, 28, Math.exp(-Math.max(cardShadow, 0) * 22) * 0.40 * baseAlpha);
        }
        const cardD = sdRoundedBox(nx, ny, 0, -0.06, 0.35, 0.22, 0.088);
        const cardA = (1 - smoothstep(-aa, aa, cardD)) * baseAlpha;
        if (cardA > 0.001) {
          const ct = clamp((nx * 0.3 + ny * 0.7 + 0.35) / 0.7, 0, 1);
          const cr = lerp(255, 224, ct);
          const cg = lerp(255, 236, ct);
          const cb = lerp(255, 255, ct);
          col = blendOver(col, cr, cg, cb, cardA * 0.94);

          // Crisp colored memory bars inside the front card (representing structured AI chat lines)
          const line1 = sdRoundedBox(nx, ny, -0.045, -0.14, 0.17, 0.025, 0.024);
          const line1A = (1 - smoothstep(-aa, aa, line1)) * cardA;
          if (line1A > 0.001) {
            const lt = clamp((nx + 0.22) / 0.34, 0, 1);
            col = blendOver(col, lerp(79, 56, lt), lerp(70, 189, lt), lerp(229, 248, lt), line1A * 0.92);
          }

          const line2 = sdRoundedBox(nx, ny, -0.09, -0.055, 0.125, 0.022, 0.021);
          const line2A = (1 - smoothstep(-aa, aa, line2)) * cardA;
          if (line2A > 0.001) {
            col = blendOver(col, 99, 102, 241, line2A * 0.42);
          }

          const line3 = sdRoundedBox(nx, ny, -0.06, 0.025, 0.155, 0.022, 0.021);
          const line3A = (1 - smoothstep(-aa, aa, line3)) * cardA;
          if (line3A > 0.001) {
            col = blendOver(col, 148, 163, 184, line3A * 0.40);
          }

          // Luminous AI spark emblem on right side of front card
          const sparkGlow = Math.exp(-((nx - 0.185) ** 2 + (ny + 0.045) ** 2) * 65);
          col = blendOver(col, 56, 189, 248, sparkGlow * 0.35 * cardA);

          const sparkD = sdSpark(nx, ny, 0.185, -0.045, 0.072);
          const sparkA = (1 - smoothstep(-aa, aa, sparkD)) * cardA;
          if (sparkA > 0.001) {
            const st = clamp((ny + 0.11) / 0.13, 0, 1);
            col = blendOver(col, lerp(79, 14, st), lerp(70, 165, st), lerp(229, 233, st), sparkA);
          }

          // Inner glass edge highlight on card
          const cardRim = 1 - smoothstep(0, 0.011, Math.abs(cardD + 0.005));
          col = blendOver(col, 255, 255, 255, cardRim * 0.7 * cardA);
        }

        // 7. Foreground U-shaped Harbor Dock Cradle anchoring the cards
        const dockShadow = sdDockCradle(nx, ny - 0.032, 0, 0, 0.47, 0.04, 0.435, 0.185, 0.095);
        if (dockShadow < 0.12) {
          col = blendOver(col, 4, 8, 28, Math.exp(-Math.max(dockShadow, 0) * 20) * 0.45 * baseAlpha);
        }

        // Subtle cyan-indigo underglow around the dock cradle
        const dockD = sdDockCradle(nx, ny, 0, 0, 0.47, 0.03, 0.43, 0.185, 0.092);
        if (dockD > 0 && dockD < 0.18) {
          const halo = Math.exp(-dockD * 18) * 0.24 * baseAlpha;
          col = blendOver(col, 99, 179, 255, halo);
        }

        const dockA = (1 - smoothstep(-aa, aa, dockD)) * baseAlpha;
        if (dockA > 0.001) {
          // Luminous pearl-cyan-white metallic gradient across the dock cradle
          const dt = clamp((ny - 0.0) / 0.48, 0, 1);
          const dr = lerp(255, 196, dt);
          const dg = lerp(255, 224, dt);
          const db = lerp(255, 255, dt);
          col = blendOver(col, dr, dg, db, dockA);

          // Specular highlight stripe inside the dock cradle
          const innerRidge = 1 - smoothstep(0, 0.024, Math.abs(dockD + 0.025));
          col = blendOver(col, 255, 255, 255, innerRidge * 0.55 * dockA);
        }

        // 8. Center mooring beacon dot under the dock cradle bottom center (subtle signature detail)
        const beaconD = sdRoundedBox(nx, ny, 0, 0.43, 0.082, 0.016, 0.015);
        const beaconA = (1 - smoothstep(-aa, aa, beaconD)) * dockA;
        if (beaconA > 0.001) {
          col = blendOver(col, 79, 70, 229, beaconA * 0.88);
        }
      }

      const idx = (py * size + px) * 4;
      rgba[idx] = Math.round(clamp(col[0], 0, 255));
      rgba[idx + 1] = Math.round(clamp(col[1], 0, 255));
      rgba[idx + 2] = Math.round(clamp(col[2], 0, 255));
      rgba[idx + 3] = Math.round(clamp(col[3] * 255, 0, 255));
    }
  }

  return encodePng(size, size, rgba);
}

// --- Render Crisp macOS Menu Bar Template Icon (18x18 & 36x36 @2x) ---
// Uses 4x supersampling for razor-sharp retina anti-aliasing on black-only alpha template
function renderTrayTemplate(size) {
  const rgba = Buffer.alloc(size * size * 4);
  const ss = 4;
  const invTotal = 1 / (ss * ss);

  for (let py = 0; py < size; py++) {
    for (let px = 0; px < size; px++) {
      let alphaSum = 0;
      for (let sy = 0; sy < ss; sy++) {
        for (let sx = 0; sx < ss; sx++) {
          const nx = ((px + (sx + 0.5) / ss) / size) * 2 - 1;
          const ny = ((py + (sy + 0.5) / ss) / size) * 2 - 1;

          // U-shaped harbor dock cradle
          const dockD = sdDockCradle(nx, ny, 0, 0.06, 0.62, -0.05, 0.56, 0.26, 0.19);
          // Floating memory capsule nestled inside the dock
          const cardD = sdRoundedBox(nx, ny, 0, -0.22, 0.42, 0.28, 0.14);
          // Cutout slit inside card for airy legibility at 18px
          const slitD = sdRoundedBox(nx, ny, 0, -0.22, 0.21, 0.06, 0.055);

          const inCard = cardD <= 0 && slitD > 0;
          const inDock = dockD <= 0;
          if (inCard || inDock) {
            alphaSum += 1;
          }
        }
      }
      const alpha = alphaSum * invTotal;
      const idx = (py * size + px) * 4;
      rgba[idx] = 0;
      rgba[idx + 1] = 0;
      rgba[idx + 2] = 0;
      rgba[idx + 3] = Math.round(clamp(alpha, 0, 1) * 255);
    }
  }

  return encodePng(size, size, rgba);
}

// --- Generate All Assets ---
console.log('Generating MemoDock 1024x1024 app icon...');
const iconPngPath = path.join(ASSETS_DIR, 'icon.png');
fs.writeFileSync(iconPngPath, renderAppIcon(1024));

console.log('Generating macOS tray template icons (18x18 & 36x36 @2x)...');
fs.writeFileSync(path.join(ASSETS_DIR, 'trayTemplate.png'), renderTrayTemplate(18));
fs.writeFileSync(path.join(ASSETS_DIR, 'trayTemplate@2x.png'), renderTrayTemplate(36));

// Build real macOS .icns via iconutil + sips
const iconsetDir = path.join(ASSETS_DIR, 'MemoDock.iconset');
fs.rmSync(iconsetDir, { recursive: true, force: true });
fs.mkdirSync(iconsetDir, { recursive: true });

const icnsSizes = [
  ['icon_16x16.png', 16],
  ['icon_16x16@2x.png', 32],
  ['icon_32x32.png', 32],
  ['icon_32x32@2x.png', 64],
  ['icon_128x128.png', 128],
  ['icon_128x128@2x.png', 256],
  ['icon_256x256.png', 256],
  ['icon_256x256@2x.png', 512],
  ['icon_512x512.png', 512],
  ['icon_512x512@2x.png', 1024],
];

for (const [name, px] of icnsSizes) {
  const out = path.join(iconsetDir, name);
  if (px === 1024) {
    fs.copyFileSync(iconPngPath, out);
  } else {
    execFileSync('sips', ['-z', String(px), String(px), iconPngPath, '--out', out], { stdio: 'ignore' });
  }
}

const icnsPath = path.join(ASSETS_DIR, 'icon.icns');
execFileSync('iconutil', ['-c', 'icns', iconsetDir, '-o', icnsPath]);
fs.rmSync(iconsetDir, { recursive: true, force: true });

console.log('Generated assets successfully:', {
  iconPng: iconPngPath,
  iconIcns: icnsPath,
  tray1x: path.join(ASSETS_DIR, 'trayTemplate.png'),
  tray2x: path.join(ASSETS_DIR, 'trayTemplate@2x.png'),
});
