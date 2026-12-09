// Meeting PC connector: pairs this SiYuan with the meeting PC and installs the my-siyuan-mods plugin from it.
// The pairing protocol is the meeting worker's (meeting-test/hub.py on the meeting PC) and my-siyuan-mods' one:
// keep the three in step.
const siyuan = require("siyuan");

const { Plugin, Dialog, showMessage, fetchSyncPost } = siyuan;

const TOOLS = "my-siyuan-mods";
const HUB_FILE = `/data/storage/petal/${TOOLS}/meeting-hub.json`;
const CODE_ALPHABET = "ABCDEFGHJKMNPQRSTVWXYZ23456789";
const ICON = `<symbol id="iconMeetingConnect" viewBox="0 0 32 32"><path d="M16 3a5 5 0 0 0-5 5v8a5 5 0 0 0 10 0V8a5 5 0 0 0-5-5zm-9 13h2.5a6.5 6.5 0 0 0 13 0H25a9 9 0 0 1-7.75 8.91V29h-2.5v-4.09A9 9 0 0 1 7 16z"/></symbol>`;

const textBytes = (s) => new TextEncoder().encode(s);
const toB64 = (bytes) => {
  let s = "";
  new Uint8Array(bytes).forEach((b) => (s += String.fromCharCode(b)));
  return btoa(s);
};
const fromB64 = (s) => Uint8Array.from(atob(s), (c) => c.charCodeAt(0));
const joinBytes = (a, b) => {
  const out = new Uint8Array(a.byteLength + b.byteLength);
  out.set(new Uint8Array(a), 0);
  out.set(new Uint8Array(b), a.byteLength);
  return out;
};
const escapeHtml = (s) => String(s).replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" })[c]);

async function call(path, data) {
  const res = await fetchSyncPost(path, data || {});
  if (!res || res.code !== 0) throw new Error((res && res.msg) || `${path} failed`);
  return res.data;
}

async function putFile(path, blob) {
  const form = new FormData();
  form.append("path", path);
  form.append("isDir", "false");
  form.append("modTime", String(Date.now()));
  form.append("file", blob);
  const res = await fetch("/api/file/putFile", { method: "POST", body: form }).then((r) => r.json());
  if (res.code !== 0) throw new Error(res.msg || `writing ${path} failed`);
}

async function toolsInstalled() {
  const res = await fetch("/api/file/getFile", { method: "POST", body: JSON.stringify({ path: `/data/plugins/${TOOLS}/plugin.json` }) });
  const data = await res.json().catch(() => null);
  return !!(data && data.name === TOOLS);
}

