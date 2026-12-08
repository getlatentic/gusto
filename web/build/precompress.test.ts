import { mkdir, mkdtemp, readFile, rm, writeFile } from "node:fs/promises"
import { tmpdir } from "node:os"
import { join } from "node:path"
import { brotliDecompressSync, gunzipSync } from "node:zlib"
import { afterEach, beforeEach, describe, expect, it } from "vitest"
import {
  compressFile,
  compressible,
  minBytes,
  precompressDir,
  type Encoding,
} from "./precompress.ts"

let dir = ""

beforeEach(async () => {
  dir = await mkdtemp(join(tmpdir(), "precompress-"))
})

afterEach(async () => {
  await rm(dir, { recursive: true, force: true })
})

const script = "export const greeting = 'hello';\n".repeat(200)

describe("compressible", () => {
  it("takes text at or above the least size worth compressing", () => {
    expect(compressible("app.js", minBytes)).toBe(true)
    expect(compressible("app.css", minBytes * 10)).toBe(true)
    expect(compressible("mark.svg", minBytes)).toBe(true)
  })

  it("leaves small files and files that are compressed already", () => {
    expect(compressible("app.js", minBytes - 1)).toBe(false)
    expect(compressible("font.woff2", minBytes * 10)).toBe(false)
    expect(compressible("photo.png", minBytes * 10)).toBe(false)
    expect(compressible("app.js.gz", minBytes * 10)).toBe(false)
  })
})

describe("compressFile", () => {
  it("writes a brotli and a gzip copy that read back as the file", async () => {
    const path = join(dir, "app.js")
    await writeFile(path, script)

    const copies = await compressFile(path)

    expect(copies.sort()).toEqual([path + ".br", path + ".gz"])
    expect(brotliDecompressSync(await readFile(path + ".br")).toString()).toBe(
      script
    )
    expect(gunzipSync(await readFile(path + ".gz")).toString()).toBe(script)
  })

  it("writes no copy that would be larger than the file", async () => {
    const path = join(dir, "app.js")
    await writeFile(path, script)
    const swelling: Encoding = {
      suffix: ".big",
      encode: async (text) => Buffer.concat([text, text]),
    }

    expect(await compressFile(path, [swelling])).toEqual([])
  })
})

describe("precompressDir", () => {
  it("compresses text at any depth and leaves the rest", async () => {
    await mkdir(join(dir, "chunks"))
    await writeFile(join(dir, "chunks", "page.js"), script)
    await writeFile(join(dir, "tiny.css"), "a{}")
    await writeFile(join(dir, "font.woff2"), Buffer.alloc(minBytes * 4))

    const copies = await precompressDir(dir)

    expect(copies.sort()).toEqual([
      join(dir, "chunks", "page.js.br"),
      join(dir, "chunks", "page.js.gz"),
    ])
  })
})
