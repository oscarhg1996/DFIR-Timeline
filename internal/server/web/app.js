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

    let sessionToken = null;

    function lockWorkspace(message) {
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
    }

    function isValidCredential(value) {
        return typeof value === "string" &&
            value.length === 43 &&
            /^[A-Za-z0-9_-]{42}[AEIMQUYcgkosw048]$/.test(value);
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
            lockWorkspace(
                "Session authentication is required. Restart the application to authenticate."
            );
            return;
        }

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

            const statusResponse = await fetch(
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

            if (statusResponse.status !== 200) {
                lockWorkspace(
                    "Session verification failed. Restart the application."
                );
                return;
            }

            const status = await statusResponse.json();

            if (!status || status.authenticated !== true) {
                lockWorkspace("Session could not be verified.");
                return;
            }

            unlockWorkspace();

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