/** "192.168.1.20" -> "http://192.168.1.20:47830" */
function hubAddress(text) {
  let url = String(text || "").trim().replace(/\/+$/, "");
  if (!/^https?:\/\//i.test(url)) url = "http://" + url;
  const u = new URL(url);
  if (!u.port) u.port = "47830";
  return u.origin;
}

function deviceName() {
  try {
    return window.require("os").hostname();
  } catch (e) {
    return "PC";
  }
}

/** Pairs with the code shown on the meeting PC. Returns { url, device, key } (key: base64 AES-256 key). */
async function pair(address, code) {
  const url = hubAddress(address);
  const normal = String(code).toUpperCase().split("").filter((c) => CODE_ALPHABET.includes(c)).join("");
  if (normal.length !== 12) throw new Error("The code has 12 letters and digits, like ABCD-EFGH-JKMN");
  const salt = crypto.getRandomValues(new Uint8Array(16));
  const base = await crypto.subtle.importKey("raw", textBytes(normal), "PBKDF2", false, ["deriveBits"]);
  const bits = await crypto.subtle.deriveBits({ name: "PBKDF2", hash: "SHA-256", salt, iterations: 200000 }, base, 256);
  const hmacKey = await crypto.subtle.importKey("raw", bits, { name: "HMAC", hash: "SHA-256" }, false, ["sign"]);
  const proof = await crypto.subtle.sign("HMAC", hmacKey, textBytes("claim"));
  let res;
  try {
    res = await fetch(`${url}/pair/claim`, { method: "POST", body: JSON.stringify({ name: deviceName(), salt: toB64(salt), proof: toB64(proof) }), signal: AbortSignal.timeout(10000) });
  } catch (e) {
    throw new Error(`Can't reach ${url}: check the address, that both PCs are on the same network, and that the meeting PC is on`);
  }
  const data = await res.json().catch(() => ({}));
  if (!res.ok) throw new Error(data.error || `pairing failed (${res.status})`);
  const box = fromB64(data.box);
  const aes = await crypto.subtle.importKey("raw", bits, "AES-GCM", false, ["decrypt"]);
  const secret = await crypto.subtle.decrypt({ name: "AES-GCM", iv: box.slice(0, 12), additionalData: textBytes("pair") }, aes, box.slice(12));
  return { url, device: data.device, key: toB64(secret), paired: new Date().toISOString() };
}

/** An encrypted request to the meeting PC (see hub.py for the format). */
async function hubFetch(hub, path, timeoutMs = 120000) {
  const key = await crypto.subtle.importKey("raw", fromB64(hub.key), "AES-GCM", false, ["encrypt", "decrypt"]);
  const stamp = String(Date.now());
  const aad = textBytes(`POST ${path} ${stamp}`);
  const iv = crypto.getRandomValues(new Uint8Array(12));
  const sealed = await crypto.subtle.encrypt({ name: "AES-GCM", iv, additionalData: aad }, key, new Uint8Array(0));
  const res = await fetch(hub.url + path, { method: "POST", headers: { "X-Meeting-Device": hub.device, "X-Meeting-Time": stamp }, body: joinBytes(iv, sealed), signal: AbortSignal.timeout(timeoutMs) });
  let data;
  if ((res.headers.get("Content-Type") || "").includes("json")) {
    data = await res.json();
  } else {
    const buf = new Uint8Array(await res.arrayBuffer());
    const plain = await crypto.subtle.decrypt({ name: "AES-GCM", iv: buf.slice(0, 12), additionalData: joinBytes(textBytes("reply "), aad) }, key, buf.slice(12));
    data = JSON.parse(new TextDecoder().decode(plain));
  }
  if (!res.ok) throw new Error(data.error || `meeting PC: ${res.status}`);
  return data;
}

/** Pairs, installs my-siyuan-mods from the meeting PC, turns plugins on. `step(text)` reports progress. */
async function connect(address, code, step) {
  step("Pairing…");
  const hub = await pair(address, code);
  step("Downloading the meeting tools…");
  const bundle = await hubFetch(hub, "/jobs/plugin-files");
  const names = Object.keys(bundle.files)
    .filter((n) => /^[\w.-]+(\/[\w.-]+)*$/.test(n) && !n.split("/").includes(".."))
    .sort((a, b) => (a === "plugin.json") - (b === "plugin.json")); // plugin.json last: a half-done copy isn't a plugin
  if (!names.includes("plugin.json")) throw new Error("the meeting PC sent no plugin");
  for (const name of names) await putFile(`/data/plugins/${TOOLS}/${name}`, new Blob([fromB64(bundle.files[name])]));
  // The tools find their connection here (their own storage).
  await putFile(HUB_FILE, new Blob([JSON.stringify(hub)], { type: "application/json" }));
  step("Turning plugins on…");
  await call("/api/setting/setBazaar", { trust: true });
  await call("/api/petal/setPetalEnabled", { packageName: TOOLS, enabled: true });
  return bundle.version;
}

function openConnectDialog() {
  const dialog = new Dialog({
    title: "Connect to the meeting PC",
    width: "520px",
    content: `<div class="b3-dialog__content">
  <p>The meeting PC (the one with the GPU) records, transcribes and writes the notes of your meetings. Connecting this
  SiYuan to it installs the meeting tools here, and this PC's meetings are then transcribed there.</p>
  <p class="ft__on-surface">On the meeting PC, open <b>Meetings - Pair another PC…</b> to see its address and a code.
  Connecting also allows plugins in this SiYuan (Settings - Marketplace), so the tools can run.</p>
  <div class="b3-label__text">Address of the meeting PC</div>
  <input class="b3-text-field fn__block mc-address" placeholder="192.168.1.20">
  <div class="fn__hr"></div>
  <div class="b3-label__text">Code</div>
  <input class="b3-text-field fn__block mc-code" placeholder="ABCD-EFGH-JKMN">
</div>
<div class="b3-dialog__action">
  <button class="b3-button b3-button--cancel mc-cancel">Cancel</button><div class="fn__space"></div>
  <button class="b3-button b3-button--text mc-ok">Connect</button>
</div>`,
  });
  const $ = (s) => dialog.element.querySelector(s);
  $(".mc-cancel").onclick = () => dialog.destroy();
  $(".mc-ok").onclick = async () => {
    const ok = $(".mc-ok");
    ok.disabled = true;
    try {
      const version = await connect($(".mc-address").value, $(".mc-code").value, (text) => (ok.textContent = text));
      dialog.destroy();
      showMessage(`Connected. Meeting tools ${escapeHtml(version)} installed; SiYuan restarts its interface…`, 4000, "info");
      setTimeout(() => window.location.reload(), 2500);
    } catch (e) {
      showMessage(e.message || String(e), 10000, "error");
      ok.disabled = false;
      ok.textContent = "Connect";
    }
  };
}

class MeetingConnect extends Plugin {
  async onload() {
    // Idle once the meeting tools are here: they have their own Meetings button.
    if (await toolsInstalled()) return;
    this.addIcons(ICON);
    this.addTopBar({ icon: "iconMeetingConnect", title: "Meetings: connect to the meeting PC", position: "right", callback: () => openConnectDialog() });
    this.addCommand({ langKey: "meetingConnect", langText: "Meetings: connect to the meeting PC…", hotkey: "", callback: () => openConnectDialog() });
  }
}

module.exports = MeetingConnect;
