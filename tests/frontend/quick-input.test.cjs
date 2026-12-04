"use strict";

const test = require("node:test");
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const vm = require("node:vm");

const source = fs.readFileSync(
    path.join(
        __dirname,
        "../../internal/server/web/quick-input.js"
    ),
    "utf8"
);

function harness(options = {}) {
    const elements = new Map();
    let createdElements = 0;
    const channels = [];
    const windowEvents = new Map();

    let closed = false;
    let cleanURL = false;

    function element(id) {
        if (!elements.has(id)) {
            const listeners = new Map();

            elements.set(id, {
                value: "",
                checked: false,
                disabled: true,
                textContent: "",
                children: [],
                files: [],
                tagName: "",
                classList: {
                    add() {},
                    remove() {}
                },

                append(...children) {
                    this.children.push(...children);
                },

                replaceChildren(...children) {
                    this.children = [...children];
                },

                querySelectorAll(selector) {
                    const matches = [];

                    for (const child of this.children) {
                        if (child.tagName === selector.toUpperCase()) {
                            matches.push(child);
                        }

                        matches.push(
                            ...child.querySelectorAll(selector)
                        );
                    }

                    return matches;
                },

                focus() {},

                addEventListener(name, handler) {
                    if (!listeners.has(name)) {
                        listeners.set(name, []);
                    }

                    listeners.get(name).push(handler);
                },

                async fire(name) {
                    for (const handler of listeners.get(name) || []) {
                        await handler({
                            preventDefault() {},
                            isTrusted: true
                        });
                    }
                }
            });
        }

        return elements.get(id);
    }

    class MockChannel {
        constructor(name) {
            this.name = name;
            this.messages = [];
            this.closed = false;
            channels.push(this);
        }

        addEventListener(type, handler) {
            if (type === "message") {
                this.handler = handler;
            }
        }

        postMessage(data) {
            if (this.closed) {
                throw new Error("Channel closed");
            }

            this.messages.push(data);
        }

        receive(data) {
            if (!this.closed) {
                this.handler?.({ data });
            }
        }

        close() {
            this.closed = true;
        }
    }

    class MockFileReader {
        readAsArrayBuffer(file) {
            if (options.evidenceReadFailure) {
                this.onerror?.();
                return;
            }

            file.arrayBuffer().then(bytes => {
                this.result = bytes;
                this.onload?.();
            }).catch(() => {
                this.onerror?.();
            });
        }

        abort() {
            this.onabort?.();
        }
    }

    const window = {
        navigator: {
            userAgent: options.userAgent || ""
        },

        opener: options.opener ?? null,

        matchMedia() {
            return { matches: options.pinned === true };
        },

        close() {
            closed = true;
        },

        addEventListener(name, handler) {
            windowEvents.set(name, handler);
        }
    };

    vm.runInNewContext(source, {
        document: {
            getElementById: element,

            currentScript: {
                dataset: options.capability === undefined
                    ? {}
                    : { quickCapability: options.capability }
            },

            createElement(tag) {
                const node = element(
                    "__created_" + (++createdElements)
                );

                node.tagName = tag.toUpperCase();

                return node;
            }
        },

        window,

        location: {
            hash: options.hash ?? "#" + "a".repeat(32),
            pathname: "/quick-input"
        },

        history: {
            replaceState() {
                cleanURL = true;
            }
        },

        URL,
        File,
        FileReader: MockFileReader,
        ArrayBuffer,
        BroadcastChannel: MockChannel,
        setInterval: () => 1,
        clearInterval: () => {},
        setTimeout: () => 1,
        clearTimeout: () => {}
    });

    return {
        channels,
        ui: name => element("quick-" + name),
        closed: () => closed,
        cleanURL: () => cleanURL,

        fireWindow(name, event = {}) {
            return windowEvents.get(name)?.(event);
        }
    };
}

function connect(h) {
    const channel = h.channels[0];

    channel.receive({
        type: "ready",
        caseTitle: "Synthetic investigation",
        date: "2026-11-30",
        zone: "UTC"
    });

    return channel;
}

async function enter(h) {
    h.ui("time").value = "051411";
    h.ui("title").value = "Synthetic event";
    h.ui("description").value = "Synthetic description";
    h.ui("source").value = "Sentinel";

    await h.ui("time").fire("input");
    await h.ui("title").fire("input");
}

