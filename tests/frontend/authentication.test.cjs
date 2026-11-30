"use strict";

const { test } = require("node:test");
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

// Synthetic credentials used exclusively for testing.
const launchToken = Buffer.alloc(32, 1)
    .toString("base64url");

const sessionToken = Buffer.alloc(32, 2)
    .toString("base64url");

const validFragment = "#launch_token=" + launchToken;

function createElement(text = "") {
    const classes = new Set();
    const listeners = new Map();

    return {
        textContent: text,
        children: [],

        append(...children) {
            this.children.push(...children);
        },

        replaceChildren(...children) {
            this.children = [...children];
        },
        value: "",
        hidden: true,
        disabled: false,
        checked: false,
        type: "password",

        addEventListener(name, callback) {
            if (!listeners.has(name)) {
                listeners.set(name, new Set());
            }

            listeners.get(name).add(callback);
        },

        async dispatch(name) {
            const event = {
                type: name,
                preventDefault() {}
            };

            const callbacks = Array.from(
                listeners.get(name) ?? []
            );

            await Promise.all(
                callbacks.map(callback => callback(event))
            );
        },

        classList: {
            add(value) {
                classes.add(value);
            },
            remove(value) {
                classes.delete(value);
            },
            contains(value) {
                return classes.has(value);
            }
        }
    };
}

function createResponse(status, body) {
    return {
        status,
        async json() {
            return body;
        }
    };
}

function successfulResponses() {
    return [
        createResponse(200, {
            session_token: sessionToken
        }),
        createResponse(200, {
            authenticated: true
        })
    ];
}

async function runFrontend(options = {}) {
    const applicationStatus = createElement(
        "Initializing application interface..."
    );

    const sessionStatus = createElement(
        "Not authenticated"
    );

    const workspaceStatus = createElement(
        "Workspace locked"
    );

    const notice = createElement();

    const profileElements = Object.fromEntries(
        [
            "profile-setup",
            "profile-form",
            "first-name",
            "last-name",
            "profile-pin",
            "confirm-pin",
            "show-pin",
            "profile-error",
            "profile-submit",
            "investigator-workspace",
            "investigator-name",
            "session-unlock",
            "unlock-form",
            "unlock-pin",
            "unlock-show-pin",
            "unlock-error",
            "unlock-submit",
            "settings-open",
            "settings-close",
            "investigator-settings",
            "settings-name-form",
            "settings-pin-form",
            "settings-first-name",
            "settings-last-name",
            "settings-current-pin",
            "settings-new-pin",
            "settings-confirm-pin",
            "settings-show-pin",
            "settings-name-submit",
            "settings-pin-submit",
            "settings-error",
            "settings-success",
            "incident-catalog",
            "incident-refresh",
            "incident-search",
            "incident-catalog-status",
            "incident-catalog-error",
            "incident-list",
            "incident-new",
            "incident-create-section",
            "incident-create-form",
            "incident-title",
            "incident-case-number",
            "incident-description",
            "incident-severity",
            "incident-create-error",
            "incident-create-success",
            "incident-create-duplicate",
            "incident-duplicate-message",
            "incident-duplicate-matches",
            "incident-duplicate-suggestion",
            "incident-confirm-duplicate",
            "incident-create-cancel",
            "incident-create-submit",
            "incident-workspace",
            "incident-workspace-back",
            "incident-workspace-status",
            "incident-workspace-error",
            "incident-workspace-content",
            "incident-workspace-title",
            "incident-workspace-summary",
            "incident-detail-case",
            "incident-detail-severity",
            "incident-detail-status",
            "incident-detail-disposition",
            "incident-detail-investigator",
            "incident-detail-revision",
            "incident-detail-created",
            "incident-detail-updated",
            "incident-detail-id",
            "incident-detail-description",
            "incident-edit-open",
            "incident-editor",
            "incident-edit-title",
            "incident-edit-case",
            "incident-edit-description",
            "incident-edit-severity",
            "incident-edit-status",
            "incident-edit-disposition",
            "incident-edit-save-status",
            "incident-edit-error",
            "incident-edit-duplicate",
            "incident-edit-duplicate-matches",
            "incident-edit-confirm",
            "incident-edit-retry",
            "incident-edit-reload",
            "incident-edit-done",
            "incident-edit-discard",
            "incident-recovery",
            "incident-recovery-back",
            "incident-recovery-refresh",
            "incident-recovery-id",
            "incident-recovery-status",
            "incident-recovery-error",
            "incident-recovery-content",
            "incident-recovery-current",
            "incident-recovery-list",
            "incident-restore-panel",
            "incident-restore-selection",
            "incident-restore-approval",
            "incident-restore-cancel",
            "incident-restore-submit"
        ].map(id => [id, createElement()])
    );

    profileElements["profile-submit"].disabled = true;

    const requests = [];
    const historyCalls = [];
    const storageAccesses = [];

    const responses = [
        ...(options.responses ?? [])
    ];

    const location = {
        hash: options.fragment ?? "",
        pathname: "/",
        search: ""
    };

    function forbiddenStorage(name) {
        return new Proxy({}, {
            get(target, property) {
                storageAccesses.push(
                    name + "." + String(property)
                );

                throw new Error(
                    "Browser storage access prohibited"
                );
            },
            set(target, property) {
                storageAccesses.push(
                    name + "." + String(property)
                );

                throw new Error(
                    "Browser storage write prohibited"
                );
            }
        });
    }

    const localStorage = forbiddenStorage("localStorage");
    const storageKey = "dfir-timeline.session-token";
    const sessionEntries = new Map(
        Object.entries(options.sessionEntries ?? {})
    );

    const sessionOperations = [];

    const sessionStorage = {
        getItem(key) {
            assert.equal(key, storageKey);

            sessionOperations.push({
                operation: "get",
                key
            });

            if (options.storageReadFailure) {
                throw new Error("Storage read failure");
            }

            return sessionEntries.get(key) ?? null;
        },

        setItem(key, value) {
            assert.equal(key, storageKey);

            sessionOperations.push({
                operation: "set",
                key,
                value
            });

            if (options.storageWriteFailure) {
                throw new Error("Storage write failure");
            }

            sessionEntries.set(key, String(value));
        },

        removeItem(key) {
            assert.equal(key, storageKey);

            sessionOperations.push({
                operation: "remove",
                key
            });

            if (options.storageRemovalFailure) {
                throw new Error("Storage removal failure");
            }

            sessionEntries.delete(key);
        }
    };

    const eventListeners = new Map();

    let monotonicTime = 0;

    const document = {
        visibilityState: "visible",

        createElement(tag) {
            return createElement();
        },

        addEventListener(name, callback, options) {
            if (!eventListeners.has(name)) {
                eventListeners.set(name, new Set());
            }

            eventListeners.get(name).add(callback);
        },

        removeEventListener(name, callback, options) {
            eventListeners.get(name)?.delete(callback);
        },

        getElementById(id) {
            if (
                id !== options.missingElement &&
                Object.hasOwn(profileElements, id)
            ) {
                return profileElements[id];
            }

            if (options.missingElement === id) {
                return null;
            }

            if (id === "application-status") {
                return applicationStatus;
            }

            if (id === "session-status") {
                return sessionStatus;
            }

            return null;
        },

        querySelector(selector) {
            if (options.missingElement === selector) {
                return null;
            }

            if (selector === ".notice h3") {
                return workspaceStatus;
            }

            if (selector === ".notice") {
                return notice;
            }

            return null;
        },

        get cookie() {
            storageAccesses.push("cookie.read");
            throw new Error("Cookie access prohibited");
        },

        set cookie(value) {
            storageAccesses.push("cookie.write");
            throw new Error("Cookie write prohibited");
        }
    };

    const scheduledTimers = new Map();
    let nextTimerId = 1;

    const window = {
        performance: {
            now() {
                return monotonicTime;
            }
        },

        setTimeout(callback, delay) {
            const id = nextTimerId++;

            scheduledTimers.set(id, {
                callback,
                delay
            });

            return id;
        },

        clearTimeout(id) {
            scheduledTimers.delete(id);
        },

        location,
        localStorage,
        sessionStorage,

        history: {
            replaceState(state, title, target) {
                historyCalls.push(target);

                if (options.historyFailure) {
                    throw new Error(
                        "Simulated history failure"
                    );
                }

                location.hash = "";
            }
        }
    };

    const context = vm.createContext({
        TextEncoder,
        document,
        window,
        localStorage,
        sessionStorage,

        AbortSignal: {
            timeout(milliseconds) {
                return {
                    timeoutMilliseconds: milliseconds
                };
            }
        },

        async fetch(url, requestOptions) {
            if (
                url === "/api/incidents" &&
                requestOptions.method === "GET" &&
                !options.testCatalogWorkflow
            ) {
                assert.equal(requestOptions.method, "GET");
                assert.equal(requestOptions.mode, "same-origin");
                assert.equal(requestOptions.credentials, "omit");
                assert.equal(requestOptions.cache, "no-store");
                assert.equal(requestOptions.redirect, "error");
                assert.equal(requestOptions.referrerPolicy, "no-referrer");
                assert.ok(requestOptions.headers.Authorization);

                return createResponse(200, {
                    incidents: []
                });
            }
            if (
                url === "/api/profile" &&
                !options.testProfileWorkflow
            ) {
                return createResponse(200, {
                    configured: true,
                    investigator: {
                        first_name: "John",
                        last_name: "Smith"
                    }
                });
            }

            requests.push({
                url,
                options: requestOptions,
                fragmentAtRequest: location.hash,
                workspaceAtRequest:
                    workspaceStatus.textContent
            });

            if (responses.length === 0) {
                throw new Error(
                    "Unexpected simulated HTTP request"
                );
            }

            const response = responses.shift();

            if (response instanceof Error) {
                throw response;
            }

            return response;
        }
    });

    const catalogSource = fs.readFileSync(
        path.join(
            __dirname,
            "../../internal/server/web/incidents.js"
        ),
        "utf8"
    );

    vm.runInContext(catalogSource, context, {
        filename: "incidents.js",
        timeout: 1000
    });

    vm.runInContext(source, context, {
        filename: path.resolve(
            __dirname,
            "../../internal/server/web/app.js"
        ),
        timeout: 1000
    });

    // Allow the mocked asynchronous authentication
    // workflow to finish before inspecting its state.
    await new Promise(resolve => setImmediate(resolve));

    assert.equal(
        storageAccesses.length,
        0,
        "Authentication accessed browser storage"
    );

    assert.equal(
        Object.prototype.hasOwnProperty.call(
            context,
            "sessionToken"
        ),
        false,
        "Session credential exposed globally"
    );

    assert.equal(
        Object.prototype.hasOwnProperty.call(
            window,
            "sessionToken"
        ),
        false,
        "Session credential exposed on window"
    );

    return {
        applicationStatus,
        sessionStatus,
        workspaceStatus,
        notice,
        requests,
        historyCalls,
        location,
        sessionOperations,
        get sessionEntries() {
            return Object.fromEntries(sessionEntries);
        },

        profileElements,

        async submitProfile(firstName, lastName, pin, confirmPIN) {
            profileElements["first-name"].value = firstName;
            profileElements["last-name"].value = lastName;
            profileElements["profile-pin"].value = pin;
            profileElements["confirm-pin"].value = confirmPIN;

            await profileElements["profile-form"]
                .dispatch("submit");
        },

        async submitUnlock(pin) {
            profileElements["unlock-pin"].value = pin;

            await profileElements["unlock-form"]
                .dispatch("submit");
        },

        async openSettings() {
            await profileElements["settings-open"]
                .dispatch("click");
        },

        async closeSettings() {
            await profileElements["settings-close"]
                .dispatch("click");
        },

        async submitSettingsName(firstName, lastName) {
            profileElements["settings-first-name"].value =
                firstName;

            profileElements["settings-last-name"].value =
                lastName;

            await profileElements["settings-name-form"]
                .dispatch("submit");
        },

        async submitSettingsPIN(currentPIN, newPIN, confirmPIN) {
            profileElements["settings-current-pin"].value =
                currentPIN;

            profileElements["settings-new-pin"].value =
                newPIN;

            profileElements["settings-confirm-pin"].value =
                confirmPIN;

            await profileElements["settings-pin-form"]
                .dispatch("submit");
        },

        queueResponse(response) {
            responses.push(response);
        },

        advanceTime(milliseconds) {
            assert.ok(milliseconds >= 0);

            monotonicTime += milliseconds;
        },

        setVisibility(state) {
            document.visibilityState = state;
        },

        registeredEvents() {
            return Array.from(eventListeners.entries())
                .filter(([, callbacks]) => callbacks.size > 0)
                .map(([name]) => name)
                .sort();
        },

        dispatchActivity(name, trusted = true) {
            const callbacks = Array.from(
                eventListeners.get(name) ?? []
            );

            return Promise.all(
                callbacks.map(callback => callback({
                    type: name,
                    isTrusted: trusted
                }))
            );
        },

        pendingTimers() {
            return Array.from(
                scheduledTimers.values(),
                timer => timer.delay
            );
        },

        runTimerByDelay(delay) {
            const matches = Array.from(
                scheduledTimers.entries()
            ).filter(([, timer]) =>
                timer.delay === delay
            );

            assert.equal(
                matches.length,
                1,
                "Expected one timer with delay " + delay
            );

            const [id, timer] = matches[0];

            scheduledTimers.delete(id);

            return Promise.resolve(timer.callback());
        },

        runNextTimer() {
            assert.equal(
                scheduledTimers.size,
                1,
                "Expected exactly one scheduled timer"
            );

            const [id, timer] =
                scheduledTimers.entries().next().value;

            scheduledTimers.delete(id);

            return Promise.resolve(timer.callback());
        }
    };
}

function assertLocked(result) {
    assert.equal(
        result.sessionStatus.textContent,
        "Not authenticated"
    );

    assert.equal(
        result.workspaceStatus.textContent,
        "Workspace locked"
    );

    assert.equal(
        result.sessionStatus.classList.contains(
            "authenticated"
        ),
        false
    );

    assert.equal(
        result.notice.classList.contains(
            "authenticated"
        ),
        false
    );
}

function assertUnlocked(result) {
    assert.equal(
        result.sessionStatus.textContent,
        "Authenticated"
    );

    assert.equal(
        result.workspaceStatus.textContent,
        "Workspace unlocked"
    );

    assert.equal(
        result.sessionStatus.classList.contains(
            "authenticated"
        ),
        true
    );

    assert.equal(
        result.notice.classList.contains(
            "authenticated"
        ),
        true
    );
}

test("Missing launch credential keeps workspace locked",
async () => {
    const result = await runFrontend();

    assertLocked(result);
    assert.equal(result.requests.length, 0);
    assert.equal(result.historyCalls.length, 0);
});

test("Unexpected fragment is removed and rejected",
async () => {
    const result = await runFrontend({
        fragment: "#unexpected"
    });

    assertLocked(result);
    assert.equal(result.location.hash, "");
    assert.equal(result.requests.length, 0);
    assert.deepEqual(result.historyCalls, ["/"]);
});

const malformedCredentials = [
    ["Empty credential", ""],
    ["Short credential", launchToken.slice(0, 42)],
    ["Long credential", launchToken + "A"],
    ["Padded credential", launchToken + "="],
    ["Invalid character", "!" + launchToken.slice(1)],
    ["Invalid trailing bits", launchToken.slice(0, 42) + "B"],
    ["Additional parameter", launchToken + "&other=1"],
    ["Duplicate fragment", launchToken + "#other"],
    ["Encoded character", "%41" + launchToken.slice(1)],
    ["Embedded whitespace", " " + launchToken.slice(1)]
];

for (const [name, token] of malformedCredentials) {
    test("Reject malformed credential: " + name,
    async () => {
        const result = await runFrontend({
            fragment: "#launch_token=" + token
        });

        assertLocked(result);
        assert.equal(result.requests.length, 0);
        assert.equal(result.location.hash, "");
    });
}

test("History replacement failure prevents credential exchange",
async () => {
    const result = await runFrontend({
        fragment: validFragment,
        historyFailure: true
    });

    assertLocked(result);
    assert.equal(result.requests.length, 0);
    assert.equal(result.historyCalls.length, 1);
});

test("Missing required DOM elements prevents authentication",
async () => {
    const elements = [
        "application-status",
        "session-status",
        ".notice h3",
        ".notice"
    ];

    for (const missingElement of elements) {
        const result = await runFrontend({
            fragment: validFragment,
            missingElement
        });

        assertLocked(result);
        assert.equal(result.requests.length, 0);
    }
});

for (const status of [400, 401, 403, 413, 415, 500]) {
    test("Exchange HTTP " + status + " keeps workspace locked",
    async () => {
        const result = await runFrontend({
            fragment: validFragment,
            responses: [
                createResponse(status, {})
            ]
        });

        assertLocked(result);
        assert.equal(result.requests.length, 1);
    });
}

const malformedResponses = [
    ["Null response", null],
    ["Missing credential", {}],
    ["Numeric credential", { session_token: 123 }],
    ["Invalid credential", { session_token: "invalid" }],
    ["Invalid trailing bits", {
        session_token: sessionToken.slice(0, 42) + "B"
    }]
];

for (const [name, body] of malformedResponses) {
    test("Reject malformed exchange response: " + name,
    async () => {
        const result = await runFrontend({
            fragment: validFragment,
            responses: [
                createResponse(200, body)
            ]
        });

        assertLocked(result);
        assert.equal(result.requests.length, 1);
    });
}

test("Invalid exchange JSON keeps workspace locked",
async () => {
    const result = await runFrontend({
        fragment: validFragment,
        responses: [{
            status: 200,
            async json() {
                throw new SyntaxError("Invalid JSON");
            }
        }]
    });

    assertLocked(result);
    assert.equal(result.requests.length, 1);
});

test("Unauthorized session verification keeps workspace locked",
async () => {
    const result = await runFrontend({
        fragment: validFragment,
        responses: [
            createResponse(200, {
                session_token: sessionToken
            }),
            createResponse(401, {})
        ]
    });

    assertLocked(result);
    assert.equal(result.requests.length, 2);
});

for (const body of [
    null,
    {},
    { authenticated: false },
    { authenticated: "true" },
    { authenticated: 1 }
]) {
    test("Reject invalid session status: " + JSON.stringify(body),
    async () => {
        const result = await runFrontend({
            fragment: validFragment,
            responses: [
                createResponse(200, {
                    session_token: sessionToken
                }),
                createResponse(200, body)
            ]
        });

        assertLocked(result);
        assert.equal(result.requests.length, 2);
    });
}

test("Network failure during exchange keeps workspace locked",
async () => {
    const result = await runFrontend({
        fragment: validFragment,
        responses: [
            new Error("Simulated network failure")
        ]
    });

    assertLocked(result);
    assert.equal(result.requests.length, 1);
});

test("Network failure during verification keeps workspace locked",
async () => {
    const result = await runFrontend({
        fragment: validFragment,
        responses: [
            createResponse(200, {
                session_token: sessionToken
            }),
            new Error("Simulated network failure")
        ]
    });

    assertLocked(result);
    assert.equal(result.requests.length, 2);
});

