"use strict";

const test = require("node:test");
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const vm = require("node:vm");

const source = fs.readFileSync(
    path.join(
        __dirname,
        "../../internal/server/web/timeline.js"
    ),
    "utf8"
);

const CASE_ID = "00000000-0000-4000-8000-000000000001";
const EVENT_ID = "00000000-0000-4000-8000-000000000002";

const HASH_A = "a".repeat(64);
const HASH_B = "b".repeat(64);

class Element {
    constructor(tagName = "div") {
        this.tagName = tagName;
        this.value = "";
        this.checked = false;
        this.hidden = false;
        this.disabled = false;
        this.open = false;
        this.textContent = "";
        this.children = [];
        this.listeners = new Map();

        this.classList = {
            add() {},
            remove() {}
        };
    }

    set innerHTML(value) {
        throw new Error("Unsafe HTML assignment");
    }

    insertAdjacentHTML() {
        throw new Error("Unsafe HTML insertion");
    }

    append(...elements) {
        this.children.push(...elements);
    }

    replaceChildren(...elements) {
        this.children = elements;
    }

    querySelectorAll(selector) {
        return this.children.flatMap(child => [
            ...(child.tagName === selector ? [child] : []),
            ...child.querySelectorAll(selector)
        ]);
    }

    addEventListener(name, handler) {
        if (!this.listeners.has(name)) {
            this.listeners.set(name, []);
        }

        this.listeners.get(name).push(handler);
    }

    async fire(name) {
        for (const handler of this.listeners.get(name) || []) {
            await handler({
                preventDefault() {}
            });
        }
    }
}

function eventRecord(overrides = {}) {
    return {
        event_id: EVENT_ID,
        revision: 1,
        title: "Synthetic event",
        description: "Synthetic description",
        evidence_source: "Synthetic logs",
        hidden_from_presentation: false,
        timestamp: {
            date: "2026-11-30",
            time: "10:00",
            timezone: "UTC",
            offset_seconds: 0,
            precision: "minute",
            utc: "2026-11-30T10:00:00Z"
        },
        ...overrides
    };
}

function snapshot(
    events = [],
    revision = 0,
    token = HASH_A
) {
    return {
        schema_version: 1,
        incident_id: CASE_ID,
        revision_exact: String(revision),
        version_token: token,
        events,
        audit_count: revision
    };
}

function response(status, data) {
    return {
        status,
        async json() {
            return data;
        }
    };
}

function harness(options = {}) {
    const elements = new Map();
    const requests = [];
    const queued = [];

    const channels = [];
    const openedWindows = [];

    class MockBroadcastChannel {
        constructor(name) {
            this.name = name;
            this.messages = [];
            this.closed = false;
            this.listener = null;
            channels.push(this);
        }

        addEventListener(type, listener) {
            if (type === "message") {
                this.listener = listener;
            }
        }

        postMessage(data) {
            if (this.closed) {
                throw new Error("Channel closed");
            }

            this.messages.push(data);
        }

        async receive(data) {
            if (!this.closed && this.listener) {
                await this.listener({ data });
            }
        }

        close() {
            this.closed = true;
        }
    }

    let unauthorized = 0;
    let confirmed = true;

    function element(id) {
        if (!elements.has(id)) {
            elements.set(id, new Element());
        }

        return elements.get(id);
    }

    const document = {
        getElementById: element,
        createElement: tag => new Element(tag)
    };

    const window = {
        confirm: () => confirmed,
        crypto: require("node:crypto").webcrypto,
        open(url, target, features) {
            openedWindows.push({ url, target, features });
            return null;
        }
    };

    if (options.pictureInPicture) {
        window.documentPictureInPicture =
            options.pictureInPicture;
    }

    vm.runInNewContext(source, {
        fetch: options.fetch,
        DOMParser: options.DOMParser,
        location: { origin: "http://127.0.0.1:12345" },
        document,
        window,
        File,
        FormData,
        ArrayBuffer,
        BroadcastChannel: MockBroadcastChannel,
        setInterval: () => 1,
        clearInterval: () => {}
    });

    const controller = window.createTimeline(
        async (path, method, payload) => {
            requests.push({ path, method, payload });

            if (queued.length === 0) {
                throw new Error("Unexpected HTTP request");
            }

            return await queued.shift()();
        },
        () => {
            unauthorized++;
        }
    );

    return {
        controller,
        requests,
        channels,
        openedWindows,
        ui: name => element("timeline-" + name),
        queue(status, data) {
            queued.push(() => response(status, data));
        },
        fail() {
            queued.push(() => {
                throw new Error("Simulated transport failure");
            });
        },
        defer() {
            let resolve;

            const promise = new Promise(done => {
                resolve = done;
            });

            queued.push(() => promise);

            return resolve;
        },
        unauthorized: () => unauthorized,
        confirm: value => {
            confirmed = value;
        }
    };
}

async function open(h, data = snapshot()) {
    h.queue(200, data);
    await h.controller.show(CASE_ID);
}

async function enterEvent(h, title = "Synthetic event") {
    h.ui("date").value = "2026-11-30";
    h.ui("time").value = "10:00";
    h.ui("zone").value = "UTC";
    h.ui("title").value = title;

    await h.ui("title").fire("input");
}

function allText(element) {
    return [
        element.textContent,
        ...element.children.map(allText)
    ].join("\n");
}