test("Popup remains disabled until connected", () => {
    const h = harness();

    assert.equal(h.ui("submit").disabled, true);
    assert.equal(h.cleanURL(), true);
    assert.equal(h.channels[0].messages[0].type, "hello");

    connect(h);

    assert.equal(h.ui("submit").disabled, false);
});

test("Popup rejects malformed channel capability", () => {
    const h = harness({ hash: "#invalid" });

    assert.equal(h.channels.length, 0);
    assert.equal(h.ui("submit").disabled, true);
});

test("Popup rejects an opener relationship", () => {
    const h = harness({ opener: {} });

    assert.equal(h.channels.length, 0);
    assert.equal(h.ui("submit").disabled, true);
});

test("Popup formats numeric timestamp entry", async () => {
    const h = harness();
    connect(h);

    await enter(h);

    assert.equal(h.ui("time").value, "05:14:11");
});

test("Popup retains draft after a rejected save", async () => {
    const h = harness();
    const channel = connect(h);

    await enter(h);
    await h.ui("form").fire("submit");

    channel.receive({
        type: "rejected",
        sequence: 1,
        message: "Invalid timestamp."
    });

    assert.equal(h.ui("title").value, "Synthetic event");
    assert.equal(h.ui("description").value, "Synthetic description");
    assert.equal(h.ui("submit").disabled, false);
});

test("Popup blocks duplicate pending submission", async () => {
    const h = harness();
    const channel = connect(h);

    await enter(h);

    await h.ui("form").fire("submit");
    await h.ui("form").fire("submit");

    assert.equal(
        channel.messages.filter(m => m.type === "add").length,
        1
    );
});

test("Popup ignores mismatched save acknowledgement", async () => {
    const h = harness();
    const channel = connect(h);

    await enter(h);
    await h.ui("form").fire("submit");

    channel.receive({
        type: "saved",
        sequence: 2
    });

    assert.equal(h.ui("title").value, "Synthetic event");
    assert.equal(h.ui("submit").disabled, true);
});

test("Popup clears saved fields but retains date and timezone", async () => {
    const h = harness();
    const channel = connect(h);

    await enter(h);
    await h.ui("form").fire("submit");

    channel.receive({
        type: "saved",
        sequence: 1
    });

    assert.equal(h.ui("title").value, "");
    assert.equal(h.ui("description").value, "");
    assert.equal(h.ui("time").value, "");

    assert.equal(h.ui("date").value, "2026-11-30");
    assert.equal(h.ui("zone").value, "UTC");
    assert.equal(h.ui("submit").disabled, false);
});

test("Popup prevents retry after uncertain save", async () => {
    const h = harness();
    const channel = connect(h);

    await enter(h);
    await h.ui("form").fire("submit");

    channel.receive({
        type: "uncertain",
        sequence: 1
    });

    assert.equal(h.ui("title").value, "Synthetic event");
    assert.equal(h.ui("submit").disabled, true);

    await h.ui("form").fire("submit");

    assert.equal(
        channel.messages.filter(m => m.type === "add").length,
        1
    );
});

test("Popup clears investigation data on session closure", async () => {
    const h = harness();
    const channel = connect(h);

    await enter(h);

    channel.receive({ type: "close" });

    assert.equal(h.ui("title").value, "");
    assert.equal(h.ui("description").value, "");
    assert.equal(h.ui("case").textContent, "");
    assert.equal(h.ui("date").value, "");
    assert.equal(h.ui("submit").disabled, true);

    assert.equal(channel.closed, true);
    assert.equal(h.closed(), true);
});

test("Popup submits selected evidence files", async () => {
    const h = harness();
    const channel = connect(h);

    await enter(h);

    const file = new File(
        ["Synthetic evidence"],
        "Email.txt",
        { type: "text/plain" }
    );

    h.ui("files").files = [file];

    await h.ui("files").fire("change");

    assert.equal(
        h.ui("attachments").children.length,
        1
    );

    await h.ui("form").fire("submit");

    const submission = channel.messages.find(
        message => message.type === "add"
    );

    assert.ok(submission);
    assert.equal(submission.files.length, 1);
    assert.equal(submission.files[0].name, "Email.txt");
    assert.equal(submission.files[0].size, file.size);

    assert.equal(h.ui("files").disabled, true);

    channel.receive({
        type: "saved",
        sequence: submission.sequence
    });

    assert.equal(
        h.ui("attachments").children.length,
        0
    );

    assert.equal(h.ui("files").disabled, false);
});

