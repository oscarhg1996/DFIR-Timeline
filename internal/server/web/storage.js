"use strict";

window.createStorageSettings = function (
    request,
    onUnauthorized
) {
    const ui = {
        section: document.getElementById("storage-settings"),
        active: document.getElementById("storage-active-directory"),
        configured: document.getElementById("storage-configured-directory"),
        availability: document.getElementById("storage-availability"),
        browse: document.getElementById("storage-browse"),
        useDefault: document.getElementById("storage-default"),
        refresh: document.getElementById("storage-refresh"),
        confirmation: document.getElementById("storage-confirmation"),
        selected: document.getElementById("storage-selected-directory"),
        approve: document.getElementById("storage-approve"),
        confirm: document.getElementById("storage-confirm"),
        discard: document.getElementById("storage-discard"),
        restart: document.getElementById("storage-restart-required"),
        restartControls: document.getElementById("storage-restart-controls"),
        restartApprove: document.getElementById("storage-restart-approve"),
        restartButton: document.getElementById("storage-restart-button"),
        message: document.getElementById("storage-message")
    };

    let generation = 0;
    let visible = false;
    let pending = false;
    let uncertain = false;
    let status = null;
    let selection = null;
    let polling = null;
    let restarting = false;

    function current(version) {
        return visible && generation === version;
    }

    function message(value) {
        ui.message.textContent = value;
    }

    function controls() {
        const disabled =
            !visible || pending || uncertain || status === null;

        ui.browse.disabled = disabled || selection !== null;
        ui.useDefault.disabled = disabled || selection !== null ||
            !status?.default_directory;

        ui.refresh.disabled =
            !visible || pending || selection !== null;

        ui.confirm.disabled =
            disabled ||
            selection === null ||
            !ui.approve.checked;

        ui.discard.disabled = pending;

        const restartAvailable =
            visible &&
            status !== null &&
            (status.restart_required || uncertain);

        ui.restartControls.hidden = !restartAvailable;

        ui.restartApprove.disabled =
            pending || restarting || selection !== null;

        ui.restartButton.disabled =
            !restartAvailable ||
            pending ||
            restarting ||
            selection !== null ||
            !ui.restartApprove.checked;
    }

    function clearSelection() {
        selection = null;
        ui.confirmation.hidden = true;
        ui.selected.value = "";
        ui.approve.checked = false;
        controls();
    }

    function stopPolling() {
        if (polling !== null) {
            clearTimeout(polling);
            polling = null;
        }
    }

    function validPath(value) {
        return typeof value === "string" &&
            value.length <= 4096 &&
            !/[\u0000-\u001f\u007f]/.test(value);
    }

    function validStatus(value) {
        if (
            !value ||
            !validPath(value.active_directory) ||
            !validPath(value.default_directory) ||
            typeof value.storage_available !== "boolean" ||
            typeof value.restart_required !== "boolean" ||
            typeof value.configuration_error !== "boolean"
        ) {
            return false;
        }

        if (value.configuration_error) {
            return value.configured === null;
        }

        const config = value.configured;

        return config !== null &&
            typeof config === "object" &&
            config.schema_version === 1 &&
            validPath(config.directory) &&
            (
                (config.mode === "default" &&
                    config.directory === "") ||
                (config.mode === "custom" &&
                    config.directory.length > 0)
            );
    }

    function renderStatus(value) {
        if (!validStatus(value)) {
            throw new Error("Invalid storage status");
        }

        ui.restartApprove.checked = false;
        status = value;

        ui.active.value =
            value.active_directory || "Unavailable";

        ui.configured.value = value.configuration_error
            ? "Configuration unavailable"
            : value.configured.mode === "default"
                ? value.default_directory || "Default unavailable"
                : value.configured.directory;

        ui.availability.textContent = value.storage_available
            ? "Storage available"
            : "Investigation storage unavailable";

        ui.restart.hidden = !value.restart_required;
    }

    async function refresh() {
        if (!visible || pending || selection !== null) {
            return;
        }

        const version = generation;
        pending = true;
        controls();

        try {
            const response = await request(
                "/api/storage", "GET"
            );

            if (!current(version)) {
                return;
            }

            if (response.status === 401) {
                onUnauthorized();
                return;
            }

            if (response.status !== 200) {
                throw new Error("Storage status unavailable");
            }

            const value = await response.json();

            if (!current(version)) {
                return;
            }

            renderStatus(value);

            message(uncertain
                ? "Current configuration retrieved. An earlier request may still be completing. Restart the application before making further storage changes."
                : value.configuration_error
                    ? "Storage configuration could not be read. You may explicitly select a new location or restore the default."
                    : "");

        } catch {
            if (current(version)) {
                status = null;
                ui.active.value = "";
                ui.configured.value = "";
                ui.availability.textContent = "Status unavailable";
                ui.restart.hidden = true;

                message(
                    "Unable to retrieve storage settings. Refresh to try again."
                );
            }
        } finally {
            if (current(version)) {
                pending = false;
                controls();
            }
        }
    }

    function schedulePoll(version, identifier) {
        polling = setTimeout(() => {
            polling = null;
            void poll(version, identifier);
        }, 1000);
    }

    async function poll(version, identifier) {
        if (!current(version)) {
            return;
        }

        try {
            const response = await request(
                "/api/storage/selection", "GET"
            );

            if (!current(version)) {
                return;
            }

            if (response.status === 401) {
                onUnauthorized();
                return;
            }

            if (response.status !== 200) {
                throw new Error("Selection status unavailable");
            }

            const value = await response.json();

            if (!current(version)) {
                return;
            }

            if (
                value.state === "idle" ||
                value.state === "expired"
            ) {
                pending = false;
                message("Selection no longer available.");
                controls();
                return;
            }

            if (value.selection_id !== identifier) {
                throw new Error("Selection identifier changed");
            }

            switch (value.state) {
                case "selecting":
                    message(
                        "Select a directory in the Windows folder dialog."
                    );
                    schedulePoll(version, identifier);
                    return;

                case "validating":
                    message("Checking selected directory...");
                    schedulePoll(version, identifier);
                    return;

                case "ready":
                    if (
                        !validPath(value.directory) ||
                        value.directory.length === 0
                    ) {
                        throw new Error("Invalid directory");
                    }

                    selection = {
                        kind: "custom",
                        id: identifier,
                        directory: value.directory
                    };

                    ui.selected.value = value.directory;
                    ui.confirmation.hidden = false;
                    ui.approve.checked = false;

                    message(
                        "Review and confirm the selected directory."
                    );
                    break;

                case "cancelled":
                    message("Directory selection cancelled.");
                    break;

                case "rejected":
                    message(
                        "The selected directory is not an accepted storage location."
                    );
                    break;

                case "failed":
                    message("Windows directory selection failed.");
                    break;

                default:
                    throw new Error("Invalid selection status");
            }

            pending = false;
            controls();

        } catch {
            if (current(version)) {
                pending = false;

                message(
                    "Unable to retrieve selection status. No storage change has been confirmed. Close any open folder dialog before trying again."
                );

                controls();
            }
        }
    }

    async function browse() {
        if (
            !visible || pending || uncertain ||
            status === null || selection !== null
        ) {
            return;
        }

        const version = generation;
        pending = true;
        controls();

        ui.restartApprove.checked = false;
        message("Opening Windows folder selection...");

        try {
            const response = await request(
                "/api/storage/select", "POST", {}
            );

            if (!current(version)) {
                return;
            }

            if (response.status === 401) {
                onUnauthorized();
                return;
            }

            if (response.status === 409) {
                pending = false;
                message(
                    "A directory selection is already in progress."
                );
                controls();
                return;
            }

            if (response.status !== 202) {
                throw new Error("Selection unavailable");
            }

            const value = await response.json();

            if (!current(version)) {
                return;
            }

            if (
                value.state !== "selecting" ||
                typeof value.selection_id !== "string" ||
                !/^[A-Za-z0-9_-]{43}$/.test(
                    value.selection_id
                )
            ) {
                throw new Error("Invalid selection response");
            }

            schedulePoll(version, value.selection_id);

        } catch {
            if (current(version)) {
                pending = false;
                message(
                    "Unable to start directory selection. Close any open folder dialog before retrying."
                );
                controls();
            }
        }
    }

    function useDefault() {
        if (
            !visible || pending || uncertain ||
            !status?.default_directory ||
            selection !== null
        ) {
            return;
        }

        selection = {
            kind: "default",
            directory: status.default_directory
        };

        ui.selected.value = selection.directory;
        ui.confirmation.hidden = false;
        ui.approve.checked = false;

        ui.restartApprove.checked = false;
        message("Review and confirm the default storage location.");
        controls();
    }

    async function confirm() {
        if (
            !visible || pending || uncertain ||
            selection === null || !ui.approve.checked
        ) {
            return;
        }

        const version = generation;
        const approved = selection;

        pending = true;
        controls();

        ui.restartApprove.checked = false;
        message("Saving storage configuration...");

        try {
            const response = await request(
                approved.kind === "default"
                    ? "/api/storage/default"
                    : "/api/storage/confirm",
                "POST",
                approved.kind === "default"
                    ? { confirm: true }
                    : {
                        selection_id: approved.id,
                        confirm: true
                    }
            );

            if (!current(version)) {
                return;
            }

            if (response.status === 401) {
                uncertain = true;
                onUnauthorized();
                return;
            }

            if (response.status === 409) {
                clearSelection();
                message(
                    "Storage change rejected or selection expired. Refresh and select again."
                );
                return;
            }

            if (response.status !== 200) {
                throw new Error("Storage save outcome uncertain");
            }

            const value = await response.json();

            if (!current(version)) {
                return;
            }

            if (
                !validStatus(value) ||
                value.configuration_error ||
                value.configured.mode !== approved.kind ||
                (
                    approved.kind === "custom" &&
                    value.configured.directory !== approved.directory
                )
            ) {
                throw new Error("Unexpected saved configuration");
            }

            renderStatus(value);
            clearSelection();

            message(value.restart_required
                ? "Storage configuration saved. Restart required."
                : "Storage configuration saved.");

        } catch {
            if (current(version)) {
                uncertain = true;
                clearSelection();

                message(
                    "Storage save outcome is uncertain. Refresh storage status and restart before making another change. Do not retry automatically."
                );
            }
        } finally {
            if (current(version)) {
                pending = false;
                controls();
            }
        }
    }

    async function restartApplication() {
        if (
            !visible ||
            pending ||
            restarting ||
            status === null ||
            (!status.restart_required && !uncertain) ||
            selection !== null ||
            !ui.restartApprove.checked
        ) {
            return;
        }

        const version = generation;

        pending = true;
        restarting = true;
        controls();

        message("Requesting application restart...");

        try {
            const response = await request(
                "/api/application/restart",
                "POST",
                { confirm: true }
            );

            if (!current(version)) {
                return;
            }

            if (response.status === 401) {
                onUnauthorized();
                return;
            }

            if (response.status === 409) {
                restarting = false;
                pending = false;
                ui.restartApprove.checked = false;

                message(
                    "Another operation is active. Wait a moment and confirm restart again."
                );

                controls();
                return;
            }

            if (response.status !== 202) {
                throw new Error("Restart outcome uncertain");
            }

            const value = await response.json();

            if (!current(version)) {
                return;
            }

            if (!value || value.status !== "restarting") {
                throw new Error("Unexpected restart response");
            }

            message(
                "Application restarting. A new browser tab will open. Close this tab when the new workspace is available."
            );

        } catch {
            if (current(version)) {
                message(
                    "Restart outcome uncertain. Check for a new application tab. Do not submit another restart request."
                );
            }
        }
    }

    function reset() {
        restarting = false;
        ui.restartApprove.checked = false;
        if (pending && selection !== null) {
            uncertain = true;
        }

        generation++;
        visible = false;
        pending = false;

        stopPolling();

        status = null;
        clearSelection();

        ui.active.value = "";
        ui.configured.value = "";
        ui.availability.textContent = "";
        ui.restart.hidden = true;

        message("");
        controls();
    }

    function show() {
        reset();
        visible = true;
        return refresh();
    }

    ui.browse.addEventListener("click", browse);
    ui.useDefault.addEventListener("click", useDefault);
    ui.refresh.addEventListener("click", refresh);
    ui.confirm.addEventListener("click", confirm);

    ui.approve.addEventListener("change", controls);

    ui.restartApprove.addEventListener("change", controls);
    ui.restartButton.addEventListener("click", restartApplication);

    ui.discard.addEventListener("click", () => {
        if (!pending) {
            clearSelection();
            message("Selection discarded. No configuration saved.");
        }
    });

    reset();

    return {
        show,
        reset,
        isPending: () => pending
    };
};