test("Successful authentication unlocks workspace",
async () => {
    const result = await runFrontend({
        fragment: validFragment,
        responses: successfulResponses()
    });

    assertUnlocked(result);
    assert.equal(result.requests.length, 2);
    assert.equal(result.location.hash, "");
    assert.deepEqual(result.historyCalls, ["/"]);

    for (const request of result.requests) {
        assert.equal(request.fragmentAtRequest, "");
        assert.equal(
            request.workspaceAtRequest,
            "Workspace locked"
        );
    }
});

test("Authentication requests enforce security options",
async () => {
    const result = await runFrontend({
        fragment: validFragment,
        responses: successfulResponses()
    });

    assertUnlocked(result);

    for (const request of result.requests) {
        assert.equal(request.options.mode, "same-origin");
        assert.equal(request.options.credentials, "omit");
        assert.equal(request.options.cache, "no-store");
        assert.equal(request.options.redirect, "error");

        assert.equal(
            request.options.referrerPolicy,
            "no-referrer"
        );

        assert.equal(
            request.options.signal.timeoutMilliseconds,
            10000
        );
    }
});

test("Credentials are delivered only to intended API endpoints",
async () => {
    const result = await runFrontend({
        fragment: validFragment,
        responses: successfulResponses()
    });

    const [exchange, verification] = result.requests;

    assert.equal(exchange.url, "/api/session/exchange");
    assert.equal(exchange.options.method, "POST");

    assert.equal(
        exchange.options.headers["Content-Type"],
        "application/json"
    );

    assert.equal(
        exchange.options.headers.Authorization,
        undefined
    );

    assert.deepEqual(
        JSON.parse(exchange.options.body),
        { launch_token: launchToken }
    );

    assert.equal(verification.url, "/api/session/status");
    assert.equal(verification.options.method, "GET");

    assert.equal(
        verification.options.headers.Authorization,
        "Bearer " + sessionToken
    );

    assert.equal(verification.options.body, undefined);

    assertUnlocked(result);
});

test("Credentials are not displayed in application interface",
async () => {
    const result = await runFrontend({
        fragment: validFragment,
        responses: successfulResponses()
    });

    const visibleText = [
        result.applicationStatus.textContent,
        result.sessionStatus.textContent,
        result.workspaceStatus.textContent
    ].join(" ");

    assert.equal(visibleText.includes(launchToken), false);
    assert.equal(visibleText.includes(sessionToken), false);
});

test("Refreshing without launch credential remains locked",
async () => {
    const first = await runFrontend({
        fragment: validFragment,
        responses: successfulResponses()
    });

    assertUnlocked(first);

    const refreshed = await runFrontend({
        fragment: first.location.hash
    });

    assertLocked(refreshed);
    assert.equal(refreshed.requests.length, 0);
});

const SESSION_KEY = "dfir-timeline.session-token";

test("Verified session credential is stored",
async () => {
    const result = await runFrontend({
        fragment: validFragment,
        responses: successfulResponses()
    });

    assertUnlocked(result);

    assert.deepEqual(result.sessionEntries, {
        [SESSION_KEY]: sessionToken
    });

    const writes = result.sessionOperations.filter(
        entry => entry.operation === "set"
    );

    assert.equal(writes.length, 1);
    assert.equal(writes[0].value, sessionToken);
    assert.notEqual(writes[0].value, launchToken);
});

test("Refresh restores a previously verified session",
async () => {
    const first = await runFrontend({
        fragment: validFragment,
        responses: successfulResponses()
    });

    assertUnlocked(first);

    const refreshed = await runFrontend({
        fragment: "",
        sessionEntries: first.sessionEntries,
        responses: [
            createResponse(200, {
                authenticated: true
            })
        ]
    });

    assertUnlocked(refreshed);

    assert.equal(refreshed.requests.length, 1);

    const request = refreshed.requests[0];

    assert.equal(request.url, "/api/session/status");
    assert.equal(request.options.method, "GET");

    assert.equal(
        request.options.headers.Authorization,
        "Bearer " + sessionToken
    );

    assert.equal(
        request.workspaceAtRequest,
        "Workspace locked"
    );

    assert.equal(
        refreshed.sessionEntries[SESSION_KEY],
        sessionToken
    );
});

test("Malformed stored credential is removed",
async () => {
    const result = await runFrontend({
        sessionEntries: {
            [SESSION_KEY]: "invalid"
        }
    });

    assertLocked(result);
    assert.equal(result.requests.length, 0);
    assert.deepEqual(result.sessionEntries, {});
});

test("Expired stored session is removed",
async () => {
    const result = await runFrontend({
        sessionEntries: {
            [SESSION_KEY]: sessionToken
        },
        responses: [
            createResponse(401, {})
        ]
    });

    assertLocked(result);
    assert.equal(result.requests.length, 1);
    assert.deepEqual(result.sessionEntries, {});
});

test("Invalid restored session response is rejected",
async () => {
    const result = await runFrontend({
        sessionEntries: {
            [SESSION_KEY]: sessionToken
        },
        responses: [
            createResponse(200, {
                authenticated: false
            })
        ]
    });

    assertLocked(result);
    assert.deepEqual(result.sessionEntries, {});
});

test("Unavailable backend prevents session recovery",
async () => {
    const result = await runFrontend({
        sessionEntries: {
            [SESSION_KEY]: sessionToken
        },
        responses: [
            new Error("Simulated backend unavailable")
        ]
    });

    assertLocked(result);
    assert.deepEqual(result.sessionEntries, {});
});

test("Storage read failure keeps workspace locked",
async () => {
    const result = await runFrontend({
        storageReadFailure: true,
        sessionEntries: {
            [SESSION_KEY]: sessionToken
        }
    });

    assertLocked(result);
    assert.equal(result.requests.length, 0);
});

test("Storage write failure permits verified memory-only session",
async () => {
    const result = await runFrontend({
        fragment: validFragment,
        storageWriteFailure: true,
        responses: successfulResponses()
    });

    assertUnlocked(result);
    assert.deepEqual(result.sessionEntries, {});

    assert.match(
        result.applicationStatus.textContent,
        /Session recovery is unavailable/
    );
});

test("Storage removal failure cannot unlock rejected session",
async () => {
    const result = await runFrontend({
        sessionEntries: {
            [SESSION_KEY]: sessionToken
        },
        storageRemovalFailure: true,
        responses: [
            createResponse(401, {})
        ]
    });

    assertLocked(result);

    assert.equal(
        result.sessionEntries[SESSION_KEY],
        sessionToken
    );

    assert.equal(result.requests.length, 1);
});

test("Unverified exchange credential is never stored",
async () => {
    const result = await runFrontend({
        fragment: validFragment,
        responses: [
            createResponse(200, {
                session_token: sessionToken
            }),
            createResponse(401, {})
        ]
    });

    assertLocked(result);
    assert.deepEqual(result.sessionEntries, {});

    assert.equal(
        result.sessionOperations.filter(
            entry => entry.operation === "set"
        ).length,
        0
    );
});

test("New launch discards previously stored credential",
async () => {
    const previousToken = Buffer.alloc(32, 3)
        .toString("base64url");

    const result = await runFrontend({
        fragment: validFragment,
        sessionEntries: {
            [SESSION_KEY]: previousToken
        },
        responses: successfulResponses()
    });

    assertUnlocked(result);

    assert.equal(
        result.sessionEntries[SESSION_KEY],
        sessionToken
    );

    assert.equal(
        result.sessionOperations[0].operation,
        "remove"
    );
});

test("Invalid launch fragment cannot fall back to stored session",
async () => {
    const result = await runFrontend({
        fragment: "#launch_token=invalid",
        sessionEntries: {
            [SESSION_KEY]: sessionToken
        }
    });

    assertLocked(result);
    assert.equal(result.requests.length, 0);
    assert.deepEqual(result.sessionEntries, {});
});

test("Successful authentication starts session monitoring",
async () => {
    const result = await runFrontend({
        fragment: validFragment,
        responses: successfulResponses()
    });

    assertUnlocked(result);
    assert.deepEqual(result.pendingTimers(), [30000]);
    assert.equal(result.requests.length, 2);
});

test("Failed authentication does not start monitoring",
async () => {
    const result = await runFrontend({
        fragment: validFragment,
        responses: [
            createResponse(401, {})
        ]
    });

    assertLocked(result);
    assert.deepEqual(result.pendingTimers(), []);
});

test("Restored session starts monitoring",
async () => {
    const result = await runFrontend({
        sessionEntries: {
            [SESSION_KEY]: sessionToken
        },
        responses: [
            createResponse(200, {
                authenticated: true
            })
        ]
    });

    assertUnlocked(result);
    assert.deepEqual(result.pendingTimers(), [30000]);
});

test("Passive monitoring continues while session is valid",
async () => {
    const result = await runFrontend({
        fragment: validFragment,
        responses: successfulResponses()
    });

    for (let check = 0; check < 10; check++) {
        result.queueResponse(
            createResponse(200, {
                authenticated: true
            })
        );

        await result.runNextTimer();

        assertUnlocked(result);

        assert.deepEqual(
            result.pendingTimers(),
            [30000]
        );
    }

    assert.equal(result.requests.length, 12);

    for (const request of result.requests.slice(2)) {
        assert.equal(
            request.url,
            "/api/session/status"
        );

        assert.equal(request.options.method, "GET");

        assert.equal(
            request.options.headers.Authorization,
            "Bearer " + sessionToken
        );

        assert.equal(request.options.mode, "same-origin");
        assert.equal(request.options.redirect, "error");
        assert.equal(request.options.cache, "no-store");
        assert.equal(request.options.credentials, "omit");
    }
});

test("Expired session locks workspace and stops monitoring",
async () => {
    const result = await runFrontend({
        fragment: validFragment,
        responses: successfulResponses()
    });

    result.queueResponse(
        createResponse(401, {})
    );

    await result.runNextTimer();

    assertLocked(result);
    assert.deepEqual(result.sessionEntries, {});
    assert.deepEqual(result.pendingTimers(), []);

    assert.match(
        result.applicationStatus.textContent,
        /Session expired or unavailable/
    );
});

test("Backend error locks authenticated workspace",
async () => {
    const result = await runFrontend({
        fragment: validFragment,
        responses: successfulResponses()
    });

    result.queueResponse(
        createResponse(500, {})
    );

    await result.runNextTimer();

    assertLocked(result);
    assert.deepEqual(result.sessionEntries, {});
    assert.deepEqual(result.pendingTimers(), []);
});

test("Monitoring network failure locks workspace",
async () => {
    const result = await runFrontend({
        fragment: validFragment,
        responses: successfulResponses()
    });

    result.queueResponse(
        new Error("Simulated backend connection failure")
    );

    await result.runNextTimer();

    assertLocked(result);
    assert.deepEqual(result.sessionEntries, {});
    assert.deepEqual(result.pendingTimers(), []);
});

test("Malformed monitoring response locks workspace",
async () => {
    const result = await runFrontend({
        fragment: validFragment,
        responses: successfulResponses()
    });

    result.queueResponse(
        createResponse(200, {
            authenticated: "true"
        })
    );

    await result.runNextTimer();

    assertLocked(result);
    assert.deepEqual(result.sessionEntries, {});
    assert.deepEqual(result.pendingTimers(), []);
});

test("Monitoring does not overlap pending verification requests",
async () => {
    const result = await runFrontend({
        fragment: validFragment,
        responses: successfulResponses()
    });

    let completeResponse;

    const pendingResponse = new Promise(resolve => {
        completeResponse = resolve;
    });

    result.queueResponse(pendingResponse);

    const pendingCheck = result.runNextTimer();

    assert.deepEqual(result.pendingTimers(), []);
    assert.equal(result.requests.length, 3);

    completeResponse(
        createResponse(200, {
            authenticated: true
        })
    );

    await pendingCheck;

    assertUnlocked(result);
    assert.deepEqual(result.pendingTimers(), [30000]);
    assert.equal(result.requests.length, 3);
});

test("Storage removal failure does not prevent expiration locking",
async () => {
    const result = await runFrontend({
        fragment: validFragment,
        storageRemovalFailure: true,
        responses: successfulResponses()
    });

    assertUnlocked(result);

    result.queueResponse(
        createResponse(401, {})
    );

    await result.runNextTimer();

    assertLocked(result);
    assert.deepEqual(result.pendingTimers(), []);

    // Browser storage cleanup failed, but the workspace
    // must remain locked after backend rejection.
    assert.equal(
        result.sessionEntries[SESSION_KEY],
        sessionToken
    );
});

test("Authentication registers investigator activity listeners",
async () => {
    const result = await runFrontend({
        fragment: validFragment,
        responses: successfulResponses()
    });

    assertUnlocked(result);

    assert.deepEqual(result.registeredEvents(), [
        "input",
        "keydown",
        "pointerdown",
        "wheel"
    ]);

    assert.equal(result.requests.length, 2);
});

test("Unauthenticated workspace has no activity listeners",
async () => {
    const result = await runFrontend();

    assertLocked(result);
    assert.deepEqual(result.registeredEvents(), []);

    await result.dispatchActivity("pointerdown");

    assert.equal(result.requests.length, 0);
});

test("Restored session registers activity listeners",
async () => {
    const result = await runFrontend({
        sessionEntries: {
            [SESSION_KEY]: sessionToken
        },
        responses: [
            createResponse(200, {
                authenticated: true
            })
        ]
    });

    assertUnlocked(result);
    assert.equal(result.registeredEvents().length, 4);
    assert.equal(result.requests.length, 1);
});

test("Trusted interaction sends authenticated activity notification",
async () => {
    const result = await runFrontend({
        fragment: validFragment,
        responses: successfulResponses()
    });

    result.queueResponse(createResponse(204, null));

    await result.dispatchActivity("pointerdown");

    assertUnlocked(result);
    assert.equal(result.requests.length, 3);

    const request = result.requests[2];

    assert.equal(request.url, "/api/session/activity");
    assert.equal(request.options.method, "POST");
    assert.equal(request.options.mode, "same-origin");
    assert.equal(request.options.credentials, "omit");
    assert.equal(request.options.cache, "no-store");
    assert.equal(request.options.redirect, "error");
    assert.equal(request.options.referrerPolicy, "no-referrer");

    assert.equal(
        request.options.headers.Authorization,
        "Bearer " + sessionToken
    );

    assert.equal(request.options.body, undefined);
});

test("Activity notifications enforce 60 second throttle",
async () => {
    const result = await runFrontend({
        fragment: validFragment,
        responses: successfulResponses()
    });

    result.queueResponse(createResponse(204, null));

    await result.dispatchActivity("pointerdown");

    assert.equal(result.requests.length, 3);

    result.advanceTime(59999);

    await result.dispatchActivity("keydown");
    await result.dispatchActivity("input");
    await result.dispatchActivity("wheel");

    assert.equal(result.requests.length, 3);

    result.advanceTime(1);
    result.queueResponse(createResponse(204, null));

    await result.dispatchActivity("keydown");

    assert.equal(result.requests.length, 4);
    assertUnlocked(result);
});

test("Synthetic interactions do not extend session",
async () => {
    const result = await runFrontend({
        fragment: validFragment,
        responses: successfulResponses()
    });

    for (const event of result.registeredEvents()) {
        await result.dispatchActivity(event, false);
    }

    assert.equal(result.requests.length, 2);
    assertUnlocked(result);
});

test("Hidden document interactions are ignored",
async () => {
    const result = await runFrontend({
        fragment: validFragment,
        responses: successfulResponses()
    });

    result.setVisibility("hidden");

    await result.dispatchActivity("pointerdown");

    assert.equal(result.requests.length, 2);

    result.setVisibility("visible");
    result.queueResponse(createResponse(204, null));

    await result.dispatchActivity("pointerdown");

    assert.equal(result.requests.length, 3);
    assertUnlocked(result);
});

test("Mouse movement does not extend session",
async () => {
    const result = await runFrontend({
        fragment: validFragment,
        responses: successfulResponses()
    });

    await result.dispatchActivity("mousemove");

    assert.equal(result.requests.length, 2);
});

test("Background monitoring never submits activity notifications",
async () => {
    const result = await runFrontend({
        fragment: validFragment,
        responses: successfulResponses()
    });

    for (let check = 0; check < 4; check++) {
        result.advanceTime(30000);

        result.queueResponse(
            createResponse(200, {
                authenticated: true
            })
        );

        await result.runNextTimer();
    }

    assert.equal(result.requests.length, 6);

    assert.equal(
        result.requests.filter(
            request => request.url === "/api/session/activity"
        ).length,
        0
    );

    assertUnlocked(result);
});

test("Pending activity notifications cannot overlap",
async () => {
    const result = await runFrontend({
        fragment: validFragment,
        responses: successfulResponses()
    });

    let completeResponse;

    result.queueResponse(
        new Promise(resolve => {
            completeResponse = resolve;
        })
    );

    const pending = result.dispatchActivity("pointerdown");

    result.advanceTime(60000);

    await result.dispatchActivity("keydown");

    assert.equal(result.requests.length, 3);

    completeResponse(createResponse(204, null));

    await pending;

    assertUnlocked(result);

    result.queueResponse(createResponse(204, null));

    await result.dispatchActivity("keydown");

    assert.equal(result.requests.length, 4);
});

test("Rejected activity locks workspace and removes listeners",
async () => {
    const result = await runFrontend({
        fragment: validFragment,
        responses: successfulResponses()
    });

    result.queueResponse(createResponse(401, null));

    await result.dispatchActivity("pointerdown");

    assertLocked(result);
    assert.deepEqual(result.registeredEvents(), []);
    assert.deepEqual(result.pendingTimers(), []);
    assert.deepEqual(result.sessionEntries, {});

    result.advanceTime(60000);

    await result.dispatchActivity("keydown");

    assert.equal(result.requests.length, 3);
});

test("Activity network failure locks workspace",
async () => {
    const result = await runFrontend({
        fragment: validFragment,
        responses: successfulResponses()
    });

    result.queueResponse(
        new Error("Simulated activity connection failure")
    );

    await result.dispatchActivity("pointerdown");

    assertLocked(result);
    assert.deepEqual(result.registeredEvents(), []);
    assert.deepEqual(result.pendingTimers(), []);
    assert.deepEqual(result.sessionEntries, {});
});

test("Passive expiration removes activity listeners",
async () => {
    const result = await runFrontend({
        fragment: validFragment,
        responses: successfulResponses()
    });

    result.queueResponse(createResponse(401, null));

    await result.runNextTimer();

    assertLocked(result);
    assert.deepEqual(result.registeredEvents(), []);

    await result.dispatchActivity("pointerdown");

    assert.equal(result.requests.length, 3);
});

test("Late activity response cannot unlock expired workspace",
async () => {
    const result = await runFrontend({
        fragment: validFragment,
        responses: successfulResponses()
    });

    let completeResponse;

    result.queueResponse(
        new Promise(resolve => {
            completeResponse = resolve;
        })
    );

    const pending = result.dispatchActivity("pointerdown");

    result.queueResponse(createResponse(401, null));

    await result.runNextTimer();

    assertLocked(result);

    completeResponse(createResponse(204, null));

    await pending;

    assertLocked(result);
    assert.deepEqual(result.registeredEvents(), []);
    assert.deepEqual(result.pendingTimers(), []);
    assert.deepEqual(result.sessionEntries, {});
});

function unconfiguredProfileResponse() {
    return createResponse(200, {
        configured: false
    });
}

function configuredProfileResponse(status = 200) {
    return createResponse(status, {
        configured: true,
        investigator: {
            first_name: "Jane",
            last_name: "Doe"
        }
    });
}

