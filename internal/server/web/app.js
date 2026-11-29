"use strict";

(() => {
    const applicationStatus = document.getElementById(
        "application-status"
    );

    const sessionStatus = document.getElementById(
        "session-status"
    );

    if (!applicationStatus || !sessionStatus) {
        return;
    }

    applicationStatus.textContent =
        "Application interface loaded. Session authentication is required.";

    sessionStatus.textContent = "Not authenticated";
})();
