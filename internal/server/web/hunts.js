"use strict";

(() => {
    const UUID =
        /^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/;

    const STATUSES = Object.freeze({
        open: "Open",
        in_progress: "In progress",
        on_hold: "On hold",
        closed: "Closed"
    });

    function createHuntWorkspace(request, onUnauthorized) {
        const ids = {
            section: "hunt-workspace",
            catalog: "hunt-catalog",
            list: "hunt-list",
            refresh: "hunt-refresh",
            search: "hunt-search",
            create: "hunt-create-form",
            title: "hunt-create-title",
            caseNumber: "hunt-create-case",
            objective: "hunt-create-objective",
            scope: "hunt-create-scope",
            submit: "hunt-create-submit",
            detail: "hunt-detail",
            back: "hunt-back",
            heading: "hunt-detail-title",
            metadata: "hunt-detail-metadata",
            summary: "hunt-detail-summary",
            status: "hunt-status",
            error: "hunt-error",
            iocs: "hunt-count-iocs",
            ioas: "hunt-count-ioas",
            ttps: "hunt-count-ttps",
            activities: "hunt-count-activities",
            completed: "hunt-count-completed"
        };

        const ui = Object.fromEntries(
            Object.entries(ids).map(([key, id]) =>
                [key, document.getElementById(id)]
            )
        );

        if (Object.values(ui).some(element => !element)) {
            throw new Error("Threat hunting interface unavailable");
        }

        let active = false;
        let pending = false;
        let generation = 0;
        let entries = [];
        let record = null;
        let selectedTab = "overview";

        const tabs = Object.fromEntries(
            ["overview", "intelligence", "activities", "assessment", "presenter", "history"]
                .map(name => [
                    name,
                    {
                        button: document.getElementById(
                            "hunt-tab-" + name
                        ),
                        panel: document.getElementById(
                            "hunt-" + name + "-panel"
                        )
                    }
                ])
        );

        const objective = document.getElementById(
            "hunt-overview-objective"
        );

        const scope = document.getElementById(
            "hunt-overview-scope"
        );

        const intelligenceUI = window.createHuntIntelligence({
            request,
            execute,
            checkedJSON,
            getRecord: () => record,
            onSaved: (data, identifier) => {
                record = validateRecord(data, identifier);
                renderRecord();
            }
        });

        const workflowUI = window.createHuntWorkflow({
            request,
            execute,
            checkedJSON,
            getRecord: () => record,
            intelligenceHasEdits: () =>
                intelligenceUI.hasUnresolvedEdits(),
            onSaved: (data, identifier) => {
                record = validateRecord(data, identifier);
                renderRecord();
                ui.status.textContent = "Hunt changes saved.";
            }
        });

        function showTab(name) {
            if (!Object.hasOwn(tabs, name)) return;

            selectedTab = name;

            for (const [key, tab] of Object.entries(tabs)) {
                const selected = key === name;

                tab.panel.hidden = !selected;

                tab.button.setAttribute(
                    "aria-pressed", String(selected)
                );

                tab.button.classList.toggle(
                    "primary-button", selected
                );

                tab.button.classList.toggle(
                    "secondary-button", !selected
                );
            }
        }

        for (const [name, tab] of Object.entries(tabs)) {
            tab.button.addEventListener("click", () => {
                if (pending || name === selectedTab) return;

                if (
                    intelligenceUI.hasUnresolvedEdits() ||
                    workflowUI.hasUnresolvedEdits()
                ) {
                    window.alert(
                        "Save or cancel the open editor or import before switching tabs."
                    );
                    return;
                }

                showTab(name);
            });
        }

        function clearError() {
            ui.error.hidden = true;
            ui.error.textContent = "";
        }

        function showError(message) {
            ui.error.textContent = message;
            ui.error.hidden = false;
        }

        function validRevision(value) {
            return Number.isSafeInteger(value) && value > 0;
        }

        function validCatalog(data) {
            if (!Array.isArray(data) || data.length > 10000) {
                throw new Error("Invalid hunt catalog");
            }

            const seen = new Set();

            for (const entry of data) {
                if (!entry ||
                    typeof entry.hunt_id !== "string" ||
                    !UUID.test(entry.hunt_id) ||
                    seen.has(entry.hunt_id) ||
                    typeof entry.title !== "string" ||
                    typeof entry.case_number !== "string" ||
                    !validRevision(entry.revision) ||
                    !Object.hasOwn(STATUSES, entry.status)) {
                    throw new Error("Invalid hunt catalog entry");
                }

                seen.add(entry.hunt_id);
            }

            return data;
        }

        function validateRecord(data, expectedID) {
            if (!data ||
                data.schema_version !== 1 ||
                typeof data.hunt_id !== "string" ||
                !UUID.test(data.hunt_id) ||
                (expectedID && data.hunt_id !== expectedID) ||
                !validRevision(data.revision) ||
                typeof data.metadata?.title !== "string" ||
                typeof data.metadata?.case_number !== "string" ||
                typeof data.metadata?.investigator !== "string" ||
                !Object.hasOwn(STATUSES, data.metadata.status) ||
                !data.intelligence ||
                !Array.isArray(data.activities) ||
                !data.assessment) {
                throw new Error("Invalid hunt record");
            }

            return data;
        }

        function setPending(value) {
            pending = value;

            intelligenceUI.setPending(value);
            workflowUI.setPending(value);

            for (const tab of Object.values(tabs)) {
                tab.button.disabled = value;
            }

            for (const element of [
                ui.refresh,
                ui.search,
                ui.title,
                ui.caseNumber,
                ui.objective,
                ui.scope,
                ui.submit,
                ui.back
            ]) {
                element.disabled = value;
            }

            for (const button of ui.list.querySelectorAll("button")) {
                button.disabled = value;
            }
        }

        function hasUnresolvedEdits() {
            if (intelligenceUI.hasUnresolvedEdits() ||
                workflowUI.hasUnresolvedEdits()) {
                return true;
            }
            return [
                ui.title,
                ui.caseNumber,
                ui.objective,
                ui.scope
            ].some(field => field.value !== "");
        }

        function renderCatalog() {
            ui.list.replaceChildren();

            const search = ui.search.value.trim().toLowerCase();

            const visible = entries.filter(entry =>
                [entry.title, entry.case_number, entry.status]
                    .join(" ")
                    .toLowerCase()
                    .includes(search)
            );

            ui.status.textContent =
                visible.length + " threat hunt(s)";

            for (const entry of visible) {
                const item = document.createElement("li");
                item.className = "hunt-entry";

                const title = document.createElement("h4");
                title.textContent = entry.title;

                const details = document.createElement("p");
                details.className = "muted";

                details.textContent = [
                    entry.case_number || "No case number",
                    STATUSES[entry.status],
                    "Revision " + entry.revision
                ].join(" | ");

                const open = document.createElement("button");
                open.type = "button";
                open.className = "secondary-button";
                open.textContent = "Open Hunt";
                open.disabled = pending;

                open.addEventListener("click", () => {
                    void openHunt(entry.hunt_id);
                });

                item.append(title, details, open);
                ui.list.append(item);
            }
        }

        function renderRecord() {
            if (!record) return;

            const intelligence = record.intelligence;

            ui.heading.textContent = record.metadata.title;

            ui.metadata.textContent = [
                record.metadata.case_number || "No case number",
                STATUSES[record.metadata.status],
                record.metadata.investigator,
                "Revision " + record.revision
            ].join(" | ");

            ui.summary.textContent =
                intelligence.summary || "No intelligence summary recorded.";

            ui.iocs.textContent = (intelligence.iocs || []).length;
            ui.ioas.textContent = (intelligence.ioas || []).length;
            ui.ttps.textContent = (intelligence.ttps || []).length;
            ui.activities.textContent = record.activities.length;

            ui.completed.textContent =
                record.activities.filter(
                    activity => activity.status === "completed"
                ).length;

            ui.catalog.hidden = true;
            ui.detail.hidden = false;
            objective.textContent =
                record.metadata.objective || "Not recorded.";

            scope.textContent =
                record.metadata.scope || "Not recorded.";

            intelligenceUI.render(record);
            workflowUI.render(record);

            showTab(selectedTab);

            ui.status.textContent = "Hunt loaded.";
        }

        async function execute(operation, errorMessage) {
            if (!active || pending) return;

            const currentGeneration = generation;

            const current = () =>
                active && generation === currentGeneration;

            clearError();
            setPending(true);

            try {
                await operation(current);
            } catch {
                if (current()) {
                    showError(errorMessage);
                }
            } finally {
                if (current()) {
                    setPending(false);
                }
            }
        }

        async function checkedJSON(response, current, expected) {
            if (!current()) return null;

            if (response.status === 401) {
                onUnauthorized();
                return null;
            }

            if (response.status === 503) {
                showError("Threat hunting storage is unavailable.");
                return null;
            }

            if (response.status !== expected) {
                showError(
                    "Unable to complete hunt request (HTTP " +
                    response.status + ")."
                );
                return null;
            }

            const data = await response.json();

            return current() ? data : null;
        }

        function refresh() {
            return execute(async current => {
                ui.status.textContent = "Loading threat hunts...";

                const response = await request("/api/hunts", "GET");

                const data = await checkedJSON(
                    response, current, 200
                );

                if (data === null) return;

                entries = validCatalog(data);

                renderCatalog();
            }, "Unable to load threat hunts.");
        }

        function openHunt(identifier) {
            if (!UUID.test(identifier)) return;

            if (hasUnresolvedEdits() &&
                !window.confirm("Discard the unfinished new hunt?")) {
                return;
            }

            return execute(async current => {
                const response = await request(
                    "/api/hunts/" + identifier,
                    "GET"
                );

                const data = await checkedJSON(
                    response, current, 200
                );

                if (data === null) return;

                record = validateRecord(data, identifier);

                ui.create.reset();

                renderRecord();
            }, "Unable to open threat hunt.");
        }

        function createHunt(event) {
            event.preventDefault();

            const payload = {
                title: ui.title.value.trim(),
                case_number: ui.caseNumber.value.trim(),
                objective: ui.objective.value,
                scope: ui.scope.value
            };

            if (!payload.title) {
                showError("Enter a hunt title.");
                return;
            }

            return execute(async current => {
                const response = await request(
                    "/api/hunts", "POST", payload
                );

                const data = await checkedJSON(
                    response, current, 201
                );

                if (data === null) return;

                record = validateRecord(data);

                ui.create.reset();

                renderRecord();
            }, "Creation could not be confirmed. Refresh before retrying.");
        }

        function openIntelligenceBank(identifier) {
            if (!record || pending) return;

            if (
                intelligenceUI.hasUnresolvedEdits() ||
                workflowUI.hasUnresolvedEdits()
            ) {
                window.alert("Save or cancel unfinished changes first.");
                return;
            }

            showTab("intelligence");

            const section =
                document.getElementById(identifier);

            if (!section) return;

            if (section.tagName === "DETAILS") {
                section.open = true;
            }

            section.scrollIntoView({
                behavior: "smooth",
                block: "start"
            });
        }

        for (const [metric, target] of [
            ["iocs", "hunt-ioc-bank"],
            ["ioas", "hunt-ioa-bank"],
            ["ttps", "hunt-ttp-bank"]
        ]) {
            document.getElementById(
                "hunt-metric-" + metric
            ).addEventListener("click", () => {
                openIntelligenceBank(target);
            });
        }

        for (const metric of ["activities", "completed"]) {
            document.getElementById(
                "hunt-metric-" + metric
            ).addEventListener("click", () => {
                if (!record || pending) return;

                if (
                    intelligenceUI.hasUnresolvedEdits() ||
                    workflowUI.hasUnresolvedEdits()
                ) {
                    window.alert("Save or cancel unfinished changes first.");
                    return;
                }

                showTab("activities");
                workflowUI.filterActivities(metric);
                tabs.activities.panel.scrollIntoView({
                    behavior: "smooth",
                    block: "start"
                });
            });
        }

        function clearRecord() {
            intelligenceUI.reset();
            workflowUI.reset();

            objective.textContent = "";
            scope.textContent = "";

            showTab("overview");
            record = null;

            for (const element of [
                ui.heading,
                ui.metadata,
                ui.summary,
                ui.iocs,
                ui.ioas,
                ui.ttps,
                ui.activities,
                ui.completed
            ]) {
                element.textContent = "";
            }
        }

        function reset() {
            generation++;
            active = false;
            entries = [];

            clearRecord();
            clearError();

            ui.create.reset();
            ui.search.value = "";
            ui.list.replaceChildren();
            ui.status.textContent = "";

            ui.section.hidden = true;
            ui.detail.hidden = true;
            ui.catalog.hidden = false;

            setPending(false);
        }

        function show() {
            reset();

            active = true;
            ui.section.hidden = false;

            return refresh();
        }

        ui.create.addEventListener("submit", createHunt);
        ui.refresh.addEventListener("click", refresh);
        ui.search.addEventListener("input", renderCatalog);

        ui.back.addEventListener("click", () => {
            if (pending) return;

            if (hasUnresolvedEdits() &&
                !window.confirm("Discard unfinished threat hunting changes?")) {
                return;
            }

            clearRecord();

            ui.detail.hidden = true;
            ui.catalog.hidden = false;

            void refresh();
        });

        reset();

        return Object.freeze({
            show,
            reset,
            isPending: () => pending,
            hasUnresolvedEdits
        });
    }

    window.createHuntWorkspace = createHuntWorkspace;
})();