async function runProfileSetup() {
    return runFrontend({
        testProfileWorkflow: true,
        fragment: validFragment,
        responses: [
            ...successfulResponses(),
            unconfiguredProfileResponse()
        ]
    });
}

test("Unauthenticated profile interface remains hidden",
async () => {
    const result = await runFrontend({
        testProfileWorkflow: true
    });

    assertLocked(result);

    assert.equal(
        result.profileElements["profile-setup"].hidden,
        true
    );

    assert.equal(
        result.profileElements["investigator-workspace"].hidden,
        true
    );

    assert.equal(result.requests.length, 0);
});

test("First launch displays investigator profile setup",
async () => {
    const result = await runProfileSetup();

    assert.equal(
        result.sessionStatus.textContent,
        "Authenticated"
    );

    assert.equal(
        result.workspaceStatus.textContent,
        "Profile setup required"
    );

    assert.equal(
        result.profileElements["profile-setup"].hidden,
        false
    );

    assert.equal(
        result.profileElements["investigator-workspace"].hidden,
        true
    );

    assert.equal(
        result.profileElements["profile-submit"].disabled,
        false
    );

    assert.equal(result.requests.length, 3);
});

test("Configured profile loads investigator workspace",
async () => {
    const result = await runFrontend({
        testProfileWorkflow: true,
        fragment: validFragment,
        responses: [
            ...successfulResponses(),
            configuredProfileResponse()
        ]
    });

    assertUnlocked(result);

    assert.equal(
        result.profileElements["investigator-name"].textContent,
        "Jane Doe"
    );

    assert.equal(
        result.profileElements["profile-setup"].hidden,
        true
    );

    assert.equal(
        result.profileElements["investigator-workspace"].hidden,
        false
    );
});

test("Profile retrieval uses authenticated GET request",
async () => {
    const result = await runProfileSetup();

    const request = result.requests[2];

    assert.equal(request.url, "/api/profile");
    assert.equal(request.options.method, "GET");
    assert.equal(request.options.mode, "same-origin");
    assert.equal(request.options.credentials, "omit");
    assert.equal(request.options.cache, "no-store");
    assert.equal(request.options.redirect, "error");

    assert.equal(
        request.options.headers.Authorization,
        "Bearer " + sessionToken
    );

    assert.equal(request.options.body, undefined);
});

test("Valid profile submission opens investigator workspace",
async () => {
    const result = await runProfileSetup();

    result.queueResponse(
        configuredProfileResponse(201)
    );

    await result.submitProfile(
        "Jane",
        "Doe",
        "0042",
        "0042"
    );

    assertUnlocked(result);

    const request = result.requests[3];

    assert.equal(request.url, "/api/profile/setup");
    assert.equal(request.options.method, "POST");

    assert.deepEqual(
        JSON.parse(request.options.body),
        {
            first_name: "Jane",
            last_name: "Doe",
            pin: "0042",
            confirm_pin: "0042"
        }
    );

    assert.equal(
        request.options.headers.Authorization,
        "Bearer " + sessionToken
    );

    assert.equal(
        result.profileElements["profile-pin"].value,
        ""
    );

    assert.equal(
        result.profileElements["confirm-pin"].value,
        ""
    );

    assert.equal(
        result.profileElements["profile-setup"].hidden,
        true
    );

    assert.equal(
        result.profileElements["investigator-workspace"].hidden,
        false
    );

    assert.deepEqual(result.sessionEntries, {
        [SESSION_KEY]: sessionToken
    });
});

test("Missing investigator name prevents profile submission",
async () => {
    const result = await runProfileSetup();

    await result.submitProfile(
        "",
        "Doe",
        "1234",
        "1234"
    );

    assert.equal(result.requests.length, 3);

    assert.equal(
        result.profileElements["profile-error"].hidden,
        false
    );
});

test("Invalid PIN prevents profile submission",
async () => {
    const result = await runProfileSetup();

    await result.submitProfile(
        "Jane",
        "Doe",
        "123",
        "123"
    );

    assert.equal(result.requests.length, 3);

    assert.match(
        result.profileElements["profile-error"].textContent,
        /4 to 12 digits/
    );

    assert.equal(
        result.profileElements["profile-pin"].value,
        ""
    );
});

test("Mismatched PINs prevent profile submission",
async () => {
    const result = await runProfileSetup();

    await result.submitProfile(
        "Jane",
        "Doe",
        "1234",
        "5678"
    );

    assert.equal(result.requests.length, 3);

    assert.match(
        result.profileElements["profile-error"].textContent,
        /PINs do not match/
    );
});

test("PIN visibility control supports masking",
async () => {
    const result = await runProfileSetup();

    const checkbox =
        result.profileElements["show-pin"];

    checkbox.checked = true;

    await checkbox.dispatch("change");

    assert.equal(
        result.profileElements["profile-pin"].type,
        "text"
    );

    assert.equal(
        result.profileElements["confirm-pin"].type,
        "text"
    );

    checkbox.checked = false;

    await checkbox.dispatch("change");

    assert.equal(
        result.profileElements["profile-pin"].type,
        "password"
    );

    assert.equal(
        result.profileElements["confirm-pin"].type,
        "password"
    );
});

test("Profile storage failure keeps setup available",
async () => {
    const result = await runProfileSetup();

    result.queueResponse(createResponse(500, {}));

    await result.submitProfile(
        "Jane",
        "Doe",
        "1234",
        "1234"
    );

    assert.equal(
        result.profileElements["profile-setup"].hidden,
        false
    );

    assert.equal(
        result.profileElements["investigator-workspace"].hidden,
        true
    );

    assert.equal(
        result.profileElements["profile-submit"].disabled,
        false
    );

    assert.equal(
        result.profileElements["profile-error"].hidden,
        false
    );
});

test("Profile retrieval failure prevents workspace access",
async () => {
    const result = await runFrontend({
        testProfileWorkflow: true,
        fragment: validFragment,
        responses: [
            ...successfulResponses(),
            createResponse(500, {})
        ]
    });

    assertLocked(result);

    assert.equal(
        result.profileElements["investigator-workspace"].hidden,
        true
    );
});

test("Malformed investigator response prevents workspace access",
async () => {
    const result = await runFrontend({
        testProfileWorkflow: true,
        fragment: validFragment,
        responses: [
            ...successfulResponses(),
            createResponse(200, {
                configured: true,
                investigator: null
            })
        ]
    });

    assertLocked(result);

    assert.equal(
        result.profileElements["investigator-workspace"].hidden,
        true
    );
});

test("Duplicate profile setup reloads existing profile",
async () => {
    const result = await runProfileSetup();

    result.queueResponse(createResponse(409, {}));

    result.queueResponse(
        configuredProfileResponse()
    );

    await result.submitProfile(
        "Jane",
        "Doe",
        "1234",
        "1234"
    );

    assertUnlocked(result);
    assert.equal(result.requests.length, 5);
});

test("Expired session hides investigator profile",
async () => {
    const result = await runFrontend({
        testProfileWorkflow: true,
        fragment: validFragment,
        responses: [
            ...successfulResponses(),
            configuredProfileResponse()
        ]
    });

    result.queueResponse(createResponse(401, {}));

    await result.runNextTimer();

    assertLocked(result);

    assert.equal(
        result.profileElements["investigator-name"].textContent,
        ""
    );

    assert.equal(
        result.profileElements["investigator-workspace"].hidden,
        true
    );
});

test("Expired session clears unfinished profile setup",
async () => {
    const result = await runProfileSetup();

    result.profileElements["first-name"].value = "Jane";
    result.profileElements["last-name"].value = "Doe";
    result.profileElements["profile-pin"].value = "1234";
    result.profileElements["confirm-pin"].value = "1234";

    result.queueResponse(createResponse(401, {}));

    await result.runNextTimer();

    assertLocked(result);

    for (const id of [
        "first-name",
        "last-name",
        "profile-pin",
        "confirm-pin"
    ]) {
        assert.equal(
            result.profileElements[id].value,
            ""
        );
    }

    assert.equal(
        result.profileElements["profile-setup"].hidden,
        true
    );
});

test("Late profile response cannot unlock expired session",
async () => {
    const result = await runProfileSetup();

    let completeResponse;

    result.queueResponse(
        new Promise(resolve => {
            completeResponse = resolve;
        })
    );

    const pending = result.submitProfile(
        "Jane",
        "Doe",
        "1234",
        "1234"
    );

    result.queueResponse(createResponse(401, {}));

    await result.runNextTimer();

    assertLocked(result);

    completeResponse(
        configuredProfileResponse(201)
    );

    await pending;

    assertLocked(result);

    assert.equal(
        result.profileElements["investigator-workspace"].hidden,
        true
    );
});

test("Profile submission with expired credential locks workspace",
async () => {
    const result = await runProfileSetup();

    result.queueResponse(createResponse(401, {}));

    await result.submitProfile(
        "Jane",
        "Doe",
        "1234",
        "1234"
    );

    assertLocked(result);
    assert.deepEqual(result.sessionEntries, {});
    assert.deepEqual(result.pendingTimers(), []);
});

test("Pending profile submission prevents duplicate requests",
async () => {
    const result = await runProfileSetup();

    let completeResponse;

    result.queueResponse(
        new Promise(resolve => {
            completeResponse = resolve;
        })
    );

    const pending = result.submitProfile(
        "Jane",
        "Doe",
        "1234",
        "1234"
    );

    assert.equal(
        result.profileElements["profile-submit"].disabled,
        true
    );

    await result.submitProfile(
        "Jane",
        "Doe",
        "1234",
        "1234"
    );

    assert.equal(result.requests.length, 4);

    completeResponse(
        configuredProfileResponse(201)
    );

    await pending;

    assertUnlocked(result);
});

const recoveredSessionToken = Buffer.alloc(32, 7)
    .toString("base64url");

async function runExpiredWorkspace() {
    const result = await runFrontend({
        testProfileWorkflow: true,
        fragment: validFragment,
        responses: [
            ...successfulResponses(),
            configuredProfileResponse()
        ]
    });

    result.queueResponse(createResponse(401, {}));

    await result.runNextTimer();

    return result;
}

function queueSuccessfulRecovery(result) {
    result.queueResponse(
        createResponse(200, {
            session_token: recoveredSessionToken
        })
    );

    result.queueResponse(
        createResponse(200, {
            authenticated: true
        })
    );

    result.queueResponse(
        configuredProfileResponse()
    );
}

test("Session expiration displays PIN recovery form",
async () => {
    const result = await runExpiredWorkspace();

    assertLocked(result);

    assert.equal(
        result.profileElements["session-unlock"].hidden,
        false
    );

    assert.equal(
        result.profileElements["unlock-submit"].disabled,
        false
    );

    assert.equal(
        result.profileElements["investigator-workspace"].hidden,
        true
    );

    assert.deepEqual(result.sessionEntries, {});
    assert.deepEqual(result.pendingTimers(), []);
});

test("Unauthenticated launch does not display PIN recovery",
async () => {
    const result = await runFrontend();

    assertLocked(result);

    assert.equal(
        result.profileElements["session-unlock"].hidden,
        true
    );
});

test("Backend network failure does not display PIN recovery",
async () => {
    const result = await runFrontend({
        fragment: validFragment,
        responses: successfulResponses()
    });

    result.queueResponse(
        new Error("Synthetic backend failure")
    );

    await result.runNextTimer();

    assertLocked(result);

    assert.equal(
        result.profileElements["session-unlock"].hidden,
        true
    );
});

test("Backend HTTP 500 does not display PIN recovery",
async () => {
    const result = await runFrontend({
        fragment: validFragment,
        responses: successfulResponses()
    });

    result.queueResponse(createResponse(500, {}));

    await result.runNextTimer();

    assertLocked(result);

    assert.equal(
        result.profileElements["session-unlock"].hidden,
        true
    );
});

test("Invalid recovery PIN is rejected before transmission",
async () => {
    const result = await runExpiredWorkspace();

    const requestCount = result.requests.length;

    await result.submitUnlock("123");

    assert.equal(
        result.requests.length,
        requestCount
    );

    assert.match(
        result.profileElements["unlock-error"].textContent,
        /4 to 12 digits/
    );

    assert.equal(
        result.profileElements["unlock-pin"].value,
        ""
    );
});

test("Incorrect recovery PIN allows immediate retry",
async () => {
    const result = await runExpiredWorkspace();

    result.queueResponse(createResponse(401, {}));

    await result.submitUnlock("1111");

    assertLocked(result);

    assert.match(
        result.profileElements["unlock-error"].textContent,
        /PIN rejected/
    );

    assert.equal(
        result.profileElements["unlock-submit"].disabled,
        false
    );

    queueSuccessfulRecovery(result);

    await result.submitUnlock("0042");

    assertUnlocked(result);
});

test("Successful PIN recovery replaces session credential",
async () => {
    const result = await runExpiredWorkspace();

    queueSuccessfulRecovery(result);

    await result.submitUnlock("0042");

    assertUnlocked(result);

    assert.deepEqual(result.sessionEntries, {
        [SESSION_KEY]: recoveredSessionToken
    });

    assert.equal(
        result.profileElements["session-unlock"].hidden,
        true
    );

    assert.equal(
        result.profileElements["investigator-name"].textContent,
        "Jane Doe"
    );

    assert.deepEqual(
        result.pendingTimers(),
        [30000]
    );

    assert.equal(
        result.registeredEvents().length,
        4
    );
});

test("PIN recovery uses restricted HTTP request options",
async () => {
    const result = await runExpiredWorkspace();

    queueSuccessfulRecovery(result);

    await result.submitUnlock("0042");

    const request = result.requests.find(
        item => item.url === "/api/session/unlock"
    );

    assert.ok(request);

    assert.equal(request.options.method, "POST");
    assert.equal(request.options.mode, "same-origin");
    assert.equal(request.options.credentials, "omit");
    assert.equal(request.options.cache, "no-store");
    assert.equal(request.options.redirect, "error");
    assert.equal(
        request.options.referrerPolicy,
        "no-referrer"
    );

    assert.equal(
        request.options.headers.Authorization,
        undefined
    );

    assert.equal(
        request.options.headers["Content-Type"],
        "application/json"
    );

    assert.deepEqual(
        JSON.parse(request.options.body),
        { pin: "0042" }
    );

    assert.equal(
        result.profileElements["unlock-pin"].value,
        ""
    );
});

test("Recovered credential is verified before profile access",
async () => {
    const result = await runExpiredWorkspace();

    queueSuccessfulRecovery(result);

    await result.submitUnlock("0042");

    const requests = result.requests.slice(-3);

    assert.deepEqual(
        requests.map(request => request.url),
        [
            "/api/session/unlock",
            "/api/session/status",
            "/api/profile"
        ]
    );

    for (const request of requests.slice(1)) {
        assert.equal(
            request.options.headers.Authorization,
            "Bearer " + recoveredSessionToken
        );
    }
});

test("Malformed recovery credential remains locked",
async () => {
    const result = await runExpiredWorkspace();

    result.queueResponse(
        createResponse(200, {
            session_token: "invalid"
        })
    );

    await result.submitUnlock("0042");

    assertLocked(result);
    assert.deepEqual(result.sessionEntries, {});
    assert.deepEqual(result.pendingTimers(), []);
});

test("Unverified recovered credential is never stored",
async () => {
    const result = await runExpiredWorkspace();

    result.queueResponse(
        createResponse(200, {
            session_token: recoveredSessionToken
        })
    );

    result.queueResponse(createResponse(401, {}));

    await result.submitUnlock("0042");

    assertLocked(result);
    assert.deepEqual(result.sessionEntries, {});
});

test("Recovered session requires successful profile retrieval",
async () => {
    const result = await runExpiredWorkspace();

    result.queueResponse(
        createResponse(200, {
            session_token: recoveredSessionToken
        })
    );

    result.queueResponse(
        createResponse(200, {
            authenticated: true
        })
    );

    result.queueResponse(createResponse(500, {}));

    await result.submitUnlock("0042");

    assertLocked(result);
    assert.deepEqual(result.sessionEntries, {});

    assert.equal(
        result.profileElements["investigator-workspace"].hidden,
        true
    );
});

test("Recovery conflict requires application restart",
async () => {
    const result = await runExpiredWorkspace();

    result.queueResponse(createResponse(409, {}));

    await result.submitUnlock("0042");

    assertLocked(result);

    assert.equal(
        result.profileElements["session-unlock"].hidden,
        true
    );

    assert.match(
        result.applicationStatus.textContent,
        /Restart the application/
    );
});

test("Busy recovery permits immediate retry",
async () => {
    const result = await runExpiredWorkspace();

    result.queueResponse(createResponse(503, {}));

    await result.submitUnlock("0042");

    assertLocked(result);

    assert.equal(
        result.profileElements["unlock-submit"].disabled,
        false
    );

    queueSuccessfulRecovery(result);

    await result.submitUnlock("0042");

    assertUnlocked(result);
});

test("Network failure during recovery keeps workspace locked",
async () => {
    const result = await runExpiredWorkspace();

    result.queueResponse(
        new Error("Synthetic recovery network failure")
    );

    await result.submitUnlock("0042");

    assertLocked(result);

    assert.equal(
        result.profileElements["session-unlock"].hidden,
        true
    );

    assert.deepEqual(result.sessionEntries, {});
});

test("Concurrent PIN submissions cannot overlap",
async () => {
    const result = await runExpiredWorkspace();

    let completeResponse;

    result.queueResponse(
        new Promise(resolve => {
            completeResponse = resolve;
        })
    );

    const requestCount = result.requests.length;

    const pending = result.submitUnlock("0042");

    assert.equal(
        result.profileElements["unlock-submit"].disabled,
        true
    );

    await result.submitUnlock("0042");

    assert.equal(
        result.requests.length,
        requestCount + 1
    );

    completeResponse(createResponse(401, {}));

    await pending;

    assertLocked(result);

    assert.equal(
        result.profileElements["unlock-submit"].disabled,
        false
    );
});

test("Recovery PIN visibility can be toggled",
async () => {
    const result = await runExpiredWorkspace();

    const checkbox =
        result.profileElements["unlock-show-pin"];

    checkbox.checked = true;

    await checkbox.dispatch("change");

    assert.equal(
        result.profileElements["unlock-pin"].type,
        "text"
    );

    checkbox.checked = false;

    await checkbox.dispatch("change");

    assert.equal(
        result.profileElements["unlock-pin"].type,
        "password"
    );
});

test("Activity rejection displays recovery form",
async () => {
    const result = await runFrontend({
        fragment: validFragment,
        responses: successfulResponses()
    });

    result.queueResponse(createResponse(401, {}));

    await result.dispatchActivity("pointerdown");

    assertLocked(result);

    assert.equal(
        result.profileElements["session-unlock"].hidden,
        false
    );
});

test("Late activity rejection cannot invalidate recovered session",
async () => {
    const result = await runFrontend({
        testProfileWorkflow: true,
        fragment: validFragment,
        responses: [
            ...successfulResponses(),
            configuredProfileResponse()
        ]
    });

    let completeActivity;

    result.queueResponse(
        new Promise(resolve => {
            completeActivity = resolve;
        })
    );

    const pending = result.dispatchActivity("pointerdown");

    result.queueResponse(createResponse(401, {}));

    await result.runNextTimer();

    queueSuccessfulRecovery(result);

    await result.submitUnlock("0042");

    assertUnlocked(result);

    completeActivity(createResponse(401, {}));

    await pending;

    assertUnlocked(result);

    assert.equal(
        result.sessionEntries[SESSION_KEY],
        recoveredSessionToken
    );
});

