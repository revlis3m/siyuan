// revlis3m mods：把 draw.io 编辑器（jgraph/drawio，Apache-2.0）放入 stage/drawio，内核已提供 stage/，
// 因此每个安装都能在 /stage/drawio/ 打开它，my-siyuan-mods 插件的 draw.io 图表无需联网或另行部署服务。
// 版本固定，并校验 SHA-256。
//   node scripts/fetch-drawio.mjs [--war <本地 draw.war>]
import crypto from "node:crypto";
import fs from "node:fs";
import path from "node:path";
import {fileURLToPath} from "node:url";
import unzipper from "unzipper";

const VERSION = "32.8.3";
const SHA256 = "2aaaa5f736f2db4ab25c24ded49869d00a631856bc7f54bb23a22478fbf65470";
const WAR_URL = `https://github.com/jgraph/drawio/releases/download/v${VERSION}/draw.war`;

const appRoot = fileURLToPath(new URL("../", import.meta.url));
const target = path.join(appRoot, "stage", "drawio");

// WEB-INF、META-INF 属于 Java 服务端；js/diagramly、js/grapheditor 是仅在 ?dev=1 时加载的未压缩源码；.map 仅供调试。
const skipped = (entryPath) => /^(WEB-INF|META-INF|js\/diagramly|js\/grapheditor)\//.test(entryPath) || entryPath.endsWith(".map");

const readWar = async () => {
    const i = process.argv.indexOf("--war");
    if (i > 0) {
        return fs.readFileSync(process.argv[i + 1]);
    }
    const res = await fetch(WAR_URL);
    if (!res.ok) {
        throw new Error(`draw.io download failed: ${res.status} ${WAR_URL}`);
    }
    return Buffer.from(await res.arrayBuffer());
};

const main = async () => {
    const stamp = path.join(target, ".version");
    if (fs.existsSync(stamp) && fs.readFileSync(stamp, "utf8").trim() === VERSION) {
        console.log(`draw.io ${VERSION} already in ${target}`);
        return;
    }
    const war = await readWar();
    const hash = crypto.createHash("sha256").update(war).digest("hex");
    if (hash !== SHA256) {
        throw new Error(`draw.io ${VERSION}: unexpected SHA-256 ${hash}`);
    }
    fs.rmSync(target, {recursive: true, force: true});
    const zip = await unzipper.Open.buffer(war);
    let count = 0;
    for (const entry of zip.files) {
        if (entry.type !== "File" || skipped(entry.path)) {
            continue;
        }
        const out = path.join(target, entry.path);
        if (!out.startsWith(target + path.sep)) {
            throw new Error(`draw.io: unsafe path in the archive: ${entry.path}`);
        }
        fs.mkdirSync(path.dirname(out), {recursive: true});
        fs.writeFileSync(out, await entry.buffer());
        count++;
    }
    fs.writeFileSync(stamp, VERSION + "\n");
    console.log(`draw.io ${VERSION}: ${count} files in ${target}`);
};

main().catch((error) => {
    console.error(error.message || error);
    process.exit(1);
});