test("Timeline opens with an empty valid record", async () => {
    const h = harness();

    await open(h);

    assert.equal(h.ui("section").hidden, false);
    assert.equal(h.ui("submit").disabled, false);
    assert.equal(h.ui("list").children.length, 0);
    assert.equal(h.controller.blocksNavigation(), false);
});

test("Timeline submission preserves source precision", async () => {
    const h = harness();

    await open(h);
    await enterEvent(h);

    h.ui("time").value = "10:00:00.123456789";

    h.queue(201, snapshot([eventRecord({
        timestamp: {
            date: "2026-11-30",
            time: "10:00:00.123456789",
            timezone: "UTC",
            utc: "2026-11-30T10:00:00.123456789Z"
        }
    })], 1, HASH_B));

    await h.ui("form").fire("submit");

    assert.equal(h.requests[1].method, "POST");
    assert.equal(
        h.requests[1].payload.time,
        "10:00:00.123456789"
    );

    assert.equal(
        h.requests[1].payload.expected_revision,
        "0"
    );

    assert.equal(
        h.requests[1].payload.expected_version,
        HASH_A
    );

    assert.equal(h.ui("title").value, "");
    assert.equal(h.controller.blocksNavigation(), false);
});

test("Invalid event response retains investigator input", async () => {
    const h = harness();

    await open(h);
    await enterEvent(h);

    h.queue(400, {
        message: "Invalid timestamp"
    });

    await h.ui("form").fire("submit");

    assert.equal(h.ui("title").value, "Synthetic event");
    assert.equal(h.ui("submit").disabled, false);
    assert.equal(h.controller.blocksNavigation(), true);
});

test("Unconfirmed save prevents repeated submission", async () => {
    const h = harness();

    await open(h);
    await enterEvent(h);

    h.fail();

    await h.ui("form").fire("submit");

    assert.equal(h.ui("title").value, "Synthetic event");
    assert.equal(h.ui("submit").disabled, true);
    assert.equal(h.controller.blocksNavigation(), true);

    await h.ui("form").fire("submit");

    assert.equal(h.requests.length, 2);

    h.queue(200, snapshot([eventRecord()], 1, HASH_B));

    await h.ui("refresh").fire("click");

    assert.equal(h.ui("submit").disabled, true);
    assert.equal(h.ui("cancel").disabled, false);

    await h.ui("cancel").fire("click");

    assert.equal(h.controller.blocksNavigation(), false);
    assert.equal(h.ui("list").children.length, 1);
});

test("Stale write conflict requires timeline review", async () => {
    const h = harness();

    await open(h);
    await enterEvent(h);

    h.queue(409, {
        code: "timeline_conflict"
    });

    await h.ui("form").fire("submit");

    assert.equal(h.ui("submit").disabled, true);
    assert.equal(h.ui("cancel").disabled, true);
    assert.equal(h.ui("title").value, "Synthetic event");
});

test("Concurrent form submissions are blocked", async () => {
    const h = harness();

    await open(h);
    await enterEvent(h);

    const resolve = h.defer();

    const first = h.ui("form").fire("submit");

    await h.ui("form").fire("submit");

    assert.equal(h.requests.length, 2);

    resolve(response(
        201,
        snapshot([eventRecord()], 1, HASH_B)
    ));

    await first;

    assert.equal(h.ui("submit").disabled, false);
});

test("Session reset ignores delayed save response", async () => {
    const h = harness();

    await open(h);
    await enterEvent(h);

    const resolve = h.defer();

    const pending = h.ui("form").fire("submit");

    h.controller.reset();

    resolve(response(
        201,
        snapshot([eventRecord()], 1, HASH_B)
    ));

    await pending;

    assert.equal(h.ui("section").hidden, true);
    assert.equal(h.ui("list").children.length, 0);
    assert.equal(h.ui("title").value, "");
    assert.equal(h.ui("submit").disabled, true);
});

test("Unauthorized timeline access invokes session handler", async () => {
    const h = harness();

    h.queue(401, {});

    await h.controller.show(CASE_ID);

    assert.equal(h.unauthorized(), 1);
});

test("Event content is rendered as literal text", async () => {
    const h = harness();

    const content = "<img src=x onerror=alert(1)>";

    await open(h, snapshot([
        eventRecord({
            title: content,
            description: content
        })
    ], 1, HASH_B));

    assert.ok(allText(h.ui("list")).includes(content));

    assert.equal(
        h.ui("list").querySelectorAll("img").length,
        0
    );
});

test("Cancelled deletion sends no mutation", async () => {
    const h = harness();

    await open(h, snapshot([eventRecord()], 1, HASH_B));

    h.confirm(false);

    const buttons = h.ui("list").querySelectorAll("button");

    const deletion = buttons.find(
        button => button.textContent === "Delete Event"
    );

    await deletion.fire("click");

    assert.equal(h.requests.length, 1);
});

test("Edit preserves unchanged source timestamp", async () => {
    const h = harness();

    const original = eventRecord();

    await open(h, snapshot([original], 1, HASH_A));

    const edit = h.ui("list").querySelectorAll("button").find(
        button => button.textContent === "Edit Event"
    );

    await edit.fire("click");

    h.ui("description").value = "Corrected description";

    h.queue(200, snapshot([
        {
            ...original,
            revision: 2,
            description: "Corrected description"
        }
    ], 2, HASH_B));

    await h.ui("form").fire("submit");

    const request = h.requests[1];

    assert.equal(request.method, "PUT");
    assert.equal(request.payload.event_revision, "1");
    assert.equal(request.payload.date, original.timestamp.date);
    assert.equal(request.payload.time, original.timestamp.time);
    assert.equal(request.payload.timezone, "UTC");
    assert.equal(request.payload.utc_offset, "");
});

