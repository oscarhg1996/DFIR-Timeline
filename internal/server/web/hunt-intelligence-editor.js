"use strict";

(() => {
    const definitions = {
        iocs: {
            label: "Indicators of Compromise",
            fields: [
                ["type", "Indicator Type", 100, false, true],
                ["value", "Indicator Value", 8192, true, true],
                ["description", "Description", 20000, true, false]
            ],
            sources: true
        },
        ioas: {
            label: "Indicators of Attack",
            fields: [
                ["name", "Behavior Name", 250, false, true],
                ["description", "Description", 20000, true, false]
            ],
            sources: true
        },
        ttps: {
            label: "MITRE ATT&CK Techniques",
            fields: [
                ["technique_id", "Technique ID", 32, false, true],
                ["name", "Technique Name", 250, false, true],
                ["description", "Description", 20000, true, false]
            ],
            sources: true
        },
        sources: {
            label: "Intelligence Sources",
            fields: [
                ["title", "Source Title", 500, false, true],
                ["publisher", "Publisher", 250, false, false],
                ["url", "Source URL", 8192, false, true],
                ["published_at", "Publication Date", 100, false, false]
            ],
            sources: false
        },
        mitigations: {
            label: "Recommended Mitigations",
            fields: [
                ["description", "Mitigation", 20000, true, true]
            ],
            sources: true
        },
        threat_actors: {
            label: "Threat Actors",
            simple: true
        },
        malware: {
            label: "Malware",
            simple: true
        },
        vulnerabilities: {
            label: "Vulnerabilities",
            simple: true
        }
    };

    function element(tag, text, className) {
        const node = document.createElement(tag);

        if (text !== undefined) {
            node.textContent = text;
        }

        if (className) {
            node.className = className;
        }

        return node;
    }

    function button(label, action, primary = false) {
        const node = element(
            "button",
            label,
            primary ? "primary-button" : "secondary-button"
        );

        node.type = "button";
        node.addEventListener("click", action);

        return node;
    }

    function createHuntIntelligenceEditor(options) {
        let draft = null;
        let original = null;
        let baseline = "";
        let revision = null;
        let identifier = null;
        let pending = false;
        let category = "summary";

        const root = element("section", undefined, "hunt-panel");
        root.id = "hunt-manual-intelligence-editor";

        const openButton = button(
            "Edit Intelligence",
            open,
            true
        );

        const panel = element("div");
        panel.hidden = true;

        const fields = element("fieldset");
        fields.className = "hunt-editor-fields";

        const heading = element("h4", "Manual Intelligence Editor");

        const help = element(
            "p",
            "Changes remain unsaved until you select Save Changes.",
            "muted"
        );

        const categoryLabel = element("label", "Intelligence Category");
        categoryLabel.className = "form-field";

        const selector = element("select");
        selector.id = "hunt-editor-category";

        const categories = [
            ["summary", "Intelligence Summary"],
            ...Object.entries(definitions).map(
                ([key, value]) => [key, value.label]
            )
        ];

        for (const [key, label] of categories) {
            const option = element("option", label);
            option.value = key;
            selector.append(option);
        }

        categoryLabel.append(selector);

        const content = element("div");

        const status = element("p", "", "muted");
        status.setAttribute("role", "status");

        const saveButton = button(
            "Save Changes",
            save,
            true
        );

        const cancelButton = button("Cancel", cancel);

        const actions = element(
            "div",
            undefined,
            "hunt-actions"
        );

        actions.append(saveButton, cancelButton);

        fields.append(categoryLabel, content, actions);

        panel.append(heading, help, fields, status);

        root.append(openButton, panel);

        options.parent.before(root);

        function isOpen() {
            return draft !== null;
        }

        function isDirty() {
            return isOpen() &&
                JSON.stringify(draft) !== baseline;
        }

        function updateControls() {
            openButton.hidden = isOpen();

            openButton.disabled =
                pending || !options.canOpen();

            panel.hidden = !isOpen();
            fields.disabled = pending;

            saveButton.disabled =
                pending || !isDirty();
        }

        function changed() {
            status.textContent = "Unsaved intelligence changes.";
            updateControls();
            options.onStateChange();
        }

        function open() {
            if (pending || isOpen() ||
                !options.canOpen()) {
                return;
            }

            const record = options.getRecord();

            if (!record) return;

            original = structuredClone(record.intelligence);
            draft = structuredClone(original);

            for (const key of Object.keys(definitions)) {
                if (!Array.isArray(draft[key])) {
                    draft[key] = [];
                }
            }

            draft.summary =
                typeof draft.summary === "string"
                    ? draft.summary
                    : "";

            baseline = JSON.stringify(draft);

            revision = record.revision;
            identifier = record.hunt_id;

            category = "summary";
            selector.value = category;

            status.textContent = "";

            renderCategory();

            updateControls();
            options.onStateChange();

            selector.focus();
        }

        function createField(
            parent, label, value, maxLength,
            multiline, required, onChange
        ) {
            const wrapper = element(
                "label",
                label,
                "form-field"
            );

            const input = element(
                multiline ? "textarea" : "input"
            );

            if (multiline) {
                input.rows = 3;
            } else {
                input.type = "text";
            }

            input.maxLength = maxLength;
            input.required = required;
            input.autocomplete = "off";
            input.value = value || "";

            input.addEventListener("input", () => {
                onChange(input.value);
                changed();
            });

            wrapper.append(input);
            parent.append(wrapper);

            return input;
        }

        const indicatorTypes = Object.freeze([
            ["ipv4", "IPv4"],
            ["ipv6", "IPv6"],
            ["cidr", "CIDR"],
            ["domain", "Domain"],
            ["hostname", "Hostname"],
            ["fqdn", "FQDN"],
            ["url", "URL"],
            ["uri", "URI"],
            ["md5", "MD5"],
            ["sha1", "SHA-1"],
            ["sha256", "SHA-256"],
            ["sha512", "SHA-512"],
            ["ssdeep", "SSDEEP"],
            ["imphash", "IMPHASH"],
            ["email", "Email Address"],
            ["sender", "Sender"],
            ["filename", "File Name"],
            ["filepath", "File Path"],
            ["registrykey", "Registry Key"],
            ["registryvalue", "Registry Value"],
            ["mutex", "Mutex"],
            ["useragent", "User Agent"],
            ["certificate_thumbprint", "Certificate Thumbprint"]
        ]);

        function createIndicatorTypeField(parent, entry) {
            const wrapper = element(
                "label",
                "Indicator Type",
                "form-field"
            );

            const select = element("select");
            const customPanel = element("div");

            customPanel.hidden = true;

            const customInput = element("input");

            customInput.type = "text";
            customInput.maxLength = 100;
            customInput.autocomplete = "off";
            customInput.placeholder = "Enter custom indicator type";
            customInput.setAttribute(
                "aria-label",
                "Custom Indicator Type"
            );

            const customStatus = element("p", "", "muted");
            customStatus.setAttribute("role", "status");

            const customOption = "__add_custom_type__";

            function populate() {
                select.replaceChildren();

                const available = new Map(indicatorTypes);

                for (const item of draft.iocs) {
                    const type = String(item.type || "").trim();

                    if (type && !available.has(type)) {
                        available.set(type, type);
                    }
                }

                for (const [value, label] of available) {
                    const option = element("option", label);
                    option.value = value;

                    select.append(option);
                }

                const addOption = element(
                    "option",
                    "+ Add New Indicator Type"
                );

                addOption.value = customOption;
                select.append(addOption);

                select.value = entry.type;
            }

            select.addEventListener("change", () => {
                if (select.value === customOption) {
                    customPanel.hidden = false;
                    customInput.value = "";
                    customStatus.textContent = "";
                    customInput.focus();
                    return;
                }

                customPanel.hidden = true;

                entry.type = select.value;
                changed();
            });

            function addCustomType() {
                const value = customInput.value.trim();

                if (!value ||
                    value === customOption ||
                    /[\x00-\x1f\x7f]/.test(value)) {
                    customStatus.textContent =
                        "Enter a valid indicator type.";
                    return;
                }

                const known = indicatorTypes.find(
                    ([key, label]) =>
                        key.toLowerCase() === value.toLowerCase() ||
                        label.toLowerCase() === value.toLowerCase()
                );

                const existingType = draft.iocs
                    .map(item => String(item.type || ""))
                    .find(type =>
                        type.toLowerCase() === value.toLowerCase()
                    );

                entry.type = known
                    ? known[0]
                    : existingType || value;

                renderCategory();
                changed();
            }

            const addButton = button(
                "Add Indicator Type",
                addCustomType
            );

            const cancelButton = button(
                "Cancel",
                () => {
                    customPanel.hidden = true;
                    customInput.value = "";
                    customStatus.textContent = "";
                    select.value = entry.type;
                }
            );

            customPanel.append(
                customInput,
                addButton,
                cancelButton,
                customStatus
            );

            wrapper.append(select);
            parent.append(wrapper, customPanel);

            populate();
        }

        function renderSourceSelector(parent, entry) {
            const label = element(
                "label",
                "Intelligence Sources",
                "form-field"
            );

            const select = element("select");
            select.multiple = true;
            select.size = Math.min(
                Math.max(draft.sources.length, 2), 6
            );

            const references = Array.isArray(entry.source_ids)
                ? entry.source_ids
                : [];

            for (const source of draft.sources) {
                const option = element(
                    "option",
                    source.title || source.url || source.id
                );

                option.value = source.id;
                option.selected = references.includes(source.id);

                select.append(option);
            }

            select.addEventListener("change", () => {
                entry.source_ids = Array.from(
                    select.selectedOptions,
                    option => option.value
                );

                changed();
            });

            label.append(select);
            parent.append(label);

            const message = draft.sources.length
                ? "Use Ctrl or Command to select multiple sources."
                : "Add an Intelligence Source first if you want to attach a reference.";

            parent.append(
                element("p", message, "muted")
            );
        }

        function addEntry(definition) {
            if (pending || !draft) return;

            if (draft[category].length >= 10000) {
                status.textContent =
                    "The supported collection limit has been reached.";
                return;
            }

            if (definition.simple) {
                draft[category].push("");
            } else {
                const entry = {
                    id: crypto.randomUUID()
                };

                for (const [key] of definition.fields) {
                    entry[key] = "";
                }

                if (definition.sources) {
                    entry.source_ids = [];
                }

                if (category === "iocs") {
                    entry.type = "ipv4";
                }

                draft[category].push(entry);
            }

            renderCategory();
            changed();

            const inputs = content.querySelectorAll(
                "input, textarea"
            );

            if (inputs.length) {
                inputs[inputs.length - 1].focus();
            }
        }

        function removeEntry(index) {
            if (pending || !draft) return;

            const entry = draft[category][index];

            if (category === "sources") {
                const referenced = [
                    "iocs", "ioas", "ttps", "mitigations"
                ].some(key =>
                    draft[key].some(item =>
                        (item.source_ids || []).includes(entry.id)
                    )
                );

                if (referenced) {
                    status.textContent =
                        "Remove references to this source before removing it.";
                    return;
                }
            }

            if (!window.confirm(
                "Remove this entry from the intelligence draft?"
            )) {
                return;
            }

            draft[category].splice(index, 1);

            renderCategory();
            changed();
        }

        function renderCategory() {
            content.replaceChildren();

            if (!draft) return;

            if (category === "summary") {
                const textarea = createField(
                    content,
                    "Intelligence Summary",
                    draft.summary,
                    20000,
                    true,
                    false,
                    value => {
                        draft.summary = value;
                    }
                );

                textarea.rows = 8;
                return;
            }

            const definition = definitions[category];
            const entries = draft[category];

            const header = element(
                "div",
                undefined,
                "hunt-bank-header"
            );

            header.append(
                element(
                    "h4",
                    definition.label + " (" + entries.length + ")"
                ),
                button(
                    "Add Entry",
                    () => addEntry(definition)
                )
            );

            content.append(header);

            if (!entries.length) {
                content.append(
                    element(
                        "p",
                        "No entries recorded.",
                        "muted"
                    )
                );
            }

            entries.forEach((entry, index) => {
                const card = element(
                    "section",
                    undefined,
                    "hunt-intelligence-entry"
                );

                card.append(
                    element("h4", "Entry " + (index + 1))
                );

                if (definition.simple) {
                    createField(
                        card,
                        definition.label,
                        entry,
                        250,
                        false,
                        true,
                        value => {
                            draft[category][index] = value;
                        }
                    );
                } else {
                    for (const [
                        key, label, maxLength,
                        multiline, required
                    ] of definition.fields) {
                        if (category === "iocs" && key === "type") {
                            createIndicatorTypeField(card, entry);
                            continue;
                        }

                        createField(
                            card,
                            label,
                            entry[key],
                            maxLength,
                            multiline,
                            required,
                            value => {
                                entry[key] = value;
                            }
                        );
                    }

                    if (definition.sources) {
                        renderSourceSelector(card, entry);
                    }
                }

                card.append(
                    button(
                        "Remove Entry",
                        () => removeEntry(index)
                    )
                );

                content.append(card);
            });
        }

        function validateDraft() {
            for (const [
                key, definition
            ] of Object.entries(definitions)) {
                for (const entry of draft[key]) {
                    if (definition.simple) {
                        if (!entry.trim()) {
                            return definition.label +
                                " contains an empty entry.";
                        }

                        continue;
                    }

                    for (const [
                        field, label, , , required
                    ] of definition.fields) {
                        if (required &&
                            !String(entry[field] || "").trim()) {
                            return definition.label +
                                ": " + label + " is required.";
                        }
                    }

                    if (key === "sources") {
                        try {
                            const url = new URL(entry.url);

                            if (
                                !["http:", "https:"].includes(
                                    url.protocol
                                ) ||
                                url.username ||
                                url.password
                            ) {
                                throw new Error();
                            }
                        } catch {
                            return "Enter a valid HTTP or HTTPS source URL.";
                        }
                    }
                }
            }

            return "";
        }

        function reset() {
            draft = null;
            original = null;
            baseline = "";
            revision = null;
            identifier = null;
            category = "summary";

            selector.value = category;

            content.replaceChildren();
            status.textContent = "";

            updateControls();
        }

        function cancel() {
            if (pending || !isOpen()) return;

            if (isDirty() &&
                !window.confirm(
                    "Discard unsaved intelligence changes?"
                )) {
                return;
            }

            reset();
            options.onStateChange();

            openButton.focus();
        }

        function save() {
            if (pending || !isDirty()) return;

            const error = validateDraft();

            if (error) {
                status.textContent = error;
                return;
            }

            const record = options.getRecord();

            if (!record ||
                record.hunt_id !== identifier ||
                record.revision !== revision) {
                status.textContent =
                    "The hunt has changed. Reopen it before editing.";
                return;
            }

            const payload = structuredClone(draft);

            const removesEntries = Object.keys(definitions)
                .some(key =>
                    payload[key].length <
                    (original[key] || []).length
                );

            if (removesEntries &&
                !window.confirm(
                    "This edit removes saved intelligence entries. " +
                    "The previous revision will be preserved within the recovery retention limit. Continue?"
                )) {
                return;
            }

            void options.execute(async current => {
                const response = await options.request(
                    "/api/hunts/" +
                        identifier +
                        "/intelligence",
                    "PUT",
                    {
                        revision,
                        intelligence: payload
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
                        "Intelligence validation failed. Check the entries and source references.";
                    return;
                }

                const saved = await options.checkedJSON(
                    response, current, 200
                );

                if (saved === null) return;

                const savedID = identifier;

                options.onSaved(saved, savedID);

                reset();
                options.onStateChange();

                options.onMessage(
                    "Intelligence changes saved successfully."
                );

            }, "Save could not be confirmed. Reopen the hunt before retrying.");
        }

        selector.addEventListener("change", () => {
            if (!draft || pending) return;

            category = selector.value;

            renderCategory();
        });

        updateControls();

        return Object.freeze({
            isOpen,
            isDirty,
            reset,
            refresh: updateControls,
            setPending(value) {
                pending = value;
                updateControls();
            }
        });
    }

    window.createHuntIntelligenceEditor =
        createHuntIntelligenceEditor;
})();
