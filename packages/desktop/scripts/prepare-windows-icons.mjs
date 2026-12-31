// Build the premultiplied BGRA assets without depending on macOS/Cocoa.
import fs from 'node:fs/promises';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import sharp from 'sharp';

const root = fileURLToPath(new URL('../', import.meta.url));
const shared = path.resolve(root, '../shared/platforms');
const output = path.join(root, 'dist/native-assets/platforms');
await fs.mkdir(output, { recursive: true });
const files = (await fs.readdir(shared)).filter(name => /\.(png|svg|ico)$/.test(name)).sort()
  .map(name => path.join(shared, name));
files.push(path.join(root, 'assets/alma.png'));
const names = new Set();
for (const file of files) {
  const name = path.parse(file).name;
  if (names.has(name)) throw new Error(`Duplicate platform icon: ${name}`);
  names.add(name);
  let source = await fs.readFile(file);
  if (file.endsWith('.ico')) {
    // Pick the largest frame; existing project icons use both PNG and 32-bit DIB.
    const frames = [];
    for (let index = 0; index < source.readUInt16LE(4); index++) {
      const offset = 6 + index * 16;
      const frame = source.subarray(source.readUInt32LE(offset + 12),
        source.readUInt32LE(offset + 12) + source.readUInt32LE(offset + 8));
      frames.push({ frame, width: source[offset] || 256 });
    }
    const frame = frames.sort((a, b) => b.width - a.width)[0]?.frame;
    if (!frame) throw new Error(`ICO has no frame: ${file}`);
    if (frame.subarray(0, 8).equals(Buffer.from('89504e470d0a1a0a', 'hex'))) {
      source = frame;
    } else {
      const width = frame.readInt32LE(4), height = frame.readInt32LE(8) / 2;
      const header = frame.readUInt32LE(0);
      if (header !== 40 || frame.readUInt16LE(14) !== 32 || frame.readUInt32LE(16) !== 0
        || width < 1 || height < 1 || width > 256 || height > 256
        || frame.length < header + width * height * 4) throw new Error(`Unsupported ICO DIB: ${file}`);
      const rgba = Buffer.alloc(width * height * 4);
      const hasAlpha = Array.from({ length: width * height }, (_, i) => frame[header + i * 4 + 3]).some(Boolean);
      const mask = header + width * height * 4, maskStride = Math.ceil(width / 32) * 4;
      for (let y = 0; y < height; y++) {
        for (let x = 0; x < width; x++) {
          const src = header + ((height - y - 1) * width + x) * 4, dst = (y * width + x) * 4;
          rgba[dst] = frame[src + 2]; rgba[dst + 1] = frame[src + 1]; rgba[dst + 2] = frame[src];
          rgba[dst + 3] = hasAlpha ? frame[src + 3]
            : ((frame[mask + (height - y - 1) * maskStride + (x >> 3)] ?? 0) & (0x80 >> (x & 7))) ? 0 : 255;
        }
      }
      source = await sharp(rgba, { raw: { width, height, channels: 4 } }).png().toBuffer();
    }
  }
  const rgba = await sharp(source).resize(40, 40, { fit: 'contain', background: '#00000000' })
    .ensureAlpha().raw().toBuffer();
  const bgra = Buffer.alloc(40 * 40 * 4);
  for (let i = 0; i < rgba.length; i += 4) {
    const alpha = rgba[i + 3];
    bgra[i] = Math.round(rgba[i + 2] * alpha / 255);
    bgra[i + 1] = Math.round(rgba[i + 1] * alpha / 255);
    bgra[i + 2] = Math.round(rgba[i] * alpha / 255);
    bgra[i + 3] = alpha;
  }
  await fs.writeFile(path.join(output, `${name}.bgra`), bgra);
}
console.log(`Prepared ${files.length} Windows platform icons`);
