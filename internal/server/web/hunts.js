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

    function createHuntWorkspace(request, onUnauthorized, notifyActivity = () => {}) {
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

        let quickConnection = null;
        let pinnedInputUnavailable = false;
        let quickReviewRequired = false;
        const quickOpen = document.createElement("button");
        quickOpen.type = "button";
        quickOpen.className = "primary-button";
        quickOpen.textContent = "Input Window";
        const quickClose = document.createElement("button");
        quickClose.type = "button";
        quickClose.className = "secondary-button";
        quickClose.textContent = "Close Input Window";
        const quickActions = document.createElement("div");
        quickActions.className = "hunt-actions";
        quickActions.append(quickOpen, quickClose);
        ui.detail.prepend(quickActions);

        function quickControls() {
            quickOpen.disabled = !active || !record || pending || Boolean(quickConnection) || quickReviewRequired;
            quickClose.hidden = !quickConnection;
            quickClose.disabled = pending || Boolean(quickConnection?.saving);
        }
        function closeQuickInput() {
            const connection = quickConnection;
            quickConnection = null;
            if (connection) {
                clearInterval(connection.timer);
                try { connection.channel.postMessage({type: "close"}); }
                finally {
                    connection.channel.close();
                    connection.pinnedWindow?.close();
                }
            }
            quickControls();
        }
        function suggestions() {
            // Send only reusable input choices, not complete hunt records.
            const values = [];
            for (const property of ["category", "platform", "query_language"]) {
                for (const value of new Set(record.activities.map(item => item[property]).filter(Boolean))) {
                    values.push({[property]: value});
                }
            }
            return values;
        }
        function validQuickActivity(value) {
            if (!value || typeof value !== "object" || Array.isArray(value)) return false;
            const limits = {title: 250, category: 100, platform: 250, description: 20000,
                query_language: 50, query: 100000, findings: 20000, limitations: 20000};
            const times = ["search_start", "search_end", "executed_at"];
            const keys = [...Object.keys(limits), ...times, "status", "disposition", "result_count"];
            return Object.keys(value).length === keys.length &&
                keys.every(key => Object.hasOwn(value, key)) &&
                Object.entries(limits).every(([key, max]) => typeof value[key] === "string" &&
                    Array.from(value[key]).length <= max) && value.title.trim().length > 0 &&
                value.category.trim().length > 0 &&
                times.every(key => value[key] === null || (typeof value[key] === "string" &&
                    /^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}\.\d{3}Z$/.test(value[key]) &&
                    Number.isFinite(Date.parse(value[key])))) &&
                (!value.search_start || !value.search_end || Date.parse(value.search_start) <= Date.parse(value.search_end)) &&
                (value.result_count === null || (Number.isSafeInteger(value.result_count) && value.result_count >= 0)) &&
                ["pending", "in_progress", "completed"].includes(value.status) &&
                ["not_assessed", "no_matches", "benign", "suspicious", "malicious", "inconclusive", "visibility_gap", "not_applicable"].includes(value.disposition);
        }
        function openQuickInput() {
            if (!active || !record || pending || quickConnection || quickReviewRequired ||
                intelligenceUI.hasUnresolvedEdits() || workflowUI.hasUnresolvedEdits()) {
                showError("Finish pending hunt changes first. If a save was unconfirmed, reopen the hunt and review activities.");
                return;
            }
            if (typeof BroadcastChannel !== "function" || typeof window.crypto?.getRandomValues !== "function") {
                showError("Input Window unavailable. Use New Activity in the main workspace.");
                return;
            }
            const capability = Array.from(window.crypto.getRandomValues(new Uint8Array(16)),
                byte => byte.toString(16).padStart(2, "0")).join("");
            const channel = new BroadcastChannel("dfir-hunt-quick-" + capability);
            const connection = {channel, identifier: record.hunt_id, generation, sequence: 0,
                connected: false, saving: false, uncertain: false, lastContact: Date.now(), timer: null};
            quickConnection = connection;
            const current = () => quickConnection === connection && active &&
                generation === connection.generation && record?.hunt_id === connection.identifier;
            const reply = data => { if (current()) channel.postMessage(data); };
            const failed = () => {
                if (!current()) return;
                pinnedInputUnavailable = true;
                closeQuickInput();
                showError("Pinned mode unavailable. Click Input Window again for a normal popup, or use New Activity.");
            };
            channel.addEventListener("message", async event => {
                if (!current()) return;
                const data = event.data;
                if (!data || typeof data.type !== "string") return;
                connection.lastContact = Date.now();
                if (data.type === "hello") {
                    connection.connected = true;
                    reply({type: "ready", title: record.metadata.title, suggestions: suggestions()});
                    return;
                }
                if (data.type === "closed") {
                    if (connection.saving) quickReviewRequired = true;
                    closeQuickInput();
                    return;
                }
                if (!connection.connected) return;
                if (data.type === "heartbeat") { reply({type: "heartbeat"}); return; }
                if (data.type === "activity") {
                    if (!connection.uncertain) await notifyActivity();
                    return;
                }
                if (data.type !== "add" || !Number.isSafeInteger(data.sequence) ||
                    data.sequence !== connection.sequence + 1) return;
                connection.sequence = data.sequence;
                const respond = (type, message) => reply({type, sequence: data.sequence, message});
                if (connection.uncertain || connection.saving || pending || quickReviewRequired ||
                    intelligenceUI.hasUnresolvedEdits() || workflowUI.hasUnresolvedEdits() ||
                    !validQuickActivity(data.activity)) {
                    respond("rejected", "Resolve pending edits or invalid fields. Your draft was retained.");
                    return;
                }
                const before = record;
                connection.saving = true;
                const markUncertain = () => {
                    connection.uncertain = true;
                    quickReviewRequired = true;
                    showError("Save not confirmed or hunt revision changed. Close Input Window and reopen the hunt before retrying.");
                    respond("uncertain");
                };
                try {
                    await execute(async valid => {
                        try {
                            const response = await request("/api/hunts/" + connection.identifier + "/activities", "POST",
                                {revision: before.revision, activity: data.activity});
                            if (!valid()) return;
                            if (response.status === 401) { onUnauthorized(); return; }
                            if ([400, 413, 429].includes(response.status)) {
                                respond("rejected", "Activity rejected. Review the fields and try again.");
                                return;
                            }
                            if (response.status !== 201) { markUncertain(); return; }
                            const saved = validateRecord(await response.json(), connection.identifier);
                            if (!valid()) return;
                            if (saved.revision !== before.revision + 1 || saved.activities.length !== before.activities.length + 1) {
                                markUncertain(); return;
                            }
                            record = saved;
                            renderRecord();
                            ui.status.textContent = "Hunt activity saved locally.";
                            reply({type: "saved", sequence: data.sequence, suggestions: suggestions()});
                        } catch { if (valid()) markUncertain(); }
                    }, "Activity save could not be confirmed.");
                } finally {
                    connection.saving = false;
                    quickControls();
                }
            });
            connection.timer = setInterval(() => {
                if (!current()) return;
                if (Date.now() - connection.lastContact > (connection.connected ? 120000 : 30000)) {
                    if (connection.saving) quickReviewRequired = true;
                    closeQuickInput();
                    showError("Input Window disconnected. Check browser popup settings.");
                    return;
                }
                reply({type: "heartbeat"});
            }, 3000);
            try {
                if (!pinnedInputUnavailable && typeof window.documentPictureInPicture?.requestWindow === "function") {
                    window.documentPictureInPicture.requestWindow({width: 460, height: 720}).then(async pip => {
                        if (!current()) { pip.close(); return; }
                        connection.pinnedWindow = pip;
                        const doc = pip.document;
                        doc.title = "DFIR Timeline - Hunt Input Window";
                        pip.addEventListener("pagehide", () => {
                            connection.pinnedWindow = null;
                            if (current()) {
                                if (connection.saving) quickReviewRequired = true;
                                closeQuickInput();
                            }
                        }, {once: true});
                        const response = await fetch("/hunt-quick-input", {cache: "no-store", credentials: "omit", redirect: "error"});
                        if (!response.ok) throw new Error("Input Window unavailable");
                        const html = new DOMParser().parseFromString(await response.text(), "text/html");
                        if (!current()) { pip.close(); return; }
                        const policy = doc.createElement("meta");
                        policy.httpEquiv = "Content-Security-Policy";
                        policy.content = "default-src 'none'; script-src " + location.origin + "; style-src " + location.origin + "; img-src " + location.origin + "/assets/icon.png; connect-src 'none'; object-src 'none'; base-uri 'none'; form-action 'none'";
                        doc.head.prepend(policy);
                        const stylesheet = doc.createElement("link");
                        stylesheet.rel = "stylesheet";
                        stylesheet.href = location.origin + "/assets/style.css";
                        doc.head.append(stylesheet);
                        doc.body.className = "quick-input-window";
                        const panel = html.querySelector("main");
                        if (!panel) throw new Error("Input form unavailable");
                        doc.body.replaceChildren(doc.importNode(panel, true));
                        const script = doc.createElement("script");
                        script.src = location.origin + "/assets/hunt-workflow.js";
                        script.dataset.quickCapability = capability;
                        script.addEventListener("error", failed, {once: true});
                        doc.head.append(script);
                    }).catch(failed);
                } else {
                    window.open("/hunt-quick-input#" + capability, "_blank", "popup,width=460,height=720,noopener,noreferrer");
                }
                quickControls();
            } catch { failed(); }
        }
        quickOpen.addEventListener("click", openQuickInput);
        quickClose.addEventListener("click", () => {
            if (pending || quickConnection?.saving) return;
            if (window.confirm("Close Input Window? Unsaved activity input will be lost.")) closeQuickInput();
        });
        window.addEventListener("pagehide", closeQuickInput);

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
            quickControls();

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
            if (quickConnection) return true;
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

            quickControls();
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
            closeQuickInput();
            quickReviewRequired = false;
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
