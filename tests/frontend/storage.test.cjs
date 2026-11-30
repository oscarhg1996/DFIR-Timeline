"use strict";

const test = require("node:test");
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const vm = require("node:vm");

const source = fs.readFileSync(
    path.join(
        __dirname,
        "../../internal/server/web/storage.js"
    ),
    "utf8"
);

const defaultDirectory = "C:\\DFIR-Timeline\\Incidents";
const customDirectory = "D:\\Synthetic-Investigations";
const selectionID = "a".repeat(43);

function storageStatus(overrides = {}) {
    return {
        active_directory: defaultDirectory,
        default_directory: defaultDirectory,
        configured: {
            schema_version: 1,
            mode: "default",
            directory: ""
        },
        storage_available: true,
        restart_required: false,
        configuration_error: false,
        ...overrides
    };
}

function customStatus() {
    return storageStatus({
        configured: {
            schema_version: 1,
            mode: "custom",
            directory: customDirectory
        },
        restart_required: true
    });
}

function createElement() {
    const listeners = new Map();

    return {
        value: "",
        textContent: "",
        hidden: false,
        disabled: false,
        checked: false,

        addEventListener(name, callback) {
            listeners.set(name, callback);
        },

        async dispatch(name) {
            return listeners.get(name)?.();
        }
    };
}

function fixture() {
    const elements = new Map();
    const requests = [];
    const responses = [];
    const timers = new Map();

    let nextTimer = 0;
    let unauthorized = 0;

    function element(id) {
        if (!elements.has(id)) {
            elements.set(id, createElement());
        }

        return elements.get(id);
    }

    const context = vm.createContext({
        window: {},
        document: {
            getElementById: element
        },

        setTimeout(callback, delay) {
            const id = ++nextTimer;

            timers.set(id, { callback, delay });

            return id;
        },

        clearTimeout(id) {
            timers.delete(id);
        }
    });

    vm.runInContext(source, context);

    const controller = context.window.createStorageSettings(
        async (url, method, data) => {
            requests.push({
                url,
                method,
                data: data === undefined
                    ? undefined
                    : JSON.parse(JSON.stringify(data))
            });

            assert.ok(
                responses.length > 0,
                "Unexpected HTTP request"
            );

            const response = responses.shift();

            if (response instanceof Error) {
                throw response;
            }

            return response;
        },

        () => {
            unauthorized++;
            controller.reset();
        }
    );

    return {
        controller,
        requests,
        timers,

        el(name) {
            return element("storage-" + name);
        },

        queue(status, body) {
            responses.push({
                status,
                json: async () => body
            });
        },

        fail() {
            responses.push(new Error("Network failure"));
        },

        deferResponse() {
            let resolve;

            const promise = new Promise(done => {
                resolve = done;
            });

            responses.push(promise);

            return (status, body) => {
                resolve({
                    status,
                    json: async () => body
                });
            };
        },

        async click(name) {
            await element(
                "storage-" + name
            ).dispatch("click");
        },

        async approve() {
            const checkbox = element("storage-approve");

            checkbox.checked = true;

            await checkbox.dispatch("change");
        },

        async runPoll() {
            assert.equal(timers.size, 1);

            const [id, timer] =
                timers.entries().next().value;

            assert.equal(timer.delay, 1000);

            timers.delete(id);
            timer.callback();

            await new Promise(setImmediate);
        },

        unauthorizedCount() {
            return unauthorized;
        }
    };
}

async function openSettings(f, status = storageStatus()) {
    f.queue(200, status);

    await f.controller.show();
}

async function selectDirectory(f) {
    f.queue(202, {
        state: "selecting",
        selection_id: selectionID
    });

    await f.click("browse");

    f.queue(200, {
        state: "ready",
        selection_id: selectionID,
        directory: customDirectory
    });

    await f.runPoll();
}

test("Storage settings show active and configured locations", async () => {
    const f = fixture();

    await openSettings(f);

    assert.equal(
        f.el("active-directory").value,
        defaultDirectory
    );

    assert.equal(
        f.el("configured-directory").value,
        defaultDirectory
    );

    assert.equal(f.el("browse").disabled, false);
    assert.equal(f.el("restart-required").hidden, true);
});