async function runSettingsWorkspace() {
    const result = await runFrontend({
        testProfileWorkflow: true,
        fragment: validFragment,
        responses: [
            ...successfulResponses(),
            configuredProfileResponse()
        ]
    });

    await result.openSettings();

    return result;
}

function updatedInvestigatorResponse() {
    return createResponse(200, {
        configured: true,
        investigator: {
            first_name: "Alice",
            last_name: "Morgan"
        }
    });
}

function assertSettingsPINsCleared(result) {
    for (const id of [
        "settings-current-pin",
        "settings-new-pin",
        "settings-confirm-pin"
    ]) {
        assert.equal(
            result.profileElements[id].value,
            ""
        );

        assert.equal(
            result.profileElements[id].type,
            "password"
        );
    }

    assert.equal(
        result.profileElements["settings-show-pin"].checked,
        false
    );
}

test("Unauthenticated workspace cannot access settings",
async () => {
    const result = await runFrontend();

    await result.openSettings();

    assertLocked(result);

    assert.equal(
        result.profileElements["settings-open"].hidden,
        true
    );

    assert.equal(
        result.profileElements["investigator-settings"].hidden,
        true
    );
});

test("Incomplete profile setup cannot access settings",
async () => {
    const result = await runProfileSetup();

    await result.openSettings();

    assert.equal(
        result.profileElements["settings-open"].hidden,
        true
    );

    assert.equal(
        result.profileElements["investigator-settings"].hidden,
        true
    );
});

test("Authenticated investigator can access settings",
async () => {
    const result = await runSettingsWorkspace();

    assert.equal(
        result.profileElements["investigator-settings"].hidden,
        false
    );

    assert.equal(
        result.profileElements["investigator-workspace"].hidden,
        true
    );

    assert.equal(
        result.profileElements["settings-first-name"].value,
        "Jane"
    );

    assert.equal(
        result.profileElements["settings-last-name"].value,
        "Doe"
    );
});

test("Closing settings restores investigator workspace",
async () => {
    const result = await runSettingsWorkspace();

    await result.closeSettings();

    assertUnlocked(result);

    assert.equal(
        result.profileElements["investigator-settings"].hidden,
        true
    );

    assert.equal(
        result.profileElements["investigator-workspace"].hidden,
        false
    );

    assert.equal(
        result.profileElements["settings-open"].hidden,
        false
    );
});

test("Name update changes displayed investigator",
async () => {
    const result = await runSettingsWorkspace();

    result.queueResponse(
        updatedInvestigatorResponse()
    );

    await result.submitSettingsName(
        "Alice",
        "Morgan"
    );

    assert.equal(
        result.profileElements["investigator-name"].textContent,
        "Alice Morgan"
    );

    assert.equal(
        result.profileElements["settings-success"].hidden,
        false
    );

    await result.closeSettings();
    await result.openSettings();

    assert.equal(
        result.profileElements["settings-first-name"].value,
        "Alice"
    );

    assert.equal(
        result.profileElements["settings-last-name"].value,
        "Morgan"
    );
});

test("Name update uses authenticated PUT request",
async () => {
    const result = await runSettingsWorkspace();

    result.queueResponse(
        updatedInvestigatorResponse()
    );

    await result.submitSettingsName(
        " Alice ",
        " Morgan "
    );

    const request = result.requests.at(-1);

    assert.equal(request.url, "/api/profile/name");
    assert.equal(request.options.method, "PUT");
    assert.equal(request.options.mode, "same-origin");
    assert.equal(request.options.credentials, "omit");
    assert.equal(request.options.cache, "no-store");
    assert.equal(request.options.redirect, "error");

    assert.equal(
        request.options.referrerPolicy,
        "no-referrer"
    );

    assert.equal(
        request.options.headers.Authorization,
        "Bearer " + result.sessionEntries[SESSION_KEY]
    );

    assert.deepEqual(
        JSON.parse(request.options.body),
        {
            first_name: "Alice",
            last_name: "Morgan"
        }
    );
});

test("Missing name prevents settings transmission",
async () => {
    const result = await runSettingsWorkspace();

    const requestCount = result.requests.length;

    await result.submitSettingsName("", "Morgan");

    assert.equal(
        result.requests.length,
        requestCount
    );

    assert.equal(
        result.profileElements["settings-error"].hidden,
        false
    );
});

test("Rejected name update preserves existing investigator",
async () => {
    const result = await runSettingsWorkspace();

    result.queueResponse(createResponse(400, {}));

    await result.submitSettingsName("123", "Morgan");

    assert.equal(
        result.profileElements["investigator-name"].textContent,
        "Jane Doe"
    );

    assert.equal(
        result.profileElements["settings-error"].hidden,
        false
    );
});

test("Malformed name response does not modify investigator",
async () => {
    const result = await runSettingsWorkspace();

    result.queueResponse(
        createResponse(200, {
            configured: true,
            investigator: null
        })
    );

    await result.submitSettingsName("Alice", "Morgan");

    assert.equal(
        result.profileElements["investigator-name"].textContent,
        "Jane Doe"
    );

    assert.equal(
        result.profileElements["settings-error"].hidden,
        false
    );
});

test("Successful PIN change preserves authenticated session",
async () => {
    const result = await runSettingsWorkspace();

    const originalToken =
        result.sessionEntries[SESSION_KEY];

    result.queueResponse(createResponse(204, null));

    await result.submitSettingsPIN(
        "0042",
        "0099",
        "0099"
    );

    assertUnlocked(result);

    assert.equal(
        result.sessionEntries[SESSION_KEY],
        originalToken
    );

    assert.equal(
        result.profileElements["settings-success"].hidden,
        false
    );

    assertSettingsPINsCleared(result);
});

test("PIN change uses authenticated restricted PUT request",
async () => {
    const result = await runSettingsWorkspace();

    result.queueResponse(createResponse(204, null));

    await result.submitSettingsPIN(
        "0042",
        "0099",
        "0099"
    );

    const request = result.requests.at(-1);

    assert.equal(request.url, "/api/profile/pin");
    assert.equal(request.options.method, "PUT");
    assert.equal(request.options.mode, "same-origin");
    assert.equal(request.options.credentials, "omit");
    assert.equal(request.options.cache, "no-store");
    assert.equal(request.options.redirect, "error");

    assert.equal(
        request.options.referrerPolicy,
        "no-referrer"
    );

    assert.equal(
        request.options.headers.Authorization,
        "Bearer " + result.sessionEntries[SESSION_KEY]
    );

    assert.deepEqual(
        JSON.parse(request.options.body),
        {
            current_pin: "0042",
            new_pin: "0099",
            confirm_pin: "0099"
        }
    );

    assertSettingsPINsCleared(result);
});

test("Invalid PIN format prevents settings transmission",
async () => {
    const result = await runSettingsWorkspace();

    const requestCount = result.requests.length;

    await result.submitSettingsPIN(
        "0042",
        "123",
        "123"
    );

    assert.equal(
        result.requests.length,
        requestCount
    );

    assert.equal(
        result.profileElements["settings-error"].hidden,
        false
    );

    assertSettingsPINsCleared(result);
});

test("Mismatched new PINs prevent settings transmission",
async () => {
    const result = await runSettingsWorkspace();

    const requestCount = result.requests.length;

    await result.submitSettingsPIN(
        "0042",
        "0099",
        "1234"
    );

    assert.equal(
        result.requests.length,
        requestCount
    );

    assert.match(
        result.profileElements["settings-error"].textContent,
        /do not match/
    );

    assertSettingsPINsCleared(result);
});

test("Incorrect current PIN allows immediate retry",
async () => {
    const result = await runSettingsWorkspace();

    result.queueResponse(createResponse(403, {}));

    await result.submitSettingsPIN(
        "1111",
        "0099",
        "0099"
    );

    assertUnlocked(result);

    assert.equal(
        result.profileElements["settings-pin-submit"].disabled,
        false
    );

    assertSettingsPINsCleared(result);

    result.queueResponse(createResponse(204, null));

    await result.submitSettingsPIN(
        "0042",
        "0099",
        "0099"
    );

    assert.equal(
        result.profileElements["settings-success"].hidden,
        false
    );
});

test("Settings PIN visibility controls all PIN fields",
async () => {
    const result = await runSettingsWorkspace();

    const checkbox =
        result.profileElements["settings-show-pin"];

    checkbox.checked = true;

    await checkbox.dispatch("change");

    for (const id of [
        "settings-current-pin",
        "settings-new-pin",
        "settings-confirm-pin"
    ]) {
        assert.equal(
            result.profileElements[id].type,
            "text"
        );
    }

    checkbox.checked = false;

    await checkbox.dispatch("change");

    assertSettingsPINsCleared(result);
});

test("Closing settings clears unfinished PIN changes",
async () => {
    const result = await runSettingsWorkspace();

    result.profileElements["settings-current-pin"].value =
        "0042";

    result.profileElements["settings-new-pin"].value =
        "0099";

    result.profileElements["settings-confirm-pin"].value =
        "0099";

    await result.closeSettings();

    assertSettingsPINsCleared(result);
});

test("Session expiration removes settings and investigator data",
async () => {
    const result = await runSettingsWorkspace();

    result.profileElements["settings-current-pin"].value =
        "0042";

    result.profileElements["settings-new-pin"].value =
        "0099";

    result.queueResponse(createResponse(401, {}));

    await result.runNextTimer();

    assertLocked(result);

    assert.equal(
        result.profileElements["investigator-settings"].hidden,
        true
    );

    assert.equal(
        result.profileElements["settings-open"].hidden,
        true
    );

    assert.equal(
        result.profileElements["settings-first-name"].value,
        ""
    );

    assert.equal(
        result.profileElements["settings-last-name"].value,
        ""
    );

    assert.equal(
        result.profileElements["investigator-name"].textContent,
        ""
    );

    assertSettingsPINsCleared(result);

    assert.equal(
        result.profileElements["session-unlock"].hidden,
        false
    );
});

test("Expired name update opens PIN recovery",
async () => {
    const result = await runSettingsWorkspace();

    result.queueResponse(createResponse(401, {}));

    await result.submitSettingsName(
        "Alice",
        "Morgan"
    );

    assertLocked(result);

    assert.equal(
        result.profileElements["session-unlock"].hidden,
        false
    );
});

test("Expired PIN update opens PIN recovery",
async () => {
    const result = await runSettingsWorkspace();

    result.queueResponse(createResponse(401, {}));

    await result.submitSettingsPIN(
        "0042",
        "0099",
        "0099"
    );

    assertLocked(result);

    assertSettingsPINsCleared(result);

    assert.equal(
        result.profileElements["session-unlock"].hidden,
        false
    );
});

test("Settings network failure does not report success",
async () => {
    const result = await runSettingsWorkspace();

    result.queueResponse(
        new Error("Synthetic settings network failure")
    );

    await result.submitSettingsPIN(
        "0042",
        "0099",
        "0099"
    );

    assert.equal(
        result.profileElements["settings-success"].hidden,
        true
    );

    assert.equal(
        result.profileElements["settings-error"].hidden,
        false
    );

    assertSettingsPINsCleared(result);
});

test("Pending settings operation prevents overlapping requests",
async () => {
    const result = await runSettingsWorkspace();

    let completeResponse;

    result.queueResponse(
        new Promise(resolve => {
            completeResponse = resolve;
        })
    );

    const requestCount = result.requests.length;

    const pending = result.submitSettingsName(
        "Alice",
        "Morgan"
    );

    assert.equal(
        result.profileElements["settings-name-submit"].disabled,
        true
    );

    assert.equal(
        result.profileElements["settings-pin-submit"].disabled,
        true
    );

    await result.submitSettingsPIN(
        "0042",
        "0099",
        "0099"
    );

    await result.closeSettings();

    assert.equal(
        result.requests.length,
        requestCount + 1
    );

    assert.equal(
        result.profileElements["investigator-settings"].hidden,
        false
    );

    completeResponse(updatedInvestigatorResponse());

    await pending;

    assert.equal(
        result.profileElements["settings-name-submit"].disabled,
        false
    );
});

test("Late name update cannot restore expired investigator",
async () => {
    const result = await runSettingsWorkspace();

    let completeResponse;

    result.queueResponse(
        new Promise(resolve => {
            completeResponse = resolve;
        })
    );

    const pending = result.submitSettingsName(
        "Alice",
        "Morgan"
    );

    result.queueResponse(createResponse(401, {}));

    await result.runNextTimer();

    completeResponse(updatedInvestigatorResponse());

    await pending;

    assertLocked(result);

    assert.equal(
        result.profileElements["investigator-name"].textContent,
        ""
    );

    assert.equal(
        result.profileElements["investigator-settings"].hidden,
        true
    );
});

test("Late PIN response cannot modify recovered session",
async () => {
    const result = await runSettingsWorkspace();

    let completeResponse;

    result.queueResponse(
        new Promise(resolve => {
            completeResponse = resolve;
        })
    );

    const pending = result.submitSettingsPIN(
        "0042",
        "0099",
        "0099"
    );

    result.queueResponse(createResponse(401, {}));

    await result.runNextTimer();

    queueSuccessfulRecovery(result);

    await result.submitUnlock("0099");

    assertUnlocked(result);

    await result.openSettings();

    completeResponse(createResponse(204, null));

    await pending;

    assertUnlocked(result);

    assert.equal(
        result.profileElements["settings-success"].hidden,
        true
    );

    assert.equal(
        result.sessionEntries[SESSION_KEY],
        recoveredSessionToken
    );
});

function syntheticCatalogEntry(overrides = {}) {
    return {
        incident_id: "00000000-0000-4000-8000-000000000001",
        state: "available",
        title: "Synthetic PowerShell Investigation",
        case_number: "TEST-001",
        severity: "high",
        status: "in_progress",
        revision: 9007199254740992,
        revision_exact: "9007199254740993",
        ...overrides
    };
}

async function runCatalogFrontend(entries) {
    return runFrontend({
        fragment: validFragment,
        testCatalogWorkflow: true,
        responses: [
            ...successfulResponses(),
            createResponse(200, {
                incidents: entries
            })
        ]
    });
}

test("Catalog loads after authentication", async () => {
    const result = await runCatalogFrontend([
        syntheticCatalogEntry()
    ]);

    assertUnlocked(result);

    const ui = result.profileElements;

    assert.equal(ui["incident-catalog"].hidden, false);
    assert.equal(ui["incident-list"].children.length, 1);
    assert.equal(ui["incident-refresh"].disabled, false);
    assert.equal(ui["incident-search"].disabled, false);

    const request = result.requests.find(
        entry => entry.url === "/api/incidents"
    );

    assert.ok(request);
    assert.equal(request.options.method, "GET");
    assert.equal(
        request.options.headers.Authorization,
        "Bearer " + sessionToken
    );

    assert.equal(request.options.mode, "same-origin");
    assert.equal(request.options.credentials, "omit");
    assert.equal(request.options.cache, "no-store");
    assert.equal(request.options.redirect, "error");
    assert.equal(request.options.referrerPolicy, "no-referrer");
});

test("Catalog displays exact revision strings", async () => {
    const result = await runCatalogFrontend([
        syntheticCatalogEntry()
    ]);

    const item =
        result.profileElements["incident-list"].children[0];

    assert.match(
        item.children[1].textContent,
        /Revision 9007199254740993/
    );
});

test("Catalog displays investigator content as text", async () => {
    const title = '<img src=x onerror="alert(1)">';

    const result = await runCatalogFrontend([
        syntheticCatalogEntry({ title })
    ]);

    const item =
        result.profileElements["incident-list"].children[0];

    assert.equal(item.children[0].textContent, title);
    assert.equal(item.children[0].children.length, 0);
});

test("Catalog displays empty workspace", async () => {
    const result = await runCatalogFrontend([]);

    const ui = result.profileElements;

    assert.equal(ui["incident-list"].children.length, 0);

    assert.equal(
        ui["incident-catalog-status"].textContent,
        "No investigations found."
    );
});

test("Catalog supports case-insensitive searching", async () => {
    const result = await runCatalogFrontend([
        syntheticCatalogEntry(),
        syntheticCatalogEntry({
            incident_id:
                "00000000-0000-4000-8000-000000000002",
            title: "Account Takeover Investigation",
            case_number: "TEST-002"
        })
    ]);

    const ui = result.profileElements;

    ui["incident-search"].value = "POWERSHELL";
    await ui["incident-search"].dispatch("input");

    assert.equal(ui["incident-list"].children.length, 1);

    assert.equal(
        ui["incident-list"].children[0].children[0].textContent,
        "Synthetic PowerShell Investigation"
    );

    ui["incident-search"].value = "TEST-002";
    await ui["incident-search"].dispatch("input");

    assert.equal(ui["incident-list"].children.length, 1);

    assert.equal(
        ui["incident-list"].children[0].children[0].textContent,
        "Account Takeover Investigation"
    );
});

test("Catalog reports unmatched searches", async () => {
    const result = await runCatalogFrontend([
        syntheticCatalogEntry()
    ]);

    const ui = result.profileElements;

    ui["incident-search"].value = "nonexistent";
    await ui["incident-search"].dispatch("input");

    assert.equal(ui["incident-list"].children.length, 0);

    assert.equal(
        ui["incident-catalog-status"].textContent,
        "No investigations match your search."
    );
});

test("Catalog identifies recovery and identity conflicts", async () => {
    const result = await runCatalogFrontend([
        {
            incident_id:
                "00000000-0000-4000-8000-000000000001",
            state: "recovery_required"
        },
        {
            incident_id:
                "00000000-0000-4000-8000-000000000002",
            state: "identity_conflict"
        }
    ]);

    const items =
        result.profileElements["incident-list"].children;

    assert.equal(items.length, 2);

    assert.equal(
        items[0].children[0].textContent,
        "Investigation requires recovery"
    );

    assert.equal(
        items[1].children[0].textContent,
        "Investigation identity conflict"
    );

    for (const item of items) {
        assert.equal(
            item.classList.contains("incident-entry-warning"),
            true
        );
    }
});

test("Catalog rejects malformed revision metadata", async () => {
    const result = await runCatalogFrontend([
        syntheticCatalogEntry({
            revision_exact: 9007199254740992
        })
    ]);

    const ui = result.profileElements;

    assert.equal(ui["incident-list"].children.length, 0);
    assert.equal(ui["incident-catalog-error"].hidden, false);
    assert.equal(ui["incident-search"].disabled, true);
});

test("Catalog rejects duplicate incident identifiers", async () => {
    const result = await runCatalogFrontend([
        syntheticCatalogEntry(),
        syntheticCatalogEntry()
    ]);

    const ui = result.profileElements;

    assert.equal(ui["incident-list"].children.length, 0);
    assert.equal(ui["incident-catalog-error"].hidden, false);
});

test("Catalog reports unavailable storage", async () => {
    const result = await runFrontend({
        fragment: validFragment,
        testCatalogWorkflow: true,
        responses: [
            ...successfulResponses(),
            createResponse(503, {
                code: "storage_unavailable"
            })
        ]
    });

    const ui = result.profileElements;

    assertUnlocked(result);
    assert.equal(ui["incident-list"].children.length, 0);
    assert.equal(ui["incident-catalog-error"].hidden, false);
    assert.equal(ui["incident-refresh"].disabled, false);

    assert.match(
        ui["incident-catalog-error"].textContent,
        /storage is unavailable/
    );
});