test("Audit is loaded read-only and rendered as text", async () => {
    const h = harness();

    const content = "<script>test</script>";
    const event = eventRecord({ title: content });

    await open(h, snapshot([event], 1, HASH_B));

    h.queue(200, {
        incident_id: CASE_ID,
        revision_exact: "1",
        version_token: HASH_B,
        next_before: 0,
        entries: [{
            sequence: 1,
            action: "event_created",
            event_id: EVENT_ID,
            timestamp: "2026-11-30T10:00:00Z",
            investigator: {
                first_name: "Synthetic",
                last_name: "Investigator"
            },
            after: event
        }]
    });

    h.ui("audit-panel").open = true;

    await h.ui("audit-panel").fire("toggle");

    assert.equal(h.requests[1].method, "GET");

    assert.equal(
        h.requests[1].path,
        "/api/incidents/" + CASE_ID +
        "/timeline/audit?version=" + HASH_B
    );

    assert.ok(
        allText(h.ui("audit-list")).includes(content)
    );

    assert.equal(
        h.ui("audit-list").querySelectorAll("script").length,
        0
    );
});

test("Audit rejects mismatched timeline version", async () => {
    const h = harness();

    await open(h, snapshot([eventRecord()], 1, HASH_B));

    h.queue(200, {
        incident_id: CASE_ID,
        revision_exact: "1",
        version_token: HASH_A,
        next_before: 0,
        entries: []
    });

    h.ui("audit-panel").open = true;

    await h.ui("audit-panel").fire("toggle");

    assert.equal(h.ui("audit-list").children.length, 0);

    assert.match(
        h.ui("audit-status").textContent,
        /Unable to load/
    );
});

test("Workspace reset clears audit history", async () => {
    const h = harness();

    await open(h, snapshot([eventRecord()], 1, HASH_B));

    h.ui("audit-list").append(new Element("li"));
    h.ui("audit-panel").open = true;

    h.controller.reset();

    assert.equal(h.ui("audit-list").children.length, 0);
    assert.equal(h.ui("audit-panel").open, false);
    assert.equal(h.ui("audit-status").textContent, "");
});

test("Workspace reset ignores delayed audit response", async () => {
    const h = harness();

    await open(h, snapshot());

    const resolve = h.defer();

    h.ui("audit-panel").open = true;

    const pending = h.ui("audit-panel").fire("toggle");

    h.controller.reset();

    resolve(response(200, {
        incident_id: CASE_ID,
        revision_exact: "0",
        version_token: HASH_A,
        entries: [],
        next_before: 0
    }));

    await pending;

    assert.equal(h.ui("audit-list").children.length, 0);
    assert.equal(h.ui("audit-status").textContent, "");
    assert.equal(h.ui("audit-panel").open, false);
});

test("Numeric event time entry inserts separators", async () => {
    const h = harness();

    await open(h);

    const cases = [
        ["0505", "05:05"],
        ["051411", "05:14:11"],
        ["051411123", "05:14:11.123"],
        ["235959123456789", "23:59:59.123456789"],
        ["05:14:11.123", "05:14:11.123"]
    ];

    for (const [input, expected] of cases) {
        h.ui("time").value = input;

        await h.ui("time").fire("input");

        assert.equal(h.ui("time").value, expected);
    }
});

test("Explicit EDT source notation is retained", async () => {
    const h = harness();

    await open(h);
    await enterEvent(h);

    h.ui("zone").value = "edt";

    h.queue(400, { message: "Synthetic response" });

    await h.ui("form").fire("submit");

    assert.equal(h.requests[1].payload.timezone, "EDT");
});

test("Automatic Eastern timezone maps to IANA location", async () => {
    const h = harness();

    await open(h);
    await enterEvent(h);

    h.ui("zone").value = "ET";

    h.queue(400, { message: "Synthetic response" });

    await h.ui("form").fire("submit");

    assert.equal(
        h.requests[1].payload.timezone,
        "America/New_York"
    );
});

test("Analyst visibility control persists immediately", async () => {
    const h = harness();
    const original = eventRecord();

    await open(h, snapshot([original], 1, HASH_A));

    const checkbox =
        h.ui("list").querySelectorAll("input")[0];

    assert.equal(checkbox.checked, false);

    h.queue(200, snapshot([
        eventRecord({
            revision: 2,
            hidden_from_presentation: true
        })
    ], 2, HASH_B));

    checkbox.checked = true;

    await checkbox.fire("change");

    const request = h.requests[1];

    assert.equal(request.method, "PUT");
    assert.equal(request.payload.event_revision, "1");
    assert.equal(request.payload.expected_version, HASH_A);
    assert.equal(request.payload.hidden_from_presentation, true);
    assert.equal(request.payload.title, original.title);
    assert.equal(request.payload.time, original.timestamp.time);
    assert.equal(request.payload.timezone, original.timestamp.timezone);
    assert.equal(request.payload.description, original.description);
    assert.equal(request.payload.evidence_source, original.evidence_source);

    assert.equal(
        h.ui("list").querySelectorAll("input")[0].checked,
        true
    );
});