test("Storage settings distinguish pending configuration", async () => {
    const f = fixture();

    await openSettings(f, customStatus());

    assert.equal(
        f.el("active-directory").value,
        defaultDirectory
    );

    assert.equal(
        f.el("configured-directory").value,
        customDirectory
    );

    assert.equal(f.el("restart-required").hidden, false);
});

test("Storage browse starts asynchronous selection", async () => {
    const f = fixture();

    await openSettings(f);

    f.queue(202, {
        state: "selecting",
        selection_id: selectionID
    });

    await f.click("browse");

    assert.deepEqual(f.requests.at(-1), {
        url: "/api/storage/select",
        method: "POST",
        data: {}
    });

    assert.equal(f.controller.isPending(), true);
    assert.equal(f.el("browse").disabled, true);
    assert.equal(f.timers.size, 1);

    f.queue(200, {
        state: "selecting",
        selection_id: selectionID
    });

    await f.runPoll();

    assert.equal(f.timers.size, 1);
    assert.equal(f.controller.isPending(), true);
});

test("Storage selection requires explicit approval", async () => {
    const f = fixture();

    await openSettings(f);
    await selectDirectory(f);

    assert.equal(f.el("confirmation").hidden, false);
    assert.equal(f.el("confirm").disabled, true);

    assert.equal(
        f.el("selected-directory").value,
        customDirectory
    );

    const before = f.requests.length;

    await f.click("confirm");

    assert.equal(f.requests.length, before);

    await f.approve();

    assert.equal(f.el("confirm").disabled, false);
});

test("Storage confirmation sends identifier without directory", async () => {
    const f = fixture();

    await openSettings(f);
    await selectDirectory(f);
    await f.approve();

    f.queue(200, customStatus());

    await f.click("confirm");

    assert.deepEqual(f.requests.at(-1), {
        url: "/api/storage/confirm",
        method: "POST",
        data: {
            selection_id: selectionID,
            confirm: true
        }
    });

    assert.equal(
        f.el("active-directory").value,
        defaultDirectory
    );

    assert.equal(
        f.el("configured-directory").value,
        customDirectory
    );

    assert.equal(f.el("restart-required").hidden, false);
    assert.equal(f.el("confirmation").hidden, true);
});

for (const state of ["cancelled", "rejected", "failed", "expired"]) {
    test(`Storage handles ${state} selection without saving`, async () => {
        const f = fixture();

        await openSettings(f);

        f.queue(202, {
            state: "selecting",
            selection_id: selectionID
        });

        await f.click("browse");

        f.queue(200, {
            state,
            selection_id: selectionID
        });

        await f.runPoll();

        assert.equal(f.controller.isPending(), false);
        assert.equal(f.el("confirmation").hidden, true);
        assert.equal(f.el("browse").disabled, false);
        assert.equal(f.timers.size, 0);

        assert.equal(
            f.requests.some(
                r => r.url === "/api/storage/confirm"
            ),
            false
        );
    });
}

test("Storage discard clears pending approval", async () => {
    const f = fixture();

    await openSettings(f);
    await selectDirectory(f);
    await f.approve();

    const before = f.requests.length;

    await f.click("discard");

    assert.equal(f.requests.length, before);
    assert.equal(f.el("confirmation").hidden, true);
    assert.equal(f.el("approve").checked, false);
    assert.equal(f.el("selected-directory").value, "");
});

test("Storage default reset requires explicit confirmation", async () => {
    const f = fixture();

    await openSettings(f, customStatus());

    await f.click("default");

    assert.equal(f.el("confirmation").hidden, false);
    assert.equal(f.el("confirm").disabled, true);

    await f.approve();

    f.queue(200, storageStatus());

    await f.click("confirm");

    assert.deepEqual(f.requests.at(-1), {
        url: "/api/storage/default",
        method: "POST",
        data: {
            confirm: true
        }
    });

    assert.equal(f.el("restart-required").hidden, true);
});