test("Catalog refresh retrieves updated investigations", async () => {
    const result = await runCatalogFrontend([]);

    const ui = result.profileElements;

    result.queueResponse(createResponse(200, {
        incidents: [syntheticCatalogEntry()]
    }));

    await ui["incident-refresh"].dispatch("click");

    assert.equal(ui["incident-list"].children.length, 1);

    const requests = result.requests.filter(
        entry => entry.url === "/api/incidents"
    );

    assert.equal(requests.length, 2);
});

test("Catalog is cleared when session expires", async () => {
    const result = await runCatalogFrontend([
        syntheticCatalogEntry()
    ]);

    const ui = result.profileElements;

    ui["incident-search"].value = "Sensitive investigation";

    result.queueResponse(createResponse(401, {}));

    await result.runNextTimer();

    assertLocked(result);

    assert.equal(ui["incident-catalog"].hidden, true);
    assert.equal(ui["incident-list"].children.length, 0);
    assert.equal(ui["incident-search"].value, "");
    assert.equal(ui["incident-catalog-status"].textContent, "");
    assert.equal(ui["incident-catalog-error"].textContent, "");
});

test("Catalog ignores delayed responses after session expiration",
async () => {
    const result = await runCatalogFrontend([]);

    const ui = result.profileElements;

    let resolveCatalog;

    const delayedResponse = new Promise(resolve => {
        resolveCatalog = resolve;
    });

    result.queueResponse(delayedResponse);

    const pendingRefresh =
        ui["incident-refresh"].dispatch("click");

    result.queueResponse(createResponse(401, {}));

    await result.runNextTimer();

    assertLocked(result);

    resolveCatalog(createResponse(200, {
        incidents: [syntheticCatalogEntry()]
    }));

    await pendingRefresh;

    assert.equal(ui["incident-catalog"].hidden, true);
    assert.equal(ui["incident-list"].children.length, 0);
    assert.equal(ui["incident-search"].disabled, true);
});

test("Catalog does not load before authentication", async () => {
    const result = await runFrontend({
        testCatalogWorkflow: true
    });

    assertLocked(result);

    assert.equal(
        result.profileElements["incident-catalog"].hidden,
        true
    );

    assert.equal(
        result.requests.some(
            entry => entry.url === "/api/incidents"
        ),
        false
    );
});

async function runCreationFrontend() {
    const result = await runCatalogFrontend([]);
    const ui = result.profileElements;

    await ui["incident-new"].dispatch("click");

    return result;
}

async function populateCreationForm(result, title = "Synthetic Investigation") {
    const ui = result.profileElements;

    ui["incident-title"].value = title;
    ui["incident-case-number"].value = "TEST-001";
    ui["incident-description"].value = "Synthetic DFIR test";
    ui["incident-severity"].value = "high";

    await ui["incident-title"].dispatch("input");
}

function creationRequests(result) {
    return result.requests.filter(request =>
        request.url === "/api/incidents" &&
        request.options.method === "POST"
    );
}

function syntheticCreatedResponse() {
    return createResponse(201, {
        record: {
            incident_id:
                "00000000-0000-4000-8000-000000000001",
            revision: 1,
            metadata: {
                title: "Synthetic Investigation"
            }
        },
        revision_exact: "1",
        version_token: "a".repeat(64)
    });
}

function syntheticDuplicateResponse(fingerprint = "b".repeat(64)) {
    return createResponse(409, {
        code: "duplicate_incident",
        conflict_fingerprint: fingerprint,
        suggested_title: "Synthetic Investigation - 2026-11-29",
        matches: [
            {
                incident_id:
                    "00000000-0000-4000-8000-000000000002",
                title: "Synthetic Investigation",
                case_number: "TEST-001",
                title_matches: true,
                case_number_matches: true
            }
        ]
    });
}

test("Creation opens with safe defaults", async () => {
    const result = await runCreationFrontend();
    const ui = result.profileElements;

    assert.equal(ui["incident-create-section"].hidden, false);
    assert.equal(ui["incident-title"].value, "");
    assert.equal(ui["incident-severity"].value, "unassigned");
    assert.equal(ui["incident-create-submit"].disabled, true);
    assert.equal(ui["incident-create-duplicate"].hidden, true);
    assert.equal(creationRequests(result).length, 0);
});

test("Creation rejects an empty title", async () => {
    const result = await runCreationFrontend();
    const ui = result.profileElements;

    await ui["incident-create-form"].dispatch("submit");

    assert.equal(creationRequests(result).length, 0);
    assert.equal(ui["incident-create-error"].hidden, false);
});

test("Creation submits authenticated metadata", async () => {
    const result = await runCreationFrontend();
    const ui = result.profileElements;

    await populateCreationForm(result);

    result.queueResponse(syntheticCreatedResponse());
    result.queueResponse(createResponse(200, {
        incidents: [syntheticCatalogEntry({
            title: "Synthetic Investigation",
            revision_exact: "1"
        })]
    }));

    await ui["incident-create-form"].dispatch("submit");

    const requests = creationRequests(result);

    assert.equal(requests.length, 1);

    const options = requests[0].options;

    assert.equal(
        options.headers.Authorization,
        "Bearer " + sessionToken
    );

    assert.equal(
        options.headers["Content-Type"],
        "application/json"
    );

    assert.equal(options.mode, "same-origin");
    assert.equal(options.credentials, "omit");
    assert.equal(options.cache, "no-store");
    assert.equal(options.redirect, "error");
    assert.equal(options.referrerPolicy, "no-referrer");

    assert.deepEqual(JSON.parse(options.body), {
        title: "Synthetic Investigation",
        case_number: "TEST-001",
        description: "Synthetic DFIR test",
        severity: "high",
        display_timezone: "UTC"
    });

    assert.equal(ui["incident-create-section"].hidden, true);
    assert.equal(ui["incident-create-success"].hidden, false);
    assert.equal(ui["incident-list"].children.length, 1);
    assert.equal(ui["incident-title"].value, "");
});

test("Creation displays duplicate warning without retrying", async () => {
    const result = await runCreationFrontend();
    const ui = result.profileElements;

    await populateCreationForm(result);

    result.queueResponse(syntheticDuplicateResponse());

    await ui["incident-create-form"].dispatch("submit");

    assert.equal(creationRequests(result).length, 1);
    assert.equal(ui["incident-create-duplicate"].hidden, false);
    assert.equal(ui["incident-duplicate-matches"].children.length, 1);
    assert.equal(ui["incident-confirm-duplicate"].disabled, false);
    assert.equal(ui["incident-create-submit"].disabled, true);

    assert.match(
        ui["incident-duplicate-suggestion"].textContent,
        /Suggested title/
    );
});

test("Creation requires explicit fingerprint confirmation", async () => {
    const result = await runCreationFrontend();
    const ui = result.profileElements;

    await populateCreationForm(result);

    result.queueResponse(syntheticDuplicateResponse());

    await ui["incident-create-form"].dispatch("submit");

    result.queueResponse(syntheticCreatedResponse());
    result.queueResponse(createResponse(200, {
        incidents: []
    }));

    await ui["incident-confirm-duplicate"].dispatch("click");

    const requests = creationRequests(result);

    assert.equal(requests.length, 2);

    const approved = JSON.parse(requests[1].options.body);

    assert.equal(approved.confirm_duplicate, true);
    assert.equal(
        approved.conflict_fingerprint,
        "b".repeat(64)
    );

    assert.equal(ui["incident-create-success"].hidden, false);
});

test("Creation invalidates duplicate approval after editing", async () => {
    const result = await runCreationFrontend();
    const ui = result.profileElements;

    await populateCreationForm(result);

    result.queueResponse(syntheticDuplicateResponse());

    await ui["incident-create-form"].dispatch("submit");

    ui["incident-title"].value = "Different Investigation";

    await ui["incident-title"].dispatch("input");

    assert.equal(ui["incident-create-duplicate"].hidden, true);
    assert.equal(ui["incident-confirm-duplicate"].disabled, true);
    assert.equal(ui["incident-create-submit"].disabled, false);

    await ui["incident-confirm-duplicate"].dispatch("click");

    assert.equal(creationRequests(result).length, 1);
});

test("Creation requires renewed approval when conflicts change", async () => {
    const result = await runCreationFrontend();
    const ui = result.profileElements;

    await populateCreationForm(result);

    result.queueResponse(syntheticDuplicateResponse());

    await ui["incident-create-form"].dispatch("submit");

    result.queueResponse(
        syntheticDuplicateResponse("c".repeat(64))
    );

    await ui["incident-confirm-duplicate"].dispatch("click");

    assert.equal(creationRequests(result).length, 2);
    assert.equal(ui["incident-create-duplicate"].hidden, false);

    result.queueResponse(syntheticCreatedResponse());
    result.queueResponse(createResponse(200, {
        incidents: []
    }));

    await ui["incident-confirm-duplicate"].dispatch("click");

    const requests = creationRequests(result);

    assert.equal(requests.length, 3);

    assert.equal(
        JSON.parse(requests[2].options.body).conflict_fingerprint,
        "c".repeat(64)
    );
});

test("Creation retains metadata after validation failure", async () => {
    const result = await runCreationFrontend();
    const ui = result.profileElements;

    await populateCreationForm(result);

    result.queueResponse(createResponse(400, {
        code: "invalid_incident"
    }));

    await ui["incident-create-form"].dispatch("submit");

    assert.equal(ui["incident-create-section"].hidden, false);
    assert.equal(ui["incident-title"].value, "Synthetic Investigation");
    assert.equal(ui["incident-create-error"].hidden, false);
    assert.equal(ui["incident-create-submit"].disabled, false);
});

test("Creation blocks automatic retry after uncertain outcome", async () => {
    const result = await runCreationFrontend();
    const ui = result.profileElements;

    await populateCreationForm(result);

    result.queueResponse(new Error("Simulated network failure"));

    await ui["incident-create-form"].dispatch("submit");

    assert.equal(ui["incident-create-error"].hidden, false);
    assert.equal(ui["incident-create-submit"].disabled, true);
    assert.equal(ui["incident-title"].value, "Synthetic Investigation");

    await ui["incident-create-form"].dispatch("submit");

    assert.equal(creationRequests(result).length, 1);
});

test("Creation prevents overlapping submissions", async () => {
    const result = await runCreationFrontend();
    const ui = result.profileElements;

    await populateCreationForm(result);

    let resolveCreation;

    result.queueResponse(new Promise(resolve => {
        resolveCreation = resolve;
    }));

    const pending = ui["incident-create-form"].dispatch("submit");

    await ui["incident-create-form"].dispatch("submit");

    assert.equal(creationRequests(result).length, 1);
    assert.equal(ui["incident-create-submit"].disabled, true);
    assert.equal(ui["incident-create-cancel"].disabled, true);

    resolveCreation(createResponse(400, {
        code: "invalid_incident"
    }));

    await pending;
});

test("Creation clears unfinished metadata on session expiration", async () => {
    const result = await runCreationFrontend();
    const ui = result.profileElements;

    await populateCreationForm(result);

    result.queueResponse(createResponse(401, {}));

    await result.runNextTimer();

    assertLocked(result);

    assert.equal(ui["incident-create-section"].hidden, true);
    assert.equal(ui["incident-title"].value, "");
    assert.equal(ui["incident-description"].value, "");
    assert.equal(ui["incident-case-number"].value, "");
    assert.equal(ui["incident-create-duplicate"].hidden, true);
});

test("Creation ignores delayed success after session expiration", async () => {
    const result = await runCreationFrontend();
    const ui = result.profileElements;

    await populateCreationForm(result);

    let resolveCreation;

    result.queueResponse(new Promise(resolve => {
        resolveCreation = resolve;
    }));

    const pending = ui["incident-create-form"].dispatch("submit");

    result.queueResponse(createResponse(401, {}));

    await result.runNextTimer();

    assertLocked(result);

    resolveCreation(syntheticCreatedResponse());

    await pending;

    assert.equal(ui["incident-create-success"].hidden, true);
    assert.equal(ui["incident-create-section"].hidden, true);
    assert.equal(ui["incident-title"].value, "");
    assert.equal(ui["incident-list"].children.length, 0);
});

test("Creation cancellation clears form data", async () => {
    const result = await runCreationFrontend();
    const ui = result.profileElements;

    await populateCreationForm(result);

    await ui["incident-create-cancel"].dispatch("click");

    assert.equal(ui["incident-create-section"].hidden, true);
    assert.equal(ui["incident-title"].value, "");
    assert.equal(ui["incident-description"].value, "");
    assert.equal(ui["incident-case-number"].value, "");
    assert.equal(creationRequests(result).length, 0);
});

test("Creation remains unavailable without authentication", async () => {
    const result = await runFrontend();
    const ui = result.profileElements;

    await ui["incident-new"].dispatch("click");

    assert.equal(ui["incident-new"].disabled, true);
    assert.equal(ui["incident-create-section"].hidden, true);
    assert.equal(creationRequests(result).length, 0);
});

test("Creation requires catalog refresh after uncertain cancellation",
async () => {
    const result = await runCreationFrontend();
    const ui = result.profileElements;

    await populateCreationForm(result);

    result.queueResponse(new Error("Network failure"));

    await ui["incident-create-form"].dispatch("submit");

    let resolveRefresh;

    result.queueResponse(new Promise(resolve => {
        resolveRefresh = resolve;
    }));

    const cancellation =
        ui["incident-create-cancel"].dispatch("click");

    assert.equal(ui["incident-new"].disabled, true);

    await ui["incident-new"].dispatch("click");

    assert.equal(
        ui["incident-create-section"].hidden,
        true
    );

    resolveRefresh(createResponse(200, {
        incidents: []
    }));

    await cancellation;

    assert.equal(ui["incident-new"].disabled, false);
    assert.equal(creationRequests(result).length, 1);
});

test("Creation remains unavailable after failed reconciliation",
async () => {
    const result = await runCreationFrontend();
    const ui = result.profileElements;

    await populateCreationForm(result);

    result.queueResponse(new Error("Network failure"));

    await ui["incident-create-form"].dispatch("submit");

    result.queueResponse(createResponse(503, {}));

    await ui["incident-create-cancel"].dispatch("click");

    assert.equal(ui["incident-new"].disabled, true);
    assert.equal(ui["incident-catalog-error"].hidden, false);

    await ui["incident-new"].dispatch("click");

    assert.equal(
        ui["incident-create-section"].hidden,
        true
    );

    result.queueResponse(createResponse(200, {
        incidents: []
    }));

    await ui["incident-refresh"].dispatch("click");

    assert.equal(ui["incident-new"].disabled, false);
    assert.equal(creationRequests(result).length, 1);
});

test("Creation prevents settings navigation during submission",
async () => {
    const result = await runCreationFrontend();
    const ui = result.profileElements;

    await populateCreationForm(result);

    let resolveCreation;

    result.queueResponse(new Promise(resolve => {
        resolveCreation = resolve;
    }));

    const pending =
        ui["incident-create-form"].dispatch("submit");

    await result.openSettings();

    assert.equal(ui["investigator-settings"].hidden, true);
    assert.equal(ui["incident-create-section"].hidden, false);
    assert.equal(creationRequests(result).length, 1);

    resolveCreation(createResponse(400, {
        code: "invalid_incident"
    }));

    await pending;

    await result.openSettings();

    assert.equal(ui["investigator-settings"].hidden, false);
});

test("Creation prevents catalog refresh during submission",
async () => {
    const result = await runCreationFrontend();
    const ui = result.profileElements;

    await populateCreationForm(result);

    let resolveCreation;

    result.queueResponse(new Promise(resolve => {
        resolveCreation = resolve;
    }));

    const pending =
        ui["incident-create-form"].dispatch("submit");

    const before = result.requests.length;

    await ui["incident-refresh"].dispatch("click");

    assert.equal(result.requests.length, before);

    resolveCreation(createResponse(400, {
        code: "invalid_incident"
    }));

    await pending;
});

test("Creation cannot submit while catalog refresh is pending",
async () => {
    const result = await runCreationFrontend();
    const ui = result.profileElements;

    await populateCreationForm(result);

    let resolveRefresh;

    result.queueResponse(new Promise(resolve => {
        resolveRefresh = resolve;
    }));

    const pending =
        ui["incident-refresh"].dispatch("click");

    assert.equal(ui["incident-create-submit"].disabled, true);

    await ui["incident-create-form"].dispatch("submit");

    assert.equal(creationRequests(result).length, 0);

    resolveRefresh(createResponse(200, {
        incidents: []
    }));

    await pending;

    assert.equal(ui["incident-create-submit"].disabled, false);
});

const workspaceTestID =
    "00000000-0000-4000-8000-000000000001";

function syntheticWorkspaceRecord(overrides = {}) {
    return {
        record: {
            schema_version: 1,
            incident_id: workspaceTestID,
            revision: 9007199254740992,
            metadata: {
                title: "Synthetic Investigation",
                case_number: "TEST-001",
                description: "Synthetic investigation description",
                severity: "medium",
                status: "open",
                disposition: "undetermined",
                investigator: {
                    first_name: "Tester",
                    last_name: "Two"
                }
            },
            settings: {
                display_timezone: "UTC"
            },
            created_at: "2026-11-30T01:13:23.2356118Z",
            updated_at: "2026-11-30T01:13:23.2356118Z"
        },
        revision_exact: "9007199254740993",
        version_token: "a".repeat(64),
        ...overrides
    };
}

async function runWorkspaceFrontend() {
    return runCatalogFrontend([
        syntheticCatalogEntry({
            title: "Synthetic Investigation"
        })
    ]);
}

function workspaceOpenButton(result) {
    return result.profileElements[
        "incident-list"
    ].children[0].children[2];
}

function workspaceRequests(result) {
    return result.requests.filter(request =>
        request.url.startsWith("/api/incidents/")
    );
}

async function openSyntheticWorkspace(
    result,
    response = createResponse(200, syntheticWorkspaceRecord())
) {
    result.queueResponse(response);

    await workspaceOpenButton(result).dispatch("click");
}

test("Workspace opens selected investigation using authenticated GET",
async () => {
    const result = await runWorkspaceFrontend();

    await openSyntheticWorkspace(result);

    const requests = workspaceRequests(result);
    const ui = result.profileElements;

    assert.equal(requests.length, 1);

    assert.equal(
        requests[0].url,
        "/api/incidents/" + workspaceTestID
    );

    const options = requests[0].options;

    assert.equal(options.method, "GET");
    assert.equal(options.headers.Authorization, "Bearer " + sessionToken);
    assert.equal(options.mode, "same-origin");
    assert.equal(options.credentials, "omit");
    assert.equal(options.cache, "no-store");
    assert.equal(options.redirect, "error");
    assert.equal(options.referrerPolicy, "no-referrer");

    assert.equal(ui["incident-catalog"].hidden, true);
    assert.equal(ui["incident-workspace"].hidden, false);
    assert.equal(ui["incident-workspace-content"].hidden, false);
    assert.equal(creationRequests(result).length, 0);
});

