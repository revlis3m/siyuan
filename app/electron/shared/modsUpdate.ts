// revlis3m mods：Windows 桌面端自更新，不运行安装包（受管控的电脑常会拦截临时目录里的未签名安装程序）。
// 更新来源：GitHub 发布 mods-windows，以及同步设置指向的会议电脑（其 WebDAV 的 /mods-update/ 提供它自己安装的
// 思源文件），取构建时间最新者。只下载与本机不同的文件，在安装目录的 resources.next 中备好，退出思源时由
// 一个 cmd 脚本把 resources 换成新目录。Electron 版本不同时无法这样更新，只提示使用安装包。
import * as childProcess from "node:child_process";
import * as crypto from "node:crypto";
import * as fs from "node:fs";
import * as path from "node:path";
import {Readable} from "node:stream";
import {pipeline} from "node:stream/promises";
import {app, Notification} from "electron";
import {paths, state, writeLog} from "./runtime";

const GITHUB_RELEASE = "https://github.com/revlis3m/siyuan/releases/download/mods-windows/";
const MANIFEST = "mods-build.json";
const READY = ".mods-ready";
const FIRST_CHECK_DELAY = 2 * 60 * 1000;
const CHECK_INTERVAL = 6 * 60 * 60 * 1000;

type ModsManifest = {build: string; built: string; electron: string; files: Record<string, [number, string]>};

type UpdateSource = {
    name: string;
    manifest: ModsManifest;
    // 会议电脑逐个提供文件；GitHub 只提供整个压缩包（不含 Pandoc）
    fetchFile?: (rel: string) => Promise<Response>;
    zipUrl?: string;
};

let checking = false;
let electronWarned = false;

const log = (message: string): void => writeLog("mods update: " + message);

const readJson = <T>(file: string): T | undefined => {
    try {
        return JSON.parse(fs.readFileSync(file, "utf8")) as T;
    } catch {
        return undefined;
    }
};

const hashFile = (file: string): Promise<string> => new Promise((resolve, reject) => {
    const hash = crypto.createHash("sha256");
    fs.createReadStream(file).on("error", reject).on("data", (chunk) => hash.update(chunk))
        .on("end", () => resolve(hash.digest("hex")));
});

const isManifest = (value: unknown): value is ModsManifest => {
    const m = value as ModsManifest;
    return !!m && typeof m.built === "string" && typeof m.electron === "string" && !!m.files && typeof m.files === "object";
};

// 同步设置为 WebDAV 的工作空间：会议电脑的地址和本机的登录
const meetingPcSources = (): {endpoint: string; auth: string}[] => {
    const dirs = new Set<string>();
    state.workspaces.forEach((workspace) => workspace.workspaceDir && dirs.add(workspace.workspaceDir));
    const listed = readJson<string[]>(path.join(paths.confDir, "workspace.json"));
    (Array.isArray(listed) ? listed : []).forEach((dir) => typeof dir === "string" && dirs.add(dir));
    const out: {endpoint: string; auth: string}[] = [];
    dirs.forEach((dir) => {
        const conf = readJson<{sync?: {enabled?: boolean; provider?: number; webdav?: {endpoint?: string; username?: string; password?: string}}}>(
            path.join(dir, "conf", "conf.json"));
        const webdav = conf?.sync?.webdav;
        if (conf?.sync?.enabled && conf.sync.provider === 3 && webdav?.endpoint && webdav.username) {
            const endpoint = webdav.endpoint.endsWith("/") ? webdav.endpoint : webdav.endpoint + "/";
            const auth = "Basic " + Buffer.from(`${webdav.username}:${webdav.password || ""}`).toString("base64");
            if (!out.some((source) => source.endpoint === endpoint)) {
                out.push({endpoint, auth});
            }
        }
    });
    return out;
};

