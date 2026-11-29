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

    return {
        textContent: text,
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
    const sessionStorage = forbiddenStorage("sessionStorage");

    const document = {
        getElementById(id) {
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

    const window = {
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
        location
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