test("Workspace displays persisted investigation metadata",
async () => {
    const result = await runWorkspaceFrontend();

    await openSyntheticWorkspace(result);

    const ui = result.profileElements;

    const expected = {
        "incident-workspace-title": "Synthetic Investigation",
        "incident-detail-case": "TEST-001",
        "incident-detail-severity": "Medium",
        "incident-detail-status": "Open",
        "incident-detail-disposition": "Undetermined",
        "incident-detail-investigator": "Tester Two",
        "incident-detail-id": workspaceTestID,
        "incident-detail-description":
            "Synthetic investigation description"
    };

    for (const [id, value] of Object.entries(expected)) {
        assert.equal(ui[id].textContent, value);
    }
});

test("Workspace preserves exact revision and timestamp precision",
async () => {
    const result = await runWorkspaceFrontend();

    await openSyntheticWorkspace(result);

    const ui = result.profileElements;

    assert.equal(
        ui["incident-detail-revision"].textContent,
        "9007199254740993"
    );

    assert.equal(
        ui["incident-detail-created"].textContent,
        "2026-11-30T01:13:23.2356118Z"
    );

    assert.equal(
        ui["incident-detail-updated"].textContent,
        "2026-11-30T01:13:23.2356118Z"
    );
});

test("Workspace renders investigator content as literal text",
async () => {
    const result = await runWorkspaceFrontend();
    const data = syntheticWorkspaceRecord();

    data.record.metadata.title = '<img src=x onerror="alert(1)">';
    data.record.metadata.description = "<script>alert(1)</script>";

    await openSyntheticWorkspace(
        result,
        createResponse(200, data)
    );

    const ui = result.profileElements;

    assert.equal(
        ui["incident-workspace-title"].textContent,
        data.record.metadata.title
    );

    assert.equal(
        ui["incident-detail-description"].textContent,
        data.record.metadata.description
    );

    assert.equal(
        ui["incident-detail-description"].children.length,
        0
    );
});

test("Workspace rejects mismatched incident identifiers",
async () => {
    const result = await runWorkspaceFrontend();
    const data = syntheticWorkspaceRecord();

    data.record.incident_id =
        "00000000-0000-4000-8000-000000000002";

    await openSyntheticWorkspace(
        result,
        createResponse(200, data)
    );

    const ui = result.profileElements;

    assert.equal(ui["incident-workspace-content"].hidden, true);
    assert.equal(ui["incident-workspace-error"].hidden, false);
    assert.equal(ui["incident-workspace-title"].textContent, "");
});

test("Workspace rejects invalid version tokens",
async () => {
    const result = await runWorkspaceFrontend();

    await openSyntheticWorkspace(
        result,
        createResponse(200, syntheticWorkspaceRecord({
            version_token: "invalid"
        }))
    );

    const ui = result.profileElements;

    assert.equal(ui["incident-workspace-content"].hidden, true);
    assert.equal(ui["incident-workspace-error"].hidden, false);
});

test("Workspace rejects invalid exact revisions",
async () => {
    const result = await runWorkspaceFrontend();

    await openSyntheticWorkspace(
        result,
        createResponse(200, syntheticWorkspaceRecord({
            revision_exact: "18446744073709551616"
        }))
    );

    const ui = result.profileElements;

    assert.equal(ui["incident-workspace-content"].hidden, true);
    assert.equal(ui["incident-workspace-error"].hidden, false);
});

test("Workspace reports missing investigations",
async () => {
    const result = await runWorkspaceFrontend();

    await openSyntheticWorkspace(
        result,
        createResponse(404, {
            code: "incident_not_found"
        })
    );

    const ui = result.profileElements;

    assert.equal(ui["incident-workspace-content"].hidden, true);

    assert.match(
        ui["incident-workspace-error"].textContent,
        /no longer exists/
    );
});

test("Workspace reports recovery requirements",
async () => {
    const result = await runWorkspaceFrontend();

    await openSyntheticWorkspace(
        result,
        createResponse(409, {
            code: "recovery_required"
        })
    );

    const ui = result.profileElements;

    assert.equal(ui["incident-workspace-content"].hidden, true);

    assert.match(
        ui["incident-workspace-error"].textContent,
        /requires recovery/
    );
});

test("Workspace reports identity conflicts",
async () => {
    const result = await runWorkspaceFrontend();

    await openSyntheticWorkspace(
        result,
        createResponse(409, {
            code: "identity_conflict"
        })
    );

    const ui = result.profileElements;

    assert.equal(ui["incident-workspace-content"].hidden, true);

    assert.match(
        ui["incident-workspace-error"].textContent,
        /identifier is ambiguous/
    );
});

test("Workspace returns to a refreshed catalog",
async () => {
    const result = await runWorkspaceFrontend();

    await openSyntheticWorkspace(result);

    const ui = result.profileElements;

    result.queueResponse(createResponse(200, {
        incidents: [syntheticCatalogEntry()]
    }));

    await ui["incident-workspace-back"].dispatch("click");

    assert.equal(ui["incident-catalog"].hidden, false);
    assert.equal(ui["incident-workspace"].hidden, true);
    assert.equal(ui["incident-workspace-title"].textContent, "");
    assert.equal(ui["incident-detail-description"].textContent, "");
    assert.equal(ui["incident-list"].children.length, 1);

    assert.equal(
        result.requests.filter(request =>
            request.url === "/api/incidents" &&
            request.options.method === "GET"
        ).length,
        2
    );
});

test("Workspace clears investigation details on session expiration",
async () => {
    const result = await runWorkspaceFrontend();

    await openSyntheticWorkspace(result);

    const ui = result.profileElements;

    result.queueResponse(createResponse(401, {}));

    await result.runNextTimer();

    assertLocked(result);

    assert.equal(ui["incident-workspace"].hidden, true);
    assert.equal(ui["incident-workspace-content"].hidden, true);
    assert.equal(ui["incident-workspace-title"].textContent, "");
    assert.equal(ui["incident-detail-description"].textContent, "");
    assert.equal(ui["incident-detail-id"].textContent, "");
    assert.equal(ui["incident-detail-investigator"].textContent, "");
});

test("Workspace ignores delayed responses after session expiration",
async () => {
    const result = await runWorkspaceFrontend();
    const ui = result.profileElements;

    let resolveWorkspace;

    result.queueResponse(new Promise(resolve => {
        resolveWorkspace = resolve;
    }));

    const pending = workspaceOpenButton(result).dispatch("click");

    result.queueResponse(createResponse(401, {}));

    await result.runNextTimer();

    assertLocked(result);

    resolveWorkspace(
        createResponse(200, syntheticWorkspaceRecord())
    );

    await pending;

    assert.equal(ui["incident-workspace"].hidden, true);
    assert.equal(ui["incident-workspace-title"].textContent, "");
    assert.equal(ui["incident-detail-description"].textContent, "");
});

test("Workspace ignores delayed responses after returning to catalog",
async () => {
    const result = await runWorkspaceFrontend();
    const ui = result.profileElements;

    let resolveWorkspace;

    result.queueResponse(new Promise(resolve => {
        resolveWorkspace = resolve;
    }));

    const pending = workspaceOpenButton(result).dispatch("click");

    result.queueResponse(createResponse(200, {
        incidents: [syntheticCatalogEntry()]
    }));

    await ui["incident-workspace-back"].dispatch("click");

    resolveWorkspace(
        createResponse(200, syntheticWorkspaceRecord())
    );

    await pending;

    assert.equal(ui["incident-catalog"].hidden, false);
    assert.equal(ui["incident-workspace"].hidden, true);
    assert.equal(ui["incident-workspace-title"].textContent, "");
    assert.equal(ui["incident-list"].children.length, 1);
});

test("Workspace protects unfinished investigation creation",
async () => {
    const result = await runWorkspaceFrontend();
    const ui = result.profileElements;

    await ui["incident-new"].dispatch("click");

    ui["incident-title"].value = "Unfinished Investigation";

    await workspaceOpenButton(result).dispatch("click");

    assert.equal(workspaceRequests(result).length, 0);
    assert.equal(ui["incident-workspace"].hidden, true);
    assert.equal(ui["incident-create-section"].hidden, false);

    assert.equal(
        ui["incident-title"].value,
        "Unfinished Investigation"
    );
});

test("Workspace rejects unauthorized retrieval",
async () => {
    const result = await runWorkspaceFrontend();

    await openSyntheticWorkspace(
        result,
        createResponse(401, {})
    );

    assertLocked(result);

    const ui = result.profileElements;

    assert.equal(ui["incident-workspace"].hidden, true);
    assert.equal(ui["incident-workspace-title"].textContent, "");
});

test("Workspace prevents opening unavailable catalog entries",
async () => {
    for (const state of [
        "recovery_required",
        "identity_conflict"
    ]) {
        const result = await runCatalogFrontend([
            syntheticCatalogEntry({
                state
            })
        ]);

        const list =
            result.profileElements["incident-list"];

        assert.equal(list.children.length, 1);

        const item = list.children[0];

        assert.equal(
            item.children.some(child =>
                child.textContent === "Open Investigation"
            ),
            false,
            "Unavailable investigation must not open"
        );

        assert.equal(
            item.children.some(child =>
                child.textContent === "Inspect Recovery"
            ),
            state === "recovery_required",
            "Recovery access must respect investigation state"
        );

        assert.equal(workspaceRequests(result).length, 0);
    }
});

async function runMetadataFrontend() {
    const result = await runWorkspaceFrontend();

    await openSyntheticWorkspace(result);

    await result.profileElements[
        "incident-edit-open"
    ].dispatch("click");

    return result;
}

function metadataRequests(result) {
    return result.requests.filter(request =>
        request.url === "/api/incidents/" + workspaceTestID &&
        request.options.method === "PUT"
    );
}

function syntheticMetadataUpdate(changes = {}) {
    const data = syntheticWorkspaceRecord();

    Object.assign(data.record.metadata, changes);

    data.record.revision = 9007199254740994;
    data.revision_exact = "9007199254740994";
    data.version_token = "b".repeat(64);
    data.record.updated_at = "2026-11-30T01:30:00Z";

    data.maintenance = {
        removed: 0,
        retained: 1,
        skipped: false
    };

    return createResponse(200, data);
}

test("Metadata editor opens without writing",
async () => {
    const result = await runMetadataFrontend();
    const ui = result.profileElements;

    assert.equal(ui["incident-editor"].hidden, false);
    assert.equal(
        ui["incident-edit-title"].value,
        "Synthetic Investigation"
    );

    assert.equal(ui["incident-edit-severity"].value, "medium");
    assert.equal(metadataRequests(result).length, 0);

    assert.deepEqual(result.pendingTimers(), [30000]);
});

test("Metadata text changes use debounced authenticated autosave",
async () => {
    const result = await runMetadataFrontend();
    const ui = result.profileElements;

    ui["incident-edit-description"].value = "Updated description";

    await ui["incident-edit-description"].dispatch("input");

    assert.equal(metadataRequests(result).length, 0);
    assert.ok(result.pendingTimers().includes(750));

    result.queueResponse(syntheticMetadataUpdate({
        description: "Updated description"
    }));

    await result.runTimerByDelay(750);

    const requests = metadataRequests(result);

    assert.equal(requests.length, 1);

    const options = requests[0].options;
    const body = JSON.parse(options.body);

    assert.equal(options.headers.Authorization, "Bearer " + sessionToken);
    assert.equal(options.mode, "same-origin");
    assert.equal(options.credentials, "omit");
    assert.equal(options.cache, "no-store");
    assert.equal(options.redirect, "error");

    assert.equal(body.expected_revision, "9007199254740993");
    assert.equal(body.expected_version, "a".repeat(64));
    assert.equal(body.description, "Updated description");
    assert.equal(body.display_timezone, "UTC");

    assert.equal(
        ui["incident-detail-revision"].textContent,
        "9007199254740994"
    );

    assert.equal(
        ui["incident-detail-description"].textContent,
        "Updated description"
    );

    assert.match(
        ui["incident-edit-save-status"].textContent,
        /saved locally/i
    );
});

test("Metadata rapid typing coalesces pending timers",
async () => {
    const result = await runMetadataFrontend();
    const field = result.profileElements["incident-edit-title"];

    for (const value of ["A", "AB", "ABC"]) {
        field.value = value;
        await field.dispatch("input");
    }

    assert.equal(metadataRequests(result).length, 0);

    assert.equal(
        result.pendingTimers().filter(
            delay => delay === 750
        ).length,
        1
    );

    result.queueResponse(syntheticMetadataUpdate({
        title: "ABC"
    }));

    await result.runTimerByDelay(750);

    assert.equal(metadataRequests(result).length, 1);

    assert.equal(
        JSON.parse(
            metadataRequests(result)[0].options.body
        ).title,
        "ABC"
    );
});

test("Metadata dropdown changes save immediately",
async () => {
    const result = await runMetadataFrontend();
    const ui = result.profileElements;

    result.queueResponse(syntheticMetadataUpdate({
        severity: "high"
    }));

    ui["incident-edit-severity"].value = "high";

    await ui["incident-edit-severity"].dispatch("change");

    assert.equal(metadataRequests(result).length, 1);

    assert.equal(
        ui["incident-detail-severity"].textContent,
        "High"
    );

    assert.deepEqual(result.pendingTimers(), [30000]);
});

test("Metadata unchanged fields do not trigger updates",
async () => {
    const result = await runMetadataFrontend();

    await result.profileElements[
        "incident-edit-title"
    ].dispatch("input");

    assert.equal(metadataRequests(result).length, 0);
    assert.deepEqual(result.pendingTimers(), [30000]);
});

test("Metadata revision conflict preserves edits",
async () => {
    const result = await runMetadataFrontend();
    const ui = result.profileElements;

    result.queueResponse(createResponse(409, {
        code: "revision_conflict",
        current_revision: "9007199254740994"
    }));

    ui["incident-edit-severity"].value = "high";

    await ui["incident-edit-severity"].dispatch("change");

    assert.equal(metadataRequests(result).length, 1);
    assert.equal(ui["incident-edit-severity"].value, "high");
    assert.equal(ui["incident-edit-error"].hidden, false);
    assert.equal(ui["incident-edit-reload"].hidden, false);
    assert.equal(ui["incident-edit-done"].disabled, true);

    assert.deepEqual(result.pendingTimers(), [30000]);

    assert.equal(
        ui["incident-detail-revision"].textContent,
        "9007199254740993"
    );
});

test("Metadata unsaved edits block ordinary navigation",
async () => {
    const result = await runMetadataFrontend();
    const ui = result.profileElements;

    ui["incident-edit-title"].value = "Unsaved title";

    await ui["incident-edit-title"].dispatch("input");

    await ui["incident-workspace-back"].dispatch("click");
    await result.openSettings();

    assert.equal(ui["incident-workspace"].hidden, false);
    assert.equal(ui["investigator-settings"].hidden, true);

    assert.equal(
        ui["incident-edit-title"].value,
        "Unsaved title"
    );

    assert.equal(metadataRequests(result).length, 0);
});

test("Metadata session expiration cancels scheduled autosave",
async () => {
    const result = await runMetadataFrontend();
    const ui = result.profileElements;

    ui["incident-edit-title"].value = "Sensitive draft";

    await ui["incident-edit-title"].dispatch("input");

    result.queueResponse(createResponse(401, {}));

    await result.runTimerByDelay(30000);

    assertLocked(result);

    assert.equal(ui["incident-editor"].hidden, true);
    assert.equal(ui["incident-edit-title"].value, "");
    assert.equal(metadataRequests(result).length, 0);
    assert.deepEqual(result.pendingTimers(), []);
});

test("Metadata serializes queued updates",
async () => {
    const result = await runMetadataFrontend();
    const ui = result.profileElements;

    let resolveUpdate;

    result.queueResponse(new Promise(resolve => {
        resolveUpdate = resolve;
    }));

    ui["incident-edit-severity"].value = "high";

    const pending =
        ui["incident-edit-severity"].dispatch("change");

    ui["incident-edit-description"].value = "Queued description";

    await ui["incident-edit-description"].dispatch("input");

    assert.equal(metadataRequests(result).length, 1);
    assert.equal(ui["incident-edit-done"].disabled, true);

    resolveUpdate(syntheticMetadataUpdate({
        severity: "high"
    }));

    await pending;

    assert.equal(
        ui["incident-edit-description"].value,
        "Queued description"
    );

    assert.ok(result.pendingTimers().includes(750));

    const data = await syntheticMetadataUpdate({
        severity: "high",
        description: "Queued description"
    }).json();

    data.revision_exact = "9007199254740995";
    data.record.revision = Number(data.revision_exact);
    data.version_token = "c".repeat(64);

    result.queueResponse(createResponse(200, data));

    await result.runTimerByDelay(750);

    const requests = metadataRequests(result);

    assert.equal(requests.length, 2);

    const body = JSON.parse(requests[1].options.body);

    assert.equal(body.expected_revision, "9007199254740994");
    assert.equal(body.expected_version, "b".repeat(64));
    assert.equal(body.description, "Queued description");

    assert.equal(
        ui["incident-detail-revision"].textContent,
        "9007199254740995"
    );
});

test("Metadata duplicate update requires explicit approval",
async () => {
    const result = await runMetadataFrontend();
    const ui = result.profileElements;

    result.queueResponse(syntheticDuplicateResponse());

    ui["incident-edit-title"].value = "Matching Investigation";

    await ui["incident-edit-title"].dispatch("input");
    await result.runTimerByDelay(750);

    assert.equal(metadataRequests(result).length, 1);
    assert.equal(ui["incident-edit-duplicate"].hidden, false);
    assert.equal(ui["incident-edit-confirm"].disabled, false);

    assert.deepEqual(result.pendingTimers(), [30000]);

    result.queueResponse(syntheticMetadataUpdate({
        title: "Matching Investigation"
    }));

    await ui["incident-edit-confirm"].dispatch("click");

    const requests = metadataRequests(result);

    assert.equal(requests.length, 2);

    const body = JSON.parse(requests[1].options.body);

    assert.equal(body.confirm_duplicate, true);
    assert.equal(body.conflict_fingerprint, "b".repeat(64));
    assert.equal(body.expected_revision, "9007199254740993");
    assert.equal(ui["incident-edit-duplicate"].hidden, true);
});

test("Metadata editing invalidates duplicate approval",
async () => {
    const result = await runMetadataFrontend();
    const ui = result.profileElements;

    result.queueResponse(syntheticDuplicateResponse());

    ui["incident-edit-title"].value = "Matching Investigation";

    await ui["incident-edit-title"].dispatch("input");
    await result.runTimerByDelay(750);

    ui["incident-edit-title"].value = "Different Investigation";

    await ui["incident-edit-title"].dispatch("input");

    assert.equal(ui["incident-edit-confirm"].disabled, true);
    assert.equal(ui["incident-edit-duplicate"].hidden, true);

    result.queueResponse(syntheticMetadataUpdate({
        title: "Different Investigation"
    }));

    await result.runTimerByDelay(750);

    const requests = metadataRequests(result);
    const body = JSON.parse(requests[1].options.body);

    assert.equal(body.confirm_duplicate, undefined);
    assert.equal(body.conflict_fingerprint, undefined);
});

