import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import zlib from 'node:zlib';

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const EXT_ROOT = path.resolve(__dirname, '..');
const ASSETS_DIR = path.join(EXT_ROOT, 'assets');
const ICONS_DIR = path.join(ASSETS_DIR, 'icons');

const SIZES = [16, 32, 48, 128];

// Precompute CRC32 table for valid PNG chunks
const CRC_TABLE = new Uint32Array(256);
for (let i = 0; i < 256; i++) {
  let c = i;
  for (let k = 0; k < 8; k++) {
    c = (c & 1) !== 0 ? 0xedb88320 ^ (c >>> 1) : c >>> 1;
  }
  CRC_TABLE[i] = c >>> 0;
}

function crc32(buf) {
  let crc = 0xffffffff;
  for (let i = 0; i < buf.length; i++) {
    crc = CRC_TABLE[(crc ^ buf[i]) & 0xff] ^ (crc >>> 8);
  }
  return (crc ^ 0xffffffff) >>> 0;
}

function makeChunk(type, data) {
  const typeBuf = Buffer.from(type, 'ascii');
  const lenBuf = Buffer.alloc(4);
  lenBuf.writeUInt32BE(data.length, 0);
  const crcInput = Buffer.concat([typeBuf, data]);
  const crcBuf = Buffer.alloc(4);
  crcBuf.writeUInt32BE(crc32(crcInput), 0);
  return Buffer.concat([lenBuf, typeBuf, data, crcBuf]);
}

function encodePng(width, height, rgba) {
  const signature = Buffer.from([137, 80, 78, 71, 13, 10, 26, 10]);

  const ihdr = Buffer.alloc(13);
  ihdr.writeUInt32BE(width, 0);
  ihdr.writeUInt32BE(height, 4);
  ihdr[8] = 8; // bit depth
  ihdr[9] = 6; // RGBA
  ihdr[10] = 0; // compression
  ihdr[11] = 0; // filter
  ihdr[12] = 0; // interlace

  const stride = width * 4;
  const raw = Buffer.alloc((stride + 1) * height);
  for (let y = 0; y < height; y++) {
    const rowStart = y * (stride + 1);
    raw[rowStart] = 0; // filter type None
    rgba.copy(raw, rowStart + 1, y * stride, (y + 1) * stride);
  }

  const compressed = zlib.deflateSync(raw, { level: 9 });
  return Buffer.concat([
    signature,
    makeChunk('IHDR', ihdr),
    makeChunk('IDAT', compressed),
    makeChunk('IEND', Buffer.alloc(0)),
  ]);
}

// Signed Distance Field primitives in normalized [0, 1] coordinates
function clamp(v, lo, hi) {
  return v < lo ? lo : v > hi ? hi : v;
}

function lerp(a, b, t) {
  return a + (b - a) * t;
}

function smoothstep(edge0, edge1, x) {
  const t = clamp((x - edge0) / (edge1 - edge0), 0, 1);
  return t * t * (3 - 2 * t);
}

function sdRoundedBox(px, py, cx, cy, hx, hy, r) {
  const qx = Math.abs(px - cx) - hx + r;
  const qy = Math.abs(py - cy) - hy + r;
  const ox = Math.max(qx, 0);
  const oy = Math.max(qy, 0);
  return Math.hypot(ox, oy) + Math.min(Math.max(qx, qy), 0) - r;
}

function sdCircle(px, py, cx, cy, r) {
  return Math.hypot(px - cx, py - cy) - r;
}

function sdSegment(px, py, ax, ay, bx, by) {
  const pax = px - ax;
  const pay = py - ay;
  const bax = bx - ax;
  const bay = by - ay;
  const denom = bax * bax + bay * bay;
  const h = denom > 0 ? clamp((pax * bax + pay * bay) / denom, 0, 1) : 0;
  return Math.hypot(pax - bax * h, pay - bay * h);
}

