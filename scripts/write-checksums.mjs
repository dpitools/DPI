import { createHash } from "node:crypto";
import { createReadStream } from "node:fs";
import { rename, writeFile } from "node:fs/promises";
import path from "node:path";
import { fileURLToPath } from "node:url";

const root = fileURLToPath(new URL("../", import.meta.url));
const names = ["medodpi", "client-agent", "server-agent"];
const groups = {
  native: names.map((name) => `bin/${name}`),
  windows: names.map((name) => `bin/${name}.exe`),
  "linux-amd64": names.map((name) => `bin/linux-amd64/${name}`),
  alias: ["bin/medodpi-check.exe"],
};
const selected = new Set(process.argv.slice(2));
if (!selected.size) throw new Error("Specify the artifact groups built in this run");
const files = [...selected].flatMap((group) => {
  if (!Object.hasOwn(groups, group)) throw new Error(`Unknown artifact group ${group}`);
  return groups[group];
});
const lines = [];
for (const file of files.sort()) {
  const absolute = path.join(root, file);
  const hash = createHash("sha256");
  for await (const chunk of createReadStream(absolute)) hash.update(chunk);
  lines.push(`${hash.digest("hex")}  ${file}\n`);
}
const output = path.join(root, "bin", "SHA256SUMS");
const temporary = output + ".tmp";
await writeFile(temporary, lines.join(""));
await rename(temporary, output);
