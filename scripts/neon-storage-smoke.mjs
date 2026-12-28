import { Files } from "files-sdk";
import { neon } from "files-sdk/neon";

const bucket = process.env.NEON_OBJECT_STORAGE_BUCKET || "uploads";
const key =
  process.env.NEON_STORAGE_SMOKE_KEY ||
  `smoke/noqeri-${new Date().toISOString().replace(/[:.]/g, "-")}.txt`;
const expected =
  process.env.NEON_STORAGE_SMOKE_CONTENT ||
  "Noqeri Stashes Neon Object Storage smoke test\n";

const files = new Files({ adapter: neon({ bucket }) });

await files.upload(key, expected, {
  contentType: "text/plain; charset=utf-8",
});

const listed = await files.list({ prefix: "smoke/" });
const items = Array.isArray(listed)
  ? listed
  : Array.isArray(listed?.objects)
    ? listed.objects
    : [];
const found = items.some((item) => (item?.key ?? item?.name) === key);
if (!found) {
  throw new Error(`Uploaded object was not found in bucket ${bucket}: ${key}`);
}

const response = await files.download(key);
const actual = new TextDecoder().decode(
  new Uint8Array(await response.arrayBuffer()),
);

if (actual !== expected) {
  throw new Error("Downloaded object contents did not match the uploaded contents.");
}

console.log(
  JSON.stringify({
    bucket,
    key,
    listed: found,
    content: actual,
  }),
);
