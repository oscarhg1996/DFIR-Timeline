"use strict";

(() => {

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
            for (const button of
                suggestions.querySelectorAll("button")) {
                button.disabled = !enabled || busy;
            }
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
                const option = document.createElement("button");

                option.type = "button";
                option.classList.add(
                    "secondary-button",
                    "quick-tag-suggestion"
                );

                option.textContent = value;
                option.disabled = !enabled || busy;

                option.addEventListener("click", () => {
                    if (!enabled || busy) return;

                    input.value = value;
                    onDirty();
                    renderSuggestions();
                    input.focus();
                });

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
    const names = [
        "case", "form", "date", "time", "zone",
        "title", "description", "source",
        "hidden", "submit", "status"
    ];

    const ui = Object.fromEntries(
        names.map(name => [
            name, document.getElementById("quick-" + name)
        ])
    );

    const fields = [
        ui.date, ui.time, ui.zone, ui.title,
        ui.description, ui.source, ui.hidden
    ];

    const pinnedCapability =
        document.currentScript?.dataset?.quickCapability;

    const pinned =
        typeof pinnedCapability === "string" &&
        window.matchMedia?.("(display-mode: picture-in-picture)").matches === true;

    const fragment = pinned
        ? pinnedCapability
        : location.hash.slice(1);

    if (pinned) {
        delete document.currentScript.dataset.quickCapability;
    } else {
        history.replaceState(null, "", location.pathname);
    }

    if (!/^[a-f0-9]{32}$/.test(fragment) ||
        typeof BroadcastChannel !== "function" ||
        (!pinned && window.opener !== null)) {

        ui.status.textContent =
            "Open Quick Input from the Analyst window.";
        return;
    }

    const channel = new BroadcastChannel(
        "dfir-quick-" + fragment
    );

    let connected = false;
    let pending = false;
    let dirty = false;
    let terminated = false;
    let uncertain = false;
    let sequence = 0;
    let lastActivity = null;
    let pendingSince = null;

    const fileInput =
        document.getElementById("quick-files");

    const attachmentList =
        document.getElementById("quick-attachments");

    let selectedFiles = [];

    let tagRequestID = 0;
    let tagRequest = null;

    function accessTagBank(action, name) {
        return new Promise((resolve, reject) => {
            if (!connected || terminated ||
                pending || uncertain || tagRequest) {
                reject(new Error("Tag bank unavailable"));
                return;
            }

            const requestID = ++tagRequestID;

            const timeout = setTimeout(() => {
                if (tagRequest?.requestID === requestID) {
                    tagRequest = null;
                    reject(new Error("Tag request timed out"));
                }
            }, 15000);

            tagRequest = {
                requestID, resolve, reject, timeout
            };

            channel.postMessage({
                type: "tag-bank",
                requestID,
                action,
                name
            });
        });
    }

    let attackRequestID = 0;
    let attackRequest = null;

    function accessAttackCatalog() {
        return new Promise((resolve, reject) => {
            if (!connected || pending ||
                terminated || uncertain || attackRequest) {
                reject(new Error("Catalog unavailable"));
                return;
            }

            const requestID = ++attackRequestID;

            const timeout = setTimeout(() => {
                if (attackRequest?.requestID === requestID) {
                    attackRequest = null;
                    reject(new Error("Catalog request timed out"));
                }
            }, 15000);

            attackRequest = {
                requestID, resolve, reject, timeout
            };

            channel.postMessage({
                type: "attack-catalog",
                requestID
            });
        });
    }

    const attackDraft = createAttackDraft(
        "quick",
        accessAttackCatalog,
        () => { dirty = true; },
        value => { ui.status.textContent = value; }
    );

    const tagDraft = createTagDraft(
        "quick",
        accessTagBank,
        () => { dirty = true; },
        value => { ui.status.textContent = value; }
    );

    const referenceDraft = createReferenceDraft(
        "quick",
        () => { dirty = true; },
        value => { ui.status.textContent = value; }
    );

    function validFiles(files) {
        let total = 0;

        if (files.length > 20) return false;

        for (const file of files) {
            if (typeof File !== "function" ||
                !(file instanceof File) ||
                !file.name ||
                !Number.isSafeInteger(file.size) ||
                file.size < 0 ||
                file.size > 100 * 1024 * 1024) {
                return false;
            }

            total += file.size;
        }

        return total <= 250 * 1024 * 1024;
    }

    function renderAttachments() {
        if (!attachmentList) return;

        attachmentList.replaceChildren();

        for (let i = 0; i < selectedFiles.length; i++) {
            const file = selectedFiles[i];
            const item = document.createElement("li");
            const text = document.createElement("span");
            const button = document.createElement("button");

            text.textContent =
                file.name + " | " +
                Math.ceil(file.size / 1024) + " KiB";

            button.type = "button";
            button.classList.add("secondary-button");
            button.textContent = "Remove";
            button.disabled = !connected || pending ||
                terminated || uncertain;

            button.addEventListener("click", () => {
                if (!connected || pending ||
                    terminated || uncertain) return;

                selectedFiles.splice(i, 1);
                dirty = true;
                renderAttachments();
            });

            item.append(text, button);
            attachmentList.append(item);
        }
    }

    fileInput?.addEventListener("change", () => {
        const files = Array.from(fileInput.files || []);
        fileInput.value = "";

        if (!connected || pending ||
            terminated || uncertain) return;

        const next = [...selectedFiles, ...files];

        if (!validFiles(next)) {
            ui.status.textContent =
                "Evidence limit exceeded. Maximum 20 files, " +
                "100 MiB each and 250 MiB total.";
            return;
        }

        selectedFiles = next;
        dirty = true;
        renderAttachments();
    });

    function reportActivity(event) {
        if (!connected || terminated ||
            event.isTrusted !== true ||
            document.visibilityState !== "visible") {
            return;
        }

        const now = Date.now();

        if (lastActivity !== null &&
            now - lastActivity < 60000) {
            return;
        }

        lastActivity = now;

        channel.postMessage({
            type: "activity"
        });
    }

    for (const name of [
        "pointerdown", "keydown", "input", "wheel"
    ]) {
        document.addEventListener?.(
            name, reportActivity,
            { capture: true, passive: true }
        );
    }
    const zoneBank = ["UTC","ET","EST","EDT","CT","CST","CDT","MT","MST","MDT","PT","PST","PDT","Europe/London","Europe/Paris","Asia/Kolkata","Asia/Tokyo"];

    const zoneSuggestions =
        document.getElementById("quick-zone-suggestions");

    function renderZoneSuggestions(showAll = false) {
        if (!zoneSuggestions) return;

        zoneSuggestions.replaceChildren();

        if (!connected || pending || terminated) return;

        const query = showAll
            ? ""
            : ui.zone.value.trim().toLowerCase();

        const matches = zoneBank.filter(zone =>
            zone.toLowerCase().includes(query)
        );

        for (const zone of matches) {
            const button = document.createElement("button");

            button.type = "button";

            button.classList.add(
                "secondary-button",
                "quick-tag-suggestion"
            );

            button.textContent = zone;

            button.addEventListener("click", () => {
                if (!connected || pending || terminated) return;

                ui.zone.value = zone;
                dirty = true;

                zoneSuggestions.replaceChildren();
            });

            zoneSuggestions.append(button);
        }
    }

    if (zoneSuggestions) {
        ui.zone.addEventListener("focus", () => {
            renderZoneSuggestions(true);
        });

        ui.zone.addEventListener("input", () => {
            renderZoneSuggestions();
        });

        document.addEventListener?.("pointerdown", event => {
            if (event.target !== ui.zone &&
                !zoneSuggestions.contains(event.target)) {
                zoneSuggestions.replaceChildren();
            }
        });

        ui.zone.addEventListener("keydown", event => {
            if (event.key === "Escape" ||
                event.key === "Tab") {
                zoneSuggestions.replaceChildren();
            }
        });
    }

    let lastContact = Date.now();
    let timer = null;

    function controls() {
        const disabled =
            !connected || pending || terminated;

        for (const field of fields) {
            field.disabled = disabled;
        }

        if (fileInput) {
            fileInput.disabled = disabled || uncertain;
        }

        if (attachmentList) {
            for (const button of
                attachmentList.querySelectorAll("button")) {
                button.disabled = disabled || uncertain;
            }
        }

        referenceDraft.setEnabled(!disabled && !uncertain);
        tagDraft.setEnabled(!disabled && !uncertain);
        attackDraft.setEnabled(!disabled && !uncertain);

        ui.submit.disabled = disabled || uncertain;
        if (disabled && zoneSuggestions) {
            zoneSuggestions.replaceChildren();
        }
    }

    function clearInput(all = false) {
        referenceDraft.reset();
        tagDraft.reset([], all);
        attackDraft.reset([], all);

        if (attackRequest) {
            const request = attackRequest;
            attackRequest = null;
            clearTimeout(request.timeout);
            request.reject(new Error("Catalog request cancelled"));
        }

        if (tagRequest) {
            const request = tagRequest;
            tagRequest = null;
            clearTimeout(request.timeout);
            request.reject(new Error("Tag request cancelled"));
        }
        selectedFiles = [];

        if (fileInput) fileInput.value = "";

        renderAttachments();
        ui.time.value = "";
        ui.title.value = "";
        ui.description.value = "";
        ui.source.value = "";
        ui.hidden.checked = false;

        if (all) {
            ui.date.value = "";
            ui.zone.value = "";
            ui.case.textContent = "";
        }

        dirty = false;
    }

    function terminate(message) {
        if (terminated) return;

        terminated = true;
        connected = false;
        pending = false;

        clearInput(true);
        controls();

        clearInterval(timer);
        channel.close();

        ui.status.textContent = message;
        window.close();
    }

    function formatTime(value) {
        if (/^\d{2}:\d{2}(?::\d{2}(?:\.\d{1,9})?)?$/.test(value)) {
            return value;
        }

        if (!/^[0-9:.]*$/.test(value)) return value;

        const digits = value.replace(/\D/g, "");

        if (digits.length > 15) return value;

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
        ui.time.value = formatTime(ui.time.value);
    });

    for (const field of fields) {
        field.addEventListener("input", () => {
            dirty = true;
        });
    }

    channel.addEventListener("message", event => {
        const data = event.data;

        if (terminated || !data ||
            typeof data.type !== "string") {
            return;
        }

        lastContact = Date.now();

        switch (data.type) {
        case "ready":
            if (connected) return;

            connected = true;

            ui.case.textContent =
                "Investigation: " + data.caseTitle;

            ui.date.value = data.date || "";
            ui.zone.value = data.zone || "UTC";

            ui.status.textContent =
                "Ready to capture events.";

            controls();
            break;

        case "attack-result": {
            if (!attackRequest ||
                data.requestID !== attackRequest.requestID) {
                return;
            }

            const request = attackRequest;
            attackRequest = null;
            clearTimeout(request.timeout);

            if (data.ok === true) {
                request.resolve(data.catalog);
            } else {
                request.reject(new Error("Catalog request rejected"));
            }

            break;
        }

        case "tag-result":
            if (!tagRequest ||
                data.requestID !== tagRequest.requestID) {
                return;
            }

            const request = tagRequest;
            tagRequest = null;
            clearTimeout(request.timeout);

            if (data.ok === true) {
                request.resolve(data.result);
            } else {
                request.reject(new Error("Tag request rejected"));
            }

            break;

        case "heartbeat":
            break;

        case "saved":
        case "rejected":
        case "uncertain":
            if (!pending ||
                data.sequence !== sequence) {
                return;
            }

            pending = false;
            pendingSince = null;

            if (data.type === "saved") {
                clearInput();
                ui.status.textContent =
                    "Event saved locally.";
                ui.time.focus();
            } else if (data.type === "uncertain") {
                uncertain = true;

                ui.status.textContent =
                    "Save not confirmed. Review the main " +
                    "timeline before reopening Quick Input.";
            } else {
                ui.status.textContent =
                    data.message || "Event was not saved.";
            }

            controls();
            break;

        case "close":
            terminate("Investigation session closed.");
            break;
        }
    });

    function requiresBufferedEvidence() {
        const agent = window.navigator?.userAgent || "";

        return /AppleWebKit/i.test(agent) &&
            /Safari/i.test(agent) &&
            !/Chrome|Chromium|CriOS|Edg|OPR|FxiOS/i.test(agent);
    }

    function readEvidenceBytes(file, timeout) {
        return new Promise((resolve, reject) => {
            const reader = new FileReader();

            const timer = setTimeout(() => {
                reader.abort();
                reject(new Error("Evidence read timed out"));
            }, timeout);

            reader.onload = () => {
                clearTimeout(timer);

                if (!(reader.result instanceof ArrayBuffer) ||
                    reader.result.byteLength !== file.size) {
                    reject(new Error("Evidence read failed"));
                    return;
                }

                resolve(reader.result);
            };

            reader.onerror = reader.onabort = () => {
                clearTimeout(timer);
                reject(new Error("Evidence read failed"));
            };

            try {
                reader.readAsArrayBuffer(file);
            } catch {
                clearTimeout(timer);
                reject(new Error("Evidence read failed"));
            }
        });
    }

    ui.form.addEventListener("submit", async event => {
        event.preventDefault();

        if (!connected || pending ||
            terminated || uncertain) return;

        if (!ui.date.value || !ui.time.value ||
            !ui.zone.value.trim() ||
            !ui.title.value.trim()) {

            ui.status.textContent =
                "Date, time, timezone and title are required.";
            return;
        }

        if (!validFiles(selectedFiles)) {
            ui.status.textContent = "Evidence limit exceeded.";
            return;
        }

        const references = referenceDraft.read();

        if (references === null) return;

        const tags = tagDraft.read();
        if (tags === null) return;

        pending = true;
        pendingSince = Date.now();

        controls();

        const evidence = [];
        const buffered = requiresBufferedEvidence();
        const preparationDeadline = Date.now() + 30000;

        try {
            if (buffered && selectedFiles.length) {
                ui.status.textContent = "Preparing evidence...";
            }

            for (const file of buffered ? selectedFiles : []) {
                const remaining = preparationDeadline - Date.now();

                if (remaining <= 0) {
                    throw new Error("Evidence preparation timed out");
                }

                const bytes = await readEvidenceBytes(
                    file, remaining
                );

                if (terminated || !connected ||
                    !pending || uncertain) return;

                evidence.push({
                    name: file.name,
                    mediaType: file.type,
                    lastModified: file.lastModified,
                    bytes
                });
            }
        } catch {
            if (terminated) return;

            pending = false;
            pendingSince = null;

            ui.status.textContent =
                "Evidence could not be read. " +
                "Remove and reselect the affected file.";

            controls();
            return;
        }

        if (terminated || !connected ||
            !pending || uncertain) return;

        const nextSequence = sequence + 1;

        ui.status.textContent = "Saving event...";

        try {
            channel.postMessage({
            type: "add",
            sequence: nextSequence,
            ...(references.length ? { references } : {}),
            ...(tags.length ? { tags } : {}),
            ...(attackDraft.read().length
                ? {
                    attack_technique_ids: attackDraft.read()
                }
                : {}),
            ...(buffered && evidence.length ? {
                fileSnapshots: evidence
            } : {}),
            ...(!buffered && selectedFiles.length ? {
                files: selectedFiles
            } : {}),
            event: {
                date: ui.date.value,
                time: ui.time.value,
                timezone: ui.zone.value.trim(),
                title: ui.title.value.trim(),
                description: ui.description.value,
                evidence_source: ui.source.value.trim(),
                hidden_from_presentation: ui.hidden.checked
            }
            });

            sequence = nextSequence;
            pendingSince = Date.now();
        } catch {
            pending = false;
            pendingSince = null;

            ui.status.textContent =
                "Unable to transmit event. " +
                "Your draft has been retained.";

            controls();
        }
    });

    window.addEventListener("beforeunload", event => {
        if (!terminated && (dirty || pending)) {
            event.preventDefault();
            event.returnValue = "";
        }
    });

    window.addEventListener("pagehide", () => {
        if (!terminated) {
            terminated = true;
            connected = false;
            pending = false;
            pendingSince = null;

            clearInterval(timer);
            clearInput(true);
            controls();

            ui.status.textContent =
                "Quick Input closed. Reopen from Analyst View.";

            try {
                channel.postMessage({ type: "closed" });
            } finally {
                channel.close();
            }
        }
    });

    timer = setInterval(() => {
        if (terminated) return;

        if (pending && pendingSince !== null &&
            Date.now() - pendingSince > 210000) {
            pending = false;
            pendingSince = null;
            uncertain = true;

            ui.status.textContent =
                "Save not confirmed. Review the main timeline.";

            controls();
        }

        const limit = connected ? 120000 : 30000;

        if (Date.now() - lastContact > limit) {
            terminate("Main application connection lost.");
            return;
        }

        channel.postMessage({
            type: connected ? "heartbeat" : "hello"
        });
    }, 3000);

    controls();
    channel.postMessage({ type: "hello" });
})();