test("Rejected visibility change retains stored value", async () => {
    const h = harness();

    await open(h, snapshot([eventRecord()], 1, HASH_A));

    const checkbox =
        h.ui("list").querySelectorAll("input")[0];

    h.queue(409, { code: "timeline_conflict" });

    checkbox.checked = true;

    await checkbox.fire("change");

    assert.equal(checkbox.checked, false);
    assert.equal(checkbox.disabled, true);
    assert.equal(h.controller.blocksNavigation(), true);
});

test("Presenter excludes hidden events from its rendered content", async () => {
    const h = harness();

    const events = [
        eventRecord({ title: "Visible event" }),
        eventRecord({
            event_id: "00000000-0000-4000-8000-000000000003",
            title: "Hidden confidential event",
            hidden_from_presentation: true
        })
    ];

    const current = snapshot(events, 2, HASH_A);

    await open(h, current);

    h.queue(200, current);

    await h.ui("view-presenter").fire("click");

    assert.equal(h.ui("form").hidden, true);
    assert.equal(h.ui("list").children.length, 0);
    assert.equal(h.ui("present-title").textContent, "Visible event");
    assert.equal(h.ui("present-count").textContent, "Event 1 of 1");

    assert.equal(
        allText(h.ui("present-track")).includes(
            "Hidden confidential event"
        ),
        false
    );
});

test("Unsaved input blocks working view switching", async () => {
    const h = harness();

    await open(h);
    await enterEvent(h);

    await h.ui("view-presenter").fire("click");

    assert.equal(h.requests.length, 1);
    assert.equal(h.ui("form").hidden, false);
    assert.equal(h.ui("title").value, "Synthetic event");
});

test("Presenter navigation remains available after refresh", async () => {
    const h = harness();

    const events = [
        eventRecord({ title: "First event" }),
        eventRecord({
            event_id: "00000000-0000-4000-8000-000000000003",
            title: "Second event"
        })
    ];

    const current = snapshot(events, 2, HASH_A);

    await open(h, current);

    h.queue(200, current);

    await h.ui("view-presenter").fire("click");

    assert.equal(h.ui("present-prev").disabled, true);
    assert.equal(h.ui("present-next").disabled, false);

    await h.ui("present-next").fire("click");

    assert.equal(h.ui("present-title").textContent, "Second event");
    assert.equal(h.ui("present-prev").disabled, false);
    assert.equal(h.ui("present-next").disabled, true);
});

test("Selected display timezone preserves original source timestamp", async () => {
    const h = harness();

    await open(h, snapshot([eventRecord()], 1, HASH_A));

    h.controller.setDisplayTimezone("America/New_York");

    const text = allText(h.ui("list"));

    assert.ok(text.includes("05:00:00"));
    assert.ok(text.includes("GMT-05:00"));
    assert.ok(text.includes("2026-11-30T10:00:00Z"));
    assert.ok(text.includes("Original: 2026-11-30 10:00 UTC"));
    assert.equal(h.requests.length, 1);
});

function filterTestEvents() {
    return [
        eventRecord({
            title: "Phishing email",
            description: "Suspicious attachment",
            evidence_source: "Email gateway"
        }),
        eventRecord({
            event_id: "00000000-0000-4000-8000-000000000003",
            title: "Authentication",
            description: "Unusual login",
            evidence_source: "Sentinel",
            hidden_from_presentation: true
        })
    ];
}

test("Analyst search matches event fields", async () => {
    const h = harness();

    await open(h, snapshot(filterTestEvents(), 2, HASH_A));

    for (const query of [
        "authentication",
        "UNUSUAL LOGIN",
        "Sentinel"
    ]) {
        h.ui("search").value = query;

        await h.ui("search").fire("input");

        assert.equal(h.ui("list").children.length, 1);
        assert.ok(
            allText(h.ui("list")).includes("Authentication")
        );

        assert.equal(
            h.ui("filter-count").textContent,
            "Showing 1 of 2 events."
        );
    }

    assert.equal(h.requests.length, 1);
});

test("Analyst visibility filters do not modify events", async () => {
    const h = harness();

    await open(h, snapshot(filterTestEvents(), 2, HASH_A));

    h.ui("visibility-filter").value = "hidden";
    await h.ui("visibility-filter").fire("change");

    assert.equal(h.ui("list").children.length, 1);
    assert.ok(
        allText(h.ui("list")).includes("Authentication")
    );

    h.ui("visibility-filter").value = "visible";
    await h.ui("visibility-filter").fire("change");

    assert.equal(h.ui("list").children.length, 1);
    assert.ok(
        allText(h.ui("list")).includes("Phishing email")
    );

    assert.equal(h.requests.length, 1);
});

test("Analyst filters combine and clear without persistence", async () => {
    const h = harness();

    await open(h, snapshot(filterTestEvents(), 2, HASH_A));

    h.ui("search").value = "Sentinel";
    await h.ui("search").fire("input");

    h.ui("visibility-filter").value = "visible";
    await h.ui("visibility-filter").fire("change");

    assert.equal(h.ui("list").children.length, 0);

    await h.ui("filter-clear").fire("click");

    assert.equal(h.ui("search").value, "");
    assert.equal(h.ui("visibility-filter").value, "all");
    assert.equal(h.ui("list").children.length, 2);
    assert.equal(h.requests.length, 1);
});