const loadSources = async (): Promise<UpdateSource[]> => {
    const sources: UpdateSource[] = [];
    const timeout = () => AbortSignal.timeout(30000);
    try {
        const res = await fetch(GITHUB_RELEASE + MANIFEST, {signal: timeout()});
        const manifest = res.ok ? await res.json() : undefined;
        if (isManifest(manifest)) {
            sources.push({name: "GitHub", manifest, zipUrl: GITHUB_RELEASE + "mods-update.zip"});
        }
    } catch (error) {
        log("GitHub unreachable: " + error);
    }
    for (const {endpoint, auth} of meetingPcSources()) {
        const base = endpoint + "mods-update/";
        try {
            const res = await fetch(base + MANIFEST, {headers: {Authorization: auth}, signal: timeout()});
            const manifest = res.ok ? await res.json() : undefined;
            if (isManifest(manifest)) {
                sources.push({
                    name: "meeting PC " + new URL(endpoint).hostname,
                    manifest,
                    fetchFile: (rel) => fetch(base + rel.split("/").map(encodeURIComponent).join("/"), {headers: {Authorization: auth}}),
                });
            }
        } catch (error) {
            log("meeting PC " + endpoint + " unreachable: " + error);
        }
    }
    return sources;
};

const runTar = (args: string[]): Promise<void> => new Promise((resolve, reject) => {
    const tar = path.join(process.env.SystemRoot || "C:\\Windows", "System32", "tar.exe");
    childProcess.execFile(tar, args, {windowsHide: true, maxBuffer: 16 * 1024 * 1024}, (error, _stdout, stderr) =>
        error ? reject(new Error(String(stderr || error))) : resolve());
});

const writeResponse = async (res: Response, file: string): Promise<void> => {
    if (!res.ok || !res.body) {
        throw new Error(`HTTP ${res.status}`);
    }
    fs.mkdirSync(path.dirname(file), {recursive: true});
    await pipeline(Readable.fromWeb(res.body as never), fs.createWriteStream(file));
};

// 在 next 中备好新的 resources：未变的文件用硬链接（同一磁盘，不占空间），变化的文件从来源下载并校验
const stage = async (source: UpdateSource, resources: string, next: string): Promise<void> => {
    const local = readJson<ModsManifest>(path.join(resources, MANIFEST));
    fs.rmSync(next, {recursive: true, force: true});
    fs.mkdirSync(next, {recursive: true});
    const needed: string[] = [];
    for (const [rel, [size, sha]] of Object.entries(source.manifest.files)) {
        const from = path.join(resources, rel);
        const to = path.join(next, rel);
        if (!path.resolve(to).startsWith(path.resolve(next) + path.sep)) {
            throw new Error("unsafe path in the manifest: " + rel);
        }
        let same = false;
        if (fs.existsSync(from) && fs.statSync(from).size === size) {
            const known = local?.files?.[rel]?.[1];
            same = (known ?? await hashFile(from)) === sha;
        }
        if (!same) {
            needed.push(rel);
            continue;
        }
        fs.mkdirSync(path.dirname(to), {recursive: true});
        try {
            fs.linkSync(from, to);
        } catch {
            fs.copyFileSync(from, to);
        }
    }
    log(`${needed.length} of ${Object.keys(source.manifest.files).length} files to download from ${source.name}`);
    const fetchFile = source.fetchFile;
    if (fetchFile) {
        const queue = [...needed];
        const worker = async () => {
            for (let rel = queue.shift(); rel; rel = queue.shift()) {
                await writeResponse(await fetchFile(rel), path.join(next, rel));
            }
        };
        await Promise.all([worker(), worker(), worker(), worker()]);
    } else if (needed.length && source.zipUrl) {
        const zip = path.join(path.dirname(resources), "mods-update.zip");
        const list = path.join(path.dirname(resources), "mods-update.list");
        try {
            await writeResponse(await fetch(source.zipUrl), zip);
            fs.writeFileSync(list, needed.join("\n") + "\n");
            await runTar(["-x", "-f", zip, "-C", next, "-T", list]);
        } finally {
            fs.rmSync(zip, {force: true});
            fs.rmSync(list, {force: true});
        }
    }
    for (const rel of needed) {
        const file = path.join(next, rel);
        if (!fs.existsSync(file) || await hashFile(file) !== source.manifest.files[rel][1]) {
            throw new Error("downloaded file does not match: " + rel);
        }
    }
    fs.writeFileSync(path.join(next, MANIFEST), JSON.stringify(source.manifest));
    fs.writeFileSync(path.join(next, READY), source.manifest.built + "\n");
};

