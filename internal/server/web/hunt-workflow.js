"use strict";

(() => {
    const categories = [
        "WAF", "Perimeter", "Network", "Process",
        "File", "Registry", "Email", "Identity",
        "Cloud", "Application", "Other"
    ];

    const platforms = [
        "Microsoft Defender XDR",
        "Microsoft Sentinel",
        "Microsoft Entra ID",
        "Microsoft Defender for Office 365",
        "Splunk",
        "CrowdStrike Falcon",
        "Imperva",
        "Palo Alto",
        "AWS CloudTrail",
        "Velociraptor",
        "Manual Review",
        "Other"
    ];

    const languages = [
        "KQL", "SPL", "SQL", "VQL", "EQL",
        "Lucene", "YARA", "Other"
    ];

    const statuses = {
        pending: "Pending",
        in_progress: "In Progress",
        completed: "Completed"
    };

    const dispositions = {
        not_assessed: "Not Assessed",
        no_matches: "No Matches",
        benign: "Benign",
        suspicious: "Suspicious",
        malicious: "Malicious",
        inconclusive: "Inconclusive",
        visibility_gap: "Visibility Gap",
        not_applicable: "Not Applicable"
    };

    const huntStatuses = {
        open: "Open",
        in_progress: "In Progress",
        on_hold: "On Hold",
        closed: "Closed"
    };

    function el(tag, value, className) {
        const node = document.createElement(tag);
        if (value !== undefined) node.textContent = value;
        if (className) node.className = className;
        return node;
    }

    function btn(label, action, primary = false) {
        const node = el(
            "button", label,
            primary ? "primary-button" : "secondary-button"
        );

        node.type = "button";
        node.addEventListener("click", action);
        return node;
    }

    function paragraph(parent, label, value) {
        const node = el("p", undefined, "hunt-preserve-text");
        node.append(
            el("strong", label + ": "),
            document.createTextNode(
                value === null || value === undefined || value === ""
                    ? "Not recorded."
                    : String(value)
            )
        );
        parent.append(node);
    }

    let fieldSequence = 0;

    function customOptions(defaults, property, record) {
        return [...new Set([
            ...defaults,
            ...(record?.activities || [])
                .map(item => item[property])
                .filter(Boolean)
        ])];
    }

    function inlineSuggestions(wrapper, input, choices, label) {
        const toggle = el(
            "button", "Show suggestions",
            "secondary-button"
        );

        toggle.type = "button";
        toggle.setAttribute("aria-label", "Show " + label + " suggestions");
        toggle.setAttribute("aria-expanded", "false");

        const menu = el("div", undefined, "hunt-inline-suggestions");
        menu.id = input.id + "-inline-options";
        menu.hidden = true;
        menu.setAttribute("role", "group");
        menu.setAttribute("aria-label", label + " suggestions");

        toggle.setAttribute("aria-controls", menu.id);

        const values = [...new Set(choices.map(String))];

        function close() {
            menu.hidden = true;
            toggle.setAttribute("aria-expanded", "false");
            toggle.textContent = "Show suggestions";
        }

        function render(filter = "") {
            menu.replaceChildren();

            const matches = values.filter(value =>
                value.toLowerCase().includes(filter.toLowerCase())
            );

            for (const value of matches) {
                const option = el(
                    "button", value,
                    "secondary-button"
                );

                option.type = "button";

                option.addEventListener("click", () => {
                    if (input.matches(":disabled")) return;

                    input.value = value;

                    input.dispatchEvent(
                        new Event("input", {bubbles: true})
                    );

                    input.dispatchEvent(
                        new Event("change", {bubbles: true})
                    );

                    close();
                    input.focus();
                });

                menu.append(option);
            }

            if (!matches.length) {
                menu.append(el(
                    "small",
                    "No matching suggestions. Custom values are allowed.",
                    "muted"
                ));
            }
        }

        function open(filter = "") {
            if (input.matches(":disabled")) return;

            render(filter);
            menu.hidden = false;
            toggle.setAttribute("aria-expanded", "true");
            toggle.textContent = "Hide suggestions";
        }

        toggle.addEventListener("click", () => {
            if (menu.hidden) open();
            else close();
        });

        input.addEventListener("click", () => open());

        input.addEventListener("input", () => {
            if (!menu.hidden) render(input.value);
        });

        wrapper.addEventListener("keydown", event => {
            if (event.key === "Escape" && !menu.hidden) {
                event.preventDefault();
                event.stopPropagation();
                close();
                input.focus();
            }
        });

        wrapper.addEventListener("focusout", event => {
            if (!wrapper.contains(event.relatedTarget)) close();
        });

        wrapper.append(toggle, menu);
    }
    function field(form, name, label, kind, value, limit, choices, required, inline = false) {
        const wrapper = el("div", undefined, "form-field");

        const id = "hunt-workflow-field-" + (++fieldSequence);
        const heading = el("label", label);
        heading.htmlFor = id;

        let input;

        if (kind === "select") {
            input = el("select");

            for (const [key, title] of Object.entries(choices)) {
                const option = el("option", title);
                option.value = key;
                input.append(option);
            }
        } else if (kind === "textarea") {
            input = el("textarea");
            input.rows = name === "query" ? 8 : 4;
            input.maxLength = limit;
        } else {
            input = el("input");
            input.type = kind === "suggestions" ? "text" : kind;

            if (kind === "text" || kind === "suggestions") {
                input.maxLength = limit;
                input.autocomplete = "off";
            }

            if (kind === "number") {
                input.min = "0";
                input.step = "1";
            }

            if (kind === "datetime-local") {
                input.step = "0.001";
            }
        }

        input.id = id;
        input.name = name;
        input.required = Boolean(required);
        input.value = value ?? "";

        wrapper.append(heading, input);

        if (kind === "suggestions" && inline) {
            inlineSuggestions(wrapper, input, choices, label);

            wrapper.append(
                el("small", "Select a suggestion or enter a custom value.", "muted")
            );
        } else if (kind === "suggestions") {
            const list = el("datalist");
            list.id = id + "-options";

            for (const choice of choices) {
                const option = el("option");
                option.value = choice;
                list.append(option);
            }

            input.setAttribute("list", list.id);
            wrapper.append(list);

            wrapper.append(
                el("small", "Select a suggestion or enter a custom value.", "muted")
            );
        }

        form.append(wrapper);
        return input;
    }

    function zonedInput(value, zone) {
        if (!value) return "";
        const date = new Date(value);
        if (!Number.isFinite(date.getTime())) throw new Error("Invalid timestamp");
        const parts = Object.fromEntries(new Intl.DateTimeFormat("en-CA", {
            timeZone: zone, calendar: "gregory", numberingSystem: "latn",
            year: "numeric", month: "2-digit", day: "2-digit",
            hour: "2-digit", minute: "2-digit", second: "2-digit",
            fractionalSecondDigits: 3, hourCycle: "h23"
        }).formatToParts(date).map(part => [part.type, part.value]));
        return `${parts.year.padStart(4, "0")}-${parts.month}-${parts.day}T${parts.hour}:${parts.minute}:${parts.second}.${parts.fractionalSecond}`;
    }

    function wallToUTC(value, zone) {
        if (!value) return null;
        if (!/^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}(?::\d{2}(?:\.\d{1,3})?)?$/.test(value)) {
            throw new Error("Enter a valid date and time.");
        }
        const wall = new Date(value + "Z");
        if (!Number.isFinite(wall.getTime())) throw new Error("Invalid date and time.");
        const target = wall.toISOString().slice(0, -1);
        const offsets = new Set();
        // Sample both sides of possible DST transitions. Do not silently
        // choose one occurrence of an ambiguous wall-clock time.
        for (let hours = -48; hours <= 48; hours += 6) {
            const sample = new Date(wall.getTime() + hours * 3600000);
            offsets.add(Date.parse(zonedInput(sample, zone) + "Z") - sample.getTime());
        }
        const matches = [...offsets].map(offset => new Date(wall.getTime() - offset))
            .filter(date => zonedInput(date, zone) === target);
        if (matches.length !== 1) {
            throw new Error(matches.length ?
                "Ambiguous local time during a clock change. Use UTC to enter the exact instant." :
                "That local time does not exist in the selected timezone. Choose a valid time or UTC.");
        }
        return matches[0].toISOString();
    }

    function buildActivityFields(fields, record, existing = null, inline = false) {
        const inputs = {};
        const initialTimes = {};
        let inputZone = Intl.DateTimeFormat().resolvedOptions().timeZone || "UTC";
        function add(name, label, type, value, limit, choices, required) {
            inputs[name] = field(fields, name, label, type, value, limit, choices, required, inline);
        }
        const data = existing || {};

        add("title", "Activity Title", "text", data.title, 250, null, true);

        add(
            "category", "Category", "suggestions",
            data.category, 100,
            customOptions(categories, "category", record), true
        );

        add(
            "platform", "Platform", "suggestions",
            data.platform, 250,
            customOptions(platforms, "platform", record)
        );

        add(
            "description", "Activity Objective", "textarea",
            data.description, 20000
        );

        add(
            "query_language", "Query Language", "suggestions",
            data.query_language, 50,
            customOptions(languages, "query_language", record)
        );

        add("query", "Hunting Query", "textarea", data.query, 100000);

        const localZone = inputZone;
        const zones = [...new Set([localZone, "UTC",
            ...(typeof Intl.supportedValuesOf === "function" ? Intl.supportedValuesOf("timeZone") : [
                "America/New_York", "America/Chicago", "America/Denver", "America/Los_Angeles", "Europe/London", "Asia/Tokyo"
            ])])];
        const zoneChoices = Object.fromEntries(zones.map(zone => [zone,
            zone === localZone ? "Local — " + zone : zone]));
        add("input_timezone", "Input Timezone", "select", inputZone, 0, zoneChoices);
        const zoneNotice = el("p", "Enter dates in the selected timezone. Saved timestamps are always UTC.", "muted");
        zoneNotice.setAttribute("role", "status");
        fields.append(zoneNotice);

        for (const [name, label] of [
            ["search_start", "Search Start"],
            ["search_end", "Search End"],
            ["executed_at", "Execution Time"]
        ]) {
            const original = data[name] || null;
            add(name, label, "datetime-local", zonedInput(original, inputZone));
            initialTimes[name] = {displayed: inputs[name].value, original};
        }
        inputs.input_timezone.addEventListener("change", () => {
            const next = inputs.input_timezone.value;
            try {
                const converted = Object.fromEntries(Object.keys(initialTimes).map(name => {
                    const current = inputs[name].value;
                    const initial = initialTimes[name];
                    const instant = current === initial.displayed ? initial.original : wallToUTC(current, inputZone);
                    return [name, {instant, displayed: zonedInput(instant, next)}];
                }));
                for (const [name, entry] of Object.entries(converted)) {
                    inputs[name].value = entry.displayed;
                    initialTimes[name] = {displayed: inputs[name].value, original: entry.instant};
                }
                inputZone = next;
                zoneNotice.textContent = "Showing " + next + ". Existing instants preserved; saved timestamps use UTC.";
            } catch (error) {
                inputs.input_timezone.value = inputZone;
                zoneNotice.textContent = error.message;
            }
        });

        add("result_count", "Result Count", "text", data.result_count ?? "", 16);
        inputs.result_count.inputMode = "numeric";
        inputs.result_count.pattern = "[0-9]*";
        inputs.result_count.title = "Enter a nonnegative whole number or leave blank.";

        fields.append(el(
            "small",
            "Leave blank if not measured. Enter 0 when no records matched.",
            "muted"
        ));

        add(
            "status", "Activity Status", "select",
            data.status || "pending", 0, statuses
        );

        add(
            "disposition", "Disposition", "select",
            data.disposition || "not_assessed", 0, dispositions
        );

        add("findings", "Findings", "textarea", data.findings, 20000);
        add("limitations", "Limitations", "textarea", data.limitations, 20000);
        return {
            inputs,
            read(status) {
                const payload = Object.fromEntries(Object.entries(inputs).map(
                    ([name, input]) => [name, input.value]
                ));
                delete payload.input_timezone;
                try {
                    for (const name of Object.keys(initialTimes)) {
                        const value = inputs[name].value;
                        const original = initialTimes[name];
                        payload[name] = value === original.displayed
                            ? original.original : wallToUTC(value, inputZone);
                    }
                } catch (error) {
                    status.textContent = error.message;
                    return;
                }

                const count = inputs.result_count.value;

                if (count === "") {
                    payload.result_count = null;
                } else {
                    const numeric = Number(count);

                    if (!/^[0-9]+$/.test(count) || !Number.isSafeInteger(numeric) || numeric < 0) {
                        status.textContent = "Enter a valid nonnegative whole number.";
                        return;
                    }

                    payload.result_count = numeric;
                }

                if (
                    payload.search_start &&
                    payload.search_end &&
                    Date.parse(payload.search_start) >
                        Date.parse(payload.search_end)
                ) {
                    status.textContent = "Search End must not precede Search Start.";
                    return;
                }
                return payload;
            }
        };
    }

    function createHuntWorkflow(options) {
        const overview = document.getElementById("hunt-overview-panel");
        const activities = document.getElementById("hunt-activities-panel");
        const assessment = document.getElementById("hunt-assessment-panel");
        const presenter = document.getElementById("hunt-presenter-panel");

        if (![overview, activities, assessment, presenter].every(Boolean)) {
            throw new Error("Hunt workflow panels unavailable");
        }

        let record = null;
        let editing = null;
        let pending = false;

        const notice = el("p", "", "muted");
        notice.setAttribute("role", "status");

        overview.prepend(notice);

        const metadataButton = btn(
            "Edit Hunt Details",
            () => openEditor("metadata")
        );

        overview.prepend(metadataButton);

        const metadataHost = el("div");
        overview.prepend(metadataHost);

        activities.replaceChildren();
        assessment.replaceChildren();
        presenter.replaceChildren();

        const activityHeading = el(
            "div", undefined, "hunt-bank-header"
        );

        activityHeading.append(
            el("h3", "Hunting Activities"),
            btn("New Activity", () => openEditor("activity"), true)
        );

        const activityMetrics = el(
            "div", undefined, "hunt-activity-metrics"
        );

        const activityTools = el(
            "div", undefined, "hunt-bank-toolbar"
        );

        const search = el("input");
        search.type = "search";
        search.placeholder = "Search activities";
        search.setAttribute("aria-label", "Search activities");

        const filter = el("select");
        filter.setAttribute("aria-label", "Filter activity status");

        for (const [value, label] of [
            ["all", "All Activities"],
            ...Object.entries(statuses)
        ]) {
            const option = el("option", label);
            option.value = value;
            filter.append(option);
        }

        activityTools.append(search, filter);

        const activityStatus = el("p", "", "muted");
        activityStatus.setAttribute("role", "status");

        const activityHost = el("div");
        const activityList = el("div");

        activities.append(
            activityHeading,
            activityMetrics,
            activityHost,
            activityTools,
            activityStatus,
            activityList
        );

        const assessmentHeading = el(
            "div", undefined, "hunt-bank-header"
        );

        assessmentHeading.append(
            el("h3", "Hunt Assessment"),
            btn("Edit Assessment", () => openEditor("assessment"), true)
        );

        const assessmentHost = el("div");
        const assessmentContent = el("div");

        assessment.append(
            assessmentHeading,
            assessmentHost,
            assessmentContent
        );

        const exportStatus = el("p", "", "muted");
        exportStatus.setAttribute("role", "status");

        const executiveExport = btn(
            "Export Executive PDF",
            () => exportHuntPDF("executive"),
            true
        );

        const technicalExport = btn(
            "Export Technical PDF",
            () => exportHuntPDF("technical")
        );

        const exportPanel = el(
            "section", undefined, "hunt-panel"
        );

        const exportActions = el(
            "div", undefined, "hunt-actions"
        );

        exportActions.append(
            executiveExport,
            technicalExport
        );

        exportPanel.append(
            el("h4", "Export Threat Hunting Report"),
            el(
                "p",
                "PDF reports contain sensitive investigation information and are generated locally from saved records.",
                "muted"
            ),
            exportActions,
            exportStatus
        );

        const reportContent = el("div");
        reportContent.className = "hunt-report-content";

        presenter.append(
            el("h3", "Presenter View"),
            el(
                "p",
                "Presentation of saved analyst findings. No automated conclusions are generated.",
                "muted"
            ),
            exportPanel,            reportContent
        );

        const intelligenceDialog = el("dialog", undefined, "hunt-presenter-dialog");
        intelligenceDialog.setAttribute("aria-label", "Threat intelligence details");
        const dialogTitle = el("h3");
        const dialogBody = el("div", undefined, "hunt-presenter-dialog-body");
        const dialogClose = btn("Close", () => intelligenceDialog.close());
        intelligenceDialog.append(dialogTitle, dialogClose, dialogBody);
        presenter.append(intelligenceDialog);

        function closeIntelligenceDialog() {
            if (intelligenceDialog.open) intelligenceDialog.close();
            dialogBody.replaceChildren();
            dialogTitle.textContent = "";
        }

        function showIntelligenceDetails(kind) {
            if (!record || pending) return;
            closeIntelligenceDialog();
            const labels = {iocs: "Indicators of Compromise", ioas: "Indicators of Attack", ttps: "MITRE ATT&CK Techniques"};
            dialogTitle.textContent = labels[kind];
            const entries = record.intelligence[kind] || [];
            if (!entries.length) dialogBody.append(el("p", "No entries recorded.", "muted"));
            const groups = new Map();
            for (const entry of entries) {
                const group = kind === "iocs" ? (entry.type || "Other").toUpperCase() : labels[kind];
                if (!groups.has(group)) groups.set(group, []);
                groups.get(group).push(entry);
            }
            for (const [group, items] of groups) {
                const section = el("section", undefined, "hunt-panel");
                section.append(el("h4", group + " (" + items.length + ")"));
                for (const item of items) {
                    const card = el("div", undefined, "hunt-intelligence-entry");
                    card.append(el("strong", kind === "iocs" ? item.value :
                        kind === "ttps" ? [item.technique_id, item.name].filter(Boolean).join(" — ") : item.name));
                    if (item.description) paragraph(card, "Description", item.description);
                    const sources = (item.source_ids || []).map(id =>
                        (record.intelligence.sources || []).find(source => source.id === id)?.title || id);
                    if (sources.length) paragraph(card, "Sources", sources.join(", "));
                    section.append(card);
                }
                dialogBody.append(section);
            }
            intelligenceDialog.showModal();
        }

        const history = document.getElementById("hunt-history-panel");

        if (!history) {
            throw new Error("Hunt history panel unavailable");
        }

        history.replaceChildren();

        const historyStatus = el("p", "", "muted");
        historyStatus.setAttribute("role", "status");

        const historyContent = el("div");

        const historyRefresh = btn(
            "Refresh History",
            refreshHistory,
            true
        );

        const historyHeading = el(
            "div", undefined, "hunt-bank-header"
        );

        historyHeading.append(
            el("h3", "Investigation History"),
            historyRefresh
        );

        history.append(
            historyHeading,
            el(
                "p",
                "Review saved revisions and recorded changes. Restoring a historical snapshot creates a new revision.",
                "muted"
            ),
            historyStatus,
            historyContent
        );

        const auditLabels = {
            hunt_created: "Hunt created",
            hunt_updated: "Hunt updated",
            metadata_updated: "Hunt details updated",
            intelligence_updated: "Intelligence updated",
            intelligence_imported: "Intelligence imported",
            activity_created: "Activity created",
            activity_updated: "Activity updated",
            activity_completed: "Activity completed",
            assessment_updated: "Assessment updated",
            revision_restored: "Historical revision restored",
            evidence_attached: "Evidence attached",
            evidence_removed: "Evidence association removed"
        };

        function refreshHistory() {
            if (!record || pending) return;

            const identifier = record.hunt_id;

            historyContent.replaceChildren();

            void options.execute(async current => {
                historyStatus.textContent =
                    "Loading investigation history...";

                const response = await options.request(
                    "/api/hunts/" + identifier + "/history",
                    "GET"
                );

                if (!current()) return;

                if (response.status === 409) {
                    historyStatus.textContent =
                        "The hunt changed. Reopen it before reviewing history.";
                    return;
                }

                const data = await options.checkedJSON(
                    response, current, 200
                );

                if (!data || !current()) return;

                if (
                    record.hunt_id !== identifier ||
                    data.revision !== record.revision ||
                    !Array.isArray(data.snapshots) ||
                    !Array.isArray(data.audit) ||
                    !Array.isArray(data.warnings)
                ) {
                    historyStatus.textContent =
                        "History changed or is unavailable. Reopen the hunt.";
                    return;
                }

                renderHistory(data);

                historyStatus.textContent =
                    "Investigation history loaded.";

            }, "Unable to load investigation history.");
        }

        function renderHistory(data) {
            historyContent.replaceChildren();

            const metrics = el(
                "div", undefined, "hunt-activity-metrics"
            );

            metric(metrics, "Current Revision", data.revision);

            metric(
                metrics,
                "Recovery Points",
                data.snapshots.filter(
                    item => item.valid &&
                        item.revision < data.revision
                ).length
            );

            metric(metrics, "Audit Entries", data.audit.length);

            historyContent.append(metrics);

            for (const warning of data.warnings) {
                const notice = el(
                    "p", warning, "hunt-history-warning"
                );

                notice.setAttribute("role", "status");
                historyContent.append(notice);
            }

            const recoveryPanel = el(
                "section", undefined, "hunt-panel"
            );

            recoveryPanel.append(
                el("h4", "Available Recovery Points")
            );

            if (!data.snapshots.length) {
                recoveryPanel.append(el(
                    "p", "No historical revisions available.", "muted"
                ));
            }

            for (const snapshot of data.snapshots) {
                const card = el(
                    "section", undefined, "hunt-intelligence-entry"
                );

                if (!snapshot.valid) {
                    card.append(
                        el("h4", "Invalid recovery snapshot"),
                        el(
                            "p",
                            "Preserved for manual recovery review.",
                            "muted"
                        )
                    );

                    paragraph(card, "File", snapshot.filename);
                    recoveryPanel.append(card);
                    continue;
                }

                const heading = el(
                    "div", undefined, "hunt-bank-header"
                );

                heading.append(el(
                    "h4", "Revision " + snapshot.revision
                ));

                const restoreButton = btn(
                    "Restore",
                    () => restoreHistory(snapshot)
                );

                restoreButton.disabled =
                    !Number.isSafeInteger(snapshot.revision) ||
                    snapshot.revision >= record.revision;

                restoreButton.classList.add(
                    "hunt-restore-button"
                );

                heading.append(restoreButton);
                card.append(heading);

                paragraph(card, "Saved (UTC)", snapshot.saved_at);

                const details = el("details");
                details.append(el("summary", "Snapshot integrity"));

                paragraph(details, "SHA-256", snapshot.sha256);
                paragraph(details, "File", snapshot.filename);

                card.append(details);
                recoveryPanel.append(card);
            }

            const auditPanel = el(
                "section", undefined, "hunt-panel"
            );

            auditPanel.append(el("h4", "Audit History"));

            if (!data.audit.length) {
                auditPanel.append(el(
                    "p", "No recorded audit entries.", "muted"
                ));
            }

            // Avoid rendering an unbounded number of DOM elements.
            const recent = [...data.audit].reverse().slice(0, 250);

            if (data.audit.length > recent.length) {
                auditPanel.append(el(
                    "p",
                    "Showing the most recent 250 audit entries.",
                    "muted"
                ));
            }

            for (const entry of recent) {
                const card = el(
                    "section", undefined, "hunt-intelligence-entry"
                );

                card.append(el(
                    "h4",
                    auditLabels[entry.action] || entry.action
                ));

                paragraph(card, "Revision", entry.revision);
                paragraph(card, "Timestamp (UTC)", entry.timestamp);
                paragraph(card, "Investigator", entry.investigator);

                if (entry.activity_id) {
                    paragraph(card, "Activity ID", entry.activity_id);
                }

                if (entry.restored_from) {
                    paragraph(
                        card,
                        "Restored From Revision",
                        entry.restored_from
                    );
                }

                auditPanel.append(card);
            }

            historyContent.append(recoveryPanel, auditPanel);
        }

        function restoreHistory(snapshot) {
            if (!record || pending || !snapshot.valid) return;

            if (editing || options.intelligenceHasEdits()) {
                historyStatus.textContent =
                    "Save or cancel unfinished edits before restoring.";
                return;
            }

            if (!window.confirm(
                "Restore revision " + snapshot.revision +
                "? This replaces the current investigation content " +
                "with the historical snapshot and creates a new revision. " +
                "Your current revision will be preserved for recovery."
            )) {
                return;
            }

            const identifier = record.hunt_id;
            const revision = record.revision;

            void options.execute(async current => {
                const response = await options.request(
                    "/api/hunts/" + identifier + "/history/restore",
                    "POST",
                    {
                        revision,
                        restore: {
                            confirm: true,
                            target_revision: snapshot.revision,
                            sha256: snapshot.sha256
                        }
                    }
                );

                if (!current()) return;

                if (response.status === 409) {
                    historyStatus.textContent =
                        "Revision or snapshot conflict. Reopen the hunt before retrying.";
                    return;
                }

                const saved = await options.checkedJSON(
                    response, current, 200
                );

                if (!saved || !current()) return;

                options.onSaved(saved, identifier);

                historyStatus.textContent =
                    "Historical revision restored. Refresh History to review the new revision.";

            }, "Restoration could not be confirmed. Reopen the hunt before retrying.");
        }

        const assessmentFields = [
            ["executive_summary", "Executive Summary", "textarea", 20000],
            ["conclusion", "Conclusion", "textarea", 20000],
            ["limitations", "Limitations", "textarea", 20000],
            ["recommendations", "Recommendations", "textarea", 20000]
        ];

        function closeEditor() {
            editing = null;

            metadataHost.replaceChildren();
            activityHost.replaceChildren();
            assessmentHost.replaceChildren();
        }

        function openEditor(kind, existing = null) {
            if (!record || pending) return;

            if (editing) {
                window.alert("Save or cancel the open hunt editor first.");
                return;
            }

            if (options.intelligenceHasEdits()) {
                window.alert("Finish or cancel pending intelligence changes first.");
                return;
            }

            const host = kind === "metadata"
                ? metadataHost
                : kind === "assessment"
                    ? assessmentHost
                    : activityHost;

            const form = el("form", undefined, "hunt-panel");
            form.autocomplete = "off";

            const title = kind === "metadata"
                ? "Edit Hunt Details"
                : kind === "assessment"
                    ? "Edit Hunt Assessment"
                    : existing ? "Edit Hunting Activity" : "New Hunting Activity";

            form.append(el("h4", title));

            const fields = el("fieldset", undefined, "hunt-editor-fields");
            const inputs = {};

            function add(name, label, type, value, limit, choices, required) {
                inputs[name] = field(
                    fields, name, label, type,
                    value, limit, choices, required
                );
            }

            let activityForm = null;

            if (kind === "metadata") {
                const data = record.metadata;

                add("title", "Hunt Title", "text", data.title, 250, null, true);
                add("case_number", "Case or Reference Number", "text", data.case_number, 100);
                add("objective", "Hunting Objective", "textarea", data.objective, 20000);
                add("scope", "Scope", "textarea", data.scope, 20000);
                add("status", "Hunt Status", "select", data.status, 0, huntStatuses);

                paragraph(fields, "Investigator", data.investigator);
            } else if (kind === "assessment") {
                for (const [name, label, type, limit] of assessmentFields) {
                    add(name, label, type, record.assessment[name], limit);
                }
            } else {
                activityForm = buildActivityFields(fields, record, existing);
            }

            const status = el("p", "", "muted");
            status.setAttribute("role", "status");

            const actions = el("div", undefined, "hunt-actions");

            const save = el("button", "Save Changes", "primary-button");
            save.type = "submit";

            actions.append(
                save,
                btn("Cancel", () => {
                    if (pending) return;

                    if (window.confirm("Discard this editor's unsaved changes?")) {
                        closeEditor();
                    }
                })
            );

            fields.append(actions);
            form.append(fields, status);
            host.append(form);

            editing = {
                kind,
                existing,
                revision: record.revision,
                identifier: record.hunt_id,
                fields
            };

            form.addEventListener("submit", event => {
                event.preventDefault();

                if (pending || !editing) return;

                if (options.intelligenceHasEdits()) {
                    status.textContent = "Finish pending intelligence changes first.";
                    return;
                }

                if (
                    record.hunt_id !== editing.identifier ||
                    record.revision !== editing.revision
                ) {
                    status.textContent =
                        "The hunt changed while this editor was open. Your draft remains visible. Copy any unsaved work before reopening.";
                    return;
                }

                const payload = activityForm ? activityForm.read(status) :
                    Object.fromEntries(Object.entries(inputs).map(
                        ([name, input]) => [name, input.value]
                    ));
                if (!payload) return;

                const base = "/api/hunts/" + editing.identifier;

                let path;
                let method = "PUT";
                let expected = 200;

                if (kind === "activity") {
                    path = base + "/activities";

                    if (existing) {
                        path += "/" + existing.id;
                    } else {
                        method = "POST";
                        expected = 201;
                    }
                } else {
                    path = base + "/" + kind;
                }

                const revision = editing.revision;
                const identifier = editing.identifier;

                void options.execute(async current => {
                    const response = await options.request(
                        path, method, {
                            revision,
                            [kind]: payload
                        }
                    );

                    if (!current()) return;

                    if (response.status === 409) {
                        status.textContent =
                            "Revision conflict. Your draft has not been saved.";
                        return;
                    }

                    if (response.status === 400) {
                        status.textContent =
                            "Validation failed. Review the required fields and timestamps.";
                        return;
                    }

                    const saved = await options.checkedJSON(
                        response, current, expected
                    );

                    if (saved === null) return;

                    closeEditor();
                    options.onSaved(saved, identifier);

                }, "Save could not be confirmed. Check the saved hunt before retrying.");
            });

            form.scrollIntoView({
                behavior: "smooth",
                block: "start"
            });

            Object.values(activityForm?.inputs || inputs)[0]?.focus();
        }

        async function copyQuery(query) {
            if (!query) return;

            try {
                await navigator.clipboard.writeText(query);
                activityStatus.textContent = "Query copied to clipboard.";
            } catch {
                activityStatus.textContent =
                    "Clipboard unavailable. Select the query text manually.";
            }
        }

        function metric(parent, label, count) {
            const node = el("div", undefined, "hunt-metric");

            node.append(
                el("strong", String(count)),
                el("span", label)
            );

            parent.append(node);
        }

        function evidenceOperationAllowed() {
            if (!record || pending) return false;

            if (editing || options.intelligenceHasEdits()) {
                activityStatus.textContent =
                    "Save or cancel unfinished edits before managing evidence.";
                return false;
            }

            return true;
        }

        function evidencePath(activityID, attachmentID, action) {
            let path = "/api/hunts/" + record.hunt_id +
                "/activities/" + activityID + "/evidence";

            if (attachmentID) {
                path += "/" + attachmentID + "/" + action;
            }

            return path;
        }

        function attachEvidence(activity, file) {
            if (!file || !evidenceOperationAllowed()) return;

            if (file.size > 25 * 1024 * 1024) {
                activityStatus.textContent =
                    "Evidence files must not exceed 25 MiB.";
                return;
            }

            if ((activity.evidence || []).length >= 20) {
                activityStatus.textContent =
                    "This activity has reached its attachment limit.";
                return;
            }

            if (!window.confirm(
                "Copy " + file.name +
                " into this hunt as supporting evidence?"
            )) return;

            const identifier = record.hunt_id;
            const path = evidencePath(activity.id);

            const data = new FormData();

            data.append("revision", String(record.revision));
            data.append("file", file, file.name);

            void options.execute(async current => {
                activityStatus.textContent =
                    "Storing and hashing evidence...";

                const response = await options.request(
                    path, "POST", data
                );

                if (!current()) return;

                if (response.status === 409) {
                    activityStatus.textContent =
                        "The hunt changed. Reopen it before attaching evidence.";
                    return;
                }

                if (response.status === 413) {
                    activityStatus.textContent =
                        "Evidence exceeds the individual file or cumulative hunt storage limit.";
                    return;
                }

                const saved = await options.checkedJSON(
                    response, current, 201
                );

                if (!saved || !current()) return;

                options.onSaved(saved, identifier);

                activityStatus.textContent =
                    "Evidence attached and SHA-256 recorded.";

            }, "Evidence attachment could not be confirmed. Check the saved hunt before retrying.");
        }

        function manageEvidence(activity, attachment, action) {
            if (!evidenceOperationAllowed()) return;

            if (action === "remove" && !window.confirm(
                "Remove the association for " +
                attachment.original_name +
                "? The underlying evidence file will be preserved."
            )) return;

            if (action === "download" && !window.confirm(
                "Download verified evidence? Treat investigation files as untrusted and potentially sensitive."
            )) return;

            const identifier = record.hunt_id;

            const path = evidencePath(
                activity.id, attachment.id, action
            );

            const revision = record.revision;

            void options.execute(async current => {
                activityStatus.textContent =
                    "Processing evidence operation...";

                const response = await options.request(
                    path,
                    "POST",
                    {
                        revision,
                        evidence: {
                            confirm: true
                        }
                    }
                );

                if (!current()) return;

                if (response.status === 409) {
                    activityStatus.textContent =
                        "Evidence integrity or revision conflict. Reopen the hunt and verify the saved evidence.";
                    return;
                }

                if (action === "download" &&
                    response.status === 200) {

                    const contentType =
                        response.headers.get("Content-Type") || "";

                    if (!contentType.startsWith(
                        "application/octet-stream"
                    )) {
                        throw new Error("Invalid evidence response");
                    }

                    const blob = await response.blob();

                    if (!current()) return;

                    if (blob.size !== attachment.size ||
                        blob.size > 25 * 1024 * 1024) {
                        throw new Error("Evidence size mismatch");
                    }

                    const buffer = await blob.arrayBuffer();

                    if (!current()) return;

                    const digest = await crypto.subtle.digest(
                        "SHA-256", buffer
                    );

                    if (!current()) return;

                    const hash = Array.from(
                        new Uint8Array(digest),
                        value => value.toString(16).padStart(2, "0")
                    ).join("");

                    if (hash !== attachment.sha256) {
                        throw new Error("Evidence hash mismatch");
                    }

                    const url = URL.createObjectURL(blob);

                    const link = document.createElement("a");

                    link.href = url;
                    link.download = attachment.original_name;

                    try {
                        document.body.append(link);
                        link.click();
                    } finally {
                        link.remove();

                        window.setTimeout(
                            () => URL.revokeObjectURL(url),
                            1000
                        );
                    }

                    activityStatus.textContent =
                        "Evidence verified. Check your browser downloads.";

                    return;
                }

                const result = await options.checkedJSON(
                    response, current, 200
                );

                if (!result || !current()) return;

                if (action === "remove") {
                    options.onSaved(result, identifier);

                    activityStatus.textContent =
                        "Evidence association removed. Stored file preserved.";

                } else if (action === "verify") {
                    if (result.verified !== true ||
                        result.attachment_id !== attachment.id ||
                        result.sha256 !== attachment.sha256) {

                        throw new Error("Invalid verification response");
                    }

                    activityStatus.textContent =
                        "SHA-256 verification passed for " +
                        attachment.original_name + ".";
                }

            }, "Evidence operation could not be completed.");
        }

        function renderEvidence(parent, activity) {
            const attachments = activity.evidence || [];

            const section = el(
                "section", undefined, "hunt-evidence-panel"
            );

            section.append(el(
                "h4",
                "Supporting Evidence (" + attachments.length + ")"
            ));

            if (!attachments.length) {
                section.append(el(
                    "p", "No evidence attached.", "muted"
                ));
            }

            for (const attachment of attachments) {
                const item = el(
                    "div", undefined, "hunt-intelligence-entry"
                );

                item.append(el(
                    "strong", attachment.original_name
                ));

                paragraph(item, "Size (bytes)", attachment.size);

                const details = el("details");

                details.append(
                    el("summary", "Evidence metadata")
                );

                paragraph(
                    details,
                    "Attached (UTC)",
                    attachment.attached_at
                );

                paragraph(details, "SHA-256", attachment.sha256);
                paragraph(details, "Evidence ID", attachment.id);

                const actions = el(
                    "div", undefined, "hunt-actions"
                );

                actions.append(
                    btn("Verify SHA-256", () =>
                        manageEvidence(activity, attachment, "verify")
                    ),
                    btn("Download", () =>
                        manageEvidence(activity, attachment, "download")
                    ),
                    btn("Remove Association", () =>
                        manageEvidence(activity, attachment, "remove")
                    )
                );

                item.append(details, actions);
                section.append(item);
            }

            const fileInput = el("input");

            fileInput.type = "file";
            fileInput.hidden = true;

            fileInput.setAttribute(
                "aria-label", "Select supporting evidence"
            );

            fileInput.addEventListener("change", () => {
                const file = fileInput.files[0];

                fileInput.value = "";

                attachEvidence(activity, file);
            });

            const attach = btn(
                "Attach Evidence",
                () => {
                    if (evidenceOperationAllowed()) {
                        fileInput.click();
                    }
                },
                true
            );

            attach.disabled = attachments.length >= 20;

            section.append(
                fileInput,
                attach,
                el(
                    "p",
                    "Maximum 25 MiB per file; 20 attachments per activity. Files are copied locally and never automatically opened.",
                    "muted"
                )
            );

            parent.append(section);
        }

        function renderActivities() {
            activityList.replaceChildren();
            activityMetrics.replaceChildren();

            if (!record) return;

            const items = record.activities || [];

            metric(activityMetrics, "Total", items.length);

            for (const [key, label] of Object.entries(statuses)) {
                metric(
                    activityMetrics,
                    label,
                    items.filter(item => item.status === key).length
                );
            }

            const query = search.value.trim().toLowerCase();

            const visible = items.filter(item =>
                (filter.value === "all" || item.status === filter.value) &&
                [
                    item.title, item.category, item.platform,
                    item.description, item.query, item.findings,
                    dispositions[item.disposition]
                ].join(" ").toLowerCase().includes(query)
            );

            activityStatus.textContent =
                visible.length + " of " + items.length + " activities";

            if (!visible.length) {
                activityList.append(
                    el("p", "No matching hunting activities.", "muted")
                );
            }

            for (const item of visible) {
                const card = el(
                    "section", undefined, "hunt-intelligence-entry"
                );

                const header = el("div", undefined, "hunt-bank-header");
                header.append(
                    el("h4", item.title),
                    btn("Edit Activity", () => openEditor("activity", item))
                );

                card.append(header);

                paragraph(card, "Category", item.category);
                paragraph(card, "Platform", item.platform);
                paragraph(card, "Status", statuses[item.status]);
                paragraph(card, "Disposition", dispositions[item.disposition]);
                paragraph(card, "Result Count", item.result_count);

                const details = el("details");
                details.append(el("summary", "Activity Details"));

                paragraph(details, "Objective", item.description);
                paragraph(details, "Query Language", item.query_language);
                paragraph(details, "Search Start (UTC)", item.search_start);
                paragraph(details, "Search End (UTC)", item.search_end);
                paragraph(details, "Executed (UTC)", item.executed_at);
                paragraph(details, "Findings", item.findings);
                paragraph(details, "Limitations", item.limitations);

                if (item.query) {
                    details.append(
                        el("pre", item.query, "hunt-query-code"),
                        btn("Copy Query", () => void copyQuery(item.query))
                    );
                }

                card.append(details);
                renderEvidence(card, item);
                activityList.append(card);
            }
        }

        function renderAssessment() {
            assessmentContent.replaceChildren();

            if (!record) return;

            const card = el("section", undefined, "hunt-panel");

            for (const [name, label] of assessmentFields) {
                card.append(el("h4", label));
                card.append(el(
                    "p",
                    record.assessment[name] || "Not recorded.",
                    "hunt-preserve-text"
                ));
            }

            assessmentContent.append(card);
        }

        function exportHuntPDF(mode) {
            if (!record || pending) return;

            if (editing || options.intelligenceHasEdits()) {
                exportStatus.textContent =
                    "Save or cancel unfinished investigation edits first.";
                return;
            }

            if (!window.confirm(
                "Export the saved " + mode +
                " threat hunting report? The downloaded file may contain sensitive information."
            )) {
                return;
            }

            const identifier = record.hunt_id;
            const revision = record.revision;

            void options.execute(async current => {
                exportStatus.textContent = "Generating PDF...";

                const response = await options.request(
                    "/api/hunts/" + identifier + "/export/pdf",
                    "POST",
                    {
                        revision,
                        export: {
                            confirm: true,
                            mode
                        }
                    }
                );

                if (!current()) return;

                if (response.status === 409) {
                    exportStatus.textContent =
                        "The hunt changed. Reopen it before exporting.";
                    return;
                }

                if (response.status !== 200) {
                    await options.checkedJSON(response, current, 200);

                    if (current()) {
                        exportStatus.textContent =
                            "PDF export failed (HTTP " +
                            response.status + ").";
                    }

                    return;
                }

                const contentType =
                    response.headers.get("Content-Type") || "";

                if (!contentType.startsWith("application/pdf")) {
                    throw new Error("Invalid PDF response");
                }

                const blob = await response.blob();

                if (!current()) return;

                if (blob.size === 0 ||
                    blob.size > 32 * 1024 * 1024) {
                    throw new Error("Invalid PDF size");
                }

                const signature = await blob.slice(0, 5).text();

                if (!current()) return;

                if (signature !== "%PDF-") {
                    throw new Error("Invalid PDF signature");
                }

                const url = URL.createObjectURL(blob);

                const link = document.createElement("a");

                link.href = url;
                link.download =
                    "DFIR-Timeline-Hunt-" +
                    identifier + "-" + mode + ".pdf";

                try {
                    document.body.append(link);
                    link.click();
                } finally {
                    link.remove();

                    window.setTimeout(
                        () => URL.revokeObjectURL(url),
                        1000
                    );
                }

                exportStatus.textContent =
                    "PDF generated. Check your browser downloads.";

            }, "PDF export could not be completed.");
        }

        function renderPresenter() {
            reportContent.replaceChildren();

            if (!record) return;

            reportContent.append(
                el("h2", record.metadata.title),
                el(
                    "p",
                    "Threat Hunting Report",
                    "muted"
                )
            );

            paragraph(reportContent, "Reference", record.metadata.case_number);
            paragraph(reportContent, "Investigator", record.metadata.investigator);
            paragraph(reportContent, "Status", huntStatuses[record.metadata.status]);
            paragraph(reportContent, "Hunting Objective", record.metadata.objective);
            paragraph(reportContent, "Scope", record.metadata.scope);

            reportContent.append(el("h3", "Executive Summary"));

            reportContent.append(el(
                "p",
                record.assessment.executive_summary || "Not recorded.",
                "hunt-preserve-text"
            ));

            reportContent.append(el("h3", "Threat Intelligence"));

            reportContent.append(el(
                "p",
                record.intelligence.summary || "Not recorded.",
                "hunt-preserve-text"
            ));

            const intelligenceMetrics = el("div", undefined, "hunt-metrics");
            for (const [kind, label] of [["iocs", "IOCs"], ["ioas", "IOAs"], ["ttps", "TTPs"]]) {
                const control = btn(label, () => showIntelligenceDetails(kind));
                control.classList.add("hunt-metric");
                control.replaceChildren(el("strong", String((record.intelligence[kind] || []).length)), el("span", label + " — View details"));
                intelligenceMetrics.append(control);
            }
            reportContent.append(intelligenceMetrics);

            const items = record.activities || [];

            reportContent.append(el("h3", "Hunting Coverage"));

            const metrics = el("div", undefined, "hunt-activity-metrics");

            metric(metrics, "Total Activities", items.length);

            for (const [key, label] of Object.entries(statuses)) {
                metric(metrics, label, items.filter(item => item.status === key).length);
            }

            reportContent.append(metrics);

            const groups = new Map();

            for (const item of items) {
                if (!groups.has(item.category)) {
                    groups.set(item.category, []);
                }

                groups.get(item.category).push(item);
            }

            for (const [category, entries] of groups) {
                const section = el("section", undefined, "hunt-panel");

                section.append(el(
                    "h4",
                    category + " (" + entries.length + ")"
                ));

                for (const item of entries) {
                    const card = el(
                        "div", undefined, "hunt-intelligence-entry"
                    );

                    card.append(el("h4", item.title));
                    paragraph(card, "Platform", item.platform);
                    paragraph(card, "Status", statuses[item.status]);
                    paragraph(card, "Disposition", dispositions[item.disposition]);
                    paragraph(card, "Result Count", item.result_count);
                    paragraph(card, "Findings", item.findings);
                    paragraph(card, "Limitations", item.limitations);

                    section.append(card);
                }

                reportContent.append(section);
            }

            reportContent.append(el(
                "p",
                "No Matches refers only to the recorded search and available telemetry. It does not establish that the environment is uncompromised.",
                "muted"
            ));

            for (const [name, label] of assessmentFields.slice(1)) {
                reportContent.append(el("h3", label));
                reportContent.append(el(
                    "p",
                    record.assessment[name] || "Not recorded.",
                    "hunt-preserve-text"
                ));
            }

            reportContent.append(el("h3", "Intelligence Sources"));

            for (const source of record.intelligence.sources || []) {
                const section = el("div", undefined, "hunt-panel");

                paragraph(section, "Title", source.title);
                paragraph(section, "Publisher", source.publisher);
                paragraph(section, "Published", source.published_at);
                paragraph(section, "URL", source.url);

                reportContent.append(section);
            }
        }

        function render(saved) {
            closeIntelligenceDialog();
            historyContent.replaceChildren();
            historyStatus.textContent =
                "Select Refresh History to review saved revisions.";
            record = saved;
            renderActivities();
            renderAssessment();
            renderPresenter();
        }

        function reset() {
            closeIntelligenceDialog();
            historyContent.replaceChildren();
            historyStatus.textContent = "";
            historyRefresh.disabled = false;
            closeEditor();

            record = null;
            pending = false;

            search.value = "";
            filter.value = "all";

            notice.textContent = ""; exportStatus.textContent = "";
            activityStatus.textContent = "";

            activityMetrics.replaceChildren();
            activityList.replaceChildren();
            assessmentContent.replaceChildren();
            reportContent.replaceChildren();
        }

        search.addEventListener("input", renderActivities);
        filter.addEventListener("change", renderActivities);

        return Object.freeze({
            render,
            reset,
            hasUnresolvedEdits: () => editing !== null,
            setPending(value) {
                pending = value;

                historyRefresh.disabled = value;

                for (const button of historyContent.querySelectorAll(
                    ".hunt-restore-button"
                )) {
                    // Restore controls are rendered against a saved
                    // revision and cannot run during another operation.
                    if (value) {
                        button.dataset.previousDisabled =
                            String(button.disabled);

                        button.disabled = true;
                    } else {
                        button.disabled =
                            button.dataset.previousDisabled === "true";
                    }
                }

                executiveExport.disabled = value;
                technicalExport.disabled = value;

                if (editing) {
                    editing.fields.disabled = value;
                }
            },
            filterActivities(value) {
                if (pending) return;

                search.value = "";
                filter.value = value === "completed"
                    ? "completed" : "all";

                renderActivities();
            }
        });
    }

    function startQuickHuntInput() {
        const host = document.getElementById("hunt-quick-form-host");
        if (!host) return;
        const title = document.getElementById("hunt-quick-title");
        const status = document.getElementById("hunt-quick-status");
        const pinnedCapability = document.currentScript?.dataset?.quickCapability;
        const pinned = typeof pinnedCapability === "string" &&
            window.matchMedia?.("(display-mode: picture-in-picture)").matches === true;
        const capability = pinned ? pinnedCapability : location.hash.slice(1);
        if (pinned) delete document.currentScript.dataset.quickCapability;
        else history.replaceState(null, "", location.pathname);
        if (!/^[a-f0-9]{32}$/.test(capability) ||
            typeof BroadcastChannel !== "function" || (!pinned && window.opener !== null)) {
            status.textContent = "Open Input Window from Threat Hunting.";
            return;
        }
        const channel = new BroadcastChannel("dfir-hunt-quick-" + capability);
        let connected = false, pending = false, dirty = false;
        let uncertain = false, terminated = false, sequence = 0;
        let lastContact = Date.now(), lastActivity = 0, sentAt = 0;
        let timer, fields, form, activityForm, suggestions = [];

        function controls() {
            if (fields) fields.disabled = !connected || pending || uncertain || terminated;
        }
        function build(zone) {
            host.replaceChildren();
            form = el("form", undefined, "hunt-panel");
            form.autocomplete = "off";
            fields = el("fieldset", undefined, "hunt-editor-fields");
            activityForm = buildActivityFields(fields, {activities: suggestions}, null, true);

            const groups = [
                ["Activity Details", "title", true],
                ["Hunting Query", "query_language", false],
                ["Time & Search Range", "input_timezone", false],
                ["Results & Assessment", "result_count", false]
            ];

            const originalFields = Array.from(fields.children);

            const sections = groups.map(([label, first, expanded]) => {
                const section = el("details", undefined, "hunt-quick-section");
                section.open = expanded;

                section.append(el("summary", label));

                return {
                    section,
                    start: activityForm.inputs[first].parentElement
                };
            });

            let currentSection = null;

            for (const node of originalFields) {
                const next = sections.find(group => group.start === node);

                if (next) {
                    currentSection = next.section;
                    fields.append(currentSection);
                }

                if (currentSection) {
                    currentSection.append(node);
                }
            }

            fields.addEventListener("invalid", event => {
                const section = event.target.closest("details");

                if (section) section.open = true;
            }, true);
            if (zone && [...activityForm.inputs.input_timezone.options].some(o => o.value === zone)) {
                activityForm.inputs.input_timezone.value = zone;
                activityForm.inputs.input_timezone.dispatchEvent(new Event("change"));
            }
            const save = el("button", "Save Activity", "primary-button");
            save.type = "submit";
            fields.append(save);
            form.append(fields);
            host.append(form);
            form.addEventListener("input", () => { dirty = true; });
            form.addEventListener("change", () => { dirty = true; });
            form.addEventListener("submit", event => {
                event.preventDefault();
                if (!connected || pending || uncertain || terminated) return;
                const activity = activityForm.read(status);
                if (!activity) return;
                const next = sequence + 1;
                pending = true;
                sentAt = Date.now();
                controls();
                status.textContent = "Saving activity...";
                try {
                    channel.postMessage({type: "add", sequence: next, activity});
                    sequence = next;
                } catch {
                    pending = false;
                    controls();
                    status.textContent = "Unable to transmit activity. Draft retained.";
                }
            });
            controls();
        }
        function terminate(message, closeWindow = true) {
            if (terminated) return;
            terminated = true;
            connected = pending = dirty = false;
            controls();
            host.replaceChildren();
            form = fields = activityForm = null;
            suggestions = [];
            title.textContent = "";
            status.textContent = message;
            clearInterval(timer);
            try { channel.postMessage({type: "closed"}); }
            finally { channel.close(); }
            if (closeWindow) window.close();
        }
        channel.addEventListener("message", event => {
            const data = event.data;
            if (terminated || !data || typeof data.type !== "string") return;
            lastContact = Date.now();
            if (data.type === "close") {
                terminate("Hunt session closed.");
            } else if (data.type === "ready" && !connected) {
                if (typeof data.title !== "string" || !Array.isArray(data.suggestions)) return;
                connected = true;
                suggestions = data.suggestions;
                title.textContent = "Hunt: " + data.title;
                build();
                status.textContent = "Ready to capture activities.";
            } else if (pending && data.sequence === sequence) {
                if (!["saved", "rejected", "uncertain"].includes(data.type)) return;
                pending = false;
                if (data.type === "saved") {
                    const zone = activityForm.inputs.input_timezone.value;
                    if (Array.isArray(data.suggestions)) suggestions = data.suggestions;
                    build(zone);
                    dirty = false;
                    status.textContent = "Activity saved locally.";
                    activityForm.inputs.title.focus();
                } else if (data.type === "uncertain") {
                    uncertain = true;
                    status.textContent = "Save not confirmed. Review the saved hunt before retrying.";
                } else {
                    status.textContent = data.message || "Activity was not saved. Draft retained.";
                }
                controls();
            }
        });
        for (const name of ["pointerdown", "keydown", "input", "wheel"]) {
            document.addEventListener(name, event => {
                if (!connected || terminated || uncertain || event.isTrusted !== true ||
                    document.visibilityState !== "visible" || Date.now() - lastActivity < 60000) return;
                lastActivity = Date.now();
                channel.postMessage({type: "activity"});
            }, {capture: true, passive: true});
        }
        window.addEventListener("beforeunload", event => {
            if (!terminated && (dirty || pending)) {
                event.preventDefault();
                event.returnValue = "";
            }
        });
        window.addEventListener("pagehide", () => terminate("Input Window closed.", false));
        timer = setInterval(() => {
            if (terminated) return;
            if (pending && Date.now() - sentAt > 30000) {
                pending = false;
                uncertain = true;
                controls();
                status.textContent = "Save not confirmed. Review the main hunt before retrying.";
            }
            if (Date.now() - lastContact > (connected ? 120000 : 30000)) {
                terminate("Main application connection lost.");
                return;
            }
            channel.postMessage({type: connected ? "heartbeat" : "hello"});
        }, 3000);
        channel.postMessage({type: "hello"});
    }

    window.createHuntWorkflow = createHuntWorkflow;
    startQuickHuntInput();
})();