test("Popup retains evidence after rejected save", async () => {
    const h = harness();
    const channel = connect(h);

    await enter(h);

    h.ui("files").files = [
        new File(["Synthetic"], "Trace.csv")
    ];

    await h.ui("files").fire("change");
    await h.ui("form").fire("submit");

    const submission = channel.messages.find(
        message => message.type === "add"
    );

    channel.receive({
        type: "rejected",
        sequence: submission.sequence,
        message: "Synthetic rejection"
    });

    assert.equal(
        h.ui("attachments").children.length,
        1
    );

    assert.equal(h.ui("files").disabled, false);
    assert.equal(h.ui("submit").disabled, false);

    await h.ui("form").fire("submit");

    const submissions = channel.messages.filter(
        message => message.type === "add"
    );

    assert.equal(submissions.length, 2);
    assert.equal(
        submissions[1].files[0].name,
        "Trace.csv"
    );
});

test("Popup removes pending evidence before saving", async () => {
    const h = harness();
    const channel = connect(h);

    await enter(h);

    h.ui("files").files = [
        new File(["One"], "Email.txt"),
        new File(["Two"], "Trace.csv")
    ];

    await h.ui("files").fire("change");

    const buttons = h.ui("attachments")
        .querySelectorAll("button");

    assert.equal(buttons.length, 2);

    await buttons[0].fire("click");

    assert.equal(
        h.ui("attachments").children.length,
        1
    );

    await h.ui("form").fire("submit");

    const submission = channel.messages.find(
        message => message.type === "add"
    );

    assert.equal(submission.files.length, 1);
    assert.equal(submission.files[0].name, "Trace.csv");
});

test("Popup rejects excessive attachment count", async () => {
    const h = harness();

    connect(h);

    h.ui("files").files = Array.from(
        { length: 21 },
        (_, index) => new File(
            ["Synthetic"],
            "Evidence-" + index + ".txt"
        )
    );

    await h.ui("files").fire("change");

    assert.equal(
        h.ui("attachments").children.length,
        0
    );

    assert.match(
        h.ui("status").textContent,
        /Evidence limit exceeded/
    );
});

test("Popup clears evidence on session closure", async () => {
    const h = harness();
    const channel = connect(h);

    h.ui("files").files = [
        new File(["Synthetic"], "Endpoint.txt")
    ];

    await h.ui("files").fire("change");

    channel.receive({ type: "close" });

    assert.equal(
        h.ui("attachments").children.length,
        0
    );

    assert.equal(h.ui("files").disabled, true);
    assert.equal(h.closed(), true);
});

test("Popup clears evidence on pagehide", async () => {
    const h = harness();
    const channel = connect(h);

    h.ui("files").files = [
        new File(["Synthetic"], "Endpoint.txt")
    ];

    await h.ui("files").fire("change");

    h.fireWindow("pagehide");

    assert.equal(
        h.ui("attachments").children.length,
        0
    );

    assert.equal(h.ui("files").disabled, true);
    assert.equal(channel.closed, true);
    assert.equal(h.ui("case").textContent, "");
});

test("Popup submits evidence URL references", async () => {
    const h = harness();
    const channel = connect(h);

    await enter(h);

    h.ui("reference-label").value = "Synthetic investigation";
    h.ui("reference-url").value = "https://example.com/case/1";

    await h.ui("reference-add").fire("click");

    assert.equal(
        h.ui("reference-list").children.length, 1
    );

    await h.ui("form").fire("submit");

    const submission = channel.messages.find(
        message => message.type === "add"
    );

    assert.ok(submission);
    assert.equal(submission.references.length, 1);

    assert.equal(
        submission.references[0].label,
        "Synthetic investigation"
    );

    assert.equal(
        submission.references[0].url,
        "https://example.com/case/1"
    );

    channel.receive({
        type: "saved",
        sequence: submission.sequence
    });

    assert.equal(
        h.ui("reference-list").children.length, 0
    );
});

test("Popup rejects unsafe evidence URL schemes", async () => {
    const h = harness();
    connect(h);

    for (const url of [
        "javascript:alert(1)",
        "file:///C:/Windows",
        "data:text/html,test",
        "https://user:password@example.com"
    ]) {
        h.ui("reference-url").value = url;

        await h.ui("reference-add").fire("click");

        assert.equal(
            h.ui("reference-list").children.length, 0
        );

        assert.match(
            h.ui("status").textContent,
            /Enter a valid HTTP or HTTPS URL/
        );
    }
});