// Lower-hemisphere rounded dock cradle arc centered at (cx, cy)
function sdDockArc(px, py, cx, cy, radius, halfThickness, angleLimit) {
  const dx = px - cx;
  const dy = py - cy;
  const angle = Math.atan2(dy, dx); // bottom is +PI/2
  const minA = Math.PI / 2 - angleLimit;
  const maxA = Math.PI / 2 + angleLimit;

  if (angle >= minA && angle <= maxA) {
    return Math.abs(Math.hypot(dx, dy) - radius) - halfThickness;
  }
  const ex1 = cx + Math.cos(minA) * radius;
  const ey1 = cy + Math.sin(minA) * radius;
  const ex2 = cx + Math.cos(maxA) * radius;
  const ey2 = cy + Math.sin(maxA) * radius;
  const d1 = Math.hypot(px - ex1, py - ey1);
  const d2 = Math.hypot(px - ex2, py - ey2);
  return Math.min(d1, d2) - halfThickness;
}

function blendOver(dst, src) {
  const sa = src[3];
  const da = dst[3];
  const outA = sa + da * (1 - sa);
  if (outA <= 1e-6) return [0, 0, 0, 0];
  return [
    (src[0] * sa + dst[0] * da * (1 - sa)) / outA,
    (src[1] * sa + dst[1] * da * (1 - sa)) / outA,
    (src[2] * sa + dst[2] * da * (1 - sa)) / outA,
    outA,
  ];
}

