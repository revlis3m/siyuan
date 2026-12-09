// mods: lets SiYuan's own page record what the PC plays (the other people in a Teams, Zoom or Meet call)
// through navigator.mediaDevices.getDisplayMedia, for the meeting recorder of the my-siyuan-mods plugin.
// Windows only (system "loopback" audio). Chromium requires a screen with it: the page drops the video track.
import {desktopCapturer, type Session} from "electron";

interface CaptureRequest {
    securityOrigin: string;
    audioRequested: boolean;
}

// Only the local kernel's page (127.0.0.1 / localhost), never web content embedded in SiYuan, and only when the
// page asks for sound: a request for the screen alone is refused.
const allowsSystemAudioCapture = (request: CaptureRequest, platform: string = process.platform): boolean => {
    if (platform !== "win32" || !request.audioRequested) {
        return false;
    }
    try {
        const {protocol, hostname} = new URL(request.securityOrigin);
        return (protocol === "http:" || protocol === "https:")
            && (hostname === "127.0.0.1" || hostname === "localhost" || hostname === "[::1]");
    } catch {
        return false;
    }
};

const installSystemAudioCapture = (target: Session): void => {
    target.setDisplayMediaRequestHandler((request, callback) => {
        if (!allowsSystemAudioCapture(request)) {
            callback(null);
            return;
        }
        desktopCapturer.getSources({types: ["screen"]}).then((sources) => {
            callback(sources.length ? {video: sources[0], audio: "loopback"} : null);
        }).catch(() => callback(null));
    }, {useSystemPicker: false});
};

export {allowsSystemAudioCapture, installSystemAudioCapture};