test("Analyst search does not restrict Presenter events", async () => {
    const h = harness();

    const current = snapshot(
        filterTestEvents(), 2, HASH_A
    );

    await open(h, current);

    h.ui("search").value = "Sentinel";
    await h.ui("search").fire("input");

    h.queue(200, current);

    await h.ui("view-presenter").fire("click");

    assert.equal(
        h.ui("present-title").textContent,
        "Phishing email"
    );

    assert.equal(h.ui("filter-controls").hidden, true);
    assert.equal(h.ui("present-count").textContent, "Event 1 of 1");
});

test("Workspace reset clears Analyst filters", async () => {
    const h = harness();

    await open(h, snapshot(filterTestEvents(), 2, HASH_A));

    h.ui("search").value = "Sentinel";
    h.ui("visibility-filter").value = "hidden";

    h.controller.reset();

    assert.equal(h.ui("search").value, "");
    assert.equal(h.ui("visibility-filter").value, "all");
    assert.equal(h.ui("filter-count").textContent, "");
});

test("Analyst marker color saves immediately", async () => {
    const h = harness();
    const original = eventRecord();

    await open(h, snapshot([original], 1, HASH_A));

    const red = h.ui("list")
        .querySelectorAll("button")
        .find(button => button.title === "Red");

    assert.ok(red);

    h.queue(200, snapshot([
        eventRecord({
            revision: 2,
            presentation_color: "red"
        })
    ], 2, HASH_B));

    await red.fire("click");

    const request = h.requests[1];

    assert.equal(request.method, "PUT");
    assert.equal(request.payload.presentation_color, "red");
    assert.equal(request.payload.expected_version, HASH_A);
    assert.equal(request.payload.event_revision, "1");
    assert.equal(request.payload.time, original.timestamp.time);
    assert.equal(request.payload.timezone, original.timestamp.timezone);
    assert.equal(request.payload.title, original.title);

    assert.ok(
        allText(h.ui("list")).includes("Marker color: Red")
    );
});

test("Existing events display default gray color", async () => {
    const h = harness();

    await open(h, snapshot([eventRecord()], 1, HASH_A));

    assert.ok(
        allText(h.ui("list")).includes("Marker color: Gray")
    );

    assert.equal(h.requests.length, 1);
});

test("Presenter dot markers exclude hidden events", async () => {
    const h = harness();

    const events = [
        eventRecord({
            title: "First visible event",
            presentation_color: "blue"
        }),
        eventRecord({
            event_id: "00000000-0000-4000-8000-000000000003",
            title: "Hidden event",
            presentation_color: "red",
            hidden_from_presentation: true
        }),
        eventRecord({
            event_id: "00000000-0000-4000-8000-000000000004",
            title: "Second visible event",
            presentation_color: "green"
        })
    ];

    const current = snapshot(events, 3, HASH_A);

    await open(h, current);
    h.queue(200, current);

    await h.ui("view-presenter").fire("click");

    const markers = h.ui("present-track")
        .querySelectorAll("button");

    assert.equal(markers.length, 2);

    assert.ok(markers[0].title.includes("First visible event"));
    assert.ok(markers[1].title.includes("Second visible event"));

    await h.ui("present-next").fire("click");

    assert.equal(
        h.ui("present-title").textContent,
        "Second visible event"
    );

    assert.equal(
        h.ui("present-count").textContent,
        "Event 2 of 2"
    );

    assert.equal(h.ui("present-next").disabled, true);
});

test("Unexpected marker color rejects timeline response", async () => {
    const h = harness();

    await open(h, snapshot([
        eventRecord({
            presentation_color: "invalid-color"
        })
    ], 1, HASH_A));

    assert.equal(h.ui("list").children.length, 0);
    assert.equal(h.ui("submit").disabled, true);
});

test("Rejected color update requires timeline review", async () => {
    const h = harness();

    await open(h, snapshot([eventRecord()], 1, HASH_A));

    const blue = h.ui("list")
        .querySelectorAll("button")
        .find(button => button.title === "Blue");

    h.queue(409, {
        code: "timeline_conflict"
    });

    await blue.fire("click");

    assert.equal(h.controller.blocksNavigation(), true);

    assert.ok(
        allText(h.ui("list")).includes("Marker color: Gray")
    );
});

async function connectQuickInput(h) {
    await h.ui("open-quick").fire("click");

    assert.equal(h.channels.length, 1);

    const channel = h.channels[0];

    await channel.receive({ type: "hello" });

    assert.equal(
        channel.messages.at(-1).type,
        "ready"
    );

    return channel;
}

function quickEvent(overrides = {}) {
    return {
        date: "2026-11-30",
        time: "10:00:00",
        timezone: "UTC",
        title: "Quick Input event",
        description: "Synthetic investigation",
        evidence_source: "Sentinel",
        hidden_from_presentation: false,
        ...overrides
    };
}

test("Quick Input opens without session credentials", async () => {
    const h = harness();

    await open(h);
    const channel = await connectQuickInput(h);

    assert.equal(h.openedWindows.length, 1);

    const popup = h.openedWindows[0];

    assert.match(
        popup.url,
        /^\/quick-input#[a-f0-9]{32}$/
    );

    assert.ok(popup.features.includes("noopener"));
    assert.ok(popup.features.includes("noreferrer"));

    assert.equal(
        channel.name,
        "dfir-quick-" + popup.url.split("#")[1]
    );

    assert.equal(h.requests.length, 1);
    assert.equal(h.controller.blocksNavigation(), true);
});