function sampleIcon(u, v, pxScale) {
  // Base squircle shape (inset slightly for clean edges at 16px)
  const pad = 0.04;
  const dBase = sdRoundedBox(u, v, 0.5, 0.5, 0.5 - pad, 0.5 - pad, 0.22);
  const aa = Math.max(0.004, pxScale * 0.7);
  const baseAlpha = 1 - smoothstep(-aa, aa, dBase);
  if (baseAlpha <= 0.001) {
    return [0, 0, 0, 0];
  }

  // Deep navy -> electric indigo -> cyan-teal diagonal gradient
  const diag = clamp(u * 0.72 + (1 - v) * 0.62 - 0.16, 0, 1);
  let r, g, b;
  if (diag < 0.52) {
    const t = diag / 0.52;
    r = lerp(11, 29, t);   // #0B132B -> #1D4ED8
    g = lerp(19, 78, t);
    b = lerp(43, 216, t);
  } else {
    const t = (diag - 0.52) / 0.48;
    r = lerp(29, 6, t);    // #1D4ED8 -> #06B6D4
    g = lerp(78, 182, t);
    b = lerp(216, 212, t);
  }

  // Subtle top-right radial ambient glow for dimensional depth
  const glowDist = Math.hypot((u - 0.78) * 1.1, (v - 0.22) * 1.1);
  const glow = Math.max(0, 1 - glowDist / 0.65);
  const glowStr = glow * glow * 0.24;
  r = clamp(r + 56 * glowStr, 0, 255);
  g = clamp(g + 210 * glowStr, 0, 255);
  b = clamp(b + 248 * glowStr, 0, 255);

  // Crisp subtle inner luminous border ring
  const rimWidth = Math.max(0.018, pxScale * 0.9);
  const rimMask = smoothstep(-rimWidth * 1.6, -rimWidth * 0.4, dBase) * (1 - smoothstep(-rimWidth * 0.2, aa, dBase));
  const rimLight = lerp(0.12, 0.34, clamp((1 - v) * 0.7 + u * 0.3, 0, 1));
  r = lerp(r, 224, rimMask * rimLight);
  g = lerp(g, 242, rimMask * rimLight);
  b = lerp(b, 254, rimMask * rimLight);

  let col = [r, g, b, baseAlpha];

  // --- Foreground Mark: Conversation Memory Capsule docked in Harbor Cradle ---

  // 1. Soft drop shadow beneath foreground shapes
  const sy = v - 0.022;
  const dCapsuleShadow = sdRoundedBox(u, sy, 0.5, 0.405, 0.275, 0.165, 0.13);
  const dStemShadow = sdSegment(u, sy, 0.5, 0.54, 0.5, 0.75) - 0.036;
  const dArcShadow = sdDockArc(u, sy, 0.5, 0.535, 0.25, 0.044, 1.12);
  const dShadow = Math.min(dCapsuleShadow, dStemShadow, dArcShadow);
  const shadowAlpha = (1 - smoothstep(-0.01, 0.055, dShadow)) * 0.24 * baseAlpha;
  col = blendOver(col, [7, 12, 30, shadowAlpha]);

  // 2. Curved Harbor Dock / Anchor Cradle (soft luminous cyan-white gradient)
  const arcHalfThick = pxScale > 0.045 ? 0.048 : 0.041;
  const dArc = sdDockArc(u, v, 0.5, 0.535, 0.252, arcHalfThick, 1.10);
  // Anchor vertical dock stem connecting capsule to cradle
  const stemHalf = pxScale > 0.045 ? 0.040 : 0.033;
  const dStem = sdSegment(u, v, 0.5, 0.545, 0.5, 0.765) - stemHalf;
  // Tiny anchor cap at bottom center of dock
  const dDockMark = Math.min(dArc, dStem);
  const dockAlpha = (1 - smoothstep(-aa, aa, dDockMark)) * baseAlpha;
  if (dockAlpha > 0.001) {
    const tDock = clamp((v - 0.52) / 0.30, 0, 1);
    const dr = lerp(165, 224, 1 - tDock); // luminous ice-cyan (#A5F3FC -> #E0F2FE)
    const dg = lerp(243, 248, 1 - tDock);
    const db = lerp(252, 255, 1 - tDock);
    col = blendOver(col, [dr, dg, db, dockAlpha * 0.96]);
  }

  // 3. Upper Conversation Memory Capsule (pure crisp white with delicate blue bottom tint)
  const dCapsule = sdRoundedBox(u, v, 0.5, 0.40, 0.278, 0.165, 0.132);
  const capAlpha = (1 - smoothstep(-aa, aa, dCapsule)) * baseAlpha;
  if (capAlpha > 0.001) {
    const tCap = clamp((v - 0.24) / 0.32, 0, 1);
    const cr = lerp(255, 238, tCap);
    const cg = lerp(255, 246, tCap);
    const cb = 255;
    col = blendOver(col, [cr, cg, cb, capAlpha]);
  }

  // 4. Three rhythmic Memory Pulse Nodes inside the capsule (deep indigo -> cyan)
  const dotR = pxScale > 0.045 ? 0.052 : 0.045;
  const dots = [
    { x: 0.365, y: 0.40, c: [29, 78, 216] },   // royal indigo
    { x: 0.500, y: 0.40, c: [37, 99, 235] },   // vivid blue
    { x: 0.635, y: 0.40, c: [8, 145, 178] },   // bright cyan-teal
  ];
  for (const dot of dots) {
    const dd = sdCircle(u, v, dot.x, dot.y, dotR);
    const da = (1 - smoothstep(-aa, aa, dd)) * capAlpha;
    if (da > 0.001) {
      col = blendOver(col, [dot.c[0], dot.c[1], dot.c[2], da]);
    }
  }

  return col;
}