const check = async (): Promise<void> => {
    if (checking) {
        return;
    }
    checking = true;
    const resources = process.resourcesPath;
    const next = path.join(path.dirname(resources), "resources.next");
    try {
        // 已备好的更新只在出现更新的构建时重新准备
        let staged = "";
        try {
            staged = fs.readFileSync(path.join(next, READY), "utf8").trim();
        } catch {
            staged = "";
        }
        const local = readJson<ModsManifest>(path.join(resources, MANIFEST));
        const localBuilt = [local?.built || "", staged].sort().pop() || "";
        const newer = (await loadSources()).filter((source) => source.manifest.built > localBuilt);
        const usable = newer.filter((source) => source.manifest.electron === process.versions.electron)
            .sort((a, b) => b.manifest.built.localeCompare(a.manifest.built) || (a.fetchFile ? -1 : 1));
        if (!usable.length) {
            if (newer.length && !electronWarned) {
                electronWarned = true;
                log("a newer build needs the installer (different Electron version)");
                new Notification({title: "SiYuan", body: "A new SiYuan mods version needs the installer this time (siyuan-…-mods-win.exe from GitHub)."}).show();
            }
            return;
        }
        const source = usable[0];
        log(`updating to ${source.manifest.build} (${source.manifest.built}) from ${source.name}`);
        await stage(source, resources, next);
        log("update ready, installed when SiYuan quits");
        new Notification({title: "SiYuan", body: `A SiYuan update is ready (mods build ${source.manifest.build}, from ${source.name}). It's installed the next time you quit SiYuan.`}).show();
    } catch (error) {
        log("failed: " + error);
        fs.rmSync(next, {recursive: true, force: true});
    } finally {
        checking = false;
    }
};

// 退出后才能替换：脚本等到 resources 不再被占用（思源与内核都已退出）再改名，失败则保持原样，下次退出再试
const SWAP_SCRIPT = [
    "@echo off",
    "cd /d \"%~dp0\"",
    "if not exist \"resources.next\\" + READY + "\" exit /b",
    "if exist \"resources.old\" rmdir /s /q \"resources.old\"",
    "set n=0",
    ":retry",
    "move \"resources\" \"resources.old\" >nul 2>&1 && goto swapped",
    "set /a n+=1",
    "if %n% geq 120 exit /b",
    "ping -n 2 127.0.0.1 >nul",
    "goto retry",
    ":swapped",
    "move \"resources.next\" \"resources\" >nul 2>&1 || (move \"resources.old\" \"resources\" >nul & exit /b)",
    "del \"resources\\" + READY + "\"",
    "rmdir /s /q \"resources.old\"",
    "",
].join("\r\n");

let swapStarted = false;

// 思源正常退出走 appExit.ts 的 app.exit()，不会触发 will-quit，因此在那里直接调用；will-quit 覆盖其余 app.quit() 退出
const swapOnQuit = (): void => {
    if (swapStarted || process.platform !== "win32" || !app.isPackaged) {
        return;
    }
    swapStarted = true;
    const installDir = path.dirname(process.resourcesPath);
    if (!fs.existsSync(path.join(installDir, "resources.next", READY))) {
        return;
    }
    try {
        const script = path.join(installDir, "mods-update.cmd");
        fs.writeFileSync(script, SWAP_SCRIPT);
        const child = childProcess.spawn(path.join(process.env.SystemRoot || "C:\\Windows", "System32", "cmd.exe"),
            ["/d", "/c", script], {cwd: installDir, detached: true, stdio: "ignore", windowsHide: true});
        child.unref();
        log("installing the update after quit");
    } catch (error) {
        log("starting the swap failed: " + error);
    }
};

const installModsUpdate = (): void => {
    if (process.platform !== "win32" || !app.isPackaged) {
        return;
    }
    const installDir = path.dirname(process.resourcesPath);
    fs.rmSync(path.join(installDir, "resources.old"), {recursive: true, force: true});
    if (!fs.existsSync(path.join(installDir, "resources.next", READY))) {
        fs.rmSync(path.join(installDir, "resources.next"), {recursive: true, force: true});
    }
    app.once("will-quit", swapOnQuit);
    setTimeout(() => void check(), FIRST_CHECK_DELAY);
    setInterval(() => void check(), CHECK_INTERVAL);
};

export {installModsUpdate, swapOnQuit};