test("Quick Input saves and updates Analyst timeline", async () => {
    const h = harness();

    await open(h);
    const channel = await connectQuickInput(h);

    h.queue(201, snapshot([
        eventRecord({ title: "Quick Input event" })
    ], 1, HASH_B));

    await channel.receive({
        type: "add",
        sequence: 1,
        event: quickEvent()
    });

    assert.equal(h.requests.length, 2);
    assert.equal(h.requests[1].method, "POST");

    assert.equal(
        h.requests[1].path,
        "/api/incidents/" + CASE_ID + "/events"
    );

    assert.equal(
        h.requests[1].payload.expected_version,
        HASH_A
    );

    assert.equal(
        channel.messages.at(-1).type,
        "saved"
    );

    assert.ok(
        allText(h.ui("list")).includes("Quick Input event")
    );
});

test("Quick Input duplicate sequence cannot save twice", async () => {
    const h = harness();

    await open(h);
    const channel = await connectQuickInput(h);

    h.queue(201, snapshot([eventRecord()], 1, HASH_B));

    const message = {
        type: "add",
        sequence: 1,
        event: quickEvent()
    };

    await channel.receive(message);
    await channel.receive(message);

    assert.equal(h.requests.length, 2);
});

test("Quick Input rejects invalid event messages", async () => {
    const h = harness();

    await open(h);
    const channel = await connectQuickInput(h);

    await channel.receive({
        type: "add",
        sequence: 1,
        event: quickEvent({
            title: "",
            hidden_from_presentation: "false"
        })
    });

    assert.equal(h.requests.length, 1);

    assert.equal(
        channel.messages.at(-1).type,
        "rejected"
    );
});

test("Quick Input invalid submission can be corrected", async () => {
    const h = harness();

    await open(h);
    const channel = await connectQuickInput(h);

    h.queue(400, {
        message: "Invalid source timestamp."
    });

    await channel.receive({
        type: "add",
        sequence: 1,
        event: quickEvent({ time: "25:00:00" })
    });

    assert.equal(
        channel.messages.at(-1).type,
        "rejected"
    );

    h.queue(201, snapshot([eventRecord()], 1, HASH_B));

    await channel.receive({
        type: "add",
        sequence: 2,
        event: quickEvent()
    });

    assert.equal(h.requests.length, 3);

    assert.equal(
        channel.messages.at(-1).type,
        "saved"
    );
});

test("Quick Input unconfirmed save blocks another submission", async () => {
    const h = harness();

    await open(h);
    const channel = await connectQuickInput(h);

    h.fail();

    await channel.receive({
        type: "add",
        sequence: 1,
        event: quickEvent()
    });

    assert.equal(
        channel.messages.at(-1).type,
        "uncertain"
    );

    await channel.receive({
        type: "add",
        sequence: 2,
        event: quickEvent()
    });

    assert.equal(h.requests.length, 2);
});

test("Quick Input cannot overwrite an unsaved Analyst draft", async () => {
    const h = harness();

    await open(h);
    const channel = await connectQuickInput(h);

    await enterEvent(h, "Unsaved Analyst draft");

    await channel.receive({
        type: "add",
        sequence: 1,
        event: quickEvent()
    });

    assert.equal(h.requests.length, 1);

    assert.equal(
        h.ui("title").value,
        "Unsaved Analyst draft"
    );

    assert.equal(
        channel.messages.at(-1).type,
        "rejected"
    );
});

test("Quick Input reset closes case communication", async () => {
    const h = harness();

    await open(h);
    const channel = await connectQuickInput(h);

    h.controller.reset();

    assert.equal(channel.closed, true);

    assert.equal(
        channel.messages.at(-1).type,
        "close"
    );

    await channel.receive({
        type: "add",
        sequence: 1,
        event: quickEvent()
    });

    assert.equal(h.requests.length, 1);
});

test("Quick Input reset ignores delayed save acknowledgement", async () => {
    const h = harness();

    await open(h);
    const channel = await connectQuickInput(h);

    const resolve = h.defer();

    const saving = channel.receive({
        type: "add",
        sequence: 1,
        event: quickEvent()
    });

    h.controller.reset();

    resolve(response(
        201,
        snapshot([eventRecord()], 1, HASH_B)
    ));

    await saving;

    assert.equal(channel.closed, true);

    assert.equal(
        channel.messages.at(-1).type,
        "close"
    );

    assert.equal(h.ui("list").children.length, 0);
});

test("Quick Input close restores investigation navigation", async () => {
    const h = harness();

    await open(h);
    const channel = await connectQuickInput(h);

    await channel.receive({ type: "closed" });

    assert.equal(channel.closed, true);
    assert.equal(h.controller.blocksNavigation(), false);
});

test("Quick Input heartbeat does not make authenticated requests", async () => {
    const h = harness();

    await open(h);
    const channel = await connectQuickInput(h);

    await channel.receive({ type: "heartbeat" });

    assert.equal(h.requests.length, 1);

    assert.equal(
        channel.messages.at(-1).type,
        "heartbeat"
    );
});

function syntheticAttackCatalog() {
    return {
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
            {
                id: "T1566",
                name: "Phishing",
                tactics: ["initial-access"],
                subtechnique: false
            },
            ...Array.from({ length: 498 }, (_, i) => ({
                id: "T" + String(2000 + i),
                name: "Synthetic technique " + i,
                tactics: ["execution"],
                subtechnique: false
            }))
        ]
    };
}

function powerShellClassification() {
    return {
        id: "T1059.001",
        name: "PowerShell",
        catalog_version: "20.1"
    };
}

