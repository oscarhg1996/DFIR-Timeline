"use strict";

(() => {
    const applicationStatus = document.getElementById(
        "application-status"
    );

    const sessionStatus = document.getElementById(
        "session-status"
    );

    const workspaceStatus = document.querySelector(
        ".notice h3"
    );

    const notice = document.querySelector(".notice");

    const SESSION_STORAGE_KEY = "dfir-timeline.session-token";

    let sessionToken = null;

    const SESSION_CHECK_INTERVAL = 30000;

    let sessionMonitor = null;

    const ACTIVITY_INTERVAL = 60000;

    const ACTIVITY_EVENTS = [
        "pointerdown",
        "keydown",
        "input",
        "wheel"
    ];

    let activityTracking = false;
    let activityPending = false;
    let lastActivityNotification = null;

    function startActivityTracking() {
        if (activityTracking || sessionToken === null) {
            return;
        }

        for (const eventName of ACTIVITY_EVENTS) {
            document.addEventListener(
                eventName,
                recordInvestigatorActivity,
                { capture: true, passive: true }
            );
        }

        activityTracking = true;
    }

    function stopActivityTracking() {
        if (activityTracking) {
            for (const eventName of ACTIVITY_EVENTS) {
                document.removeEventListener(
                    eventName,
                    recordInvestigatorActivity,
                    true
                );
            }
        }

        activityTracking = false;
        lastActivityNotification = null;
    }

    async function recordInvestigatorActivity(event) {
        if (
            !activityTracking ||
            sessionToken === null ||
            event.isTrusted !== true ||
            document.visibilityState !== "visible" ||
            activityPending
        ) {
            return;
        }

        const now = window.performance.now();

        if (
            lastActivityNotification !== null &&
            now - lastActivityNotification < ACTIVITY_INTERVAL
        ) {
            return;
        }

        const activeToken = sessionToken;

        activityPending = true;
        lastActivityNotification = now;

        try {
            const response = await fetch(
                "/api/session/activity",
                {
                    method: "POST",
                    mode: "same-origin",
                    credentials: "omit",
                    cache: "no-store",
                    redirect: "error",
                    referrerPolicy: "no-referrer",
                    signal: AbortSignal.timeout(10000),
                    headers: {
                        "Authorization": "Bearer " + activeToken
                    }
                }
            );

            if (sessionToken !== activeToken) {
                return;
            }

            if (response.status !== 204) {
                lockWorkspace(
                    "Session expired or unavailable. Restart the application to authenticate."
                );
            }
        } catch {
            if (sessionToken === activeToken) {
                lockWorkspace(
                    "Unable to verify session activity. Restart the application."
                );
            }
        } finally {
            activityPending = false;
        }
    }

    function stopSessionMonitoring() {
        if (sessionMonitor !== null) {
            window.clearTimeout(sessionMonitor);
            sessionMonitor = null;
        }
    }

    function startSessionMonitoring() {
        stopSessionMonitoring();

        if (sessionToken === null) {
            return;
        }

        sessionMonitor = window.setTimeout(
            monitorSession,
            SESSION_CHECK_INTERVAL
        );
    }

    async function monitorSession() {
        sessionMonitor = null;

        if (sessionToken === null) {
            return;
        }

        const monitoredToken = sessionToken;

        let verified = false;

        try {
            verified = await verifySession();
        } catch {
            verified = false;
        }

        if (sessionToken !== monitoredToken) {
            return;
        }

        if (!verified) {
            lockWorkspace(
                "Session expired or unavailable. Restart the application to authenticate."
            );
            return;
        }

        startSessionMonitoring();
    }

    function clearStoredSession() {
        try {
            window.sessionStorage.removeItem(
                SESSION_STORAGE_KEY
            );

            return true;
        } catch {
            return false;
        }
    }

    function readStoredSession() {
        try {
            const token = window.sessionStorage.getItem(
                SESSION_STORAGE_KEY
            );

            if (token === null) {
                return null;
            }

            if (!isValidCredential(token)) {
                clearStoredSession();
                return null;
            }

            return token;
        } catch {
            return null;
        }
    }

    function storeSession(token) {
        if (!isValidCredential(token)) {
            return false;
        }

        try {
            window.sessionStorage.setItem(
                SESSION_STORAGE_KEY,
                token
            );

            return true;
        } catch {
            return false;
        }
    }

    function lockWorkspace(message) {
        stopActivityTracking();
        stopSessionMonitoring();
        clearStoredSession();
        sessionToken = null;

        sessionStatus.textContent = "Not authenticated";
        workspaceStatus.textContent = "Workspace locked";
        applicationStatus.textContent = message;

        sessionStatus.classList.remove("authenticated");
        notice.classList.remove("authenticated");
    }

    function unlockWorkspace() {
        sessionStatus.textContent = "Authenticated";
        workspaceStatus.textContent = "Workspace unlocked";

        applicationStatus.textContent =
            "Application session successfully authenticated and verified.";

        sessionStatus.classList.add("authenticated");
        notice.classList.add("authenticated");

        startActivityTracking();

        startSessionMonitoring();
    }

    function isValidCredential(value) {
        return typeof value === "string" &&
            value.length === 43 &&
            /^[A-Za-z0-9_-]{42}[AEIMQUYcgkosw048]$/.test(value);
    }

    async function verifySession() {
        const response = await fetch(
            "/api/session/status",
            {
                method: "GET",
                mode: "same-origin",
                credentials: "omit",
                cache: "no-store",
                redirect: "error",
                referrerPolicy: "no-referrer",
                signal: AbortSignal.timeout(10000),
                headers: {
                    "Authorization": "Bearer " + sessionToken
                }
            }
        );

        if (response.status !== 200) {
            return false;
        }

        const status = await response.json();

        return !!status && status.authenticated === true;
    }

    async function restoreSession() {
        sessionToken = readStoredSession();

        if (sessionToken === null) {
            lockWorkspace(
                "Session authentication is required. Restart the application to authenticate."
            );
            return;
        }

        applicationStatus.textContent =
            "Verifying existing session...";

        try {
            if (!await verifySession()) {
                lockWorkspace(
                    "Session expired or invalid. Restart the application."
                );
                return;
            }

            unlockWorkspace();

        } catch {
            lockWorkspace(
                "Unable to verify existing session. Restart the application."
            );
        }
    }

    async function authenticate() {
        let fragment = window.location.hash;

        if (fragment !== "") {
            try {
                window.history.replaceState(
                    null,
                    "",
                    window.location.pathname +
                        window.location.search
                );
            } catch {
                lockWorkspace(
                    "Unable to remove launch credential. Restart the application."
                );
                return;
            }
        }

        if (fragment === "") {
            await restoreSession();
            return;
        }

        clearStoredSession();

        const prefix = "#launch_token=";

        if (!fragment.startsWith(prefix)) {
            lockWorkspace("Invalid application launch.");
            return;
        }

        let launchToken = fragment.slice(prefix.length);
        fragment = "";

        if (!isValidCredential(launchToken)) {
            lockWorkspace("Invalid application launch credential.");
            return;
        }

        applicationStatus.textContent =
            "Establishing authenticated session...";

        try {
            const exchangeResponse = await fetch(
                "/api/session/exchange",
                {
                    method: "POST",
                    mode: "same-origin",
                    credentials: "omit",
                    cache: "no-store",
                    redirect: "error",
                    referrerPolicy: "no-referrer",
                    signal: AbortSignal.timeout(10000),
                    headers: {
                        "Content-Type": "application/json"
                    },
                    body: JSON.stringify({
                        launch_token: launchToken
                    })
                }
            );

            launchToken = "";

            if (exchangeResponse.status !== 200) {
                lockWorkspace(
                    "Session authentication failed. Restart the application."
                );
                return;
            }

            const exchange = await exchangeResponse.json();

            if (
                !exchange ||
                !isValidCredential(exchange.session_token)
            ) {
                lockWorkspace(
                    "Invalid session response. Restart the application."
                );
                return;
            }

            sessionToken = exchange.session_token;
            exchange.session_token = null;

            if (!await verifySession()) {
                lockWorkspace(
                    "Session verification failed. Restart the application."
                );
                return;
            }

            const stored = storeSession(sessionToken);

            unlockWorkspace();

            if (!stored) {
                applicationStatus.textContent =
                    "Authenticated. Session recovery is unavailable because browser storage could not be written.";
            }

        } catch {
            lockWorkspace(
                "Unable to establish an authenticated session. Restart the application."
            );
        } finally {
            launchToken = "";
        }
    }

    if (
        !applicationStatus ||
        !sessionStatus ||
        !workspaceStatus ||
        !notice
    ) {
        return;
    }

    authenticate();
})();
