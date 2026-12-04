"use strict";

(() => {
    const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/;
    const HASH = /^[0-9a-f]{64}$/;
    const MAX_FILES = 20;
    const MAX_FILE_SIZE = 100 * 1024 * 1024;
    const MAX_BATCH_SIZE = 250 * 1024 * 1024;

    function validFiles(files, retainedCount = 0) {
        if (!Array.isArray(files) ||
            files.length + retainedCount > MAX_FILES) {
            return false;
        }

        let total = 0;

        for (const file of files) {
            if (typeof File !== "function" ||
                !(file instanceof File) ||
                !file.name ||
                !Number.isSafeInteger(file.size) ||
                file.size < 0 ||
                file.size > MAX_FILE_SIZE) {
                return false;
            }

            total += file.size;
        }

        return total <= MAX_BATCH_SIZE;
    }

    function fileSize(size) {
        if (size < 1024) return size + " B";
        if (size < 1024 * 1024) {
            return (size / 1024).toFixed(1) + " KiB";
        }

        return (size / (1024 * 1024)).toFixed(1) + " MiB";
    }

    function validAttachments(values) {
        if (values === undefined) return true;

        if (!Array.isArray(values) ||
            values.length > MAX_FILES) {
            return false;
        }

        const seen = new Set();

        for (const value of values) {
            if (!value ||
                typeof value.attachment_id !== "string" ||
                !UUID.test(value.attachment_id) ||
                seen.has(value.attachment_id) ||
                typeof value.original_name !== "string" ||
                !value.original_name ||
                !Number.isSafeInteger(value.size) ||
                value.size < 0 ||
                value.size > MAX_FILE_SIZE ||
                typeof value.sha256 !== "string" ||
                !HASH.test(value.sha256)) {
                return false;
            }

            seen.add(value.attachment_id);
        }

        return true;
    }


    function referenceDestination(value) {
        if (typeof value !== "string" ||
            !/^https?:\/\//.test(value) ||
            /[\s\\\p{Cc}\p{Cf}\uFFFD]/u.test(value)) {
            return null;
        }

        try {
            const decoded = decodeURIComponent(value);

            if (/[\p{Cc}\p{Cf}\uFFFD]/u.test(decoded)) {
                return null;
            }

            const length = encodeURIComponent(value)
                .replace(/%[0-9A-F]{2}/g, "x").length;

            if (length > 2048) return null;

            const authority = value
                .split("://")[1]
                .split(/[/?#]/)[0];

            if (authority.includes("%") ||
                authority.endsWith(":") ||
                decoded.includes("\\")) {
                return null;
            }

            const parsed = new URL(value);

            if (parsed.port === "0") {
                return null;
            }

            if (!["https:", "http:"].includes(parsed.protocol) ||
                !parsed.hostname ||
                parsed.username ||
                parsed.password) {
                return null;
            }

            return parsed.href;
        } catch {
            return null;
        }
    }

    function validReferences(values) {
        if (!Array.isArray(values) ||
            values.length > 20) {
            return false;
        }

        const seen = new Set();

        for (const reference of values) {
            if (!reference ||
                typeof reference !== "object" ||
                typeof reference.url !== "string" ||
                !referenceDestination(reference.url) ||
                seen.has(reference.url) ||
                Object.keys(reference).some(
                    key => !["label", "url"].includes(key)
                )) {
                return false;
            }

            const label = reference.label === undefined
                ? "" : reference.label;

            if (typeof label !== "string" ||
                label.trim() !== label ||
                Array.from(label).length > 250 ||
                /[\p{Cc}\p{Cf}\uFFFD]/u.test(label)) {
                return false;
            }

            seen.add(reference.url);
        }

        return true;
    }

    function createReferenceDraft(prefix, onDirty, onMessage) {
        const label = document.getElementById(
            prefix + "-reference-label"
        );

        const url = document.getElementById(
            prefix + "-reference-url"
        );

        const add = document.getElementById(
            prefix + "-reference-add"
        );

        const list = document.getElementById(
            prefix + "-reference-list"
        );

        let values = [];
        let enabled = false;
        let editing = -1;

        function hasDraft() {
            return Boolean(label.value.trim() ||
                url.value.trim() || editing !== -1);
        }

        function clearFields() {
            label.value = "";
            url.value = "";
            editing = -1;
            add.textContent = "Add URL Reference";
        }

        function setEnabled(value) {
            enabled = value;

            label.disabled = !enabled;
            url.disabled = !enabled;
            add.disabled = !enabled;

            for (const button of
                list.querySelectorAll("button")) {
                button.disabled = !enabled;
            }
        }

        function render() {
            list.replaceChildren();

            for (let i = 0; i < values.length; i++) {
                const reference = values[i];
                const item = document.createElement("li");
                const text = document.createElement("span");
                const actions = document.createElement("div");

                text.textContent = reference.label
                    ? reference.label + " | " + reference.url
                    : reference.url;

                actions.classList.add("reference-actions");

                const edit = document.createElement("button");
                edit.type = "button";
                edit.classList.add("secondary-button");
                edit.textContent = "Edit";

                edit.addEventListener("click", () => {
                    if (!enabled) return;

                    if (hasDraft()) {
                        onMessage(
                            "Finish the current URL reference first."
                        );
                        return;
                    }

                    editing = i;
                    label.value = reference.label || "";
                    url.value = reference.url;
                    add.textContent = "Update URL Reference";

                    onDirty();
                });

                const remove = document.createElement("button");
                remove.type = "button";
                remove.classList.add("secondary-button");
                remove.textContent = "Remove";

                remove.addEventListener("click", () => {
                    if (!enabled) return;

                    if (editing !== -1) {
                        onMessage(
                            "Finish the current URL edit first."
                        );
                        return;
                    }

                    values.splice(i, 1);

                    render();
                    onDirty();
                });

                actions.append(edit, remove);
                item.append(text, actions);
                list.append(item);
            }

            setEnabled(enabled);
        }

        for (const field of [label, url]) {
            field.addEventListener("input", onDirty);
        }

        add.addEventListener("click", () => {
            if (!enabled) return;

            const reference = {
                url: url.value.trim(),
                label: label.value.trim()
            };

            if (!reference.label) {
                delete reference.label;
            }

            const next = values.map(value => ({ ...value }));

            if (editing === -1) {
                next.push(reference);
            } else {
                next[editing] = reference;
            }

            if (!validReferences(next)) {
                onMessage(
                    "Enter a valid HTTP or HTTPS URL. " +
                    "Maximum 20 unique references per event."
                );
                return;
            }

            values = next;
            clearFields();
            render();
            onDirty();
        });

        return {
            setEnabled,

            reset(references = []) {
                values = references.map(
                    reference => ({ ...reference })
                );

                clearFields();
                render();
            },

            read() {
                if (hasDraft()) {
                    onMessage(
                        "Add or update the pending URL reference " +
                        "before saving the event."
                    );
                    return null;
                }

                return values.map(
                    reference => ({ ...reference })
                );
            }
        };
    }
    function validTag(value) {
        return typeof value === "string" &&
            value.length > 0 &&
            value.trim() === value &&
            Array.from(value).length <= 64 &&
            !/[\p{Cc}\p{Cf}\p{Cs}\uFFFD]/u.test(value) &&
            !/[^\S ]/u.test(value);
    }

    function sameTag(first, second) {
        return first === second ||
            first.toUpperCase() === second.toUpperCase() ||
            first.toLowerCase() === second.toLowerCase();
    }

    function validTags(values, maximum = 20) {
        return Array.isArray(values) &&
            values.length <= maximum &&
            values.every((value, i) =>
                validTag(value) &&
                !values.slice(0, i).some(
                    previous => sameTag(previous, value)
                )
            );
    }

    function createTagDraft(
        prefix, accessBank, onDirty, onMessage
    ) {
        const input = document.getElementById(
            prefix + "-tag-input"
        );

        const suggestions = document.getElementById(
            prefix + "-tag-suggestions"
        );

        const add = document.getElementById(
            prefix + "-tag-add"
        );

        const list = document.getElementById(
            prefix + "-tag-list"
        );

        let values = [];
        let bank = [];
        let enabled = false;
        let busy = false;
        let generation = 0;

        const available = Boolean(
            input && suggestions && add && list
        );

        function controls() {
            if (!available) return;

            input.disabled = !enabled || busy;
            add.disabled = !enabled || busy ||
                values.length >= 20;

            for (const button of
                list.querySelectorAll("button")) {
                button.disabled = !enabled || busy;
            }
        }

        function renderSuggestions() {
            if (!available) return;

            suggestions.replaceChildren();

            const query = input.value.toLowerCase();

            for (const value of bank.filter(value =>
                value.toLowerCase().includes(query) &&
                !values.some(tag => sameTag(tag, value))
            ).slice(0, 30)) {
                const option = document.createElement("option");
                option.value = value;
                suggestions.append(option);
            }

            const existing = bank.some(value =>
                sameTag(value, input.value.trim())
            );

            add.textContent = existing
                ? "Add Tag" : "Create / Add Tag";
        }

        function render() {
            if (!available) return;

            list.replaceChildren();

            for (const value of values) {
                const button = document.createElement("button");

                button.type = "button";
                button.classList.add("event-tag-chip");
                button.textContent = value + " \u00d7";
                button.setAttribute?.(
                    "aria-label", "Remove tag " + value
                );

                button.addEventListener("click", () => {
                    if (!enabled || busy) return;

                    values = values.filter(tag => tag !== value);
                    render();
                    onDirty();
                });

                list.append(button);
            }

            renderSuggestions();
            controls();
        }

        async function loadBank() {
            if (!enabled || busy) return;

            const current = generation;

            try {
                const result = await accessBank("list");

                if (generation !== current) return;

                if (!validTags(result?.tags, 1020)) {
                    throw new Error("Invalid tag bank");
                }

                bank = result.tags.slice();
                renderSuggestions();

            } catch {
                if (generation === current) {
                    onMessage("Unable to load reusable tags.");
                }
            }
        }

        async function addTag() {
            if (!enabled || busy) return;

            const value = input.value.trim();

            if (!validTag(value) ||
                values.length >= 20 ||
                values.some(tag => sameTag(tag, value))) {
                onMessage(
                    "Enter a unique tag of 1 to 64 characters. " +
                    "Maximum 20 tags per event."
                );
                return;
            }

            const current = generation;

            busy = true;
            onDirty();
            controls();

            try {
                const result = await accessBank("create", value);

                if (generation !== current) return;

                if (!validTag(result?.name)) {
                    throw new Error("Invalid tag response");
                }

                if (!values.some(tag =>
                    sameTag(tag, result.name)
                )) {
                    values.push(result.name);
                }

                if (!bank.some(tag =>
                    sameTag(tag, result.name)
                )) {
                    bank.push(result.name);
                }

                input.value = "";
                render();
                onDirty();

            } catch {
                if (generation === current) {
                    onMessage(
                        "Tag creation could not be confirmed. " +
                        "Your input has been retained."
                    );
                }
            } finally {
                if (generation === current) {
                    busy = false;
                    controls();
                }
            }
        }

        if (available) {
            input.addEventListener("focus", loadBank);

            input.addEventListener("input", () => {
                renderSuggestions();
                onDirty();
            });

            input.addEventListener("keydown", event => {
                if (event.key === "Enter") {
                    event.preventDefault();
                    void addTag();
                }
            });

            add.addEventListener("click", addTag);
        }

        return {
            setEnabled(value) {
                enabled = value;
                controls();
            },

            reset(tags = [], clearBank = false) {
                generation++;
                busy = false;
                values = tags.slice();

                if (clearBank) bank = [];

                if (available) input.value = "";

                render();
            },

            isBusy() {
                return busy;
            },

            read() {
                if (busy ||
                    (available && input.value.trim())) {
                    onMessage(
                        "Finish adding the pending tag " +
                        "before saving the event."
                    );
                    return null;
                }

                return values.slice();
            }
        };
    }
    function validAttackID(value) {
        return typeof value === "string" &&
            /^T[0-9]{4}(\.[0-9]{3})?$/.test(value);
    }

    function validAttackName(value) {
        return typeof value === "string" &&
            value.length > 0 &&
            value.trim() === value &&
            Array.from(value).length <= 250 &&
            !/[\p{Cc}\p{Cf}\p{Cs}\uFFFD]/u.test(value);
    }

    function validAttackIDs(values) {
        return Array.isArray(values) &&
            values.length <= 20 &&
            values.every(validAttackID) &&
            new Set(values).size === values.length;
    }

    function validAttackAssignments(values) {
        if (values === undefined) return true;

        return Array.isArray(values) &&
            validAttackIDs(values.map(value => value?.id)) &&
            values.every(value =>
                validAttackName(value.name) &&
                typeof value.catalog_version === "string" &&
                /^[0-9]{1,4}\.[0-9]{1,4}$/.test(
                    value.catalog_version
                )
            );
    }

    function validAttackCatalog(data) {
        return data?.schema_version === 1 &&
            data.domain === "enterprise-attack" &&
            typeof data.version === "string" &&
            /^[0-9]{1,4}\.[0-9]{1,4}$/.test(data.version) &&
            Array.isArray(data.techniques) &&
            data.techniques.length >= 500 &&
            data.techniques.length <= 2000 &&
            new Set(data.techniques.map(
                value => value?.id
            )).size === data.techniques.length &&
            data.techniques.every(value =>
                value &&
                validAttackID(value.id) &&
                validAttackName(value.name) &&
                Array.isArray(value.tactics) &&
                value.tactics.length > 0 &&
                value.tactics.length <= 32 &&
                value.tactics.every(tactic =>
                    typeof tactic === "string" &&
                    tactic.length <= 64 &&
                    /^[a-z]+(-[a-z]+)*$/.test(tactic)
                )
            );
    }

    function createAttackDraft(
        prefix, loadCatalog, onDirty, onMessage
    ) {
        const search = document.getElementById(
            prefix + "-attack-search"
        );

        const results = document.getElementById(
            prefix + "-attack-results"
        );

        const list = document.getElementById(
            prefix + "-attack-list"
        );

        const status = document.getElementById(
            prefix + "-attack-status"
        );

        const available = Boolean(
            search && results && list && status
        );

        let catalog = null;
        let assigned = [];
        let enabled = false;
        let loading = false;
        let changed = false;
        let generation = 0;

        function controls() {
            if (!available) return;

            search.disabled = !enabled;

            for (const button of
                results.querySelectorAll("button")) {
                button.disabled = !enabled ||
                    assigned.length >= 20;
            }

            for (const button of
                list.querySelectorAll("button")) {
                button.disabled = !enabled;
            }
        }

        function renderResults() {
            if (!available) return;

            results.replaceChildren();

            if (loading) {
                status.textContent =
                    "Loading local ATT&CK catalog...";
                return;
            }

            if (!catalog) return;

            const query = search.value.trim().toLowerCase();

            if (!query) {
                status.textContent =
                    "Enterprise v" + catalog.version +
                    " | " + catalog.techniques.length +
                    " techniques | " + assigned.length +
                    "/20 assigned";
                return;
            }

            const matches = catalog.techniques.filter(
                technique =>
                    [
                        technique.id,
                        technique.name,
                        ...technique.tactics
                    ].some(value =>
                        value.toLowerCase().includes(query)
                    ) &&
                    !assigned.some(
                        value => value.id === technique.id
                    )
            );

            status.textContent =
                matches.length + " matching techniques" +
                (matches.length > 20
                    ? " | Showing first 20" : "");

            for (const technique of matches.slice(0, 20)) {
                const button =
                    document.createElement("button");

                button.type = "button";

                button.classList.add(
                    "secondary-button", "attack-result"
                );

                button.textContent =
                    technique.id + " - " +
                    technique.name + " | " +
                    technique.tactics.join(", ");

                button.addEventListener("click", () => {
                    if (!enabled ||
                        assigned.length >= 20 ||
                        assigned.some(
                            value => value.id === technique.id
                        )) {
                        return;
                    }

                    assigned.push({
                        id: technique.id,
                        name: technique.name,
                        catalog_version: catalog.version
                    });

                    changed = true;
                    search.value = "";
                    render();
                    onDirty();
                });

                results.append(button);
            }

            controls();
        }

        function render() {
            if (!available) return;

            list.replaceChildren();

            for (const technique of assigned) {
                const button =
                    document.createElement("button");

                button.type = "button";
                button.classList.add("event-tag-chip");

                button.textContent =
                    technique.id + " - " +
                    technique.name + " \u00d7";

                button.setAttribute?.(
                    "aria-label",
                    "Remove technique " + technique.id
                );

                button.addEventListener("click", () => {
                    if (!enabled) return;

                    assigned = assigned.filter(
                        value => value.id !== technique.id
                    );

                    changed = true;
                    render();
                    onDirty();
                });

                list.append(button);
            }

            renderResults();
            controls();
        }

        async function ensureCatalog() {
            if (!enabled || loading || catalog) return;

            const current = generation;

            loading = true;
            renderResults();

            try {
                const data = await loadCatalog();

                if (generation !== current) return;

                if (!validAttackCatalog(data)) {
                    throw new Error("Invalid catalog");
                }

                catalog = data;

            } catch (error) {
                if (generation === current) {
                    status.textContent =
                        "Catalog unavailable. Refocus search to retry.";

                    onMessage(
                        "Unable to load the local ATT&CK catalog."
                    );
                }
            } finally {
                if (generation === current) {
                    loading = false;
                    renderResults();
                    controls();
                }
            }
        }

        if (available) {
            search.addEventListener("focus", ensureCatalog);

            search.addEventListener("input", () => {
                renderResults();
                void ensureCatalog();
            });

            search.addEventListener("keydown", event => {
                if (event.key === "Enter") {
                    event.preventDefault();
                }
            });
        }

        return {
            setEnabled(value) {
                enabled = value;
                controls();
            },

            reset(values = [], clearCatalog = false) {
                generation++;
                loading = false;
                changed = false;

                assigned = values.map(
                    value => ({ ...value })
                );

                if (clearCatalog) catalog = null;

                if (available) {
                    search.value = "";
                    status.textContent =
                        "Search the embedded ATT&CK catalog.";
                }

                render();
            },

            read() {
                return assigned.map(value => value.id);
            },

            hasChanged() {
                return changed;
            }
        };
    }
    function createTimeline(
        request,
        onUnauthorized,
        metadataBlocksNavigation = () => false,
        saveDisplayTimezone = async () => false,
        notifyActivity = () => {}
    ) {
        const names = [
            "section", "form", "date", "time", "zone", "offset",
            "title", "description", "source", "hidden",
            "submit", "cancel", "refresh", "status",
            "list", "mode"
        ];

        const ui = Object.fromEntries(
            names.map(name => [
                name,
                document.getElementById("timeline-" + name)
            ])
        );

        if (Object.values(ui).some(element => !element)) {
            throw new Error("Timeline interface unavailable");
        }

        const fields = [
            ui.date, ui.time, ui.zone, ui.offset,
            ui.title, ui.description, ui.source, ui.hidden
        ];

        let identifier = null;
        let baseline = null;
        let selected = null;
        let generation = 0;
        let pending = false;
        let blocked = false;
        let reviewed = false;
        let dirty = false;

        let view = "analyst";
        let displayZone = "UTC";
        let presentationIndex = 0;

        let quickConnection = null;

        async function accessTagBank(action, name) {
            const response = action === "list"
                ? await request("/api/tags", "GET")
                : await request("/api/tags", "POST", { name });

            if (response.status === 401) {
                onUnauthorized();
                throw new Error("Session expired");
            }

            if (![200, 201].includes(response.status)) {
                throw new Error("Tag bank unavailable");
            }

            return response.json();
        }

        async function accessAttackCatalog() {
            const current = generation;

            const response = await request(
                "/api/attack/catalog", "GET"
            );

            if (generation !== current) {
                throw new Error("Investigation changed");
            }

            if (response.status === 401) {
                onUnauthorized();
                throw new Error("Session expired");
            }

            if (response.status !== 200) {
                throw new Error("ATT&CK catalog unavailable");
            }

            const data = await response.json();

            if (generation !== current ||
                !validAttackCatalog(data)) {
                throw new Error("Invalid catalog response");
            }

            return data;
        }

        const attackDraft = createAttackDraft(
            "timeline",
            accessAttackCatalog,
            () => {
                dirty = true;
                controls();
            },
            value => message(value)
        );

        const tagDraft = createTagDraft(
            "timeline",
            accessTagBank,
            () => {
                dirty = true;
                controls();
            },
            value => message(value)
        );

        const referenceDraft = createReferenceDraft(
            "timeline",
            () => {
                dirty = true;
                controls();
            },
            value => message(value)
        );

        const fileInput =
            document.getElementById("timeline-files");

        const attachmentList =
            document.getElementById("timeline-attachments");

        let pendingFiles = [];
        let retainedAttachments = [];
        let attachmentsChanged = false;

        function evidencePayload(payload, files, retainedIDs) {
            if (files.length === 0 &&
                retainedIDs === undefined) {
                return payload;
            }

            const form = new FormData();

            if (retainedIDs !== undefined) {
                payload = {
                    ...payload,
                    retained_attachment_ids: retainedIDs
                };
            }

            form.append("event", JSON.stringify(payload));

            for (const file of files) {
                form.append("files", file, file.name);
            }

            return form;
        }

        function renderAttachmentDraft() {
            if (!attachmentList) return;

            attachmentList.replaceChildren();

            function addRow(name, detail, remove) {
                const item = document.createElement("li");
                const text = document.createElement("span");
                const button = document.createElement("button");

                text.textContent = name + " | " + detail;
                button.type = "button";
                button.classList.add("secondary-button");
                button.textContent = "Remove";
                button.disabled = pending || blocked;

                button.addEventListener("click", () => {
                    if (pending || blocked || timezonePending) return;

                    remove();
                    dirty = true;
                    renderAttachmentDraft();
                    controls();
                });

                item.append(text, button);
                attachmentList.append(item);
            }

            for (let i = 0; i < retainedAttachments.length; i++) {
                const attachment = retainedAttachments[i];

                addRow(
                    attachment.original_name,
                    fileSize(attachment.size) + " | Stored",
                    () => {
                        retainedAttachments.splice(i, 1);
                        attachmentsChanged = true;
                    }
                );
            }

            for (let i = 0; i < pendingFiles.length; i++) {
                const file = pendingFiles[i];

                addRow(
                    file.name,
                    fileSize(file.size) + " | Pending copy",
                    () => pendingFiles.splice(i, 1)
                );
            }
        }

        fileInput?.addEventListener("change", () => {
            const files = Array.from(fileInput.files || []);
            fileInput.value = "";

            if (!identifier || !baseline ||
                pending || blocked || timezonePending ||
                view === "presenter") return;

            const next = [...pendingFiles, ...files];

            if (!validFiles(next, retainedAttachments.length)) {
                message(
                    "Evidence limit exceeded. Maximum 20 files, " +
                    "100 MiB per file and 250 MiB per upload."
                );
                return;
            }

            pendingFiles = next;
            dirty = true;
            renderAttachmentDraft();
            controls();
        });

        const openQuickButton =
            document.getElementById("timeline-open-quick");

        const closeQuickButton =
            document.getElementById("timeline-close-quick");

        function closeQuickInput() {
            const connection = quickConnection;

            quickConnection = null;

            if (!connection) return;

            clearInterval(connection.timer);

            try {
                connection.channel.postMessage({
                    type: "close"
                });
            } finally {
                connection.channel.close();
                connection.pinnedWindow?.close();
            }
        }

        function validQuickEvent(event) {
            return event &&
                typeof event.date === "string" &&
                /^\d{4}-\d{2}-\d{2}$/.test(event.date) &&
                typeof event.time === "string" &&
                /^\d{2}:\d{2}(?::\d{2}(?:\.\d{1,9})?)?$/.test(event.time) &&
                typeof event.timezone === "string" &&
                event.timezone.trim().length > 0 &&
                event.timezone.length <= 128 &&
                typeof event.title === "string" &&
                event.title.trim().length > 0 &&
                Array.from(event.title).length <= 250 &&
                typeof event.description === "string" &&
                Array.from(event.description).length <= 20000 &&
                typeof event.evidence_source === "string" &&
                Array.from(event.evidence_source).length <= 250 &&
                typeof event.hidden_from_presentation === "boolean";
        }

        let pinnedInputUnavailable = false;

        function openQuickInput() {
            if (view !== "analyst" ||
                !identifier || !baseline ||
                pending || blocked || dirty ||
                timezonePending || quickConnection ||
                metadataBlocksNavigation()) {
                return;
            }

            if (typeof BroadcastChannel !== "function" ||
                typeof window.crypto?.getRandomValues !== "function") {
                message("Quick Input is unavailable in this browser.");
                return;
            }

            const bytes = window.crypto.getRandomValues(
                new Uint8Array(16)
            );

            const capability = Array.from(
                bytes,
                byte => byte.toString(16).padStart(2, "0")
            ).join("");

            const channel = new BroadcastChannel(
                "dfir-quick-" + capability
            );

            const connection = {
                channel,
                identifier,
                generation,
                connected: false,
                sequence: 0,
                saving: false,
                uncertain: false,
                lastContact: Date.now(),
                timer: null
            };

            quickConnection = connection;

            const current = () =>
                quickConnection === connection &&
                identifier === connection.identifier &&
                generation === connection.generation;

            function reply(data) {
                if (current()) channel.postMessage(data);
            }

            channel.addEventListener("message", async incoming => {
                if (!current()) return;

                const data = incoming.data;

                if (!data || typeof data.type !== "string") {
                    return;
                }

                connection.lastContact = Date.now();

                if (data.type === "hello") {
                    connection.connected = true;

                    const caseTitle =
                        document.getElementById(
                            "incident-workspace-title"
                        )?.textContent || identifier;

                    reply({
                        type: "ready",
                        caseTitle,
                        date: ui.date.value,
                        zone: ui.zone.value || "UTC"
                    });

                    message("Quick Input connected.");
                    return;
                }

                if (data.type === "closed") {
                    closeQuickInput();
                    controls();
                    return;
                }

                if (data.type === "activity") {
                    if (connection.connected &&
                        !connection.uncertain &&
                        current()) {
                        await notifyActivity();
                    }

                    return;
                }

                if (data.type === "heartbeat") {
                    reply({ type: "heartbeat" });
                    return;
                }

                if (data.type === "attack-catalog") {
                    const requestID = data.requestID;

                    if (!Number.isSafeInteger(requestID) ||
                        requestID < 1) return;

                    const allowed = () =>
                        current() &&
                        connection.connected &&
                        !connection.uncertain &&
                        !connection.saving &&
                        !pending && !blocked && !dirty &&
                        !timezonePending &&
                        view === "analyst" &&
                        Boolean(baseline) &&
                        !metadataBlocksNavigation();

                    if (!allowed() || connection.attackBusy) {
                        reply({
                            type: "attack-result",
                            requestID,
                            ok: false
                        });

                        return;
                    }

                    connection.attackBusy = true;

                    try {
                        const catalog =
                            await accessAttackCatalog();

                        if (!allowed()) {
                            reply({
                                type: "attack-result",
                                requestID,
                                ok: false
                            });

                            return;
                        }

                        reply({
                            type: "attack-result",
                            requestID,
                            ok: true,
                            catalog
                        });

                    } catch {
                        reply({
                            type: "attack-result",
                            requestID,
                            ok: false
                        });

                    } finally {
                        connection.attackBusy = false;
                    }

                    return;
                }

                if (data.type === "tag-bank") {
                    if (!connection.connected ||
                        connection.uncertain ||
                        connection.saving ||
                        connection.tagBusy ||
                        pending || blocked || dirty ||
                        timezonePending ||
                        view !== "analyst" ||
                        !baseline ||
                        metadataBlocksNavigation() ||
                        !Number.isSafeInteger(data.requestID) ||
                        data.requestID < 1 ||
                        !["list", "create"].includes(data.action) ||
                        (data.action === "create" &&
                         !validTag(data.name))) {
                        reply({
                            type: "tag-result",
                            requestID: data.requestID,
                            ok: false
                        });
                        return;
                    }

                    connection.tagBusy = true;

                    try {
                        const result = await accessTagBank(
                            data.action, data.name
                        );

                        reply({
                            type: "tag-result",
                            requestID: data.requestID,
                            ok: true,
                            result
                        });

                    } catch {
                        reply({
                            type: "tag-result",
                            requestID: data.requestID,
                            ok: false
                        });
                    } finally {
                        connection.tagBusy = false;
                    }

                    return;
                }

                if (data.type !== "add" ||
                    !connection.connected ||
                    !Number.isSafeInteger(data.sequence) ||
                    data.sequence !== connection.sequence + 1) {
                    return;
                }

                connection.sequence = data.sequence;

                let receivedFiles = [];

                try {
                    if (data.files !== undefined) {
                        if (data.fileSnapshots !== undefined ||
                            !validFiles(data.files)) {
                            throw new Error("Invalid evidence transport");
                        }

                        receivedFiles = data.files;
                    }

                    if (data.fileSnapshots !== undefined) {
                        const snapshots = data.fileSnapshots;

                        if (!Array.isArray(snapshots) ||
                            snapshots.length > 20) {
                            throw new Error("Invalid evidence batch");
                        }

                        let total = 0;

                        for (const snapshot of snapshots) {
                            if (!snapshot ||
                                typeof snapshot.name !== "string" ||
                                !snapshot.name ||
                                snapshot.name.length > 1024 ||
                                typeof snapshot.mediaType !== "string" ||
                                snapshot.mediaType.length > 255 ||
                                !Number.isSafeInteger(snapshot.lastModified) ||
                                !(snapshot.bytes instanceof ArrayBuffer) ||
                                snapshot.bytes.byteLength >
                                    100 * 1024 * 1024) {
                                throw new Error("Invalid evidence");
                            }

                            total += snapshot.bytes.byteLength;

                            if (total > 250 * 1024 * 1024) {
                                throw new Error("Evidence limit exceeded");
                            }
                        }

                        receivedFiles = snapshots.map(snapshot =>
                            new File(
                                [snapshot.bytes],
                                snapshot.name,
                                {
                                    type: snapshot.mediaType,
                                    lastModified: snapshot.lastModified
                                }
                            )
                        );
                    }
                } catch {
                    reply({
                        type: "rejected",
                        sequence: data.sequence,
                        message: "Evidence transfer failed validation."
                    });

                    return;
                }

                if (view !== "analyst" ||
                    pending || blocked || dirty ||
                    timezonePending || connection.saving ||
                    connection.uncertain ||
                    metadataBlocksNavigation() ||
                    !baseline ||
                    !validQuickEvent(data.event) ||
                    connection.tagBusy ||
                    (data.attack_technique_ids !== undefined &&
                     !validAttackIDs(data.attack_technique_ids)) ||
                    (data.tags !== undefined &&
                     !validTags(data.tags)) ||
                    !validReferences(
                        data.references === undefined
                            ? [] : data.references
                    ) ||
                    !validFiles(receivedFiles)) {

                    reply({
                        type: "rejected",
                        sequence: data.sequence,
                        message:
                            "Return to Analyst View and resolve " +
                            "pending changes or invalid fields."
                    });

                    return;
                }

                const event = data.event;

                const payload = {
                    ...(data.tags?.length ? { tags: data.tags } : {}),
                    ...(data.attack_technique_ids?.length
                        ? {
                            attack_technique_ids:
                                data.attack_technique_ids
                        }
                        : {}),
                    ...(data.references?.length
                        ? { references: data.references }
                        : {}),
                    ...versionFields(),
                    date: event.date,
                    time: event.time,
                    timezone: sourceTimezone(event.timezone),
                    utc_offset: "",
                    title: event.title.trim(),
                    description: event.description,
                    evidence_source: event.evidence_source.trim(),
                    hidden_from_presentation:
                        event.hidden_from_presentation
                };

                connection.saving = true;

                try {
                    const result = await mutate(
                        "POST", eventPath(),
                        evidencePayload(payload, receivedFiles)
                    );

                    if (!current()) return;

                    if (result?.type === "saved") {
                        reply({
                            type: "saved",
                            sequence: data.sequence
                        });
                    } else if (result?.type === "rejected") {
                        reply({
                            type: "rejected",
                            sequence: data.sequence,
                            message: result.message
                        });
                    } else {
                        connection.uncertain = true;

                        reply({
                            type: "uncertain",
                            sequence: data.sequence
                        });
                    }
                } catch {
                    connection.uncertain = true;

                    reply({
                        type: "uncertain",
                        sequence: data.sequence
                    });
                } finally {
                    connection.saving = false;

                    if (current()) controls();
                }
            });

            connection.timer = setInterval(() => {
                if (!current()) return;

                const limit = connection.connected
                    ? 120000 : 30000;

                if (Date.now() - connection.lastContact > limit) {
                    closeQuickInput();
                    controls();

                    message(
                        "Quick Input disconnected. " +
                        "Check whether the browser blocked the popup."
                    );
                    return;
                }

                reply({ type: "heartbeat" });
            }, 3000);

            try {
                if (!pinnedInputUnavailable && typeof window.documentPictureInPicture?.requestWindow
                    === "function") {

                    window.documentPictureInPicture.requestWindow({
                        width: 420,
                        height: 650
                    }).then(async pip => {
                        if (quickConnection !== connection) {
                            pip.close();
                            return;
                        }

                        connection.pinnedWindow = pip;

                        const doc = pip.document;
                        doc.title = "DFIR Timeline - Input Window";

                        doc.body.style.margin = "0";
                        doc.body.style.height = "100vh";

                        pip.addEventListener("pagehide", () => {
                            connection.pinnedWindow = null;

                            if (quickConnection === connection) {
                                closeQuickInput();
                                controls();
                            }
                        }, { once: true });

                        const response = await fetch("/quick-input", {
                            cache: "no-store",
                            credentials: "omit",
                            redirect: "error"
                        });

                        if (!response.ok) {
                            throw new Error("Input Window unavailable");
                        }

                        const html = new DOMParser().parseFromString(
                            await response.text(), "text/html"
                        );

                        if (quickConnection !== connection) {
                            pip.close();
                            return;
                        }

                        // Restrict the pinned Input Window to local assets.
                        const policy = doc.createElement("meta");

                        policy.httpEquiv = "Content-Security-Policy";
                        policy.content =
                            "default-src 'none'; " +
                            "script-src " + location.origin + "; " +
                            "style-src " + location.origin + "; " +
                            "img-src " + location.origin + "/assets/icon.png; " +
                            "connect-src 'none'; " +
                            "object-src 'none'; " +
                            "base-uri 'none'; " +
                            "form-action 'none'";

                        doc.head.prepend(policy);

                        const stylesheet = doc.createElement("link");
                        stylesheet.rel = "stylesheet";
                        stylesheet.href =
                            location.origin + "/assets/style.css";

                        doc.head.append(stylesheet);
                        doc.body.className = "quick-input-window";

                        const panel = html.querySelector("main");

                        if (!panel) {
                            throw new Error("Input form unavailable");
                        }

                        doc.body.replaceChildren(
                            doc.importNode(panel, true)
                        );

                        const script = doc.createElement("script");
                        script.src =
                            location.origin + "/assets/quick-input.js";

                        script.dataset.quickCapability = capability;

                        script.addEventListener("error", () => {
                            if (quickConnection === connection) {
                                closeQuickInput();
                                controls();
                                pinnedInputUnavailable = true;
                                message("Pinned mode unavailable. Click Input Window again to open a normal window.");
                            }
                        }, { once: true });

                        doc.head.append(script);

                    }).catch(() => {
                        if (quickConnection === connection) {
                            closeQuickInput();
                            controls();
                            pinnedInputUnavailable = true;
                                message("Pinned mode unavailable. Click Input Window again to open a normal window.");
                        }
                    });

                } else {
                    window.open(
                        "/quick-input#" + capability,
                        "_blank",
                        "popup,width=420,height=650,noopener,noreferrer"
                    );
                }

                message("Connecting Quick Input...");
                controls();

            } catch {
                closeQuickInput();
                controls();
                message("Unable to open Quick Input.");
            }
        }

        openQuickButton?.addEventListener(
            "click", openQuickInput
        );

        closeQuickButton?.addEventListener("click", () => {
            if (pending || quickConnection?.saving) return;

            if (!window.confirm(
                "Close Quick Input? Unsaved popup input will be lost."
            )) {
                return;
            }

            closeQuickInput();
            controls();
        });

        window.addEventListener?.(
            "pagehide", closeQuickInput
        );
        let timezonePending = false;

        const displayControls =
            document.getElementById("timeline-display-controls");

        const displaySelect =
            document.getElementById("timeline-display-select");

        function synchronizeDisplayTimezone() {
            if (!displaySelect) return;

            if (displaySelect.options &&
                !Array.from(displaySelect.options).some(
                    option => option.value === displayZone
                )) {
                const option = document.createElement("option");
                option.value = displayZone;
                option.textContent = displayZone;
                displaySelect.append(option);
            }

            displaySelect.value = displayZone;
        }

        displaySelect?.addEventListener("change", async () => {
            const desired = displaySelect.value;

            synchronizeDisplayTimezone();

            if (view !== "analyst" ||
                !identifier || !baseline ||
                pending || blocked || dirty ||
                timezonePending ||
                metadataBlocksNavigation() ||
                desired === displayZone) {
                return;
            }

            const originalGeneration = generation;

            timezonePending = true;
            controls();

            try {
                const saved = await saveDisplayTimezone(desired);

                if (generation !== originalGeneration) return;

                message(saved
                    ? "Display timezone saved locally."
                    : "Timezone change not confirmed. Review investigation metadata.");

            } catch {
                if (generation === originalGeneration) {
                    message("Unable to confirm timezone change.");
                }
            } finally {
                if (generation === originalGeneration) {
                    timezonePending = false;
                    synchronizeDisplayTimezone();
                    controls();
                }
            }
        });

        const palette = Object.freeze({
            gray: "Gray",
            blue: "Blue",
            green: "Green",
            yellow: "Yellow",
            orange: "Orange",
            red: "Red",
            purple: "Purple",
            pink: "Pink"
        });

        function eventColor(event) {
            return Object.hasOwn(
                palette, event.presentation_color || ""
            ) ? event.presentation_color : "gray";
        }

        function colorClass(event) {
            return "marker-" + eventColor(event);
        }

        function createColorPalette(event) {
            const section = document.createElement("div");
            section.classList.add("event-color-controls");

            const label = document.createElement("p");

            label.textContent =
                "Marker color: " + palette[eventColor(event)];

            section.append(label);

            const buttons = document.createElement("div");
            buttons.classList.add("event-color-palette");

            for (const [color, name] of Object.entries(palette)) {
                const button = document.createElement("button");

                button.type = "button";

                button.classList.add(
                    "event-color-button", "marker-" + color
                );

                button.title = name;

                button.setAttribute?.("aria-label", name);

                const active = eventColor(event) === color;

                button.setAttribute?.(
                    "aria-pressed", String(active)
                );

                button.textContent = active ? "\u2713" : "";

                button.addEventListener("click", () =>
                    changeColor(event, color)
                );

                buttons.append(button);
            }

            section.append(buttons);

            return section;
        }

        function changeColor(event, color) {
            if (view !== "analyst" ||
                pending || blocked || dirty ||
                metadataBlocksNavigation() ||
                !baseline?.events.includes(event) ||
                !Object.hasOwn(palette, color) ||
                eventColor(event) === color) {
                return;
            }

            return mutate(
                "PUT",
                eventPath() + "/" + event.event_id,
                {
                    ...versionFields(),
                    event_revision: String(event.revision),
                    date: event.timestamp.date,
                    time: event.timestamp.time,
                    timezone: event.timestamp.timezone,
                    utc_offset: "",
                    title: event.title,
                    description: event.description,
                    evidence_source: event.evidence_source,
                    hidden_from_presentation:
                        event.hidden_from_presentation,
                    presentation_color: color
                }
            );
        }

        const views = Object.fromEntries(
            [
                "input", "analyst", "presenter",
                "refresh"
            ].map(name => [
                name,
                document.getElementById("timeline-view-" + name)
            ])
        );

        const presentation = {
            section: document.getElementById("timeline-presentation"),
            count: document.getElementById("timeline-present-count"),
            time: document.getElementById("timeline-present-time"),
            title: document.getElementById("timeline-present-title"),
            description: document.getElementById("timeline-present-description"),
            source: document.getElementById("timeline-present-source"),
            track: document.getElementById("timeline-present-track"),
            previous: document.getElementById("timeline-present-prev"),
            next: document.getElementById("timeline-present-next")
        };

        const zoneLabel =
            document.getElementById("timeline-display-zone");

        const recordedHeading =
            document.getElementById("timeline-recorded-heading");

        const filters = {
            section: document.getElementById("timeline-filter-controls"),
            search: document.getElementById("timeline-search"),
            visibility: document.getElementById("timeline-visibility-filter"),
            clear: document.getElementById("timeline-filter-clear"),
            count: document.getElementById("timeline-filter-count")
        };

        const fullscreenButton =
            document.getElementById("timeline-present-fullscreen");

        const tagFilter = document.getElementById(
            "timeline-tag-filter"
        );

        const filterSuggestions = document.getElementById(
            "timeline-filter-tags"
        );

        tagFilter?.addEventListener("input", refreshFilters);

        function renderTagFilters() {
            if (!filterSuggestions) return;

            filterSuggestions.replaceChildren();

            const values = [];

            for (const event of baseline?.events || []) {
                for (const tag of event.tags || []) {
                    if (!values.some(value => sameTag(value, tag))) {
                        values.push(tag);
                    }
                }
            }

            for (const value of values.sort()) {
                const option = document.createElement("option");
                option.value = value;
                filterSuggestions.append(option);
            }
        }

        const attackFilter = document.getElementById(
            "timeline-attack-filter"
        );

        attackFilter?.addEventListener(
            "input", refreshFilters
        );

        function filteredEvents() {
            const desiredAttack =
                attackFilter?.value.trim().toLowerCase() || "";
            renderTagFilters();

            const desiredTag = tagFilter?.value.trim() || "";
            const events = baseline?.events || [];
            const query = filters.search.value.trim().toLowerCase();
            const visibility = filters.visibility.value;

            return events.filter(event => {
                if (desiredAttack &&
                    !(event.attack_techniques || []).some(
                        value =>
                            value.id.toLowerCase().includes(
                                desiredAttack
                            ) ||
                            value.name.toLowerCase().includes(
                                desiredAttack
                            )
                    )) {
                    return false;
                }
                if (desiredTag &&
                    !(event.tags || []).some(
                        value => sameTag(value, desiredTag)
                    )) {
                    return false;
                }
                if (visibility === "hidden" &&
                    !event.hidden_from_presentation) {
                    return false;
                }

                if (visibility === "visible" &&
                    event.hidden_from_presentation) {
                    return false;
                }

                if (!query) return true;

                return [
                    event.title,
                    event.description,
                    event.evidence_source,
                    ...(event.tags || []),
                    ...(event.attack_techniques || []).flatMap(
                        value => [value.id, value.name]
                    ),
                    ...(event.attachments || []).map(
                        attachment => attachment.original_name
                    ),
                    ...(event.references || []).flatMap(
                        reference => [
                            reference.label || "",
                            reference.url
                        ]
                    )
                ].some(value =>
                    value.toLowerCase().includes(query)
                );
            });
        }

        function clearFilters() {
            filters.search.value = "";

            if (tagFilter) tagFilter.value = "";
            if (attackFilter) attackFilter.value = "";
            filterSuggestions?.replaceChildren();
            filters.visibility.value = "all";
            filters.count.textContent = "";
        }

        function refreshFilters() {
            if (view === "analyst") {
                render();
            }
        }

        filters.search.addEventListener("input", refreshFilters);

        filters.visibility.addEventListener(
            "change", refreshFilters
        );

        filters.clear.addEventListener("click", () => {
            clearFilters();
            refreshFilters();
        });

        function synchronizeFullscreen() {
            fullscreenButton.textContent =
                document.fullscreenElement === presentation.section
                    ? "Exit Fullscreen"
                    : "Fullscreen";

            fullscreenButton.disabled =
                typeof presentation.section.requestFullscreen !== "function";
        }

        async function leaveFullscreen() {
            if (document.fullscreenElement === presentation.section &&
                typeof document.exitFullscreen === "function") {
                try {
                    await document.exitFullscreen();
                } catch {
                    // Browser controls remain available to exit fullscreen.
                }
            }
        }

        async function toggleFullscreen() {
            if (view !== "presenter" || pending) return;

            try {
                if (document.fullscreenElement === presentation.section) {
                    await leaveFullscreen();
                } else if (
                    typeof presentation.section.requestFullscreen === "function"
                ) {
                    await presentation.section.requestFullscreen();

                    if (view !== "presenter" || !identifier) {
                        await leaveFullscreen();
                    }
                }
            } catch {
                message("Fullscreen is unavailable in this browser.");
            }

            synchronizeFullscreen();
        }

        fullscreenButton.addEventListener(
            "click", toggleFullscreen
        );

        document.addEventListener?.(
            "fullscreenchange", synchronizeFullscreen
        );

        synchronizeFullscreen();

        function formatDisplayTime(utc) {
            if (displayZone === "UTC") {
                return utc;
            }

            try {
                const formatter = new Intl.DateTimeFormat("en-GB", {
                    timeZone: displayZone,
                    year: "numeric",
                    month: "2-digit",
                    day: "2-digit",
                    hour: "2-digit",
                    minute: "2-digit",
                    second: "2-digit",
                    hourCycle: "h23",
                    timeZoneName: "longOffset"
                });

                const parts = Object.fromEntries(
                    formatter.formatToParts(new Date(utc))
                        .map(part => [part.type, part.value])
                );

                const fraction =
                    utc.match(/\.\d+(?=Z$)/)?.[0] || "";

                return parts.year.padStart(4, "0") +
                    "-" + parts.month +
                    "-" + parts.day +
                    " " + parts.hour +
                    ":" + parts.minute +
                    ":" + parts.second +
                    fraction + " " +
                    parts.timeZoneName +
                    " [" + displayZone + "]";

            } catch {
                return utc + " (display timezone unavailable)";
            }
        }

        let evidenceActionPending = false;

        async function accessEvidence(event, attachment, action) {
            if (evidenceActionPending ||
                pending || blocked || dirty || timezonePending ||
                !identifier || !baseline ||
                metadataBlocksNavigation() ||
                !baseline.events.includes(event) ||
                !event.attachments?.includes(attachment) ||
                !["verify", "open", "reveal"].includes(action)) {
                return;
            }

            if (view === "presenter" &&
                event.hidden_from_presentation) {
                return;
            }

            if (action === "open" && !window.confirm(
                "Open stored evidence: " + attachment.original_name +
                "\n\nEvidence may contain malicious content. " +
                "Open only in a suitable investigation environment."
            )) {
                return;
            }

            const id = identifier;
            const original = baseline;
            const version = generation;

            const current = () =>
                generation === version &&
                identifier === id &&
                baseline === original;

            evidenceActionPending = true;

            const path = eventPath() +
                "/" + event.event_id +
                "/attachments/" + attachment.attachment_id +
                "/" + action;

            try {
                const response = await request(
                    path,
                    "POST",
                    {
                        expected_version:
                            original.version_token
                    }
                );

                if (!current()) return;

                if (response.status === 401) {
                    onUnauthorized();
                    return;
                }

                const data = await response.json();

                if (!current()) return;

                if (response.status !== 200 ||
                    data?.verified !== true ||
                    data.attachment_id !== attachment.attachment_id ||
                    data.action !== action) {

                    const reason =
                        typeof data?.message === "string"
                            ? data.message
                            : "Evidence access could not be confirmed.";

                    message(reason);
                    window.alert(reason);
                    return;
                }

                const result = action === "verify"
                    ? "Integrity verified: " + attachment.original_name
                    : "Evidence " + action + " requested successfully.";

                message(result);

                if (action === "verify") {
                    window.alert(
                        result + "\n\nSHA-256: " + attachment.sha256
                    );
                }

            } catch {
                if (current()) {
                    const reason =
                        "Evidence access could not be confirmed. " +
                        "Review the stored evidence before retrying.";

                    message(reason);
                    window.alert(reason);
                }
            } finally {
                evidenceActionPending = false;
            }
        }

        function evidenceActionButton(
            event, attachment, action, label
        ) {
            const button = document.createElement("button");

            button.type = "button";
            button.classList.add("secondary-button");
            button.textContent = label;

            button.addEventListener("click", () =>
                accessEvidence(event, attachment, action)
            );

            return button;
        }

        function referenceButton(event, reference) {
            const button = document.createElement("button");

            button.type = "button";
            button.classList.add("secondary-button");
            button.textContent = reference.label || reference.url;
            button.title = reference.url;

            button.addEventListener("click", () => {
                if (!identifier || !baseline ||
                    pending || blocked || dirty ||
                    timezonePending ||
                    metadataBlocksNavigation() ||
                    !baseline.events.includes(event) ||
                    !event.references?.includes(reference) ||
                    !["analyst", "presenter"].includes(view) ||
                    (view === "presenter" &&
                     event.hidden_from_presentation)) {
                    return;
                }

                const destination =
                    referenceDestination(reference.url);

                if (!destination) {
                    message("Invalid evidence URL.");
                    return;
                }

                if (!window.confirm(
                    "Open external evidence URL?\n\n" +
                    destination +
                    "\n\nYour browser may connect to an external " +
                    "service. Open only trusted destinations."
                )) {
                    return;
                }

                try {
                    window.open(
                        destination,
                        "_blank",
                        "noopener,noreferrer"
                    );
                } catch {
                    message("Unable to open the evidence URL.");
                }
            });

            return button;
        }

        function clearPresentationEvidence() {
            const section = document.getElementById(
                "timeline-present-evidence"
            );

            const list = document.getElementById(
                "timeline-present-evidence-list"
            );

            if (section) section.hidden = true;
            if (list) list.replaceChildren();
        }

        function renderPresentationEvidence(event) {
            clearPresentationEvidence();

            const section = document.getElementById(
                "timeline-present-evidence"
            );

            const list = document.getElementById(
                "timeline-present-evidence-list"
            );

            if (!section || !list) return;

            const attachments = event.attachments || [];

            for (const attachment of attachments) {
                const item = document.createElement("li");

                item.classList.add(
                    "presenter-evidence-reference"
                );

                const button = evidenceActionButton(
                    event,
                    attachment,
                    "open",
                    attachment.original_name
                );

                button.classList.add(
                    "presenter-evidence-button"
                );

                button.title = "Open stored evidence";

                item.append(button);

                list.append(item);
            }

            const references = event.references || [];

            for (const reference of references) {
                const item = document.createElement("li");

                item.classList.add(
                    "presenter-evidence-reference"
                );

                const button = referenceButton(
                    event, reference
                );

                button.classList.add(
                    "presenter-evidence-button"
                );

                item.append(button);
                list.append(item);
            }

            section.hidden =
                attachments.length === 0 &&
                references.length === 0;
        }

        function clearPresentation() {
            const tags = document.getElementById("timeline-present-tags");

            if (tags) {
                tags.textContent = "";
                tags.hidden = true;
            }
            clearPresentationEvidence();
            presentationIndex = 0;

            for (const element of [
                presentation.count,
                presentation.time,
                presentation.title,
                presentation.description,
                presentation.source
            ]) {
                element.textContent = "";
            }

            presentation.track.replaceChildren();
            presentation.previous.disabled = true;
            presentation.next.disabled = true;
        }

        function visibleEvents() {
            return baseline?.events.filter(
                event => event.hidden_from_presentation === false
            ) || [];
        }

        let pdfExportPending = false;

        const pdfExportButton = document.getElementById(
            "timeline-export-pdf"
        );

        async function exportPDF() {
            if (view !== "presenter" ||
                pending || blocked || dirty ||
                pdfExportPending ||
                metadataBlocksNavigation() ||
                !UUID.test(identifier ?? "") ||
                !HASH.test(baseline?.version_token ?? "")) {
                return;
            }

            const id = identifier;
            const original = baseline;
            const activeGeneration = generation;

            const current = () =>
                identifier === id &&
                generation === activeGeneration &&
                baseline === original &&
                view === "presenter" &&
                !pending && !blocked && !dirty &&
                !metadataBlocksNavigation();

            pdfExportPending = true;
            pdfExportButton.disabled = true;
            pdfExportButton.textContent = "Preparing PDF...";

            try {
                const incidentResponse = await request(
                    "/api/incidents/" + id, "GET"
                );

                if (!current()) return;

                if (incidentResponse.status === 401) {
                    onUnauthorized();
                    return;
                }

                if (!incidentResponse.ok) {
                    throw new Error("Investigation unavailable");
                }

                const incident = await incidentResponse.json();

                if (!current()) return;

                if (incident.record?.incident_id !== id ||
                    !HASH.test(incident.version_token ?? "") ||
                    typeof incident.record?.metadata?.title !== "string") {
                    throw new Error("Invalid investigation");
                }

                if (!window.confirm(
                    "Export PDF for " +
                    incident.record.metadata.title +
                    "?\n\n" +
                    "All saved events visible in Presenter " +
                    "will be included. Temporary filters " +
                    "will not limit the export."
                )) {
                    return;
                }

                if (!current()) return;

                pdfExportButton.textContent = "Exporting PDF...";

                const response = await request(
                    "/api/incidents/" + id +
                        "/timeline/export/pdf",
                    "POST",
                    {
                        confirm: true,
                        incident_version: incident.version_token,
                        timeline_version: original.version_token
                    }
                );

                if (!current()) return;

                if (response.status === 401) {
                    onUnauthorized();
                    return;
                }

                if (response.status === 409) {
                    message(
                        "Investigation changed or is unavailable. " +
                        "Refresh before exporting."
                    );
                    return;
                }

                if (response.status === 429) {
                    message("Another PDF export is in progress.");
                    return;
                }

                if (!response.ok ||
                    response.headers.get("Content-Type") !==
                        "application/pdf") {
                    throw new Error("PDF export failed");
                }

                const blob = await response.blob();

                if (!current()) return;

                if (blob.size === 0) {
                    throw new Error("Empty PDF");
                }

                const url = URL.createObjectURL(blob);
                const link = document.createElement("a");

                try {
                    link.href = url;
                    link.download = "DFIR-Timeline-" + id + ".pdf";
                    document.body.append(link);
                    link.click();

                    message("PDF export completed.");
                } finally {
                    link.remove();
                    setTimeout(() => URL.revokeObjectURL(url), 1000);
                }
            } catch {
                if (current()) {
                    message("Unable to export PDF. Refresh and try again.");
                }
            } finally {
                pdfExportPending = false;
                pdfExportButton.disabled = false;
                pdfExportButton.textContent = "Export PDF";
            }
        }

        pdfExportButton.addEventListener("click", exportPDF);

        function renderPresentation() {
            if (view !== "presenter") {
                clearPresentation();
                return;
            }

            const events = visibleEvents();

            presentation.track.replaceChildren();

            if (events.length === 0) {
                clearPresentation();

                presentation.title.textContent =
                    baseline
                        ? "No events available for presentation."
                        : "Timeline unavailable.";

                return;
            }

            presentationIndex = Math.max(
                0,
                Math.min(presentationIndex, events.length - 1)
            );

            const event = events[presentationIndex];

            presentation.count.textContent =
                "Event " + (presentationIndex + 1) +
                " of " + events.length;

            presentation.time.textContent =
                formatDisplayTime(event.timestamp.utc);

            for (const color of Object.keys(palette)) {
                presentation.time.classList.remove(
                    "marker-" + color
                );
            }

            presentation.time.classList.add(colorClass(event));

            presentation.title.textContent = event.title;
            presentation.description.textContent = event.description;
            presentation.source.textContent = event.evidence_source;

            const tags = document.getElementById("timeline-present-tags");

            if (tags) {
                tags.textContent = (event.tags || []).join(" | ");
                tags.hidden = !event.tags?.length;
            }

            renderPresentationEvidence(event);

            const track = document.createElement("div");
            track.classList.add("presenter-dot-line");

            let activeMarker = null;

            for (let i = 0; i < events.length; i++) {
                const record = events[i];

                const marker = document.createElement("button");

                marker.type = "button";

                marker.classList.add(
                    "presenter-marker", colorClass(record)
                );

                marker.title =
                    formatDisplayTime(record.timestamp.utc) +
                    " - " + record.title;

                marker.setAttribute?.(
                    "aria-label",
                    "Event " + (i + 1) + ": " + record.title
                );

                marker.setAttribute?.(
                    "aria-current",
                    String(i === presentationIndex)
                );

                const dot = document.createElement("span");
                dot.classList.add("presenter-marker-dot");

                const label = document.createElement("span");
                label.classList.add("presenter-marker-time");

                const formatted =
                    formatDisplayTime(record.timestamp.utc);

                const match = formatted.match(
                    /(?:T| )(\d{2}:\d{2}:\d{2})/
                );

                label.textContent = match
                    ? match[1]
                    : String(i + 1);

                marker.append(dot, label);

                marker.addEventListener("click", () => {
                    if (view !== "presenter" || pending) return;

                    presentationIndex = i;
                    renderPresentation();
                });

                if (i === presentationIndex) {
                    activeMarker = marker;
                }

                track.append(marker);
            }

            presentation.track.append(track);

            activeMarker?.scrollIntoView?.({
                block: "nearest",
                inline: "center",
                behavior: "instant"
            });

presentation.previous.disabled =
                pending || presentationIndex === 0;

            presentation.next.disabled =
                pending || presentationIndex === events.length - 1;
        }

        function updateView() {
            for (const name of ["input", "analyst", "presenter"]) {
                views[name].setAttribute?.(
                    "aria-pressed",
                    String(view === name)
                );
            }

            const presenter = view === "presenter";
            const analyst = view === "analyst";

            if (displayControls) {
                displayControls.hidden = !analyst;
            }

            synchronizeDisplayTimezone();

            filters.section.hidden = !analyst;

            if (!analyst) {
                filters.count.textContent = "";
            }

            if (!presenter) {
                void leaveFullscreen();
            }

            ui.form.hidden = presenter || (!selected && !dirty && !blocked && view !== "input");
            ui.mode.hidden = ui.form.hidden;
            ui.list.hidden = !analyst;
            recordedHeading.hidden = !analyst;
            audit.panel.hidden = !analyst;

            presentation.section.hidden = !presenter;

            zoneLabel.textContent =
                "Display timezone: " + displayZone;

            if (presenter) {
                // Do not retain hidden analyst events in the
                // rendered event list during a presentation.
                ui.list.replaceChildren();
            }

            renderPresentation();
        }

        async function switchView(next) {
            if (!["input", "analyst", "presenter"].includes(next) ||
                !identifier ||
                pending ||
                dirty ||
                blocked || timezonePending ||
                metadataBlocksNavigation()) {

                message("Resolve pending or unsaved changes before switching views.");
                return;
            }

            if (next === view) return;

            resetAudit();
            clearPresentation();

            view = next;

            // Do not show an old snapshot while refreshing.
            baseline = null;
            ui.list.replaceChildren();

            updateView();
            controls();

            return refresh();
        }

        function setDisplayTimezone(zone) {
            displayZone =
                typeof zone === "string" && zone
                    ? zone
                    : "UTC";

            zoneLabel.textContent =
                "Display timezone: " + displayZone;

            synchronizeDisplayTimezone();

            if (baseline) {
                render();
            }
        }

        for (const name of ["input", "analyst", "presenter"]) {
            views[name].addEventListener("click", () =>
                switchView(name)
            );
        }

        views.refresh.addEventListener("click", refresh);

        function movePresentation(delta) {
            if (view !== "presenter" || pending || !baseline) {
                return;
            }

            presentationIndex += delta;
            renderPresentation();
        }

        presentation.previous.addEventListener("click", () =>
            movePresentation(-1)
        );

        presentation.next.addEventListener("click", () =>
            movePresentation(1)
        );

        presentation.section.addEventListener("keydown", event => {
            if (view !== "presenter" || pending || !baseline) {
                return;
            }

            if (event.key === "Home") {
                event.preventDefault();
                presentationIndex = 0;
                renderPresentation();
                return;
            }

            if (event.key === "End") {
                event.preventDefault();
                presentationIndex = Math.max(
                    0, visibleEvents().length - 1
                );
                renderPresentation();
                return;
            }
            if (event.key === "ArrowLeft") {
                event.preventDefault();
                movePresentation(-1);
            }

            if (event.key === "ArrowRight") {
                event.preventDefault();
                movePresentation(1);
            }
        });

        const audit = {
            panel: document.getElementById("timeline-audit-panel"),
            status: document.getElementById("timeline-audit-status"),
            list: document.getElementById("timeline-audit-list"),
            more: document.getElementById("timeline-audit-more")
        };

        if (Object.values(audit).some(element => !element)) {
            throw new Error("Audit interface unavailable");
        }

        let auditGeneration = 0;
        let auditPending = false;
        let auditBefore = 0;

        function resetAudit() {
            auditGeneration++;
            auditPending = false;
            auditBefore = 0;
            audit.panel.open = false;
            audit.list.replaceChildren();
            audit.status.textContent = "";
            audit.more.hidden = true;
            audit.more.disabled = true;
        }

        function renderAuditEntry(entry) {
            const actions = {
                event_created: "Event created",
                event_updated: "Event edited",
                event_deleted: "Event deleted"
            };

            if (!entry ||
                !Number.isSafeInteger(entry.sequence) ||
                entry.sequence < 1 ||
                !Object.hasOwn(actions, entry.action) ||
                !UUID.test(entry.event_id ?? "") ||
                typeof entry.timestamp !== "string" ||
                !entry.timestamp.endsWith("Z") ||
                !Number.isFinite(Date.parse(entry.timestamp)) ||
                typeof entry.investigator?.first_name !== "string" ||
                typeof entry.investigator?.last_name !== "string") {
                throw new Error("Invalid audit entry");
            }

            const event = entry.after || entry.before;

            if (!event ||
                event.event_id !== entry.event_id ||
                typeof event.title !== "string") {
                throw new Error("Invalid audit event");
            }

            const item = document.createElement("li");
            item.classList.add("incident-entry");

            function addText(tag, value) {
                const element = document.createElement(tag);
                element.textContent = value;
                item.append(element);
            }

            addText("h4", actions[entry.action] + ": " + event.title);

            addText(
                "p",
                "#" + entry.sequence + " | " + entry.timestamp
            );

            addText(
                "p",
                "Investigator: " +
                entry.investigator.first_name + " " +
                entry.investigator.last_name
            );

            addText("p", "Event ID: " + entry.event_id);

            if (event.tags?.length) {
                addText("p", "Tags: " + event.tags.join(" | "));
            }

            if (!validAttackAssignments(
                event.attack_techniques
            )) {
                throw new Error("Invalid audit classification");
            }

            if (event.attack_techniques?.length) {
                addText(
                    "p",
                    "MITRE ATT&CK: " +
                    event.attack_techniques.map(
                        value => value.id + " - " + value.name
                    ).join(" | ")
                );
            }

            if (entry.action === "event_updated") {
                if (!entry.before || !entry.after ||
                    entry.before.event_id !== entry.event_id ||
                    entry.after.event_id !== entry.event_id) {
                    throw new Error("Invalid audit modification");
                }

                const fields = [
                    ["title", "Title"],
                    ["description", "Description"],
                    ["evidence_source", "Evidence source"],
                    ["hidden_from_presentation", "Presentation visibility"],
                    ["presentation_color", "Presentation marker color"],
                    ["timestamp", "Source timestamp"],
                    ["attachments", "Evidence attachments"],
                    ["references", "Evidence URL references"],
                    ["tags", "Event tags"],
                    ["attack_techniques", "MITRE ATT&CK classification"]
                ];

                const changes = document.createElement("details");
                const summary = document.createElement("summary");

                summary.textContent = "View changed fields";
                changes.append(summary);

                function display(value) {
                    return typeof value === "object"
                        ? JSON.stringify(value)
                        : String(value);
                }

                for (const [key, label] of fields) {
                    const before = key === "presentation_color"
                        ? palette[eventColor(entry.before)]
                        : display(entry.before[key]);

                    const after = key === "presentation_color"
                        ? palette[eventColor(entry.after)]
                        : display(entry.after[key]);

                    if (before === after) continue;

                    const change = document.createElement("p");

                    change.textContent =
                        label + "\nBefore: " + before +
                        "\nAfter: " + after;

                    changes.append(change);
                }

                item.append(changes);
            }

            if (entry.action === "event_deleted") {
                addText(
                    "p",
                    "Removed from active timeline. Historical record retained."
                );
            }

            return item;
        }

        async function loadAudit(append = false) {
            if (!identifier || !baseline ||
                pending || blocked || auditPending ||
                !audit.panel.open) {
                return;
            }

            if (append && auditBefore === 0) return;

            const id = identifier;
            const original = baseline;
            const version = auditGeneration;
            const before = append ? auditBefore : 0;

            const current = () =>
                auditGeneration === version &&
                identifier === id &&
                baseline === original &&
                audit.panel.open;

            auditPending = true;
            audit.more.disabled = true;

            if (!append) {
                audit.list.replaceChildren();
            }

            audit.status.textContent = "Loading audit history...";

            try {
                const path =
                    "/api/incidents/" + id + "/timeline/audit" +
                    "?version=" + original.version_token +
                    (before ? "&before=" + before : "");

                const response = await request(path, "GET");

                if (!current()) return;

                if (response.status === 401) {
                    onUnauthorized();
                    return;
                }

                if (response.status !== 200) {
                    throw new Error("Audit unavailable");
                }

                const data = await response.json();

                if (!current()) return;

                if (data?.incident_id !== id ||
                    data.version_token !== original.version_token ||
                    data.revision_exact !== original.revision_exact ||
                    !Array.isArray(data.entries) ||
                    data.entries.length > 50 ||
                    !Number.isSafeInteger(data.next_before) ||
                    data.next_before < 0) {
                    throw new Error("Invalid audit response");
                }

                const end = before
                    ? before - 1
                    : original.audit_count;

                const expectedCount = Math.min(50, end);

                if (data.entries.length !== expectedCount) {
                    throw new Error("Incomplete audit page");
                }

                const expectedNext =
                    end > 50 ? end - 49 : 0;

                if (data.next_before !== expectedNext) {
                    throw new Error("Invalid audit cursor");
                }

                const items = data.entries.map((entry, index) => {
                    if (entry.sequence !== end - index) {
                        throw new Error("Invalid audit ordering");
                    }

                    return renderAuditEntry(entry);
                });

                audit.list.append(...items);
                auditBefore = data.next_before;

                audit.status.textContent =
                    original.audit_count + " recorded changes.";

                audit.more.hidden = auditBefore === 0;

            } catch {
                if (current()) {
                    audit.status.textContent =
                        "Unable to load audit history. Refresh the timeline.";
                    auditBefore = 0;
                    audit.more.hidden = true;
                }
            } finally {
                if (current()) {
                    auditPending = false;
                    audit.more.disabled = auditBefore === 0;
                }
            }
        }

        audit.panel.addEventListener("toggle", () => {
            auditGeneration++;
            auditPending = false;

            if (audit.panel.open) {
                return loadAudit(false);
            }
        });

        audit.more.addEventListener("click", () =>
            loadAudit(true)
        );

        function message(value) {
            ui.status.textContent = value;
        }

        function controls() {
            ui.form.hidden = view === "presenter" ||
                (!selected && !dirty && !blocked && view !== "input");
            ui.mode.hidden = ui.form.hidden;

            views.input.hidden = true;

            const available = identifier !== null &&
                baseline !== null && !pending && !blocked &&
                !timezonePending;

            if (displaySelect) {
                displaySelect.disabled =
                    !available || dirty;
            }

            for (const field of fields) {
                field.disabled = !available;
            }

            if (view === "presenter") {
                const events = visibleEvents();

                presentation.previous.disabled =
                    pending || presentationIndex <= 0;

                presentation.next.disabled =
                    pending ||
                    presentationIndex >= events.length - 1;
            }

            if (openQuickButton) {
                openQuickButton.hidden = view !== "analyst";

                openQuickButton.disabled =
                    !available || dirty ||
                    quickConnection !== null;
            }

            if (closeQuickButton) {
                closeQuickButton.hidden =
                    quickConnection === null;

                closeQuickButton.disabled =
                    pending || Boolean(quickConnection?.saving);
            }

            if (fileInput) {
                fileInput.disabled = !available;
            }

            if (attachmentList) {
                for (const button of
                    attachmentList.querySelectorAll("button")) {
                    button.disabled = !available;
                }
            }

            referenceDraft.setEnabled(available);
            tagDraft.setEnabled(available && view !== "presenter");
            attackDraft.setEnabled(
                available && view !== "presenter"
            );

            ui.submit.disabled = !available;
            ui.cancel.disabled = pending ||
                (blocked && !reviewed);
            ui.refresh.disabled =
                pending || timezonePending || identifier === null;

            views.refresh.disabled = ui.refresh.disabled;

            for (const name of ["input", "analyst", "presenter"]) {
                views[name].disabled =
                    identifier === null ||
                    pending || dirty || blocked || timezonePending;
            }

            ui.submit.textContent = selected
                ? "Save Event Changes"
                : "Add Event";

            ui.mode.textContent = selected
                ? "Editing Event"
                : "Add Timeline Event";

            for (const checkbox of ui.list.querySelectorAll("input")) {
                checkbox.disabled = !available || dirty;
            }

            for (const button of ui.list.querySelectorAll("button")) {
                button.disabled = !available || dirty;
            }
        }

        function clearForm(keepPreferences = true) {
            referenceDraft.reset();
            tagDraft.reset([], !keepPreferences);
            attackDraft.reset([], !keepPreferences);
            selected = null;
            pendingFiles = [];
            retainedAttachments = [];
            attachmentsChanged = false;

            if (fileInput) fileInput.value = "";

            renderAttachmentDraft();

            if (!keepPreferences) {
                ui.date.value = "";
                ui.zone.value = "UTC";
            }

            ui.time.value = "";
            ui.offset.value = "";
            ui.title.value = "";
            ui.description.value = "";
            ui.source.value = "";
            ui.hidden.checked = false;
            dirty = false;
        }

        function reset() {
            closeQuickInput();
            generation++;
            identifier = null;
            baseline = null;
            pending = false;
            blocked = false;
            reviewed = false;

            clearForm(false);
            clearFilters();
            void leaveFullscreen();

            view = "analyst";
            displayZone = "UTC";
            timezonePending = false;
            clearPresentation();
            resetAudit();

            ui.section.hidden = true;
            updateView();
            ui.list.replaceChildren();
            message("");
            controls();
        }

        function validate(data, id) {
            if (!data ||
                data.schema_version !== 1 ||
                data.incident_id !== id ||
                !/^(0|[1-9][0-9]{0,4})$/.test(data.revision_exact ?? "") ||
                !HASH.test(data.version_token ?? "") ||
                !Array.isArray(data.events) ||
                data.events.length > 10000 ||
                !Number.isSafeInteger(data.audit_count) ||
                data.audit_count !== Number(data.revision_exact) ||
                data.audit_count > 50000) {
                throw new Error("Invalid timeline response");
            }

            const identifiers = new Set();

            for (const event of data.events) {
                if (!event ||
                    !UUID.test(event.event_id ?? "") ||
                    identifiers.has(event.event_id) ||
                    !Number.isSafeInteger(event.revision) ||
                    event.revision < 1 ||
                    event.revision > data.audit_count ||
                    typeof event.title !== "string" ||
                    !event.title.trim() ||
                    typeof event.description !== "string" ||
                    typeof event.evidence_source !== "string" ||
                    !validAttachments(event.attachments) ||
                    !validAttackAssignments(event.attack_techniques) ||
                    (event.tags !== undefined &&
                     !validTags(event.tags)) ||
                    (event.references !== undefined &&
                     !validReferences(event.references)) ||
                    (event.presentation_color !== undefined &&
                     event.presentation_color !== "" &&
                     (typeof event.presentation_color !== "string" ||
                      !Object.hasOwn(palette, event.presentation_color))) ||
                    typeof event.hidden_from_presentation !== "boolean" ||
                    typeof event.timestamp?.date !== "string" ||
                    typeof event.timestamp?.time !== "string" ||
                    typeof event.timestamp?.timezone !== "string" ||
                    typeof event.timestamp?.utc !== "string" ||
                    !event.timestamp.utc.endsWith("Z") ||
                    !Number.isFinite(Date.parse(event.timestamp.utc))) {
                    throw new Error("Invalid timeline event");
                }

                identifiers.add(event.event_id);
            }

            return data;
        }

        function sourceTimezone(value) {
            const zone = value.trim();

            const automatic = {
                ET: "America/New_York",
                CT: "America/Chicago",
                MT: "America/Denver",
                PT: "America/Los_Angeles"
            };

            const key = zone.toUpperCase();

            if (Object.hasOwn(automatic, key)) {
                return automatic[key];
            }

            if ([
                "EST", "EDT",
                "CST", "CDT",
                "MST", "MDT",
                "PST", "PDT"
            ].includes(key)) {
                return key;
            }

            return zone;
        }

        function formatTimeInput(value) {
            // Preserve correctly formatted pasted timestamps.
            if (/^\d{2}:\d{2}(?::\d{2}(?:\.\d{1,9})?)?$/.test(value)) {
                return value;
            }
            if (/[^0-9:.]/.test(value)) {
                return value;
            }

            const digits = value.replace(/\D/g, "");

            if (digits.length > 15) {
                return value;
            }

            let result = digits.slice(0, 2);

            if (digits.length > 2) {
                result += ":" + digits.slice(2, 4);
            }

            if (digits.length > 4) {
                result += ":" + digits.slice(4, 6);
            }

            if (digits.length > 6) {
                result += "." + digits.slice(6);
            }

            return result;
        }

        ui.time.addEventListener("input", () => {
            ui.time.value = formatTimeInput(ui.time.value);
        });

        function eventPath() {
            return "/api/incidents/" + identifier + "/events";
        }

        function versionFields() {
            return {
                expected_revision: baseline.revision_exact,
                expected_version: baseline.version_token
            };
        }

        function beginEdit(event) {
            if (pending || blocked || dirty ||
                !baseline?.events.includes(event)) {
                return;
            }

            selected = event;

            referenceDraft.reset(event.references || []);
            tagDraft.reset(event.tags || []);
            attackDraft.reset(event.attack_techniques || []);

            retainedAttachments = [
                ...(event.attachments || [])
            ];

            pendingFiles = [];
            attachmentsChanged = false;

            if (fileInput) fileInput.value = "";

            renderAttachmentDraft();

            ui.date.value = event.timestamp.date;
            ui.time.value = event.timestamp.time;
            ui.zone.value = event.timestamp.timezone;
            ui.offset.value = "";
            ui.title.value = event.title;
            ui.description.value = event.description;
            ui.source.value = event.evidence_source;
            ui.hidden.checked = event.hidden_from_presentation;

            dirty = true;

            message(
                "Editing selected event. Original UTC: " +
                event.timestamp.utc
            );

            controls();

            ui.mode.scrollIntoView?.({
                behavior: "instant",
                block: "start"
            });
        }

        function render() {
            ui.list.replaceChildren();

            if (!baseline) {
                return;
            }

            if (view !== "analyst") {
                renderPresentation();
                controls();
                return;
            }

            const matching = filteredEvents();

            filters.count.textContent =
                "Showing " + matching.length +
                " of " + baseline.events.length + " events.";

            for (const event of matching) {
                const item = document.createElement("li");
                item.classList.add("incident-entry");

                const title = document.createElement("h4");
                title.textContent = event.title;

                const utc = document.createElement("p");
                utc.textContent = "Display: " +
                    formatDisplayTime(event.timestamp.utc) +
                    (displayZone === "UTC"
                        ? ""
                        : " | UTC: " + event.timestamp.utc);

                const source = document.createElement("p");
                source.textContent =
                    "Original: " + event.timestamp.date + " " +
                    event.timestamp.time + " " +
                    event.timestamp.timezone;

                const description = document.createElement("p");
                description.textContent = event.description;

                const metadata = document.createElement("p");
                metadata.textContent =
                    (event.evidence_source || "No evidence source") +
                    " | Revision " + event.revision +
                    (event.hidden_from_presentation
                        ? " | Hidden from presentation"
                        : "");

                const visibilityLabel = document.createElement("label");
                visibilityLabel.classList.add("checkbox-field");

                const visibility = document.createElement("input");

                visibility.type = "checkbox";
                visibility.checked = event.hidden_from_presentation;

                const visibilityText = document.createElement("span");
                visibilityText.textContent = "Hide from presentation";

                visibility.addEventListener("change", () => {
                    const desired = visibility.checked;

                    // Keep the acknowledged value visible until
                    // the server confirms persistence.
                    visibility.checked =
                        event.hidden_from_presentation;

                    return changeVisibility(event, desired);
                });

                visibilityLabel.append(
                    visibility, visibilityText
                );

                const edit = document.createElement("button");
                edit.type = "button";
                edit.classList.add("secondary-button");
                edit.textContent = "Edit Event";
                edit.addEventListener("click", () => beginEdit(event));

                const remove = document.createElement("button");
                remove.type = "button";
                remove.classList.add("secondary-button");
                remove.textContent = "Delete Event";
                remove.addEventListener("click", () => deleteEvent(event));

                item.append(
                    title, utc, source, description,
                    metadata, createColorPalette(event),
                    visibilityLabel, edit, remove
                );

                if (event.tags?.length) {
                    const tags = document.createElement("p");
                    tags.classList.add("event-tags-display");
                    tags.textContent = "Tags: " + event.tags.join(" | ");
                    item.append(tags);
                }

                if (event.attack_techniques?.length) {
                    const classification =
                        document.createElement("p");

                    classification.classList.add(
                        "event-tags-display"
                    );

                    classification.textContent =
                        "MITRE ATT&CK: " +
                        event.attack_techniques.map(
                            value => value.id + " - " +
                                value.name
                        ).join(" | ");

                    item.append(classification);
                }

                if (event.attachments?.length) {
                    const evidence = document.createElement("details");
                    const summary = document.createElement("summary");

                    summary.textContent =
                        "Evidence attachments (" +
                        event.attachments.length + ")";

                    evidence.append(summary);

                    for (const attachment of event.attachments) {
                        const name = document.createElement("p");
                        const hash = document.createElement("p");

                        name.textContent =
                            attachment.original_name +
                            " | " + fileSize(attachment.size);

                        hash.classList.add("evidence-hash");
                        hash.textContent = "SHA-256: " + attachment.sha256;

                        const actions = document.createElement("div");

                        actions.classList.add(
                            "evidence-actions"
                        );

                        actions.append(
                            evidenceActionButton(
                                event, attachment,
                                "open", "Open File"
                            ),
                            evidenceActionButton(
                                event, attachment,
                                "verify", "Verify SHA-256"
                            ),
                            evidenceActionButton(
                                event, attachment,
                                "reveal", "Reveal in Folder"
                            )
                        );

                        evidence.append(
                            name, hash, actions
                        );
                    }

                    item.append(evidence);
                }

                if (event.references?.length) {
                    const references = document.createElement("details");
                    const summary = document.createElement("summary");

                    summary.textContent =
                        "Evidence URL references (" +
                        event.references.length + ")";

                    references.append(summary);

                    for (const reference of event.references) {
                        const row = document.createElement("div");

                        row.classList.add("stored-reference");

                        const button = referenceButton(
                            event, reference
                        );

                        row.append(button);

                        if (reference.label) {
                            const destination =
                                document.createElement("p");

                            destination.classList.add(
                                "muted", "reference-destination"
                            );

                            destination.textContent =
                                reference.url;

                            row.append(destination);
                        }

                        references.append(row);
                    }

                    item.append(references);
                }

                ui.list.append(item);
            }

            controls();
        }

        async function refresh() {
            if (!identifier || pending || timezonePending) {
                return;
            }

            if (dirty && !blocked) {
                message("Save or cancel your current event first.");
                return;
            }

            const id = identifier;
            const version = generation;
            const current = () =>
                generation === version && identifier === id;

            pending = true;
            reviewed = false;
            controls();
            message("Loading timeline...");

            if (view === "presenter") {
                clearPresentation();
            }

            try {
                const response = await request(
                    "/api/incidents/" + id + "/timeline",
                    "GET"
                );

                if (!current()) return;

                if (response.status === 401) {
                    onUnauthorized();
                    return;
                }

                if (response.status !== 200) {
                    throw new Error("Timeline unavailable");
                }

                const data = await response.json();

                if (!current()) return;

                resetAudit();
                baseline = validate(data, id);
                reviewed = true;
                render();

                message(
                    view === "presenter"
                        ? visibleEvents().length + " presentation events."
                        : baseline.events.length + " events | " +
                    baseline.audit_count + " audit entries." +
                    (blocked
                        ? " Review stored events, then cancel the old submission."
                        : "")
                );

            } catch {
                if (current()) {
                    baseline = null;
                    filters.count.textContent = "";
                    clearPresentation();
                    ui.list.replaceChildren();
                    message(
                        "Unable to load timeline. Storage may require recovery."
                    );
                }
            } finally {
                if (current()) {
                    pending = false;
                    controls();
                }
            }
        }

        async function mutate(method, path, payload) {
            if (pending || blocked || timezonePending || !baseline) return;

            const original = baseline;
            const id = identifier;
            const version = generation;
            const current = () =>
                generation === version && identifier === id;

            pending = true;
            controls();
            resetAudit();
            message("Saving timeline...");

            try {
                const response = await request(path, method, payload);

                if (!current()) return;

                if (response.status === 401) {
                    onUnauthorized();
                    return;
                }

                if ([400, 413, 429].includes(response.status)) {
                    const error = await response.json();

                    if (!current()) return;

                    const reason =
                        error?.message || "Review your event fields.";

                    message(reason);

                    return {
                        type: "rejected",
                        message: reason
                    };
                }

                const expectedStatus = method === "POST" ? 201 : 200;

                if (response.status !== expectedStatus) {
                    throw new Error("Save not confirmed");
                }

                const data = await response.json();

                if (!current()) return;

                const next = validate(data, id);
                const previousRevision = Number(original.revision_exact);
                const nextRevision = Number(next.revision_exact);

                const unchanged = method === "PUT" &&
                    nextRevision === previousRevision &&
                    next.version_token === original.version_token;

                if (!unchanged &&
                    (nextRevision !== previousRevision + 1 ||
                     next.version_token === original.version_token)) {
                    throw new Error("Unexpected saved revision");
                }

                const expectedCount = original.events.length +
                    (method === "POST" ? 1 : method === "DELETE" ? -1 : 0);

                if (next.events.length !== expectedCount) {
                    throw new Error("Unexpected event count");
                }

                resetAudit();
                baseline = next;
                clearForm();
                render();

                message(
                    unchanged
                        ? "No event changes were necessary."
                        : "Saved locally. " +
                          next.events.length + " events | " +
                          next.audit_count + " audit entries."
                );

                return { type: "saved" };

            } catch {
                if (current()) {
                    blocked = true;
                    reviewed = false;

                    message(
                        "Save rejected or unconfirmed. Your input is retained. " +
                        "Refresh and review stored events before continuing."
                    );
                }
            } finally {
                if (current()) {
                    pending = false;
                    controls();
                }
            }
        }

        async function submit(event) {
            event.preventDefault();

            if (pending || blocked || timezonePending || !baseline) return;

            const references = referenceDraft.read();

            if (references === null) return;

            const tags = tagDraft.read();
            if (tags === null) return;

            const payload = {
                ...versionFields(),
                date: ui.date.value,
                time: ui.time.value,
                timezone: selected &&
                    ui.zone.value.trim() === selected.timestamp.timezone
                    ? selected.timestamp.timezone
                    : sourceTimezone(ui.zone.value),
                utc_offset: ui.offset.value.trim(),
                title: ui.title.value.trim(),
                description: ui.description.value,
                evidence_source: ui.source.value.trim(),
                hidden_from_presentation: ui.hidden.checked
            };

            if (!payload.date || !payload.time ||
                !payload.timezone || !payload.title) {
                message("Date, time, timezone and title are required.");
                return;
            }

            if (attackDraft.hasChanged()) {
                payload.attack_technique_ids = attackDraft.read();
            }

            if (selected || tags.length) {
                payload.tags = tags;
            }

            if (selected || references.length) {
                payload.references = references;
            }

            let path = eventPath();
            let method = "POST";

            if (selected) {
                method = "PUT";
                path += "/" + selected.event_id;
                payload.event_revision = String(selected.revision);

                if (ui.description.value ===
                    selected.description.replace(/\r\n?/g, "\n")) {
                    payload.description = selected.description;
                }
            }

            if (!validFiles(pendingFiles, retainedAttachments.length)) {
                message("Evidence limit exceeded.");
                return;
            }

            const retainedIDs = selected && attachmentsChanged
                ? retainedAttachments.map(
                    attachment => attachment.attachment_id
                )
                : undefined;

            return mutate(
                method,
                path,
                evidencePayload(
                    payload, pendingFiles, retainedIDs
                )
            );
        }

        function changeVisibility(event, hidden) {
            if (view !== "analyst" ||
                pending || blocked || dirty ||
                !baseline?.events.includes(event) ||
                hidden === event.hidden_from_presentation) {
                return;
            }

            return mutate(
                "PUT",
                eventPath() + "/" + event.event_id,
                {
                    ...versionFields(),
                    event_revision: String(event.revision),
                    date: event.timestamp.date,
                    time: event.timestamp.time,
                    timezone: event.timestamp.timezone,
                    utc_offset: "",
                    title: event.title,
                    description: event.description,
                    evidence_source: event.evidence_source,
                    hidden_from_presentation: hidden
                }
            );
        }

        function deleteEvent(event) {
            if (pending || blocked || dirty ||
                !baseline?.events.includes(event)) {
                return;
            }

            if (!window.confirm(
                "Delete this event? Its previous information " +
                "will remain in the investigation audit history."
            )) {
                return;
            }

            return mutate(
                "DELETE",
                eventPath() + "/" + event.event_id,
                {
                    ...versionFields(),
                    event_revision: String(event.revision),
                    confirm_delete: true
                }
            );
        }

        function cancel() {
            if (pending || (blocked && !reviewed)) return;

            if ((dirty || blocked) &&
                !window.confirm("Discard the current event input?")) {
                return;
            }

            blocked = false;
            reviewed = false;
            clearForm();
            message("Event input cleared.");
            controls();
        }

        function show(id, zone = "UTC") {
            reset();

            if (!UUID.test(id)) return;

            identifier = id;
            displayZone = zone;
            updateView();
            ui.section.hidden = false;
            return refresh();
        }

        for (const field of fields) {
            field.addEventListener("input", () => {
                dirty = true;
                controls();
            });
        }

        ui.form.addEventListener("submit", submit);
        ui.cancel.addEventListener("click", cancel);
        ui.refresh.addEventListener("click", refresh);

        // Compact advanced filters.
        const filterPanel = filters.section;

        if (filterPanel && typeof filterPanel.closest === "function") {
            const advanced = document.createElement("details");
            advanced.classList.add("advanced-filters");

            const heading = document.createElement("summary");
            heading.textContent = "Advanced Filters";

            const content = document.createElement("div");
            content.classList.add("advanced-filter-content");

            for (const id of [
                "timeline-visibility-filter",
                "timeline-tag-filter",
                "timeline-attack-filter",
                "timeline-filter-clear"
            ]) {
                const field = document.getElementById(id);

                if (field) {
                    content.append(
                        field.closest(".form-field") || field
                    );
                }
            }

            advanced.append(heading, content);
            filterPanel.insertBefore(advanced, filters.count);

            function updateFilterIndicator() {
                const active =
                    filters.visibility.value !== "all" ||
                    Boolean(tagFilter?.value.trim()) ||
                    Boolean(attackFilter?.value.trim());

                heading.textContent = active
                    ? "Advanced Filters (Active)"
                    : "Advanced Filters";
            }

            filterPanel.addEventListener(
                "input", updateFilterIndicator
            );

            filterPanel.addEventListener(
                "change", updateFilterIndicator
            );

            filters.clear.addEventListener(
                "click", updateFilterIndicator
            );

            updateFilterIndicator();
        }

        reset();

        return Object.freeze({
            show,
            reset,
            setDisplayTimezone,
            blocksNavigation: () =>
                pending || dirty || blocked ||
                timezonePending || quickConnection !== null
        });
    }

    window.createTimeline = createTimeline;
})();