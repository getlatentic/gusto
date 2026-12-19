import { readdir, readFile, stat, writeFile } from "node:fs/promises"
import { join, resolve } from "node:path"
import { promisify } from "node:util"
import { brotliCompress, constants, gzip } from "node:zlib"
import type { Plugin } from "vite"

// The gusto server answers a request for a built file with the copy beside it that the browser can read (internal/web/precompressed.go).
// Compressing once here, at the slowest settings, costs the build a few seconds and no request anything.

// An encoding is a sibling file's suffix and how its bytes are made.
export interface Encoding {
  suffix: string
  encode: (text: Buffer) => Promise<Buffer>
}

const brotli = promisify(brotliCompress)
const gzipped = promisify(gzip)

export const encodings: readonly Encoding[] = [
  {
    suffix: ".br",
    encode: (text) =>
      brotli(text, {
        params: {
          [constants.BROTLI_PARAM_QUALITY]: constants.BROTLI_MAX_QUALITY,
          [constants.BROTLI_PARAM_SIZE_HINT]: text.length,
        },
      }),
  },
  {
    suffix: ".gz",
    encode: (text) => gzipped(text, { level: constants.Z_BEST_COMPRESSION }),
  },
]

// Below this a compressed copy saves less than the request's own headers weigh.
export const minBytes = 1024

// Text compresses; fonts, images and video are compressed already, and an SVG is the one image that is text.
const textFile = /\.(js|mjs|css|html|json|svg|txt|map|wasm)$/

// compressible says whether a built file is worth a compressed copy.
export function compressible(name: string, size: number): boolean {
  return textFile.test(name) && size >= minBytes
}

// filesUnder is every file below a directory, at any depth.
export async function filesUnder(dir: string): Promise<string[]> {
  const entries = await readdir(dir, { withFileTypes: true, recursive: true })
  return entries
    .filter((entry) => entry.isFile())
    .map((entry) => join(entry.parentPath, entry.name))
}

// compressFile writes each encoding's copy beside a file, and only the copies that came out smaller, so the server never sends
// more bytes for asking it to send fewer.
export async function compressFile(
  path: string,
  using: readonly Encoding[] = encodings
): Promise<string[]> {
  const text = await readFile(path)
  const written = await Promise.all(
    using.map((encoding) => writeSmaller(path, text, encoding))
  )
  return written.filter((copy): copy is string => copy !== undefined)
}

async function writeSmaller(
  path: string,
  text: Buffer,
  encoding: Encoding
): Promise<string | undefined> {
  const packed = await encoding.encode(text)
  if (packed.length >= text.length) return undefined
  const copy = path + encoding.suffix
  await writeFile(copy, packed)
  return copy
}

// precompressDir gives every compressible file below a directory its compressed copies, and names the copies it wrote.
export async function precompressDir(dir: string): Promise<string[]> {
  const files = await filesUnder(dir)
  const sized = await Promise.all(
    files.map(async (file) => ({ file, size: (await stat(file)).size }))
  )
  const chosen = sized.filter(({ file, size }) => compressible(file, size))
  const copies = await Promise.all(chosen.map(({ file }) => compressFile(file)))
  return copies.flat()
}

// precompress is the build step: once the bundle is written, the files under its assets directory get their copies. The pages
// themselves are left alone, because the server fills each one in before it answers.
export function precompress(): Plugin {
  let assets = ""
  return {
    name: "gusto-precompress",
    apply: "build",
    configResolved(config) {
      assets = resolve(config.root, config.build.outDir, config.build.assetsDir)
    },
    async writeBundle() {
      await precompressDir(assets)
    },
  }
}
