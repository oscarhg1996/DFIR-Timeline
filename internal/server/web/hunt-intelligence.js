"use strict";

(() => {
    const MAX_IMPORT_SIZE = 8 * 1024 * 1024;

    const COLLECTIONS = [
        "threat_actors",
        "malware",
        "vulnerabilities",
        "sources",
        "iocs",
        "ioas",
        "ttps",
        "mitigations"
    ];

    function text(value) {
        return typeof value === "string" ? value : "";
    }

    function collection(value) {
        return Array.isArray(value) ? value : [];
    }

    function hasIntelligence(value) {
        return text(value?.summary) !== "" ||
            COLLECTIONS.some(
                name => collection(value?.[name]).length > 0
            );
    }

    function appendParagraph(parent, value, className) {
        const paragraph = document.createElement("p");

        if (className) {
            paragraph.className = className;
        }

        paragraph.textContent = value;
        parent.append(paragraph);
    }

    function appendField(parent, label, value) {
        if (!value) return;

        const paragraph = document.createElement("p");
        paragraph.className = "hunt-preserve-text";

        const heading = document.createElement("strong");
        heading.textContent = label + ": ";

        paragraph.append(
            heading,
            document.createTextNode(value)
        );

        parent.append(paragraph);
    }

    function renderCollection(
        parent,
        title,
        entries,
        renderer,
        preview
    ) {
        const details = document.createElement("details");
        details.className = "hunt-intelligence-section";

        if (!preview) {
            if (title === "Indicators of Attack (IOAs)") {
                details.id = "hunt-ioa-bank";
            }

            if (title === "MITRE ATT&CK Techniques") {
                details.id = "hunt-ttp-bank";
            }
        }

        const summary = document.createElement("summary");
        summary.textContent = title + " (" + entries.length + ")";

        details.append(summary);

        if (entries.length === 0) {
            appendParagraph(
                details,
                "No information recorded.",
                "muted"
            );
        }

        const visible = preview
            ? entries.slice(0, 20)
            : entries;

        for (const entry of visible) {
            const item = document.createElement("div");
            item.className = "hunt-intelligence-entry";

            renderer(item, entry);

            details.append(item);
        }

        if (visible.length < entries.length) {
            appendParagraph(
                details,
                "Previewing " + visible.length + " of " +
                    entries.length + " entries.",
                "muted"
            );
        }

        parent.append(details);
    }

    function renderSourceIDs(parent, entry) {
        const ids = collection(entry?.source_ids)
            .filter(id => typeof id === "string");

        appendField(
            parent,
            "Source References",
            ids.join(", ")
        );
    }

    function classifyIOC(indicator) {
        const type = text(indicator?.type)
            .toLowerCase()
            .replace(/[^a-z0-9]/g, "");

        if ([
            "ip", "ipv4", "ipv6", "ipaddress",
            "ipv4address", "ipv6address", "cidr"
        ].includes(type)) {
            return "IP Addresses";
        }

        if ([
            "domain", "domainname", "hostname",
            "fqdn", "dns"
        ].includes(type)) {
            return "Domains";
        }

        if (["url", "uri"].includes(type)) {
            return "URLs";
        }

        if ([
            "hash", "filehash", "md5", "sha1",
            "sha256", "sha512", "ssdeep", "imphash"
        ].includes(type)) {
            return "File Hashes";
        }

        if ([
            "email", "emailaddress", "sender"
        ].includes(type)) {
            return "Email Addresses";
        }

        if ([
            "filename", "filepath", "file"
        ].includes(type)) {
            return "Files and Paths";
        }

        if ([
            "registry", "registrykey", "registryvalue"
        ].includes(type)) {
            return "Registry Indicators";
        }

        return "Other Indicators";
    }

    function formatIOCValues(values, format) {
        const unique = [...new Set(values)];
        const quoted = unique.map(value =>
            JSON.stringify(value)
        );

        switch (format) {
            case "csv":
                return unique.map(value =>
                    '"' + value.replace(/"/g, '""') + '"'
                ).join(",");

            case "kql":
                return "(" + quoted.join(", ") + ")";

            case "spl":
                return "(" + quoted.join(" OR ") + ")";

            case "json":
                return JSON.stringify(unique, null, 2);

            default:
                return unique.join("\n");
        }
    }

    function renderIOCBank(parent, indicators) {
        const bank = document.createElement("section");

        bank.id = "hunt-ioc-bank";
        bank.className = "hunt-panel";

        const heading = document.createElement("h4");
        heading.textContent = "IOC Bank";

        const help = document.createElement("p");
        help.className = "muted";
        help.textContent =
            "Search, group and copy indicators for external hunting queries.";

        const toolbar = document.createElement("div");
        toolbar.className = "hunt-bank-toolbar";

        const searchLabel = document.createElement("label");
        searchLabel.textContent = "Search Indicators";

        const search = document.createElement("input");
        search.type = "search";
        search.placeholder = "Value, type or description";
        search.autocomplete = "off";
        search.maxLength = 250;

        searchLabel.append(search);

        const formatLabel = document.createElement("label");
        formatLabel.textContent = "Clipboard Format";

        const format = document.createElement("select");

        for (const [value, label] of [
            ["lines", "Plain text - one per line"],
            ["csv", "CSV - quoted values"],
            ["kql", "KQL - in() value list"],
            ["spl", "SPL - OR expression"],
            ["json", "JSON array"]
        ]) {
            const option = document.createElement("option");
            option.value = value;
            option.textContent = label;

            format.append(option);
        }

        formatLabel.append(format);
        toolbar.append(searchLabel, formatLabel);

        const status = document.createElement("p");
        status.className = "muted";
        status.setAttribute("role", "status");

        const groupsContainer = document.createElement("div");

        function makeButton(label, action) {
            const button = document.createElement("button");

            button.type = "button";
            button.className = "secondary-button";
            button.textContent = label;

            button.addEventListener("click", action);

            return button;
        }

        async function copyValues(values, individual = false) {
            if (!values.length) return;

            const output = individual
                ? values[0]
                : formatIOCValues(values, format.value);

            try {
                await navigator.clipboard.writeText(output);

                status.textContent =
                    [...new Set(values)].length +
                    " indicator value(s) copied to clipboard.";
            } catch {
                status.textContent =
                    "Clipboard access was denied. Select and copy the displayed value manually.";
            }
        }

        function getVisible() {
            const query = search.value.trim().toLowerCase();

            return indicators.filter(indicator =>
                [
                    text(indicator?.value),
                    text(indicator?.type),
                    text(indicator?.description)
                ].join(" ").toLowerCase().includes(query)
            );
        }

        function valuesOf(entries) {
            return entries.map(entry => text(entry?.value))
                .filter(value => value !== "");
        }

        const copyAll = makeButton(
            "Copy All Visible IOCs",
            () => void copyValues(valuesOf(getVisible()))
        );

        function renderGroups() {
            groupsContainer.replaceChildren();

            const visible = getVisible();

            const groups = new Map([
                ["IP Addresses", []],
                ["Domains", []],
                ["URLs", []],
                ["File Hashes", []],
                ["Email Addresses", []],
                ["Files and Paths", []],
                ["Registry Indicators", []],
                ["Other Indicators", []]
            ]);

            for (const indicator of visible) {
                groups.get(classifyIOC(indicator))
                    .push(indicator);
            }

            status.textContent =
                visible.length + " of " +
                indicators.length + " indicators";

            copyAll.disabled = valuesOf(visible).length === 0;

            for (const [name, entries] of groups) {
                const section = document.createElement("section");

                section.className = "hunt-ioc-group";

                const header = document.createElement("div");
                header.className = "hunt-bank-header";

                const title = document.createElement("h4");
                title.textContent =
                    name + " (" + entries.length + ")";

                const copyGroup = makeButton(
                    "Copy List",
                    () => void copyValues(valuesOf(entries))
                );

                copyGroup.disabled =
                    valuesOf(entries).length === 0;

                header.append(title, copyGroup);
                section.append(header);

                if (entries.length === 0) {
                    appendParagraph(
                        section,
                        "No indicators recorded.",
                        "muted"
                    );
                }

                if (name === "File Hashes" && entries.length) {
                    const hashTypes = new Map();

                    for (const entry of entries) {
                        const type =
                            text(entry.type).toUpperCase();

                        if (!hashTypes.has(type)) {
                            hashTypes.set(type, []);
                        }

                        hashTypes.get(type).push(entry);
                    }

                    for (const [type, hashes] of hashTypes) {
                        const subgroup =
                            document.createElement("div");

                        subgroup.className = "hunt-bank-header";

                        const label =
                            document.createElement("strong");

                        label.textContent =
                            type + " (" + hashes.length + ")";

                        const copyType = makeButton(
                            "Copy " + type,
                            () => void copyValues(valuesOf(hashes))
                        );

                        subgroup.append(label, copyType);
                        section.append(subgroup);
                    }
                }

                for (const entry of entries) {
                    const row = document.createElement("div");
                    row.className = "hunt-ioc-row";

                    const value = document.createElement("code");
                    value.className = "hunt-ioc-value";
                    value.textContent = text(entry.value);

                    const copy = makeButton(
                        "Copy",
                        () => void copyValues(
                            [text(entry.value)], true
                        )
                    );

                    const main = document.createElement("div");
                    main.className = "hunt-bank-header";
                    main.append(value, copy);

                    const details =
                        document.createElement("details");

                    const summary =
                        document.createElement("summary");

                    summary.textContent =
                        text(entry.type) + " - Details";

                    details.append(summary);

                    appendField(
                        details, "Description",
                        text(entry.description)
                    );

                    renderSourceIDs(details, entry);

                    row.append(main, details);
                    section.append(row);
                }

                groupsContainer.append(section);
            }
        }

        search.addEventListener("input", renderGroups);

        bank.append(
            heading,
            help,
            toolbar,
            copyAll,
            status,
            groupsContainer
        );

        parent.append(bank);

        renderGroups();
    }

    function renderIntelligence(parent, data, preview = false) {
        parent.replaceChildren();

        const summary = document.createElement("section");
        summary.className = "hunt-panel";

        const heading = document.createElement("h4");
        heading.textContent = "Intelligence Summary";

        summary.append(heading);

        appendParagraph(
            summary,
            text(data?.summary) ||
                "No intelligence summary recorded.",
            "hunt-preserve-text"
        );

        parent.append(summary);

        for (const [key, title] of [
            ["threat_actors", "Threat Actors"],
            ["malware", "Malware"],
            ["vulnerabilities", "Vulnerabilities"]
        ]) {
            renderCollection(
                parent,
                title,
                collection(data?.[key]),
                (item, entry) =>
                    appendParagraph(
                        item,
                        text(entry),
                        "hunt-preserve-text"
                    ),
                preview
            );
        }

        if (!preview) {
            renderIOCBank(parent, collection(data?.iocs));
        } else {
            renderCollection(
                parent,
                "Indicators of Compromise (IOCs)",
                collection(data?.iocs),
                (item, entry) => {
                    appendField(item, "Type", text(entry?.type));
                    appendField(item, "Value", text(entry?.value));
                    appendField(
                        item, "Description",
                        text(entry?.description)
                    );
                    renderSourceIDs(item, entry);
                },
                true
            );
        }

renderCollection(
            parent,
            "Indicators of Attack (IOAs)",
            collection(data?.ioas),
            (item, entry) => {
                appendField(item, "Name", text(entry?.name));
                appendField(
                    item, "Description",
                    text(entry?.description)
                );
                renderSourceIDs(item, entry);
            },
            preview
        );

        renderCollection(
            parent,
            "MITRE ATT&CK Techniques",
            collection(data?.ttps),
            (item, entry) => {
                appendField(
                    item, "Technique",
                    text(entry?.technique_id)
                );
                appendField(item, "Name", text(entry?.name));
                appendField(
                    item, "Description",
                    text(entry?.description)
                );
                renderSourceIDs(item, entry);
            },
            preview
        );

        renderCollection(
            parent,
            "Recommended Mitigations",
            collection(data?.mitigations),
            (item, entry) => {
                appendParagraph(
                    item,
                    text(entry?.description),
                    "hunt-preserve-text"
                );
                renderSourceIDs(item, entry);
            },
            preview
        );

        renderCollection(
            parent,
            "Intelligence Sources",
            collection(data?.sources),
            (item, entry) => {
                appendField(item, "Reference", text(entry?.id));
                appendField(item, "Title", text(entry?.title));
                appendField(
                    item, "Publisher",
                    text(entry?.publisher)
                );
                appendField(
                    item, "Published",
                    text(entry?.published_at)
                );
                appendField(item, "URL", text(entry?.url));
            },
            preview
        );
    }

    function createHuntIntelligence(options) {
        const ui = {
            file: document.getElementById("hunt-import-file"),
            status: document.getElementById("hunt-import-status"),
            preview: document.getElementById("hunt-import-preview"),
            previewContent: document.getElementById(
                "hunt-import-preview-content"
            ),
            confirm: document.getElementById("hunt-import-confirm"),
            cancel: document.getElementById("hunt-import-cancel"),
            content: document.getElementById(
                "hunt-intelligence-content"
            )
        };

        if (Object.values(ui).some(element => !element)) {
            throw new Error("Intelligence interface unavailable");
        }

        let rawImport = null;
        let pending = false;
        let existing = false;
        let editor = null;

        editor = window.createHuntIntelligenceEditor({
            parent: ui.content,
            request: options.request,
            execute: options.execute,
            checkedJSON: options.checkedJSON,
            getRecord: options.getRecord,
            onSaved: options.onSaved,
            canOpen: () =>
                !pending &&
                rawImport === null &&
                options.getRecord() !== null,
            onStateChange: updateControls,
            onMessage: message => {
                ui.status.textContent = message;
            }
        });

        function updateControls() {
            ui.file.disabled =
                pending || editor?.isOpen() === true;
            ui.confirm.disabled = pending || rawImport === null;
            ui.cancel.disabled = pending;

            editor?.refresh();
        }

        function setPending(value) {
            pending = value;
            editor?.setPending(value);
            updateControls();
        }

        function clearPreview() {
            rawImport = null;

            ui.file.value = "";
            ui.preview.hidden = true;
            ui.previewContent.replaceChildren();

            updateControls();
        }

        function reset() {
            editor?.reset();
            editor?.setPending(false);

            existing = false;
            pending = false;

            clearPreview();

            ui.status.textContent = "";
            ui.content.replaceChildren();

            updateControls();
        }

        function render(record) {
            existing = hasIntelligence(record.intelligence);

            renderIntelligence(
                ui.content,
                record.intelligence
            );

            ui.status.textContent = existing
                ? "Additional intelligence can be imported. Existing intelligence will be preserved and matching entries merged."
                : "Select an intelligence JSON file to begin.";

            updateControls();
        }

        ui.file.addEventListener("change", () => {
            const file = ui.file.files?.[0];

            clearPreview();

            if (!file || pending || editor?.isOpen()) return;

            if (file.size === 0 ||
                file.size > MAX_IMPORT_SIZE) {
                ui.status.textContent =
                    "Select a non-empty JSON file of 8 MB or less.";
                return;
            }

            void options.execute(async current => {
                const buffer = await file.arrayBuffer();

                if (!current()) return;

                const raw = new TextDecoder(
                    "utf-8", { fatal: true }
                ).decode(buffer);

                const documentData = JSON.parse(raw);

                const intelligence =
                    documentData?.intelligence;

                if (documentData?.schema_version !== 1 ||
                    !intelligence ||
                    typeof intelligence !== "object" ||
                    Array.isArray(intelligence) ||
                    !hasIntelligence(intelligence)) {
                    throw new Error("Invalid intelligence document");
                }

                for (const key of COLLECTIONS) {
                    if (intelligence[key] !== undefined &&
                        intelligence[key] !== null &&
                        !Array.isArray(intelligence[key])) {
                        throw new Error("Invalid intelligence collection");
                    }
                }

                renderIntelligence(
                    ui.previewContent,
                    intelligence,
                    true
                );

                rawImport = raw;
                ui.preview.hidden = false;

                ui.status.textContent =
                    "Incoming intelligence preview ready. Matching entries will be merged during import.";

            }, "Unable to read the intelligence JSON file.");
        });

        ui.cancel.addEventListener("click", () => {
            if (pending) return;

            clearPreview();

            ui.status.textContent = "Import cancelled.";
        });

        ui.confirm.addEventListener("click", () => {
            if (pending || rawImport === null ||
                editor?.isOpen()) return;

            const record = options.getRecord();

            if (!record) return;

            if (!window.confirm(
                "Merge this intelligence into the selected hunt? Existing findings and activities will be preserved."
            )) {
                return;
            }

            const originalJSON = rawImport;

            void options.execute(async current => {
                const body =
                    '{"revision":' +
                    record.revision +
                    ',"import":' +
                    originalJSON +
                    '}';

                const response = await options.request(
                    "/api/hunts/" +
                        record.hunt_id +
                        "/intelligence/import",
                    "POST",
                    body
                );

                if (!current()) return;

                if (response.status === 409) {
                    ui.status.textContent =
                        "The hunt has changed. Reopen it before importing additional intelligence.";
                    return;
                }

                if (response.status === 400) {
                    ui.status.textContent =
                        "Import rejected. The file failed intelligence validation.";
                    return;
                }

                const data = await options.checkedJSON(
                    response, current, 200
                );

                if (data === null) return;

                options.onSaved(data, record.hunt_id);

                clearPreview();

                ui.status.textContent =
                    "Threat intelligence merged successfully. Additional imports are available.";

            }, "Import could not be confirmed. Reopen the hunt before retrying.");
        });

        reset();

        return Object.freeze({
            render,
            reset,
            setPending,
            hasUnresolvedEdits: () =>
                rawImport !== null ||
                editor?.isDirty() === true
        });
    }

    window.createHuntIntelligence = createHuntIntelligence;
})();
