// revlis3m mods：为 Windows 构建的 resources 目录生成 mods-build.json，供桌面端 mods 自更新
// （electron/startup/modsUpdate.ts）比较版本并只下载变化的文件。
// 内容：build（提交）、built（构建时间，比较新旧）、electron（Electron 版本，不同则只能用安装包更新）、
// files（相对路径 → [大小, SHA-256]）。
const crypto = require("crypto");
const fs = require("fs");
const path = require("path");

const MANIFEST = "mods-build.json";

const hashFile = (file) => new Promise((resolve, reject) => {
    const hash = crypto.createHash("sha256");
    fs.createReadStream(file).on("error", reject).on("data", (chunk) => hash.update(chunk)).on("end", () => resolve(hash.digest("hex")));
});

const listFiles = (root, dir = root, out = []) => {
    for (const entry of fs.readdirSync(dir, {withFileTypes: true})) {
        const full = path.join(dir, entry.name);
        if (entry.isDirectory()) {
            listFiles(root, full, out);
        } else if (entry.isFile()) {
            const rel = path.relative(root, full).split(path.sep).join("/");
            if (rel !== MANIFEST) {
                out.push(rel);
            }
        }
    }
    return out;
};

const writeModsBuildManifest = async (resourcesDir) => {
    const files = {};
    for (const rel of listFiles(resourcesDir).sort()) {
        const full = path.join(resourcesDir, rel);
        files[rel] = [fs.statSync(full).size, await hashFile(full)];
    }
    const manifest = {
        build: (process.env.GITHUB_SHA || "local").slice(0, 7),
        built: new Date().toISOString(),
        electron: require("electron/package.json").version,
        files,
    };
    fs.writeFileSync(path.join(resourcesDir, MANIFEST), JSON.stringify(manifest));
    console.log(`mods build manifest: ${Object.keys(files).length} files, built ${manifest.built}`);
};

module.exports = {writeModsBuildManifest, MANIFEST};
