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

    const DISPOSITIONS = Object.freeze({
        undetermined: "Undetermined",
        true_positive: "True positive",
        false_positive: "False positive",
        benign_positive: "Benign positive",
        inconclusive: "Inconclusive"
    });

    function validateIncidentRecord(data, identifier) {
        const record = data?.record;
        const metadata = record?.metadata;
        const investigator = metadata?.investigator;

        if (!record ||
            record.schema_version !== 1 ||
            record.incident_id !== identifier ||
            !UUID_PATTERN.test(identifier) ||
            !validRevision(data.revision_exact) ||
            typeof data.version_token !== "string" ||
            !/^[0-9a-f]{64}$/.test(data.version_token) ||
            !metadata ||
            typeof metadata.title !== "string" ||
            !metadata.title.trim() ||
            typeof metadata.case_number !== "string" ||
            typeof metadata.description !== "string" ||
            !Object.hasOwn(SEVERITIES, metadata.severity) ||
            !Object.hasOwn(STATUSES, metadata.status) ||
            !Object.hasOwn(DISPOSITIONS, metadata.disposition) ||
            !investigator ||
            typeof investigator.first_name !== "string" ||
            !investigator.first_name.trim() ||
            typeof investigator.last_name !== "string" ||
            !investigator.last_name.trim() ||
            typeof record.settings?.display_timezone !== "string" ||
            !record.settings.display_timezone ||
            typeof record.created_at !== "string" ||
            typeof record.updated_at !== "string" ||
            !record.created_at.endsWith("Z") ||
            !record.updated_at.endsWith("Z") ||
            !Number.isFinite(Date.parse(record.created_at)) ||
            !Number.isFinite(Date.parse(record.updated_at))) {

            throw new Error("Invalid investigation record");
        }

        return data;
    }

    function createMetadataEditor(
        requestUpdate,
        requestIncident,
        onUnauthorized,
        onSaved
    ) {
        const ids = {
            open: "incident-edit-open",
            section: "incident-editor",
            title: "incident-edit-title",
            caseNumber: "incident-edit-case",
            description: "incident-edit-description",
            severity: "incident-edit-severity",
            incidentStatus: "incident-edit-status",
            disposition: "incident-edit-disposition",
            status: "incident-edit-save-status",
            error: "incident-edit-error",
            duplicate: "incident-edit-duplicate",
            matches: "incident-edit-duplicate-matches",
            confirm: "incident-edit-confirm",
            retry: "incident-edit-retry",
            reload: "incident-edit-reload",
            done: "incident-edit-done",
            discard: "incident-edit-discard"
        };

        const ui = Object.fromEntries(
            Object.entries(ids).map(([key, id]) =>
                [key, document.getElementById(id)]
            )
        );

        if (Object.values(ui).some(element => !element)) {
            throw new Error("Metadata editor unavailable");
        }

        const textFields = [
            ui.title,
            ui.caseNumber,
            ui.description
        ];

        const selectFields = [
            ui.severity,
            ui.incidentStatus,
            ui.disposition
        ];

        const timezoneField =
            document.getElementById("incident-edit-timezone");

        if (timezoneField) {
            textFields.push(timezoneField);
        }

        const fields = [...textFields, ...selectFields];

        let baseline = null;
        let editing = false;
        let pending = false;
        let blocked = "";
        let approval = null;
        let timer = null;
        let generation = 0;
        let latestRecord = null;
        let maintenanceWarning = false;

        function cancelTimer() {
            if (timer !== null) {
                window.clearTimeout(timer);
                timer = null;
            }
        }

        function setStatus(message, state) {
            for (const name of [
                "saved", "pending", "unsaved",
                "warning", "failed"
            ]) {
                ui.status.classList.remove(name);
            }

            if (state) {
                ui.status.classList.add(state);
            }

            ui.status.textContent = message;
        }

        function clearError() {
            ui.error.textContent = "";
            ui.error.hidden = true;
        }

        function showError(message) {
            ui.error.textContent = message;
            ui.error.hidden = false;
        }

        function clearApproval() {
            approval = null;
            ui.matches.replaceChildren();
            ui.duplicate.hidden = true;
            ui.confirm.disabled = true;
        }

        function recordInput(data) {
            const metadata = data.record.metadata;

            return {
                title: metadata.title,
                case_number: metadata.case_number,
                description: metadata.description,
                severity: metadata.severity,
                status: metadata.status,
                disposition: metadata.disposition,
                display_timezone:
                    data.record.settings.display_timezone
            };
        }

        function readInput() {
            return {
                title: ui.title.value.trim(),
                case_number: ui.caseNumber.value.trim(),
                description: ui.description.value,
                severity: ui.severity.value,
                status: ui.incidentStatus.value,
                disposition: ui.disposition.value,
                display_timezone: timezoneField
                    ? timezoneField.value.trim()
                    : baseline.record.settings.display_timezone
            };
        }

        function validInput(input) {
            return input.title.length > 0 &&
                Array.from(input.title).length <= 250 &&
                Array.from(input.case_number).length <= 100 &&
                Array.from(input.description).length <= 20000 &&
                Object.hasOwn(SEVERITIES, input.severity) &&
                Object.hasOwn(STATUSES, input.status) &&
                Object.hasOwn(
                    DISPOSITIONS, input.disposition
                );
        }

        function sameInput(first, second) {
            return JSON.stringify(first) ===
                JSON.stringify(second);
        }

        function dirty() {
            return editing && baseline !== null &&
                !sameInput(
                    readInput(),
                    recordInput(baseline)
                );
        }

        function blocksNavigation() {
            return pending ||
                (editing && (
                    dirty() ||
                    blocked !== "" ||
                    approval !== null
                ));
        }

        function updateControls() {
            ui.open.disabled =
                baseline === null || editing;

            ui.section.hidden = !editing;

            for (const field of fields) {
                field.disabled = !editing;
            }

            ui.done.disabled =
                !editing || blocksNavigation();

            ui.confirm.disabled =
                !editing || pending ||
                approval === null;

            ui.retry.hidden =
                !editing || blocked !== "retry";

            ui.retry.disabled =
                pending || ui.retry.hidden;

            ui.reload.hidden =
                !editing ||
                !["conflict", "retry"].includes(blocked);

            ui.reload.disabled =
                pending || ui.reload.hidden;

            ui.discard.hidden =
                !editing ||
                (!dirty() && blocked === "");

            ui.discard.disabled =
                pending || ui.discard.hidden;
        }

        function populate(data) {
            const metadata = data.record.metadata;

            ui.title.value = metadata.title;
            ui.caseNumber.value = metadata.case_number;
            ui.description.value = metadata.description;
            ui.severity.value = metadata.severity;
            ui.incidentStatus.value = metadata.status;
            ui.disposition.value = metadata.disposition;

            if (timezoneField) {
                timezoneField.value =
                    data.record.settings.display_timezone;
            }
        }

        function reset() {
            generation++;
            cancelTimer();

            baseline = null;
            editing = false;
            pending = false;
            blocked = "";
            latestRecord = null;
            maintenanceWarning = false;

            clearApproval();
            clearError();
            setStatus("", "");

            for (const field of fields) {
                field.value = "";
            }

            updateControls();
        }

        function load(data) {
            reset();
            baseline = data;
            updateControls();
        }

        function open() {
            if (!baseline || editing) {
                return;
            }

            editing = true;
            populate(baseline);

            setStatus(
                maintenanceWarning
                    ? "Saved locally; recovery maintenance requires review."
                    : "All changes saved locally.",
                maintenanceWarning ? "warning" : "saved"
            );

            updateControls();
        }

        async function changeDisplayTimezone(zone) {
            if (!baseline ||
                !timezoneField ||
                blocksNavigation() ||
                typeof zone !== "string" ||
                !zone ||
                zone.length > 128) {
                return false;
            }

            if (zone === baseline.record.settings.display_timezone) {
                return true;
            }

            const wasEditing = editing;
            const originalGeneration = generation;

            if (!editing) {
                open();
            }

            timezoneField.value = zone;

            await inputChanged(true);

            if (generation !== originalGeneration) {
                return false;
            }

            const saved =
                baseline !== null &&
                baseline.record.settings.display_timezone === zone &&
                !blocksNavigation();

            if (saved && !wasEditing) {
                done();
            }

            return saved;
        }

        function scheduleSave() {
            cancelTimer();

            const scheduledGeneration = generation;

            timer = window.setTimeout(() => {
                timer = null;

                if (generation === scheduledGeneration) {
                    return save();
                }
            }, 750);
        }

        function showDuplicate(data, input) {
            clearApproval();

            if (
                typeof data.conflict_fingerprint !== "string" ||
                !/^[0-9a-f]{64}$/.test(
                    data.conflict_fingerprint
                ) ||
                !Array.isArray(data.matches) ||
                data.matches.length === 0 ||
                data.matches.length > MAX_CATALOG_ENTRIES
            ) {
                throw new Error("Invalid duplicate warning");
            }

            const identifiers = new Set();

            for (const match of data.matches) {
                if (!match ||
                    typeof match.incident_id !== "string" ||
                    !UUID_PATTERN.test(match.incident_id) ||
                    match.incident_id ===
                        baseline.record.incident_id ||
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

                ui.matches.append(item);
            }

            approval = {
                fingerprint: data.conflict_fingerprint,
                input: JSON.stringify(input),
                version: baseline.version_token
            };

            blocked = "duplicate";
            ui.duplicate.hidden = false;

            setStatus(
                "Duplicate update requires your approval.",
                "warning"
            );
        }

        function inputChanged(immediate = false) {
            if (!editing || !baseline) {
                return;
            }

            cancelTimer();
            clearApproval();

            if (blocked === "conflict" ||
                blocked === "retry") {
                updateControls();
                return;
            }

            blocked = "";
            clearError();

            if (pending) {
                setStatus(
                    "Saving; newer changes are queued.",
                    "pending"
                );
                updateControls();
                return;
            }

            if (!validInput(readInput())) {
                setStatus(
                    "Unsaved changes: review invalid fields.",
                    "warning"
                );
            } else if (!dirty()) {
                setStatus(
                    maintenanceWarning
                        ? "Saved locally; recovery maintenance requires review."
                        : "All changes saved locally.",
                    maintenanceWarning ? "warning" : "saved"
                );
            } else {
                setStatus("Unsaved changes.", "unsaved");

                if (immediate) {
                    return save();
                }

                scheduleSave();
            }

            updateControls();
        }

        async function save(confirmed = false) {
            cancelTimer();

            if (!editing || !baseline || pending) {
                return;
            }

            if (blocked && !confirmed) {
                return;
            }

            const input = readInput();

            if (!validInput(input) || !dirty()) {
                updateControls();
                return;
            }

            const original = baseline;

            const payload = {
                ...input,
                expected_revision: original.revision_exact,
                expected_version: original.version_token
            };

            if (confirmed) {
                if (!approval ||
                    approval.input !== JSON.stringify(input) ||
                    approval.version !== original.version_token) {
                    clearApproval();
                    blocked = "";
                    inputChanged();
                    return;
                }

                payload.confirm_duplicate = true;
                payload.conflict_fingerprint =
                    approval.fingerprint;
            }

            clearApproval();
            clearError();

            blocked = "";
            latestRecord = null;
            pending = true;

            setStatus("Saving changes...", "pending");
            updateControls();

            const requestGeneration = generation;
            const isCurrent = () =>
                editing &&
                generation === requestGeneration;

            try {
                const response = await requestUpdate(
                    original.record.incident_id,
                    payload
                );

                if (!isCurrent()) {
                    return;
                }

                if (response.status === 401) {
                    onUnauthorized();
                    return;
                }

                if (response.status === 200) {
                    const data = await response.json();

                    if (!isCurrent()) {
                        return;
                    }

                    validateIncidentRecord(
                        data, original.record.incident_id
                    );

                    if (
                        BigInt(data.revision_exact) !==
                            BigInt(original.revision_exact) + 1n ||
                        data.version_token === original.version_token ||
                        !sameInput(recordInput(data), input) ||
                        data.record.created_at !==
                            original.record.created_at ||
                        data.record.metadata.investigator.first_name !==
                            original.record.metadata.investigator.first_name ||
                        data.record.metadata.investigator.last_name !==
                            original.record.metadata.investigator.last_name
                    ) {
                        throw new Error(
                            "Unexpected persisted update"
                        );
                    }

                    baseline = data;
                    maintenanceWarning =
                        data.maintenance?.skipped === true ||
                        Boolean(data.maintenance?.warning);

                    onSaved(data);

                    setStatus(
                        maintenanceWarning
                            ? "Saved locally; recovery maintenance requires review."
                            : "All changes saved locally.",
                        maintenanceWarning
                            ? "warning"
                            : "saved"
                    );

                } else if (response.status === 409) {
                    const data = await response.json();

                    if (!isCurrent()) {
                        return;
                    }

                    if (data?.code === "duplicate_incident") {
                        if (sameInput(readInput(), input)) {
                            showDuplicate(data, input);
                        } else {
                            setStatus(
                                "Newer edits require duplicate review.",
                                "unsaved"
                            );
                        }

                    } else if (
                        data?.code === "duplicate_conflict_changed"
                    ) {
                        blocked = "retry";

                        showError(
                            "Duplicate conflicts changed. Retry to obtain a new review."
                        );

                        setStatus(
                            "Update not saved.",
                            "warning"
                        );

                    } else {
                        blocked = "conflict";

                        showError(
                            "Investigation changed or is unavailable. Review the latest record before discarding your edits."
                        );

                        setStatus(
                            "Update blocked by conflict.",
                            "warning"
                        );
                    }

                } else if (response.status === 400) {
                    if (sameInput(readInput(), input)) {
                        blocked = "validation";

                        showError(
                            "Update rejected. Review and correct your metadata."
                        );

                        setStatus(
                            "Changes not saved.",
                            "failed"
                        );
                    }

                } else {
                    blocked = "retry";

                    showError(
                        "Save could not be confirmed. Review the latest record or retry using the original version."
                    );

                    setStatus(
                        "Save not confirmed.",
                        "failed"
                    );
                }

            } catch {
                if (isCurrent()) {
                    blocked = "retry";

                    showError(
                        "Save could not be confirmed. Your edits remain in the editor."
                    );

                    setStatus(
                        "Save not confirmed.",
                        "failed"
                    );
                }

            } finally {
                if (isCurrent()) {
                    pending = false;
                    updateControls();
                }
            }

            if (
                isCurrent() &&
                !blocked &&
                dirty() &&
                validInput(readInput())
            ) {
                setStatus(
                    "Newer changes are waiting to save.",
                    "unsaved"
                );

                scheduleSave();

            } else if (
                isCurrent() &&
                !blocked &&
                dirty()
            ) {
                setStatus(
                    "Unsaved changes: review invalid fields.",
                    "warning"
                );
            }
        }

        async function reviewLatest() {
            if (!editing || pending || !baseline ||
                !["retry", "conflict"].includes(blocked)) {
                return;
            }

            cancelTimer();
            clearApproval();

            pending = true;
            latestRecord = null;
            updateControls();

            const requestGeneration = generation;
            const original = baseline;

            const isCurrent = () =>
                editing &&
                generation === requestGeneration;

            try {
                const response = await requestIncident(
                    original.record.incident_id
                );

                if (!isCurrent()) {
                    return;
                }

                if (response.status === 401) {
                    onUnauthorized();
                    return;
                }

                if (response.status !== 200) {
                    throw new Error("Latest record unavailable");
                }

                const data = await response.json();

                if (!isCurrent()) {
                    return;
                }

                validateIncidentRecord(
                    data, original.record.incident_id
                );

                latestRecord = data;

                if (sameInput(recordInput(data), readInput())) {
                    baseline = data;
                    blocked = "";
                    maintenanceWarning = true;
                    onSaved(data);
                    clearError();

                    setStatus(
                        "Current edits match the stored record. Recovery maintenance was not independently confirmed.",
                        "warning"
                    );

                } else if (
                    data.revision_exact ===
                        original.revision_exact &&
                    data.version_token === original.version_token
                ) {
                    blocked = "retry";

                    showError(
                        "The original version remains current. You may retry your update."
                    );

                } else {
                    blocked = "conflict";

                    onSaved(data);

                    showError(
                        "The stored investigation has changed. The read-only details show the latest record. Your unsaved edits remain above. Copy anything you need before discarding them."
                    );

                    setStatus(
                        "Conflict requires review.",
                        "warning"
                    );
                }

            } catch {
                if (isCurrent()) {
                    showError(
                        "Unable to retrieve the latest record. Your edits are preserved."
                    );
                }

            } finally {
                if (isCurrent()) {
                    pending = false;
                    updateControls();
                }
            }
        }

        function done() {
            if (!editing || blocksNavigation()) {
                return;
            }

            cancelTimer();
            editing = false;
            clearApproval();
            clearError();
            setStatus("", "");

            for (const field of fields) {
                field.value = "";
            }

            updateControls();
        }

        function discard() {
            if (!editing || pending || !baseline) {
                return;
            }

            if (blocked === "retry" ||
                blocked === "conflict") {
                if (!latestRecord) {
                    showError(
                        "Review the latest stored record before discarding your edits."
                    );
                    return;
                }

                baseline = latestRecord;
                onSaved(baseline);
            }

            cancelTimer();
            clearApproval();
            clearError();

            blocked = "";
            populate(baseline);
            done();
        }

        ui.open.addEventListener("click", open);
        ui.done.addEventListener("click", done);
        ui.discard.addEventListener("click", discard);

        ui.confirm.addEventListener("click", () =>
            save(true)
        );

        ui.retry.addEventListener("click", () => {
            if (!editing || pending || blocked !== "retry") {
                return;
            }

            if (!dirty()) {
                return reviewLatest();
            }

            if (!validInput(readInput())) {
                showError(
                    "Correct invalid fields before retrying. The previous save remains unconfirmed."
                );

                updateControls();
                return;
            }

            blocked = "";
            return inputChanged(true);
        });

        ui.reload.addEventListener("click", reviewLatest);

        for (const field of textFields) {
            field.addEventListener("input", () =>
                inputChanged(false)
            );
        }

        for (const field of selectFields) {
            field.addEventListener("change", () =>
                inputChanged(true)
            );
        }

        reset();

        return Object.freeze({
            load,
            reset,
            blocksNavigation,
            changeDisplayTimezone
        });
    }

    function createIncidentWorkspace(
        requestIncident,
        onUnauthorized,
        onBack,
        requestUpdate,
        requestTimeline,
        notifyActivity = () => {}
    ) {
        const ids = {
            section: "incident-workspace",
            back: "incident-workspace-back",
            status: "incident-workspace-status",
            error: "incident-workspace-error",
            content: "incident-workspace-content",
            title: "incident-workspace-title",
            summary: "incident-workspace-summary",
            caseNumber: "incident-detail-case",
            severity: "incident-detail-severity",
            incidentStatus: "incident-detail-status",
            disposition: "incident-detail-disposition",
            investigator: "incident-detail-investigator",
            revision: "incident-detail-revision",
            created: "incident-detail-created",
            updated: "incident-detail-updated",
            identifier: "incident-detail-id",
            description: "incident-detail-description"
        };

        const ui = Object.fromEntries(
            Object.entries(ids).map(([key, id]) =>
                [key, document.getElementById(id)]
            )
        );

        if (Object.values(ui).some(element => !element)) {
            throw new Error("Investigation workspace unavailable");
        }

        let generation = 0;
        let active = false;

        const detailsCollapse = document.getElementById(
            "investigation-details-collapse"
        );

        const timeline = typeof requestTimeline === "function" &&
            typeof window.createTimeline === "function"
            ? window.createTimeline(
                requestTimeline,
                onUnauthorized,
                () => editor.blocksNavigation(),
                zone => editor.changeDisplayTimezone(zone),
                notifyActivity
            )
            : null;

        const editor = createMetadataEditor(
            requestUpdate,
            requestIncident,
            onUnauthorized,
            data => {
                render(data);

                timeline?.setDisplayTimezone(
                    data.record.settings.display_timezone
                );

                ui.status.textContent =
                    data.maintenance?.skipped ||
                    data.maintenance?.warning
                        ? "Investigation saved; recovery maintenance requires review."
                        : "Current persisted investigation details.";
            }
        );

        const displayed = [
            ui.title,
            ui.summary,
            ui.caseNumber,
            ui.severity,
            ui.incidentStatus,
            ui.disposition,
            ui.investigator,
            ui.revision,
            ui.created,
            ui.updated,
            ui.identifier,
            ui.description
        ];

        function reset() {
            generation++;
            active = false;

            if (detailsCollapse) {
                detailsCollapse.open = false;
            }

            editor.reset();
            timeline?.reset();

            ui.section.hidden = true;
            ui.content.hidden = true;
            ui.error.hidden = true;

            ui.error.textContent = "";
            ui.status.textContent = "";
            ui.back.disabled = true;

            for (const element of displayed) {
                element.textContent = "";
            }
        }

        function showError(message) {
            ui.content.hidden = true;
            ui.status.textContent = "";
            ui.error.textContent = message;
            ui.error.hidden = false;
        }

        function render(data) {
            const record = data.record;
            const metadata = record.metadata;

            ui.title.textContent = metadata.title;
            ui.summary.textContent =
                "Revision " + data.revision_exact;

            ui.caseNumber.textContent =
                metadata.case_number || "Not assigned";

            ui.severity.textContent =
                SEVERITIES[metadata.severity];

            ui.incidentStatus.textContent =
                STATUSES[metadata.status];

            ui.disposition.textContent =
                DISPOSITIONS[metadata.disposition];

            ui.investigator.textContent = [
                metadata.investigator.first_name,
                metadata.investigator.last_name
            ].join(" ");

            ui.revision.textContent = data.revision_exact;
            ui.created.textContent = record.created_at;
            ui.updated.textContent = record.updated_at;
            ui.identifier.textContent = record.incident_id;

            ui.description.textContent =
                metadata.description || "No description provided.";

            ui.status.textContent =
                "Investigation loaded from local storage.";

            ui.content.hidden = false;
        }

        async function show(identifier) {
            reset();

            if (typeof identifier !== "string" ||
                !UUID_PATTERN.test(identifier)) {
                return;
            }

            active = true;

            ui.section.hidden = false;
            ui.back.disabled = false;
            ui.status.textContent = "Opening investigation...";

            const requestGeneration = generation;

            const isCurrent = () =>
                active && generation === requestGeneration;

            try {
                const response =
                    await requestIncident(identifier);

                if (!isCurrent()) {
                    return;
                }

                if (response.status === 401) {
                    onUnauthorized();
                    return;
                }

                if (response.status === 404) {
                    showError("Investigation no longer exists.");
                    return;
                }

                if (response.status === 409) {
                    const data = await response.json();

                    if (!isCurrent()) {
                        return;
                    }

                    if (data?.code === "recovery_required") {
                        showError(
                            "Investigation requires recovery before it can be opened."
                        );
                    } else if (data?.code === "identity_conflict") {
                        showError(
                            "Investigation identifier is ambiguous."
                        );
                    } else {
                        showError(
                            "Investigation cannot be opened due to a conflict."
                        );
                    }

                    return;
                }

                if (response.status !== 200) {
                    showError("Unable to open investigation.");
                    return;
                }

                const data = await response.json();

                if (!isCurrent()) {
                    return;
                }

                const validated =
                    validateIncidentRecord(data, identifier);

                render(validated);
                editor.load(validated);
                void timeline?.show(
                    identifier,
                    validated.record.settings.display_timezone
                );

            } catch {
                if (isCurrent()) {
                    showError(
                        "Unable to load or validate the investigation."
                    );
                }
            }
        }

        ui.back.addEventListener("click", () => {
            if (!active) {
                return;
            }

            if (editor.blocksNavigation() || timeline?.blocksNavigation()) {
                ui.status.textContent =
                    "Resolve unsaved changes before leaving this investigation.";
                return;
            }

            return onBack();
        });

        reset();

        return Object.freeze({
            show,
            reset,
            blocksNavigation: () =>
                editor.blocksNavigation() ||
                Boolean(timeline?.blocksNavigation())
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
            isPending: () => pending,
            isOpen: () => opened
        });
    }

    function validateRecoveryInspection(data, identifier) {
        const digestPattern = /^[0-9a-f]{64}$/;

        function validateCandidate(candidate) {
            if (
                !candidate ||
                typeof candidate.filename !== "string" ||
                candidate.filename.length === 0 ||
                candidate.filename.length > 255 ||
                /[\/\\:\x00-\x1f\x7f]/.test(candidate.filename) ||
                typeof candidate.kind !== "string" ||
                candidate.kind.length === 0 ||
                candidate.kind.length > 64 ||
                typeof candidate.valid !== "boolean"
            ) {
                throw new Error("Invalid recovery candidate");
            }

            if (
                candidate.sha256 !== undefined &&
                (typeof candidate.sha256 !== "string" ||
                 !digestPattern.test(candidate.sha256))
            ) {
                throw new Error("Invalid recovery digest");
            }

            if (
                candidate.problem !== undefined &&
                (typeof candidate.problem !== "string" ||
                 candidate.problem.length > 256)
            ) {
                throw new Error("Invalid recovery problem");
            }

            if (candidate.valid) {
                if (
                    !validRevision(candidate.revision_exact) ||
                    !digestPattern.test(candidate.sha256 ?? "") ||
                    Boolean(candidate.problem) ||
                    typeof candidate.title !== "string" ||
                    !candidate.title.trim() ||
                    (candidate.case_number !== undefined &&
                     typeof candidate.case_number !== "string") ||
                    typeof candidate.updated_at !== "string" ||
                    !candidate.updated_at.endsWith("Z") ||
                    !Number.isFinite(Date.parse(candidate.updated_at))
                ) {
                    throw new Error("Invalid valid-record metadata");
                }
            } else if (!candidate.problem) {
                throw new Error("Missing recovery validation problem");
            }

            return candidate;
        }

        if (
            !data ||
            data.incident_id !== identifier ||
            !UUID_PATTERN.test(identifier) ||
            !Array.isArray(data.candidates) ||
            data.candidates.length > 1000
        ) {
            throw new Error("Invalid recovery inspection");
        }

        validateCandidate(data.current);

        if (data.current.filename !== "incident.json" ||
            data.current.kind !== "current") {
            throw new Error("Invalid current recovery record");
        }

        const filenames = new Set(["incident.json"]);

        for (const candidate of data.candidates) {
            validateCandidate(candidate);

            if (
                candidate.kind === "current" ||
                filenames.has(candidate.filename)
            ) {
                throw new Error("Duplicate recovery identity");
            }

            filenames.add(candidate.filename);
        }

        return data;
    }

    function createRecoveryWorkspace(
        requestInspection,
        onUnauthorized,
        onBack,
        requestRestore
    ) {
        const ids = {
            section: "incident-recovery",
            back: "incident-recovery-back",
            refresh: "incident-recovery-refresh",
            identifier: "incident-recovery-id",
            status: "incident-recovery-status",
            error: "incident-recovery-error",
            content: "incident-recovery-content",
            current: "incident-recovery-current",
            list: "incident-recovery-list",
            restorePanel: "incident-restore-panel",
            selection: "incident-restore-selection",
            approval: "incident-restore-approval",
            cancel: "incident-restore-cancel",
            submit: "incident-restore-submit"
        };

        const ui = Object.fromEntries(
            Object.entries(ids).map(([key, id]) =>
                [key, document.getElementById(id)]
            )
        );

        if (Object.values(ui).some(element => !element)) {
            throw new Error("Recovery interface unavailable");
        }

        let identifier = null;
        let generation = 0;
        let pending = false;
        let restoring = false;
        let inspection = null;
        let selected = null;
        let selectionButtons = [];
        let uncertain = false;

        function safeCurrent(candidate) {
            if (!candidate) {
                return false;
            }

            const problem = candidate.problem || "";
            const digest = candidate.sha256 || "";

            if (problem === "file_missing") {
                return !candidate.valid && digest === "";
            }

            return /^[0-9a-f]{64}$/.test(digest) &&
                (
                    (candidate.valid && problem === "") ||
                    (!candidate.valid &&
                     ["invalid_record", "incident_id_mismatch"]
                         .includes(problem))
                );
        }

        function eligible(candidate) {
            return Boolean(
                candidate &&
                candidate.valid &&
                ["snapshot", "pending"].includes(candidate.kind) &&
                /^[0-9a-f]{64}$/.test(candidate.sha256 || "") &&
                candidate.filename.length <= 128 &&
                candidate.filename.endsWith(".json") &&
                !candidate.filename.includes("..") &&
                !/[\/\\:]/.test(candidate.filename)
            );
        }

        function updateRestoreControls() {
            const available = Boolean(
                inspection &&
                safeCurrent(inspection.current) &&
                !pending &&
                !restoring
            );

            const selectionValid = Boolean(
                available &&
                selected &&
                inspection.candidates.includes(selected) &&
                eligible(selected)
            );

            ui.restorePanel.hidden = selected === null;
            ui.approval.disabled = !selectionValid;
            ui.cancel.disabled = restoring || selected === null;

            ui.submit.disabled =
                !selectionValid || !ui.approval.checked;

            ui.back.disabled = restoring;
            ui.refresh.disabled =
                identifier === null || pending || restoring;

            for (const entry of selectionButtons) {
                entry.button.disabled = !available;

                if (entry.candidate === selected) {
                    entry.item.classList.add("recovery-selected");
                } else {
                    entry.item.classList.remove("recovery-selected");
                }
            }
        }

        function clearSelection() {
            selected = null;
            ui.approval.checked = false;
            ui.selection.textContent = "";
            updateRestoreControls();
        }

        function selectCandidate(candidate, inspected) {
            if (
                pending ||
                restoring ||
                inspection !== inspected ||
                !inspection ||
                !safeCurrent(inspection.current) ||
                !inspection.candidates.includes(candidate) ||
                !eligible(candidate)
            ) {
                return;
            }

            selected = candidate;
            ui.approval.checked = false;

            ui.selection.textContent =
                "Selected revision: " + candidate.revision_exact +
                "\nFile: " + candidate.filename +
                "\nTitle: " + candidate.title +
                "\nSHA-256: " + candidate.sha256 +
                "\nHistorical content will replace the current record.";

            updateRestoreControls();
        }

        function clearResults() {
            inspection = null;
            selectionButtons = [];
            clearSelection();
            ui.content.hidden = true;
            ui.current.replaceChildren();
            ui.list.replaceChildren();
            ui.error.textContent = "";
            ui.error.hidden = true;
        }

        function reset() {
            generation++;
            identifier = null;
            pending = false;
            restoring = false;
            uncertain = false;

            clearResults();

            ui.section.hidden = true;
            ui.identifier.textContent = "";
            ui.status.textContent = "";
            ui.back.disabled = true;
            ui.refresh.disabled = true;
        }

        function showError(message) {
            clearResults();

            ui.status.textContent = "";
            ui.error.textContent = message;
            ui.error.hidden = false;
        }

        function addDetail(parent, label, value, className) {
            const element = document.createElement("p");

            if (className) {
                element.classList.add(className);
            }

            element.textContent = label + ": " + value;

            parent.append(element);
        }

        function renderCandidate(candidate, tagName) {
            const item = document.createElement(tagName);

            item.classList.add("recovery-record");

            item.classList.add(
                candidate.valid
                    ? "recovery-valid"
                    : "recovery-invalid"
            );

            const title = document.createElement("h4");
            title.textContent = candidate.filename;

            item.append(title);

            addDetail(item, "Type", candidate.kind);

            addDetail(
                item,
                "Validation",
                candidate.valid
                    ? "Valid record"
                    : "Invalid or unavailable record"
            );

            if (candidate.valid) {
                addDetail(
                    item, "Revision", candidate.revision_exact
                );

                addDetail(item, "Title", candidate.title);

                addDetail(
                    item,
                    "Case number",
                    candidate.case_number || "Not assigned"
                );

                addDetail(
                    item,
                    "Last modified (UTC)",
                    candidate.updated_at
                );
            } else {
                addDetail(
                    item,
                    "Validation problem",
                    candidate.problem
                );
            }

            addDetail(
                item,
                "SHA-256",
                candidate.sha256 || "Unavailable",
                "recovery-digest"
            );

            return item;
        }

        function render(data) {
            inspection = data;
            selectionButtons = [];
            clearSelection();

            ui.current.replaceChildren(
                renderCandidate(data.current, "div")
            );

            ui.list.replaceChildren();

            for (const candidate of data.candidates) {
                const item = renderCandidate(candidate, "li");

                if (
                    eligible(candidate) &&
                    safeCurrent(data.current)
                ) {
                    const button =
                        document.createElement("button");

                    button.type = "button";
                    button.textContent = "Select for Restoration";

                    button.classList.add("secondary-button");
                    button.classList.add("recovery-select-button");

                    button.addEventListener("click", () =>
                        selectCandidate(candidate, data)
                    );

                    item.append(button);

                    selectionButtons.push({
                        button,
                        item,
                        candidate
                    });
                }

                ui.list.append(item);
            }

            const validCount = data.candidates.filter(
                candidate => candidate.valid
            ).length;

            ui.status.textContent =
                `${data.candidates.length} recovery files; ` +
                `${validCount} valid records. Read-only inspection.`;

            if (!safeCurrent(data.current)) {
                ui.status.textContent +=
                    " Current record state does not permit safe restoration.";
            }

            if (uncertain) {
                ui.status.textContent +=
                    " Previous restoration outcome was uncertain. " +
                    "Review the current revision before approving any new restoration.";
            }

            ui.content.hidden = false;
            updateRestoreControls();
        }

        async function refresh() {
            if (identifier === null || pending || restoring) {
                return;
            }

            const requestedID = identifier;
            const requestGeneration = generation;

            const isCurrent = () =>
                generation === requestGeneration &&
                identifier === requestedID;

            clearResults();

            pending = true;
            ui.refresh.disabled = true;

            ui.status.textContent =
                "Inspecting local recovery files...";

            try {
                const response =
                    await requestInspection(requestedID);

                if (!isCurrent()) {
                    return;
                }

                if (response.status === 401) {
                    onUnauthorized();
                    return;
                }

                if (response.status === 404) {
                    showError(
                        "Investigation directory not found."
                    );
                    return;
                }

                if (response.status === 409) {
                    const data = await response.json();

                    if (!isCurrent()) {
                        return;
                    }

                    if (data?.code === "identity_conflict") {
                        showError(
                            "Investigation identity is ambiguous. Recovery is blocked."
                        );
                    } else if (
                        data?.code === "recovery_scan_limit"
                    ) {
                        showError(
                            "Recovery inspection exceeds the supported file limit."
                        );
                    } else {
                        showError(
                            "Recovery inspection is blocked by a conflict."
                        );
                    }

                    return;
                }

                if (response.status !== 200) {
                    showError(
                        "Unable to inspect local recovery files."
                    );
                    return;
                }

                const data = await response.json();

                if (!isCurrent()) {
                    return;
                }

                render(
                    validateRecoveryInspection(
                        data, requestedID
                    )
                );

            } catch {
                if (isCurrent()) {
                    showError(
                        "Unable to load or validate recovery information."
                    );
                }
            } finally {
                if (isCurrent()) {
                    pending = false;
                    updateRestoreControls();
                }
            }
        }

        async function restoreSelected() {
            if (
                identifier === null ||
                pending ||
                restoring ||
                !inspection ||
                !selected ||
                !ui.approval.checked ||
                !safeCurrent(inspection.current) ||
                !inspection.candidates.includes(selected) ||
                !eligible(selected)
            ) {
                return;
            }

            const requestedID = identifier;
            const requestGeneration = generation;
            const inspected = inspection;
            const candidate = selected;

            const payload = {
                confirm_restore: true,
                kind: candidate.kind,
                filename: candidate.filename,
                sha256: candidate.sha256,
                current_sha256: inspected.current.sha256 || "",
                current_problem: inspected.current.problem || ""
            };

            let highestRevision = 0n;

            for (const item of [
                inspected.current,
                ...inspected.candidates
            ]) {
                if (item.valid) {
                    const revision = BigInt(item.revision_exact);

                    if (revision > highestRevision) {
                        highestRevision = revision;
                    }
                }
            }

            const isCurrent = () =>
                generation === requestGeneration &&
                identifier === requestedID;

            restoring = true;
            ui.approval.checked = false;
            ui.error.textContent = "";
            ui.error.hidden = true;

            ui.status.textContent =
                "Restoring selected investigation record...";

            updateRestoreControls();

            try {
                const response = await requestRestore(
                    requestedID, payload
                );

                if (!isCurrent()) {
                    return;
                }

                if (response.status === 401) {
                    onUnauthorized();
                    return;
                }

                if (response.status === 409) {
                    const data = await response.json();

                    if (!isCurrent()) {
                        return;
                    }

                    const conflicts = [
                        "recovery_current_changed",
                        "recovery_candidate_changed",
                        "identity_conflict",
                        "recovery_scan_limit",
                        "revision_exhausted",
                        "timestamp_conflict",
                        "profile_required"
                    ];

                    if (!conflicts.includes(data?.code)) {
                        throw new Error(
                            "Unrecognized restoration conflict"
                        );
                    }

                    showError(
                        "Restoration blocked: " + data.code +
                        ". Inspect recovery files again before restoring."
                    );

                    return;
                }

                if (response.status !== 200) {
                    throw new Error(
                        "Restoration outcome not confirmed"
                    );
                }

                const data = await response.json();

                if (!isCurrent()) {
                    return;
                }

                validateIncidentRecord(data, requestedID);

                if (
                    data.source_revision_exact !==
                        candidate.revision_exact ||
                    BigInt(data.revision_exact) <= highestRevision ||
                    typeof data.original_preserved !== "boolean" ||
                    (
                        inspected.current.problem !== "file_missing" &&
                        !data.original_preserved
                    ) ||
                    data.record.metadata.title !== candidate.title ||
                    data.record.metadata.case_number !==
                        (candidate.case_number || "") ||
                    !data.maintenance ||
                    typeof data.maintenance.skipped !== "boolean" ||
                    (
                        data.maintenance.warning !== undefined &&
                        typeof data.maintenance.warning !== "string"
                    )
                ) {
                    throw new Error(
                        "Unexpected restoration response"
                    );
                }

                uncertain = false;
                clearResults();

                ui.status.textContent =
                    "Restoration completed. Source revision " +
                    data.source_revision_exact +
                    " is now authoritative as revision " +
                    data.revision_exact + "." +
                    (
                        data.original_preserved
                            ? " Original record preserved."
                            : " No original record was available."
                    ) +
                    (
                        data.maintenance.skipped ||
                        data.maintenance.warning
                            ? " Recovery maintenance requires review."
                            : ""
                    ) +
                    " Refresh to inspect the resulting records.";

            } catch {
                if (isCurrent()) {
                    uncertain = true;

                    showError(
                        "Restoration outcome is unconfirmed. " +
                        "Do not retry automatically. Refresh recovery " +
                        "information and review the current record."
                    );
                }
            } finally {
                if (isCurrent()) {
                    restoring = false;
                    updateRestoreControls();
                }
            }
        }

        function show(requestedID) {
            reset();

            if (
                typeof requestedID !== "string" ||
                !UUID_PATTERN.test(requestedID)
            ) {
                return;
            }

            identifier = requestedID;

            ui.section.hidden = false;
            ui.back.disabled = false;
            ui.identifier.textContent =
                "Investigation ID: " + identifier;

            return refresh();
        }

        ui.back.addEventListener("click", () => {
            if (identifier !== null && !restoring) {
                return onBack();
            }
        });

        ui.refresh.addEventListener("click", refresh);

        ui.approval.addEventListener(
            "change", updateRestoreControls
        );

        ui.cancel.addEventListener("click", () => {
            if (!restoring) {
                clearSelection();
            }
        });

        ui.submit.addEventListener("click", restoreSelected);

        reset();

        return Object.freeze({
            show,
            reset,
            blocksNavigation: () => restoring
        });
    }

    function createIncidentCatalog(requestCatalog, onUnauthorized, requestCreate, requestIncident, requestUpdate, requestRestore, requestTimeline, notifyActivity = () => {}) {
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

        const workspace = createIncidentWorkspace(
            requestIncident,
            onUnauthorized,
            show,
            requestUpdate,
            requestTimeline,
            notifyActivity
        );

        const recovery = createRecoveryWorkspace(
            identifier => requestIncident(identifier, true),
            onUnauthorized,
            show,
            requestRestore
        );

        async function openRecovery(entry) {
            if (!active ||
                pending ||
                creation.isPending() ||
                !entries.includes(entry) ||
                !["available", "recovery_required"].includes(entry.state)) {
                return;
            }

            if (creation.isOpen()) {
                ui.status.textContent =
                    "Finish or cancel investigation creation before inspecting recovery.";
                return;
            }

            reset();

            await recovery.show(entry.id);
        }

        async function openIncident(entry) {
            if (!active ||
                pending ||
                creation.isPending() ||
                !entries.includes(entry) ||
                entry.state !== "available") {
                return;
            }

            if (creation.isOpen()) {
                ui.status.textContent =
                    "Finish or cancel investigation creation before opening another investigation.";
                return;
            }

            reset();

            await workspace.show(entry.id);
        }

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

                if (entry.state === "available") {
                    const button =
                        document.createElement("button");

                    button.type = "button";
                    button.classList.add("secondary-button");
                    button.classList.add("incident-open-button");
                    button.textContent = "Open Investigation";

                    button.addEventListener("click", () =>
                        openIncident(entry)
                    );

                    item.append(button);
                }

                if (
                    entry.state === "available" ||
                    entry.state === "recovery_required"
                ) {
                    const recoveryButton =
                        document.createElement("button");

                    recoveryButton.type = "button";
                    recoveryButton.classList.add(
                        "secondary-button"
                    );
                    recoveryButton.textContent =
                        "Inspect Recovery";

                    recoveryButton.addEventListener(
                        "click",
                        () => openRecovery(entry)
                    );

                    item.append(recoveryButton);
                }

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
            workspace.reset();
            recovery.reset();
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
            isCreationPending: () => creation.isPending(),
            hasUnresolvedEdits: () =>
                workspace.blocksNavigation() ||
                recovery.blocksNavigation()
        });
    }

    window.createIncidentCatalog = createIncidentCatalog;
})();
