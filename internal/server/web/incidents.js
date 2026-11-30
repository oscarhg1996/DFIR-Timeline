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

    function createIncidentForm(
        requestCreate,
        onUnauthorized,
        onCreated
    ) {
        const ids = {
            open: "incident-new",
            section: "incident-create-section",
            form: "incident-create-form",
            title: "incident-title",
            caseNumber: "incident-case-number",
            description: "incident-description",
            severity: "incident-severity",

            error: "incident-create-error",
            success: "incident-create-success",
            duplicate: "incident-create-duplicate",
            duplicateMessage: "incident-duplicate-message",
            duplicateMatches: "incident-duplicate-matches",
            duplicateSuggestion: "incident-duplicate-suggestion",
            confirm: "incident-confirm-duplicate",
            cancel: "incident-create-cancel",
            submit: "incident-create-submit"
        };

        const ui = Object.fromEntries(
            Object.entries(ids).map(([key, id]) =>
                [key, document.getElementById(id)]
            )
        );

        if (Object.values(ui).some(element => !element)) {
            throw new Error("Incident creation interface unavailable");
        }

        const fields = [
            ui.title,
            ui.caseNumber,
            ui.description,
            ui.severity
        ];

        let active = false;
        let available = false;
        let opened = false;
        let pending = false;
        let uncertain = false;
        let generation = 0;
        let approval = null;

        function clearError() {
            ui.error.textContent = "";
            ui.error.hidden = true;
        }

        function showError(message) {
            ui.error.textContent = message;
            ui.error.hidden = false;
        }

        function clearSuccess() {
            ui.success.textContent = "";
            ui.success.hidden = true;
        }

        function clearApproval() {
            approval = null;

            ui.duplicate.hidden = true;
            ui.duplicateMessage.textContent = "";
            ui.duplicateSuggestion.textContent = "";
            ui.duplicateMatches.replaceChildren();
            ui.confirm.disabled = true;
        }

        function readInput() {
            return {
                title: ui.title.value.trim(),
                case_number: ui.caseNumber.value.trim(),
                description: ui.description.value,
                severity: ui.severity.value,
                display_timezone: "UTC"
            };
        }

        function validInput(input) {
            return input.title.length > 0 &&
                Array.from(input.title).length <= 250 &&
                Array.from(input.case_number).length <= 100 &&
                Array.from(input.description).length <= 20000 &&
                Object.hasOwn(SEVERITIES, input.severity);
        }

        function updateControls() {
            ui.open.disabled =
                !active || !available || opened || pending;

            ui.submit.disabled =
                !active || !available || !opened || pending || uncertain ||
                approval !== null || !validInput(readInput());

            ui.confirm.disabled =
                !active || !available || !opened || pending || uncertain ||
                approval === null;

            ui.cancel.disabled = pending;

            for (const field of fields) {
                field.disabled = !opened || pending;
            }
        }

        function reset() {
            generation++;

            active = false;
            available = false;
            opened = false;
            pending = false;
            uncertain = false;

            ui.section.hidden = true;
            ui.title.value = "";
            ui.caseNumber.value = "";
            ui.description.value = "";
            ui.severity.value = "unassigned";


            clearApproval();
            clearError();
            clearSuccess();
            updateControls();
        }

        function setAvailable(value) {
            available = value;
            updateControls();
        }

        function activate() {
            active = true;
            updateControls();
        }

        function openForm() {
            if (!active || !available || opened || pending) {
                return;
            }

            opened = true;
            uncertain = false;
            ui.section.hidden = false;

            clearSuccess();
            clearError();
            clearApproval();
            updateControls();
        }

        function closeForm() {
            if (pending) {
                return;
            }

            generation++;
            opened = false;
            uncertain = false;

            ui.section.hidden = true;
            ui.title.value = "";
            ui.caseNumber.value = "";
            ui.description.value = "";
            ui.severity.value = "unassigned";


            clearApproval();
            clearError();
            updateControls();
        }

        function inputChanged() {
            clearApproval();

            if (!uncertain) {
                clearError();
            }

            updateControls();
        }

        function showDuplicate(data, input) {
            clearApproval();

            if (!data ||
                data.code !== "duplicate_incident" ||
                typeof data.conflict_fingerprint !== "string" ||
                !/^[0-9a-f]{64}$/.test(
                    data.conflict_fingerprint
                ) ||
                !Array.isArray(data.matches) ||
                data.matches.length === 0 ||
                data.matches.length > MAX_CATALOG_ENTRIES) {
                throw new Error("Invalid duplicate response");
            }

            const identifiers = new Set();

            for (const match of data.matches) {
                if (!match ||
                    typeof match.incident_id !== "string" ||
                    !UUID_PATTERN.test(match.incident_id) ||
                    identifiers.has(match.incident_id) ||
                    typeof match.title !== "string" ||
                    typeof match.case_number !== "string" ||
                    typeof match.title_matches !== "boolean" ||
                    typeof match.case_number_matches !== "boolean" ||
                    (!match.title_matches &&
                     !match.case_number_matches)) {
                    throw new Error("Invalid duplicate match");
                }

                identifiers.add(match.incident_id);
            }

            for (const match of data.matches) {
                const item = document.createElement("li");
                const reasons = [];

                if (match.title_matches) {
                    reasons.push("Matching title");
                }

                if (match.case_number_matches) {
                    reasons.push("Matching case number");
                }

                item.textContent = [
                    match.title,
                    match.case_number || "No case number",
                    match.incident_id,
                    reasons.join(", ")
                ].join(" | ");

                ui.duplicateMatches.append(item);
            }

            ui.duplicateMessage.textContent =
                "Review the existing investigations before creating a separate one.";

            if (typeof data.suggested_title === "string" &&
                data.suggested_title.length > 0) {
                ui.duplicateSuggestion.textContent =
                    "Suggested title: " + data.suggested_title;
            }

            approval = {
                fingerprint: data.conflict_fingerprint,
                input: JSON.stringify(input)
            };

            ui.duplicate.hidden = false;
        }

        function validCreatedResponse(data) {
            return data &&
                data.record &&
                typeof data.record.incident_id === "string" &&
                UUID_PATTERN.test(data.record.incident_id) &&
                data.revision_exact === "1" &&
                typeof data.version_token === "string" &&
                /^[0-9a-f]{64}$/.test(data.version_token) &&
                data.record.metadata &&
                typeof data.record.metadata.title === "string" &&
                data.record.metadata.title.trim().length > 0;
        }

        async function submit(confirmed = false) {
            if (!active || !available || !opened || pending || uncertain) {
                return;
            }

            const input = readInput();

            if (!validInput(input)) {
                showError("Enter valid investigation metadata.");
                return;
            }

            const payload = { ...input };

            if (confirmed) {
                if (!approval ||
                    approval.input !== JSON.stringify(input)) {
                    clearApproval();
                    showError(
                        "Investigation details changed. Submit again."
                    );
                    updateControls();
                    return;
                }

                payload.confirm_duplicate = true;
                payload.conflict_fingerprint =
                    approval.fingerprint;

            } else if (approval !== null) {
                return;
            }

            const requestGeneration = generation;

            const isCurrent = () =>
                active &&
                opened &&
                generation === requestGeneration;

            pending = true;

            clearApproval();
            clearError();
            clearSuccess();
            updateControls();

            let createdTitle = null;

            try {
                const response = await requestCreate(payload);

                if (!isCurrent()) {
                    return;
                }

                if (response.status === 401) {
                    onUnauthorized();
                    return;
                }

                if (response.status === 201) {
                    const data = await response.json();

                    if (!isCurrent()) {
                        return;
                    }

                    if (!validCreatedResponse(data)) {
                        throw new Error("Invalid creation response");
                    }

                    createdTitle = data.record.metadata.title;

                } else if (response.status === 409) {
                    const data = await response.json();

                    if (!isCurrent()) {
                        return;
                    }

                    if (data?.code === "duplicate_incident") {
                        showDuplicate(data, input);

                    } else if (
                        data?.code === "duplicate_conflict_changed"
                    ) {
                        showError(
                            "Duplicate conflicts changed. Review and submit again."
                        );

                    } else {
                        showError(
                            "Investigation creation was rejected due to a conflict."
                        );
                    }

                } else if (response.status === 400) {
                    showError(
                        "Invalid investigation metadata. Review your entries."
                    );

                } else if (response.status === 403) {
                    showError("Investigation creation was denied.");

                } else {
                    uncertain = true;

                    showError(
                        "Creation could not be confirmed. Review the catalog before retrying."
                    );
                }

            } catch {
                if (isCurrent()) {
                    uncertain = true;

                    showError(
                        "Creation could not be confirmed. Review the catalog before retrying."
                    );
                }

            } finally {
                if (isCurrent()) {
                    pending = false;
                    updateControls();
                }
            }

            if (createdTitle !== null && isCurrent()) {
                closeForm();

                ui.success.textContent =
                    "Investigation created: " + createdTitle;

                ui.success.hidden = false;

                await onCreated();
            }
        }

        ui.open.addEventListener("click", openForm);
        ui.cancel.addEventListener("click", async () => {
            if (pending) {
                return;
            }

            const needsReview = uncertain;

            closeForm();

            if (needsReview) {
                await onCreated();
            }
        });

        ui.form.addEventListener("submit", event => {
            event.preventDefault();
            return submit(false);
        });

        ui.confirm.addEventListener("click", () =>
            submit(true)
        );

        for (const field of fields) {
            field.addEventListener("input", inputChanged);
            field.addEventListener("change", inputChanged);
        }

        reset();

        return Object.freeze({
            activate,
            reset,
            setAvailable,
            isPending: () => pending
        });
    }

    function createIncidentCatalog(requestCatalog, onUnauthorized, requestCreate) {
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

        const creation = createIncidentForm(
            requestCreate,
            onUnauthorized,
            refresh
        );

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
            if (!active || pending || creation.isPending()) {
                return;
            }

            const requestGeneration = generation;

            pending = true;
            entries = [];

            creation.setAvailable(false);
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

                    creation.setAvailable(ui.error.hidden);
                    render();
                }
            }
        }

        function reset() {
            generation++;
            active = false;
            pending = false;
            entries = [];

            creation.reset();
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

            creation.activate();

            return refresh();
        }

        ui.refresh.addEventListener("click", refresh);
        ui.search.addEventListener("input", render);

        reset();

        return Object.freeze({
            show,
            reset,
            isCreationPending: () => creation.isPending()
        });
    }

    window.createIncidentCatalog = createIncidentCatalog;
})();