test("Storage rejects mismatched selection identifiers", async () => {
    const f = fixture();

    await openSettings(f);

    f.queue(202, {
        state: "selecting",
        selection_id: selectionID
    });

    await f.click("browse");

    f.queue(200, {
        state: "ready",
        selection_id: "b".repeat(43),
        directory: customDirectory
    });

    await f.runPoll();

    assert.equal(f.el("confirmation").hidden, true);
    assert.equal(f.el("selected-directory").value, "");
    assert.equal(f.controller.isPending(), false);
});

test("Storage expired confirmation requires renewed selection", async () => {
    const f = fixture();

    await openSettings(f);
    await selectDirectory(f);
    await f.approve();

    f.queue(409, {
        error: "storage_confirmation_invalid"
    });

    await f.click("confirm");

    assert.equal(f.el("confirmation").hidden, true);
    assert.equal(f.el("approve").checked, false);
    assert.equal(f.el("browse").disabled, false);
});

test("Storage uncertain save blocks automatic retry", async () => {
    const f = fixture();

    await openSettings(f);
    await selectDirectory(f);
    await f.approve();

    f.fail();

    await f.click("confirm");

    assert.equal(f.el("browse").disabled, true);
    assert.equal(f.el("default").disabled, true);
    assert.equal(f.el("refresh").disabled, false);

    const before = f.requests.length;

    await f.click("browse");
    await f.click("confirm");
    await f.click("default");

    assert.equal(f.requests.length, before);

    f.queue(200, customStatus());

    await f.click("refresh");

    assert.equal(f.el("browse").disabled, true);
    assert.equal(f.el("restart-required").hidden, false);
});

test("Storage unauthorized response clears interface", async () => {
    const f = fixture();

    await openSettings(f);

    f.queue(401, {});

    await f.click("refresh");

    assert.equal(f.unauthorizedCount(), 1);
    assert.equal(f.el("active-directory").value, "");
    assert.equal(f.el("configured-directory").value, "");
    assert.equal(f.el("browse").disabled, true);
});

test("Storage reset cancels pending polling", async () => {
    const f = fixture();

    await openSettings(f);

    f.queue(202, {
        state: "selecting",
        selection_id: selectionID
    });

    await f.click("browse");

    f.controller.reset();

    assert.equal(f.timers.size, 0);
    assert.equal(f.controller.isPending(), false);
    assert.equal(f.el("active-directory").value, "");
    assert.equal(f.el("confirmation").hidden, true);
});

test("Storage ignores delayed response after session reset", async () => {
    const f = fixture();

    await openSettings(f);

    const complete = f.deferResponse();
    const pending = f.click("refresh");

    f.controller.reset();

    complete(200, customStatus());

    await pending;

    assert.equal(f.el("active-directory").value, "");
    assert.equal(f.el("configured-directory").value, "");
    assert.equal(f.el("restart-required").hidden, true);
});

test("Storage malformed configuration disables changes", async () => {
    const f = fixture();

    await openSettings(f, {
        ...storageStatus(),
        configured: {
            mode: "invalid"
        }
    });

    assert.equal(f.el("browse").disabled, true);
    assert.equal(f.el("default").disabled, true);
    assert.equal(f.el("refresh").disabled, false);
});

test("Storage corrupt configuration permits explicit recovery", async () => {
    const f = fixture();

    await openSettings(f, storageStatus({
        configured: null,
        configuration_error: true
    }));

    assert.equal(
        f.el("configured-directory").value,
        "Configuration unavailable"
    );

    assert.equal(f.el("browse").disabled, false);
    assert.equal(f.el("default").disabled, false);

    assert.equal(
        f.requests.some(r => r.method === "POST"),
        false
    );
});

test("Storage unavailable status is displayed correctly", async () => {
    const f = fixture();

    await openSettings(f, storageStatus({
        active_directory: "",
        storage_available: false,
        restart_required: true
    }));

    assert.equal(
        f.el("active-directory").value,
        "Unavailable"
    );

    assert.equal(
        f.el("availability").textContent,
        "Investigation storage unavailable"
    );

    assert.equal(f.el("restart-required").hidden, false);
});

async function approveRestart(f) {
    const checkbox = f.el("restart-approve");
    checkbox.checked = true;
    await checkbox.dispatch("change");
}

