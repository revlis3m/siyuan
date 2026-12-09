// mods: system sound capture for the meeting recorder (`systemAudioCapture.ts`): who may record what the PC plays.
import {test} from "node:test";
import {mockElectron, resetElectronStub} from "../fixtures/electronStub";
const assert = require("node:assert/strict");

const capture = () => require("./systemAudioCapture");

test("SiYuan's local page may capture system sound on Windows", (t) => {
    mockElectron(t);
    try {
        const {allowsSystemAudioCapture} = capture();
        assert.equal(allowsSystemAudioCapture({securityOrigin: "http://127.0.0.1:6806", audioRequested: true}, "win32"), true);
        assert.equal(allowsSystemAudioCapture({securityOrigin: "http://localhost:6806", audioRequested: true}, "win32"), true);
    } finally {
        resetElectronStub();
    }
});

test("system sound capture is refused for web content, screen-only requests and other systems", (t) => {
    mockElectron(t);
    try {
        const {allowsSystemAudioCapture} = capture();
        assert.equal(allowsSystemAudioCapture({securityOrigin: "https://example.com", audioRequested: true}, "win32"), false);
        assert.equal(allowsSystemAudioCapture({securityOrigin: "http://127.0.0.1:6806", audioRequested: false}, "win32"), false);
        assert.equal(allowsSystemAudioCapture({securityOrigin: "http://127.0.0.1:6806", audioRequested: true}, "darwin"), false);
        assert.equal(allowsSystemAudioCapture({securityOrigin: "file://", audioRequested: true}, "win32"), false);
        assert.equal(allowsSystemAudioCapture({securityOrigin: "not a url", audioRequested: true}, "win32"), false);
    } finally {
        resetElectronStub();
    }
});