test("Popup retains URL references after rejection", async () => {
    const h = harness();
    const channel = connect(h);

    await enter(h);

    h.ui("reference-url").value = "https://example.com";

    await h.ui("reference-add").fire("click");
    await h.ui("form").fire("submit");

    const submission = channel.messages.find(
        message => message.type === "add"
    );

    channel.receive({
        type: "rejected",
        sequence: submission.sequence,
        message: "Synthetic rejection"
    });

    assert.equal(
        h.ui("reference-list").children.length, 1
    );

    assert.equal(h.ui("reference-add").disabled, false);
});

test("Popup prevents losing unadded URL input", async () => {
    const h = harness();
    const channel = connect(h);

    await enter(h);

    h.ui("reference-url").value = "https://example.com";

    await h.ui("form").fire("submit");

    assert.equal(
        channel.messages.filter(
            message => message.type === "add"
        ).length,
        0
    );

    assert.match(
        h.ui("status").textContent,
        /pending URL reference/
    );
});

test("Popup edits and removes URL references", async () => {
    const h = harness();
    connect(h);

    h.ui("reference-url").value = "https://example.com/old";

    await h.ui("reference-add").fire("click");

    const buttons = h.ui("reference-list")
        .querySelectorAll("button");

    await buttons[0].fire("click");

    assert.equal(
        h.ui("reference-url").value,
        "https://example.com/old"
    );

    h.ui("reference-url").value =
        "https://example.com/updated";

    await h.ui("reference-add").fire("click");

    assert.equal(
        h.ui("reference-list").children.length, 1
    );

    const updatedButtons = h.ui("reference-list")
        .querySelectorAll("button");

    await updatedButtons[1].fire("click");

    assert.equal(
        h.ui("reference-list").children.length, 0
    );
});

test("Popup clears URL references on session closure", async () => {
    const h = harness();
    const channel = connect(h);

    h.ui("reference-url").value = "https://example.com";

    await h.ui("reference-add").fire("click");

    channel.receive({ type: "close" });

    assert.equal(
        h.ui("reference-list").children.length, 0
    );

    assert.equal(h.ui("reference-url").value, "");
    assert.equal(h.ui("reference-add").disabled, true);
});

test("Quick Input submits selected ATT&CK technique IDs",
async () => {
    const h = harness();
    const channel = connect(h);

    await enter(h);

    const search = h.ui("attack-search");

    search.value = "PowerShell";

    const pending = search.fire("focus");

    const request = channel.messages.find(
        message => message.type === "attack-catalog"
    );

    assert.ok(request);

    channel.receive({
        type: "attack-result",
        requestID: request.requestID,
        ok: true,
        catalog: {
            schema_version: 1,
            domain: "enterprise-attack",
            version: "20.1",
            techniques: [
                {
                    id: "T1059.001",
                    name: "PowerShell",
                    tactics: ["execution"],
                    subtechnique: true
                },
                ...Array.from({ length: 499 }, (_, i) => ({
                    id: "T" + String(2000 + i),
                    name: "Synthetic technique " + i,
                    tactics: ["execution"],
                    subtechnique: false
                }))
            ]
        }
    });

    await pending;

    const results = h.ui("attack-results");

    assert.equal(results.children.length, 1);

    await results.children[0].fire("click");

    await h.ui("form").fire("submit");

    const submission = channel.messages.find(
        message => message.type === "add"
    );

    assert.ok(submission);

    assert.deepEqual(
        Array.from(submission.attack_technique_ids),
        ["T1059.001"]
    );

    assert.equal(
        submission.attack_techniques,
        undefined
    );

    assert.equal(
        submission.session_token,
        undefined
    );
});

test("Pinned Input requires a valid channel capability", () => {
    const h = harness({
        pinned: true,
        capability: "invalid",
        opener: {},
        hash: ""
    });

    assert.equal(h.channels.length, 0);
    assert.equal(h.ui("submit").disabled, true);
});

test("Pinned Input remains disabled until connected", () => {
    const h = harness({
        pinned: true,
        capability: "b".repeat(32),
        opener: {},
        hash: ""
    });

    assert.equal(h.channels.length, 1);
    assert.equal(
        h.channels[0].name,
        "dfir-quick-" + "b".repeat(32)
    );
    assert.equal(h.ui("submit").disabled, true);

    connect(h);

    assert.equal(h.ui("submit").disabled, false);
});