test("ATT&CK selector loads the local catalog and submits IDs",
async () => {
    const h = harness();

    await open(h);
    await enterEvent(h);

    h.queue(200, syntheticAttackCatalog());

    const search = h.ui("attack-search");

    search.value = "PowerShell";

    await search.fire("focus");

    const results = h.ui("attack-results");

    assert.equal(results.children.length, 1);

    assert.match(
        results.children[0].textContent,
        /T1059\.001.*PowerShell/
    );

    assert.equal(
        h.requests.at(-1).path,
        "/api/attack/catalog"
    );

    assert.equal(h.requests.at(-1).method, "GET");

    await results.children[0].fire("click");

    assert.equal(h.ui("attack-list").children.length, 1);
    assert.equal(h.controller.blocksNavigation(), true);

    h.queue(201, snapshot([
        eventRecord({
            attack_techniques: [
                powerShellClassification()
            ]
        })
    ], 1, HASH_B));

    await h.ui("form").fire("submit");

    const request = h.requests.at(-1);

    assert.equal(request.method, "POST");

    assert.deepEqual(
        Array.from(request.payload.attack_technique_ids),
        ["T1059.001"]
    );

    assert.equal(
        request.payload.attack_techniques,
        undefined
    );

    assert.equal(h.ui("attack-list").children.length, 0);

    assert.match(
        allText(h.ui("list")),
        /T1059\.001.*PowerShell/
    );
});

test("ATT&CK malformed catalog cannot produce selections",
async () => {
    const h = harness();

    await open(h);

    h.queue(200, {
        schema_version: 1,
        domain: "enterprise-attack",
        version: "20.1",
        techniques: [
            {
                id: "invalid",
                name: "Invalid technique",
                tactics: ["execution"]
            }
        ]
    });

    const search = h.ui("attack-search");

    search.value = "invalid";

    await search.fire("focus");

    assert.equal(
        h.ui("attack-results").children.length,
        0
    );

    assert.equal(
        h.ui("attack-list").children.length,
        0
    );
});

test("ATT&CK classification filtering matches technique names",
async () => {
    const h = harness();

    await open(h, snapshot([
        eventRecord({
            title: "Classified synthetic event",
            attack_techniques: [
                powerShellClassification()
            ]
        }),
        eventRecord({
            event_id:
                "00000000-0000-4000-8000-000000000003",
            title: "Unclassified synthetic event"
        })
    ], 2));

    assert.equal(h.ui("list").children.length, 2);

    h.ui("attack-filter").value = "powershell";

    await h.ui("attack-filter").fire("input");

    assert.equal(h.ui("list").children.length, 1);

    assert.match(
        allText(h.ui("list")),
        /Classified synthetic event/
    );

    await h.ui("filter-clear").fire("click");

    assert.equal(h.ui("attack-filter").value, "");
    assert.equal(h.ui("list").children.length, 2);
});

test("Ordinary event editing omits unchanged ATT&CK assignments",
async () => {
    const h = harness();

    const original = eventRecord({
        attack_techniques: [
            powerShellClassification()
        ]
    });

    await open(h, snapshot([original], 1));

    const edit = h.ui("list")
        .querySelectorAll("button")
        .find(button =>
            button.textContent === "Edit Event"
        );

    assert.ok(edit);

    await edit.fire("click");

    assert.equal(h.ui("attack-list").children.length, 1);

    h.ui("title").value = "Updated synthetic event";
    await h.ui("title").fire("input");

    h.queue(200, snapshot([
        eventRecord({
            ...original,
            title: "Updated synthetic event",
            revision: 2
        })
    ], 2, HASH_B));

    await h.ui("form").fire("submit");

    const request = h.requests.at(-1);

    assert.equal(request.method, "PUT");

    assert.equal(
        Object.hasOwn(
            request.payload,
            "attack_technique_ids"
        ),
        false
    );
});

test("Removing all ATT&CK assignments submits an empty array",
async () => {
    const h = harness();

    await open(h, snapshot([
        eventRecord({
            attack_techniques: [
                powerShellClassification()
            ]
        })
    ], 1));

    const edit = h.ui("list")
        .querySelectorAll("button")
        .find(button =>
            button.textContent === "Edit Event"
        );

    assert.ok(edit);

    await edit.fire("click");

    await h.ui("attack-list")
        .children[0].fire("click");

    assert.equal(
        h.ui("attack-list").children.length,
        0
    );

    h.queue(200, snapshot([
        eventRecord({ revision: 2 })
    ], 2, HASH_B));

    await h.ui("form").fire("submit");

    const request = h.requests.at(-1);

    assert.equal(request.method, "PUT");

    assert.ok(
        Array.isArray(
            request.payload.attack_technique_ids
        )
    );

    assert.equal(
        request.payload.attack_technique_ids.length,
        0
    );
});


test("Rejected pinned window falls back on next click", async () => {
    let attempts = 0;

    const h = harness({
        pictureInPicture: {
            async requestWindow() {
                attempts++;
                throw new Error("Pinned window unavailable");
            }
        }
    });

    await open(h);

    await h.ui("open-quick").fire("click");
    await new Promise(resolve => setImmediate(resolve));

    assert.equal(attempts, 1);
    assert.equal(h.channels[0].closed, true);
    assert.equal(h.openedWindows.length, 0);

    await h.ui("open-quick").fire("click");

    assert.equal(attempts, 1);
    assert.equal(h.openedWindows.length, 1);

    const popup = h.openedWindows[0];

    assert.match(
        popup.url,
        /^\/quick-input#[a-f0-9]{32}$/
    );
    assert.match(popup.features, /noopener/);
    assert.match(popup.features, /noreferrer/);
});