test("Metadata changed duplicate conflicts stop automatic saving",
async () => {
    const result = await runMetadataFrontend();
    const ui = result.profileElements;

    result.queueResponse(syntheticDuplicateResponse());

    ui["incident-edit-title"].value = "Matching Investigation";

    await ui["incident-edit-title"].dispatch("input");
    await result.runTimerByDelay(750);

    result.queueResponse(createResponse(409, {
        code: "duplicate_conflict_changed"
    }));

    await ui["incident-edit-confirm"].dispatch("click");

    assert.equal(metadataRequests(result).length, 2);
    assert.equal(ui["incident-edit-duplicate"].hidden, true);
    assert.equal(ui["incident-edit-retry"].hidden, false);
    assert.equal(ui["incident-edit-done"].disabled, true);

    assert.deepEqual(result.pendingTimers(), [30000]);
});

test("Metadata uncertain save retains draft without automatic retry",
async () => {
    const result = await runMetadataFrontend();
    const ui = result.profileElements;

    result.queueResponse(new Error("Simulated network failure"));

    ui["incident-edit-severity"].value = "high";

    await ui["incident-edit-severity"].dispatch("change");

    assert.equal(metadataRequests(result).length, 1);
    assert.equal(ui["incident-edit-severity"].value, "high");
    assert.equal(ui["incident-edit-retry"].hidden, false);
    assert.equal(ui["incident-edit-reload"].hidden, false);
    assert.equal(ui["incident-edit-done"].disabled, true);

    ui["incident-edit-description"].value = "Additional edits";

    await ui["incident-edit-description"].dispatch("input");

    assert.equal(metadataRequests(result).length, 1);
    assert.deepEqual(result.pendingTimers(), [30000]);
});

test("Metadata reconciliation recognizes already persisted changes",
async () => {
    const result = await runMetadataFrontend();
    const ui = result.profileElements;

    result.queueResponse(new Error("Lost update response"));

    ui["incident-edit-severity"].value = "high";

    await ui["incident-edit-severity"].dispatch("change");

    result.queueResponse(syntheticMetadataUpdate({
        severity: "high"
    }));

    await ui["incident-edit-reload"].dispatch("click");

    assert.equal(metadataRequests(result).length, 1);

    assert.equal(
        ui["incident-detail-revision"].textContent,
        "9007199254740994"
    );

    assert.equal(ui["incident-edit-done"].disabled, false);
    assert.equal(ui["incident-edit-error"].hidden, true);

    assert.match(
        ui["incident-edit-save-status"].textContent,
        /match the stored record/
    );
});

test("Metadata uncertain discard requires prior reconciliation",
async () => {
    const result = await runMetadataFrontend();
    const ui = result.profileElements;

    result.queueResponse(new Error("Lost update response"));

    ui["incident-edit-severity"].value = "high";

    await ui["incident-edit-severity"].dispatch("change");

    await ui["incident-edit-discard"].dispatch("click");

    assert.equal(ui["incident-editor"].hidden, false);
    assert.equal(ui["incident-edit-severity"].value, "high");

    assert.equal(workspaceRequests(result).length, 2);

    result.queueResponse(
        createResponse(200, syntheticWorkspaceRecord())
    );

    await ui["incident-edit-reload"].dispatch("click");

    await ui["incident-edit-discard"].dispatch("click");

    assert.equal(ui["incident-editor"].hidden, true);
    assert.equal(metadataRequests(result).length, 1);
    assert.equal(
        ui["incident-detail-severity"].textContent,
        "Medium"
    );
});

test("Metadata preserves non-UTC display timezone",
async () => {
    const result = await runWorkspaceFrontend();
    const initial = syntheticWorkspaceRecord();

    initial.record.settings.display_timezone =
        "America/New_York";

    await openSyntheticWorkspace(
        result,
        createResponse(200, initial)
    );

    const ui = result.profileElements;

    await ui["incident-edit-open"].dispatch("click");

    const updated = await syntheticMetadataUpdate({
        severity: "high"
    }).json();

    updated.record.settings.display_timezone =
        "America/New_York";

    result.queueResponse(createResponse(200, updated));

    ui["incident-edit-severity"].value = "high";

    await ui["incident-edit-severity"].dispatch("change");

    const body = JSON.parse(
        metadataRequests(result)[0].options.body
    );

    assert.equal(body.display_timezone, "America/New_York");
    assert.equal(ui["incident-edit-done"].disabled, false);
});

test("Metadata maintenance warning does not invalidate successful save",
async () => {
    const result = await runMetadataFrontend();
    const ui = result.profileElements;

    const updated = await syntheticMetadataUpdate({
        severity: "high"
    }).json();

    updated.maintenance.skipped = true;
    updated.maintenance.warning =
        "Unable to inspect recovery snapshots";

    result.queueResponse(createResponse(200, updated));

    ui["incident-edit-severity"].value = "high";

    await ui["incident-edit-severity"].dispatch("change");

    assert.equal(
        ui["incident-detail-revision"].textContent,
        "9007199254740994"
    );

    assert.match(
        ui["incident-edit-save-status"].textContent,
        /recovery maintenance requires review/
    );

    assert.equal(ui["incident-edit-done"].disabled, false);
});

test("Metadata ignores delayed update response after session expiration",
async () => {
    const result = await runMetadataFrontend();
    const ui = result.profileElements;

    let resolveUpdate;

    result.queueResponse(new Promise(resolve => {
        resolveUpdate = resolve;
    }));

    ui["incident-edit-severity"].value = "high";

    const pending =
        ui["incident-edit-severity"].dispatch("change");

    result.queueResponse(createResponse(401, {}));

    await result.runTimerByDelay(30000);

    assertLocked(result);

    resolveUpdate(syntheticMetadataUpdate({
        severity: "high"
    }));

    await pending;

    assert.equal(ui["incident-editor"].hidden, true);
    assert.equal(ui["incident-edit-severity"].value, "");
    assert.equal(ui["incident-detail-revision"].textContent, "");
    assert.deepEqual(result.pendingTimers(), []);
});

test("Metadata rejects unexpected persisted revision",
async () => {
    const result = await runMetadataFrontend();
    const ui = result.profileElements;

    const updated = await syntheticMetadataUpdate({
        severity: "high"
    }).json();

    updated.revision_exact = "9007199254740999";

    result.queueResponse(createResponse(200, updated));

    ui["incident-edit-severity"].value = "high";

    await ui["incident-edit-severity"].dispatch("change");

    assert.equal(
        ui["incident-detail-revision"].textContent,
        "9007199254740993"
    );

    assert.equal(ui["incident-edit-severity"].value, "high");
    assert.equal(ui["incident-edit-error"].hidden, false);
    assert.equal(ui["incident-edit-done"].disabled, true);
});

test("Metadata invalid title prevents autosave",
async () => {
    const result = await runMetadataFrontend();
    const ui = result.profileElements;

    ui["incident-edit-title"].value = "";

    await ui["incident-edit-title"].dispatch("input");

    assert.equal(metadataRequests(result).length, 0);
    assert.equal(ui["incident-edit-done"].disabled, true);

    assert.deepEqual(result.pendingTimers(), [30000]);
});

test("Metadata invalid retry preserves uncertain state",
async () => {
    const result = await runMetadataFrontend();
    const ui = result.profileElements;

    result.queueResponse(new Error("Lost update response"));

    ui["incident-edit-severity"].value = "high";

    await ui["incident-edit-severity"].dispatch("change");

    ui["incident-edit-title"].value = "";

    await ui["incident-edit-title"].dispatch("input");
    await ui["incident-edit-retry"].dispatch("click");

    assert.equal(metadataRequests(result).length, 1);
    assert.equal(ui["incident-edit-retry"].hidden, false);
    assert.equal(ui["incident-edit-reload"].hidden, false);
    assert.equal(ui["incident-edit-done"].disabled, true);

    ui["incident-edit-title"].value = "Corrected title";

    await ui["incident-edit-title"].dispatch("input");

    assert.deepEqual(result.pendingTimers(), [30000]);
    assert.equal(metadataRequests(result).length, 1);
});

test("Metadata maintenance warning survives editor reopening",
async () => {
    const result = await runMetadataFrontend();
    const ui = result.profileElements;

    const data = await syntheticMetadataUpdate({
        severity: "high"
    }).json();

    data.maintenance.skipped = true;
    data.maintenance.warning = "Recovery maintenance failed";

    result.queueResponse(createResponse(200, data));

    ui["incident-edit-severity"].value = "high";

    await ui["incident-edit-severity"].dispatch("change");
    await ui["incident-edit-done"].dispatch("click");
    await ui["incident-edit-open"].dispatch("click");

    assert.match(
        ui["incident-edit-save-status"].textContent,
        /recovery maintenance requires review/
    );

    assert.equal(metadataRequests(result).length, 1);
    assert.equal(ui["incident-edit-done"].disabled, false);
});

test("Metadata failed reconciliation preserves unsaved draft",
async () => {
    const result = await runMetadataFrontend();
    const ui = result.profileElements;

    result.queueResponse(new Error("Lost update response"));

    ui["incident-edit-severity"].value = "high";

    await ui["incident-edit-severity"].dispatch("change");

    result.queueResponse(createResponse(404, {
        code: "incident_not_found"
    }));

    await ui["incident-edit-reload"].dispatch("click");
    await ui["incident-edit-discard"].dispatch("click");

    assert.equal(ui["incident-editor"].hidden, false);
    assert.equal(ui["incident-edit-severity"].value, "high");
    assert.equal(ui["incident-edit-done"].disabled, true);
    assert.equal(metadataRequests(result).length, 1);

    assert.deepEqual(result.pendingTimers(), [30000]);
});

test("Metadata conflict review does not overwrite newer record",
async () => {
    const result = await runMetadataFrontend();
    const ui = result.profileElements;

    result.queueResponse(createResponse(409, {
        code: "version_conflict"
    }));

    ui["incident-edit-severity"].value = "high";

    await ui["incident-edit-severity"].dispatch("change");

    result.queueResponse(syntheticMetadataUpdate({
        severity: "critical"
    }));

    await ui["incident-edit-reload"].dispatch("click");

    assert.equal(ui["incident-edit-severity"].value, "high");

    assert.equal(
        ui["incident-detail-severity"].textContent,
        "Critical"
    );

    assert.equal(ui["incident-edit-done"].disabled, true);
    assert.equal(metadataRequests(result).length, 1);

    await ui["incident-edit-discard"].dispatch("click");

    assert.equal(ui["incident-editor"].hidden, true);

    assert.equal(
        ui["incident-detail-severity"].textContent,
        "Critical"
    );

    assert.equal(metadataRequests(result).length, 1);
});

test("Metadata explicit retry retains original concurrency tokens",
async () => {
    const result = await runMetadataFrontend();
    const ui = result.profileElements;

    result.queueResponse(new Error("Lost update response"));

    ui["incident-edit-severity"].value = "high";

    await ui["incident-edit-severity"].dispatch("change");

    result.queueResponse(syntheticMetadataUpdate({
        severity: "high"
    }));

    await ui["incident-edit-retry"].dispatch("click");

    const requests = metadataRequests(result);

    assert.equal(requests.length, 2);

    const first = JSON.parse(requests[0].options.body);
    const second = JSON.parse(requests[1].options.body);

    assert.deepEqual(first, second);

    assert.equal(ui["incident-edit-done"].disabled, false);

    assert.equal(
        ui["incident-detail-revision"].textContent,
        "9007199254740994"
    );
});

test("Metadata unauthorized update clears sensitive editor state",
async () => {
    const result = await runMetadataFrontend();
    const ui = result.profileElements;

    result.queueResponse(createResponse(401, {}));

    ui["incident-edit-severity"].value = "high";

    await ui["incident-edit-severity"].dispatch("change");

    assertLocked(result);

    assert.equal(ui["incident-editor"].hidden, true);
    assert.equal(ui["incident-edit-title"].value, "");
    assert.equal(ui["incident-edit-description"].value, "");
    assert.equal(ui["incident-detail-id"].textContent, "");

    assert.deepEqual(result.pendingTimers(), []);
});

test("Interface HTML does not contain duplicate IDs",
() => {
    const html = fs.readFileSync(
        path.join(
            __dirname,
            "../../internal/server/web/index.html"
        ),
        "utf8"
    );

    const ids = Array.from(
        html.matchAll(/\bid\s*=\s*["']([^"']+)["']/g),
        match => match[1]
    );

    assert.ok(ids.length > 0);

    assert.equal(
        new Set(ids).size,
        ids.length,
        "Duplicate HTML element IDs detected"
    );
});

function syntheticRecoveryInspection() {
    return {
        incident_id: workspaceTestID,

        current: {
            filename: "incident.json",
            kind: "current",
            valid: true,
            revision_exact: "9007199254740993",
            sha256: "a".repeat(64),
            title: "Synthetic Investigation",
            case_number: "TEST-001",
            updated_at: "2026-11-30T01:30:00Z"
        },

        candidates: [
            {
                filename: "revision-9007199254740992.json",
                kind: "snapshot",
                valid: true,
                revision_exact: "9007199254740992",
                sha256: "b".repeat(64),
                title: "Earlier Investigation",
                updated_at: "2026-11-30T01:20:00Z"
            },
            {
                filename: "revision-000001.json",
                kind: "snapshot",
                valid: false,
                sha256: "c".repeat(64),
                problem: "invalid_record"
            }
        ]
    };
}

function recoveryOpenButton(result) {
    const item =
        result.profileElements["incident-list"].children[0];

    const button = item.children.find(
        child => child.textContent === "Inspect Recovery"
    );

    assert.ok(button, "Recovery button unavailable");

    return button;
}

function recoveryRequests(result) {
    return result.requests.filter(request =>
        request.url ===
            "/api/incidents/" + workspaceTestID + "/recovery"
    );
}

async function openSyntheticRecovery(
    result,
    response = createResponse(
        200, syntheticRecoveryInspection()
    )
) {
    result.queueResponse(response);

    await recoveryOpenButton(result).dispatch("click");
}

function recoveryText(element) {
    return [
        element.textContent,
        ...element.children.map(recoveryText)
    ].join("\n");
}

test("Recovery inspection uses authenticated GET",
async () => {
    const result = await runWorkspaceFrontend();

    await openSyntheticRecovery(result);

    const requests = recoveryRequests(result);

    assert.equal(requests.length, 1);
    assert.equal(requests[0].options.method, "GET");

    assert.equal(
        requests[0].options.headers.Authorization,
        "Bearer " + sessionToken
    );

    assert.equal(requests[0].options.mode, "same-origin");
    assert.equal(requests[0].options.credentials, "omit");
    assert.equal(requests[0].options.cache, "no-store");
    assert.equal(requests[0].options.redirect, "error");
    assert.equal(requests[0].options.body, undefined);

    assert.equal(
        result.profileElements["incident-catalog"].hidden,
        true
    );

    assert.equal(
        result.profileElements["incident-recovery"].hidden,
        false
    );
});

test("Recovery displays valid and invalid records",
async () => {
    const result = await runWorkspaceFrontend();

    await openSyntheticRecovery(result);

    const ui = result.profileElements;

    assert.equal(
        ui["incident-recovery-content"].hidden,
        false
    );

    assert.equal(
        ui["incident-recovery-list"].children.length,
        2
    );

    assert.match(
        recoveryText(ui["incident-recovery-current"]),
        /9007199254740993/
    );

    assert.match(
        recoveryText(ui["incident-recovery-list"]),
        /invalid_record/
    );

    assert.match(
        recoveryText(ui["incident-recovery-list"]),
        /Earlier Investigation/
    );
});

test("Recovery rejects mismatched investigation identity",
async () => {
    const result = await runWorkspaceFrontend();

    const data = syntheticRecoveryInspection();

    data.incident_id =
        "00000000-0000-4000-8000-000000000002";

    await openSyntheticRecovery(
        result,
        createResponse(200, data)
    );

    const ui = result.profileElements;

    assert.equal(
        ui["incident-recovery-content"].hidden,
        true
    );

    assert.equal(
        ui["incident-recovery-error"].hidden,
        false
    );
});

test("Recovery rejects malformed candidate digest",
async () => {
    const result = await runWorkspaceFrontend();

    const data = syntheticRecoveryInspection();

    data.candidates[0].sha256 = "invalid";

    await openSyntheticRecovery(
        result,
        createResponse(200, data)
    );

    assert.equal(
        result.profileElements["incident-recovery-content"].hidden,
        true
    );

    assert.equal(
        result.profileElements["incident-recovery-error"].hidden,
        false
    );
});

test("Recovery displays missing current record",
async () => {
    const result = await runWorkspaceFrontend();

    const data = syntheticRecoveryInspection();

    data.current = {
        filename: "incident.json",
        kind: "current",
        valid: false,
        problem: "file_missing"
    };

    await openSyntheticRecovery(
        result,
        createResponse(200, data)
    );

    const ui = result.profileElements;

    assert.equal(
        ui["incident-recovery-content"].hidden,
        false
    );

    assert.match(
        recoveryText(ui["incident-recovery-current"]),
        /file_missing/
    );

    assert.equal(
        ui["incident-recovery-list"].children.length,
        2
    );
});

test("Recovery reports identity conflicts",
async () => {
    const result = await runWorkspaceFrontend();

    await openSyntheticRecovery(
        result,
        createResponse(409, {
            code: "identity_conflict"
        })
    );

    const ui = result.profileElements;

    assert.equal(
        ui["incident-recovery-content"].hidden,
        true
    );

    assert.match(
        ui["incident-recovery-error"].textContent,
        /identity is ambiguous/
    );
});

test("Recovery clears information on session expiration",
async () => {
    const result = await runWorkspaceFrontend();

    await openSyntheticRecovery(result);

    result.queueResponse(createResponse(401, {}));

    await result.runNextTimer();

    assertLocked(result);

    const ui = result.profileElements;

    assert.equal(ui["incident-recovery"].hidden, true);
    assert.equal(ui["incident-recovery-id"].textContent, "");
    assert.equal(ui["incident-recovery-list"].children.length, 0);
    assert.equal(ui["incident-recovery-current"].children.length, 0);
});

test("Recovery ignores delayed inspection after session expiration",
async () => {
    const result = await runWorkspaceFrontend();

    let resolveInspection;

    result.queueResponse(new Promise(resolve => {
        resolveInspection = resolve;
    }));

    const inspection =
        recoveryOpenButton(result).dispatch("click");

    result.queueResponse(createResponse(401, {}));

    await result.runNextTimer();

    resolveInspection(
        createResponse(200, syntheticRecoveryInspection())
    );

    await inspection;

    assertLocked(result);

    const ui = result.profileElements;

    assert.equal(ui["incident-recovery"].hidden, true);
    assert.equal(ui["incident-recovery-list"].children.length, 0);
    assert.equal(ui["incident-recovery-current"].children.length, 0);
});

test("Recovery opens investigations requiring recovery",
async () => {
    const result = await runCatalogFrontend([
        syntheticCatalogEntry({
            state: "recovery_required"
        })
    ]);

    const data = syntheticRecoveryInspection();

    data.current = {
        filename: "incident.json",
        kind: "current",
        valid: false,
        problem: "file_missing"
    };

    await openSyntheticRecovery(
        result,
        createResponse(200, data)
    );

    const ui = result.profileElements;

    assert.equal(recoveryRequests(result).length, 1);
    assert.equal(ui["incident-workspace"].hidden, true);
    assert.equal(ui["incident-recovery"].hidden, false);
    assert.equal(ui["incident-recovery-content"].hidden, false);
});