test("Ordinary popup cannot bypass opener protection", () => {
    const h = harness({
        pinned: false,
        capability: "b".repeat(32),
        opener: {}
    });

    assert.equal(h.channels.length, 0);
    assert.equal(h.ui("submit").disabled, true);
});

test("Pinned Input clears sensitive data on session closure", async () => {
    const h = harness({
        pinned: true,
        capability: "b".repeat(32),
        opener: {},
        hash: ""
    });

    const channel = connect(h);

    await enter(h);

    channel.receive({ type: "close" });

    assert.equal(h.ui("title").value, "");
    assert.equal(h.ui("description").value, "");
    assert.equal(h.ui("case").textContent, "");
    assert.equal(h.ui("submit").disabled, true);
    assert.equal(channel.closed, true);
    assert.equal(h.closed(), true);
});

test("Timezone suggestions remain unavailable before connection", async () => {
    const h = harness();

    await h.ui("zone").fire("focus");

    assert.equal(
        h.ui("zone-suggestions").children.length, 0
    );
});

test("Timezone bank supports searching and selection", async () => {
    const h = harness();

    connect(h);

    await h.ui("zone").fire("focus");

    assert.equal(
        h.ui("zone-suggestions").children.length, 17
    );

    h.ui("zone").value = "London";

    await h.ui("zone").fire("input");

    const results = h.ui("zone-suggestions").children;

    assert.equal(results.length, 1);
    assert.equal(results[0].textContent, "Europe/London");

    await results[0].fire("click");

    assert.equal(h.ui("zone").value, "Europe/London");
    assert.equal(
        h.ui("zone-suggestions").children.length, 0
    );
});

test("Timezone suggestions clear on session closure", async () => {
    const h = harness();
    const channel = connect(h);

    await h.ui("zone").fire("focus");

    channel.receive({ type: "close" });

    assert.equal(
        h.ui("zone-suggestions").children.length, 0
    );
    assert.equal(h.ui("zone").value, "");
});


test("Safari Input transfers buffered evidence", async () => {
    const h = harness({
        userAgent: "Mozilla/5.0 AppleWebKit/605.1.15 Version/26.0 Safari/605.1.15"
    });

    const channel = connect(h);
    await enter(h);

    const file = new File(
        ["Synthetic evidence"],
        "Evidence.txt",
        { type: "text/plain" }
    );

    h.ui("files").files = [file];

    await h.ui("files").fire("change");
    await h.ui("form").fire("submit");

    const submission = channel.messages.find(
        message => message.type === "add"
    );

    assert.ok(submission);
    assert.equal(submission.files, undefined);
    assert.equal(submission.fileSnapshots.length, 1);

    const snapshot = submission.fileSnapshots[0];

    assert.equal(snapshot.name, file.name);
    assert.equal(snapshot.mediaType, file.type);
    assert.equal(snapshot.bytes.byteLength, file.size);

    assert.equal(
        Buffer.from(snapshot.bytes).toString("utf8"),
        "Synthetic evidence"
    );

    channel.receive({
        type: "saved",
        sequence: submission.sequence
    });

    assert.equal(h.ui("attachments").children.length, 0);
});


test("Safari evidence read failure retains draft", async () => {
    const h = harness({
        userAgent: "AppleWebKit/605.1.15 Version/26.0 Safari/605.1.15",
        evidenceReadFailure: true
    });

    const channel = connect(h);
    await enter(h);

    h.ui("files").files = [
        new File(["Synthetic"], "Evidence.txt")
    ];

    await h.ui("files").fire("change");
    await h.ui("form").fire("submit");

    assert.equal(
        channel.messages.some(message => message.type === "add"),
        false
    );

    assert.equal(h.ui("title").value, "Synthetic event");
    assert.equal(h.ui("attachments").children.length, 1);
    assert.equal(h.ui("submit").disabled, false);
});


test("Chrome Input retains original evidence transport", async () => {
    const h = harness({
        userAgent: "AppleWebKit/537.36 Chrome/140.0 Safari/537.36",
        evidenceReadFailure: true
    });

    const channel = connect(h);
    await enter(h);

    h.ui("files").files = [
        new File(["Synthetic"], "Evidence.txt")
    ];

    await h.ui("files").fire("change");
    await h.ui("form").fire("submit");

    const submission = channel.messages.find(
        message => message.type === "add"
    );

    assert.ok(submission);
    assert.equal(submission.files.length, 1);
    assert.equal(submission.fileSnapshots, undefined);
});