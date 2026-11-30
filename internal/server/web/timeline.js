"use strict";

(() => {
    const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/;
    const HASH = /^[0-9a-f]{64}$/;

    function createTimeline(request, onUnauthorized) {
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

        function message(value) {
            ui.status.textContent = value;
        }

        function controls() {
            const available = identifier !== null &&
                baseline !== null && !pending && !blocked;

            for (const field of fields) {
                field.disabled = !available;
            }

            ui.submit.disabled = !available;
            ui.cancel.disabled = pending ||
                (blocked && !reviewed);
            ui.refresh.disabled = pending || identifier === null;

            ui.submit.textContent = selected
                ? "Save Event Changes"
                : "Add Event";

            ui.mode.textContent = selected
                ? "Editing Event"
                : "Add Timeline Event";

            for (const button of ui.list.querySelectorAll("button")) {
                button.disabled = !available || dirty;
            }
        }

        function clearForm(keepPreferences = true) {
            selected = null;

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
            generation++;
            identifier = null;
            baseline = null;
            pending = false;
            blocked = false;
            reviewed = false;

            clearForm(false);

            ui.section.hidden = true;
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
        }

        function render() {
            ui.list.replaceChildren();

            if (!baseline) {
                return;
            }

            for (const event of baseline.events) {
                const item = document.createElement("li");
                item.classList.add("incident-entry");

                const title = document.createElement("h4");
                title.textContent = event.title;

                const utc = document.createElement("p");
                utc.textContent = "UTC: " + event.timestamp.utc;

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
                    metadata, edit, remove
                );

                ui.list.append(item);
            }

            controls();
        }

        async function refresh() {
            if (!identifier || pending) {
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

                baseline = validate(data, id);
                reviewed = true;
                render();

                message(
                    baseline.events.length + " events | " +
                    baseline.audit_count + " audit entries." +
                    (blocked
                        ? " Review stored events, then cancel the old submission."
                        : "")
                );

            } catch {
                if (current()) {
                    baseline = null;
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
            if (pending || blocked || !baseline) return;

            const original = baseline;
            const id = identifier;
            const version = generation;
            const current = () =>
                generation === version && identifier === id;

            pending = true;
            controls();
            message("Saving timeline...");

            try {
                const response = await request(path, method, payload);

                if (!current()) return;

                if (response.status === 401) {
                    onUnauthorized();
                    return;
                }

                if (response.status === 400) {
                    const error = await response.json();

                    if (!current()) return;

                    message(error?.message || "Review your event fields.");
                    return;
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

            if (pending || blocked || !baseline) return;

            const payload = {
                ...versionFields(),
                date: ui.date.value,
                time: ui.time.value,
                timezone: ui.zone.value.trim(),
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

            return mutate(method, path, payload);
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

        function show(id) {
            reset();

            if (!UUID.test(id)) return;

            identifier = id;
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

        reset();

        return Object.freeze({
            show,
            reset,
            blocksNavigation: () => pending || dirty || blocked
        });
    }

    window.createTimeline = createTimeline;
})();