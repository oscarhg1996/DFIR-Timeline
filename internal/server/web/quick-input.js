"use strict";

(() => {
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

    const fragment = location.hash.slice(1);

    history.replaceState(null, "", location.pathname);

    if (!/^[a-f0-9]{32}$/.test(fragment) ||
        typeof BroadcastChannel !== "function" ||
        window.opener !== null) {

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
    let lastContact = Date.now();
    let timer = null;

    function controls() {
        const disabled =
            !connected || pending || terminated;

        for (const field of fields) {
            field.disabled = disabled;
        }

        ui.submit.disabled = disabled || uncertain;
    }

    function clearInput(all = false) {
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

    ui.form.addEventListener("submit", event => {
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

        pending = true;
        sequence++;

        controls();

        ui.status.textContent = "Saving event...";

        channel.postMessage({
            type: "add",
            sequence,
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
    });

    window.addEventListener("beforeunload", event => {
        if (!terminated && (dirty || pending)) {
            event.preventDefault();
            event.returnValue = "";
        }
    });

    window.addEventListener("pagehide", () => {
        if (!terminated) {
            channel.postMessage({ type: "closed" });
            channel.close();
        }
    });

    timer = setInterval(() => {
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