function renderIconPng(size) {
  const ss = size <= 32 ? 8 : 4; // 8x8 supersampling for crisp small icons, 4x4 for larger
  const rgba = Buffer.alloc(size * size * 4);
  const pxScale = 1 / size;

  for (let y = 0; y < size; y++) {
    for (let x = 0; x < size; x++) {
      let accR = 0;
      let accG = 0;
      let accB = 0;
      let accA = 0;

      for (let sy = 0; sy < ss; sy++) {
        const v = (y + (sy + 0.5) / ss) / size;
        for (let sx = 0; sx < ss; sx++) {
          const u = (x + (sx + 0.5) / ss) / size;
          const [r, g, b, a] = sampleIcon(u, v, pxScale);
          accR += r * a;
          accG += g * a;
          accB += b * a;
          accA += a;
        }
      }

      const samples = ss * ss;
      const outA = accA / samples;
      const idx = (y * size + x) * 4;
      if (outA > 1e-5) {
        rgba[idx] = Math.round(clamp(accR / accA, 0, 255));
        rgba[idx + 1] = Math.round(clamp(accG / accA, 0, 255));
        rgba[idx + 2] = Math.round(clamp(accB / accA, 0, 255));
        rgba[idx + 3] = Math.round(clamp(outA * 255, 0, 255));
      } else {
        rgba[idx] = 0;
        rgba[idx + 1] = 0;
        rgba[idx + 2] = 0;
        rgba[idx + 3] = 0;
      }
    }
  }

  return encodePng(size, size, rgba);
}

const SVG_MASTER = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 128 128" fill="none">
  <defs>
    <linearGradient id="md-bg" x1="12" y1="116" x2="116" y2="12" gradientUnits="userSpaceOnUse">
      <stop offset="0%" stop-color="#0B132B"/>
      <stop offset="52%" stop-color="#1D4ED8"/>
      <stop offset="100%" stop-color="#06B6D4"/>
    </linearGradient>
    <radialGradient id="md-glow" cx="78%" cy="22%" r="60%">
      <stop offset="0%" stop-color="#67E8F9" stop-opacity="0.32"/>
      <stop offset="100%" stop-color="#67E8F9" stop-opacity="0"/>
    </radialGradient>
    <linearGradient id="md-cap" x1="64" y1="30" x2="64" y2="72" gradientUnits="userSpaceOnUse">
      <stop offset="0%" stop-color="#FFFFFF"/>
      <stop offset="100%" stop-color="#EEF6FF"/>
    </linearGradient>
    <linearGradient id="md-dock" x1="64" y1="68" x2="64" y2="104" gradientUnits="userSpaceOnUse">
      <stop offset="0%" stop-color="#E0F2FE"/>
      <stop offset="100%" stop-color="#A5F3FC"/>
    </linearGradient>
  </defs>
  <rect x="5" y="5" width="118" height="118" rx="28" fill="url(#md-bg)"/>
  <rect x="5" y="5" width="118" height="118" rx="28" fill="url(#md-glow)"/>
  <rect x="6.25" y="6.25" width="115.5" height="115.5" rx="26.75" stroke="#E0F2FE" stroke-opacity="0.28" stroke-width="2.5"/>
  <path d="M35.2 82.8 A32.2 32.2 0 0 0 92.8 82.8" stroke="url(#md-dock)" stroke-width="10.5" stroke-linecap="round"/>
  <line x1="64" y1="70" x2="64" y2="98" stroke="url(#md-dock)" stroke-width="8.5" stroke-linecap="round"/>
  <rect x="28.4" y="30.1" width="71.2" height="42.2" rx="17" fill="url(#md-cap)"/>
  <circle cx="46.7" cy="51.2" r="5.8" fill="#1D4ED8"/>
  <circle cx="64" cy="51.2" r="5.8" fill="#2563EB"/>
  <circle cx="81.3" cy="51.2" r="5.8" fill="#0891B2"/>
</svg>
`;

export function generateAllIcons() {
  fs.mkdirSync(ICONS_DIR, { recursive: true });
  fs.writeFileSync(path.join(ASSETS_DIR, 'icon.svg'), SVG_MASTER, 'utf-8');

  const generated = [];
  for (const size of SIZES) {
    const png = renderIconPng(size);
    const outPath = path.join(ICONS_DIR, `icon${size}.png`);
    fs.writeFileSync(outPath, png);
    generated.push({ size, path: outPath, bytes: png.length });
  }
  return generated;
}

if (process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  const results = generateAllIcons();
  for (const item of results) {
    console.log(`[MemoDock Icons] Generated ${item.size}x${item.size} -> ${path.relative(EXT_ROOT, item.path)} (${item.bytes} bytes)`);
  }
}
