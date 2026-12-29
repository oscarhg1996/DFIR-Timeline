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
    let incidentCatalog = null;
    let huntWorkspace = null;
    let selectedWorkspace = "incidents";

    const workspaceNavigation = {
        incidents: document.getElementById("workspace-incidents"),
        hunts: document.getElementById("workspace-hunts")
    };

    const profileUI = {
        setup: document.getElementById("profile-setup"),
        form: document.getElementById("profile-form"),
        firstName: document.getElementById("first-name"),
        lastName: document.getElementById("last-name"),
        pin: document.getElementById("profile-pin"),
        confirmPIN: document.getElementById("confirm-pin"),
        showPIN: document.getElementById("show-pin"),
        error: document.getElementById("profile-error"),
        submit: document.getElementById("profile-submit"),
        workspace: document.getElementById("investigator-workspace"),
        investigator: document.getElementById("investigator-name")
    };

    const settingsUI = {
        open: document.getElementById("settings-open"),
        close: document.getElementById("settings-close"),
        section: document.getElementById("investigator-settings"),
        nameForm: document.getElementById("settings-name-form"),
        pinForm: document.getElementById("settings-pin-form"),
        firstName: document.getElementById("settings-first-name"),
        lastName: document.getElementById("settings-last-name"),
        currentPIN: document.getElementById("settings-current-pin"),
        newPIN: document.getElementById("settings-new-pin"),
        confirmPIN: document.getElementById("settings-confirm-pin"),
        showPIN: document.getElementById("settings-show-pin"),
        nameSubmit: document.getElementById("settings-name-submit"),
        pinSubmit: document.getElementById("settings-pin-submit"),
        error: document.getElementById("settings-error"),
        success: document.getElementById("settings-success")
    };

    let currentInvestigator = null;
    let settingsPending = false;

    function clearSettingsPINs() {
        for (const field of [
            settingsUI.currentPIN,
            settingsUI.newPIN,
            settingsUI.confirmPIN
        ]) {
            field.value = "";
            field.type = "password";
        }

        settingsUI.showPIN.checked = false;
    }

    function clearSettingsMessages() {
        settingsUI.error.textContent = "";
        settingsUI.error.hidden = true;

        settingsUI.success.textContent = "";
        settingsUI.success.hidden = true;
    }

    function showSettingsError(message) {
        clearSettingsMessages();

        settingsUI.error.textContent = message;
        settingsUI.error.hidden = false;
    }

    function showSettingsSuccess(message) {
        clearSettingsMessages();

        settingsUI.success.textContent = message;
        settingsUI.success.hidden = false;
    }

    function setSettingsPending(pending) {
        settingsPending = pending;

        const disabled =
            pending || settingsUI.section.hidden;

        settingsUI.nameSubmit.disabled = disabled;
        settingsUI.pinSubmit.disabled = disabled;

        settingsUI.close.disabled = pending;
        settingsUI.open.disabled =
            pending || currentInvestigator === null;

        for (const field of [
            settingsUI.firstName,
            settingsUI.lastName,
            settingsUI.currentPIN,
            settingsUI.newPIN,
            settingsUI.confirmPIN,
            settingsUI.showPIN
        ]) {
            field.disabled = disabled;
        }
    }

    let storageSettings = null;

    function hideSettingsInterface() {
        storageSettings?.reset();
        settingsUI.section.hidden = true;

        settingsUI.firstName.value = "";
        settingsUI.lastName.value = "";

        clearSettingsPINs();
        clearSettingsMessages();

        setSettingsPending(false);
    }

    let diagnosticExportPending = false;
    let diagnosticExportGeneration = 0;

    const diagnosticButton =
        document.getElementById("diagnostics-export");

    const diagnosticStatus =
        document.getElementById("diagnostics-status");

    function resetDiagnosticExport() {
        diagnosticExportGeneration++;
        diagnosticExportPending = false;

        if (diagnosticButton) {
            diagnosticButton.disabled = false;
        }

        if (diagnosticStatus) {
            diagnosticStatus.textContent = "";
        }
    }

    async function exportDiagnostics() {
        if (!diagnosticButton ||
            !diagnosticStatus ||
            !sessionToken ||
            currentInvestigator === null ||
            settingsUI.section.hidden ||
            diagnosticExportPending) {
            return;
        }

        if (!window.confirm(
            "Export local diagnostic records to a ZIP file? " +
            "Nothing will be uploaded automatically."
        )) {
            return;
        }

        const token = sessionToken;
        const generation = ++diagnosticExportGeneration;

        const current = () =>
            sessionToken === token &&
            generation === diagnosticExportGeneration &&
            !settingsUI.section.hidden;

        diagnosticExportPending = true;
        diagnosticButton.disabled = true;

        diagnosticStatus.textContent =
            "Preparing diagnostic export...";

        try {
            const response = await profileRequest(
                "/api/diagnostics/export",
                "POST",
                { confirm: true }
            );

            if (!current()) return;

            if (!response.ok ||
                response.headers.get("Content-Type") !==
                    "application/zip") {
                throw new Error("Diagnostic export unavailable");
            }

            const blob = await response.blob();

            if (!current()) return;

            if (blob.size === 0 ||
                blob.size > 26 * 1024 * 1024) {
                throw new Error("Invalid diagnostic archive");
            }

            const url = URL.createObjectURL(blob);
            const link = document.createElement("a");

            try {
                link.href = url;
                link.download =
                    "DFIR-Timeline-Diagnostics.zip";

                document.body.append(link);
                link.click();

                diagnosticStatus.textContent =
                    "Diagnostic download initiated.";
            } finally {
                link.remove();
                setTimeout(
                    () => URL.revokeObjectURL(url),
                    1000
                );
            }

        } catch {
            if (current()) {
                diagnosticStatus.textContent =
                    "Unable to export diagnostic logs.";
            }
        } finally {
            if (generation === diagnosticExportGeneration) {
                diagnosticExportPending = false;
                diagnosticButton.disabled = false;
            }
        }
    }

    diagnosticButton?.addEventListener(
        "click", exportDiagnostics
    );

    function resetSettings() {
        resetDiagnosticExport();
        currentInvestigator = null;

        hideSettingsInterface();

        settingsUI.open.hidden = true;
        settingsUI.open.disabled = true;
    }

    function openSettings() {
        if (huntWorkspace?.isPending() ||
            huntWorkspace?.hasUnresolvedEdits()) {
            window.alert("Finish or cancel pending hunt changes first.");
            return;
        }
        if (incidentCatalog?.hasUnresolvedEdits()) {
            applicationStatus.textContent =
                "Resolve unsaved investigation edits before opening settings.";
            return;
        }
        if (incidentCatalog?.isCreationPending()) {
            applicationStatus.textContent =
                "Wait for investigation creation to finish.";
            return;
        }
        if (
            sessionToken === null ||
            currentInvestigator === null ||
            settingsPending ||
            !settingsUI.section.hidden
        ) {
            return;
        }

        clearSettingsPINs();
        clearSettingsMessages();

        settingsUI.firstName.value =
            currentInvestigator.first_name;

        settingsUI.lastName.value =
            currentInvestigator.last_name;

        incidentCatalog?.reset();
        huntWorkspace?.reset();
        profileUI.workspace.hidden = true;
        settingsUI.section.hidden = false;
        settingsUI.open.hidden = true;

        setSettingsPending(false);
        void storageSettings?.show();
    }

    function closeSettings() {
        resetDiagnosticExport();
        if (settingsPending || storageSettings?.isPending()) {
            return;
        }

        hideSettingsInterface();

        if (
            sessionToken !== null &&
            currentInvestigator !== null
        ) {
            profileUI.workspace.hidden = false;
            settingsUI.open.hidden = false;
            settingsUI.open.disabled = false;
            void showSelectedWorkspace();
        }
    }

    function canSubmitSettings() {
        return sessionToken !== null &&
            currentInvestigator !== null &&
            !settingsPending &&
            !settingsUI.section.hidden;
    }

    async function submitSettingsName(event) {
        event.preventDefault();

        if (!canSubmitSettings()) {
            return;
        }

        clearSettingsMessages();

        const firstName =
            settingsUI.firstName.value.trim();

        const lastName =
            settingsUI.lastName.value.trim();

        if (!firstName || !lastName) {
            showSettingsError(
                "Enter your first and last name."
            );
            return;
        }

        const activeToken = sessionToken;

        setSettingsPending(true);

        try {
            const response = await profileRequest(
                "/api/profile/name",
                "PUT",
                {
                    first_name: firstName,
                    last_name: lastName
                }
            );

            if (sessionToken !== activeToken) {
                return;
            }

            if (response.status === 401) {
                offerSessionRecovery();
                return;
            }

            if (response.status === 409) {
                lockWorkspace(
                    "Investigator profile unavailable. Restart the application."
                );
                return;
            }

            if (response.status !== 200) {
                showSettingsError(
                    "Unable to update investigator information."
                );
                return;
            }

            const data = await response.json();

            if (sessionToken !== activeToken) {
                return;
            }

            if (!validProfileResponse(data)) {
                throw new Error("Invalid settings response");
            }

            currentInvestigator = {
                first_name: data.investigator.first_name,
                last_name: data.investigator.last_name
            };

            profileUI.investigator.textContent =
                currentInvestigator.first_name + " " +
                currentInvestigator.last_name;

            settingsUI.firstName.value =
                currentInvestigator.first_name;

            settingsUI.lastName.value =
                currentInvestigator.last_name;

            showSettingsSuccess(
                "Investigator information saved."
            );

        } catch {
            if (sessionToken === activeToken) {
                showSettingsError(
                    "Unable to verify name update. Restart the application if needed."
                );
            }
        } finally {
            if (sessionToken === activeToken) {
                setSettingsPending(false);
            }
        }
    }

    async function submitSettingsPIN(event) {
        event.preventDefault();

        if (!canSubmitSettings()) {
            return;
        }

        clearSettingsMessages();

        let currentPIN = settingsUI.currentPIN.value;
        let newPIN = settingsUI.newPIN.value;
        let confirmPIN = settingsUI.confirmPIN.value;

        clearSettingsPINs();

        if (
            !/^[0-9]{4,12}$/.test(currentPIN) ||
            !/^[0-9]{4,12}$/.test(newPIN)
        ) {
            showSettingsError(
                "PINs must contain 4 to 12 digits."
            );
            return;
        }

        if (newPIN !== confirmPIN) {
            showSettingsError(
                "New PINs do not match."
            );
            return;
        }

        const activeToken = sessionToken;

        setSettingsPending(true);

        try {
            const response = await profileRequest(
                "/api/profile/pin",
                "PUT",
                {
                    current_pin: currentPIN,
                    new_pin: newPIN,
                    confirm_pin: confirmPIN
                }
            );

            if (sessionToken !== activeToken) {
                return;
            }

            if (response.status === 401) {
                offerSessionRecovery();
                return;
            }

            if (response.status === 403) {
                showSettingsError(
                    "Current PIN is incorrect or the request was forbidden."
                );
                return;
            }

            if (response.status === 409) {
                lockWorkspace(
                    "Investigator profile unavailable. Restart the application."
                );
                return;
            }

            if (response.status !== 204) {
                showSettingsError(
                    "Unable to confirm PIN update."
                );
                return;
            }

            showSettingsSuccess(
                "Application PIN updated successfully."
            );

        } catch {
            if (sessionToken === activeToken) {
                showSettingsError(
                    "Unable to confirm PIN update. The change may have been saved."
                );
            }
        } finally {
            currentPIN = "";
            newPIN = "";
            confirmPIN = "";

            if (sessionToken === activeToken) {
                clearSettingsPINs();
                setSettingsPending(false);
            }
        }
    }

    let profilePending = false;
    let profilePreviouslyLoaded = false;
    let recoveryPending = false;

    const unlockUI = {
        section: document.getElementById("session-unlock"),
        form: document.getElementById("unlock-form"),
        pin: document.getElementById("unlock-pin"),
        showPIN: document.getElementById("unlock-show-pin"),
        error: document.getElementById("unlock-error"),
        submit: document.getElementById("unlock-submit")
    };

    class SessionRejected extends Error {}

    function clearUnlockPIN() {
        unlockUI.pin.value = "";
        unlockUI.pin.type = "password";
        unlockUI.showPIN.checked = false;
    }

    function hideUnlockInterface() {
        clearUnlockPIN();

        unlockUI.section.hidden = true;
        unlockUI.submit.disabled = true;
        unlockUI.error.hidden = true;
        unlockUI.error.textContent = "";
    }

    function showUnlockError(message) {
        unlockUI.error.textContent = message;
        unlockUI.error.hidden = false;
    }

    function offerSessionRecovery() {
        lockWorkspace(
            "Session expired or unavailable."
        );

        if (!profilePreviouslyLoaded) {
            applicationStatus.textContent =
                "Session expired. Restart the application.";
            return;
        }

        unlockUI.section.hidden = false;
        unlockUI.submit.disabled = false;

        applicationStatus.textContent =
            "Session expired or unavailable. Enter your PIN to continue.";
    }

    async function submitUnlock(event) {
        event.preventDefault();

        if (
            recoveryPending ||
            sessionToken !== null ||
            unlockUI.section.hidden
        ) {
            clearUnlockPIN();
            return;
        }

        let pin = unlockUI.pin.value;

        clearUnlockPIN();

        unlockUI.error.hidden = true;

        if (!/^[0-9]{4,12}$/.test(pin)) {
            showUnlockError(
                "PIN must contain 4 to 12 digits."
            );
            return;
        }

        recoveryPending = true;
        unlockUI.submit.disabled = true;

        try {
            const response = await fetch(
                "/api/session/unlock",
                {
                    method: "POST",
                    mode: "same-origin",
                    credentials: "omit",
                    cache: "no-store",
                    redirect: "error",
                    referrerPolicy: "same-origin",
                    signal: AbortSignal.timeout(10000),
                    headers: {
                        "Content-Type": "application/json"
                    },
                    body: JSON.stringify({ pin })
                }
            );

            pin = "";

            if (response.status === 401) {
                showUnlockError(
                    "PIN rejected. Check your PIN and try again."
                );
                return;
            }

            if (response.status === 503) {
                showUnlockError(
                    "Recovery is already processing. Try again."
                );
                return;
            }

            if (response.status === 409) {
                lockWorkspace(
                    "Session recovery unavailable. Restart the application."
                );
                return;
            }

            if (response.status !== 200) {
                lockWorkspace(
                    "Unable to recover session. Restart the application."
                );
                return;
            }

            const result = await response.json();

            if (
                !result ||
                !isValidCredential(result.session_token)
            ) {
                lockWorkspace(
                    "Invalid recovery response. Restart the application."
                );
                return;
            }

            sessionToken = result.session_token;
            result.session_token = null;

            const recoveredToken = sessionToken;

            if (!await verifySession()) {
                lockWorkspace(
                    "Recovered session could not be verified. Restart the application."
                );
                return;
            }

            const stored = storeSession(sessionToken);

            await unlockWorkspace();

            if (
                !stored &&
                sessionToken === recoveredToken
            ) {
                applicationStatus.textContent =
                    "Authenticated. Browser session storage is unavailable.";
            }

        } catch {
            lockWorkspace(
                "Unable to complete session recovery. Restart the application."
            );
        } finally {
            pin = "";
            clearUnlockPIN();

            recoveryPending = false;

            if (
                sessionToken === null &&
                !unlockUI.section.hidden
            ) {
                unlockUI.submit.disabled = false;
            }
        }
    }

    function clearProfilePIN() {
        profileUI.pin.value = "";
        profileUI.confirmPIN.value = "";
        profileUI.pin.type = "password";
        profileUI.confirmPIN.type = "password";
        profileUI.showPIN.checked = false;
    }

    function hideProfileInterface() {
        profileUI.setup.hidden = true;
        profileUI.workspace.hidden = true;
        profileUI.investigator.textContent = "";
        profileUI.firstName.value = "";
        profileUI.lastName.value = "";
        profileUI.error.textContent = "";
        profileUI.error.hidden = true;
        profileUI.submit.disabled = true;

        clearProfilePIN();
    }

    function showProfileError(message) {
        profileUI.error.textContent = message;
        profileUI.error.hidden = false;
    }

    function validProfileResponse(data) {
        return !!data &&
            data.configured === true &&
            !!data.investigator &&
            typeof data.investigator.first_name === "string" &&
            typeof data.investigator.last_name === "string" &&
            data.investigator.first_name.trim().length > 0 &&
            data.investigator.last_name.trim().length > 0;
    }

    function showInvestigator(data) {
        if (!validProfileResponse(data)) {
            throw new Error("Invalid profile response");
        }

        hideProfileInterface();

        profileUI.investigator.textContent =
            data.investigator.first_name + " " +
            data.investigator.last_name;

        profileUI.workspace.hidden = false;
        profilePreviouslyLoaded = true;

        currentInvestigator = {
            first_name: data.investigator.first_name,
            last_name: data.investigator.last_name
        };

        settingsUI.open.hidden = false;
        settingsUI.open.disabled = false;

        workspaceStatus.textContent = "Workspace unlocked";
        applicationStatus.textContent =
            "Investigator profile loaded. Workspace ready.";

        void showSelectedWorkspace();
    }

    async function profileRequest(path, method, data) {
        const headers = {
            "Authorization": "Bearer " + sessionToken
        };

        const options = {
            method,
            mode: "same-origin",
            credentials: "omit",
            cache: "no-store",
            redirect: "error",
            referrerPolicy: "same-origin",
            signal: AbortSignal.timeout(
                method === "POST" &&
                /^\/api\/hunts\/[0-9a-f-]{36}\/activities\/[0-9a-f-]{36}\/evidence(?:\/[0-9a-f-]{36}\/(?:verify|download|remove))?$/.test(path)
                    ? 190000 :
                method === "POST" &&
                (
                    /^\/api\/incidents\/[0-9a-f-]{36}\/timeline\/export\/pdf$/.test(path) ||
                    /^\/api\/hunts\/[0-9a-f-]{36}\/export\/pdf$/.test(path)
                )
                    ? 50000
                    : 10000
            ),
            headers
        };

        if (data !== undefined) {
            if (typeof FormData !== "undefined" &&
                data instanceof FormData) {
                // The browser supplies the multipart boundary.
                options.body = data;
                options.signal = AbortSignal.timeout(190000);
            } else {
                headers["Content-Type"] = "application/json";
                if (typeof data === "string" &&
                    method === "POST" &&
                    /^\/api\/hunts\/[0-9a-f-]{36}\/intelligence\/import$/.test(path)) {
                    options.body = data;
                } else {
                    options.body = JSON.stringify(data);
                }
            }
        }

        return fetch(path, options);
    }

    async function loadInvestigatorProfile() {
        const activeToken = sessionToken;

        workspaceStatus.textContent = "Loading profile";
        applicationStatus.textContent =
            "Loading local investigator profile...";

        const response = await profileRequest(
            "/api/profile",
            "GET"
        );

        if (sessionToken !== activeToken) {
            return;
        }

        if (response.status !== 200) {
            throw new Error("Profile retrieval failed");
        }

        const data = await response.json();

        if (sessionToken !== activeToken) {
            return;
        }

        if (data && data.configured === false &&
            data.investigator === undefined) {
            profileUI.setup.hidden = false;
            profileUI.submit.disabled = false;

            workspaceStatus.textContent = "Profile setup required";
            applicationStatus.textContent =
                "Create your investigator profile to continue.";

            return;
        }

        showInvestigator(data);
    }

    async function submitProfile(event) {
        event.preventDefault();

        if (sessionToken === null ||
            profilePending ||
            profileUI.setup.hidden) {
            return;
        }

        profileUI.error.hidden = true;

        let firstName = profileUI.firstName.value.trim();
        let lastName = profileUI.lastName.value.trim();
        let pin = profileUI.pin.value;
        let confirmPIN = profileUI.confirmPIN.value;

        clearProfilePIN();

        if (!firstName || !lastName) {
            showProfileError(
                "Enter your first and last name."
            );
            return;
        }

        if (!/^[0-9]{4,12}$/.test(pin)) {
            showProfileError(
                "PIN must contain 4 to 12 digits."
            );
            return;
        }

        if (pin !== confirmPIN) {
            showProfileError("PINs do not match.");
            return;
        }

        const activeToken = sessionToken;

        profilePending = true;
        profileUI.submit.disabled = true;

        try {
            const response = await profileRequest(
                "/api/profile/setup",
                "POST",
                {
                    first_name: firstName,
                    last_name: lastName,
                    pin,
                    confirm_pin: confirmPIN
                }
            );

            if (sessionToken !== activeToken) {
                return;
            }

            if (response.status === 401) {
                lockWorkspace(
                    "Session expired. Restart the application."
                );
                return;
            }

            if (response.status === 409) {
                await loadInvestigatorProfile();
                return;
            }

            if (response.status !== 201) {
                showProfileError(
                    "Unable to create profile. Check your information and retry."
                );
                return;
            }

            const data = await response.json();

            if (sessionToken !== activeToken) {
                return;
            }

            showInvestigator(data);
        } catch {
            if (sessionToken === activeToken) {
                showProfileError(
                    "Unable to save or verify profile. Retry setup."
                );
            }
        } finally {
            pin = "";
            confirmPIN = "";
            if (sessionToken === activeToken) {
                profilePending = false;
            }

            if (sessionToken === activeToken &&
                !profileUI.setup.hidden) {
                profileUI.submit.disabled = false;
            }
        }
    }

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
        if (event.isTrusted !== true ||
            document.visibilityState !== "visible") {
            return;
        }

        return notifyInvestigatorActivity();
    }

    async function notifyInvestigatorActivity() {
        if (
            !activityTracking ||
            sessionToken === null ||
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
                    referrerPolicy: "same-origin",
                    signal: AbortSignal.timeout(10000),
                    headers: {
                        "Authorization": "Bearer " + activeToken
                    }
                }
            );

            if (sessionToken !== activeToken) {
                return;
            }

            if (response.status === 401) {
                offerSessionRecovery();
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
            if (sessionToken === activeToken) {
                activityPending = false;
            }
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
            verified = await verifySession(true);
        } catch (error) {
            if (sessionToken !== monitoredToken) {
                return;
            }

            if (error instanceof SessionRejected) {
                offerSessionRecovery();
                return;
            }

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
        selectedWorkspace = "incidents";
        incidentCatalog?.reset();
        huntWorkspace?.reset();
        resetSettings();
        hideUnlockInterface();
        activityPending = false;
        profilePending = false;
        hideProfileInterface();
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

    async function unlockWorkspace() {
        hideUnlockInterface();
        sessionStatus.textContent = "Authenticated";
        workspaceStatus.textContent = "Loading profile";

        applicationStatus.textContent =
            "Application session successfully authenticated and verified.";

        sessionStatus.classList.add("authenticated");
        notice.classList.add("authenticated");

        startActivityTracking();

        startSessionMonitoring();

        await loadInvestigatorProfile();
    }

    function isValidCredential(value) {
        return typeof value === "string" &&
            value.length === 43 &&
            /^[A-Za-z0-9_-]{42}[AEIMQUYcgkosw048]$/.test(value);
    }

    async function verifySession(reportRejection = false) {
        const response = await fetch(
            "/api/session/status",
            {
                method: "GET",
                mode: "same-origin",
                credentials: "omit",
                cache: "no-store",
                redirect: "error",
                referrerPolicy: "same-origin",
                signal: AbortSignal.timeout(10000),
                headers: {
                    "Authorization": "Bearer " + sessionToken
                }
            }
        );

        if (response.status === 401 && reportRejection) {
            throw new SessionRejected();
        }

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

            await unlockWorkspace();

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
                    referrerPolicy: "same-origin",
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
            const authenticatedToken = sessionToken;

            await unlockWorkspace();

            if (!stored && sessionToken === authenticatedToken) {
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

    if (
        Object.values(profileUI).some(element => !element) ||
        Object.values(unlockUI).some(element => !element) ||
        Object.values(settingsUI).some(element => !element)
    ) {
        return;
    }

    profileUI.form.addEventListener(
        "submit",
        submitProfile
    );

    profileUI.showPIN.addEventListener(
        "change",
        () => {
            const type = profileUI.showPIN.checked
                ? "text"
                : "password";

            profileUI.pin.type = type;
            profileUI.confirmPIN.type = type;
        }
    );

    unlockUI.form.addEventListener(
        "submit",
        submitUnlock
    );

    unlockUI.showPIN.addEventListener(
        "change",
        () => {
            unlockUI.pin.type = unlockUI.showPIN.checked
                ? "text"
                : "password";
        }
    );

    settingsUI.open.addEventListener(
        "click",
        openSettings
    );

    settingsUI.close.addEventListener(
        "click",
        closeSettings
    );

    settingsUI.nameForm.addEventListener(
        "submit",
        submitSettingsName
    );

    settingsUI.pinForm.addEventListener(
        "submit",
        submitSettingsPIN
    );

    settingsUI.showPIN.addEventListener(
        "change",
        () => {
            const type = settingsUI.showPIN.checked
                ? "text"
                : "password";

            settingsUI.currentPIN.type = type;
            settingsUI.newPIN.type = type;
            settingsUI.confirmPIN.type = type;
        }
    );

    if (typeof window.createStorageSettings === "function") {
        try {
            storageSettings = window.createStorageSettings(
                async (path, method, data) => {
                    if (
                        sessionToken === null ||
                        currentInvestigator === null ||
                        settingsUI.section.hidden
                    ) {
                        throw new Error(
                            "Investigator session unavailable"
                        );
                    }

                    return profileRequest(path, method, data);
                },
                offerSessionRecovery
            );
        } catch {
            storageSettings = null;

            const section = document.getElementById(
                "storage-settings"
            );

            if (section) {
                section.hidden = true;
            }
        }
    } else {
        const section = document.getElementById(
            "storage-settings"
        );

        if (section) {
            section.hidden = true;
        }
    }

    if (typeof window.createIncidentCatalog !== "function") {
        lockWorkspace("Incident workspace unavailable. Restart the application.");
        return;
    }

    try {
        incidentCatalog = window.createIncidentCatalog(
            async () => {
                if (sessionToken === null ||
                    currentInvestigator === null) {
                    throw new Error("Investigator session unavailable");
                }

                return profileRequest("/api/incidents", "GET");
            },
            offerSessionRecovery,
            async payload => {
                if (sessionToken === null ||
                    currentInvestigator === null) {
                    throw new Error("Investigator session unavailable");
                }

                return profileRequest(
                    "/api/incidents",
                    "POST",
                    payload
                );
            },
            async (identifier, inspectRecovery = false) => {
                if (sessionToken === null ||
                    currentInvestigator === null ||
                    typeof identifier !== "string" ||
                    !/^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/.test(identifier)) {
                    throw new Error("Investigation request unavailable");
                }

                return profileRequest(
                    "/api/incidents/" + identifier +
                        (inspectRecovery === true ? "/recovery" : ""),
                    "GET"
                );
            },
            async (identifier, payload) => {
                if (sessionToken === null ||
                    currentInvestigator === null ||
                    typeof identifier !== "string" ||
                    !/^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/.test(identifier)) {
                    throw new Error("Investigation update unavailable");
                }

                return profileRequest(
                    "/api/incidents/" + identifier,
                    "PUT",
                    payload
                );
            },
            async (identifier, payload) => {
                if (sessionToken === null ||
                    currentInvestigator === null ||
                    typeof identifier !== "string" ||
                    !/^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/.test(identifier)) {
                    throw new Error("Investigation restoration unavailable");
                }

                return profileRequest(
                    "/api/incidents/" + identifier + "/restore",
                    "POST",
                    payload
                );
            },
            async (path, method, payload) => {
                if (sessionToken === null ||
                    currentInvestigator === null ||
                    profileUI.workspace.hidden) {
                    throw new Error("Timeline session unavailable");
                }

                if (path === "/api/attack/catalog") {
                    if (method !== "GET") {
                        throw new Error(
                            "Invalid ATT&CK catalog request method"
                        );
                    }

                    return profileRequest(path, "GET");
                }

                if (path === "/api/tags") {
                    if (!["GET", "POST"].includes(method)) {
                        throw new Error("Invalid tag request method");
                    }

                    return profileRequest(path, method, payload);
                }

                if (!(/^\/api\/incidents\/[0-9a-f-]{36}\/(?:timeline|events(?:\/[0-9a-f-]{36})?)$/.test(path) ||
                      (method === "POST" &&
                     /^\/api\/incidents\/[0-9a-f-]{36}\/events\/[0-9a-f-]{36}\/attachments\/[0-9a-f-]{36}\/(?:verify|open|reveal)$/.test(path)) ||
                    (method === "POST" &&
                     /^\/api\/incidents\/[0-9a-f-]{36}\/timeline\/export\/pdf$/.test(path)) ||

(method === "GET" &&
                     /^\/api\/incidents\/[0-9a-f-]{36}$/.test(path)) ||
(method === "GET" &&/^\/api\/incidents\/[0-9a-f-]{36}\/timeline\/audit\?version=[0-9a-f]{64}(?:&before=[1-9][0-9]{0,4})?$/.test(path))) ||
                    !["GET", "POST", "PUT", "DELETE"].includes(method)) {
                    throw new Error("Invalid timeline request");
                }

                return profileRequest(path, method, payload);
            },
            notifyInvestigatorActivity
        );
    } catch {
        lockWorkspace("Incident workspace initialization failed.");
        return;
    }

    const exitButton = document.getElementById(
        "application-exit"
    );

    let exitPending = false;

    exitButton?.addEventListener("click", async () => {
        if (exitPending) return;

        if (sessionToken === null ||
            currentInvestigator === null ||
            profileUI.workspace.hidden) {
            window.alert(
                "Authenticate before exiting, or use Ctrl+C " +
                "in the application console."
            );
            return;
        }

        if (profilePending ||
            settingsPending ||
            recoveryPending ||
            !settingsUI.section.hidden ||
            incidentCatalog?.isCreationPending() ||
            incidentCatalog?.hasUnresolvedEdits() ||
            huntWorkspace?.isPending() ||
            huntWorkspace?.hasUnresolvedEdits()) {
            window.alert(
                "Save or cancel pending changes, close Settings " +
                "and close Quick Input before exiting."
            );
            return;
        }

        if (!window.confirm(
            "Exit DFIR-Timeline?\n\n" +
            "Saved investigation data will remain on disk. " +
            "The local application will stop."
        )) {
            return;
        }

        exitPending = true;
        exitButton.disabled = true;

        const main = document.querySelector("main");

        if (main) main.inert = true;

        const activeToken = sessionToken;

        try {
            const response = await profileRequest(
                "/api/application/exit",
                "POST",
                { confirm: true }
            );

            if (sessionToken !== activeToken) {
                throw new Error("Session changed");
            }

            if (response.status === 401) {
                offerSessionRecovery();
                return;
            }

            if (response.status === 409) {
                window.alert(
                    "Another application operation is active. " +
                    "Exit was not accepted. Please try again."
                );
                return;
            }

            if (response.status !== 202) {
                throw new Error("Exit not confirmed");
            }

            const result = await response.json();

            if (result?.status !== "exiting") {
                throw new Error("Invalid exit response");
            }

            lockWorkspace(
                "Application exit accepted. " +
                "You may close this browser tab."
            );

            workspaceStatus.textContent =
                "Application exiting";

            exitButton.hidden = true;

        } catch {
            window.alert(
                "Application exit could not be confirmed. " +
                "Check the application console before retrying."
            );

        } finally {
            exitPending = false;

            if (main) main.inert = false;

            exitButton.disabled = false;
        }
    });

    function updateWorkspaceNavigation() {
        for (const [name, button] of Object.entries(
            workspaceNavigation
        )) {
            if (!button) continue;

            const selected = selectedWorkspace === name;

            button.setAttribute(
                "aria-pressed", String(selected)
            );

            button.classList.toggle("primary-button", selected);
            button.classList.toggle("secondary-button", !selected);
        }
    }

    function showSelectedWorkspace() {
        if (sessionToken === null ||
            currentInvestigator === null ||
            profileUI.workspace.hidden) {
            return;
        }

        updateWorkspaceNavigation();

        if (selectedWorkspace === "hunts" && huntWorkspace) {
            incidentCatalog?.reset();

            return huntWorkspace.show();
        }

        huntWorkspace?.reset();

        return incidentCatalog?.show();
    }

    function selectWorkspace(name) {
        if (name === selectedWorkspace ||
            sessionToken === null ||
            currentInvestigator === null ||
            profileUI.workspace.hidden ||
            exitPending) {
            return;
        }

        if (incidentCatalog?.isCreationPending() ||
            incidentCatalog?.hasUnresolvedEdits() ||
            huntWorkspace?.isPending()) {
            window.alert("Resolve pending investigation changes first.");
            return;
        }

        if (huntWorkspace?.hasUnresolvedEdits() &&
            !window.confirm("Discard unfinished threat hunting changes?")) {
            return;
        }

        if (name === "hunts" && !huntWorkspace) {
            window.alert("Threat hunting workspace unavailable.");
            return;
        }

        selectedWorkspace = name;

        void showSelectedWorkspace();
    }

    if (typeof window.createHuntWorkspace === "function") {
        try {
            huntWorkspace = window.createHuntWorkspace(
                async (path, method, payload) => {
                    if (sessionToken === null ||
                        currentInvestigator === null ||
                        profileUI.workspace.hidden ||
                        selectedWorkspace !== "hunts") {
                        throw new Error("Hunt session unavailable");
                    }

                    const allowed =
                        (method === "POST" &&
                            /^\/api\/hunts\/[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}\/intelligence\/import$/.test(path)) ||
                        (method === "PUT" &&
                            /^\/api\/hunts\/[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}\/intelligence$/.test(path)) ||
                        (method === "PUT" &&
                            /^\/api\/hunts\/[0-9a-f-]{36}\/(?:metadata|assessment)$/.test(path)) ||
                        (method === "POST" &&
                            /^\/api\/hunts\/[0-9a-f-]{36}\/activities$/.test(path)) ||
                        (method === "PUT" &&
                            /^\/api\/hunts\/[0-9a-f-]{36}\/activities\/[0-9a-f-]{36}$/.test(path)) ||
                        (method === "POST" &&
                            /^\/api\/hunts\/[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}\/export\/pdf$/.test(path)) ||
                        (method === "GET" &&
                            /^\/api\/hunts\/[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}\/history$/.test(path)) ||
                        (method === "POST" &&
                            /^\/api\/hunts\/[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}\/history\/restore$/.test(path)) ||
                        (method === "POST" &&
                            /^\/api\/hunts\/[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}\/activities\/[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}\/evidence(?:\/[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}\/(?:verify|download|remove))?$/.test(path)) ||
                        (path === "/api/hunts" &&
                            ["GET", "POST"].includes(method)) ||
                        (method === "GET" &&
                            /^\/api\/hunts\/[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/.test(path));

                    if (!allowed) {
                        throw new Error("Invalid hunt request");
                    }

                    return profileRequest(path, method, payload);
                },
                offerSessionRecovery,
                notifyInvestigatorActivity
            );
        } catch {
            huntWorkspace = null;
        }
    }

    if (workspaceNavigation.hunts) {
        workspaceNavigation.hunts.disabled = !huntWorkspace;

        workspaceNavigation.hunts.addEventListener(
            "click", () => selectWorkspace("hunts")
        );
    }

    workspaceNavigation.incidents?.addEventListener(
        "click", () => selectWorkspace("incidents")
    );

    authenticate();
})();
