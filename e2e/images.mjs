// Test pictures built in memory: no binary fixtures in the repository.
import { deflateSync } from 'node:zlib'

const table = (() => {
  const t = new Array(256)
  for (let n = 0; n < 256; n++) {
    let c = n
    for (let k = 0; k < 8; k++) c = c & 1 ? 0xedb88320 ^ (c >>> 1) : c >>> 1
    t[n] = c >>> 0
  }
  return t
})()
const crc = buf => {
  let x = 0xffffffff
  for (const v of buf) x = table[(x ^ v) & 255] ^ (x >>> 8)
  return (x ^ 0xffffffff) >>> 0
}
const chunk = (type, data) => {
  const len = Buffer.alloc(4)
  len.writeUInt32BE(data.length)
  const typed = Buffer.concat([Buffer.from(type), data])
  const check = Buffer.alloc(4)
  check.writeUInt32BE(crc(typed))
  return Buffer.concat([len, typed, check])
}

// png builds a true-colour PNG with alpha. pixel(x, y) returns [r, g, b, a].
export function png(width, height, pixel) {
  const ihdr = Buffer.alloc(13)
  ihdr.writeUInt32BE(width, 0)
  ihdr.writeUInt32BE(height, 4)
  ihdr[8] = 8 // bit depth
  ihdr[9] = 6 // truecolour with alpha
  const rows = []
  for (let y = 0; y < height; y++) {
    const row = Buffer.alloc(1 + width * 4)
    for (let x = 0; x < width; x++) row.set(pixel(x, y), 1 + x * 4)
    rows.push(row)
  }
  return Buffer.concat([
    Buffer.from([137, 80, 78, 71, 13, 10, 26, 10]),
    chunk('IHDR', ihdr),
    chunk('IDAT', deflateSync(Buffer.concat(rows))),
    chunk('IEND', Buffer.alloc(0)),
  ])
}

// A plausible passport-style student photo: a head and shoulders on a plain
// studio background, so the picture is a real image at a real size.
export const portrait = (width = 480, height = 600) => png(width, height, (x, y) => {
  const cx = width / 2, head = height * 0.34, radius = width * 0.26
  if ((x - cx) ** 2 / 1.15 + (y - head) ** 2 < radius ** 2) return [226, 188, 152, 255]
  const shoulder = height * 0.78
  if (y > shoulder - Math.abs(x - cx) * 0.35) return [37, 62, 92, 255]
  return [223, 233, 240, 255]
})
