"use strict";

const test = require("node:test");
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const vm = require("node:vm");

const source = fs.readFileSync(
    path.join(
        __dirname,
        "../../internal/server/web/app.js"
    ),
    "utf8"
);

const start = source.indexOf(
    "let diagnosticExportPending = false;"
);

const end = source.indexOf(
    "function resetSettings()", start
);

assert.ok(start >= 0 && end > start);

const controller = source.slice(start, end);

function harness(options = {}) {
    const button = {
        disabled: false,
        addEventListener() {}
    };

    const status = { textContent: "" };
    const requests = [];
    const downloads = [];
    const objectURLs = [];
    const revoked = [];

    const context = vm.createContext({
        sessionToken: "synthetic-session",
        currentInvestigator: {},
        settingsUI: {
            section: { hidden: false }
        },

        window: {
            confirm: () => options.confirm !== false
        },

        document: {
            getElementById(id) {
                return id === "diagnostics-export"
                    ? button : status;
            },

            body: {
                append() {}
            },

            createElement() {
                return {
                    click() {
                        downloads.push(this.download);
                    },
                    remove() {}
                };
            }
        },

        URL: {
            createObjectURL(blob) {
                objectURLs.push(blob);
                return "blob:synthetic";
            },

            revokeObjectURL(url) {
                revoked.push(url);
            }
        },

        setTimeout(callback) {
            callback();
        },

        async profileRequest(path, method, payload) {
            requests.push({ path, method, payload });

            if (options.request) {
                return await options.request();
            }

            return archiveResponse(options);
        }
    });

    vm.runInContext(
        controller +
        "\nthis.run = exportDiagnostics;" +
        "\nthis.reset = resetDiagnosticExport;",
        context
    );

    return {
        context,
        button,
        status,
        requests,
        downloads,
        objectURLs,
        revoked,
        run: context.run,
        reset: context.reset
    };
}

function archiveResponse(options = {}) {
    return {
        ok: options.ok !== false,

        headers: {
            get() {
                return options.mime || "application/zip";
            }
        },

        async blob() {
            return { size: options.size ?? 128 };
        }
    };
}

test("Diagnostic export requires explicit consent", async () => {
    const h = harness({ confirm: false });

    await h.run();

    assert.equal(h.requests.length, 0);
    assert.equal(h.downloads.length, 0);
});

test("Diagnostic export requires an authenticated session", async () => {
    const h = harness();

    h.context.sessionToken = null;

    await h.run();

    assert.equal(h.requests.length, 0);
});

test("Diagnostic export requires an investigator profile", async () => {
    const h = harness();

    h.context.currentInvestigator = null;

    await h.run();

    assert.equal(h.requests.length, 0);
});

test("Diagnostic export requires visible settings", async () => {
    const h = harness();

    h.context.settingsUI.section.hidden = true;

    await h.run();

    assert.equal(h.requests.length, 0);
});

test("Diagnostic export uses the approved endpoint", async () => {
    const h = harness();

    await h.run();

    assert.equal(h.requests.length, 1);
    assert.equal(h.requests[0].method, "POST");
    assert.equal(
        h.requests[0].path,
        "/api/diagnostics/export"
    );

    assert.equal(h.requests[0].payload.confirm, true);

    assert.equal(
        h.downloads[0],
        "DFIR-Timeline-Diagnostics.zip"
    );

    assert.equal(h.revoked.length, 1);
    assert.equal(h.button.disabled, false);
});

for (const [name, options] of [
    ["HTTP failure", { ok: false }],
    ["Invalid MIME", { mime: "text/html" }],
    ["Empty archive", { size: 0 }],
    ["Oversized archive", { size: 26 * 1024 * 1024 + 1 }]
]) {
    test("Diagnostic export rejects " + name, async () => {
        const h = harness(options);

        await h.run();

        assert.equal(h.downloads.length, 0);
        assert.equal(h.objectURLs.length, 0);
        assert.equal(h.button.disabled, false);

        assert.match(
            h.status.textContent,
            /Unable to export/
        );
    });
}

test("Diagnostic export blocks concurrent downloads", async () => {
    let resolve;

    const pending = new Promise(done => {
        resolve = done;
    });

    const h = harness({
        request: () => pending
    });

    const first = h.run();

    await h.run();

    assert.equal(h.requests.length, 1);
    assert.equal(h.button.disabled, true);

    resolve(archiveResponse());

    await first;

    assert.equal(h.downloads.length, 1);
});

for (const action of ["session expiry", "settings closure"]) {
    test("Diagnostic export ignores late response after " + action, async () => {
        let resolve;

        const pending = new Promise(done => {
            resolve = done;
        });

        const h = harness({
            request: () => pending
        });

        const first = h.run();

        if (action === "session expiry") {
            h.context.sessionToken = null;
        } else {
            h.context.settingsUI.section.hidden = true;
        }

        h.reset();

        resolve(archiveResponse());

        await first;

        assert.equal(h.downloads.length, 0);
        assert.equal(h.objectURLs.length, 0);
        assert.equal(h.button.disabled, false);
    });
}