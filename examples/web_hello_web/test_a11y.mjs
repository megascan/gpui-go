import assert from "node:assert/strict";
import fs from "node:fs";
import http from "node:http";
import os from "node:os";
import path from "node:path";
import { spawn, spawnSync } from "node:child_process";
import { fileURLToPath } from "node:url";

const here = path.dirname(fileURLToPath(import.meta.url));
const screenshotDir = process.env.A11Y_SCREENSHOT_DIR ?? "";

function findChrome() {
    if (process.env.CHROME) return process.env.CHROME;
    if (process.platform === "darwin") {
        return "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome";
    }
    for (const candidate of ["google-chrome", "chromium", "chromium-browser"]) {
        const probe = spawnSync("which", [candidate], { encoding: "utf8" });
        if (probe.status === 0 && probe.stdout.trim()) {
            return probe.stdout.trim();
        }
    }
    return "chromium";
}

function parseRgb(color) {
    const match = color.match(/rgba?\(\s*(\d+)\s*,\s*(\d+)\s*,\s*(\d+)/);
    assert.ok(match, `Expected rgb() color, got: ${color}`);
    return [Number(match[1]), Number(match[2]), Number(match[3])];
}

function relativeLuminance([r, g, b]) {
    const linear = [r, g, b].map((channel) => {
        const s = channel / 255;
        return s <= 0.04045 ? s / 12.92 : ((s + 0.055) / 1.055) ** 2.4;
    });
    return 0.2126 * linear[0] + 0.7152 * linear[1] + 0.0722 * linear[2];
}

function contrastRatio(colorA, colorB) {
    const lumA = relativeLuminance(parseRgb(colorA));
    const lumB = relativeLuminance(parseRgb(colorB));
    const lighter = Math.max(lumA, lumB);
    const darker = Math.min(lumA, lumB);
    return (lighter + 0.05) / (darker + 0.05);
}

// Minimal valid WebAssembly module header (magic + version) used when running
// standalone without a prebuilt .wasm binary.
const emptyWasm = Buffer.from([0x00, 0x61, 0x73, 0x6d, 0x01, 0x00, 0x00, 0x00]);
const stubWasmExec = `
globalThis.Go = class Go {
    constructor() {
        this.argv = [];
        this.importObject = {};
    }
    run() {
        setTimeout(() => {
            const canvas = document.createElement("canvas");
            canvas.id = "gpui-canvas-1";
            canvas.tabIndex = -1;
            canvas.style.setProperty("width", "100%");
            canvas.style.setProperty("height", "100%");
            canvas.style.setProperty("display", "block");
            canvas.style.setProperty("touch-action", "none");
            canvas.style.setProperty("-webkit-touch-callout", "none");
            canvas.style.setProperty("user-select", "none");
            canvas.style.setProperty("-webkit-user-select", "none");
            document.body.appendChild(canvas);
        }, 10);
    }
};
`;

async function startLocalServer() {
    const server = http.createServer((req, res) => {
        const urlPath = new URL(req.url, "http://127.0.0.1").pathname;
        if (urlPath === "/gallery.js") {
            res.writeHead(200, { "content-type": "text/javascript; charset=utf-8" });
            res.end(fs.readFileSync(path.join(here, "gallery.js")));
            return;
        }
        if (urlPath === "/wasm_exec.js") {
            const onDisk = path.join(here, "wasm_exec.js");
            res.writeHead(200, { "content-type": "text/javascript; charset=utf-8" });
            res.end(fs.existsSync(onDisk) ? fs.readFileSync(onDisk) : stubWasmExec);
            return;
        }
        if (urlPath.endsWith(".wasm")) {
            const onDisk = path.join(here, path.basename(urlPath));
            res.writeHead(200, { "content-type": "application/wasm" });
            res.end(fs.existsSync(onDisk) ? fs.readFileSync(onDisk) : emptyWasm);
            return;
        }
        res.writeHead(200, { "content-type": "text/html; charset=utf-8" });
        res.end(fs.readFileSync(path.join(here, "index.html")));
    });
    await new Promise((resolve) => server.listen(0, "127.0.0.1", resolve));
    const { port } = server.address();
    return { server, origin: `http://127.0.0.1:${port}` };
}

let localServer;
let origin;
if (process.argv[2]) {
    origin = new URL(process.argv[2]).origin;
} else {
    const started = await startLocalServer();
    localServer = started.server;
    origin = started.origin;
}

const chrome = findChrome();
const output = fs.mkdtempSync(path.join(os.tmpdir(), "gpui-a11y-test-"));
const log = fs.openSync(path.join(output, "chrome.log"), "w");
const chromeArgs = [
    "--headless=new",
    "--no-first-run",
    "--no-default-browser-check",
    "--remote-debugging-port=0",
    `--user-data-dir=${path.join(output, "profile")}`,
];
if (process.platform === "linux") {
    chromeArgs.push("--no-sandbox");
}
chromeArgs.push("about:blank");

const browser = spawn(chrome, chromeArgs, { stdio: ["ignore", log, log] });
let launchError;
browser.on("error", (error) => { launchError = error; });
const delay = (milliseconds) => new Promise((resolve) => setTimeout(resolve, milliseconds));
let socket;

try {
    let port;
    for (let attempt = 0; attempt < 100; attempt++) {
        if (launchError) throw launchError;
        if (browser.exitCode !== null) throw new Error(`Chrome exited; see ${output}/chrome.log`);
        const portFile = path.join(output, "profile", "DevToolsActivePort");
        if (fs.existsSync(portFile)) {
            port = fs.readFileSync(portFile, "utf8").split("\n")[0];
            break;
        }
        await delay(100);
    }
    assert.ok(port, "Chrome did not start");

    const pages = await (await fetch(`http://127.0.0.1:${port}/json/list`)).json();
    socket = new WebSocket(pages.find((page) => page.type === "page").webSocketDebuggerUrl);
    await new Promise((resolve, reject) => {
        socket.addEventListener("open", resolve, { once: true });
        socket.addEventListener("error", reject, { once: true });
    });

    let nextId = 0;
    const pending = new Map();
    const pageErrors = [];
    const loadWaiters = [];
    socket.addEventListener("message", ({ data }) => {
        const message = JSON.parse(data);
        if (message.id) {
            const request = pending.get(message.id);
            if (!request) return;
            pending.delete(message.id);
            clearTimeout(request.timer);
            if (message.error) request.reject(new Error(JSON.stringify(message.error)));
            else request.resolve(message.result);
        } else if (message.method === "Page.loadEventFired") {
            while (loadWaiters.length) loadWaiters.shift()();
        } else if (message.method === "Runtime.exceptionThrown") {
            pageErrors.push(message.params);
        }
    });

    const call = (method, params = {}) => new Promise((resolve, reject) => {
        const id = ++nextId;
        const timer = setTimeout(() => {
            pending.delete(id);
            reject(new Error(`Timed out: ${method}`));
        }, 15000);
        timer.unref();
        pending.set(id, { resolve, reject, timer });
        socket.send(JSON.stringify({ id, method, params }));
    });

    const evaluate = async (expression) => {
        const result = await call("Runtime.evaluate", {
            expression,
            returnByValue: true,
            awaitPromise: true,
        });
        assert.equal(result.exceptionDetails, undefined, JSON.stringify(result.exceptionDetails));
        return result.result.value;
    };

    const navigate = async (url) => {
        const loaded = new Promise((resolve, reject) => {
            const timer = setTimeout(() => reject(new Error(`Page did not load: ${url}`)), 15000);
            timer.unref();
            loadWaiters.push(() => {
                clearTimeout(timer);
                resolve();
            });
        });
        await call("Page.navigate", { url });
        await loaded;
    };

    const pressTab = async (shift = false) => {
        const modifiers = shift ? 8 : 0;
        await call("Input.dispatchKeyEvent", {
            type: "keyDown",
            key: "Tab",
            code: "Tab",
            windowsVirtualKeyCode: 9,
            nativeVirtualKeyCode: 9,
            modifiers,
        });
        await call("Input.dispatchKeyEvent", {
            type: "keyUp",
            key: "Tab",
            code: "Tab",
            windowsVirtualKeyCode: 9,
            nativeVirtualKeyCode: 9,
            modifiers,
        });
    };

    const maybeScreenshot = async (filename) => {
        if (!screenshotDir) return;
        fs.mkdirSync(screenshotDir, { recursive: true });
        const shot = await call("Page.captureScreenshot", { format: "png" });
        fs.writeFileSync(path.join(screenshotDir, filename), Buffer.from(shot.data, "base64"));
    };

    await call("Runtime.enable");
    await call("Page.enable");
    await call("Emulation.setDeviceMetricsOverride", {
        width: 1280,
        height: 900,
        deviceScaleFactor: 1,
        mobile: false,
    });

    // 1. Gallery route: viewport zoom, card border contrast, and li a :focus-visible
    await navigate(`${origin}/`);

    const viewportContent = await evaluate(
        `document.querySelector('meta[name="viewport"]')?.getAttribute('content') ?? ''`,
    );
    assert.ok(viewportContent.includes("width=device-width"), `Missing width=device-width: ${viewportContent}`);
    assert.ok(viewportContent.includes("initial-scale=1.0"), `Missing initial-scale=1.0: ${viewportContent}`);
    assert.ok(!/user-scalable\s*=\s*(0|no)/i.test(viewportContent), `Viewport blocks zoom: ${viewportContent}`);
    const maxScaleMatch = viewportContent.match(/maximum-scale\s*=\s*([0-9.]+)/i);
    if (maxScaleMatch) {
        assert.ok(Number(maxScaleMatch[1]) >= 2, `maximum-scale blocks 200% zoom: ${viewportContent}`);
    }

    const cardColors = await evaluate(`(() => {
        const link = document.querySelector("li a");
        const linkStyle = getComputedStyle(link);
        const bodyStyle = getComputedStyle(document.body);
        return {
            borderColor: linkStyle.borderTopColor,
            cardBg: linkStyle.backgroundColor,
            bodyBg: bodyStyle.backgroundColor,
        };
    })()`);
    const borderOnCard = contrastRatio(cardColors.borderColor, cardColors.cardBg);
    const borderOnBody = contrastRatio(cardColors.borderColor, cardColors.bodyBg);
    assert.ok(borderOnCard >= 3.0, `Card border contrast on card bg too low: ${borderOnCard.toFixed(2)}:1`);
    assert.ok(borderOnBody >= 3.0, `Card border contrast on body bg too low: ${borderOnBody.toFixed(2)}:1`);

    await pressTab();
    const linkFocus = await evaluate(`(() => {
        const active = document.activeElement;
        const style = getComputedStyle(active);
        return {
            tag: active?.tagName,
            matchesLink: active?.matches("li a") ?? false,
            matchesFocusVisible: active?.matches(":focus-visible") ?? false,
            outlineStyle: style.outlineStyle,
            outlineWidth: parseFloat(style.outlineWidth),
            outlineColor: style.outlineColor,
        };
    })()`);
    assert.ok(linkFocus.matchesLink, `Expected Tab to focus a gallery link, got: ${linkFocus.tag}`);
    assert.ok(linkFocus.matchesFocusVisible, "Expected keyboard-focused gallery link to match :focus-visible");
    assert.notEqual(linkFocus.outlineStyle, "none", "Gallery link :focus-visible must show an outline");
    assert.ok(linkFocus.outlineWidth >= 2, `Gallery link outline width too thin: ${linkFocus.outlineWidth}`);
    assert.ok(
        contrastRatio(linkFocus.outlineColor, cardColors.bodyBg) >= 3.0,
        `Gallery link focus outline contrast too low: ${linkFocus.outlineColor}`,
    );
    await maybeScreenshot("a11y_gallery_focus.png");

    // 2. Unknown route: error moves focus to #back and #back:focus-visible renders outline
    await navigate(`${origin}/unknown-example`);
    const errorState = await evaluate(`(() => {
        const gallery = document.getElementById("gallery");
        const back = document.getElementById("back");
        const status = document.getElementById("status");
        return {
            galleryHidden: gallery.hidden,
            backHidden: back.hidden,
            statusHidden: status.hidden,
            statusRole: status.getAttribute("role"),
            activeId: document.activeElement?.id ?? "",
        };
    })()`);
    assert.equal(errorState.galleryHidden, true, "Gallery should be hidden on unknown route");
    assert.equal(errorState.backHidden, false, "#back should be visible on unknown route");
    assert.equal(errorState.statusHidden, false, "#status should be visible on unknown route");
    assert.equal(errorState.statusRole, "alert", "#status should have role=alert on error");
    assert.equal(errorState.activeId, "back", "Focus must move to #back on unknown route");

    // Establish keyboard modality and verify #back:focus-visible outline
    await pressTab();
    await evaluate(`document.getElementById("back").focus()`);
    const backFocus = await evaluate(`(() => {
        const back = document.getElementById("back");
        const style = getComputedStyle(back);
        return {
            activeId: document.activeElement?.id ?? "",
            matchesFocusVisible: back.matches(":focus-visible"),
            outlineStyle: style.outlineStyle,
            outlineWidth: parseFloat(style.outlineWidth),
            outlineColor: style.outlineColor,
            bodyBg: getComputedStyle(document.body).backgroundColor,
        };
    })()`);
    assert.equal(backFocus.activeId, "back", "Tab should focus #back");
    assert.ok(backFocus.matchesFocusVisible, "#back should match :focus-visible on keyboard focus");
    assert.notEqual(backFocus.outlineStyle, "none", "#back:focus-visible must show an outline");
    assert.ok(backFocus.outlineWidth >= 2, `#back outline width too thin: ${backFocus.outlineWidth}`);
    assert.ok(
        contrastRatio(backFocus.outlineColor, backFocus.bodyBg) >= 3.0,
        `#back focus outline contrast too low: ${backFocus.outlineColor}`,
    );
    await maybeScreenshot("a11y_unknown_route_back_focus.png");

    // 3. Example route: canvas aria-label, route focus, no inline outline:none, inset :focus-visible
    await navigate(`${origin}/prime-sieve`);
    let hasCanvas = false;
    for (let attempt = 0; attempt < 150; attempt++) {
        hasCanvas = await evaluate(`(() => {
            const canvas = document.querySelector("canvas");
            return !!canvas && canvas.getAttribute("aria-label") === "Prime sieve";
        })()`);
        if (hasCanvas) break;
        await delay(100);
    }
    assert.ok(hasCanvas, "Example canvas did not appear with aria-label='Prime sieve'");

    const canvasInitial = await evaluate(`(() => {
        const canvas = document.querySelector("canvas");
        const active = document.activeElement;
        return {
            ariaLabel: canvas.getAttribute("aria-label"),
            inlineOutline: canvas.style.outline,
            activeIsCanvas: active === canvas,
            activeIsImeMirror: active?.tagName === "TEXTAREA",
            activeTag: active?.tagName ?? "",
        };
    })()`);
    assert.equal(canvasInitial.ariaLabel, "Prime sieve", "Canvas must have aria-label matching example title");
    assert.equal(canvasInitial.inlineOutline, "", "prepareCanvas must not set inline outline: none");
    assert.ok(
        canvasInitial.activeIsCanvas || canvasInitial.activeIsImeMirror,
        `Route load must move focus into the active example, got: ${canvasInitial.activeTag}`,
    );

    // Verify pointer click focuses canvas (or GPUI IME mirror) without triggering :focus-visible
    await evaluate(`document.querySelector("canvas").blur()`);
    await call("Input.dispatchMouseEvent", {
        type: "mousePressed",
        x: 200,
        y: 200,
        button: "left",
        clickCount: 1,
    });
    await call("Input.dispatchMouseEvent", {
        type: "mouseReleased",
        x: 200,
        y: 200,
        button: "left",
        clickCount: 1,
    });
    const canvasAfterClick = await evaluate(`(() => {
        const canvas = document.querySelector("canvas");
        const active = document.activeElement;
        return {
            activeIsCanvas: active === canvas,
            activeIsImeMirror: active?.tagName === "TEXTAREA",
            matchesFocusVisible: canvas.matches(":focus-visible"),
        };
    })()`);
    assert.ok(
        canvasAfterClick.activeIsCanvas || canvasAfterClick.activeIsImeMirror,
        "Pointer click should focus canvas or GPUI IME mirror",
    );
    assert.equal(canvasAfterClick.matchesFocusVisible, false, "Pointer click on canvas should not trigger :focus-visible");

    // Verify keyboard focus on canvas triggers inset :focus-visible outline
    await evaluate(`document.getElementById("back").focus()`);
    await pressTab(); // establishes keyboard modality outside GPUI's IME textarea
    await evaluate(`document.querySelector("canvas").focus()`);
    const canvasKeyboardFocus = await evaluate(`(() => {
        const canvas = document.querySelector("canvas");
        const style = getComputedStyle(canvas);
        return {
            activeIsCanvas: document.activeElement === canvas,
            matchesFocusVisible: canvas.matches(":focus-visible"),
            outlineStyle: style.outlineStyle,
            outlineWidth: parseFloat(style.outlineWidth),
            outlineOffset: parseFloat(style.outlineOffset),
            outlineColor: style.outlineColor,
        };
    })()`);
    assert.equal(canvasKeyboardFocus.activeIsCanvas, true, "Canvas should be focused");
    assert.equal(canvasKeyboardFocus.matchesFocusVisible, true, "Keyboard-focused canvas should match :focus-visible");
    assert.notEqual(canvasKeyboardFocus.outlineStyle, "none", "canvas:focus-visible must show an outline");
    assert.ok(canvasKeyboardFocus.outlineWidth >= 2, `Canvas outline width too thin: ${canvasKeyboardFocus.outlineWidth}`);
    assert.ok(canvasKeyboardFocus.outlineOffset < 0, `Canvas outline must be inset (negative offset), got: ${canvasKeyboardFocus.outlineOffset}`);
    await maybeScreenshot("a11y_canvas_focus.png");

    assert.deepEqual(pageErrors, [], `Browser reported uncaught errors: ${JSON.stringify(pageErrors)}`);
    console.log("PASS: accessibility checks (viewport zoom, border contrast, focus-visible, route focus, canvas aria-label)", {
        borderOnCard: Number(borderOnCard.toFixed(2)),
        borderOnBody: Number(borderOnBody.toFixed(2)),
        canvasOutlineOffset: canvasKeyboardFocus.outlineOffset,
    });
} finally {
    socket?.close();
    if (browser.exitCode === null) {
        const exited = new Promise((resolve) => browser.once("exit", resolve));
        browser.kill();
        await Promise.race([exited, delay(2000)]);
    }
    fs.closeSync(log);
    localServer?.close();
    try {
        fs.rmSync(output, { recursive: true, force: true, maxRetries: 5, retryDelay: 50 });
    } catch {
        // Ignore transient cleanup races with exiting Chrome helper processes.
    }
}
