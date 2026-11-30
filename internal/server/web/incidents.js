"use strict";

(() => {
    const UUID_PATTERN =
        /^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/;

    const MAX_REVISION = 18446744073709551615n;
    const MAX_CATALOG_ENTRIES = 10000;

    const SEVERITIES = Object.freeze({
        unassigned: "Unassigned",
        informational: "Informational",
        low: "Low",
        medium: "Medium",
        high: "High",
        critical: "Critical"
    });

    const STATUSES = Object.freeze({
        open: "Open",
        in_progress: "In progress",
        on_hold: "On hold",
        closed: "Closed"
    });

    function validRevision(value) {
        return typeof value === "string" &&
            /^[1-9][0-9]{0,19}$/.test(value) &&
            BigInt(value) <= MAX_REVISION;
    }

    function validateCatalog(data) {
        if (!data ||
            !Array.isArray(data.incidents) ||
            data.incidents.length > MAX_CATALOG_ENTRIES) {
            throw new Error("Invalid investigation catalog");
        }

        const identifiers = new Set();

        return data.incidents.map(entry => {
            if (!entry ||
                typeof entry.incident_id !== "string" ||
                !UUID_PATTERN.test(entry.incident_id) ||
                identifiers.has(entry.incident_id)) {
                throw new Error("Invalid investigation identifier");
            }

            identifiers.add(entry.incident_id);

            if (entry.state === "available") {
                if (typeof entry.title !== "string" ||
                    !entry.title.trim() ||
                    !validRevision(entry.revision_exact) ||
                    !Object.hasOwn(SEVERITIES, entry.severity) ||
                    !Object.hasOwn(STATUSES, entry.status) ||
                    (entry.case_number !== undefined &&
                     typeof entry.case_number !== "string")) {
                    throw new Error("Invalid investigation metadata");
                }

                return {
                    id: entry.incident_id,
                    state: entry.state,
                    title: entry.title,
                    caseNumber: entry.case_number ?? "",
                    severity: SEVERITIES[entry.severity],
                    status: STATUSES[entry.status],
                    revision: entry.revision_exact
                };
            }

            if (entry.state !== "recovery_required" &&
                entry.state !== "identity_conflict") {
                throw new Error("Invalid investigation state");
            }

            return {
                id: entry.incident_id,
                state: entry.state,
                title: entry.state === "recovery_required"
                    ? "Investigation requires recovery"
                    : "Investigation identity conflict",
                caseNumber: "",
                severity: "",
                status: "",
                revision: ""
            };
        });
    }

    function createIncidentCatalog(requestCatalog, onUnauthorized) {
        const ui = {
            section: document.getElementById("incident-catalog"),
            refresh: document.getElementById("incident-refresh"),
            search: document.getElementById("incident-search"),
            status: document.getElementById("incident-catalog-status"),
            error: document.getElementById("incident-catalog-error"),
            list: document.getElementById("incident-list")
        };

        if (Object.values(ui).some(element => !element)) {
            throw new Error("Incident catalog interface unavailable");
        }

        let entries = [];
        let generation = 0;
        let active = false;
        let pending = false;

        function clearError() {
            ui.error.textContent = "";
            ui.error.hidden = true;
        }

        function showError(message) {
            entries = [];
            ui.list.replaceChildren();
            ui.status.textContent = "";
            ui.error.textContent = message;
            ui.error.hidden = false;
        }

        function render() {
            ui.list.replaceChildren();

            if (!active || pending || !ui.error.hidden) {
                return;
            }

            const query = ui.search.value.trim().toLowerCase();

            const filtered = entries.filter(entry => {
                const searchable = [
                    entry.title,
                    entry.caseNumber,
                    entry.id,
                    entry.severity,
                    entry.status
                ].join(" ").toLowerCase();

                return searchable.includes(query);
            });

            if (entries.length === 0) {
                ui.status.textContent =
                    "No investigations found.";
                return;
            }

            if (filtered.length === 0) {
                ui.status.textContent =
                    "No investigations match your search.";
                return;
            }

            ui.status.textContent =
                `${filtered.length} of ${entries.length} investigations`;

            for (const entry of filtered) {
                const item = document.createElement("li");
                item.classList.add("incident-entry");

                const title = document.createElement("p");
                title.classList.add("incident-entry-title");
                title.textContent = entry.title;

                const details = document.createElement("p");
                details.classList.add("incident-entry-details");

                if (entry.state === "available") {
                    details.textContent = [
                        entry.caseNumber || "No case number",
                        entry.severity + " severity",
                        entry.status,
                        "Revision " + entry.revision
                    ].join(" | ");
                } else {
                    item.classList.add("incident-entry-warning");

                    details.textContent =
                        "Incident ID: " + entry.id;
                }

                item.append(title, details);
                ui.list.append(item);
            }
        }

        async function refresh() {
            if (!active || pending) {
                return;
            }

            const requestGeneration = generation;

            pending = true;
            entries = [];

            clearError();
            ui.list.replaceChildren();

            ui.refresh.disabled = true;
            ui.search.disabled = true;
            ui.status.textContent = "Loading investigations...";

            const isCurrent = () =>
                active && generation === requestGeneration;

            try {
                const response = await requestCatalog();

                if (!isCurrent()) {
                    return;
                }

                if (response.status === 401) {
                    onUnauthorized();
                    return;
                }

                if (response.status === 503) {
                    showError(
                        "Investigation storage is unavailable. Check the storage location and refresh."
                    );
                    return;
                }

                if (response.status !== 200) {
                    showError("Unable to retrieve investigations.");
                    return;
                }

                const data = await response.json();

                if (!isCurrent()) {
                    return;
                }

                entries = validateCatalog(data);

            } catch {
                if (isCurrent()) {
                    showError(
                        "Unable to load or validate the investigation catalog."
                    );
                }
            } finally {
                if (isCurrent()) {
                    pending = false;
                    ui.refresh.disabled = false;
                    ui.search.disabled = !ui.error.hidden;

                    render();
                }
            }
        }

        function reset() {
            generation++;
            active = false;
            pending = false;
            entries = [];

            ui.section.hidden = true;
            ui.refresh.disabled = true;
            ui.search.disabled = true;
            ui.search.value = "";
            ui.status.textContent = "";
            ui.list.replaceChildren();

            clearError();
        }

        function show() {
            reset();

            active = true;
            ui.section.hidden = false;

            return refresh();
        }

        ui.refresh.addEventListener("click", refresh);
        ui.search.addEventListener("input", render);

        reset();

        return Object.freeze({
            show,
            reset
        });
    }

    window.createIncidentCatalog = createIncidentCatalog;
})();