test("Pinned window closes when Quick Input is closed", async () => {
    let closed = false;

    const head = new Element("head");
    head.prepend = function(node) {
        this.children.unshift(node);
    };

    const body = new Element("body");
    body.style = {};

    const pip = {
        document: {
            head,
            body,
            createElement(tag) {
                const node = new Element(tag);
                node.dataset = {};
                return node;
            },
            importNode(node) {
                return node;
            }
        },

        addEventListener() {},

        close() {
            closed = true;
        }
    };

    const h = harness({
        pictureInPicture: {
            async requestWindow() {
                return pip;
            }
        },

        async fetch(url, options) {
            assert.equal(url, "/quick-input");
            assert.equal(options.credentials, "omit");
            assert.equal(options.cache, "no-store");
            assert.equal(options.redirect, "error");

            return {
                ok: true,
                async text() {
                    return "<main></main>";
                }
            };
        },

        DOMParser: class {
            parseFromString() {
                return {
                    querySelector() {
                        return new Element("main");
                    }
                };
            }
        }
    });

    await open(h);

    await h.ui("open-quick").fire("click");
    await new Promise(resolve => setImmediate(resolve));

    assert.equal(h.openedWindows.length, 0);
    assert.equal(closed, false);

    const policy = head.children.find(
        node => node.tagName === "meta"
    );

    assert.ok(policy);
    assert.match(policy.content, /connect-src 'none'/);
    assert.match(policy.content, /form-action 'none'/);
    assert.match(
        policy.content,
        /script-src http:\/\/127\.0\.0\.1:12345/
    );

    const script = head.children.find(
        node => node.tagName === "script"
    );

    assert.ok(script);
    assert.equal(
        script.src,
        "http://127.0.0.1:12345/assets/quick-input.js"
    );
    assert.match(
        script.dataset.quickCapability,
        /^[a-f0-9]{32}$/
    );

    await h.channels[0].receive({ type: "hello" });
    await h.ui("close-quick").fire("click");

    assert.equal(closed, true);
    assert.equal(h.channels[0].closed, true);
});


function bufferedEvidence(overrides = {}) {
    return {
        name: "Evidence.txt",
        mediaType: "text/plain",
        lastModified: 0,
        bytes: new Uint8Array([0, 1, 127, 128, 255]).buffer,
        ...overrides
    };
}

test("Buffered evidence preserves exact attachment bytes", async () => {
    const h = harness();

    await open(h);
    const channel = await connectQuickInput(h);

    h.queue(201, snapshot([eventRecord()], 1, HASH_B));

    await channel.receive({
        type: "add",
        sequence: 1,
        event: quickEvent(),
        fileSnapshots: [bufferedEvidence()]
    });

    assert.equal(h.requests.length, 2);

    const request = h.requests[1];

    assert.equal(request.method, "POST");
    assert.ok(request.payload instanceof FormData);

    const file = request.payload.get("files");

    assert.equal(file.name, "Evidence.txt");
    assert.equal(file.type, "text/plain");

    assert.deepEqual(
        Array.from(new Uint8Array(await file.arrayBuffer())),
        [0, 1, 127, 128, 255]
    );

    assert.equal(
        channel.messages.at(-1).type,
        "saved"
    );
});

const invalidEvidenceTransports = [
    ["Null batch", { fileSnapshots: null }],
    ["Non-array batch", { fileSnapshots: {} }],
    ["Null attachment", { fileSnapshots: [null] }],
    ["Missing filename", {
        fileSnapshots: [bufferedEvidence({ name: "" })]
    }],
    ["Invalid byte type", {
        fileSnapshots: [bufferedEvidence({ bytes: "invalid" })]
    }],
    ["Invalid timestamp", {
        fileSnapshots: [bufferedEvidence({ lastModified: "invalid" })]
    }],
    ["Oversized filename", {
        fileSnapshots: [bufferedEvidence({ name: "a".repeat(1025) })]
    }],
    ["Oversized media type", {
        fileSnapshots: [bufferedEvidence({ mediaType: "a".repeat(256) })]
    }],
    ["Excessive attachment count", {
        fileSnapshots: Array.from(
            { length: 21 }, () => bufferedEvidence()
        )
    }],
    ["Mixed transport", {
        files: [new File(["Synthetic"], "Evidence.txt")],
        fileSnapshots: [bufferedEvidence()]
    }],
    ["Oversized attachment", {
        fileSnapshots: [
            bufferedEvidence({
                bytes: new ArrayBuffer(100 * 1024 * 1024 + 1)
            })
        ]
    }],
    ["Oversized batch", {
        fileSnapshots: Array.from(
            { length: 3 },
            () => bufferedEvidence({
                bytes: new ArrayBuffer(90 * 1024 * 1024)
            })
        )
    }]
];

for (const [name, transport] of invalidEvidenceTransports) {
    test("Buffered receiver rejects: " + name, async () => {
        const h = harness();

        await open(h);
        const channel = await connectQuickInput(h);

        await channel.receive({
            type: "add",
            sequence: 1,
            event: quickEvent(),
            ...transport
        });

        assert.equal(h.requests.length, 1);
        assert.equal(channel.messages.at(-1).type, "rejected");
    });
}