test("Recovery refresh replaces previously inspected records",
async () => {
    const result = await runWorkspaceFrontend();

    await openSyntheticRecovery(result);

    const data = syntheticRecoveryInspection();
    data.candidates = [];

    result.queueResponse(createResponse(200, data));

    const ui = result.profileElements;

    await ui["incident-recovery-refresh"].dispatch("click");

    assert.equal(recoveryRequests(result).length, 2);
    assert.equal(ui["incident-recovery-list"].children.length, 0);

    assert.match(
        ui["incident-recovery-status"].textContent,
        /0 recovery files/
    );
});

test("Recovery rejects duplicate candidate filenames",
async () => {
    const result = await runWorkspaceFrontend();

    const data = syntheticRecoveryInspection();

    data.candidates.push({
        ...data.candidates[0]
    });

    await openSyntheticRecovery(
        result,
        createResponse(200, data)
    );

    const ui = result.profileElements;

    assert.equal(ui["incident-recovery-content"].hidden, true);
    assert.equal(ui["incident-recovery-error"].hidden, false);
    assert.equal(ui["incident-recovery-list"].children.length, 0);
});

test("Recovery renders historical titles as literal text",
async () => {
    const result = await runWorkspaceFrontend();

    const data = syntheticRecoveryInspection();

    const literal = "<img src=x onerror=alert(1)>";

    data.candidates[0].title = literal;

    await openSyntheticRecovery(
        result,
        createResponse(200, data)
    );

    assert.ok(
        recoveryText(
            result.profileElements["incident-recovery-list"]
        ).includes(literal)
    );
});

test("Recovery returns to refreshed investigation catalog",
async () => {
    const result = await runWorkspaceFrontend();

    await openSyntheticRecovery(result);

    result.queueResponse(createResponse(200, {
        incidents: [syntheticCatalogEntry()]
    }));

    const ui = result.profileElements;

    await ui["incident-recovery-back"].dispatch("click");

    assert.equal(ui["incident-catalog"].hidden, false);
    assert.equal(ui["incident-recovery"].hidden, true);
    assert.equal(ui["incident-recovery-id"].textContent, "");
    assert.equal(ui["incident-recovery-list"].children.length, 0);
});

test("Recovery failed refresh clears stale inspection results",
async () => {
    const result = await runWorkspaceFrontend();

    await openSyntheticRecovery(result);

    result.queueResponse(createResponse(503, {}));

    const ui = result.profileElements;

    await ui["incident-recovery-refresh"].dispatch("click");

    assert.equal(ui["incident-recovery-content"].hidden, true);
    assert.equal(ui["incident-recovery-error"].hidden, false);
    assert.equal(ui["incident-recovery-list"].children.length, 0);
    assert.equal(ui["incident-recovery-current"].children.length, 0);
    assert.equal(ui["incident-recovery-refresh"].disabled, false);
});

test("Interface HTML contains required recovery elements",
() => {
    const html = fs.readFileSync(
        path.join(
            __dirname,
            "../../internal/server/web/index.html"
        ),
        "utf8"
    );

    const ids = Array.from(
        html.matchAll(/\bid\s*=\s*["']([^"']+)["']/g),
        match => match[1]
    );

    const required = [
        "incident-recovery",
        "incident-recovery-title",
        "incident-recovery-back",
        "incident-recovery-refresh",
        "incident-recovery-id",
        "incident-recovery-status",
        "incident-recovery-error",
        "incident-recovery-content",
        "incident-recovery-current",
        "incident-recovery-list"
    ];

    for (const id of required) {
        assert.equal(
            ids.filter(value => value === id).length,
            1,
            "Missing or duplicate HTML element: " + id
        );
    }
});

test("Interface HTML contains directly referenced controller elements",
() => {
    const directory = path.join(
        __dirname,
        "../../internal/server/web"
    );

    const html = fs.readFileSync(
        path.join(directory, "index.html"),
        "utf8"
    );

    const ids = new Set(
        Array.from(
            html.matchAll(/\bid\s*=\s*["']([^"']+)["']/g),
            match => match[1]
        )
    );

    for (const filename of ["app.js", "incidents.js"]) {
        const source = fs.readFileSync(
            path.join(directory, filename),
            "utf8"
        );

        const references = Array.from(
            source.matchAll(
                /getElementById\(\s*["']([^"']+)["']\s*\)/g
            ),
            match => match[1]
        );

        assert.ok(references.length > 0);

        for (const id of references) {
            assert.ok(
                ids.has(id),
                filename + " references missing HTML ID: " + id
            );
        }
    }
});

function restorationRequests(result) {
    return result.requests.filter(request =>
        request.url ===
            "/api/incidents/" + workspaceTestID + "/restore"
    );
}

function restorationSelectButton(result) {
    const item =
        result.profileElements["incident-recovery-list"]
            .children[0];

    const button = item.children.find(child =>
        child.textContent === "Select for Restoration"
    );

    assert.ok(button, "Restoration selection unavailable");

    return button;
}

async function runRestorationFrontend() {
    const result = await runWorkspaceFrontend();

    await openSyntheticRecovery(result);

    return result;
}

async function approveRestoration(result) {
    await restorationSelectButton(result).dispatch("click");

    const ui = result.profileElements;

    ui["incident-restore-approval"].checked = true;

    await ui["incident-restore-approval"].dispatch("change");
}

function syntheticRestorationSuccess() {
    const data = syntheticWorkspaceRecord();

    data.record.revision = 9007199254740994;
    data.revision_exact = "9007199254740994";
    data.version_token = "d".repeat(64);

    data.record.metadata.title = "Earlier Investigation";
    data.record.metadata.case_number = "";

    data.record.updated_at = "2026-11-30T02:00:00Z";

    data.source_revision_exact = "9007199254740992";
    data.original_preserved = true;

    data.maintenance = {
        removed: 0,
        retained: 3,
        skipped: false
    };

    return createResponse(200, data);
}

test("Interface HTML contains required restoration elements",
() => {
    const html = fs.readFileSync(
        path.join(
            __dirname,
            "../../internal/server/web/index.html"
        ),
        "utf8"
    );

    const ids = Array.from(
        html.matchAll(/\bid\s*=\s*["']([^"']+)["']/g),
        match => match[1]
    );

    for (const id of [
        "incident-restore-panel",
        "incident-restore-title",
        "incident-restore-selection",
        "incident-restore-approval",
        "incident-restore-cancel",
        "incident-restore-submit"
    ]) {
        assert.equal(
            ids.filter(value => value === id).length,
            1,
            "Missing or duplicate restoration element: " + id
        );
    }
});

test("Restoration requires explicit approval",
async () => {
    const result = await runRestorationFrontend();
    const ui = result.profileElements;

    await restorationSelectButton(result).dispatch("click");

    assert.equal(ui["incident-restore-panel"].hidden, false);
    assert.equal(ui["incident-restore-submit"].disabled, true);

    await ui["incident-restore-submit"].dispatch("click");

    assert.equal(restorationRequests(result).length, 0);
});

test("Restoration submits authenticated hash-bound request",
async () => {
    const result = await runRestorationFrontend();

    await approveRestoration(result);

    result.queueResponse(syntheticRestorationSuccess());

    await result.profileElements[
        "incident-restore-submit"
    ].dispatch("click");

    const requests = restorationRequests(result);

    assert.equal(requests.length, 1);

    const request = requests[0];

    assert.equal(request.options.method, "POST");

    assert.equal(
        request.options.headers.Authorization,
        "Bearer " + sessionToken
    );

    assert.equal(request.options.mode, "same-origin");
    assert.equal(request.options.credentials, "omit");
    assert.equal(request.options.cache, "no-store");
    assert.equal(request.options.redirect, "error");

    assert.deepEqual(
        JSON.parse(request.options.body),
        {
            confirm_restore: true,
            kind: "snapshot",
            filename: "revision-9007199254740992.json",
            sha256: "b".repeat(64),
            current_sha256: "a".repeat(64),
            current_problem: ""
        }
    );
});

test("Restoration success displays new authoritative revision",
async () => {
    const result = await runRestorationFrontend();

    await approveRestoration(result);

    result.queueResponse(syntheticRestorationSuccess());

    const ui = result.profileElements;

    await ui["incident-restore-submit"].dispatch("click");

    assert.match(
        ui["incident-recovery-status"].textContent,
        /9007199254740994/
    );

    assert.match(
        ui["incident-recovery-status"].textContent,
        /Original record preserved/
    );

    assert.equal(ui["incident-restore-panel"].hidden, true);
    assert.equal(ui["incident-recovery-content"].hidden, true);
    assert.equal(ui["incident-recovery-refresh"].disabled, false);
});

test("Restoration excludes invalid recovery candidates",
async () => {
    const result = await runRestorationFrontend();

    const invalid =
        result.profileElements["incident-recovery-list"]
            .children[1];

    assert.equal(
        invalid.children.some(child =>
            child.textContent === "Select for Restoration"
        ),
        false
    );
});

test("Restoration excludes unsafe current record states",
async () => {
    const result = await runWorkspaceFrontend();

    const data = syntheticRecoveryInspection();

    data.current = {
        filename: "incident.json",
        kind: "current",
        valid: false,
        problem: "not_regular_file"
    };

    await openSyntheticRecovery(
        result,
        createResponse(200, data)
    );

    const item =
        result.profileElements["incident-recovery-list"]
            .children[0];

    assert.equal(
        item.children.some(child =>
            child.textContent === "Select for Restoration"
        ),
        false
    );
});

test("Restoration cancellation clears approval",
async () => {
    const result = await runRestorationFrontend();

    await approveRestoration(result);

    const ui = result.profileElements;

    await ui["incident-restore-cancel"].dispatch("click");

    assert.equal(ui["incident-restore-panel"].hidden, true);
    assert.equal(ui["incident-restore-approval"].checked, false);
    assert.equal(ui["incident-restore-submit"].disabled, true);

    await ui["incident-restore-submit"].dispatch("click");

    assert.equal(restorationRequests(result).length, 0);
});

test("Restoration refresh invalidates previous approval",
async () => {
    const result = await runRestorationFrontend();

    await approveRestoration(result);

    result.queueResponse(createResponse(
        200, syntheticRecoveryInspection()
    ));

    const ui = result.profileElements;

    await ui["incident-recovery-refresh"].dispatch("click");

    assert.equal(ui["incident-restore-approval"].checked, false);
    assert.equal(ui["incident-restore-panel"].hidden, true);

    await ui["incident-restore-submit"].dispatch("click");

    assert.equal(restorationRequests(result).length, 0);
});

test("Restoration conflict requires renewed inspection",
async () => {
    const result = await runRestorationFrontend();

    await approveRestoration(result);

    result.queueResponse(createResponse(409, {
        code: "recovery_current_changed"
    }));

    const ui = result.profileElements;

    await ui["incident-restore-submit"].dispatch("click");

    assert.equal(restorationRequests(result).length, 1);
    assert.equal(ui["incident-recovery-content"].hidden, true);
    assert.equal(ui["incident-restore-panel"].hidden, true);

    assert.match(
        ui["incident-recovery-error"].textContent,
        /Inspect recovery files again/
    );

    await ui["incident-restore-submit"].dispatch("click");

    assert.equal(restorationRequests(result).length, 1);
});

test("Restoration uncertainty prevents automatic retry",
async () => {
    const result = await runRestorationFrontend();

    await approveRestoration(result);

    result.queueResponse(
        new Error("Lost restoration response")
    );

    const ui = result.profileElements;

    await ui["incident-restore-submit"].dispatch("click");

    assert.equal(restorationRequests(result).length, 1);
    assert.equal(ui["incident-recovery-content"].hidden, true);

    assert.match(
        ui["incident-recovery-error"].textContent,
        /outcome is unconfirmed/
    );

    await ui["incident-restore-submit"].dispatch("click");

    assert.equal(restorationRequests(result).length, 1);
    assert.deepEqual(result.pendingTimers(), [30000]);
});

test("Restoration prevents overlapping requests and navigation",
async () => {
    const result = await runRestorationFrontend();

    await approveRestoration(result);

    let resolveRestore;

    result.queueResponse(new Promise(resolve => {
        resolveRestore = resolve;
    }));

    const ui = result.profileElements;

    const request =
        ui["incident-restore-submit"].dispatch("click");

    assert.equal(ui["incident-recovery-back"].disabled, true);
    assert.equal(ui["incident-recovery-refresh"].disabled, true);

    await ui["incident-restore-submit"].dispatch("click");
    await ui["incident-recovery-back"].dispatch("click");
    await ui["incident-recovery-refresh"].dispatch("click");

    assert.equal(restorationRequests(result).length, 1);
    assert.equal(recoveryRequests(result).length, 1);
    assert.equal(ui["incident-recovery"].hidden, false);

    resolveRestore(syntheticRestorationSuccess());

    await request;

    assert.equal(ui["incident-recovery-back"].disabled, false);
});

test("Restoration ignores delayed response after session expiration",
async () => {
    const result = await runRestorationFrontend();

    await approveRestoration(result);

    let resolveRestore;

    result.queueResponse(new Promise(resolve => {
        resolveRestore = resolve;
    }));

    const ui = result.profileElements;

    const request =
        ui["incident-restore-submit"].dispatch("click");

    result.queueResponse(createResponse(401, {}));

    await result.runNextTimer();

    resolveRestore(syntheticRestorationSuccess());

    await request;

    assertLocked(result);

    assert.equal(ui["incident-recovery"].hidden, true);
    assert.equal(ui["incident-restore-panel"].hidden, true);
    assert.equal(ui["incident-restore-selection"].textContent, "");
    assert.equal(ui["incident-restore-approval"].checked, false);
    assert.equal(ui["incident-recovery-list"].children.length, 0);
});

test("Restoration supports missing current record",
async () => {
    const result = await runWorkspaceFrontend();

    const inspection = syntheticRecoveryInspection();

    inspection.current = {
        filename: "incident.json",
        kind: "current",
        valid: false,
        problem: "file_missing"
    };

    await openSyntheticRecovery(
        result,
        createResponse(200, inspection)
    );

    await approveRestoration(result);

    const data = await syntheticRestorationSuccess().json();

    data.original_preserved = false;

    result.queueResponse(createResponse(200, data));

    await result.profileElements[
        "incident-restore-submit"
    ].dispatch("click");

    const requests = restorationRequests(result);

    assert.equal(requests.length, 1);

    const payload = JSON.parse(requests[0].options.body);

    assert.equal(payload.current_sha256, "");
    assert.equal(payload.current_problem, "file_missing");

    assert.match(
        result.profileElements[
            "incident-recovery-status"
        ].textContent,
        /No original record was available/
    );
});

test("Restoration supports valid pending recovery candidates",
async () => {
    const result = await runWorkspaceFrontend();

    const inspection = syntheticRecoveryInspection();

    inspection.candidates[0].kind = "pending";

    inspection.candidates[0].filename =
        ".pending-00000000-0000-4000-8000-000000000002.json";

    inspection.candidates[0].revision_exact =
        "9007199254740995";

    await openSyntheticRecovery(
        result,
        createResponse(200, inspection)
    );

    await approveRestoration(result);

    const data = await syntheticRestorationSuccess().json();

    data.source_revision_exact = "9007199254740995";
    data.revision_exact = "9007199254740996";
    data.record.revision = 9007199254740996;

    result.queueResponse(createResponse(200, data));

    await result.profileElements[
        "incident-restore-submit"
    ].dispatch("click");

    const requests = restorationRequests(result);

    assert.equal(requests.length, 1);

    const payload = JSON.parse(requests[0].options.body);

    assert.equal(payload.kind, "pending");

    assert.match(
        result.profileElements[
            "incident-recovery-status"
        ].textContent,
        /9007199254740996/
    );
});

test("Restoration reports recovery maintenance warnings",
async () => {
    const result = await runRestorationFrontend();

    await approveRestoration(result);

    const data = await syntheticRestorationSuccess().json();

    data.maintenance.skipped = true;
    data.maintenance.warning = "Retention unavailable";

    result.queueResponse(createResponse(200, data));

    await result.profileElements[
        "incident-restore-submit"
    ].dispatch("click");

    const status = result.profileElements[
        "incident-recovery-status"
    ].textContent;

    assert.match(status, /Restoration completed/);
    assert.match(status, /Recovery maintenance requires review/);
});

test("Restoration rejects unexpected source revision",
async () => {
    const result = await runRestorationFrontend();

    await approveRestoration(result);

    const data = await syntheticRestorationSuccess().json();

    data.source_revision_exact = "9007199254740991";

    result.queueResponse(createResponse(200, data));

    const ui = result.profileElements;

    await ui["incident-restore-submit"].dispatch("click");

    assert.match(
        ui["incident-recovery-error"].textContent,
        /outcome is unconfirmed/
    );

    assert.equal(ui["incident-recovery-content"].hidden, true);
    assert.equal(restorationRequests(result).length, 1);
});

test("Restoration rejects non-increasing authoritative revision",
async () => {
    const result = await runRestorationFrontend();

    await approveRestoration(result);

    const data = await syntheticRestorationSuccess().json();

    data.revision_exact = "9007199254740993";
    data.record.revision = 9007199254740992;

    result.queueResponse(createResponse(200, data));

    const ui = result.profileElements;

    await ui["incident-restore-submit"].dispatch("click");

    assert.match(
        ui["incident-recovery-error"].textContent,
        /outcome is unconfirmed/
    );

    assert.equal(restorationRequests(result).length, 1);
});

test("Restoration rejects missing original preservation",
async () => {
    const result = await runRestorationFrontend();

    await approveRestoration(result);

    const data = await syntheticRestorationSuccess().json();

    data.original_preserved = false;

    result.queueResponse(createResponse(200, data));

    const ui = result.profileElements;

    await ui["incident-restore-submit"].dispatch("click");

    assert.match(
        ui["incident-recovery-error"].textContent,
        /outcome is unconfirmed/
    );
});

test("Restoration blocks settings navigation while pending",
async () => {
    const result = await runRestorationFrontend();

    await approveRestoration(result);

    let resolveRestore;

    result.queueResponse(new Promise(resolve => {
        resolveRestore = resolve;
    }));

    const ui = result.profileElements;

    const request =
        ui["incident-restore-submit"].dispatch("click");

    try {
        await result.openSettings();

        assert.equal(
            ui["incident-recovery"].hidden,
            false
        );

        assert.equal(
            ui["incident-recovery-back"].disabled,
            true
        );

        assert.equal(restorationRequests(result).length, 1);
    } finally {
        resolveRestore(syntheticRestorationSuccess());
        await request;
    }
});

test("Restoration uncertainty requires fresh explicit approval",
async () => {
    const result = await runRestorationFrontend();

    await approveRestoration(result);

    result.queueResponse(
        new Error("Lost restoration response")
    );

    const ui = result.profileElements;

    await ui["incident-restore-submit"].dispatch("click");

    result.queueResponse(createResponse(
        200, syntheticRecoveryInspection()
    ));

    await ui["incident-recovery-refresh"].dispatch("click");

    assert.match(
        ui["incident-recovery-status"].textContent,
        /Previous restoration outcome was uncertain/
    );

    assert.equal(ui["incident-restore-approval"].checked, false);
    assert.equal(ui["incident-restore-submit"].disabled, true);

    await restorationSelectButton(result).dispatch("click");
    await ui["incident-restore-submit"].dispatch("click");

    assert.equal(restorationRequests(result).length, 1);
});