test("Restart hidden without pending configuration", async () => {
    const f = fixture();
    await openSettings(f);

    assert.equal(f.el("restart-controls").hidden, true);
    assert.equal(f.el("restart-button").disabled, true);
});

test("Restart requires explicit approval", async () => {
    const f = fixture();
    await openSettings(f, customStatus());

    assert.equal(f.el("restart-controls").hidden, false);
    assert.equal(f.el("restart-button").disabled, true);

    const before = f.requests.length;
    await f.click("restart-button");

    assert.equal(f.requests.length, before);

    await approveRestart(f);

    assert.equal(f.el("restart-button").disabled, false);
});

test("Restart submits only explicit confirmation", async () => {
    const f = fixture();
    await openSettings(f, customStatus());
    await approveRestart(f);

    f.queue(202, { status: "restarting" });
    await f.click("restart-button");

    assert.deepEqual(f.requests.at(-1), {
        url: "/api/application/restart",
        method: "POST",
        data: { confirm: true }
    });

    assert.equal(f.controller.isPending(), true);
    assert.equal(f.el("restart-button").disabled, true);
    assert.match(f.el("message").textContent, /restarting/i);
});

test("Restart conflict requires renewed approval", async () => {
    const f = fixture();
    await openSettings(f, customStatus());
    await approveRestart(f);

    f.queue(409, {});
    await f.click("restart-button");

    assert.equal(f.controller.isPending(), false);
    assert.equal(f.el("restart-approve").checked, false);
    assert.equal(f.el("restart-button").disabled, true);
});

test("Restart network failure prevents retry", async () => {
    const f = fixture();
    await openSettings(f, customStatus());
    await approveRestart(f);

    f.fail();
    await f.click("restart-button");

    const before = f.requests.length;
    await f.click("restart-button");

    assert.equal(f.requests.length, before);
    assert.equal(f.el("restart-button").disabled, true);
    assert.match(f.el("message").textContent, /uncertain/i);
});

test("Restart rejects malformed acknowledgement", async () => {
    const f = fixture();
    await openSettings(f, customStatus());
    await approveRestart(f);

    f.queue(202, { status: "unexpected" });
    await f.click("restart-button");

    assert.match(f.el("message").textContent, /uncertain/i);
    assert.equal(f.el("restart-button").disabled, true);
});

test("Restart unauthorized response clears interface", async () => {
    const f = fixture();
    await openSettings(f, customStatus());
    await approveRestart(f);

    f.queue(401, {});
    await f.click("restart-button");

    assert.equal(f.unauthorizedCount(), 1);
    assert.equal(f.el("restart-controls").hidden, true);
    assert.equal(f.el("restart-approve").checked, false);
});

test("Restart prevents overlapping submissions", async () => {
    const f = fixture();
    await openSettings(f, customStatus());
    await approveRestart(f);

    const complete = f.deferResponse();
    const pending = f.click("restart-button");

    const before = f.requests.length;
    await f.click("restart-button");

    assert.equal(f.requests.length, before);

    complete(202, { status: "restarting" });
    await pending;
});

test("Restart approval cleared when storage status changes", async () => {
    const f = fixture();
    await openSettings(f, customStatus());
    await approveRestart(f);

    f.queue(200, customStatus());
    await f.click("refresh");

    assert.equal(f.el("restart-approve").checked, false);
    assert.equal(f.el("restart-button").disabled, true);
});

test("Restart approval cleared by new storage selection", async () => {
    const f = fixture();
    await openSettings(f, customStatus());
    await approveRestart(f);

    await f.click("default");

    assert.equal(f.el("restart-approve").checked, false);
    assert.equal(f.el("restart-button").disabled, true);
});

test("Restart ignores delayed acknowledgement after reset", async () => {
    const f = fixture();
    await openSettings(f, customStatus());
    await approveRestart(f);

    const complete = f.deferResponse();
    const pending = f.click("restart-button");

    f.controller.reset();

    complete(202, { status: "restarting" });
    await pending;

    assert.equal(f.el("restart-controls").hidden, true);
    assert.equal(f.el("message").textContent, "");
});
